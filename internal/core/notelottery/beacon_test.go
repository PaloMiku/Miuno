/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notelottery

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestQuicknetBeaconClientFetchesThePinnedRoundFromTheV2Endpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/v2/beacons/quicknet/rounds/42"; got != want {
			t.Errorf("request path is %q, want %q", got, want)
		}
		_, _ = fmt.Fprint(w, `{"round":42,"signature":"round-42-signature"}`)
	}))
	defer server.Close()

	client := newQuicknetBeaconClient(server.Client(), []string{server.URL})
	signature, err := client.Fetch(context.Background(), 42)
	if err != nil {
		t.Fatalf("fetch round 42: %v", err)
	}
	if signature != "round-42-signature" {
		t.Fatalf("signature is %q", signature)
	}
}

func TestQuicknetBeaconClientRetriesMirrorsForTheSameRound(t *testing.T) {
	var firstRequests, secondRequests int
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		firstRequests++
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondRequests++
		if got, want := r.URL.Path, "/v2/beacons/quicknet/rounds/42"; got != want {
			t.Errorf("fallback request path is %q, want %q", got, want)
		}
		_, _ = fmt.Fprint(w, `{"round":42,"signature":"round-42-signature"}`)
	}))
	defer second.Close()

	client := newQuicknetBeaconClient(http.DefaultClient, []string{first.URL, second.URL})
	if _, err := client.Fetch(context.Background(), 42); err != nil {
		t.Fatalf("fetch round 42 from fallback: %v", err)
	}
	if firstRequests != 1 || secondRequests != 1 {
		t.Fatalf("requests were first=%d second=%d, want one on each mirror", firstRequests, secondRequests)
	}
}

func TestQuicknetBeaconClientRejectsWrongRoundAndMalformedResponse(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
	}{
		{name: "wrong round", body: `{"round":43,"signature":"round-43-signature"}`},
		{name: "missing signature", body: `{"round":42}`},
		{name: "malformed json", body: `{`},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprint(w, test.body)
			}))
			defer server.Close()

			client := newQuicknetBeaconClient(server.Client(), []string{server.URL})
			if _, err := client.Fetch(context.Background(), 42); err == nil {
				t.Fatal("invalid beacon response was accepted")
			}
		})
	}
}
