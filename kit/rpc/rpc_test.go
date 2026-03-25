package rpc

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/shoelfikar/payment-shared/kit/devcert"
)

// start runs a server that lets gateway call Check, and nobody call Watch.
func start(t *testing.T, certs string) string {
	t.Helper()
	t.Setenv("TLS_DIR", filepath.Join(certs, "payment"))
	srv, err := NewServer(Callers{healthpb.Health_Check_FullMethodName: {"gateway"}})
	if err != nil {
		t.Fatal(err)
	}
	healthpb.RegisterHealthServer(srv, health.NewServer())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, srv, l) }()
	t.Cleanup(func() {
		stop()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve returned %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Serve still runs after ctx ended")
		}
	})
	return l.Addr().String()
}

// dial calls addr as if it were host, with the certificate in folder.
func dial(t *testing.T, folder, host, addr string) healthpb.HealthClient {
	t.Helper()
	t.Setenv("TLS_DIR", folder)
	c, err := Dial("passthrough:///"+host+":9090", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", addr)
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return healthpb.NewHealthClient(c)
}

func newCerts(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := devcert.Write(dir, "gateway", "payment", "notification"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCallers(t *testing.T) {
	certs, otherCA := newCerts(t), newCerts(t)
	// This client trusts our server, so only the server can refuse it.
	ca, err := os.ReadFile(filepath.Join(certs, "gateway", "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherCA, "gateway", "ca.crt"), ca, 0o600); err != nil {
		t.Fatal(err)
	}
	addr := start(t, certs)
	tests := []struct {
		name, folder, host string
		want               codes.Code
	}{
		{"listed", filepath.Join(certs, "gateway"), "payment", codes.OK},
		{"not listed", filepath.Join(certs, "notification"), "payment", codes.PermissionDenied},
		{"certificate from another CA", filepath.Join(otherCA, "gateway"), "payment", codes.Unavailable},
		{"server has another name", filepath.Join(certs, "gateway"), "provider", codes.Unavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := dial(t, tt.folder, tt.host, addr).Check(t.Context(), &healthpb.HealthCheckRequest{})
			if status.Code(err) != tt.want {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
	t.Run("method without callers", func(t *testing.T) {
		stream, err := dial(t, filepath.Join(certs, "gateway"), "payment", addr).Watch(t.Context(), &healthpb.HealthCheckRequest{})
		if err == nil {
			_, err = stream.Recv()
		}
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("got %v", err)
		}
	})
}

func TestServerNeedsAClientCertificate(t *testing.T) {
	certs := newCerts(t)
	addr := start(t, certs)
	ca, err := credentials.NewClientTLSFromFile(filepath.Join(certs, "gateway", "ca.crt"), "payment")
	if err != nil {
		t.Fatal(err)
	}
	for name, creds := range map[string]credentials.TransportCredentials{"TLS only": ca, "no TLS": insecure.NewCredentials()} {
		t.Run(name, func(t *testing.T) {
			c, err := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			_, err = healthpb.NewHealthClient(c).Check(t.Context(), &healthpb.HealthCheckRequest{})
			if status.Code(err) != codes.Unavailable {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestMissingCertificates(t *testing.T) {
	for name, dir := range map[string]string{"TLS_DIR is empty": "", "folder is empty": t.TempDir()} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("TLS_DIR", dir)
			if _, err := NewServer(nil); err == nil {
				t.Error("NewServer started without a certificate")
			}
			if _, err := Dial("payment:9090"); err == nil {
				t.Error("Dial worked without a certificate")
			}
		})
	}
}
