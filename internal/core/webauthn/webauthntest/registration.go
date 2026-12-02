/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webauthntest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/webauthn"
)

// The formats of a proof of a credential that the tests make.
const (
	// FormatNone is a proof without a statement.
	FormatNone = "none"
	// FormatPacked is a proof whose signature is made by the key of the
	// credential itself.
	FormatPacked = "packed"
	// FormatUnknown is a proof of a format that the instance does not know.
	FormatUnknown = "tpm"
)

// aaguid is the model of the authenticator of the tests.
//
// The rules of the keys of U2F ask for a model of nothing, and the tests of
// the other formats do not look at it.
var aaguid = make([]byte, 16)

// Registration makes the answer of the browser to a request of a credential.
//
// The rules are the ones of the specification of WebAuthn: the data of the
// client names the challenge and the address of the instance, the data of the
// authenticator holds the credential and the key of it, and the proof of the
// credential is of the given format.
func (a *Authenticator) Registration(t *testing.T, challenge, origin, rpID, format string, counter int64, flags byte) webauthn.Registration {
	t.Helper()

	return a.RegistrationWithSignature(t, challenge, origin, rpID, format, counter, flags, nil)
}

// RegistrationWithSignature makes the answer of the browser to a request of a
// credential, with a signature that the caller gives.
//
// A signature that is nil is the one of the key of the credential itself.
func (a *Authenticator) RegistrationWithSignature(t *testing.T, challenge, origin, rpID, format string, counter int64, flags byte, signature []byte) webauthn.Registration {
	t.Helper()

	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   challenge,
		"origin":      origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("write the data of the client: %v", err)
	}

	credentialID := a.rawCredentialID
	authData := a.authData(t, rpID, counter, flags, credentialID)

	var statement []byte
	switch format {
	case FormatNone:
		statement = cborMap()
	case FormatPacked:
		if signature == nil {
			// The authenticator proves the credential with its own key.
			signature = a.Signature(t, challenge, origin, rpID, counter, flags)
		}
		statement = cborMap(
			cborText("alg"), cborNumber(-7),
			cborText("sig"), cborBytes(signature),
		)
	default:
		// The proof of a format that the instance does not know holds no
		// statement.
		statement = cborMap()
	}

	registration := webauthn.Registration{
		ID:    base64.RawURLEncoding.EncodeToString(credentialID),
		RawID: base64.RawURLEncoding.EncodeToString(credentialID),
		Type:  "public-key",
	}
	registration.Response.ClientDataJSON = base64.RawURLEncoding.EncodeToString(clientData)
	registration.Response.AttestationObject = base64.RawURLEncoding.EncodeToString(attestationObject(format, statement, authData))
	registration.Response.Transports = []string{"internal"}

	return registration
}

// Signature returns the signature that the authenticator makes for a proof of
// a credential.
//
// The rules are the ones of the specification of WebAuthn: the signature is
// made over the data of the authenticator and over the hash of the data of
// the client.
func (a *Authenticator) Signature(t *testing.T, challenge, origin, rpID string, counter int64, flags byte) []byte {
	t.Helper()

	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   challenge,
		"origin":      origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("write the data of the client: %v", err)
	}

	authData := a.authData(t, rpID, counter, flags, a.rawCredentialID)

	digest := sha256.Sum256(append(append([]byte{}, authData...), sha256Sum(clientData)...))
	signature, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatalf("sign the data: %v", err)
	}
	return signature
}

// authData makes the data of the authenticator of a registration.
//
// The rules are the ones of the specification of WebAuthn: the data holds the
// hash of the identifier of the instance, the flags, the counter, the model of
// the authenticator, the identifier of the credential and the key of it.
func (a *Authenticator) authData(t *testing.T, rpID string, counter int64, flags byte, credentialID []byte) []byte {
	t.Helper()

	hash := sha256.Sum256([]byte(rpID))

	out := make([]byte, 0, 37+18+len(credentialID))
	out = append(out, hash[:]...)
	out = append(out, flags)

	counterBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(counterBytes, uint32(counter))
	out = append(out, counterBytes...)

	out = append(out, aaguid...)

	lengthBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(lengthBytes, uint16(len(credentialID)))
	out = append(out, lengthBytes...)
	out = append(out, credentialID...)

	key, err := webauthn.EncodeCOSEKey(crypto.PublicKey(&a.key.PublicKey))
	if err != nil {
		t.Fatalf("write the key of the credential: %v", err)
	}
	out = append(out, key...)

	return out
}

// attestationObject makes the proof of a credential.
//
// The rules are the ones of the specification of WebAuthn: the proof is a map
// of CBOR that names the format of it, holds the statement of it and the data
// of the authenticator.
func attestationObject(format string, statement, authData []byte) []byte {
	out := []byte{0xa3}
	out = append(out, cborText("fmt")...)
	out = append(out, cborText(format)...)
	out = append(out, cborText("attStmt")...)
	out = append(out, statement...)
	out = append(out, cborText("authData")...)
	out = append(out, cborBytes(authData)...)
	return out
}

// cborMap makes a map of CBOR whose keys are texts.
//
// The entries are the pairs of a key and a value.
func cborMap(entries ...[]byte) []byte {
	out := []byte{0xa0 | byte(len(entries)/2)}
	for _, entry := range entries {
		out = append(out, entry...)
	}
	return out
}

// cborText makes a text of CBOR.
func cborText(value string) []byte {
	raw := []byte(value)
	return append(cborHead(3, len(raw)), raw...)
}

// cborBytes makes a byte string of CBOR.
func cborBytes(value []byte) []byte {
	return append(cborHead(2, len(value)), value...)
}

// cborNumber makes a number of CBOR.
func cborNumber(value int64) []byte {
	if value < 0 {
		return cborHead(1, int(-1-value))
	}
	return cborHead(0, int(value))
}

// cborHead makes the head of a value of CBOR.
func cborHead(major byte, length int) []byte {
	switch {
	case length < 24:
		return []byte{major<<5 | byte(length)}
	case length < 1<<8:
		return []byte{major<<5 | 24, byte(length)}
	default:
		return []byte{major<<5 | 25, byte(length >> 8), byte(length)}
	}
}

// sha256Sum reads the digest of a byte string.
func sha256Sum(raw []byte) []byte {
	sum := sha256.Sum256(raw)
	return sum[:]
}
