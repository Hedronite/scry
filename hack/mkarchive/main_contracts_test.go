package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMainExitsNonZeroOnBadFlag(t *testing.T) {
	oldArgs := os.Args
	oldExit := exit
	code := 0
	os.Args = []string{"mkarchive", "-unknown-flag"}
	exit = func(c int) { code = c }
	t.Cleanup(func() {
		os.Args = oldArgs
		exit = oldExit
	})
	main()
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

func TestZeroMtimeAccepted(t *testing.T) {
	d := inputs(t)
	out := filepath.Join(d, "zero.tar.gz")
	args := []string{"-out", out, "-dir", "x", "-mtime", "0", "a=" + filepath.Join(d, "bin")}
	if err := run(args); err != nil {
		t.Fatalf("run with -mtime 0 failed: %v", err)
	}
}
