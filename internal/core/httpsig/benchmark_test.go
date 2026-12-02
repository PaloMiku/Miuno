/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package httpsig

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/url"
	"testing"
	"time"
)

// The benchmarks of the package measure the two paths of the signature of a
// request: the one that makes it and the one that checks it.
//
// The federation of the instance is the path that makes the requests, and the
// path that receives them is the one that checks them. The check is the one
// that every request of every other instance goes through, so it is the one
// whose cost the instance pays most often.
//
// The vectors are the ones of the upstream library, so that the benchmark
// measures the same work that the differential test checks: a request of the
// upstream library and not one of a shape that the port invented.

// benchmarkKey is the key that the benchmarks sign with.
//
// It is made once and kept, because the generation of a key of RSA is a
// second of work and the benchmark is about the signature and not about the
// key.
var benchmarkKey *rsa.PrivateKey

// benchmarkPublicKeyPEM is the public half of the key of the benchmarks, in
// the text that the verification reads.
var benchmarkPublicKeyPEM string

func init() {
	key, err := rsa.GenerateKey(nil, 2048)
	if err != nil {
		panic("httpsig: make the key of the benchmarks: " + err.Error())
	}
	benchmarkKey = key

	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		panic("httpsig: write the public key of the benchmarks: " + err.Error())
	}
	benchmarkPublicKeyPEM = string(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: der,
	}))
}

// benchmarkRequest makes a request that carries a body, the way the inbox of
// the instance receives one.
func benchmarkRequest(body []byte) *http.Request {
	target, _ := url.Parse("https://other.example/users/actor/inbox")
	req, _ := http.NewRequest(http.MethodPost, target.String(), nil)
	req.Body = http.NoBody
	req.Host = target.Host
	req.Header.Set("Host", target.Host)
	// The date of the request is the moment of the request: a request that
	// is too old is refused, and a benchmark that signs a request of the
	// past would measure the refusal rather than the check.
	req.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	req.Header.Set("Content-Type", "application/activity+json")
	req.Header.Set("Digest", Digest(body))
	return req
}

// BenchmarkSign measures the making of the signature of a request.
func BenchmarkSign(b *testing.B) {
	body := []byte(`{"@context":"https://www.w3.org/ns/activitystreams","type":"Create","actor":"https://other.example/users/actor","object":{"type":"Note","content":"hello"}}`)
	req := benchmarkRequest(body)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := Sign(req.Method, req.URL.String(), req.Header, benchmarkKey, "https://other.example/users/actor#main-key", []string{"(request-target)", "host", "date", "digest"}); err != nil {
			b.Fatalf("sign: %v", err)
		}
	}
}

// BenchmarkVerify measures the checking of the signature of a request.
//
// The request is signed once, before the benchmark, because the check is what
// the benchmark is about.
func BenchmarkVerify(b *testing.B) {
	body := []byte(`{"@context":"https://www.w3.org/ns/activitystreams","type":"Create","actor":"https://other.example/users/actor","object":{"type":"Note","content":"hello"}}`)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		req := benchmarkRequest(body)
		signed, err := Sign(req.Method, req.URL.String(), req.Header, benchmarkKey, "https://other.example/users/actor#main-key", []string{"(request-target)", "host", "date", "digest"})
		if err != nil {
			b.Fatalf("sign: %v", err)
		}
		req.Header.Set("Signature", signed.Signature)

		if _, err := VerifyWithOptions(req, benchmarkPublicKeyPEM, defaultOptions()); err != nil {
			b.Fatalf("verify: %v", err)
		}
	}
}

// BenchmarkDigest measures the digest of the body of a request.
//
// The digest is computed for every request that the instance receives and for
// every request that it sends, and it is a hash of the whole body.
func BenchmarkDigest(b *testing.B) {
	body := make([]byte, 4096)
	for i := range body {
		body[i] = byte(i)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_ = Digest(body)
	}
}
