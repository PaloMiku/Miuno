/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package httpsig

import (
	"testing"
)

// TestTheHostOfTheRequestIsReadOutOfTheFieldOfTheHostOfIt is the guard
// against the header of the host being lost.
//
// The server of Go takes the header of the host out of the headers of the
// request and holds it in the field `Host` of it, so a signature that covers
// the host cannot be checked with the headers alone. Every signature of the
// federation covers the host, so the reader of the signatures has to read it
// back from the field of the request.
func TestTheHostOfTheRequestIsReadOutOfTheFieldOfTheHostOfIt(t *testing.T) {
	v := loadVectors(t)

	for _, c := range v.Cases {
		if !coversHost(c) {
			continue
		}

		t.Run(c.Name+" without the header of the host", func(t *testing.T) {
			// The request that the server of Go builds: the header of the host
			// is not in the headers of it, but in the field of the host of it.
			r := requestOf(t, c)
			host := r.Header.Get("Host")
			r.Header.Del("Host")
			r.Host = host

			sig, err := Parse(r)
			if err != nil {
				t.Fatalf("parse the signature: %v", err)
			}

			if !contains(sig.Headers, "host") {
				t.Fatalf("the signature does not cover the host: %v", sig.Headers)
			}

			if _, err := VerifyWithOptions(r, v.PublicKey, vectorOptions); err != nil {
				t.Fatalf("verify the signature: %v", err)
			}
		})
	}
}

// TestTheHostOfTheRequestIsUsedWhenTheHeadersHoldIt checks that a request
// that keeps the header of the host is read the same way.
func TestTheHostOfTheRequestIsUsedWhenTheHeadersHoldIt(t *testing.T) {
	v := loadVectors(t)

	for _, c := range v.Cases {
		if !coversHost(c) {
			continue
		}

		t.Run(c.Name+" with the header of the host", func(t *testing.T) {
			r := requestOf(t, c)

			if _, err := VerifyWithOptions(r, v.PublicKey, vectorOptions); err != nil {
				t.Fatalf("verify the signature: %v", err)
			}
		})
	}
}

// coversHost reports whether a case of the vectors carries a signature that
// covers the host of the request.
func coversHost(c vectorCase) bool {
	for _, name := range c.SignedHeaders {
		if name == "host" {
			return true
		}
	}
	return false
}

// contains reports whether a list holds a value.
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
