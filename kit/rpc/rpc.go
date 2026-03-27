// Package rpc connects our services over gRPC. Both sides prove who they are
// with a certificate, and a server only accepts the callers it lists.
package rpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// Callers lists the services that may call each method. The key is a full
// method name, such as paymentv1.PaymentService_GetPayment_FullMethodName. A
// method that is not in the list refuses everyone.
type Callers map[string][]string

// NewServer returns a server that needs a client certificate from our CA.
func NewServer(callers Callers) (*grpc.Server, error) {
	cfg, err := tlsConfig()
	if err != nil {
		return nil, err
	}
	return grpc.NewServer(
		grpc.Creds(credentials.NewTLS(cfg)),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
			if err := callers.check(ctx, info.FullMethod); err != nil {
				return nil, err
			}
			return next(ctx, req)
		}),
		grpc.StreamInterceptor(func(srv any, s grpc.ServerStream, info *grpc.StreamServerInfo, next grpc.StreamHandler) error {
			if err := callers.check(s.Context(), info.FullMethod); err != nil {
				return err
			}
			return next(srv, s)
		}),
	), nil
}

// Serve runs until ctx ends, then lets open calls finish.
func Serve(ctx context.Context, srv *grpc.Server, l net.Listener) error {
	stop := context.AfterFunc(ctx, func() {
		// Docker kills the container ten seconds after it asks it to stop.
		t := time.AfterFunc(8*time.Second, srv.Stop)
		defer t.Stop()
		srv.GracefulStop()
	})
	defer stop()
	return srv.Serve(l)
}

// Dial connects to a service. The host in target must be the name in its
// certificate, for example payment-service:9090. Calls are never retried,
// because a second create can make a second payment.
func Dial(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	cfg, err := tlsConfig()
	if err != nil {
		return nil, err
	}
	return grpc.NewClient(target, append(opts,
		grpc.WithTransportCredentials(credentials.NewTLS(cfg)),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithDisableRetry())...)
}

func (c Callers) check(ctx context.Context, method string) error {
	name := caller(ctx)
	if name != "" && slices.Contains(c[method], name) {
		return nil
	}
	slog.WarnContext(ctx, "refused gRPC call", "method", method, "caller", name)
	return status.Errorf(codes.PermissionDenied, "%q may not call %s", name, method)
}

// caller is the service name in the verified certificate of the other side.
func caller(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return ""
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 {
		return ""
	}
	// A certificate with several names has no single identity.
	if names := info.State.VerifiedChains[0][0].DNSNames; len(names) == 1 {
		return names[0]
	}
	return ""
}

// tlsConfig reads tls.crt, tls.key and ca.crt from TLS_DIR.
func tlsConfig() (*tls.Config, error) {
	dir := os.Getenv("TLS_DIR")
	if dir == "" {
		return nil, errors.New("TLS_DIR is empty")
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
	if err != nil {
		return nil, fmt.Errorf("load certificate: %w", err)
	}
	pem, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		return nil, fmt.Errorf("load CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("ca.crt has no certificate")
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
		RootCAs:      pool,
		MinVersion:   tls.VersionTLS13,
	}, nil
}
