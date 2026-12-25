package cli

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/Hedronite/scry/internal/kube"
	"github.com/Hedronite/scry/internal/report"
)

func TestCommonValidateValidForBoundary(t *testing.T) {
	c := &Common{ValidFor: 1}
	if err := c.Validate(); err != nil {
		t.Fatalf("ValidFor=1 rejected: %v", err)
	}
	c.ValidFor = 0
	if err := c.Validate(); err == nil {
		t.Fatal("ValidFor=0 accepted")
	}
}

func TestCurrentVersionFromBuildInfo(t *testing.T) {
	oldCommit := commit
	oldRead := readBuildInfo
	commit = ""
	t.Cleanup(func() {
		commit = oldCommit
		readBuildInfo = oldRead
	})

	for name, tc := range map[string]struct {
		settings []debug.BuildSetting
		want     string
	}{
		"unrelated key":   {settings: []debug.BuildSetting{{Key: "vcs.modified", Value: "true"}}, want: "unknown"},
		"empty revision":  {settings: []debug.BuildSetting{{Key: "vcs.revision", Value: ""}}, want: "unknown"},
		"exact 12 chars":  {settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789ab"}}, want: "0123456789ab"},
		"truncated to 12": {settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef"}}, want: "0123456789ab"},
	} {
		readBuildInfo = func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Settings: tc.settings}, true
		}
		if got := CurrentVersion().Commit; got != tc.want {
			t.Errorf("%s: commit = %q, want %q", name, got, tc.want)
		}
	}
}

func TestClusterOfExpected(t *testing.T) {
	if got := clusterOf(kube.Options{Expected: report.Dark}).Expected; got != report.Dark {
		t.Fatalf("expected dark got %q", got)
	}
	if got := clusterOf(kube.Options{Expected: report.Light}).Expected; got != report.Light {
		t.Fatalf("expected light got %q", got)
	}
}

func TestSamePathAndRelativeSymlink(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	if err := os.WriteFile(a, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !samePath(a, a) {
		t.Fatal("samePath(a, a) = false, want true")
	}
	if samePath(a, b) {
		t.Fatal("samePath(a, b) = true, want false")
	}
	hard := filepath.Join(dir, "hardlink")
	if err := os.Link(a, hard); err != nil {
		t.Fatal(err)
	}
	if !samePath(a, hard) {
		t.Fatal("samePath(a, hardlink) = false, want true")
	}
	link := filepath.Join(dir, "dangling")
	if err := os.Symlink("missing-target", link); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing-target")
	if !samePath(link, missing) {
		t.Fatalf("samePath(%q, %q) = false, want true", link, missing)
	}
	if samePath(a, missing) {
		t.Fatalf("samePath(%q, %q) = true, want false", a, missing)
	}
}
