package kube

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"testing"

	"github.com/Hedronite/scry/internal/exitcode"
	"github.com/Hedronite/scry/internal/report"
)

func TestClassifyTLS(t *testing.T) {
	invalidExpired := x509.CertificateInvalidError{Reason: x509.Expired, Detail: "expired test certificate"}
	invalidOther := x509.CertificateInvalidError{Reason: x509.NotAuthorizedToSign}

	cases := []struct {
		name       string
		err        error
		wantOK     bool
		wantReason exitcode.Reason
	}{
		{
			name:       "certificate verification expired",
			err:        &tls.CertificateVerificationError{Err: invalidExpired},
			wantOK:     true,
			wantReason: exitcode.TLSCertExpired,
		},
		{
			name:       "certificate verification non-expired",
			err:        &tls.CertificateVerificationError{Err: invalidOther},
			wantOK:     true,
			wantReason: exitcode.TLSVerifyFailed,
		},
		{
			name:       "certificate verification unrelated cause",
			err:        &tls.CertificateVerificationError{Err: errors.New("unrelated verification failure")},
			wantOK:     true,
			wantReason: exitcode.TLSVerifyFailed,
		},
		{
			name:       "certificate invalid expired",
			err:        invalidExpired,
			wantOK:     true,
			wantReason: exitcode.TLSCertExpired,
		},
		{
			name:       "certificate invalid non-expired",
			err:        invalidOther,
			wantOK:     true,
			wantReason: exitcode.TLSVerifyFailed,
		},
		{
			name:       "unknown authority",
			err:        x509.UnknownAuthorityError{},
			wantOK:     true,
			wantReason: exitcode.TLSVerifyFailed,
		},
		{
			name:       "hostname mismatch",
			err:        x509.HostnameError{Certificate: &x509.Certificate{}, Host: "wrong.example.invalid"},
			wantOK:     true,
			wantReason: exitcode.TLSVerifyFailed,
		},
		{
			name:       "record header failure",
			err:        tls.RecordHeaderError{Msg: "first record does not look like a TLS handshake"},
			wantOK:     true,
			wantReason: exitcode.TLSVerifyFailed,
		},
		{
			name:   "non-TLS error",
			err:    errors.New("plain failure"),
			wantOK: false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := classifyTLS(c.err)
			if ok != c.wantOK {
				t.Fatalf("classifyTLS(%T) ok=%v, want %v", c.err, ok, c.wantOK)
			}
			if !c.wantOK {
				if got.failure != nil {
					t.Fatalf("classifyTLS(%T) returned failure %v", c.err, got.failure)
				}
				return
			}
			if got.result != report.Up {
				t.Fatalf("classifyTLS(%T) result=%q, want %q", c.err, got.result, report.Up)
			}
			if got.failure == nil {
				t.Fatalf("classifyTLS(%T) returned nil failure", c.err)
			}
			if got.failure.Code != exitcode.TLS {
				t.Fatalf("classifyTLS(%T) code=%v, want %v", c.err, got.failure.Code, exitcode.TLS)
			}
			if got.failure.Reason != c.wantReason {
				t.Fatalf("classifyTLS(%T) reason=%q, want %q", c.err, got.failure.Reason, c.wantReason)
			}
		})
	}
}
