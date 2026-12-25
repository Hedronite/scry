package report

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestClampMessageControlCharsAndLimit(t *testing.T) {
	if got := clampMessage("a\x1fb\x7fc d"); got != "a b c d" {
		t.Fatalf("clampMessage = %q, want %q", got, "a b c d")
	}
	if got := clampMessage(strings.Repeat("x", maxErrorLen+10)); len(got) != maxErrorLen {
		t.Fatalf("clampMessage len = %d, want %d", len(got), maxErrorLen)
	}
}

func TestTimestampUnmarshalErrors(t *testing.T) {
	var ts Timestamp
	if err := ts.UnmarshalJSON([]byte("123")); err == nil {
		t.Fatal("expected error for non-string JSON timestamp")
	}
	if err := ts.UnmarshalJSON([]byte(`"not-a-timestamp"`)); err == nil {
		t.Fatal("expected error for invalid timestamp layout")
	}
}

func TestDocumentMarshalNilReadyzChecks(t *testing.T) {
	doc := Document{
		Schema:      SchemaV0,
		GeneratedAt: Timestamp{time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)},
		Cluster:     Cluster{Alias: "lab", Expected: Light},
		Apiserver:   Apiserver{Result: Up},
		Observed:    true,
		Severity:    Green,
		Readyz:      &Readyz{Mode: ModeAggregate, OK: true, Checks: nil},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"checks":[]`) {
		t.Fatalf("marshaled readyz missing empty checks slice: %s", b)
	}
}

func TestReadyzLineCountsFailedChecks(t *testing.T) {
	got := readyzLine(Readyz{
		Mode:   ModeVerbose,
		OK:     false,
		Checks: []Check{{Name: "a", OK: false}, {Name: "b", OK: true}, {Name: "c", OK: false}},
	})
	if got != "verbose, FAILED, 2 of 3 checks failed" {
		t.Fatalf("readyzLine = %q, want 2 of 3 checks failed", got)
	}
}
