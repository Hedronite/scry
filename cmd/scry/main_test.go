package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), []string{"version"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, stderr = %q", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "scry ") {
		t.Fatalf("stdout = %q, want version line", out.String())
	}
	if errOut.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", errOut.String())
	}
}

func TestRunUsageError(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), []string{"--definitely-not-a-flag"}, &out, &errOut)
	if code != 8 {
		t.Fatalf("code = %d, want 8", code)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if !strings.Contains(errOut.String(), "try 'scry --help'") {
		t.Fatalf("stderr = %q, want help hint", errOut.String())
	}
}

func TestMainUsesExitSeam(t *testing.T) {
	oldArgs, oldExit := os.Args, exit
	t.Cleanup(func() {
		os.Args = oldArgs
		exit = oldExit
	})
	got := -1
	exit = func(code int) { got = code }
	os.Args = []string{"scry", "version"}
	main()
	if got != 0 {
		t.Fatalf("exit code = %d, want 0", got)
	}
}
