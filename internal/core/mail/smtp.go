/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mail

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// The port that the mail server takes when the instance does not name one.
//
// It is the port of the mail server that the upstream backend talks to when
// its settings hold none.
const defaultPort = 25

// The number of the characters that a line of an encoded body holds.
const bodyLineLength = 76

// SMTPSender sends the mails of the instance over SMTP.
//
// The upstream backend uses the nodemailer library, which speaks SMTP. This
// port speaks it with the standard library, so that it needs no dependency of
// its own.
type SMTPSender struct {
	// Dial opens the connection to the mail server.
	//
	// The tests of the port replace it, so that they may talk to a server of
	// their own.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
}

// Send sends the message with the given settings.
//
// The rules are the ones of the upstream EmailService.sendEmail: the mail
// comes from the address of the instance and the server is only asked for the
// name of an account when the instance has one.
//
// The upstream backend lets the connection of the mail server stay in the
// clear when the instance has no account for it, and it encrypts the
// connection when the server offers it. This port does the same.
func (s *SMTPSender) Send(ctx context.Context, msg Message, settings Settings) error {
	if settings.Host == "" {
		return fmt.Errorf("mail: the instance has no mail server")
	}
	if settings.From == "" {
		return fmt.Errorf("mail: the instance has no address to send from")
	}
	for _, header := range []struct{ name, value string }{
		{"From", settings.From},
		{"From name", settings.Name},
		{"To", msg.To},
		{"Subject", msg.Subject},
		{"Message ID", msg.ID},
	} {
		if err := validateHeader(header.name, header.value); err != nil {
			return err
		}
	}

	port := settings.Port
	if port == 0 {
		port = defaultPort
	}

	dial := s.Dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}

	conn, err := dial(ctx, "tcp", net.JoinHostPort(settings.Host, strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("mail: reach the mail server: %w", err)
	}
	defer conn.Close()

	if settings.Secure {
		// The upstream backend asks the server for an encrypted connection
		// from the start when the instance turned that on.
		secure := tls.Client(conn, tlsConfigOf(settings.Host))
		if err := secure.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("mail: encrypt the connection: %w", err)
		}
		conn = secure
	}

	client, err := smtp.NewClient(conn, settings.Host)
	if err != nil {
		return fmt.Errorf("mail: greet the mail server: %w", err)
	}
	defer client.Close()

	if settings.User != "" {
		// The upstream backend encrypts the connection when the server
		// offers it, and it only signs in when the instance has the name of
		// an account for the server.
		if ok, _ := client.Extension("STARTTLS"); ok && !settings.Secure {
			if err := client.StartTLS(tlsConfigOf(settings.Host)); err != nil {
				return fmt.Errorf("mail: encrypt the connection: %w", err)
			}
		}

		// The standard library refuses to send the name of an account over
		// a connection that is not encrypted and does not lead to the
		// machine itself.
		if err := client.Auth(smtp.PlainAuth("", settings.User, settings.Pass, settings.Host)); err != nil {
			return fmt.Errorf("mail: sign in to the mail server: %w", err)
		}
	}

	if err := client.Mail(settings.From); err != nil {
		return fmt.Errorf("mail: name the sender: %w", err)
	}
	if err := client.Rcpt(msg.To); err != nil {
		return fmt.Errorf("mail: name the receiver: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("mail: start the mail: %w", err)
	}

	if _, err := writer.Write([]byte(raw(settings, msg))); err != nil {
		return fmt.Errorf("mail: write the mail: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("mail: end the mail: %w", err)
	}

	if err := client.Quit(); err != nil {
		return fmt.Errorf("mail: end the talk: %w", err)
	}

	return nil
}

// tlsConfigOf answers the TLS settings of the mail server.
func tlsConfigOf(host string) *tls.Config {
	return &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	}
}

// raw renders the mail as the text that the mail server takes.
//
// The rules are the ones of the upstream EmailService.sendEmail: the mail
// holds a body of plain text and a body of a page, so that the client may
// show the one that it prefers.
func raw(settings Settings, msg Message) string {
	boundary := "----=_" + msg.ID

	var out strings.Builder

	out.WriteString("From: " + encodeHeader(fromHeader(settings)) + "\r\n")
	out.WriteString("To: " + encodeHeader(msg.To) + "\r\n")
	out.WriteString("Subject: " + encodeHeader(msg.Subject) + "\r\n")
	out.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	out.WriteString("Message-ID: <" + msg.ID + "@" + messageHost(settings) + ">\r\n")
	out.WriteString("MIME-Version: 1.0\r\n")
	out.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n")
	out.WriteString("\r\n")

	out.WriteString("--" + boundary + "\r\n")
	out.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	out.WriteString("Content-Transfer-Encoding: base64\r\n")
	out.WriteString("\r\n")
	out.WriteString(encodeBody(msg.Text) + "\r\n")

	out.WriteString("--" + boundary + "\r\n")
	out.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")
	out.WriteString("Content-Transfer-Encoding: base64\r\n")
	out.WriteString("\r\n")
	out.WriteString(encodeBody(msg.HTML) + "\r\n")

	out.WriteString("--" + boundary + "--\r\n")

	return out.String()
}

// fromHeader renders the header of the sender of the mails.
//
// The upstream backend names the instance in the header of the mails when it
// has a name.
func fromHeader(settings Settings) string {
	if settings.Name == "" {
		return settings.From
	}
	return settings.Name + " <" + settings.From + ">"
}

// messageHost returns the host that the identifier of the mail holds.
//
// It is the domain of the address of the instance, so that the identifier of
// the mail is unique on the servers that receive it.
func messageHost(settings Settings) string {
	if index := strings.LastIndex(settings.From, "@"); index >= 0 {
		if host := settings.From[index+1:]; host != "" {
			return host
		}
	}
	return "localhost"
}

// encodeHeader encodes the text of a header that holds no plain ASCII.
//
// The upstream backend sends the mails with nodemailer, which encodes the
// headers that hold no plain ASCII the way the mail standard says. This port
// does the same.
func encodeHeader(value string) string {
	for _, char := range value {
		if char > 127 {
			return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(value)) + "?="
		}
	}
	return value
}

// encodeBody encodes the body of a part of the mail.
//
// A line of a mail may not be longer than a thousand characters, so the body
// is encoded and split into lines that are short enough.
func encodeBody(value string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(value))

	var out strings.Builder
	for len(encoded) > bodyLineLength {
		out.WriteString(encoded[:bodyLineLength])
		out.WriteString("\r\n")
		encoded = encoded[bodyLineLength:]
	}
	out.WriteString(encoded)

	return out.String()
}
