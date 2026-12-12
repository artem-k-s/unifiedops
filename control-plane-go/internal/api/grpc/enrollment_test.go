package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func TestEnrollmentCertificateLifetime(t *testing.T) {
	now := time.Now()
	valid := &x509.Certificate{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
	expired := &x509.Certificate{NotBefore: now.Add(-2 * time.Hour), NotAfter: now.Add(-time.Hour)}
	future := &x509.Certificate{NotBefore: now.Add(time.Hour), NotAfter: now.Add(2 * time.Hour)}
	for _, tc := range []struct {
		name  string
		chain []*x509.Certificate
		want  codes.Code
	}{
		{"valid", []*x509.Certificate{valid}, codes.OK},
		{"expired leaf", []*x509.Certificate{expired, valid}, codes.Unauthenticated},
		{"expired issuer", []*x509.Certificate{valid, expired}, codes.Unauthenticated},
		{"future", []*x509.Certificate{future}, codes.Unauthenticated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(enrollmentKeyHeader, "fixture"))
			info := credentials.TLSInfo{State: tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{tc.chain}}}
			ctx = peer.NewContext(ctx, &peer.Peer{AuthInfo: info})
			_, _, err := enrollmentIdentity(ctx)
			if status.Code(err) != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
