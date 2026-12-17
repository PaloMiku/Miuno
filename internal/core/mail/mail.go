/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package mail sends the mails of the instance.
//
// The instance sends its mails through one of the providers it names: SMTP,
// Resend, SendGrid, Mailgun or Amazon SES. The providers answer to one
// interface, so the rest of the port does not need to know which one sends a
// mail. An instance that names none sends its mails through SMTP, which the
// port speaks with the standard library and needs no dependency of its own.
//
// The rules of the mails are the ones of the upstream EmailService: the
// instance sends no mail when it turned its mail off, and the mail that it
// sends has a fixed shape.
package mail

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Message is a mail that the instance sends.
type Message struct {
	// To is the address that the mail goes to.
	To string
	// Subject is the subject of the mail.
	Subject string
	// HTML is the body of the mail in the markup of a page.
	HTML string
	// Text is the body of the mail in plain text.
	Text string
	// ID is the identifier of the mail.
	//
	// It is the identifier that the header of the mail holds, so that the
	// clients may tell the mails of the instance apart.
	ID string
}

// Settings are the settings of the mail server of the instance.
//
// They are the settings that the upstream backend reads out of the row of the
// instance before it sends a mail.
type Settings struct {
	// Provider names the service that sends the mail. An empty value names
	// SMTP.
	Provider string
	// Host is the host of the mail server.
	Host string
	// Port is the port of the mail server.
	Port int
	// Secure tells whether the connection to the mail server is encrypted
	// from the start.
	Secure bool
	// User is the name of the account of the mail server.
	//
	// It is empty when the server takes no account, which is the way the
	// upstream backend tells that it may send the mail without one.
	User string
	// Pass is the password of the account of the mail server.
	Pass string
	// From is the address that the mails of the instance come from.
	From string
	// Name is the name that the mails of the instance come from.
	Name string

	// ResendAPIKey is the key of the API of Resend.
	ResendAPIKey string
	// SendGridAPIKey is the key of the API of SendGrid.
	SendGridAPIKey string
	// MailgunAPIKey is the key of the API of Mailgun.
	MailgunAPIKey string
	// MailgunDomain is the domain that Mailgun sends the mails from.
	MailgunDomain string
	// MailgunRegion names the region of Mailgun: us or eu.
	MailgunRegion string
	// SESAccessKeyID is the identifier of the key of Amazon SES.
	SESAccessKeyID string
	// SESSecretAccessKey is the secret of the key of Amazon SES.
	SESSecretAccessKey string
	// SESRegion is the region of Amazon SES.
	SESRegion string
}

// Sender sends a mail.
//
// The upstream backend hides the library that sends the mails behind its
// service, so that the tests of it may look at the mails that it sends. The
// port does the same.
type Sender interface {
	// Send sends the message with the given settings.
	Send(ctx context.Context, msg Message, settings Settings) error
}

// Service sends the mails of the instance.
type Service struct {
	queries   *sqlc.Queries
	pool      *db.Pool
	cfg       *config.Config
	providers map[string]Sender
}

// RequestTimeout is the time a request to a service that sends a mail may
// take to answer.
const RequestTimeout = 30 * time.Second

// NewService returns a service that sends the mails of the instance.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	client := &http.Client{Timeout: RequestTimeout}

	return &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		providers: map[string]Sender{
			ProviderSMTP:     &SMTPSender{},
			ProviderResend:   &ResendSender{client: client},
			ProviderSendGrid: &SendGridSender{client: client},
			ProviderMailgun:  &MailgunSender{client: client},
			ProviderSES:      &SESSender{client: client},
		},
	}
}

// Send sends a mail to the given address.
//
// The rules are the ones of the upstream EmailService.sendEmail: the instance
// sends no mail when it turned its mail off, the mail comes from the address
// of the instance and its body has the shape that the upstream backend gives
// to it.
//
// The body is the markup of a page and the text is the same body in plain
// text. The upstream backend takes them apart the same way.
func (s *Service) Send(ctx context.Context, to, subject, body, text string) error {
	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return err
	}

	// The upstream backend sends no mail when the instance turned its mail
	// off, and it fails the call neither.
	if !settings.EnableEmail {
		return nil
	}

	for _, header := range []struct{ name, value string }{
		{"To", to},
		{"Subject", subject},
		{"From", textOf(settings.Email)},
		{"From name", textOf(settings.Name)},
	} {
		if err := validateHeader(header.name, header.value); err != nil {
			return err
		}
	}

	message := Message{
		To:      to,
		Subject: subject,
		HTML:    s.body(settings, subject, body),
		Text:    text,
		ID:      mid.AID(time.Now()),
	}

	provider := settings.EmailProvider
	if provider == "" {
		provider = ProviderSMTP
	}
	sender, ok := s.providers[provider]
	if !ok {
		return fmt.Errorf("mail: unknown mail provider %q", provider)
	}

	return sender.Send(ctx, message, Settings{
		Provider:           provider,
		Host:               textOf(settings.SMTPHost),
		Port:               portOf(settings.SMTPPort),
		Secure:             settings.SMTPSecure,
		User:               textOf(settings.SMTPUser),
		Pass:               textOf(settings.SMTPPass),
		From:               textOf(settings.Email),
		Name:               textOf(settings.Name),
		ResendAPIKey:       textOf(settings.ResendAPIKey),
		SendGridAPIKey:     textOf(settings.SendGridAPIKey),
		MailgunAPIKey:      textOf(settings.MailgunAPIKey),
		MailgunDomain:      textOf(settings.MailgunDomain),
		MailgunRegion:      settings.MailgunRegion,
		SESAccessKeyID:     textOf(settings.SESAccessKeyID),
		SESSecretAccessKey: textOf(settings.SESSecretAccessKey),
		SESRegion:          settings.SESRegion,
	})
}

// body renders the body of a mail.
//
// The rules are the ones of the upstream EmailService.sendEmail: the body has
// a header with the logo of the instance, an article with the subject and the
// text of the mail, a footer with a link to the settings of the mail and a
// link to the instance.
//
// The upstream backend runs the text of the mail through a cleaner before it
// puts it into the article, so that it holds no markup that the instance does
// not allow. This port does the same.
func (s *Service) body(settings *meta.Meta, subject, body string) string {
	icon := s.cfg.URL + "/static-assets/mi-white.png"
	if url := textOf(settings.LogoImageURL); url != "" {
		icon = url
	} else if url := textOf(settings.IconURL); url != "" {
		icon = url
	}

	emailSettingURL := s.cfg.URL + "/settings/email"

	return fmt.Sprintf(`<!doctype html>
<html>
	<head>
		<meta charset="utf-8">
		<title>%s</title>
		<style>
			html {
				background: #eee;
			}

			body {
				padding: 16px;
				margin: 0;
				font-family: sans-serif;
				font-size: 14px;
			}

			a {
				text-decoration: none;
				color: #7B5CFF;
			}
			a:hover {
				text-decoration: underline;
			}

			main {
				max-width: 500px;
				margin: 0 auto;
				background: #fff;
				color: #555;
			}
				main > header {
					padding: 32px;
					background: #7B5CFF;
				}
					main > header > img {
						max-width: 128px;
						max-height: 28px;
						vertical-align: bottom;
					}
				main > article {
					padding: 32px;
				}
					main > article > h1 {
						margin: 0 0 1em 0;
					}
				main > footer {
					padding: 32px;
					border-top: solid 1px #eee;
				}

			nav {
				box-sizing: border-box;
				max-width: 500px;
				margin: 16px auto 0 auto;
				padding: 0 32px;
			}
				nav > a {
					color: #888;
				}
		</style>
	</head>
	<body>
		<main>
			<header>
				<img src="%s"/>
			</header>
			<article>
				<h1>%s</h1>
				<div>%s</div>
			</article>
			<footer>
				<a href="%s">%s</a>
			</footer>
		</main>
		<nav>
			<a href="%s">%s</a>
		</nav>
	</body>
</html>`,
		html.EscapeString(subject),
		html.EscapeString(icon),
		html.EscapeString(subject),
		sanitize(body),
		html.EscapeString(emailSettingURL),
		html.EscapeString("Email setting"),
		html.EscapeString(s.cfg.URL),
		html.EscapeString(s.cfg.Host),
	)
}

// validateHeader refuses a header value that could break out of its line.
func validateHeader(name, value string) error {
	for _, r := range value {
		if r == '\r' || r == '\n' || r == 0 || r == 0x7f || (r < 0x20 && r != '\t') {
			return fmt.Errorf("mail: the header %s holds a control character", name)
		}
	}
	return nil
}

// textOf returns the text of a setting of the instance.
//
// The settings of the instance are nullable, because the instance may leave
// them empty.
func textOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// portOf returns the port of the mail server of the instance.
//
// The setting is nullable, because the instance may leave it empty.
func portOf(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
