package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"

	npmsync "github.com/toyonix/nginx-proxy-manager-sync/internal/sync"
)

type failureMailer struct {
	host, port         string
	username, password string
	from, to           string
	plaintext          bool
}

func loadFailureMailer(env func(string) string) (*failureMailer, error) {
	host := strings.TrimSpace(env("NPM_SMTP_HOST"))
	if host == "" {
		return nil, nil
	}
	port := strings.TrimSpace(env("NPM_SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return nil, errors.New("NPM_SMTP_PORT must be a port number from 1 to 65535")
	}
	mode := strings.ToLower(strings.TrimSpace(env("NPM_SMTP_TLS")))
	if mode != "" && mode != "auto" && mode != "none" {
		return nil, errors.New("NPM_SMTP_TLS must be auto or none")
	}
	plaintext := mode == "none"
	username, password := env("NPM_SMTP_USERNAME"), env("NPM_SMTP_PASSWORD")
	if plaintext && (username != "" || password != "") {
		return nil, errors.New("SMTP credentials are only supported with TLS")
	}
	if (username == "") != (password == "") {
		return nil, errors.New("configure both NPM_SMTP_USERNAME and NPM_SMTP_PASSWORD for SMTP authentication")
	}
	parseAddress := func(key string) (string, error) {
		address, err := mail.ParseAddress(env(key))
		if err != nil || strings.ContainsAny(address.Address, "\r\n") {
			return "", fmt.Errorf("%s must contain a valid email address", key)
		}
		return address.Address, nil
	}
	from, err := parseAddress("NPM_EMAIL_FROM")
	if err != nil {
		return nil, err
	}
	to, err := parseAddress("NPM_EMAIL_TO")
	if err != nil {
		return nil, err
	}
	return &failureMailer{
		host: host, port: strconv.Itoa(number), username: username, password: password, from: from, to: to, plaintext: plaintext,
	}, nil
}

func withFailureEmail(ctx context.Context, log *slog.Logger, observe func(*npmsync.RunResult)) func(*npmsync.RunResult) {
	mailer, err := loadFailureMailer(os.Getenv)
	if err != nil {
		log.Warn("NPM Sync failure email is disabled", "error", err)
	}
	if mailer == nil {
		return observe
	}
	return func(result *npmsync.RunResult) {
		observe(result)
		if result == nil || result.Succeeded() || ctx.Err() != nil {
			return
		}
		if err := mailer.deliver(ctx, "NPM Sync failed", failureMessage(result), result.Finished); err != nil {
			log.Warn("NPM Sync failure email could not be sent", "error", err)
		}
	}
}

func failureMessage(result *npmsync.RunResult) string {
	failedBackups, failedObjects := 0, 0
	for _, backup := range result.Backups {
		if !backup.Succeeded() {
			failedBackups++
			for _, object := range backup.Objects {
				if object.IsError() {
					failedObjects++
				}
			}
		}
	}
	// Raw errors can contain private URLs or response data. Keep details in the dashboard.
	return fmt.Sprintf("NPM Sync failed.\r\nTrigger: %s\r\nFinished: %s\r\nDry run: %t\r\n"+
		"Failed replicas: %d of %d\r\nObjects with errors: %d\r\n\r\n"+
		"Open High Availability > NPM Sync for the error details.\r\n",
		result.Trigger, result.Finished.Format(time.RFC3339), result.DryRun, failedBackups, len(result.Backups), failedObjects,
	)
}

func notifyCARP(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errors.New("provide the previous and current CARP status")
	}
	mailer, err := loadFailureMailer(os.Getenv)
	if err != nil || mailer == nil {
		return err
	}
	node := os.Getenv("KEEPALIVED_ROUTER_ID")
	if node == "" {
		node, _ = os.Hostname()
	}
	now := time.Now()
	body := fmt.Sprintf("CARP status changed.\r\nNode: %s\r\nPrevious: %s\r\nCurrent: %s\r\nTime: %s\r\n",
		node, args[0], args[1], now.Format(time.RFC3339))
	return mailer.deliver(ctx, "NPM CARP status changed", body, now)
}

func (m *failureMailer) deliver(ctx context.Context, subject, body string, date time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n"+
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		(&mail.Address{Address: m.from}).String(), (&mail.Address{Address: m.to}).String(), subject, date.Format(time.RFC1123Z), body)
	tlsConfig := &tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}
	return m.send(ctx, tlsConfig, message)
}

func (m *failureMailer) send(ctx context.Context, tlsConfig *tls.Config, message string) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(m.host, m.port))
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	var transport net.Conn = conn
	if !m.plaintext && m.port == "465" {
		transport = tls.Client(conn, tlsConfig)
	}
	client, err := smtp.NewClient(transport, m.host)
	if err != nil {
		return err
	}
	defer client.Close()
	if !m.plaintext && m.port != "465" {
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("SMTP STARTTLS: %w", err)
		}
	}
	if m.username != "" {
		if err := client.Auth(smtp.PlainAuth("", m.username, m.password, m.host)); err != nil {
			return errors.New("SMTP authentication failed")
		}
	}
	if err := client.Mail(m.from); err != nil {
		return err
	}
	if err := client.Rcpt(m.to); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := data.Write([]byte(message)); err != nil {
		return err
	}
	if err := data.Close(); err != nil {
		return err
	}
	_ = client.Quit()
	return nil
}
