/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webauthn

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// Registration is the answer of the browser to a request of a credential.
//
// The fields are the ones of the upstream RegistrationResponseJSON, which the
// browser sends to the instance.
type Registration struct {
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
		// AttestationObject is the proof of the credential, in base64url.
		AttestationObject string `json:"attestationObject"`
		// Transports names the ways the credential is reached.
		Transports []string `json:"transports"`
	} `json:"response"`
}

// RegistrationOptions are the values the verification compares the answer to.
type RegistrationOptions struct {
	// ExpectedChallenge is the challenge the instance asked for.
	ExpectedChallenge string
	// ExpectedOrigin is the address the answer has to come from.
	ExpectedOrigin string
	// ExpectedRPID is the identifier of the instance the answer is for.
	ExpectedRPID string
	// SupportedAlgorithms are the algorithms of the keys that the instance
	// accepts.
	SupportedAlgorithms []int64
}

// RegistrationResult is the outcome of the verification of a registration.
type RegistrationResult struct {
	// Format names the format of the proof of the credential.
	Format string
	// AAGUID is the identifier of the model of the authenticator.
	AAGUID string
	// CredentialID is the identifier of the credential, in base64url.
	CredentialID string
	// PublicKey is the public key of the credential, in the form of COSE.
	PublicKey []byte
	// Counter is the counter of the credential.
	Counter int64
	// Transports names the ways the credential is reached.
	Transports []string
	// UserVerified reports whether the user was verified.
	UserVerified bool
	// CredentialDeviceType names the kind of the device of the credential.
	CredentialDeviceType string
	// CredentialBackedUp reports whether the credential is backed up.
	CredentialBackedUp bool
}

// The algorithms of the keys of a credential that the instance accepts.
//
// The rules are the ones of the upstream generateRegistrationOptions of the
// package @simplewebauthn/server, which offers the three kinds of keys that
// the authenticators make.
var supportedAlgorithms = []int64{coseAlgEdDSA, coseAlgES256, coseAlgRS256}

// VerifyRegistration checks the answer of an authenticator that makes a
// credential.
//
// The rules are the ones of the upstream verifyRegistrationResponse of the
// package @simplewebauthn/server: the data of the client has to name the
// challenge and the address of the instance, the data of the authenticator has
// to be for the instance, and the proof of the credential has to be a valid
// one.
func VerifyRegistration(registration Registration, opts RegistrationOptions) (*RegistrationResult, error) {
	// The identifier of the credential has to be there, and it has to be the
	// same as the one of the raw data of the credential.
	if registration.ID == "" {
		return nil, errors.New("webauthn: the answer holds no identifier of the credential")
	}
	if registration.ID != registration.RawID {
		return nil, errors.New("webauthn: the identifier of the credential is not the one of the raw data")
	}
	if registration.Type != "public-key" {
		return nil, fmt.Errorf("webauthn: the kind of the credential is '%s', want public-key", registration.Type)
	}

	clientDataJSON, err := decodeBase64URL(registration.Response.ClientDataJSON)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the data of the client is not a base64url: %w", err)
	}
	attestationObject, err := decodeBase64URL(registration.Response.AttestationObject)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the proof of the credential is not a base64url: %w", err)
	}

	// The data of the client.
	var client struct {
		Type      string `json:"type"`
		Challenge string `json:"challenge"`
		Origin    string `json:"origin"`
	}
	if err := json.Unmarshal(clientDataJSON, &client); err != nil {
		return nil, fmt.Errorf("webauthn: the data of the client is not a JSON: %w", err)
	}
	if client.Type != "webauthn.create" {
		return nil, errors.New("webauthn: the data of the client is not the answer of a request of a credential")
	}
	if client.Challenge != opts.ExpectedChallenge {
		return nil, errors.New("webauthn: the challenge of the answer is not the one of the instance")
	}
	if client.Origin != opts.ExpectedOrigin {
		return nil, errors.New("webauthn: the answer does not come from the instance")
	}

	// The proof of the credential.
	proof, err := cborDecode(attestationObject)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the proof of the credential is not a value of CBOR: %w", err)
	}
	if proof.kind != cborMap {
		return nil, errors.New("webauthn: the proof of the credential is not a map of CBOR")
	}

	formatValue, ok := textEntry(proof, "fmt")
	if !ok || formatValue.kind != cborText {
		return nil, errors.New("webauthn: the proof of the credential holds no format")
	}
	statementValue, ok := textEntry(proof, "attStmt")
	if !ok || statementValue.kind != cborMap {
		return nil, errors.New("webauthn: the proof of the credential holds no statement")
	}
	authDataValue, ok := textEntry(proof, "authData")
	if !ok {
		return nil, errors.New("webauthn: the proof of the credential holds no data of the authenticator")
	}
	authData, ok := authDataValue.byteString()
	if !ok {
		return nil, errors.New("webauthn: the data of the authenticator of the proof is not a byte string")
	}

	// The data of the authenticator.
	data, err := parseAuthenticatorData(authData)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte(opts.ExpectedRPID))
	if !bytesEqual(data.RPIDHash, hash[:]) {
		return nil, errors.New("webauthn: the data of the authenticator is not for the instance")
	}
	if data.Flags&FlagUserPresent == 0 {
		return nil, errors.New("webauthn: the user was not there")
	}
	if data.Flags&FlagUserVerified == 0 {
		return nil, errors.New("webauthn: the user was not verified")
	}
	if len(data.CredentialID) == 0 {
		return nil, errors.New("webauthn: the authenticator holds no identifier of the credential")
	}
	if len(data.CredentialPublicKey) == 0 {
		return nil, errors.New("webauthn: the authenticator holds no key of the credential")
	}
	if len(data.AAGUID) == 0 {
		return nil, errors.New("webauthn: the authenticator holds no identifier of its model")
	}

	// The key of the credential has to be one of the kinds that the instance
	// accepts.
	key, err := parseCOSEKey(data.CredentialPublicKey)
	if err != nil {
		return nil, err
	}
	if !algorithmAccepted(key.Algorithm, opts.SupportedAlgorithms) {
		return nil, fmt.Errorf("webauthn: the algorithm of the key of the credential is %d, which the instance does not accept", key.Algorithm)
	}

	// The proof of the credential.
	clientDataHash := sha256.Sum256(clientDataJSON)
	verified, err := verifyAttestation(attestation{
		Format:              formatValue.text,
		Statement:           statementValue,
		AuthData:            authData,
		ClientDataHash:      clientDataHash[:],
		RPIDHash:            data.RPIDHash,
		CredentialID:        data.CredentialID,
		CredentialPublicKey: data.CredentialPublicKey,
		AAGUID:              data.AAGUID,
		Key:                 key,
	})
	if err != nil {
		return nil, err
	}
	if !verified {
		return nil, errors.New("webauthn: the proof of the credential is not a valid one")
	}

	// The key of the credential is written the way the upstream backend writes
	// it, so that a key that is read again is the same one.
	publicKey, err := cborCanonicalize(data.CredentialPublicKey)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the key of the credential is not a value of CBOR: %w", err)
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

	return &RegistrationResult{
		Format:               formatValue.text,
		AAGUID:               fmt.Sprintf("%x", data.AAGUID),
		CredentialID:         base64.RawURLEncoding.EncodeToString(data.CredentialID),
		PublicKey:            publicKey,
		Counter:              data.Counter,
		Transports:           registration.Response.Transports,
		UserVerified:         data.Flags&FlagUserVerified != 0,
		CredentialDeviceType: deviceType,
		CredentialBackedUp:   backedUp,
	}, nil
}

// algorithmAccepted reports whether the instance accepts the algorithm of a
// key of a credential.
func algorithmAccepted(algorithm int64, accepted []int64) bool {
	if len(accepted) == 0 {
		accepted = supportedAlgorithms
	}
	for _, candidate := range accepted {
		if candidate == algorithm {
			return true
		}
	}
	return false
}

// bytesEqual reports whether the two byte strings are the same.
func bytesEqual(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
