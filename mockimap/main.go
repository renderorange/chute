// Command mockimap runs a throwaway, seeded IMAP and SMTP server for screenshots and
// demos. It keeps everything in memory: nothing is persisted, nothing is delivered, and
// nothing leaves the loopback interface.
//
// It writes a ready-to-run chute config and a certificate so the client can trust the
// local TLS listener:
//
//	go run ./mockimap
//	SSL_CERT_FILE=tmp/mock-mail/cert/cert.pem XDG_STATE_HOME=tmp/mock-mail/state \
//	    go run . -config tmp/mock-mail/config.toml
//
// The certificate is self-signed for 127.0.0.1, so SSL_CERT_FILE is the only trust
// change needed. The seeded accounts, three-pane data and folder tree are described in
// docs/mock-imap.md.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// defaultPassword is the password for every seeded account. The server is reachable
// only on loopback and holds nothing but invented mail.
const defaultPassword = "demo"

func main() {
	imapAddr := flag.String("imap", "127.0.0.1:8993", "IMAP listen address (implicit TLS)")
	smtpAddr := flag.String("smtp", "127.0.0.1:8465", "SMTP listen address (implicit TLS)")
	dir := flag.String("dir", "tmp/mock-mail", "directory for the config, certificate and state")
	flag.Parse()

	if err := run(*imapAddr, *smtpAddr, *dir); err != nil {
		fmt.Fprintln(os.Stderr, "mockimap:", err)
		os.Exit(1)
	}
}

// run builds the seeded backend, starts both listeners, writes the client files and then
// blocks until interrupted.
func run(imapAddr, smtpAddr, dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}

	for _, sub := range []string{"cert", "state/chute", "mail"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return err
		}
	}

	cert, certPath, err := writeCertificate(filepath.Join(dir, "cert"))
	if err != nil {
		return err
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}

	backend := imapmemserver.New()
	if err := seed(backend); err != nil {
		return err
	}

	imapListener, err := startIMAP(imapAddr, tlsConfig, backend)
	if err != nil {
		return fmt.Errorf("imap listener: %w", err)
	}

	smtpListener, err := startSMTP(smtpAddr, tlsConfig)
	if err != nil {
		return fmt.Errorf("smtp listener: %w", err)
	}

	imapHost, imapPort := hostAndPort(imapListener.Addr())
	smtpHost, smtpPort := hostAndPort(smtpListener.Addr())

	configPath := filepath.Join(dir, "config.toml")
	if err := writeConfig(configPath, serverConfig{
		IMAPHost:    imapHost,
		IMAPPort:    imapPort,
		SMTPHost:    smtpHost,
		SMTPPort:    smtpPort,
		DownloadDir: filepath.Join(dir, "mail"),
	}); err != nil {
		return err
	}

	if err := writeState(filepath.Join(dir, "state", "chute", "state.toml")); err != nil {
		return err
	}

	printInstructions(dir, certPath, configPath, imapListener.Addr().String(), smtpListener.Addr().String())

	waitForSignal()

	return nil
}

// serverConfig is the address set the generated config points at.
type serverConfig struct {
	IMAPHost    string
	IMAPPort    int
	SMTPHost    string
	SMTPPort    int
	DownloadDir string
}

// writeCertificate creates a self-signed certificate valid for 127.0.0.1 and writes the
// certificate and key to dir. The certificate doubles as the root the client trusts.
func writeCertificate(dir string) (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("generating a key: %w", err)
	}

	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("generating a serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "mockimap"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(30 * 24 * time.Hour),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		DNSNames:              []string{"localhost"},
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("creating the certificate: %w", err)
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("encoding the key: %w", err)
	}

	certPath := filepath.Join(dir, "cert.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		return tls.Certificate{}, "", err
	}

	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return tls.Certificate{}, "", err
	}

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, certPath, nil
}

// startIMAP serves the in-memory backend over implicit TLS and returns the listener so
// the caller can report the bound address.
func startIMAP(addr string, tlsConfig *tls.Config, backend *imapmemserver.Server) (net.Listener, error) {
	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return backend.NewSession(), nil, nil
		},
		Caps: imap.CapSet{
			imap.CapIMAP4rev1: {},
			imap.CapMove:      {},
			imap.CapUIDPlus:   {},
		},
		TLSConfig: tlsConfig,
	})

	listener, err := tls.Listen("tcp", addr, tlsConfig)
	if err != nil {
		return nil, err
	}

	go func() {
		if serveErr := server.Serve(listener); serveErr != nil && !errors.Is(serveErr, net.ErrClosed) {
			fmt.Fprintln(os.Stderr, "mockimap: imap:", serveErr)
		}
	}()

	return listener, nil
}

// hostAndPort splits a listener address into something the config and certificate agree
// on. A wildcard bind is reported as 127.0.0.1, which is the address the seeded client
// uses.
func hostAndPort(addr net.Addr) (string, int) {
	host, portText, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "127.0.0.1", 0
	}

	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}

	port, err := strconv.Atoi(portText)
	if err != nil {
		return host, 0
	}

	return host, port
}

// writeConfig writes the chute config the seeded server expects: two accounts, explicit
// special-use names (the memory server advertises none), and a size column for the
// screenshots.
func writeConfig(path string, cfg serverConfig) error {
	text := fmt.Sprintf(`# Generated by mockimap. Safe to delete; it is rewritten on every start.
[general]
poll_interval = 0
download_dir = "%s"
reply_position = "top"
unsafe_config = false

[layout]
folders_width = 24
messages_percent = 55

[list]
columns = ["from", "subject", "size", "date"]
date_format = "Jan 02"

[[accounts]]
name = "work"
default = true
from = "Blaine Motsinger <blaine@chute.test>"
start_folder = "INBOX"

[accounts.imap]
host = "%s"
port = %d
username = "blaine@chute.test"
password = "%s"
use_tls = true
sent = "Sent"
drafts = "Drafts"
trash = "Trash"
archive = "Archive"
junk = "Junk"

[accounts.smtp]
host = "%s"
port = %d
use_tls = true

[[accounts]]
name = "personal"
from = "Blaine Motsinger <blaine@home.test>"
start_folder = "INBOX"

[accounts.imap]
host = "%s"
port = %d
username = "blaine@home.test"
password = "%s"
use_tls = true
sent = "Sent"
drafts = "Drafts"
trash = "Trash"
archive = "Archive"
junk = "Junk"

[accounts.smtp]
host = "%s"
port = %d
use_tls = true
`,
		cfg.DownloadDir,
		cfg.IMAPHost, cfg.IMAPPort, defaultPassword,
		cfg.SMTPHost, cfg.SMTPPort,
		cfg.IMAPHost, cfg.IMAPPort, defaultPassword,
		cfg.SMTPHost, cfg.SMTPPort,
	)

	return os.WriteFile(path, []byte(text), 0o600)
}

// writeState seeds the last selection so the folder tree opens with the Projects folder
// expanded and the work account active. chute owns the file afterwards.
func writeState(path string) error {
	state := `account = "work"

[folders]
work = "INBOX"
personal = "INBOX"

[expanded]
work = ["Projects"]
`

	return os.WriteFile(path, []byte(state), 0o600)
}

// printInstructions tells the user exactly what to run.
func printInstructions(dir, certPath, configPath, imapAddr, smtpAddr string) {
	fmt.Printf("mock IMAP   imaps://%s\n", imapAddr)
	fmt.Printf("mock SMTP   smtps://%s\n", smtpAddr)
	fmt.Printf("accounts    work: blaine@chute.test / %s\n", defaultPassword)
	fmt.Printf("            personal: blaine@home.test / %s\n", defaultPassword)
	fmt.Printf("config      %s\n", configPath)
	fmt.Printf("certificate %s\n", certPath)
	fmt.Println()
	fmt.Println("run it:")
	fmt.Printf("  go build . && SSL_CERT_FILE=%s XDG_STATE_HOME=%s ./chute -config %s\n",
		certPath, filepath.Join(dir, "state"), configPath)
	fmt.Println()
	fmt.Println("ctrl+c stops the server. Nothing is persisted.")
}

// waitForSignal blocks until SIGINT or SIGTERM so the goroutines keep serving.
func waitForSignal() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	<-signals
}
