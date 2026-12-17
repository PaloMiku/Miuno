/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mail

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// sendGridAddress is the address of the API of SendGrid.
const sendGridAddress = "https://api.sendgrid.com/v3/mail/send"

// sendGridMailAddress is the address of a sender or of a receiver in the API
// of SendGrid.
type sendGridMailAddress struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

// SendGridSender sends the mails of the instance through the API of SendGrid.
type SendGridSender struct {
	client *http.Client
}

// Send sends the message through the API of SendGrid.
func (s *SendGridSender) Send(ctx context.Context, msg Message, settings Settings) error {
	if strings.TrimSpace(settings.SendGridAPIKey) == "" {
		return fmt.Errorf("mail: the instance has no SendGrid API key")
	}
	if settings.From == "" {
		return fmt.Errorf("mail: the instance has no address to send from")
	}

	document := map[string]any{
		"personalizations": []map[string]any{{
			"to": []sendGridMailAddress{{Email: msg.To}},
		}},
		"from":    sendGridMailAddress{Email: settings.From, Name: settings.Name},
		"subject": msg.Subject,
		"content": []map[string]string{
			{"type": "text/plain", "value": msg.Text},
			{"type": "text/html", "value": msg.HTML},
		},
	}

	if _, err := postJSON(ctx, s.client, sendGridAddress, map[string]string{
		"Authorization": "Bearer " + settings.SendGridAPIKey,
	}, document); err != nil {
		return fmt.Errorf("mail: send through SendGrid: %w", err)
	}
	return nil
}
