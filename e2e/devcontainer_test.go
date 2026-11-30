package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ro80t/rnvim/internal/dockertest"
)

func TestDevcontainer(t *testing.T) {
	dockertest.RequireDocker(t)
	dockertest.RequireBin(t, "devcontainer")

	ws := t.TempDir()
	if err := os.Mkdir(filepath.Join(ws, ".devcontainer"), 0o755); err != nil {
		t.Fatal(err)
	}
	jsonPath := filepath.Join(ws, ".devcontainer", "devcontainer.json")
	devcontainerJSON := `{
  // comments must survive: rnvim never rewrites this file
  "image": "mcr.microsoft.com/devcontainers/base:alpine",
  "containerEnv": {"VIMINIT": "let g:viminit = 1"}
}`
	if err := os.WriteFile(jsonPath, []byte(devcontainerJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"connect", "devcontainer", ws, "--strategy", "install", "--config", localConfig(t)}

	// The first connect brings the container up; pollute it, then reconnect
	// (devcontainer up reuses the running container).
	id := runProbe(t, args...).Hostname
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	for user, script := range map[string]string{"root": polluteSystem, "vscode": polluteHome} {
		if out, err := exec.Command("docker", "exec", "-u", user, id, "sh", "-c", script).CombinedOutput(); err != nil {
			t.Fatalf("pollute as %s: %v\n%s", user, err, out)
		}
	}
	p := runProbe(t, args...)
	checkIsolation(t, p)

	if p.Whoami != "vscode" {
		t.Errorf("nvim runs as %q, want the devcontainer's remoteUser vscode", p.Whoami)
	}
	if want := "/workspaces/" + filepath.Base(ws); p.Cwd != want {
		t.Errorf("cwd = %q, want %q", p.Cwd, want)
	}
	if p.Owner != "vscode" {
		t.Errorf("file written from nvim is owned by %q, want vscode", p.Owner)
	}
	if got, _ := os.ReadFile(jsonPath); string(got) != devcontainerJSON {
		t.Errorf("devcontainer.json was modified:\n%s", got)
	}
}
