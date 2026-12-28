/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package webpush sends the notifications of the browser.
//
// The protocol (VAPID, RFC 8291 encryption) is implemented by
// github.com/SherClockHolmes/webpush-go. This package keeps the types and the
// guarded sender of the instance.
package webpush

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	gowebpush "github.com/SherClockHolmes/webpush-go"

	"github.com/PaloMiku/miuno/internal/netguard"
)

// ErrGone reports that the browser is gone.
//
// The rules are the ones of the upstream PushNotificationService, which takes
// the subscription of a browser away when the service of the push answers that
// the browser is gone.
var ErrGone = errors.New("webpush: the browser is gone")

// Keys are the keys of the application of the instance.
type Keys struct {
	// PublicKey is the public key of the application.
	PublicKey string
	// PrivateKey is the private key of the application.
	PrivateKey string
}

// Subscription is the subscription of a browser to the notifications.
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
}

// NewSender returns a Sender that sends the notifications of the browser.
//
// A nil client makes the sender use the client of the standard library that
// opens its connections through the guard of the addresses of the private
// networks, with the networks that the instance allows through the guard. A
// client that is given is taken as it is, and the networks that are given
// beside it are left alone.
func NewSender(client *http.Client, allowed []string) *Sender {
	if client == nil {
		client = &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				DialContext: netguard.New(allowed).DialContext,
			},
		}
	}
	return &Sender{client: client}
}

// GenerateKeys returns a fresh pair of VAPID keys.
func GenerateKeys() (Keys, error) {
	privateKey, publicKey, err := gowebpush.GenerateVAPIDKeys()
	if err != nil {
		return Keys{}, fmt.Errorf("webpush: generate the keys: %w", err)
	}
	return Keys{PublicKey: publicKey, PrivateKey: privateKey}, nil
}

// Send sends a message to a browser.
func (s *Sender) Send(ctx context.Context, keys Keys, subscription Subscription, subject string, payload []byte) error {
	resp, err := gowebpush.SendNotificationWithContext(ctx, payload, &gowebpush.Subscription{
		Endpoint: subscription.Endpoint,
		Keys: gowebpush.Keys{
			Auth:   subscription.Auth,
			P256dh: subscription.PublicKey,
		},
	}, &gowebpush.Options{
		HTTPClient:      s.client,
		Subscriber:      subject,
		TTL:             2419200,
		Urgency:         "normal",
		VAPIDPublicKey:  keys.PublicKey,
		VAPIDPrivateKey: keys.PrivateKey,
	})
	if err != nil {
		return fmt.Errorf("webpush: send the message: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		// The browser is gone, and the subscription of it is of no use.
		return ErrGone
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webpush: send the message: the service of the push answered with the status %d", resp.StatusCode)
	}
	return nil
}
