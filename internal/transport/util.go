package transport

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// path.Dir, not filepath.Dir: the target is always posix regardless of the
// local OS (e.g. a Windows host still needs "/" parent-dir logic here).
func parentDir(p string) string {
	return path.Dir(p)
}

// ssh has no argv-exec like docker/podman: everything ships as one
// command string, so env exports and args are shell-quoted and joined here.
func buildRemoteCommand(env map[string]string, args []string) string {
	var sb strings.Builder
	for k, v := range env {
		// export's left-hand side must be a bare identifier, so it can't be
		// shell-quoted like a value; reject anything else instead of risking
		// an env key that breaks out of the export statement.
		if !envKeyPattern.MatchString(k) {
			panic(fmt.Sprintf("transport: invalid env var name %q", k))
		}
		fmt.Fprintf(&sb, "export %s=%s; ", k, shQuote(v))
	}
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = shQuote(a)
	}
	sb.WriteString(strings.Join(parts, " "))
	return sb.String()
}

// Captures stdout/stderr separately, not combined: ssh's "Warning:
// Permanently added ... to the list of known hosts" on stderr once
// corrupted Home/Uname's stdout parsing. Stderr is folded into the error
// on failure.
func runCapture(cmd *exec.Cmd) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return stdout.String(), fmt.Errorf("%w: %s", err, msg)
		}
		return stdout.String(), err
	}
	return stdout.String(), nil
}

// copyDereferenced copies src to dst, replacing symlinks with what they
// point to and skipping dangling ones.
// ponytail: no symlink-loop detection; a dir link to its own ancestor recurses forever.
func copyDereferenced(src, dst string) error {
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	}
	if err := os.Mkdir(dst, fi.Mode().Perm()|0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		err := copyDereferenced(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()))
		if err != nil && !(e.Type()&fs.ModeSymlink != 0 && errors.Is(err, fs.ErrNotExist)) {
			return err
		}
	}
	return nil
}

// stdinIsTerminal gates "exec -t": docker/podman refuse -t when stdin isn't
// a TTY, which is the case when rnvim is scripted (e.g. the e2e tests).
func stdinIsTerminal() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
