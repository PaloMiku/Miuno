/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webauthn

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"errors"
	"fmt"
	"math/big"
)

// The kinds of the keys of COSE.
//
// The upstream backend reads the public key of a credential with the package
// @simplewebauthn/server, which knows the same kinds.
const (
	// coseKeyTypeOKP is a key of an octet key pair.
	coseKeyTypeOKP = 1
	// coseKeyTypeEC2 is a key of an elliptic curve with two coordinates.
	coseKeyTypeEC2 = 2
	// coseKeyTypeRSA is a key of RSA.
	coseKeyTypeRSA = 3
)

// The algorithms of the signatures of COSE that the port knows.
const (
	// coseAlgES256 is ECDSA with the curve P-256 and the hash SHA-256.
	coseAlgES256 = -7
	// coseAlgEdDSA is Ed25519.
	coseAlgEdDSA = -8
	// coseAlgRS256 is RSA with the padding PKCS#1 v1.5 and the hash SHA-256.
	coseAlgRS256 = -257
)

// The curves of the keys of COSE that the port knows.
const (
	// coseCurveP256 is the curve P-256.
	coseCurveP256 = 1
	// coseCurveEd25519 is the curve Ed25519.
	coseCurveEd25519 = 6
)

// coseKey is the public key of a credential, in the form of COSE.
//
// The upstream backend keeps the key of a credential in this form, in the
// column publicKey of the table of the security keys.
type coseKey struct {
	// KeyType is the kind of the key.
	KeyType int64
	// Algorithm is the algorithm of the signatures of the key.
	Algorithm int64
	// Curve is the curve of the key.
	Curve int64
	// X is the first part of the key of an elliptic curve.
	X []byte
	// Y is the second part of the key of an elliptic curve.
	Y []byte
	// Modulus is the modulus of the key of RSA.
	Modulus []byte
	// Exponent is the exponent of the key of RSA.
	Exponent []byte
}

// parseCOSEKey reads the public key of a credential.
//
// The key is a map of COSE, the way the upstream backend writes it.
func parseCOSEKey(raw []byte) (*coseKey, error) {
	value, err := cborDecode(raw)
	if err != nil {
		return nil, err
	}
	if value.kind != cborMap {
		return nil, errors.New("webauthn: the key of the credential is not a map of CBOR")
	}

	key := &coseKey{}

	// The kind of the key comes first, because the meaning of the other
	// entries depends on it.
	for _, entry := range value.entries {
		if entry.key != 1 {
			continue
		}
		number, ok := entry.value.integer()
		if !ok {
			return nil, errors.New("webauthn: the kind of the key of the credential is not a number")
		}
		key.KeyType = number
	}

	for _, entry := range value.entries {
		switch entry.key {
		case 1:
		case 3:
			number, ok := entry.value.integer()
			if !ok {
				return nil, errors.New("webauthn: the algorithm of the key of the credential is not a number")
			}
			key.Algorithm = number
		case -1:
			if key.KeyType == coseKeyTypeRSA {
				modulus, ok := entry.value.byteString()
				if !ok {
					return nil, errors.New("webauthn: the modulus of the key of the credential is not a byte string")
				}
				key.Modulus = modulus
				continue
			}
			number, ok := entry.value.integer()
			if !ok {
				return nil, errors.New("webauthn: the curve of the key of the credential is not a number")
			}
			key.Curve = number
		case -2:
			if key.KeyType == coseKeyTypeRSA {
				exponent, ok := entry.value.byteString()
				if !ok {
					return nil, errors.New("webauthn: the exponent of the key of the credential is not a byte string")
				}
				key.Exponent = exponent
				continue
			}
			first, ok := entry.value.byteString()
			if !ok {
				return nil, errors.New("webauthn: the first part of the key of the credential is not a byte string")
			}
			key.X = first
		case -3:
			second, ok := entry.value.byteString()
			if !ok {
				return nil, errors.New("webauthn: the second part of the key of the credential is not a byte string")
			}
			key.Y = second
		}
	}

	return key, nil
}

// publicKey turns the key of COSE into a public key of Go.
//
// The upstream backend hands the key of COSE to the library of the browser,
// which knows the same kinds of keys.
func (k *coseKey) publicKey() (crypto.PublicKey, error) {
	switch k.KeyType {
	case coseKeyTypeEC2:
		if k.Algorithm != coseAlgES256 {
			return nil, fmt.Errorf("webauthn: the curve with the algorithm %d is not supported", k.Algorithm)
		}
		if k.Curve != coseCurveP256 {
			return nil, fmt.Errorf("webauthn: the curve %d is not supported", k.Curve)
		}
		// The point of the curve is built through the parser of the standard
		// library, because the coordinates came in from an authenticator of
		// another party, and a point that lies off the curve is not a
		// public key at all. Writing the coordinates into the struct by
		// hand would skip that check.
		uncompressed := make([]byte, 0, 1+2*((elliptic.P256().Params().BitSize+7)/8))
		uncompressed = append(uncompressed, 0x04)
		uncompressed = append(uncompressed, leftPad(k.X, (elliptic.P256().Params().BitSize+7)/8)...)
		uncompressed = append(uncompressed, leftPad(k.Y, (elliptic.P256().Params().BitSize+7)/8)...)
		return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), uncompressed)
	case coseKeyTypeRSA:
		if k.Algorithm != coseAlgRS256 {
			return nil, fmt.Errorf("webauthn: the key of RSA with the algorithm %d is not supported", k.Algorithm)
		}
		exponent := new(big.Int).SetBytes(k.Exponent)
		if !exponent.IsInt64() || exponent.Int64() > (1<<31)-1 {
			return nil, errors.New("webauthn: the exponent of the key of the credential is too large")
		}
		return &rsa.PublicKey{
			N: new(big.Int).SetBytes(k.Modulus),
			E: int(exponent.Int64()),
		}, nil
	case coseKeyTypeOKP:
		if k.Algorithm != coseAlgEdDSA {
			return nil, fmt.Errorf("webauthn: the key of an octet key pair with the algorithm %d is not supported", k.Algorithm)
		}
		if k.Curve != coseCurveEd25519 {
			return nil, fmt.Errorf("webauthn: the curve %d is not supported", k.Curve)
		}
		if len(k.X) != ed25519.PublicKeySize {
			return nil, errors.New("webauthn: the key of the credential has no length")
		}
		return ed25519.PublicKey(k.X), nil
	}
	return nil, fmt.Errorf("webauthn: the kind of key %d is not supported", k.KeyType)
}

// EncodeCOSEKey renders the public key of a credential in the form of COSE.
//
// The upstream backend writes the key of a credential in this form, so that
// the browser and the backend agree on the kind of the key.
func EncodeCOSEKey(key crypto.PublicKey) ([]byte, error) {
	switch public := key.(type) {
	case *ecdsa.PublicKey:
		if public.Curve != elliptic.P256() {
			return nil, fmt.Errorf("webauthn: the curve of the key is not supported")
		}
		// The point of the key is written with the method of the standard
		// library, which writes it in the form of the point without its
		// head and which refuses a point that lies off the curve.
		point, err := public.Bytes()
		if err != nil {
			return nil, fmt.Errorf("webauthn: the key of the credential is not a point of the curve: %w", err)
		}
		size := (public.Curve.Params().BitSize + 7) / 8
		return coseEncode(map[int64]cborValue{
			1:  {kind: cborUnsigned, number: coseKeyTypeEC2},
			3:  {kind: cborNegative, number: coseAlgES256},
			-1: {kind: cborUnsigned, number: coseCurveP256},
			-2: {kind: cborBytes, bytes: leftPad(point[1:1+size], size)},
			-3: {kind: cborBytes, bytes: leftPad(point[1+size:], size)},
		})
	case *rsa.PublicKey:
		return coseEncode(map[int64]cborValue{
			1:  {kind: cborUnsigned, number: coseKeyTypeRSA},
			3:  {kind: cborNegative, number: coseAlgRS256},
			-1: {kind: cborBytes, bytes: public.N.Bytes()},
			-2: {kind: cborBytes, bytes: big.NewInt(int64(public.E)).Bytes()},
		})
	case ed25519.PublicKey:
		return coseEncode(map[int64]cborValue{
			1:  {kind: cborUnsigned, number: coseKeyTypeOKP},
			3:  {kind: cborNegative, number: coseAlgEdDSA},
			-1: {kind: cborUnsigned, number: coseCurveEd25519},
			-2: {kind: cborBytes, bytes: public},
		})
	}
	return nil, fmt.Errorf("webauthn: the kind of key %T is not supported", key)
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
