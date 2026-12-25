package kube

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"github.com/Hedronite/scry/internal/exitcode"
	"github.com/Hedronite/scry/internal/fakecluster"
	"github.com/Hedronite/scry/internal/report"
)

func TestClassifyTransportTraceAndConnectFailed(t *testing.T) {
	started := &dialTrace{}
	started.started.Store(true)
	if out := classifyTransportError(errors.New("generic"), started); out.result != report.Down {
		t.Fatalf("started-only trace result = %q, want down", out.result)
	}
	completed := &dialTrace{}
	completed.started.Store(true)
	completed.completed.Store(true)
	if out := classifyTransportError(errors.New("generic"), completed); out.result != report.Unknown {
		t.Fatalf("completed trace result = %q, want unknown", out.result)
	}
	if connectFailed(&net.OpError{Op: "read", Err: errors.New("eof")}) {
		t.Fatal("read OpError classified as connect failure")
	}
	if !connectFailed(&net.OpError{Op: "dial", Err: errors.New("refused")}) {
		t.Fatal("dial OpError not classified as connect failure")
	}
}

func TestConfigURLAndRefusalHelpers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty-host.yaml")
	cfg := clientcmdapi.Config{
		Clusters:       map[string]*clientcmdapi.Cluster{"c": {Server: "https://"}},
		AuthInfos:      map[string]*clientcmdapi.AuthInfo{"u": {Token: "tok"}},
		Contexts:       map[string]*clientcmdapi.Context{"ctx": {Cluster: "c", AuthInfo: "u"}},
		CurrentContext: "ctx",
	}
	if err := clientcmd.WriteToFile(cfg, path); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Options{Kubeconfig: path}); err == nil {
		t.Fatal("empty host accepted")
	} else if e, ok := exitcode.Of(err); !ok || e.Reason != exitcode.KubeconfigInvalid || e.Message != "the kubeconfig server field is not a usable URL" {
		t.Fatalf("empty host err = %+v, want kubeconfig_invalid empty-host message", err)
	}
	if e := authProviderRefused(""); strings.HasSuffix(e.Message, " ") {
		t.Fatalf("empty provider message has trailing space: %q", e.Message)
	}
	if e := authProviderRefused("oidc"); !strings.Contains(e.Message, "oidc") {
		t.Fatalf("named provider message missing name: %q", e.Message)
	}
	if e := missingContext("nope", nil); !strings.Contains(e.Message, "defines no contexts") {
		t.Fatalf("empty contexts msg = %q", e.Message)
	}
	if e := missingContext("nope", map[string]*clientcmdapi.Context{"lab": {}}); !strings.Contains(e.Message, "has no such context") {
		t.Fatalf("non-empty contexts msg = %q", e.Message)
	}
}

func TestObserveRetryServerAuthAndLivez(t *testing.T) {
	server, err := fakecluster.New(fakecluster.Options{
		Version: fakecluster.Reply{Status: http.StatusInternalServerError, Body: `{"gitVersion":"v1.31.0"}`},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	vcfg := filepath.Join(t.TempDir(), "version.yaml")
	if _, err := server.Kubeconfig(vcfg, nil); err != nil {
		t.Fatal(err)
	}
	client, err := New(Options{Kubeconfig: vcfg})
	if err != nil {
		t.Fatal(err)
	}
	if got := client.server(t.Context()); got != nil {
		t.Fatalf("500 version returned %+v, want nil", got)
	}
	kcfg := filepath.Join(t.TempDir(), "down.yaml")
	downCfg := clientcmdapi.Config{
		Clusters:       map[string]*clientcmdapi.Cluster{"c": {Server: "https://127.0.0.1:1"}},
		AuthInfos:      map[string]*clientcmdapi.AuthInfo{"u": {Token: "tok"}},
		Contexts:       map[string]*clientcmdapi.Context{"ctx": {Cluster: "c", AuthInfo: "u"}},
		CurrentContext: "ctx",
	}
	if err := clientcmd.WriteToFile(downCfg, kcfg); err != nil {
		t.Fatal(err)
	}
	pc, err := New(Options{Kubeconfig: kcfg})
	if err != nil {
		t.Fatal(err)
	}
	if ans := pc.get(t.Context(), fakecluster.ReadyzPath, nil); ans.result != report.Down {
		t.Fatalf("refused get result = %q, want down", ans.result)
	}
	if msg := authMessage(exitcode.RBACDenied); !strings.Contains(msg, "/readyz") {
		t.Fatalf("RBAC msg = %q", msg)
	}
	if msg := authMessage(exitcode.AuthRejected); !strings.Contains(msg, "rejected the credential") {
		t.Fatalf("auth msg = %q", msg)
	}
	if e := nodeListFailure(&net.OpError{Op: "dial", Err: errors.New("refused")}); e == nil || e.Reason != exitcode.HTTPUnresponsive || e.Message != "the node list returned no answer" {
		t.Fatalf("nodeListFailure(dial) = %+v, want fallback message", e)
	}
	if e := nodeListFailure(context.DeadlineExceeded); e == nil || e.Reason != exitcode.HTTPUnresponsive || e.Message != "connected, then no HTTP response before the deadline" {
		t.Fatalf("nodeListFailure(timeout) = %+v, want classified timeout message", e)
	}
	for name, tc := range map[string]struct {
		a    attempt
		want string
	}{
		"199":     {a: attempt{status: 199}, want: "failed"},
		"200":     {a: attempt{status: 200}, want: "ok"},
		"299":     {a: attempt{status: 299}, want: "ok"},
		"300":     {a: attempt{status: 300}, want: "failed"},
		"failure": {a: attempt{status: 200, failure: exitcode.New(exitcode.HTTPUnresponsive, "timeout")}, want: "failed"},
	} {
		if got := livezVerdict(tc.a); got != tc.want {
			t.Errorf("livezVerdict(%s) = %q, want %q", name, got, tc.want)
		}
	}
}

func TestReadyzAndTokenHelpers(t *testing.T) {
	for status, want := range map[int]bool{199: false, 200: true, 299: true, 300: false} {
		if got := parseReadyz(status, []byte("ok")).OK; got != want {
			t.Errorf("parseReadyz(%d).OK = %v, want %v", status, got, want)
		}
	}
	if got := clampString("a\x1fb\x7fc d", 10); got != "a b c d" {
		t.Fatalf("clampString = %q, want %q", got, "a b c d")
	}
	if got := clampString("abcdef", 4); got != "abcd" {
		t.Fatalf("clampString truncate = %q, want abcd", got)
	}
	if got := pathOf(&http.Request{}); got != "" {
		t.Fatalf("pathOf(nil URL) = %q, want empty", got)
	}
	if got := pathOf(&http.Request{URL: &url.URL{Path: "/readyz"}}); got != "/readyz" {
		t.Fatalf("pathOf(/readyz) = %q", got)
	}
	if got := printableToken("\x1f \x7fa"); got != " a" {
		t.Fatalf("printableToken = %q, want %q", got, " a")
	}
	if got := printableToken(strings.Repeat("x", maxDeniedPath+5)); len(got) != maxDeniedPath {
		t.Fatalf("printableToken len = %d, want %d", len(got), maxDeniedPath)
	}
}

func TestGetDoesNotRetryTLSFailure(t *testing.T) {
	server, err := fakecluster.New(fakecluster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	kcfg := filepath.Join(t.TempDir(), "untrusted.yaml")
	if _, err := server.Kubeconfig(kcfg, func(c *clientcmdapi.Config) {
		c.Clusters["cluster"].CertificateAuthorityData = nil
	}); err != nil {
		t.Fatal(err)
	}
	pc, err := New(Options{Kubeconfig: kcfg})
	if err != nil {
		t.Fatal(err)
	}
	ans := pc.get(t.Context(), fakecluster.ReadyzPath, nil)
	if ans.result != report.Up || ans.failure == nil {
		t.Fatalf("TLS failure attempt = %+v, want up with failure", ans)
	}
	if got := server.Connections(); got != 1 {
		t.Fatalf("server connections = %d, want 1 (no retry on TLS failure)", got)
	}
}

func TestFakeclusterExports(t *testing.T) {
	var list struct {
		Items []struct {
			Status struct {
				Conditions []struct {
					Type string `json:"type"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	raw := fakecluster.NodeList(
		fakecluster.Node{Name: "a", Ready: "True"},
		fakecluster.Node{Name: "b", Ready: "True", NetworkUnavailable: "True"},
	)
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items[0].Status.Conditions) != 1 || len(list.Items[1].Status.Conditions) != 2 {
		t.Fatalf("unexpected conditions: %+v", list.Items)
	}
	certPEM, keyPEM, err := fakecluster.NewClientCert()
	if err != nil || len(keyPEM) == 0 {
		t.Fatalf("NewClientCert failed: err=%v keyLen=%d", err, len(keyPEM))
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		t.Fatal("failed to decode client cert PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if now := time.Now(); !cert.NotBefore.Before(now) || !cert.NotAfter.After(now) {
		t.Fatalf("cert validity window %v..%v does not cover %v", cert.NotBefore, cert.NotAfter, now)
	}
}
