package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	npmsync "github.com/toyonix/nginx-proxy-manager-sync/internal/sync"
)

func TestFailureMailerConfiguration(t *testing.T) {
	env := map[string]string{}
	get := func(key string) string { return env[key] }
	if mailer, err := loadFailureMailer(get); mailer != nil || err != nil {
		t.Fatalf("email must be off by default, got %v, %v", mailer, err)
	}
	env["NPM_SMTP_HOST"] = "relay.example.test"
	env["NPM_EMAIL_FROM"] = "npm@example.test"
	env["NPM_EMAIL_TO"] = "alerts@example.test"
	if mailer, err := loadFailureMailer(get); err != nil || mailer.port != "587" {
		t.Fatalf("expected STARTTLS on port 587, got %v", err)
	}
	env["NPM_SMTP_USERNAME"] = "npm"
	if _, err := loadFailureMailer(get); err == nil {
		t.Fatal("incomplete authentication should be rejected")
	}
	env["NPM_SMTP_TLS"] = "none"
	env["NPM_SMTP_PASSWORD"] = "test-password"
	if _, err := loadFailureMailer(get); err == nil {
		t.Fatal("credentials should be rejected without TLS")
	}
	delete(env, "NPM_SMTP_USERNAME")
	delete(env, "NPM_SMTP_PASSWORD")
	env["NPM_SMTP_PORT"] = "25"
	if mailer, err := loadFailureMailer(get); err != nil || !mailer.plaintext || mailer.port != "25" {
		t.Fatalf("expected plaintext SMTP on port 25, got %v", err)
	}
}

func TestFailureMessageCountsErrorsWithoutExposingErrorDetails(t *testing.T) {
	result := &npmsync.RunResult{
		Trigger: "cron", DryRun: true, Error: "private details",
		Backups: []*npmsync.BackupResult{{Objects: []npmsync.ObjectResult{
			{Action: npmsync.ActionError}, {Action: npmsync.ActionSkipped, Failed: true},
		}}},
	}
	message := failureMessage(result)
	if !strings.Contains(message, "Failed replicas: 1 of 1\r\nObjects with errors: 2") ||
		!strings.Contains(message, "Dry run: true") || strings.Contains(message, result.Error) {
		t.Fatalf("unexpected summary: %s", message)
	}
}

func TestFailureMailerDeliversOverSTARTTLS(t *testing.T) {
	certServer := httptest.NewTLSServer(nil)
	defer certServer.Close()
	roots := x509.NewCertPool()
	roots.AddCert(certServer.Certificate())
	testSMTPDelivery(t, certServer.TLS.Certificates, roots)
}

func TestFailureMailerDeliversWithoutTLS(t *testing.T) {
	testSMTPDelivery(t, nil, nil)
}

func testSMTPDelivery(t *testing.T, certs []tls.Certificate, roots *x509.CertPool) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()
		serverErr <- receiveTestMail(conn, certs)
	}()
	mailer := &failureMailer{host: host, port: port, from: "npm@example.test", to: "alerts@example.test", plaintext: certs == nil}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = mailer.send(ctx, &tls.Config{ServerName: host, RootCAs: roots, MinVersion: tls.VersionTLS12},
		"Subject: NPM Sync failed\r\n\r\nTest alert\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

func receiveTestMail(conn net.Conn, certs []tls.Certificate) error {
	wire := textproto.NewConn(conn)
	if err := wire.PrintfLine("220 localhost SMTP"); err != nil {
		return err
	}
	read := func(command, reply string) error {
		line, err := wire.ReadLine()
		if err != nil {
			return err
		}
		if !strings.HasPrefix(line, command) {
			return fmt.Errorf("expected %q, got %q", command, line)
		}
		return wire.PrintfLine("%s", reply)
	}
	if certs != nil {
		if err := read("EHLO ", "250-localhost\r\n250 STARTTLS"); err != nil {
			return err
		}
		if err := read("STARTTLS", "220 Ready"); err != nil {
			return err
		}
		wire = textproto.NewConn(tls.Server(conn, &tls.Config{Certificates: certs, MinVersion: tls.VersionTLS12}))
	}
	for _, step := range [][2]string{
		{"EHLO ", "250 localhost"}, {"MAIL FROM:<npm@example.test>", "250 OK"},
		{"RCPT TO:<alerts@example.test>", "250 OK"}, {"DATA", "354 End with a dot"},
	} {
		if err := read(step[0], step[1]); err != nil {
			return err
		}
	}
	message, err := io.ReadAll(wire.DotReader())
	if err != nil {
		return err
	}
	if !strings.Contains(string(message), "Subject: NPM Sync failed\n\nTest alert\n") {
		return fmt.Errorf("unexpected email: %q", message)
	}
	if err := wire.PrintfLine("250 Queued"); err != nil {
		return err
	}
	return read("QUIT", "221 Bye")
}
