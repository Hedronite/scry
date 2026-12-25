package outfile

import (
	"path/filepath"
	"testing"
)

func TestSyncDirMissingDirectoryErrors(t *testing.T) {
	if err := syncDir(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("syncDir on missing directory succeeded")
	}
}
