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

// resendAddress is the address of the API of Resend.
const resendAddress = "https://api.resend.com/emails"

// ResendSender sends the mails of the instance through the API of Resend.
type ResendSender struct {
	client *http.Client
}

// Send sends the message through the API of Resend.
func (s *ResendSender) Send(ctx context.Context, msg Message, settings Settings) error {
	if strings.TrimSpace(settings.ResendAPIKey) == "" {
		return fmt.Errorf("mail: the instance has no Resend API key")
	}
	if settings.From == "" {
		return fmt.Errorf("mail: the instance has no address to send from")
	}

	document := map[string]any{
		"from":    formattedFrom(settings),
		"to":      []string{msg.To},
		"subject": msg.Subject,
		"html":    msg.HTML,
		"text":    msg.Text,
	}

	if _, err := postJSON(ctx, s.client, resendAddress, map[string]string{
		"Authorization": "Bearer " + settings.ResendAPIKey,
	}, document); err != nil {
		return fmt.Errorf("mail: send through Resend: %w", err)
	}
	return nil
}
