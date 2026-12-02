/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webauthn

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
)

// Assertion is the answer of the browser to a request of a credential.
//
// The fields are the ones of the upstream AuthenticationResponseJSON, which the
// browser sends to the instance.
type Assertion struct {
	// ID is the identifier of the credential.
	ID string `json:"id"`
	// RawID is the identifier of the credential, in base64url.
	RawID string `json:"rawId"`
	// Type is the type of the credential.
	Type string `json:"type"`
	// Response holds the answer of the authenticator.
	Response struct {
		// ClientDataJSON is the data of the client, in base64url.
		ClientDataJSON string `json:"clientDataJSON"`
		// AuthenticatorData is the data of the authenticator, in base64url.
		AuthenticatorData string `json:"authenticatorData"`
		// Signature is the signature of the data, in base64url.
		Signature string `json:"signature"`
		// UserHandle is the handle of the account, in base64url.
		UserHandle string `json:"userHandle"`
	} `json:"response"`
}

// Credential is the credential of an account.
type Credential struct {
	// ID is the identifier of the credential.
	ID string
	// PublicKey is the public key of the credential, in the form of COSE.
	PublicKey []byte
	// Counter is the counter of the last signature of the credential.
	Counter int64
	// Transports names the ways the credential is reached.
	Transports []string
}

// Options are the values the verification compares the answer to.
type Options struct {
	// ExpectedChallenge is the challenge the instance asked for.
	ExpectedChallenge string
	// ExpectedOrigin is the address the answer has to come from.
	ExpectedOrigin string
	// ExpectedRPID is the identifier of the instance the answer is for.
	ExpectedRPID string
	// Credential is the credential the answer has to be for.
	Credential Credential
	// RequireUserVerification asks for the verification of the user.
	RequireUserVerification bool
}

// Result is the outcome of the verification.
type Result struct {
	// Verified reports whether the answer is a valid one.
	Verified bool
	// NewCounter is the counter of the signature.
	NewCounter int64
	// CredentialDeviceType names the kind of the device of the credential.
	CredentialDeviceType string
	// CredentialBackedUp reports whether the credential is backed up.
	CredentialBackedUp bool
}

// The flags of the data of the authenticator.
//
// The rules are the ones of the specification of WebAuthn, which the upstream
// backend follows through the package @simplewebauthn/server.
const (
	// FlagUserPresent marks that the user was there.
	FlagUserPresent = 0x01
	// FlagUserVerified marks that the user was verified.
	FlagUserVerified = 0x04
	// FlagBackupEligible marks that the credential may be backed up.
	FlagBackupEligible = 0x08
	// FlagBackupState marks that the credential is backed up.
	FlagBackupState = 0x10
	// FlagAttestedCredentialData marks that the data holds a credential.
	FlagAttestedCredentialData = 0x40
	// FlagExtensionData marks that the data holds the extensions.
	FlagExtensionData = 0x80
)

// The length of the data of the authenticator without the data of the
// credential and of the extensions.
//
// It is the hash of the identifier of the instance, the flags and the counter.
const authenticatorDataLength = 37

// Verify checks the answer of an authenticator.
//
// The rules are the ones of the upstream verifyAuthenticationResponse of the
// package @simplewebauthn/server: the data of the client has to name the
// challenge and the address of the instance, the data of the authenticator
// has to be for the instance, and the signature of the credential has to be a
// valid one.
//
// The answer that does not fit any rule is an error, and the answer whose
// signature is not the one of the credential is a result that is not verified.
// The upstream backend tells the two apart, and it answers the two in two
// different ways.
func Verify(assertion Assertion, opts Options) (*Result, error) {
	// The identifier of the credential has to be there, and it has to be the
	// same as the one of the raw data of the credential.
	if assertion.ID == "" {
		return nil, errors.New("webauthn: the answer holds no identifier of the credential")
	}
	if assertion.ID != assertion.RawID {
		return nil, errors.New("webauthn: the identifier of the credential is not the one of the raw data")
	}
	if assertion.Type != "public-key" {
		return nil, fmt.Errorf("webauthn: the kind of the credential is '%s', want public-key", assertion.Type)
	}

	clientDataJSON, err := decodeBase64URL(assertion.Response.ClientDataJSON)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the data of the client is not a base64url: %w", err)
	}
	authenticatorData, err := decodeBase64URL(assertion.Response.AuthenticatorData)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the data of the authenticator is not a base64url: %w", err)
	}
	signature, err := decodeBase64URL(assertion.Response.Signature)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the signature is not a base64url: %w", err)
	}

	// The data of the client.
	var client struct {
		Type        string  `json:"type"`
		Challenge   string  `json:"challenge"`
		Origin      string  `json:"origin"`
		CrossOrigin bool    `json:"crossOrigin"`
		TopOrigin   *string `json:"topOrigin"`
	}
	if err := json.Unmarshal(clientDataJSON, &client); err != nil {
		return nil, fmt.Errorf("webauthn: the data of the client is not a JSON: %w", err)
	}
	if client.Type != "webauthn.get" {
		return nil, errors.New("webauthn: the data of the client is not the answer of a request")
	}
	if client.Challenge != opts.ExpectedChallenge {
		return nil, errors.New("webauthn: the challenge of the answer is not the one of the instance")
	}
	if client.Origin != opts.ExpectedOrigin {
		return nil, errors.New("webauthn: the answer does not come from the instance")
	}
	// The upstream backend does not name the origin of the frame of the
	// answer, so an answer that names one is refused.
	if client.TopOrigin != nil && *client.TopOrigin != "" {
		return nil, errors.New("webauthn: the answer names the origin of the frame, which the instance does not know")
	}

	// The data of the authenticator.
	data, err := parseAuthenticatorData(authenticatorData)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte(opts.ExpectedRPID))
	if !bytes.Equal(data.RPIDHash, hash[:]) {
		return nil, errors.New("webauthn: the data of the authenticator is not for the instance")
	}
	if data.Flags&FlagUserPresent == 0 {
		return nil, errors.New("webauthn: the user was not there")
	}
	if opts.RequireUserVerification && data.Flags&FlagUserVerified == 0 {
		return nil, errors.New("webauthn: the user was not verified")
	}

	// The counter of the credential has to grow, so that a copy of the
	// authenticator is refused.
	//
	// The upstream backend reads the counter before it reads the signature.
	if data.Counter > 0 || opts.Credential.Counter > 0 {
		if data.Counter <= opts.Credential.Counter {
			return nil, errors.New("webauthn: the counter of the credential did not grow")
		}
	}

	// The kind of the device of the credential.
	//
	// The rules are the ones of the specification of WebAuthn: a credential
	// that may be backed up lives on more than one device.
	deviceType := "singleDevice"
	if data.Flags&FlagBackupEligible != 0 {
		deviceType = "multiDevice"
	}
	backedUp := data.Flags&FlagBackupState != 0

	// The signature of the credential.
	key, err := parseCOSEKey(opts.Credential.PublicKey)
	if err != nil {
		return nil, err
	}
	public, err := key.publicKey()
	if err != nil {
		return nil, err
	}
	clientHash := sha256.Sum256(clientDataJSON)
	message := make([]byte, 0, len(authenticatorData)+len(clientHash))
	message = append(message, authenticatorData...)
	message = append(message, clientHash[:]...)

	verified, err := verifySignature(public, key.Algorithm, message, signature)
	if err != nil {
		return nil, err
	}

	return &Result{
		Verified:             verified,
		NewCounter:           data.Counter,
		CredentialDeviceType: deviceType,
		CredentialBackedUp:   backedUp,
	}, nil
}

// authenticatorData is the data of an authenticator.
type authenticatorData struct {
	// RPIDHash is the hash of the identifier of the instance.
	RPIDHash []byte
	// Flags are the flags of the data.
	Flags byte
	// Counter is the counter of the credential.
	Counter int64
	// AAGUID is the identifier of the model of the authenticator, when the
	// data holds a credential.
	AAGUID []byte
	// CredentialID is the identifier of the credential, when the data holds a
	// credential.
	CredentialID []byte
	// CredentialPublicKey is the public key of the credential, in the form of
	// COSE, when the data holds a credential.
	CredentialPublicKey []byte
}

// parseAuthenticatorData reads the data of an authenticator.
//
// The rules are the ones of the upstream parseAuthenticatorData of the package
// @simplewebauthn/server: the data holds the hash of the identifier of the
// instance, the flags and the counter, and it may hold the data of the
// credential and the extensions, but it must not hold anything else.
func parseAuthenticatorData(raw []byte) (authenticatorData, error) {
	if len(raw) < authenticatorDataLength {
		return authenticatorData{}, fmt.Errorf("webauthn: the data of the authenticator is %d bytes, want at least %d", len(raw), authenticatorDataLength)
	}

	data := authenticatorData{
		RPIDHash: raw[:32],
		Flags:    raw[32],
		Counter:  int64(binary.BigEndian.Uint32(raw[33:37])),
	}

	rest := raw[authenticatorDataLength:]

	// The data of the credential, when the authenticator sends it.
	if data.Flags&FlagAttestedCredentialData != 0 {
		if len(rest) < 18 {
			return authenticatorData{}, errors.New("webauthn: the data of the credential of the authenticator is too short")
		}
		length := int(binary.BigEndian.Uint16(rest[16:18]))
		if len(rest) < 18+length {
			return authenticatorData{}, errors.New("webauthn: the data of the credential of the authenticator is too short")
		}
		data.AAGUID = rest[:16]
		data.CredentialID = rest[18 : 18+length]
		rest = rest[18+length:]

		used, err := cborSkip(rest)
		if err != nil {
			return authenticatorData{}, fmt.Errorf("webauthn: the key of the credential of the authenticator is not a value of CBOR: %w", err)
		}
		data.CredentialPublicKey = rest[:used]
		rest = rest[used:]
	}

	// The extensions, when the authenticator sends them.
	if data.Flags&FlagExtensionData != 0 {
		used, err := cborSkip(rest)
		if err != nil {
			return authenticatorData{}, fmt.Errorf("webauthn: the extensions of the authenticator are not a value of CBOR: %w", err)
		}
		rest = rest[used:]
	}

	if len(rest) != 0 {
		return authenticatorData{}, errors.New("webauthn: the data of the authenticator holds bytes that are not known")
	}

	return data, nil
}

// verifySignature checks the signature of the credential.
//
// The rules are the ones of the specification of WebAuthn: the signature is
// made over the data of the authenticator and over the hash of the data of the
// client.
//
// It reports whether the signature is the one of the credential, and it fails
// when the signature cannot be read at all.
func verifySignature(public crypto.PublicKey, algorithm int64, message, signature []byte) (bool, error) {
	switch algorithm {
	case coseAlgES256:
		key, ok := public.(*ecdsa.PublicKey)
		if !ok {
			return false, errors.New("webauthn: the key of the credential is not a key of a curve")
		}
		// The upstream backend reads the signature of a curve as a value of
		// ASN.1, and it refuses the other forms.
		var parsed struct {
			R *big.Int
			S *big.Int
		}
		if _, err := asn1.Unmarshal(signature, &parsed); err != nil {
			return false, fmt.Errorf("webauthn: the signature of the credential is not a value of ASN.1: %w", err)
		}
		if parsed.R == nil || parsed.S == nil {
			return false, errors.New("webauthn: the signature of the credential is not a value of ASN.1")
		}
		hash := sha256.Sum256(message)
		return ecdsa.Verify(key, hash[:], parsed.R, parsed.S), nil
	case coseAlgRS256:
		key, ok := public.(*rsa.PublicKey)
		if !ok {
			return false, errors.New("webauthn: the key of the credential is not a key of RSA")
		}
		hash := sha256.Sum256(message)
		if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, hash[:], signature); err != nil {
			if errors.Is(err, rsa.ErrVerification) {
				return false, nil
			}
			return false, fmt.Errorf("webauthn: the signature of the credential is not a valid one: %w", err)
		}
		return true, nil
	case coseAlgEdDSA:
		key, ok := public.(ed25519.PublicKey)
		if !ok {
			return false, errors.New("webauthn: the key of the credential is not a key of Ed25519")
		}
		return ed25519.Verify(key, message, signature), nil
	}
	return false, fmt.Errorf("webauthn: the algorithm %d is not supported", algorithm)
}

// decodeBase64URL reads a text of base64url.
//
// The browser sends the values of the answer of the authenticator in base64url
// without the padding, and the upstream backend writes the key of a credential
// the same way.
func decodeBase64URL(value string) ([]byte, error) {
	if raw, err := base64.RawURLEncoding.DecodeString(value); err == nil {
		return raw, nil
	}
	return base64.URLEncoding.DecodeString(value)
}
