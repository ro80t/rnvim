// Package devcontainer drives the official `devcontainer` CLI
// (@devcontainers/cli) to bring up a dev container without modifying its
// devcontainer.json, then provisions and attaches nvim exactly like a plain
// docker target.
package devcontainer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ro80t/rnvim/internal/nvimsetup"
	"github.com/ro80t/rnvim/internal/transport"
)

// devcontainerCommand resolves `devcontainer` and, if it's an npm-generated
// shim (.cmd/.ps1/sh, all forwarding to the same node_modules layout),
// invokes its underlying devcontainer.js via node directly instead of the
// shim. On Windows the .cmd shim has been observed to fail outright when
// rnvim itself is run from git-bash/MSYS2 (its own internal relaunch breaks
// across that process boundary) despite working fine from cmd.exe/
// PowerShell; calling node directly skips the shim and behaves the same
// everywhere. Anything installed a different way (a standalone binary, a
// dev checkout) just runs as before.
func devcontainerCommand(args ...string) (*exec.Cmd, error) {
	binPath, err := exec.LookPath("devcontainer")
	if err != nil {
		return nil, err
	}
	jsPath := filepath.Join(filepath.Dir(binPath), "node_modules", "@devcontainers", "cli", "devcontainer.js")
	if nodePath, err := exec.LookPath("node"); err == nil {
		if _, err := os.Stat(jsPath); err == nil {
			return exec.Command(nodePath, append([]string{jsPath}, args...)...), nil
		}
	}
	return exec.Command(binPath, args...), nil
}

// Connect brings up the devcontainer for workspace (adding feature via
// --additional-features when non-empty) and attaches nvim provisioned per opt.
func Connect(workspace, feature string, opt nvimsetup.Options) error {
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		return err
	}

	containerID, err := upAndGetContainerID(wsAbs, feature)
	if err != nil {
		return fmt.Errorf("devcontainer up: %w (is @devcontainers/cli installed? try: npm i -g @devcontainers/cli)", err)
	}

	ct := transport.NewContainerTransport("docker", containerID)
	res, err := nvimsetup.Ensure(ct, opt)
	if err != nil {
		return err
	}
	return ct.RunInteractive(res.Env, res.Exec)
}

// upAndGetContainerID runs `devcontainer up` and parses the container id
// out of its JSON result line.
func upAndGetContainerID(wsAbs, feature string) (string, error) {
	args := []string{"up", "--workspace-folder", wsAbs, "--log-format", "json"}
	if feature != "" {
		features, err := json.Marshal(map[string]struct{}{feature: {}})
		if err != nil {
			return "", err
		}
		args = append(args, "--additional-features", string(features))
	}
	cmd, err := devcontainerCommand(args...)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &out)
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	for _, line := range slices.Backward(lines) {
		var result struct {
			ContainerID string `json:"containerId"`
		}
		if err := json.Unmarshal([]byte(line), &result); err == nil && result.ContainerID != "" {
			return result.ContainerID, nil
		}
	}
	return "", fmt.Errorf("could not determine container id from devcontainer up output")
}
