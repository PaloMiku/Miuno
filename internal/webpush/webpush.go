/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package webpush sends the notifications of the browser.
//
// The upstream backend sends them with the library of the push notifications of
// the web, which writes the message of the push and the signature of the
// application. The port writes both itself, for it needs no library of its
// own.
package webpush

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/PaloMiku/miuno/internal/netguard"
)

// ErrGone reports that the browser is gone.
//
// The rules are the ones of the upstream PushNotificationService, which takes
// the subscription of a browser away when the service of the push answers that
// the browser is gone.
var ErrGone = errors.New("webpush: the browser is gone")

// The parts of the request of the push that the library of the push
// notifications of the web always writes.
const (
	// timeToLive is the number of the seconds the service of the push keeps
	// the message.
	//
	// The rules are the ones of the library of the push notifications of the
	// web, which keeps the message for four weeks.
	timeToLive = 2419200
	// urgency is the hurry of the message.
	//
	// The rules are the ones of the library of the push notifications of the
	// web, which asks for nothing in particular.
	urgency = "normal"
	// contentEncoding is the name of the encoding of the message.
	contentEncoding = "aes128gcm"
)

// Keys are the keys of the application of the instance.
//
// The rules are the ones of the library of the push notifications of the web:
// the public key is the point of the curve of the prime of 256 bits and the
// private key is the number of the curve, both of them written as the base 64
// that the addresses of the web use.
type Keys struct {
	// PublicKey is the public key of the application.
	PublicKey string
	// PrivateKey is the private key of the application.
	PrivateKey string
}

// Subscription is the subscription of a browser to the notifications.
//
// The rules are the ones of the upstream PushNotificationService, which holds
// the address of the service of the push, the secret of the subscription and
// the public key of the browser.
type Subscription struct {
	// Endpoint is the address of the service of the push.
	Endpoint string
	// Auth is the secret of the subscription.
	Auth string
	// PublicKey is the public key of the browser.
	PublicKey string
}

// Sender sends the notifications of the browser.
type Sender struct {
	// client carries the requests.
	client *http.Client
	// now tells the time of the requests.
	now func() time.Time
}

// NewSender returns a Sender that sends the notifications of the browser.
//
// A nil client makes the sender use the client of the standard library that
// opens its connections through the guard of the addresses of the private
// networks, with the networks that the instance allows through the guard. A
// client that is given is taken as it is, and the networks that are given
// beside it are left alone.
//
// The address of the service of the push is written by the account of the
// browser, so the request is sent through the guard: a subscription that
// names the address of a service of the machine, or of the network of it, is
// a subscription that reaches that service. The networks that the
// configuration of the instance allows go through the guard, the way they go
// through the agents of the HttpRequestService of the upstream backend.
func NewSender(client *http.Client, allowed []string) *Sender {
	if client == nil {
		client = &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				DialContext: netguard.New(allowed).DialContext,
			},
		}
	}
	return &Sender{client: client, now: time.Now}
}

// Send sends a message to a browser.
//
// The rules are the ones of the library of the push notifications of the web:
// the message is sent to the address of the service of the push, and it holds
// the signature of the application and the name of the encoding of the
// message.
func (s *Sender) Send(ctx context.Context, keys Keys, subscription Subscription, subject string, payload []byte) error {
	audience, err := originOf(subscription.Endpoint)
	if err != nil {
		return err
	}

	token, err := keys.sign(audience, subject, s.now())
	if err != nil {
		return err
	}

	body, err := Encrypt(subscription, payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, subscription.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("webpush: build the request: %w", err)
	}
	req.ContentLength = int64(len(body))

	req.Header.Set("TTL", strconv.Itoa(timeToLive))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", contentEncoding)
	req.Header.Set("Authorization", "vapid t="+token+", k="+keys.PublicKey)
	req.Header.Set("Urgency", urgency)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("webpush: send the message: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		// The browser is gone, and the subscription of it is of no use.
		return ErrGone
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webpush: send the message: the service of the push answered with %d", resp.StatusCode)
	}

	return nil
}

// originOf returns the origin of the service of the push.
//
// The rules are the ones of the library of the push notifications of the web,
// which names the scheme and the host of the address of the service.
func originOf(endpoint string) (string, error) {
	address, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("webpush: read the address of the service of the push: %w", err)
	}
	if address.Scheme == "" || address.Host == "" {
		return "", fmt.Errorf("webpush: the address of the service of the push is %q, want an address of the web", endpoint)
	}
	return address.Scheme + "://" + address.Host, nil
}
