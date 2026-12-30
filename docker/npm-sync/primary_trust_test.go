package npm

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"path/filepath"
	"testing"
	"time"
)

func TestPrimaryTrust(t *testing.T) {
	const hostname = "primary.example.test"
	pin := filepath.Join(t.TempDir(), "primary.sha256")
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := func(serial int64, signer ed25519.PrivateKey) tls.ConnectionState {
		t.Helper()
		now := time.Now()
		template := &x509.Certificate{
			SerialNumber: big.NewInt(serial),
			Subject:      pkix.Name{CommonName: hostname},
			DNSNames:     []string{hostname},
			NotBefore:    now.Add(-time.Hour),
			NotAfter:     now.Add(time.Hour),
			ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
		der, err := x509.CreateCertificate(rand.Reader, template, template, signer.Public(), signer)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}
	}

	first := certificate(1, key)
	if _, err := trustPrimaryPeer(first, "wrong.example.test", pin); err == nil {
		t.Fatal("accepted a certificate for the wrong host")
	}
	if learned, err := trustPrimaryPeer(first, hostname, pin); !learned || err != nil {
		t.Fatalf("first use did not save the key: learned=%v, error=%v", learned, err)
	}
	if learned, err := trustPrimaryPeer(certificate(2, key), hostname, pin); learned || err != nil {
		t.Fatalf("renewal with the existing key failed: learned=%v, error=%v", learned, err)
	}
	_, replacement, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trustPrimaryPeer(certificate(3, replacement), hostname, pin); err == nil {
		t.Fatal("accepted an unexpected replacement key")
	}
	if _, err := trustPrimaryPeer(first, hostname, pin); err != nil {
		t.Fatalf("the original key no longer works: %v", err)
	}
}
