package main

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
	"time"
)

// startSMTP accepts SMTP over implicit TLS. It only has to satisfy chute's send path:
// EHLO, AUTH PLAIN, MAIL FROM, RCPT TO, DATA and QUIT. Delivered mail is counted and
// reported; nothing is stored and nothing is forwarded.
func startSMTP(addr string, tlsConfig *tls.Config) (net.Listener, error) {
	listener, err := tls.Listen("tcp", addr, tlsConfig)
	if err != nil {
		return nil, err
	}

	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}

			go serveSMTP(conn)
		}
	}()

	return listener, nil
}

// serveSMTP runs one SMTP conversation.
func serveSMTP(conn net.Conn) {
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))

	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)

	say := func(line string) bool {
		if _, err := writer.WriteString(line + "\r\n"); err != nil {
			return false
		}

		return writer.Flush() == nil
	}

	if !say("220 mockimap ESMTP ready") {
		return
	}

	var recipients []string

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		line = strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(line)

		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			say("250-mockimap")
			say("250-AUTH PLAIN")
			say("250-8BITMIME")
			say("250 OK")
		case strings.HasPrefix(upper, "AUTH PLAIN"):
			if !authOK(reader, line[len("AUTH PLAIN"):]) {
				say("535 5.7.8 authentication failed")
				continue
			}

			say("235 2.7.0 accepted")
		case strings.HasPrefix(upper, "RCPT TO"):
			recipients = append(recipients, line)

			say("250 OK")
		case strings.HasPrefix(upper, "MAIL FROM"):
			say("250 OK")
		case upper == "DATA":
			say("354 end with . on a line alone")

			size, err := readData(reader)
			if err != nil {
				return
			}

			fmt.Printf("smtp: accepted a message, %d bytes, %d recipient(s)\n", size, len(recipients))
			recipients = nil

			say("250 2.0.0 queued")
		case upper == "QUIT":
			say("221 2.0.0 bye")

			return
		case upper == "RSET", upper == "NOOP":
			say("250 OK")
		default:
			say("502 5.5.2 command not implemented")
		}
	}
}

// authOK reads the base64 PLAIN payload, inline or on the following line, and accepts
// only the seeded password.
func authOK(reader *bufio.Reader, inline string) bool {
	payload := strings.TrimSpace(inline)
	if payload == "" {
		next, err := reader.ReadString('\n')
		if err != nil {
			return false
		}

		payload = strings.TrimSpace(next)
	}

	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return false
	}

	// PLAIN is authzid NUL authcid NUL password.
	parts := strings.Split(string(decoded), "\x00")
	if len(parts) != 3 {
		return false
	}

	return parts[2] == defaultPassword
}

// readData consumes the DATA payload up to the dot terminator and reports its size.
func readData(reader *bufio.Reader) (int, error) {
	size := 0

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return size, err
		}

		if line == ".\r\n" || line == ".\n" {
			return size, nil
		}

		size += len(line)
	}
}
