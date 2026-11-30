package nvimsetup

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// fakeTransport.Home() returns "", so RemoteBase falls back to /root.
const remoteBase = "/root/.rnvim"

func TestEnsure_UnknownStrategy(t *testing.T) {
	_, err := Ensure(&fakeTransport{}, Options{Strategy: "bogus"})
	if err == nil || !strings.Contains(err.Error(), "unknown strategy") {
		t.Fatalf("err = %v, want an unknown-strategy error", err)
	}
}

func TestEnsure_InstallStrategy_FailsWithoutFallback(t *testing.T) {
	installErr := errors.New("apt-get: no network")
	fake := &fakeTransport{runFunc: func(string) (string, error) { return "", installErr }}

	_, err := Ensure(fake, Options{Strategy: "install"})
	if err == nil || !errors.Is(err, installErr) {
		t.Fatalf("err = %v, want it to wrap %v", err, installErr)
	}
}

func TestEnsure_AutoStrategy_FallsBackToPush(t *testing.T) {
	fake := &fakeTransport{
		// Only the install script should fail; push()'s own "chmod +x" call
		// (via the same Run method) must still succeed.
		runFunc: func(script string) (string, error) {
			if strings.Contains(script, "apt-get") {
				return "", errors.New("no supported package manager")
			}
			return defaultRun(script)
		},
		unameOS:   unameOS[runtime.GOOS],
		unameArch: unameArch[runtime.GOARCH],
	}

	dir := t.TempDir()
	nvimBin := writeFakeNvimInstall(t, dir)

	res, err := Ensure(fake, Options{Strategy: "auto", LocalNvimBin: nvimBin})
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if res.Exec != remoteBase+"/bin/nvim" {
		t.Fatalf("Exec = %q, want the pushed binary path", res.Exec)
	}
}

func TestCheckArchMatch(t *testing.T) {
	t.Run("match", func(t *testing.T) {
		fake := &fakeTransport{unameOS: unameOS[runtime.GOOS], unameArch: unameArch[runtime.GOARCH]}
		if err := checkArchMatch(fake); err != nil {
			t.Fatalf("checkArchMatch: %v", err)
		}
	})

	t.Run("mismatch", func(t *testing.T) {
		fake := &fakeTransport{unameOS: "Plan9", unameArch: "mips"}
		err := checkArchMatch(fake)
		if err == nil || !strings.Contains(err.Error(), "must match architectures") {
			t.Fatalf("err = %v, want an architecture-mismatch error", err)
		}
	})

	t.Run("uname failure", func(t *testing.T) {
		fake := &fakeTransport{unameErr: errors.New("no such command: uname")}
		if err := checkArchMatch(fake); err == nil {
			t.Fatal("expected an error when Uname fails")
		}
	})
}

func TestPush_NoRuntimeDir(t *testing.T) {
	fake := &fakeTransport{unameOS: unameOS[runtime.GOOS], unameArch: unameArch[runtime.GOARCH]}

	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	nvimBin := filepath.Join(binDir, "nvim")
	if err := os.WriteFile(nvimBin, []byte("#!/bin/sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	// no sibling <dir>/share/nvim, so push should refuse.

	_, err := push(fake, Options{LocalNvimBin: nvimBin})
	if err == nil || !strings.Contains(err.Error(), "runtime dir") {
		t.Fatalf("err = %v, want a runtime-dir-not-found error", err)
	}
}

func TestPush_Success(t *testing.T) {
	fake := &fakeTransport{unameOS: unameOS[runtime.GOOS], unameArch: unameArch[runtime.GOARCH]}
	dir := t.TempDir()
	nvimBin := writeFakeNvimInstall(t, dir)

	configDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDir, "init.lua"), []byte("-- sentinel"), 0o644); err != nil {
		t.Fatal(err)
	}

	var copied []string
	fake.copyFunc = func(local, remote string) error {
		copied = append(copied, local+" -> "+remote)
		return nil
	}

	res, err := push(fake, Options{LocalNvimBin: nvimBin, LocalConfig: configDir})
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if res.Exec != remoteBase+"/bin/nvim" {
		t.Errorf("Exec = %q, want %q", res.Exec, remoteBase+"/bin/nvim")
	}
	if want := map[string]string{"NVIM_APPNAME": "rnvim"}; !maps.Equal(res.Env, want) {
		t.Errorf("Env = %v, want %v (no VIMRUNTIME/XDG_* leaking to child processes)", res.Env, want)
	}
	if want := []string{"-u", fakeConfigDir + "/init.lua"}; !slices.Equal(res.Args, want) {
		t.Errorf("Args = %q, want %q", res.Args, want)
	}
	if len(copied) != 3 {
		t.Fatalf("CopyTo called %d times, want 3 (binary, runtime, config): %v", len(copied), copied)
	}
}

// writeFakeNvimInstall creates <dir>/bin/nvim and <dir>/share/nvim/runtime,
// mimicking the layout push() expects next to a real nvim binary.
func writeFakeNvimInstall(t *testing.T, dir string) string {
	t.Helper()
	binDir := filepath.Join(dir, "bin")
	runtimeDir := filepath.Join(dir, "share", "nvim", "runtime")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	nvimBin := filepath.Join(binDir, "nvim")
	if err := os.WriteFile(nvimBin, []byte("#!/bin/sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, "marker.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return nvimBin
}

func TestRemoteBase(t *testing.T) {
	if got := RemoteBase(&fakeTransport{homeOut: "/home/dev"}); got != "/home/dev/.rnvim" {
		t.Errorf("RemoteBase = %q, want /home/dev/.rnvim", got)
	}
	if got := RemoteBase(&fakeTransport{homeErr: errors.New("boom")}); got != "/root/.rnvim" {
		t.Errorf("RemoteBase on Home error = %q, want /root/.rnvim", got)
	}
}

func TestCheckVersion(t *testing.T) {
	for out, ok := range map[string]bool{
		"NVIM v0.10.0\nBuild type: Release": true,
		"NVIM v0.9.5":                       true,
		"NVIM v1.0.0":                       true,
		"NVIM v0.8.3":                       false,
		"NVIM v0.7.2":                       false,
		"sh: nvim: not found":               false,
	} {
		if err := checkVersion(out); (err == nil) != ok {
			t.Errorf("checkVersion(%q) = %v, want ok=%v", out, err, ok)
		}
	}
}

func TestConfigure_NoConfigUsesNORC(t *testing.T) {
	res, err := configure(&fakeTransport{}, "nvim", "")
	if err != nil {
		t.Fatalf("configure: %v", err)
	}
	if got := res.Command("file.txt"); !slices.Equal(got, []string{"nvim", "-u", "NORC", "file.txt"}) {
		t.Errorf("Command = %q", got)
	}
}

func TestConfigure_MissingLocalConfigSkipsCopy(t *testing.T) {
	fake := &fakeTransport{copyFunc: func(l, r string) error { t.Errorf("unexpected CopyTo(%q, %q)", l, r); return nil }}
	if _, err := configure(fake, "nvim", filepath.Join(t.TempDir(), "nope")); err != nil {
		t.Fatalf("configure: %v", err)
	}
}

func TestConfigure_ClearsOldConfigBeforeCopy(t *testing.T) {
	var calls []string
	fake := &fakeTransport{
		runFunc:  func(s string) (string, error) { calls = append(calls, "run: "+s); return defaultRun(s) },
		copyFunc: func(l, r string) error { calls = append(calls, "copy: "+r); return nil },
	}
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "init.vim"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := configure(fake, "nvim", local)
	if err != nil {
		t.Fatalf("configure: %v", err)
	}
	want := []string{
		"run: 'nvim' --version",
		`run: printf '%s' "${XDG_CONFIG_HOME:-$HOME/.config}/rnvim"`,
		"run: rm -rf '" + fakeConfigDir + "'",
		"copy: " + fakeConfigDir,
	}
	if !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	if want := []string{"-u", fakeConfigDir + "/init.vim"}; !slices.Equal(res.Args, want) {
		t.Errorf("Args = %q, want %q", res.Args, want)
	}
}

func TestConfigure_CopyErrorPropagates(t *testing.T) {
	copyErr := errors.New("disk full")
	fake := &fakeTransport{copyFunc: func(string, string) error { return copyErr }}
	if _, err := configure(fake, "nvim", t.TempDir()); !errors.Is(err, copyErr) {
		t.Fatalf("err = %v, want it to wrap %v", err, copyErr)
	}
}

func TestEnsure_AutoStrategy_TooOldNvimFallsBackToPush(t *testing.T) {
	fake := &fakeTransport{
		runFunc: func(script string) (string, error) {
			if script == "'nvim' --version" {
				return "NVIM v0.7.2", nil
			}
			return defaultRun(script)
		},
		unameOS:   unameOS[runtime.GOOS],
		unameArch: unameArch[runtime.GOARCH],
	}
	if _, err := Ensure(fake, Options{Strategy: "install"}); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Fatalf("install err = %v, want a too-old error", err)
	}
	res, err := Ensure(fake, Options{Strategy: "auto", LocalNvimBin: writeFakeNvimInstall(t, t.TempDir())})
	if err != nil {
		t.Fatalf("auto: %v", err)
	}
	if res.Exec != remoteBase+"/bin/nvim" {
		t.Errorf("Exec = %q, want the pushed binary", res.Exec)
	}
}

func TestEnsure_InstallStrategy_UsesAppName(t *testing.T) {
	res, err := Ensure(&fakeTransport{}, Options{Strategy: "install"})
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if res.Exec != "nvim" || res.Env["NVIM_APPNAME"] != "rnvim" {
		t.Errorf("Exec = %q, Env = %v", res.Exec, res.Env)
	}
}
