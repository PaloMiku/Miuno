/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package httpsig

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestTheDayOfTheRequestIsChecked checks that the day of a request is held to
// the window of the clock skew, the way the package
// `@peertube/http-signature` holds it.
//
// The rules are the ones of the package `@peertube/http-signature`, which is
// the package the upstream backend verifies the signatures with.
func TestTheDayOfTheRequestIsChecked(t *testing.T) {
	cases := []struct {
		name string
		day  string
		want bool
	}{
		{name: "the request of now", day: time.Now().UTC().Format(http.TimeFormat), want: true},
		{name: "the request of an hour ago", day: time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat), want: false},
		{name: "the request of an hour ahead", day: time.Now().Add(time.Hour).UTC().Format(http.TimeFormat), want: false},
		{name: "the request of a day ago", day: time.Now().Add(-24 * time.Hour).UTC().Format(http.TimeFormat), want: false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "https://miuno.example/inbox", nil)
			r.Header.Set("Date", c.day)

			err := CheckSkew(r, DefaultClockSkew)
			if c.want && err != nil {
				t.Errorf("the request was refused: %v", err)
			}
			if !c.want && !errors.Is(err, ErrExpired) {
				t.Errorf("the request was answered with %v, want %v", err, ErrExpired)
			}
		})
	}
}
