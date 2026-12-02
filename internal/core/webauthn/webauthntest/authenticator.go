/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package webauthntest holds an authenticator for the tests.
//
// The authenticator signs the answers of the browser the way a real
// authenticator does, so that the tests of the port check the signatures of
// the credentials and not only the shape of the answers.
package webauthntest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/webauthn"
)

// Authenticator is an authenticator of the tests.
type Authenticator struct {
	// key is the private key of the credential.
	key *ecdsa.PrivateKey
	// credentialID is the identifier of the credential, in base64url.
	credentialID string
	// rawCredentialID is the identifier of the credential, before it is
	// written in base64url.
	rawCredentialID []byte
}

// New returns an authenticator of the tests.
//
// The credential of the authenticator has the given identifier.
//
// The rules of the specification of WebAuthn ask for the identifier of a
// credential in base64url, so the identifier of the credential is the raw one
// in base64url.
func New(t *testing.T, credentialID string) *Authenticator {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("make the key of the authenticator: %v", err)
	}

	raw := []byte(credentialID)

	return &Authenticator{
		key:             key,
		credentialID:    base64.RawURLEncoding.EncodeToString(raw),
		rawCredentialID: raw,
	}
}

// CredentialID returns the identifier of the credential.
func (a *Authenticator) CredentialID() string {
	return a.credentialID
}

// PublicKey returns the public key of the credential.
func (a *Authenticator) PublicKey() crypto.PublicKey {
	return &a.key.PublicKey
}

// LegacyPublicKey returns the public key of the credential in the form that
// the keys of the credentials had before the WebAuthn of the browser.
//
// The rules are the ones of the specification of WebAuthn: the key of a curve
// is the point of it without its head.
func (a *Authenticator) LegacyPublicKey(t *testing.T) []byte {
	t.Helper()

	out := make([]byte, 0, 65)
	out = append(out, 0x04)
	out = append(out, leftPad(a.key.X.Bytes(), 32)...)
	out = append(out, leftPad(a.key.Y.Bytes(), 32)...)
	return out
}

// leftPad fills a number with zeroes on the left, up to the given size.
func leftPad(value []byte, size int) []byte {
	if len(value) >= size {
		return value
	}

	out := make([]byte, size)
	copy(out[size-len(value):], value)
	return out
}

// COSEKey returns the public key of the credential, in the form of COSE.
//
// The upstream backend keeps the key of a credential in this form.
func (a *Authenticator) COSEKey(t *testing.T) []byte {
	t.Helper()

	raw, err := webauthn.EncodeCOSEKey(a.PublicKey())
	if err != nil {
		t.Fatalf("write the key of the credential: %v", err)
	}
	return raw
}

// Answer makes the answer of the browser.
//
// The rules are the ones of the specification of WebAuthn: the data of the
// client names the challenge and the address of the instance, and the data of
// the authenticator is for the instance.
func (a *Authenticator) Answer(t *testing.T, challenge, origin, rpID string, counter int64, flags byte) webauthn.Assertion {
	t.Helper()

	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   challenge,
		"origin":      origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("write the data of the client: %v", err)
	}

	hash := sha256.Sum256([]byte(rpID))
	authenticatorData := make([]byte, 0, 37)
	authenticatorData = append(authenticatorData, hash[:]...)
	authenticatorData = append(authenticatorData, flags)

	counterBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(counterBytes, uint32(counter))
	authenticatorData = append(authenticatorData, counterBytes...)

	clientHash := sha256.Sum256(clientData)
	message := make([]byte, 0, len(authenticatorData)+len(clientHash))
	message = append(message, authenticatorData...)
	message = append(message, clientHash[:]...)

	digest := sha256.Sum256(message)
	signature, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatalf("sign the data: %v", err)
	}

	assertion := webauthn.Assertion{
		ID:    a.credentialID,
		RawID: a.credentialID,
		Type:  "public-key",
	}
	assertion.Response.ClientDataJSON = base64.RawURLEncoding.EncodeToString(clientData)
	assertion.Response.AuthenticatorData = base64.RawURLEncoding.EncodeToString(authenticatorData)
	assertion.Response.Signature = base64.RawURLEncoding.EncodeToString(signature)

	return assertion
}
