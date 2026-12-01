package transport

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ContainerTransport talks to a docker or podman container. The two CLIs
// share the same exec/cp surface, so one implementation covers both.
type ContainerTransport struct {
	Bin       string // "docker" or "podman"
	Container string
	User      string // exec user; "" = the image's default
	Workdir   string // interactive session's cwd; "" = the image's default
}

func NewContainerTransport(bin, container string) *ContainerTransport {
	return &ContainerTransport{Bin: bin, Container: container}
}

func (c *ContainerTransport) execArgs(flags ...string) []string {
	args := []string{"exec"}
	if c.User != "" {
		args = append(args, "-u", c.User)
	}
	return append(args, flags...)
}

func (c *ContainerTransport) RunInteractive(env map[string]string, args ...string) error {
	cmdArgs := c.execArgs("-i")
	if stdinIsTerminal() {
		cmdArgs = append(cmdArgs, "-t")
	}
	if c.Workdir != "" {
		cmdArgs = append(cmdArgs, "-w", c.Workdir)
	}
	for k, v := range env {
		cmdArgs = append(cmdArgs, "-e", fmt.Sprintf("%s=%s", k, v))
	}
	cmdArgs = append(cmdArgs, c.Container)
	cmdArgs = append(cmdArgs, args...)
	cmd := exec.Command(c.Bin, cmdArgs...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func (c *ContainerTransport) Run(script string) (string, error) {
	return runCapture(exec.Command(c.Bin, append(c.execArgs(), c.Container, "sh", "-c", script)...))
}

func (c *ContainerTransport) CopyTo(localPath, remotePath string) error {
	if err := c.MkdirAll(parentDir(remotePath)); err != nil {
		return fmt.Errorf("mkdir -p %s: %w", parentDir(remotePath), err)
	}
	// docker cp copies symlinks as links, which dangle on the target (e.g. a
	// dotfiles-managed nvim config); scp -r follows them, so match that.
	staged, err := os.MkdirTemp("", "rnvim-cp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staged)
	src := filepath.Join(staged, filepath.Base(localPath))
	if err := copyDereferenced(localPath, src); err != nil {
		return err
	}
	cmd := exec.Command(c.Bin, "cp", src, c.Container+":"+remotePath)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if c.User == "" {
		return nil
	}
	// cp creates root-owned files, which a non-root exec user then can't
	// chmod or write into (e.g. lazy-lock.json in the copied config).
	chown := fmt.Sprintf(`chown -R "$(id -u %[1]s):$(id -g %[1]s)" %[2]s`, shQuote(c.User), shQuote(remotePath))
	_, err = runCapture(exec.Command(c.Bin, "exec", "-u", "root", c.Container, "sh", "-c", chown))
	return err
}

func (c *ContainerTransport) MkdirAll(remotePath string) error {
	_, err := c.Run("mkdir -p " + shQuote(remotePath))
	return err
}

func (c *ContainerTransport) Home() (string, error) {
	out, err := c.Run("echo $HOME")
	return strings.TrimSpace(out), err
}

func (c *ContainerTransport) Uname() (string, string, error) {
	out, err := c.Run("uname -s && uname -m")
	if err != nil {
		return "", "", err
	}
	f := strings.Fields(out)
	if len(f) < 2 {
		return "", "", fmt.Errorf("unexpected uname output: %q", out)
	}
	return f[0], f[1], nil
}
