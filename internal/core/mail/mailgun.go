/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mail

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// The addresses of the API of Mailgun for its two regions.
const (
	mailgunUSAddress = "https://api.mailgun.net/v3/"
	mailgunEUAddress = "https://api.eu.mailgun.net/v3/"
)

// MailgunSender sends the mails of the instance through the API of Mailgun.
type MailgunSender struct {
	client *http.Client
}

// Send sends the message through the API of Mailgun.
func (s *MailgunSender) Send(ctx context.Context, msg Message, settings Settings) error {
	if strings.TrimSpace(settings.MailgunAPIKey) == "" {
		return fmt.Errorf("mail: the instance has no Mailgun API key")
	}
	if strings.TrimSpace(settings.MailgunDomain) == "" {
		return fmt.Errorf("mail: the instance has no Mailgun domain")
	}
	if settings.From == "" {
		return fmt.Errorf("mail: the instance has no address to send from")
	}

	base := mailgunUSAddress
	if strings.EqualFold(strings.TrimSpace(settings.MailgunRegion), "eu") {
		base = mailgunEUAddress
	}
	address := base + url.PathEscape(strings.TrimSpace(settings.MailgunDomain)) + "/messages"

	form := url.Values{}
	form.Set("from", formattedFrom(settings))
	form.Set("to", msg.To)
	form.Set("subject", msg.Subject)
	form.Set("text", msg.Text)
	form.Set("html", msg.HTML)

	if _, err := doRequest(ctx, s.client, http.MethodPost, address, map[string]string{
		"Content-Type":  "application/x-www-form-urlencoded",
		"Accept":        "application/json",
		"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte("api:"+settings.MailgunAPIKey)),
	}, []byte(form.Encode())); err != nil {
		return fmt.Errorf("mail: send through Mailgun: %w", err)
	}
	return nil
}
