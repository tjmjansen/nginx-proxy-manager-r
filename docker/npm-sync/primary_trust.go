package npm

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var primaryTrustMu sync.Mutex

func npmHTTPClient(base *url.URL, timeout time.Duration, log *slog.Logger) *http.Client {
	if os.Getenv("NPM_SYNC_PRIMARY_TRUST_ON_FIRST_USE") != "true" || os.Getenv("NPM_SYNC_PRIMARY_CA_FILE") != "" {
		return &http.Client{Timeout: timeout}
	}
	primary, err := url.Parse(os.Getenv("MASTER_URL"))
	if err != nil || base.Scheme != "https" || primary.Scheme != base.Scheme || !strings.EqualFold(primary.Host, base.Host) {
		return &http.Client{Timeout: timeout}
	}

	host := base.Hostname()
	origin := sha256.Sum256([]byte(strings.ToLower(base.Host)))
	pin := filepath.Join("/data/npm-sync/trust", fmt.Sprintf("%x.sha256", origin))
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: host,
		// The callback verifies the self-signed certificate and enforces the stored key.
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			learned, err := trustPrimaryPeer(state, host, pin)
			if learned {
				log.Info("Remembered the NPM Sync primary TLS key", "host", host, "pin", pin)
			}
			return err
		},
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func trustPrimaryPeer(state tls.ConnectionState, host, pin string) (bool, error) {
	if len(state.PeerCertificates) == 0 {
		return false, errors.New("NPM Sync primary did not present a TLS certificate")
	}
	cert := state.PeerCertificates[0]
	if cert.Issuer.String() != cert.Subject.String() || cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature) != nil {
		return false, errors.New("NPM Sync automatic trust expects a self-signed primary certificate")
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	if _, err := cert.Verify(x509.VerifyOptions{DNSName: host, Roots: roots}); err != nil {
		return false, err
	}
	key := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	fingerprint := fmt.Sprintf("%x\n", key)

	primaryTrustMu.Lock()
	defer primaryTrustMu.Unlock()
	previous, err := os.ReadFile(pin)
	if errors.Is(err, os.ErrNotExist) {
		err := savePrimaryPin(pin, fingerprint)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return false, err
		}
		previous, err = os.ReadFile(pin)
	}
	if err != nil {
		return false, err
	}
	if string(previous) != fingerprint {
		return false, fmt.Errorf("NPM Sync primary TLS key changed for %s (stored pin: %s)", host, pin)
	}
	return false, nil
}

func savePrimaryPin(path, fingerprint string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	pin, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := pin.WriteString(fingerprint)
	if err := errors.Join(writeErr, pin.Close()); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}
