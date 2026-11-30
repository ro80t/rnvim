package devcontainer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ro80t/rnvim/internal/dockertest"
)

// TestUpAndGetContainerID_Docker drives a real `devcontainer up` (requires
// the @devcontainers/cli `devcontainer` binary) and checks that we can
// parse a live container id out of its output. The final interactive nvim
// attach (Connect's last step) needs a real TTY and isn't covered here.
func TestUpAndGetContainerID_Docker(t *testing.T) {
	dockertest.RequireDocker(t)
	dockertest.RequireBin(t, "devcontainer")

	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, ".devcontainer"))
	jsonPath := filepath.Join(dir, ".devcontainer", "devcontainer.json")
	const original = `{"image": "mcr.microsoft.com/devcontainers/base:debian"}`
	mustWrite(t, jsonPath, original)

	up, err := upAndGetContainerID(dir, "ghcr.io/devcontainers-extra/features/neovim-apt-get:1")
	if err != nil {
		t.Fatalf("upAndGetContainerID: %v", err)
	}
	id := up.ContainerID
	if id == "" {
		t.Fatal("got an empty container id")
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })

	out, err := exec.Command("docker", "inspect", "-f", "{{.State.Running}}", id).Output()
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		t.Fatalf("container %s is not running: out=%q err=%v", id, out, err)
	}
	if up.RemoteUser != "vscode" || !strings.HasPrefix(up.RemoteWorkspaceFolder, "/workspaces/") {
		t.Errorf("remoteUser=%q remoteWorkspaceFolder=%q, want vscode and /workspaces/...", up.RemoteUser, up.RemoteWorkspaceFolder)
	}
	if out, err := exec.Command("docker", "exec", id, "sh", "-lc", "command -v nvim").CombinedOutput(); err != nil {
		t.Errorf("nvim not installed by --additional-features: %v\n%s", err, out)
	}
	if got, _ := os.ReadFile(jsonPath); string(got) != original {
		t.Errorf("devcontainer.json was modified:\n%s", got)
	}
}
