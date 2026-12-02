package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/renderorange/chute/config"
)

// testTLSConfig writes a certificate to a temporary directory and returns the server and
// client configs. The client skips verification, which the real client does not; the
// shipped config makes the certificate a trusted root instead.
func testTLSConfig(t *testing.T) (*tls.Config, *tls.Config) {
	t.Helper()

	cert, certPath, err := writeCertificate(t.TempDir())
	if err != nil {
		t.Fatalf("writeCertificate: %v", err)
	}

	if _, err := os.Stat(certPath); err != nil {
		t.Fatalf("certificate file: %v", err)
	}

	server := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	client := &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}

	return server, client
}

// TestCertificateCoversLoopback proves the generated certificate is valid for the
// address the seeded config points at, which is what makes SSL_CERT_FILE sufficient.
func TestCertificateCoversLoopback(t *testing.T) {
	_, certPath, err := writeCertificate(t.TempDir())
	if err != nil {
		t.Fatalf("writeCertificate: %v", err)
	}

	data, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatalf("reading the certificate: %v", err)
	}

	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatal("the certificate file is not PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parsing the certificate: %v", err)
	}

	if err := cert.VerifyHostname("127.0.0.1"); err != nil {
		t.Errorf("the certificate does not name 127.0.0.1: %v", err)
	}
	if err := cert.VerifyHostname("localhost"); err != nil {
		t.Errorf("the certificate does not name localhost: %v", err)
	}
	if !cert.IsCA {
		t.Error("the certificate is not usable as a trusted root")
	}
}

// TestSeedServesMailOverTLS runs the real IMAP client against the seeded server.
func TestSeedServesMailOverTLS(t *testing.T) {
	serverTLS, clientTLS := testTLSConfig(t)

	backend := imapmemserver.New()
	if err := seed(backend); err != nil {
		t.Fatalf("seed: %v", err)
	}

	listener, err := startIMAP("127.0.0.1:0", serverTLS, backend)
	if err != nil {
		t.Fatalf("startIMAP: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	client, err := imapclient.DialTLS(listener.Addr().String(), &imapclient.Options{TLSConfig: clientTLS})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if err := client.Login("blaine@chute.test", defaultPassword).Wait(); err != nil {
		t.Fatalf("login: %v", err)
	}

	mailboxes, err := client.List("", "*", nil).Collect()
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	names := make(map[string]bool, len(mailboxes))
	for _, mailbox := range mailboxes {
		names[mailbox.Mailbox] = true
	}

	for _, want := range []string{"INBOX", "Sent", "Drafts", "Trash", "Archive", "Junk", "Projects/chute"} {
		if !names[want] {
			t.Errorf("mailbox %q is missing; got %v", want, names)
		}
	}

	selectData, err := client.Select("INBOX", nil).Wait()
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if selectData.NumMessages < 10 {
		t.Fatalf("INBOX has %d messages, want a screenful", selectData.NumMessages)
	}

	fetched, err := client.Fetch(imap.SeqSetNum(selectData.NumMessages), &imap.FetchOptions{Envelope: true, Flags: true}).Collect()
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(fetched) != 1 || fetched[0].Envelope == nil {
		t.Fatalf("fetch returned %d messages with envelopes", len(fetched))
	}
	if fetched[0].Envelope.Subject == "" {
		t.Error("the newest INBOX message has no subject in its envelope")
	}
}

// TestSecondAccountIsSeparate proves the two seeded users do not share mailboxes.
func TestSecondAccountIsSeparate(t *testing.T) {
	serverTLS, clientTLS := testTLSConfig(t)

	backend := imapmemserver.New()
	if err := seed(backend); err != nil {
		t.Fatalf("seed: %v", err)
	}

	listener, err := startIMAP("127.0.0.1:0", serverTLS, backend)
	if err != nil {
		t.Fatalf("startIMAP: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	client, err := imapclient.DialTLS(listener.Addr().String(), &imapclient.Options{TLSConfig: clientTLS})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if err := client.Login("blaine@home.test", defaultPassword).Wait(); err != nil {
		t.Fatalf("login: %v", err)
	}

	selectData, err := client.Select("INBOX", nil).Wait()
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if selectData.NumMessages == 0 || selectData.NumMessages >= 10 {
		t.Errorf("personal INBOX has %d messages, want a small non-empty set", selectData.NumMessages)
	}
}

// TestSMTPAcceptsAMessage drives the send path the way chute does: implicit TLS, EHLO,
// AUTH PLAIN, then one message.
func TestSMTPAcceptsAMessage(t *testing.T) {
	serverTLS, clientTLS := testTLSConfig(t)

	listener, err := startSMTP("127.0.0.1:0", serverTLS)
	if err != nil {
		t.Fatalf("startSMTP: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", listener.Addr().String(), clientTLS)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	client, err := smtp.NewClient(conn, "127.0.0.1")
	if err != nil {
		t.Fatalf("smtp client: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if err := client.Auth(smtp.PlainAuth("", "blaine@chute.test", defaultPassword, "127.0.0.1")); err != nil {
		t.Fatalf("auth: %v", err)
	}
	if err := client.Mail("blaine@chute.test"); err != nil {
		t.Fatalf("mail from: %v", err)
	}
	if err := client.Rcpt("priya@chute.test"); err != nil {
		t.Fatalf("rcpt to: %v", err)
	}

	writer, err := client.Data()
	if err != nil {
		t.Fatalf("data: %v", err)
	}
	if _, err := writer.Write([]byte("Subject: hello\r\n\r\nbody\r\n")); err != nil {
		t.Fatalf("writing the payload: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("closing the payload: %v", err)
	}
	if err := client.Quit(); err != nil {
		t.Fatalf("quit: %v", err)
	}
}

// TestSMTPRejectsTheWrongPassword proves the mock is not an open relay for typos.
func TestSMTPRejectsTheWrongPassword(t *testing.T) {
	serverTLS, clientTLS := testTLSConfig(t)

	listener, err := startSMTP("127.0.0.1:0", serverTLS)
	if err != nil {
		t.Fatalf("startSMTP: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", listener.Addr().String(), clientTLS)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	client, err := smtp.NewClient(conn, "127.0.0.1")
	if err != nil {
		t.Fatalf("smtp client: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	if err := client.Auth(smtp.PlainAuth("", "blaine@chute.test", "wrong", "127.0.0.1")); err == nil {
		t.Fatal("auth succeeded with the wrong password")
	}
}

// TestWriteConfigLoads is the guard that keeps the generated config legal: a typo here
// would make the screenshot command fail instead of showing a mailbox.
func TestWriteConfigLoads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	err := writeConfig(path, serverConfig{
		IMAPHost:    "127.0.0.1",
		IMAPPort:    8993,
		SMTPHost:    "127.0.0.1",
		SMTPPort:    8465,
		DownloadDir: filepath.Join(dir, "mail"),
	})
	if err != nil {
		t.Fatalf("writeConfig: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("config mode = %o, want 600", mode)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if len(cfg.Accounts) != 2 {
		t.Fatalf("accounts = %d, want 2", len(cfg.Accounts))
	}

	names := []string{cfg.Accounts[0].Name, cfg.Accounts[1].Name}
	if names[0] != "work" || names[1] != "personal" {
		t.Errorf("account names = %v, want work and personal", names)
	}
	if cfg.Accounts[0].IMAP.Port != 8993 || cfg.Accounts[0].SMTP.Port != 8465 {
		t.Errorf("ports = %d/%d, want 8993/8465", cfg.Accounts[0].IMAP.Port, cfg.Accounts[0].SMTP.Port)
	}
}

// TestRenderedMessageParses checks the raw message builder: an encoded subject, a
// Message-ID, and a multipart layout with a named attachment.
func TestRenderedMessageParses(t *testing.T) {
	msg := seedMessage{
		from:    name("Ünal Çelik", "unal@kargo.example"),
		to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
		subject: "Abholung — Sendungsnummer 88",
		date:    time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC),
		text:    "line one\nline two\n",
		id:      "render-1@mock.chute",
		parts: []seedPart{{
			name:        "notes.txt",
			contentType: "text/plain",
			data:        []byte("attached\n"),
		}},
	}

	parsed, err := mail.ReadMessage(strings.NewReader(string(msg.raw())))
	if err != nil {
		t.Fatalf("mail.ReadMessage: %v", err)
	}

	decoded, err := mail.ParseDate(parsed.Header.Get("Date"))
	if err != nil {
		t.Fatalf("parsing Date: %v", err)
	}
	if !decoded.Equal(msg.date) {
		t.Errorf("Date = %v, want %v", decoded, msg.date)
	}

	if got := parsed.Header.Get("Message-ID"); got != "<render-1@mock.chute>" {
		t.Errorf("Message-ID = %q", got)
	}

	contentType := parsed.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "multipart/mixed") {
		t.Errorf("Content-Type = %q, want multipart/mixed", contentType)
	}

	if !strings.Contains(parsed.Header.Get("Subject"), "=?utf-8?") {
		t.Errorf("the non-ASCII subject is not encoded: %q", parsed.Header.Get("Subject"))
	}
}

// TestBuildLogIsLongEnough proves the size column has a row worth seeing.
func TestBuildLogIsLongEnough(t *testing.T) {
	if size := len(buildLog(1200)); size < 20_000 {
		t.Errorf("buildLog is %d bytes, want a visibly large message", size)
	}
}
