// Package devcert makes certificates for development and tests. Do not use it
// in production, where a real CA should issue and renew them.
package devcert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const lifetime = 365 * 24 * time.Hour

// Write makes a new CA and one certificate per service. Each service gets its
// own folder with tls.crt, tls.key and ca.crt. The key of the CA is not kept,
// so nobody can add a service later without replacing all certificates.
func Write(dir string, services ...string) error {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	now := time.Now()
	ca := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "payment-platform development CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(lifetime),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	// Reading it back fills in the key ID that the other certificates refer to.
	if ca, err = x509.ParseCertificate(caDER); err != nil {
		return err
	}
	for _, name := range services {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
			Subject:     pkix.Name{CommonName: name},
			DNSNames:    []string{name},
			NotBefore:   ca.NotBefore,
			NotAfter:    ca.NotAfter,
			KeyUsage:    x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		}, ca, &key.PublicKey, caKey)
		if err != nil {
			return err
		}
		keyDER, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return err
		}
		folder := filepath.Join(dir, name)
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
		for _, f := range []struct {
			name, kind string
			der        []byte
		}{{"ca.crt", "CERTIFICATE", caDER}, {"tls.crt", "CERTIFICATE", der}, {"tls.key", "PRIVATE KEY", keyDER}} {
			if err := os.WriteFile(filepath.Join(folder, f.name), pem.EncodeToMemory(&pem.Block{Type: f.kind, Bytes: f.der}), 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

// Check returns an error if a service has no certificate from the same CA as
// the others, or if one ends within 30 days.
func Check(dir string, services ...string) error {
	pool := x509.NewCertPool()
	for i, name := range services {
		folder := filepath.Join(dir, name)
		pair, err := tls.LoadX509KeyPair(filepath.Join(folder, "tls.crt"), filepath.Join(folder, "tls.key"))
		if err != nil {
			return err
		}
		ca, err := os.ReadFile(filepath.Join(folder, "ca.crt"))
		if err != nil {
			return err
		}
		if i == 0 && !pool.AppendCertsFromPEM(ca) {
			return errors.New("ca.crt has no certificate")
		}
		if _, err := pair.Leaf.Verify(x509.VerifyOptions{DNSName: name, Roots: pool, CurrentTime: time.Now().Add(30 * 24 * time.Hour)}); err != nil {
			return err
		}
	}
	return nil
}
