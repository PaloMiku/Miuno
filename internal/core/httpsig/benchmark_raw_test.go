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
	"testing"
)

var rawBenchmarkPayload = []byte(`{"@context":"https://www.w3.org/ns/activitystreams","type":"Create","actor":"https://other.example/users/actor","object":{"type":"Note","content":"hello"}}`)

// BenchmarkRawRSASign measures RSA-SHA256 without the HTTP header work. It is
// the number to compare with a raw crypto.sign call in another runtime.
func BenchmarkRawRSASign(b *testing.B) {
	digest := sha256.Sum256(rawBenchmarkPayload)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := rsa.SignPKCS1v15(rand.Reader, benchmarkKey, crypto.SHA256, digest[:]); err != nil {
			b.Fatalf("sign: %v", err)
		}
	}
}

// BenchmarkRawRSAVerify measures verification with a signature made before
// the timer starts. The existing BenchmarkVerify includes a Sign in every
// iteration and therefore cannot answer the verify-only cost.
func BenchmarkRawRSAVerify(b *testing.B) {
	digest := sha256.Sum256(rawBenchmarkPayload)
	signature, err := rsa.SignPKCS1v15(rand.Reader, benchmarkKey, crypto.SHA256, digest[:])
	if err != nil {
		b.Fatalf("prepare signature: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if err := rsa.VerifyPKCS1v15(&benchmarkKey.PublicKey, crypto.SHA256, digest[:], signature); err != nil {
			b.Fatalf("verify: %v", err)
		}
	}
}
