/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
)

// maxResponseLength is the number of the bytes of an answer that an error
// message keeps.
const maxResponseLength = 512

// clientOf returns the client that asks the service.
//
// A sender that holds no client asks with a client of its own, so that a
// service that never set one still has a bounded wait.
func clientOf(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return &http.Client{Timeout: RequestTimeout}
}

// formattedFrom returns the sender address in the form the API services take.
func formattedFrom(settings Settings) string {
	if settings.Name == "" {
		return settings.From
	}
	return (&mail.Address{Name: settings.Name, Address: settings.From}).String()
}

// doRequest sends a request to the service and answers its body.
func doRequest(ctx context.Context, client *http.Client, method, address string, headers map[string]string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("mail: build the request: %w", err)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}

	res, err := clientOf(client).Do(req)
	if err != nil {
		return nil, fmt.Errorf("mail: ask the service: %w", err)
	}
	defer res.Body.Close()

	answer, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("mail: read the answer: %w", err)
	}
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("mail: the service answered with %d: %s", res.StatusCode, responseText(answer))
	}
	return answer, nil
}

// postJSON sends a document in JSON to the service and answers its body.
func postJSON(ctx context.Context, client *http.Client, address string, headers map[string]string, document any) ([]byte, error) {
	body, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("mail: build the body: %w", err)
	}
	if headers == nil {
		headers = map[string]string{}
	}
	headers["Content-Type"] = "application/json"
	headers["Accept"] = "application/json"
	return doRequest(ctx, client, http.MethodPost, address, headers, body)
}

// responseText returns a short text of an answer for an error message.
func responseText(body []byte) string {
	text := strings.Join(strings.Fields(string(body)), " ")
	if len(text) > maxResponseLength {
		text = text[:maxResponseLength]
	}
	if text == "" {
		return "no body"
	}
	return text
}
