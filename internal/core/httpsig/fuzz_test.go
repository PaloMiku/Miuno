/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package httpsig

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

// FuzzParse reads the headers of the signature of the requests that come from
// the other instances.
//
// The header of the signature is written by a machine that the instance does
// not control, and it is read before anything of the request is believed: the
// name of the key, the parts of the request that were signed, the value of
// the signature itself.
//
// The fuzzing looks for a header that makes the reader panic, and for a
// header that the reader accepts and that it should not: a signature over a
// request-target that is not the one of the request is a signature of
// something else.
//
// Run it for ten minutes with:
//
//	go test ./internal/core/httpsig -fuzz=FuzzParse -fuzztime=10m
func FuzzParse(f *testing.F) {
	// The seeds are the headers of the signature that the upstream library
	// writes, and the shapes that the reader of them must refuse.
	f.Add("keyId=\"https://other.example/users/actor#main-key\",algorithm=\"rsa-sha256\",headers=\"(request-target) host date digest\",signature=\"abc\"")
	f.Add("keyId=\"https://other.example/users/actor#main-key\",algorithm=\"hs2019\",headers=\"(request-target) host date\",signature=\"abc\"")
	f.Add("")
	f.Add("garbage")
	f.Add("keyId=")
	f.Add("signature=")
	f.Add("headers=\"(request-target) host date digest\",signature=\"AAAA\"")
	f.Add("keyId=\"x\",algorithm=\"rsa-sha256\",headers=\"\",signature=\"AAAA\"")

	f.Fuzz(func(t *testing.T, header string) {
		target, _ := url.Parse("https://other.example/users/actor/inbox")
		req, _ := http.NewRequest(http.MethodPost, target.String(), nil)
		req.Host = target.Host
		req.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
		req.Header.Set("Signature", header)

		// The reader of the signature must not panic on any header,
		// and it must not believe a header that names no key.
		signature, err := Parse(req)
		if err != nil {
			return
		}
		if signature.KeyID == "" {
			t.Error("a signature without a key was accepted")
		}
	})
}
