/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/httpsig"
)

const (
	testInboxURL  = "https://miuno.test/inbox"
	testKeyID     = "https://remote.test/users/bob#main-key"
	testInboxHost = "miuno.test"
)

func testSignatureService() *Service {
	return &Service{cfg: &config.Config{URL: "https://miuno.test"}}
}

func testInboxRequest(t *testing.T, body []byte, signedHeaders []string, headers http.Header) *http.Request {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("build the key of the test: %v", err)
	}

	if headers == nil {
		headers = http.Header{}
	}
	if headers.Get("Host") == "" {
		headers.Set("Host", testInboxHost)
	}
	if headers.Get("Date") == "" {
		headers.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	}
	if headers.Get("Digest") == "" {
		sum := sha256.Sum256(body)
		headers.Set("Digest", "SHA-256="+base64.StdEncoding.EncodeToString(sum[:]))
	}

	signed, err := httpsig.Sign(http.MethodPost, testInboxURL, headers, key, testKeyID, signedHeaders)
	if err != nil {
		t.Fatalf("sign the request of the test: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, testInboxURL, bytes.NewReader(body))
	request.Host = testInboxHost
	for name, values := range signed.Headers {
		request.Header[name] = values
	}
	return request
}

func TestTheInboxRefusesARequestWithoutADateHeader(t *testing.T) {
	body := []byte(`{"type":"Create"}`)
	request := testInboxRequest(t, body, httpsig.SignedHeadersPost, nil)

	// The signature of the test was made over a day, and the request of a
	// caller that takes the header away must not be read as a request without
	// a window.
	request.Header.Del("Date")

	if err := testSignatureService().verifySignature(request, body); err == nil {
		t.Fatal("the request without a day was accepted")
	}
}

func TestTheInboxRefusesASignatureThatDoesNotCoverTheDate(t *testing.T) {
	body := []byte(`{"type":"Create"}`)
	request := testInboxRequest(t, body,
		[]string{"(request-target)", "host", "digest"}, nil)

	err := testSignatureService().verifySignature(request, body)
	if !errors.Is(err, errHeaderNotSigned) {
		t.Fatalf("the signature without a day answered %v, want %v", err, errHeaderNotSigned)
	}
}

func TestTheInboxRefusesARequestOutsideTheWindow(t *testing.T) {
	body := []byte(`{"type":"Create"}`)
	headers := http.Header{}
	headers.Set("Date", time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat))

	request := testInboxRequest(t, body, httpsig.SignedHeadersPost, headers)

	if err := testSignatureService().verifySignature(request, body); !errors.Is(err, httpsig.ErrExpired) {
		t.Fatalf("the old request answered %v, want %v", err, httpsig.ErrExpired)
	}
}

func TestTheInboxRefusesABodyThatDoesNotMatchTheDigest(t *testing.T) {
	body := []byte(`{"type":"Create"}`)
	request := testInboxRequest(t, body, httpsig.SignedHeadersPost, nil)

	changed := []byte(`{"type":"Delete"}`)
	err := testSignatureService().verifySignature(request, changed)
	if !errors.Is(err, errDigestMismatch) {
		t.Fatalf("the changed body answered %v, want %v", err, errDigestMismatch)
	}
}

func TestTheInboxRefusesAHostThatIsNotTheInstance(t *testing.T) {
	body := []byte(`{"type":"Create"}`)
	headers := http.Header{}
	headers.Set("Host", "other.test")

	request := testInboxRequest(t, body, httpsig.SignedHeadersPost, headers)
	request.Host = "other.test"

	err := testSignatureService().verifySignature(request, body)
	if !errors.Is(err, errHostMismatch) {
		t.Fatalf("the request of another host answered %v, want %v", err, errHostMismatch)
	}
}

func TestTheInboxRefusesASignatureThatDoesNotCoverTheDigest(t *testing.T) {
	body := []byte(`{"type":"Create"}`)
	request := testInboxRequest(t, body,
		[]string{"(request-target)", "host", "date"}, nil)

	err := testSignatureService().verifySignature(request, body)
	if !errors.Is(err, errDigestNotSigned) {
		t.Fatalf("the signature without a digest answered %v, want %v", err, errDigestNotSigned)
	}
}
