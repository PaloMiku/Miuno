/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webpush

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// The parts of the signature of the fourth version of the web push.
const (
	// vapidAlgorithm is the name of the signature of the claims.
	vapidAlgorithm = "ES256"
	// vapidExpiration is the time the claims of the signature live.
	//
	// The rules are the ones of the library of the push notifications of the
	// web, which lets the signature live for twelve hours.
	vapidExpiration = 12 * time.Hour
	// vapidHeader is the head of the signature.
	//
	// The rules are the ones of the library of the push notifications of the
	// web, which writes the name of the kind of the signature.
	vapidHeader = `{"typ":"JWT","alg":"` + vapidAlgorithm + `"}`
)

// claims are the claims of the signature of the fourth version of the web
// push.
//
// The rules are the ones of the library of the push notifications of the web:
// the claims name the service of the push, the moment the signature dies and
// the address of the application.
type claims struct {
	// Audience is the origin of the service of the push.
	Audience string `json:"aud"`
	// Expiration is the moment the signature dies, in seconds since the
	// beginning of the year 1970.
	Expiration int64 `json:"exp"`
	// Subject is the address of the application.
	Subject string `json:"sub"`
}

// sign writes the signature of the claims of the fourth version of the web
// push.
//
// The rules are the ones of the library of the push notifications of the web:
// the claims are signed with the curve of the prime of 256 bits, and the
// signature is the two numbers of the signature, one after the other.
func (k Keys) sign(audience, subject string, now time.Time) (string, error) {
	key, err := k.privateKey()
	if err != nil {
		return "", err
	}

	body, err := json.Marshal(claims{
		Audience:   audience,
		Expiration: now.Add(vapidExpiration).Unix(),
		Subject:    subject,
	})
	if err != nil {
		return "", fmt.Errorf("webpush: write the claims of the signature: %w", err)
	}

	signing := base64.RawURLEncoding.EncodeToString([]byte(vapidHeader)) + "." +
		base64.RawURLEncoding.EncodeToString(body)

	digest := sha256.Sum256([]byte(signing))

	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", fmt.Errorf("webpush: sign the claims: %w", err)
	}

	// The signature of the kind of the curve is the two numbers of it, one
	// after the other, and not the form of the certificates.
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])

	return signing + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// GenerateKeys returns a pair of the keys of the application.
//
// The public key is the point of the curve of the prime of 256 bits in the
// form that the browser reads it, and the private key is the number of the
// curve: the pair is what the subscription of a browser and the signature of
// the notifications of it need.
//
// The pair is made once for an instance and kept, because a browser subscribes
// with the public key of the instance and a notification signed with another
// key is refused by the service of the push.
func GenerateKeys() (Keys, error) {
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return Keys{}, fmt.Errorf("webpush: generate the key of the application: %w", err)
	}

	return Keys{
		PublicKey:  base64.RawURLEncoding.EncodeToString(private.PublicKey().Bytes()),
		PrivateKey: base64.RawURLEncoding.EncodeToString(private.Bytes()),
	}, nil
}

// privateKey returns the private key of the application.
//
// The rules are the ones of the library of the push notifications of the web:
// the private key is the number of the curve of the prime of 256 bits.
func (k Keys) privateKey() (*ecdsa.PrivateKey, error) {
	scalar, err := base64.RawURLEncoding.DecodeString(k.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the private key of the application: %w", err)
	}
	if len(scalar) != 32 {
		return nil, fmt.Errorf("webpush: the private key of the application is of %d bytes, want 32", len(scalar))
	}

	curve, err := ecdh.P256().NewPrivateKey(scalar)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the private key of the application: %w", err)
	}

	// The library of the standard library reads the private key of the curve
	// out of a certificate, and the port writes that certificate itself, for
	// the number of the curve is all that the library of the push
	// notifications of the web keeps.
	return parseECPrivateKey(scalar, curve.PublicKey().Bytes())
}

// The parts of the certificate of the private key of the curve.
var (
	// ecPrivateKeyVersion is the number of the version of the certificate of
	// the private key of the curve.
	ecPrivateKeyVersion = []byte{0x02, 0x01, 0x01}
	// ecPrivateKeyNamedCurve is the name of the curve of the prime of 256
	// bits, in the form of the certificates.
	ecPrivateKeyNamedCurve = []byte{
		0xa0, 0x0a, 0x06, 0x08,
		0x2a, 0x86, 0x48, 0xce, 0x3d, 0x03, 0x01, 0x07,
	}
)

// parseECPrivateKey reads the private key of the curve of the prime of 256
// bits out of the number of the curve and the point of it.
//
// The rules are the ones of the library of the standard library, which reads
// the certificate of the private key of the curve.
func parseECPrivateKey(scalar, public []byte) (*ecdsa.PrivateKey, error) {
	body := []byte{}
	body = append(body, ecPrivateKeyVersion...)
	body = append(body, 0x04, byte(len(scalar)))
	body = append(body, scalar...)
	body = append(body, ecPrivateKeyNamedCurve...)
	body = append(body, 0xa1, byte(len(public)+3), 0x03, byte(len(public)+1), 0x00)
	body = append(body, public...)

	der := make([]byte, 0, len(body)+2)
	der = append(der, 0x30, byte(len(body)))
	der = append(der, body...)

	key, err := x509.ParseECPrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the private key of the application: %w", err)
	}
	return key, nil
}
