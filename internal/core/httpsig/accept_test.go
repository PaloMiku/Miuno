/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package httpsig

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// acceptVector is the matrix of the shapes of the signature that the port
// verifies, and of the few shapes it refuses on policy.
//
// The vectors are written by `scratch/httpsig-accept-vectors/gen.mjs`, and
// the library `@peertube/http-signature`, the package the upstream backend
// verifies the signatures with, builds the signing string of every case and
// verifies every accept case again before the case is written.
type acceptVector struct {
	Generator string       `json:"_generator"`
	Source    string       `json:"_source"`
	KeyID     string       `json:"keyId"`
	Cases     []acceptCase `json:"cases"`
}

// acceptCase is one shape of a signature.
type acceptCase struct {
	Name            string            `json:"name"`
	Method          string            `json:"method"`
	URL             string            `json:"url"`
	RequestURI      string            `json:"requestURI"`
	Proto           string            `json:"proto"`
	Headers         map[string]string `json:"headers"`
	SignedHeaders   []string          `json:"signedHeaders"`
	SignatureHeader string            `json:"signatureHeader"`
	PublicKey       string            `json:"publicKey"`
	Algorithm       string            `json:"algorithm"`
	SigningString   string            `json:"signingString"`
	Expect          string            `json:"expect"`
	Reason          string            `json:"reason"`
}

// loadAcceptVectors reads the vectors of the verification shapes.
func loadAcceptVectors(t *testing.T) acceptVector {
	t.Helper()

	raw, err := os.ReadFile("testdata/accept-vectors.json")
	if err != nil {
		t.Fatalf("read the vectors: %v", err)
	}

	var v acceptVector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("read the vectors: %v", err)
	}

	if len(v.Cases) == 0 {
		t.Fatal("the vectors hold no case")
	}

	return v
}

// acceptRequestOf makes the request of a case.
//
// The request carries the pieces a request of the wire carries: the raw
// target of the request and the version of the protocol, which the
// pseudo-header `request-line` signs.
func acceptRequestOf(t *testing.T, c acceptCase) *http.Request {
	t.Helper()

	r := &http.Request{
		Method:     c.Method,
		URL:        mustParse(t, c.URL),
		RequestURI: c.RequestURI,
		Proto:      c.Proto,
		Header:     http.Header{},
	}
	for name, value := range c.Headers {
		r.Header.Set(name, value)
	}
	if host := c.Headers["host"]; host != "" {
		r.Host = host
	}
	r.Header.Set(HeaderSignature, c.SignatureHeader)

	return r
}

// TestThePortAcceptsTheVerificationsOfTheLibrary checks that the port reads
// and verifies every signature that the library of the upstream project
// verifies.
//
// The library takes the algorithms of the families of RSA, ECDSA and
// Ed25519, the algorithm `hs2019` that names none and is read from the key,
// and the pseudo-headers `request-line`, `(created)`, `(expires)` and
// `(opaque)`. A port that refuses one of them refuses the instances that
// sign that way, and the ones that do are of the federation today.
func TestThePortAcceptsTheVerificationsOfTheLibrary(t *testing.T) {
	v := loadAcceptVectors(t)

	for _, c := range v.Cases {
		if c.Expect != "accept" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			r := acceptRequestOf(t, c)

			sig, err := ParseWithOptions(r, vectorOptions)
			if err != nil {
				t.Fatalf("the port refuses to read the signature: %v", err)
			}

			if sig.Algorithm != c.Algorithm {
				t.Errorf("the algorithm of the signature is %q, but the library read %q", sig.Algorithm, c.Algorithm)
			}
			if sig.KeyID != v.KeyID {
				t.Errorf("the key of the signature is %q, but it should be %q", sig.KeyID, v.KeyID)
			}
			if sig.SigningString != c.SigningString {
				t.Errorf("the signing string is\n%q\nbut the library made\n%q", sig.SigningString, c.SigningString)
			}

			if _, err := VerifyWithOptions(r, c.PublicKey, vectorOptions); err != nil {
				t.Fatalf("the port refuses the signature of the library: %v", err)
			}

			// The processor of the queue verifies the same signature out of
			// the data of the job, where the request itself is gone.
			if err := VerifySigningString(sig.Algorithm, sig.Signature, sig.SigningString, c.PublicKey); err != nil {
				t.Fatalf("the port refuses the signing string of the library: %v", err)
			}
		})
	}
}

// TestThePortRefusesTheShapesItRefusesOnPurpose checks the few shapes of the
// vectors that the port refuses, and that the refusal is the one the
// registry of the port carries.
//
// The algorithm `rsa-sha1` is one the library verifies and the port refuses
// at the reading of the signature, because the hash of SHA-1 is retired. The
// mismatch case carries the signature of one key under the name of another:
// the library answers false for it, and the port refuses it at the check of
// the key.
func TestThePortRefusesTheShapesItRefusesOnPurpose(t *testing.T) {
	v := loadAcceptVectors(t)

	for _, c := range v.Cases {
		if c.Expect != "reject" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			r := acceptRequestOf(t, c)

			if _, err := VerifyWithOptions(r, c.PublicKey, vectorOptions); err == nil {
				t.Fatal("the port accepts the signature it must refuse")
			}

			// A shape the policy refuses is refused at the reading of the
			// signature, before any key is read.
			if c.Reason == "algorithm" {
				if _, err := ParseWithOptions(r, vectorOptions); err == nil {
					t.Error("the port reads a signature whose algorithm the policy refuses")
				}
				return
			}

			// A key of the wrong family is refused at the check of the key.
			// The reading of the signature alone does not see the key.
			if c.Reason == "key-type" {
				sig, err := ParseWithOptions(r, vectorOptions)
				if err != nil {
					t.Fatalf("the port refuses to read the signature: %v", err)
				}
				if err := VerifySigningString(sig.Algorithm, sig.Signature, sig.SigningString, c.PublicKey); err == nil {
					t.Error("the port verifies the signature of one key against the key of another")
				}
			}
		})
	}
}

// TestTheAlgorithmTableOfTheReading checks the algorithms the reading of a
// signature takes and the ones it refuses, before any key is involved.
//
// The table is the one of the library, without the hashes of SHA-1 and the
// keys of DSA, whose refusal the registry of the port carries.
func TestTheAlgorithmTableOfTheReading(t *testing.T) {
	cases := []struct {
		algorithm string
		want      bool
	}{
		{algorithm: "rsa-sha256", want: true},
		{algorithm: "rsa-sha512", want: true},
		{algorithm: "ecdsa-sha256", want: true},
		{algorithm: "ecdsa-sha512", want: true},
		{algorithm: "ed25519-sha256", want: true},
		{algorithm: "ed25519-sha512", want: true},
		{algorithm: "hs2019", want: true},
		{algorithm: "RSA-SHA256", want: true},
		{algorithm: "rsa-sha1", want: false},
		{algorithm: "dsa-sha256", want: false},
		{algorithm: "hmac-sha256", want: false},
		{algorithm: "sha256", want: false},
		{algorithm: "rsa-sha999", want: false},
		{algorithm: "rsa-sha256-sha512", want: false},
		{algorithm: "", want: false},
	}

	for _, c := range cases {
		t.Run("algorithm "+c.algorithm, func(t *testing.T) {
			r := &http.Request{
				Method: "POST",
				URL:    mustParse(t, "https://remote.example.com/inbox"),
				Header: http.Header{},
			}
			r.Header.Set("Date", "Thu, 22 Oct 2026 12:00:00 GMT")
			r.Header.Set(HeaderSignature, fmt.Sprintf(
				`keyId="https://local.example.com/users/xyz#main-key",algorithm=%q,headers="(request-target) date",signature="c2lnbmF0dXJl"`,
				c.algorithm))

			_, err := ParseWithOptions(r, vectorOptions)
			if c.want && err != nil {
				t.Errorf("the port refuses the algorithm: %v", err)
			}
			if !c.want && err == nil {
				t.Error("the port reads an algorithm the table refuses")
			}
		})
	}
}

// TestTheWindowOfTheSignatureParams checks the window the parameters
// `created` and `expires` of the signature hold, the way the library holds
// it at the reading of the signature.
//
// A signature that names itself made too far in the future, or expired too
// long ago, is out of the window, whatever the day of the request says.
func TestTheWindowOfTheSignatureParams(t *testing.T) {
	now := time.Now().Unix()
	cases := []struct {
		name    string
		created int64
		expires int64
		skew    time.Duration
		want    bool
	}{
		{name: "the signature of now", created: now, expires: now + 3600, skew: DefaultClockSkew, want: true},
		{name: "the signature of an hour ahead", created: now + 3600, expires: now + 7200, skew: DefaultClockSkew, want: false},
		{name: "the signature that expired an hour ago", created: now - 7200, expires: now - 3600, skew: DefaultClockSkew, want: false},
		{name: "the signature whose window the check does not hold", created: now + 3600, expires: now - 3600, skew: 0, want: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := signedRequestOfParams(t, c.created, c.expires)

			_, err := ParseWithOptions(r, Options{ClockSkew: c.skew})
			if c.want && err != nil {
				t.Errorf("the port refuses the signature: %v", err)
			}
			if !c.want && !errors.Is(err, ErrExpired) {
				t.Errorf("the port answered %v, want %v", err, ErrExpired)
			}
		})
	}
}

// TestTheParamOfTheWindowMustBeANumber checks that a parameter of the window
// that is not a number is refused.
//
// The library reads the parameter with a machine that takes digits alone,
// and a value it cannot read is a signature the port does not read either.
func TestTheParamOfTheWindowMustBeANumber(t *testing.T) {
	r := &http.Request{
		Method: "POST",
		URL:    mustParse(t, "https://remote.example.com/inbox"),
		Header: http.Header{},
	}
	r.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	r.Header.Set("Host", "remote.example.com")
	r.Header.Set(HeaderSignature, fmt.Sprintf(
		`keyId="https://local.example.com/users/xyz#main-key",algorithm="rsa-sha256",created=%q,headers="(created) date",signature="c2lnbmF0dXJl"`,
		"not-a-number"))

	if _, err := ParseWithOptions(r, vectorOptions); err == nil {
		t.Error("the port reads a signature whose created is not a number")
	}
}

// signedRequestOfParams signs a request that carries the parameters
// `created` and `expires`, with the key the test makes.
func signedRequestOfParams(t *testing.T, created, expires int64) *http.Request {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("make the key: %v", err)
	}

	signedHeaders := []string{"(request-target)", "host", "date"}
	signingString := strings.Join([]string{
		"(request-target): post /inbox",
		"host: remote.example.com",
		"date: " + time.Now().UTC().Format(http.TimeFormat),
	}, "\n")

	digest := sha256.Sum256([]byte(signingString))
	raw, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign the request: %v", err)
	}

	r := &http.Request{
		Method: "POST",
		URL:    mustParse(t, "https://remote.example.com/inbox"),
		Header: http.Header{},
	}
	r.Host = "remote.example.com"
	r.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	r.Header.Set(HeaderSignature, fmt.Sprintf(
		`keyId="https://local.example.com/users/xyz#main-key",algorithm="rsa-sha256",created=%d,expires=%d,headers=%q,signature=%q`,
		created, expires, strings.Join(signedHeaders, " "), base64.StdEncoding.EncodeToString(raw)))

	return r
}
