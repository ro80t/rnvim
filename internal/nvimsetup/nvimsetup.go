// Package nvimsetup ensures a working nvim (+ user config) exists on a
// remote target: try installing it over the network via the target's
// package manager first; if that's not possible (no network, no supported
// package manager, no sudo, ...), fall back to pushing a local nvim binary
// and config. The caller can also force one strategy via Options.Strategy.
package nvimsetup

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/ro80t/rnvim/internal/transport"
)

type Options struct {
	Strategy     string // "auto" (default) | "install" | "push"
	LocalConfig  string // local nvim config dir to copy; "" skips config copy
	LocalNvimBin string // local nvim binary for push strategy; "" = look up PATH
}

// appName is passed as NVIM_APPNAME, so nvim's config/data/state/cache
// live in the target's ~/.config/rnvim etc. Unlike overriding XDG_*_HOME,
// this leaves the environment of git, LSP servers and :terminal shells
// launched from nvim untouched.
const appName = "rnvim"

// Result describes how to actually invoke nvim on the target.
type Result struct {
	Exec string
	Args []string
	Env  map[string]string
}

// Command returns the argv to run nvim on the target, followed by extra.
func (r *Result) Command(extra ...string) []string {
	return append(append([]string{r.Exec}, r.Args...), extra...)
}

func Ensure(t transport.Transport, opt Options) (*Result, error) {
	switch opt.Strategy {
	case "", "auto":
		res, err := install(t, opt.LocalConfig)
		if err == nil {
			return res, nil
		}
		fmt.Fprintf(os.Stderr, "rnvim: network install unavailable (%v), falling back to pushing local nvim + config\n", err)
		return push(t, opt)
	case "install":
		res, err := install(t, opt.LocalConfig)
		if err != nil {
			return nil, fmt.Errorf("install strategy failed: %w", err)
		}
		return res, nil
	case "push":
		return push(t, opt)
	default:
		return nil, fmt.Errorf("unknown strategy %q (want auto|install|push)", opt.Strategy)
	}
}

// installScript detects the target's package manager and installs neovim.
// It's a no-op if nvim is already present; configure then rejects it if
// it's too old.
const installScript = `
set -e
SUDO=""
if [ "$(id -u)" != "0" ] && command -v sudo >/dev/null 2>&1; then SUDO="sudo"; fi
if command -v nvim >/dev/null 2>&1; then exit 0; fi
if command -v apt-get >/dev/null 2>&1; then
  $SUDO apt-get update && $SUDO apt-get install -y neovim
elif command -v dnf >/dev/null 2>&1; then
  $SUDO dnf install -y neovim
elif command -v apk >/dev/null 2>&1; then
  $SUDO apk add --no-cache neovim
elif command -v pacman >/dev/null 2>&1; then
  $SUDO pacman -Sy --noconfirm neovim
elif command -v brew >/dev/null 2>&1; then
  brew install neovim
else
  echo "rnvim: no supported package manager found" >&2
  exit 1
fi
`

// RemoteBase is where push puts the nvim binary and runtime on a target.
func RemoteBase(t transport.Transport) string {
	home, err := t.Home()
	if err != nil || home == "" {
		home = "/root"
	}
	return home + "/.rnvim"
}

// MinVersion is the oldest nvim that understands NVIM_APPNAME.
var MinVersion = [2]int{0, 9}

var versionPattern = regexp.MustCompile(`NVIM v(\d+)\.(\d+)`)

func checkVersion(versionOutput string) error {
	m := versionPattern.FindStringSubmatch(versionOutput)
	if m == nil {
		return fmt.Errorf("could not parse nvim version from %q", versionOutput)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < MinVersion[0] || major == MinVersion[0] && minor < MinVersion[1] {
		return fmt.Errorf("nvim v%d.%d on the target is too old (need v%d.%d+)", major, minor, MinVersion[0], MinVersion[1])
	}
	return nil
}

// configure checks nvimExec on the target, copies localConfig (if it
// exists) to the target's rnvim config dir, and returns how to launch it.
// "-u" is always passed because it is what skips the target's system-wide
// sysinit.vim and any $VIMINIT; NORC still loads plugins.
func configure(t transport.Transport, nvimExec, localConfig string) (*Result, error) {
	out, err := t.Run("'" + nvimExec + "' --version")
	if err != nil {
		return nil, err
	}
	if err := checkVersion(out); err != nil {
		return nil, err
	}
	res := &Result{Exec: nvimExec, Args: []string{"-u", "NORC"}, Env: map[string]string{"NVIM_APPNAME": appName}}
	if localConfig == "" {
		return res, nil
	}
	if _, err := os.Stat(localConfig); err != nil {
		return res, nil // no local config to copy, not an error
	}
	dst, err := t.Run(`printf '%s' "${XDG_CONFIG_HOME:-$HOME/.config}/` + appName + `"`)
	if err != nil {
		return nil, err
	}
	// CopyTo nests into an existing dir instead of replacing it, so clear
	// the previous copy first.
	if _, err := t.Run("rm -rf '" + dst + "'"); err != nil {
		return nil, err
	}
	if err := t.CopyTo(localConfig, dst); err != nil {
		return nil, fmt.Errorf("copy config: %w", err)
	}
	for _, name := range []string{"init.lua", "init.vim"} {
		if _, err := os.Stat(filepath.Join(localConfig, name)); err == nil {
			res.Args = []string{"-u", dst + "/" + name}
			break
		}
	}
	return res, nil
}

func install(t transport.Transport, localConfig string) (*Result, error) {
	if _, err := t.Run(installScript); err != nil {
		return nil, err
	}
	return configure(t, "nvim", localConfig)
}

// push copies a local nvim binary + its runtime dir + the user's config
// onto the target, bypassing any remote package manager.
func push(t transport.Transport, opt Options) (*Result, error) {
	nvimBin := opt.LocalNvimBin
	if nvimBin == "" {
		var err error
		nvimBin, err = exec.LookPath("nvim")
		if err != nil {
			return nil, fmt.Errorf("push strategy: local nvim not found in PATH (pass --nvim-bin): %w", err)
		}
	}
	resolved, err := filepath.EvalSymlinks(nvimBin)
	if err != nil {
		resolved = nvimBin
	}

	if err := checkArchMatch(t); err != nil {
		return nil, err
	}
	remoteBase := RemoteBase(t)

	// Standard nvim install layouts (official tarball, Homebrew, apt, ...)
	// put runtime files at <prefix>/share/nvim relative to <prefix>/bin/nvim.
	runtimeDir := filepath.Join(filepath.Dir(filepath.Dir(resolved)), "share", "nvim")
	if _, err := os.Stat(runtimeDir); err != nil {
		return nil, fmt.Errorf("push strategy: could not find nvim runtime dir next to %s (expected <prefix>/share/nvim); install nvim from the official release layout or pass --nvim-bin", resolved)
	}

	if err := t.CopyTo(resolved, remoteBase+"/bin/nvim"); err != nil {
		return nil, fmt.Errorf("copy nvim binary: %w", err)
	}
	if _, err := t.Run("chmod +x " + remoteBase + "/bin/nvim"); err != nil {
		return nil, err
	}
	if _, err := t.Run("rm -rf '" + remoteBase + "/share/nvim'"); err != nil {
		return nil, err
	}
	if err := t.CopyTo(runtimeDir, remoteBase+"/share/nvim"); err != nil {
		return nil, fmt.Errorf("copy nvim runtime: %w", err)
	}

	// No VIMRUNTIME: nvim finds <prefix>/share/nvim/runtime next to its own
	// binary, and an exported VIMRUNTIME would leak into a target nvim
	// launched from :terminal.
	return configure(t, remoteBase+"/bin/nvim", opt.LocalConfig)
}

var unameOS = map[string]string{"linux": "Linux", "darwin": "Darwin", "windows": "Windows"}
var unameArch = map[string]string{"amd64": "x86_64", "arm64": "aarch64", "386": "i686"}

func checkArchMatch(t transport.Transport) error {
	remoteOS, remoteArch, err := t.Uname()
	if err != nil {
		return fmt.Errorf("push strategy: could not detect remote OS/arch: %w", err)
	}
	localOS, localArch := unameOS[runtime.GOOS], unameArch[runtime.GOARCH]
	if !strings.EqualFold(remoteOS, localOS) || !strings.EqualFold(remoteArch, localArch) {
		return fmt.Errorf("push strategy: local nvim is %s/%s but remote is %s/%s; they must match architectures (build/download a matching nvim binary and pass --nvim-bin, or use --strategy=install)",
			runtime.GOOS, runtime.GOARCH, remoteOS, remoteArch)
	}
	return nil
}
