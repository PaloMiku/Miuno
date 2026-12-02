/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package keypair holds the RSA key pairs of the accounts of the instance.
//
// The upstream backend gives every account a key pair, and it signs the
// requests of the federation with the private key of the account. The
// upstream backend writes the keys in the PEM form, the public key as SPKI
// and the private key as PKCS#8, and the package here writes them the same
// way, so that the keys of the port and the keys of the upstream backend can
// be read by each other.
//
// Source: packages/backend/src/misc/gen-key-pair.ts
// Source: packages/backend/src/core/UserKeypairService.ts
package keypair

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
)

// ModulusLength is the length of the modulus of the keys of the port.
//
// The upstream backend generates the keys of the accounts with a modulus of
// 2048 bits, and the key of the account of the system has the same length.
const ModulusLength = 2048

// The types of the PEM blocks of the keys.
const (
	blockPublicKey  = "PUBLIC KEY"
	blockPrivateKey = "PRIVATE KEY"
	blockRSAPublic  = "RSA PUBLIC KEY"
	blockRSAPrivate = "RSA PRIVATE KEY"
)

// KeyPair holds a key pair of an account.
type KeyPair struct {
	// PublicKeyPEM is the public key in the PEM form of SPKI.
	PublicKeyPEM string

	// PrivateKeyPEM is the private key in the PEM form of PKCS#8.
	PrivateKeyPEM string
}

// Generate returns a new key pair.
//
// The keys are of the same shape as the ones the upstream backend generates:
// the public key is SPKI and the private key is PKCS#8, both in the PEM form.
func Generate() (*KeyPair, error) {
	return GenerateWithModulus(ModulusLength)
}

// GenerateWithModulus returns a new key pair with a modulus of the given
// length.
//
// The upstream backend takes the length of the modulus as an argument of its
// generator, and the port keeps the argument so that a caller that needs
// another length does not have to reach into the standard library.
func GenerateWithModulus(bits int) (*KeyPair, error) {
	if bits < 1024 {
		return nil, fmt.Errorf("keypair: the modulus of %d bits is too short", bits)
	}

	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, fmt.Errorf("keypair: generate the key: %w", err)
	}

	pair, err := FromKey(key)
	if err != nil {
		return nil, err
	}
	return pair, nil
}

// FromKey returns the PEM forms of a key.
//
// The private key is written as PKCS#8, the way the upstream backend writes
// it, and the public key is written as SPKI.
func FromKey(key *rsa.PrivateKey) (*KeyPair, error) {
	if key == nil {
		return nil, errors.New("keypair: the key is missing")
	}

	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("keypair: write the private key: %w", err)
	}

	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("keypair: write the public key: %w", err)
	}

	return &KeyPair{
		PublicKeyPEM:  string(pem.EncodeToMemory(&pem.Block{Type: blockPublicKey, Bytes: publicDER})),
		PrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: blockPrivateKey, Bytes: privateDER})),
	}, nil
}

// ParsePrivateKey reads a private key.
//
// The upstream backend keeps the keys of the old versions of Misskey, which
// are written as PKCS#1, and it rewrites them as PKCS#8 when it reads them.
// The port reads both forms, so that a key of an old installation can be
// used as it is.
//
// Source: packages/backend/src/core/UserKeypairService.ts
func ParsePrivateKey(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, errors.New("keypair: the private key is not a PEM block")
	}

	var parsed any
	var err error
	switch block.Type {
	case blockPrivateKey:
		parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case blockRSAPrivate:
		parsed, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	default:
		return nil, fmt.Errorf("keypair: the private key is of the unknown type %q", block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("keypair: read the private key: %w", err)
	}

	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("keypair: the private key is not a key of RSA")
	}
	return key, nil
}

// ParsePublicKey reads a public key.
//
// The public key of a remote account is written as SPKI by the upstream
// backend, and the old installations wrote it as PKCS#1, so both forms are
// read.
func ParsePublicKey(pemText string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, errors.New("keypair: the public key is not a PEM block")
	}

	var parsed any
	var err error
	switch block.Type {
	case blockPublicKey:
		parsed, err = x509.ParsePKIXPublicKey(block.Bytes)
	case blockRSAPublic:
		parsed, err = x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		return nil, fmt.Errorf("keypair: the public key is of the unknown type %q", block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("keypair: read the public key: %w", err)
	}

	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("keypair: the public key is not a key of RSA")
	}
	return key, nil
}

// PrivateKey returns the key of the pair in the form the signatures need.
//
// The upstream backend signs the requests of the federation with the key of
// the account, and the signature of the port is computed over that key.
func (p *KeyPair) PrivateKey() (*rsa.PrivateKey, error) {
	if p == nil || p.PrivateKeyPEM == "" {
		return nil, errors.New("keypair: the private key is missing")
	}
	return ParsePrivateKey(p.PrivateKeyPEM)
}

// PublicKey returns the key of the pair.
func (p *KeyPair) PublicKey() (*rsa.PublicKey, error) {
	if p == nil || p.PublicKeyPEM == "" {
		return nil, errors.New("keypair: the public key is missing")
	}
	return ParsePublicKey(p.PublicKeyPEM)
}

// KeyID returns the name the upstream backend gives the key of an account.
//
// The upstream backend names the key of an account after the address of the
// account and after the name of the key, the way it is written in
// `packages/backend/src/core/activitypub/ApRequestService.ts`.
func KeyID(instanceURL, userID string) string {
	return instanceURL + "/users/" + userID + "#main-key"
}
