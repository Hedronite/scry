package outfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A directory fsync failure after the rename leaves the new file in place and
// reports ErrDirSync, so callers can tell "written, durability unconfirmed"
// from "not written". No path or OS text reaches the message.
func TestDirSyncFailureAfterRenameIsTypedAndTheFileIsInPlace(t *testing.T) {
	cause := errors.New("input/output error")
	old := syncDir
	syncDir = func(string) error {
		return &os.PathError{Op: "fsync", Path: "/secret/dir", Err: cause}
	}
	t.Cleanup(func() { syncDir = old })

	dir := t.TempDir()
	path := filepath.Join(dir, "status.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Write(path, []byte("new"))
	if !errors.Is(err, ErrDirSync) {
		t.Fatalf("err = %v, want ErrDirSync", err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("err = %v, want the scrubbed cause preserved", err)
	}
	if _, ok := errors.AsType[*os.PathError](err); ok {
		t.Fatalf("error carries a pathful PathError: %v", err)
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != "new" {
		t.Fatalf("file = %q, want the new content in place", got)
	}
	es, readDirErr := os.ReadDir(dir)
	if readDirErr != nil {
		t.Fatal(readDirErr)
	}
	if len(es) != 1 {
		t.Fatalf("directory holds %d entries, want 1 (no temp file)", len(es))
	}
}

// Failures before the rename are not ErrDirSync.
func TestEarlierFailuresAreNotDirSync(t *testing.T) {
	err := Write(filepath.Join(t.TempDir(), "absent", "status.json"), []byte("x"))
	if err == nil || errors.Is(err, ErrDirSync) {
		t.Fatalf("err = %v, want a plain write failure", err)
	}
}
