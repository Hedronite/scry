package config

import (
	"strings"
	"testing"
	"time"

	"github.com/Hedronite/scry/internal/exitcode"
)

func TestParseClusterIndexMessages(t *testing.T) {
	_, err := Parse([]byte("schema = \"scry.config/v0\"\n[[cluster]]\nalias = \"BAD\"\nkubeconfig = \"/k\"\n"))
	e, ok := exitcode.Of(err)
	if !ok || !strings.Contains(e.Message, "cluster #1") {
		t.Fatalf("bad first cluster err = %v, want cluster #1", err)
	}
	dup := "schema = \"scry.config/v0\"\n[[cluster]]\nalias = \"a\"\nkubeconfig = \"/k\"\n[[cluster]]\nalias = \"a\"\nkubeconfig = \"/k2\"\n"
	_, err = Parse([]byte(dup))
	e, ok = exitcode.Of(err)
	if !ok || !strings.Contains(e.Message, "cluster #2") {
		t.Fatalf("duplicate cluster err = %v, want cluster #2", err)
	}
}

func TestTimeoutBoundaries(t *testing.T) {
	for name, tc := range map[string]struct {
		raw  string
		want time.Duration
	}{
		"min": {raw: "100ms", want: minTimeout},
		"max": {raw: "60s", want: maxTimeout},
	} {
		doc := "schema = \"scry.config/v0\"\n[[cluster]]\nalias = \"a\"\nkubeconfig = \"/k\"\ntimeout = \"" + tc.raw + "\"\n"
		cfg, err := Parse([]byte(doc))
		if err != nil {
			t.Fatalf("%s (%s): unexpected error: %v", name, tc.raw, err)
		}
		if cfg.Clusters[0].Timeout != tc.want {
			t.Errorf("%s: timeout = %s, want %s", name, cfg.Clusters[0].Timeout, tc.want)
		}
	}
}
