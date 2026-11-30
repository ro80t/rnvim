package e2e

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ro80t/rnvim/internal/dockertest"
)

func TestDocker(t *testing.T) {
	dockertest.RequireDocker(t)
	id := dockertest.RunContainer(t, "docker", []string{"-e", "VIMINIT=let g:viminit = 1"}, "alpine:3.20", "sleep", "600")
	if out, err := exec.Command("docker", "exec", id, "sh", "-c", "apk add -q git && "+polluteSystem+polluteHome).CombinedOutput(); err != nil {
		t.Fatalf("prepare container: %v\n%s", err, out)
	}

	p := runProbe(t, "connect", "docker", id, "--strategy", "install", "--config", localConfig(t))
	checkIsolation(t, p)

	out, err := exec.Command("docker", "exec", id, "cat", "/root/.config/nvim/init.vim").Output()
	if err != nil || strings.TrimSpace(string(out)) != "let g:theirs = 1" {
		t.Errorf("target's ~/.config/nvim/init.vim changed: %q, %v", out, err)
	}
}
