// Package e2e runs the built rnvim binary against real containers, passing
// nvim args after "--" to run a headless probe instead of an interactive UI.
package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

var rnvimBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "rnvim-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	rnvimBin = filepath.Join(dir, "rnvim")
	if runtime.GOOS == "windows" {
		rnvimBin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", rnvimBin, "..").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
