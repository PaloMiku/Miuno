/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package updater

import (
	"errors"
	"fmt"
	"os"
	"strings"

	minisign "github.com/jedisct1/go-minisign"
)

// TrustedKey is one configured minisign public key.
type TrustedKey struct {
	Path      string
	PublicKey minisign.PublicKey
}

// Info returns the public identity of the key, suitable for status answers.
func (k TrustedKey) Info() PublicKeyInfo {
	return PublicKeyInfo{
		ID:        fmt.Sprintf("%X", k.PublicKey.KeyId[:]),
		Algorithm: publicKeyAlgorithm(k.PublicKey.SignatureAlgorithm),
	}
}

func publicKeyAlgorithm(algorithm [2]byte) string {
	switch string(algorithm[:]) {
	case "Ed":
		return "ed25519"
	case "SL":
		return "slh-dsa"
	default:
		return fmt.Sprintf("unknown:%x", algorithm[:])
	}
}

// LoadPublicKeys loads every configured minisign public key file.
func LoadPublicKeys(paths []string) ([]TrustedKey, error) {
	if len(paths) == 0 {
		return nil, errors.New("updater: at least one minisign public key is required")
	}
	keys := make([]TrustedKey, 0, len(paths))
	seen := make(map[string]string, len(paths))
	for _, path := range paths {
		clean := strings.TrimSpace(path)
		if clean == "" {
			return nil, errors.New("updater: public key path is empty")
		}
		// The path is supplied by the administrator in the service configuration.
		raw, err := os.ReadFile(clean) //nolint:gosec
		if err != nil {
			return nil, fmt.Errorf("updater: read public key %s: %w", clean, err)
		}
		key, err := minisign.DecodePublicKey(string(raw))
		if err != nil {
			return nil, fmt.Errorf("updater: parse public key %s: %w", clean, err)
		}
		trusted := TrustedKey{Path: clean, PublicKey: key}
		id := trusted.Info().ID
		if previous, duplicate := seen[id]; duplicate {
			return nil, fmt.Errorf("updater: public key %s duplicates %s", clean, previous)
		}
		seen[id] = clean
		keys = append(keys, trusted)
	}
	return keys, nil
}

// VerifyDetached verifies data against a detached minisign signature with any trusted key.
func VerifyDetached(keys []TrustedKey, data, signature []byte) (TrustedKey, error) {
	if len(keys) == 0 {
		return TrustedKey{}, errors.New("updater: no trusted public key is configured")
	}
	sig, err := minisign.DecodeSignature(string(signature))
	if err != nil {
		return TrustedKey{}, fmt.Errorf("updater: parse minisign signature: %w", err)
	}
	for _, key := range keys {
		keyCopy := key.PublicKey
		valid, err := keyCopy.Verify(data, sig)
		if err == nil && valid {
			return key, nil
		}
	}
	return TrustedKey{}, errors.New("updater: signature is not valid for any trusted key")
}
