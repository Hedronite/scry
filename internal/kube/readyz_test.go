package kube

import (
	"net/http"
	"testing"

	"github.com/Hedronite/scry/internal/report"
)

func TestParseReadyzSummaryCorroboration(t *testing.T) {
	passingCheckFailingSummary := parseReadyz(http.StatusOK, []byte("[+]etcd ok\nreadyz check failed\n"))
	if passingCheckFailingSummary.Mode != report.ModeVerbose || passingCheckFailingSummary.OK {
		t.Fatalf("got %+v, want verbose OK=false", passingCheckFailingSummary)
	}
	failingCheckPassingSummary := parseReadyz(http.StatusOK, []byte("[-]etcd failed: timeout\nreadyz check passed\n"))
	if failingCheckPassingSummary.Mode != report.ModeVerbose || failingCheckPassingSummary.OK {
		t.Fatalf("got %+v, want verbose OK=false", failingCheckPassingSummary)
	}
}
