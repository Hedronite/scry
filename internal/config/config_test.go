package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hedronite/scry/internal/exitcode"
	"github.com/Hedronite/scry/internal/report"
)

const good = `
schema = "scry.config/v0"

[[cluster]]
alias = "lab-one"
kubeconfig = "/synthetic/lab-one.kubeconfig"
expected = "dark"
timeout = "2s"

[[cluster]]
alias = "lab-two"
kubeconfig = "/synthetic/lab-two.kubeconfig"
`

func TestParseGood(t *testing.T) {
	c, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Clusters) != 2 {
		t.Fatalf("clusters = %d", len(c.Clusters))
	}
	one, err := c.Lookup("lab-one")
	if err != nil || one.Expected != report.Dark || one.Timeout != 2*time.Second {
		t.Fatalf("lab-one = %+v, %v", one, err)
	}
	two, err := c.Lookup("lab-two")
	if err != nil {
		t.Fatalf("lab-two: %v", err)
	}
	if two.Expected != report.Light || two.Timeout != 5*time.Second {
		t.Fatalf("defaults wrong: %+v", two)
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"no schema":        "[[cluster]]\nalias='a'\nkubeconfig='/k'\n",
		"wrong schema":     "schema='scry.config/v1'\n",
		"unknown key":      "schema='scry.config/v0'\n[[cluster]]\nalias='a'\nkubeconfig='/k'\ntoken='secret'\n",
		"unknown top key":  "schema='scry.config/v0'\nserver='x'\n",
		"bad alias":        "schema='scry.config/v0'\n[[cluster]]\nalias='A_b'\nkubeconfig='/k'\n",
		"url alias":        "schema='scry.config/v0'\n[[cluster]]\nalias='https://h.example'\nkubeconfig='/k'\n",
		"missing path":     "schema='scry.config/v0'\n[[cluster]]\nalias='a'\n",
		"bad expected":     "schema='scry.config/v0'\n[[cluster]]\nalias='a'\nkubeconfig='/k'\nexpected='off'\n",
		"timeout too low":  "schema='scry.config/v0'\n[[cluster]]\nalias='a'\nkubeconfig='/k'\ntimeout='1ms'\n",
		"timeout too high": "schema='scry.config/v0'\n[[cluster]]\nalias='a'\nkubeconfig='/k'\ntimeout='5m'\n",
		"timeout garbage":  "schema='scry.config/v0'\n[[cluster]]\nalias='a'\nkubeconfig='/k'\ntimeout='soon'\n",
		"duplicate alias":  "schema='scry.config/v0'\n[[cluster]]\nalias='a'\nkubeconfig='/k'\n[[cluster]]\nalias='a'\nkubeconfig='/j'\n",
		"not toml":         "this is = = not toml",
		"oversize":         "schema='scry.config/v0'\n#" + strings.Repeat("x", maxFileBytes),
	}
	for name, in := range cases {
		_, err := Parse([]byte(in))
		if err == nil {
			t.Errorf("%s: accepted, want rejection", name)
			continue
		}
		if !errors.Is(err, &exitcode.Error{Reason: exitcode.ConfigInvalid}) || exitcode.CodeOf(err) != exitcode.Config {
			t.Errorf("%s: err = %v, want config_invalid / exit 3", name, err)
		}
	}
}

// TestErrorsDoNotEchoContent: a secret-looking value in a rejected file must
// not appear in the error text.
func TestErrorsDoNotEchoContent(t *testing.T) {
	for _, in := range []string{
		"schema='scry.config/v0'\n[[cluster]]\nalias='a'\nkubeconfig='/k'\ntoken='SECRETVALUE123'\n",
		"x = 'SECRETVALUE123' = =",
	} {
		_, err := Parse([]byte(in))
		e, ok := exitcode.Of(err)
		if !ok || exitcode.CodeOf(err) != exitcode.Config {
			t.Fatalf("err = %v, want a typed config error", err)
		}
		if strings.Contains(e.Message, "SECRETVALUE123") {
			t.Fatalf("message leaks content: %q", e.Message)
		}
	}
}

func TestLoadMissingFileHidesPath(t *testing.T) {
	p := filepath.Join(t.TempDir(), "private-name.toml")
	_, err := Load(p)
	e, ok := exitcode.Of(err)
	if !ok || exitcode.CodeOf(err) != exitcode.Config {
		t.Fatalf("err = %v, want a typed config error", err)
	}
	if strings.Contains(e.Message, "private-name") {
		t.Fatalf("message leaks the path: %q", e.Message)
	}
}

func TestLoadFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml")
	if err := os.WriteFile(p, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSizeBoundary(t *testing.T) {
	head := "schema = \"scry.config/v0\"\n"
	maxBody := head + strings.Repeat("\n", maxFileBytes-len(head))
	maxPath := filepath.Join(t.TempDir(), "max.toml")
	if err := os.WriteFile(maxPath, []byte(maxBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(maxPath); err != nil {
		t.Fatalf("valid file at maxFileBytes was rejected: %v", err)
	}
	overPath := filepath.Join(t.TempDir(), "over.toml")
	if err := os.WriteFile(overPath, []byte(maxBody+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(overPath); err == nil {
		t.Fatal("oversize config file accepted")
	}
}

func TestLookupMissingListsAliases(t *testing.T) {
	c, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Lookup("nope")
	e, ok := exitcode.Of(err)
	if !ok || len(e.Available) != 2 {
		t.Fatalf("err = %v", err)
	}
}

func TestDeclaration(t *testing.T) {
	const head = "schema='scry.config/v0'\n"
	hex := strings.Repeat("0123456789abcdef", 4)
	if c, err := Parse([]byte(head)); err != nil || c.Declaration != nil {
		t.Fatalf("absent: %+v %v", c, err)
	}
	if c, err := Parse([]byte(head + "declaration='sha256:" + hex + "'\n")); err != nil || c.Declaration == nil || *c.Declaration != "sha256:"+hex {
		t.Fatalf("digest: %+v %v", c, err)
	}
	for _, value := range []string{
		"''", "'null'", "null", "7", "true", "['sha256:" + hex + "']", "'" + hex + "'", "'sha1:" + hex + "'",
		"'sha256:" + hex[1:] + "'", "'sha256:" + hex + "0'", "'sha256:" + strings.ToUpper(hex) + "'",
		"' sha256:" + hex + "'", "\"sha256:" + hex + "\\n\"",
	} {
		_, err := Parse([]byte(head + "declaration=" + value + "\n"))
		if err == nil || exitcode.CodeOf(err) != exitcode.Config {
			t.Errorf("declaration=%s: err = %v, want exit 3", value, err)
		}
	}
}

// Keys are exact: the decoder alone would match them without regard to case.
func TestKeysAreCaseSensitive(t *testing.T) {
	const head = "schema='scry.config/v0'\n"
	const entry = "alias='a'\nkubeconfig='/k'\n"
	for name, in := range map[string]string{
		"top schema":      "SCHEMA='scry.config/v0'\n",
		"top declaration": head + "Declaration='sha256:" + strings.Repeat("a", 64) + "'\n",
		"table name":      head + "[[Cluster]]\n" + entry,
		"entry key":       head + "[[cluster]]\nALIAS='a'\nkubeconfig='/k'\n",
		"override":        head + "[[cluster]]\n" + entry + "Alias='b'\n",
		"inline table":    head + "cluster=[{Alias='a', kubeconfig='/k'}]\n",
		"dotted":          head + "cluster.Alias='a'\n",
		"single table":    head + "[cluster]\n" + entry,
		"nested":          head + "[[cluster]]\n" + entry + "[cluster.extra]\nx=1\n",
	} {
		if _, err := Parse([]byte(in)); err == nil || exitcode.CodeOf(err) != exitcode.Config {
			t.Errorf("%s: err = %v, want exit 3", name, err)
		}
	}
	if c, err := Parse([]byte(head + "cluster=[{alias='a', kubeconfig='/k'}]\n")); err != nil || len(c.Clusters) != 1 {
		t.Fatalf("an inline array of exact keys is valid TOML for the same value: %+v %v", c, err)
	}
}

func TestExactKeysEdgeCases(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		want bool
	}{
		"invalid toml":        {body: "x = = =", want: false},
		"unknown top key":     {body: "schema = \"scry.config/v0\"\nextra = 1\n", want: false},
		"no clusters":         {body: "schema = \"scry.config/v0\"\n", want: true},
		"non-slice cluster":   {body: "schema = \"scry.config/v0\"\ncluster = \"nope\"\n", want: false},
		"non-table cluster":   {body: "schema = \"scry.config/v0\"\ncluster = [1]\n", want: false},
		"unknown cluster key": {body: "schema = \"scry.config/v0\"\ncluster = [{alias = \"a\", extra = 1}]\n", want: false},
		"valid cluster":       {body: "schema = \"scry.config/v0\"\ncluster = [{alias = \"a\", kubeconfig = \"/k\"}]\n", want: true},
	} {
		if got := exactKeys([]byte(tc.body)); got != tc.want {
			t.Errorf("%s: exactKeys = %v, want %v", name, got, tc.want)
		}
	}
}
