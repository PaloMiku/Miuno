/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// aSubscriptionOf returns the subscription of a browser of the tests: the key
// of it is the point of the curve of the prime of 256 bits of a browser, and
// the secret of it holds the 16 bytes the rules of the web push name.
func aSubscriptionOf(t *testing.T, endpoint string) Subscription {
	t.Helper()

	browser, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("make the key of the browser: %v", err)
	}
	auth := make([]byte, 16)
	if _, err := rand.Read(auth); err != nil {
		t.Fatalf("make the secret of the subscription: %v", err)
	}

	return Subscription{
		Endpoint:  endpoint,
		Auth:      base64.RawURLEncoding.EncodeToString(auth),
		PublicKey: base64.RawURLEncoding.EncodeToString(browser.PublicKey().Bytes()),
	}
}

// keysOfTheInstance returns the keys of the application of an instance of the
// tests.
func keysOfTheInstance(t *testing.T) Keys {
	t.Helper()

	keys, err := GenerateKeys()
	if err != nil {
		t.Fatalf("make the keys of the application: %v", err)
	}
	return keys
}

// TestTheDefaultSenderHoldsTheAddressOfAPrivateServiceBack covers the sender
// that no client was given: the address of the service of the push is written
// by the account of the browser, so the sender of the default holds the
// addresses of the private networks back, the way the guard of the instance
// holds the pages of the web back.
func TestTheDefaultSenderHoldsTheAddressOfAPrivateServiceBack(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the message of the push reached a service of a private network")
	}))
	defer server.Close()

	sender := NewSender(nil, nil)
	err := sender.Send(context.Background(), keysOfTheInstance(t), aSubscriptionOf(t, server.URL), "https://instance.example", []byte("a message"))
	if err == nil {
		t.Fatal("the message of the push went to a private network")
	}
	if !strings.Contains(err.Error(), "not a public one") {
		t.Errorf("the answer says %q, want the refusal of the guard", err)
	}
}

// TestTheNetworksTheInstanceAllowsGoThroughTheGuard covers the networks the
// configuration of the instance allows: the sender of the default reads them,
// because the operator of the instance asked for them.
func TestTheNetworksTheInstanceAllowsGoThroughTheGuard(t *testing.T) {
	var asked bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = true
		if r.Header.Get("TTL") == "" {
			t.Error("the request of the push names no time to live")
		}
		if authorization := r.Header.Get("Authorization"); !strings.HasPrefix(authorization, "vapid t=") {
			t.Errorf("the request of the push carries the authorization %q, want one of vapid", authorization)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	sender := NewSender(nil, []string{"127.0.0.1/32"})
	err := sender.Send(context.Background(), keysOfTheInstance(t), aSubscriptionOf(t, server.URL), "https://instance.example", []byte("a message"))
	if err != nil {
		t.Fatalf("send the message to the network the instance allows: %v", err)
	}
	if !asked {
		t.Error("the service of the push was never asked")
	}
}

// TestTheGoneBrowserCoversTheAnswerOfAServiceThatLostTheBrowser: the service
// of the push answers that the browser is gone, and the sender reports it, so
// the subscription of the browser is taken away.
func TestTheGoneBrowserCoversTheAnswerOfAServiceThatLostTheBrowser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGone)
	}))
	defer server.Close()

	sender := NewSender(nil, []string{"127.0.0.1/32"})
	err := sender.Send(context.Background(), keysOfTheInstance(t), aSubscriptionOf(t, server.URL), "https://instance.example", []byte("a message"))
	if !errors.Is(err, ErrGone) {
		t.Fatalf("the browser that is gone was read as %v, want the browser that is gone", err)
	}
}
