package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// probe is what the headless nvim reports about its own environment.
type probe struct {
	Mine     bool   `json:"mine"`
	Theirs   bool   `json:"theirs"`
	Sysinit  bool   `json:"sysinit"`
	Site     bool   `json:"site"`
	Viminit  bool   `json:"viminit"`
	GitUser  string `json:"git_user"`
	ChildXDG string `json:"child_xdg"`
	Whoami   string `json:"whoami"`
	Cwd      string `json:"cwd"`
	Hostname string `json:"hostname"`
	Owner    string `json:"owner"`
}

const marker = "RNVIM_E2E"

const probeLua = `lua local function sh(c) return vim.trim(vim.fn.system(c)) end
vim.fn.writefile({"x"}, "rnvim-e2e-written.txt")
io.stdout:write("` + marker + `" .. vim.json.encode({
  mine = vim.g.rnvim_e2e_mine == 1, theirs = vim.g.theirs == 1, sysinit = vim.g.sysinit == 1,
  site = vim.g.site == 1, viminit = vim.g.viminit == 1,
  git_user = sh("git config user.name"), child_xdg = sh("printenv XDG_CONFIG_HOME"),
  whoami = sh("whoami"), cwd = vim.fn.getcwd(), hostname = sh("hostname"),
  owner = sh("stat -c %U rnvim-e2e-written.txt"),
}) .. "` + marker + `")`

// runProbe runs `rnvim <args> -- --headless +<probe> +qa` and decodes the probe.
func runProbe(t *testing.T, args ...string) probe {
	t.Helper()
	args = append(args, "--", "--headless", "+"+probeLua, "+qa")
	cmd := exec.Command(rnvimBin, args...)
	cmd.Stdin = strings.NewReader("") // not a TTY, so rnvim must not ask for exec -t
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("rnvim %s: %v\n%s", strings.Join(args[:2], " "), err, out)
	}
	parts := strings.Split(string(out), marker)
	if len(parts) < 3 {
		t.Fatalf("no probe output from nvim:\n%s", out)
	}
	var p probe
	if err := json.Unmarshal([]byte(parts[1]), &p); err != nil {
		t.Fatalf("decode probe %q: %v", parts[1], err)
	}
	return p
}

func localConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte("vim.g.rnvim_e2e_mine = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}
