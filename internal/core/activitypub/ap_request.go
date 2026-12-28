/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/core/httpsig"
	"github.com/PaloMiku/miuno/internal/core/keypair"
)

// The content types of the documents of the federation.
//
// The upstream backend names the kind of the document of the federation in the
// header of the content type of it, and it asks for the document of the
// federation with the kind of it.
//
// Source: packages/backend/src/core/activitypub/misc/validator.ts
const (
	// ContentTypeActivityJSON is the content type of a post of the
	// federation.
	ContentTypeActivityJSON = "application/activity+json"

	// ContentTypeActivityJSONAccept is the value of the header of the
	// acceptance of the get of a document of the federation.
	//
	// The upstream backend asks for the document of the federation with the
	// kinds of it, and it asks for the vocabulary of the linked data as well,
	// because the instances of the other networks answer with it.
	ContentTypeActivityJSONAccept = `application/activity+json, application/ld+json; profile="https://www.w3.org/ns/activitystreams"`
)

// KeyStore reads the private key of an account of the instance.
//
// The upstream backend reads it with the service `UserKeypairService`, which
// holds the key of an account in the table of the keys of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
type KeyStore interface {
	// PrivateKey returns the private key of the account with the
	// identifier, in the PEM form.
	PrivateKey(ctx context.Context, userID string) (string, error)
}

// HTTPDoer sends a request of the federation to another instance.
//
// The upstream backend sends it with the service `HttpRequestService`, which
// holds the settings of the client of the HTTP of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
type HTTPDoer interface {
	// Do sends the request and returns the answer of it.
	Do(ctx context.Context, req *http.Request) (*http.Response, error)
}

// unwiredClient is the client a RequestService holds when the instance wired
// no client into it.
//
// The clients of the federation open their connections through the guard of
// the addresses of the private networks, so a service that dials without the
// client the instance built dials without the guard. Its answer is an error:
// a wiring that forgets the client is told apart at the moment of the request
// instead of sending the request the guard never saw.
type unwiredClient struct{}

// Do reports that the client of the federation was not wired.
func (unwiredClient) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	return nil, errors.New("activitypub: the client of the federation is not wired: give the service the guarded client the instance built")
}

// RequestService sends the requests of the federation to the other
// instances.
//
// The upstream backend sends them with the service `ApRequestService`, which
// signs every request with the key of the account that sends it.
//
// The port declares the parts of the upstream backend that the service of it
// needs as interfaces, because the upstream backend holds the key of the
// account in a repository and the client of the HTTP in a service, and
// because the port and the upstream backend reach into the database of the
// instance in different ways.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
type RequestService struct {
	// InstanceURL is the address of the instance of the port.
	InstanceURL string

	// Keys reads the private keys of the accounts of the instance.
	Keys KeyStore

	// Client sends the requests of the federation.
	Client HTTPDoer

	// Logger writes the notices of the federation.
	Logger *Logger

	// Now tells the moment of the request, and the clock of the machine is
	// taken when it is not given.
	//
	// The upstream backend writes the moment of the request with the class
	// `Date` of the runtime of Node, and the port takes the moment from the
	// caller, so that the tests of the port may fix it.
	Now func() time.Time
}

// SignedPost sends a document of the federation to the inbox of another
// instance.
//
// The upstream backend signs the request with the headers of the target of
// the request, the day, the host and the digest of the body, and it writes
// the kind of the document of the federation in the header of the content
// type of it.
//
// The port signs the request the same way, and it takes the digest of the
// body out of the body itself, because a digest that names another body
// protects nothing.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
func (s *RequestService) SignedPost(ctx context.Context, userID string, target string, body []byte) error {
	return s.SignedPostWithDigest(ctx, userID, target, body, "")
}

// SignedPostWithDigest sends a document of the federation to the inbox of
// another instance, with the digest of the body that the caller named.
//
// The upstream backend takes the digest of the body out of the data of the job
// of the delivery, so that the worker of the queue does not have to read the
// body again to compute it, and it falls back to the digest of the body
// itself when the caller names none.
//
// The port refuses a digest that does not match the body, because a digest
// that names another body protects nothing.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
func (s *RequestService) SignedPostWithDigest(ctx context.Context, userID string, target string, body []byte, digest string) error {
	key, keyID, err := s.keyOf(ctx, userID)
	if err != nil {
		return err
	}

	if digest == "" {
		digest = httpsig.Digest(body)
	} else if digest != httpsig.Digest(body) {
		return newAPError("the digest of the delivery does not match the body of it")
	}

	headers := http.Header{}
	headers.Set("Date", s.now().UTC().Format(http.TimeFormat))
	headers.Set("Host", hostOfTarget(target))
	headers.Set("Content-Type", ContentTypeActivityJSON)
	headers.Set("Digest", digest)
	headers.Set("User-Agent", appinfo.UserAgent(s.InstanceURL))

	var sendErr error
	for attempt := 0; attempt < 2; attempt++ {
		h := headers.Clone()
		var signed *httpsig.SignedRequest
		if attempt == 0 {
			signed, err = httpsig.Sign(http.MethodPost, target, h, key, keyID, httpsig.SignedHeadersPost)
		} else {
			h.Del("Digest")
			h.Set("Date", s.now().UTC().Format(http.TimeFormat))
			h.Set(httpsig.HeaderContentDigest, httpsig.ContentDigest(body))
			signed, err = httpsig.SignRFC9421(http.MethodPost, target, h, key, keyID, []string{"@method", "@target-uri", "content-digest"})
		}
		if err != nil {
			return err
		}

		// The upstream backend deletes the header of the host out of the request
		// before it sends it, because the client of the HTTP of it writes the
		// header of the host again, and it must not change with the redirects.
		//
		// The port deletes it as well, because the agent of the HTTP client of Go
		// writes it again too.
		signed.Headers.Del("Host")

		req, requestErr := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(string(body)))
		if requestErr != nil {
			return requestErr
		}
		req.Header = signed.Headers

		sendErr = s.send(ctx, req)
		if attempt == 0 && isDoubleKnockRefusal(sendErr) {
			continue
		}
		break
	}

	// The upstream backend commits the counter of the delivery at the moment
	// of the request itself, and the port commits it here, so that the chart
	// of the requests holds every request that left the instance, whatever
	// the worker of the delivery made of the answer of it.
	//
	// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
	commitApRequestDelivered(ctx, sendErr == nil)
	return sendErr
}

// SignedGet reads a document of the federation out of another instance.
//
// The upstream backend signs the request with the headers of the target of
// the request, the day and the host, and it asks for the document of the
// federation with the kinds of it.
//
// The port signs the request the same way, and it reads the document of the
// federation out of the answer of the other instance.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
func (s *RequestService) SignedGet(ctx context.Context, userID string, target string) (IObject, error) {
	key, keyID, err := s.keyOf(ctx, userID)
	if err != nil {
		return nil, err
	}

	headers := http.Header{}
	headers.Set("Accept", ContentTypeActivityJSONAccept)
	headers.Set("Date", s.now().UTC().Format(http.TimeFormat))
	headers.Set("Host", hostOfTarget(target))
	headers.Set("User-Agent", appinfo.UserAgent(s.InstanceURL))

	var res *http.Response
	for attempt := 0; attempt < 2; attempt++ {
		h := headers.Clone()
		h.Set("Date", s.now().UTC().Format(http.TimeFormat))
		var signed *httpsig.SignedRequest
		if attempt == 0 {
			signed, err = httpsig.Sign(http.MethodGet, target, h, key, keyID, httpsig.SignedHeadersGet)
		} else {
			signed, err = httpsig.SignRFC9421(http.MethodGet, target, h, key, keyID, []string{"@method", "@target-uri"})
		}
		if err != nil {
			return nil, err
		}
		signed.Headers.Del("Host")

		req, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if requestErr != nil {
			return nil, requestErr
		}
		req.Header = signed.Headers

		res, err = s.client().Do(ctx, req)
		if err != nil {
			return nil, err
		}
		if attempt == 0 && (res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnauthorized) {
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, federationBodyLimit))
			res.Body.Close()
			continue
		}
		break
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, &StatusError{
			StatusCode: res.StatusCode,
			Message:    fmt.Sprintf("the request to %s answered with the status %d", target, res.StatusCode),
		}
	}

	if err := ValidateActivityPubContentType(res.Header.Get("Content-Type")); err != nil {
		return nil, err
	}

	raw, err := io.ReadAll(io.LimitReader(res.Body, federationBodyLimit))
	if err != nil {
		return nil, err
	}

	object, err := decodeDocument(raw)
	if err != nil {
		return nil, err
	}

	if err := assertDocumentMatchesAddress(target, object, res); err != nil {
		return nil, err
	}

	return object, nil
}

// isDoubleKnockRefusal reports whether the other instance refused the
// signature of the draft format and may accept a signature of RFC 9421.
func isDoubleKnockRefusal(err error) bool {
	var status *StatusError
	return errors.As(err, &status) &&
		(status.StatusCode == http.StatusBadRequest || status.StatusCode == http.StatusUnauthorized)
}

// Get reads a document of the federation out of another instance, without a
// signature.
//
// The upstream backend fetches the documents of the federation without a
// signature when the setting of the instance says so, and it asks for the
// kinds of the document of the federation all the same.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *RequestService) Get(ctx context.Context, target string) (IObject, error) {
	headers := http.Header{}
	headers.Set("Accept", ContentTypeActivityJSONAccept)
	headers.Set("User-Agent", appinfo.UserAgent(s.InstanceURL))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header = headers

	res, err := s.client().Do(ctx, req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, &StatusError{
			StatusCode: res.StatusCode,
			Message:    fmt.Sprintf("the request to %s answered with the status %d", target, res.StatusCode),
		}
	}

	if err := ValidateActivityPubContentType(res.Header.Get("Content-Type")); err != nil {
		return nil, err
	}

	raw, err := io.ReadAll(io.LimitReader(res.Body, federationBodyLimit))
	if err != nil {
		return nil, err
	}

	object, err := decodeDocument(raw)
	if err != nil {
		return nil, err
	}

	if err := assertDocumentMatchesAddress(target, object, res); err != nil {
		return nil, err
	}

	return object, nil
}

// assertDocumentMatchesAddress checks a document of the federation against the
// address that it was asked for and the address that answered it.
//
// The upstream backend reads a document of the federation and checks it against
// the two addresses before it hands the document to the caller, because the
// client of the HTTP follows the redirects: without the check, an instance of
// the other networks answers with a document of its own for the address of
// another instance, and the instance takes the account or the note of the
// document for one of the instance that it asked.
//
// The mask is the strict one, because the caller of the reader asks for the
// document of an address rather than for a near one, the way the reader of the
// upstream backend asks for it.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts,
// packages/backend/src/core/HttpRequestService.ts
func assertDocumentMatchesAddress(target string, document IObject, res *http.Response) error {
	// The address of the answer is read out of the answer rather than named
	// by the caller, because the redirects write it. An answer that names no
	// address is refused by the check, which has nothing to compare the
	// document with then.
	final := ""
	if res != nil && res.Request != nil && res.Request.URL != nil {
		final = res.Request.URL.String()
	}

	_, err := AssertActivityMatchesURL(target, document, final, SoftFailStrict)
	return err
}

// errAccountKeyMissing tells that the account that sends a request has no
// keypair any more, for example because the account was deleted while a
// delivery was still queued.
var errAccountKeyMissing = errors.New("activitypub: the account holds no key")

// keyOf returns the private key of an account of the instance and the name
// of it.
//
// The upstream backend names the key of an account after the address of the
// account and after the name of the key, the way it is written in the
// service `ApRequestService` of it.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
func (s *RequestService) keyOf(ctx context.Context, userID string) (*rsa.PrivateKey, string, error) {
	if s.Keys == nil {
		return nil, "", newAPError("the store of the keys is missing")
	}

	pem, err := s.Keys.PrivateKey(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	if pem == "" {
		return nil, "", fmt.Errorf("%w: %s", errAccountKeyMissing, userID)
	}

	key, err := keypair.ParsePrivateKey(pem)
	if err != nil {
		return nil, "", err
	}

	return key, keypair.KeyID(s.InstanceURL, userID), nil
}

// client returns the client of the HTTP of the instance.
//
// The upstream backend holds the client of the HTTP of the instance in the
// service `HttpRequestService`, and the port takes it from the caller. A
// service that holds no client answers with the client that refuses every
// request, because a request that leaves without the guard is worse than a
// request that leaves not at all.
func (s *RequestService) client() HTTPDoer {
	if s.Client == nil {
		return unwiredClient{}
	}
	return s.Client
}

// now returns the moment of the request.
func (s *RequestService) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// send sends a request of the federation.
//
// The upstream backend refuses a request that the other instance answered
// with a status of the failure, and it reports the status of the answer, so
// that a caller may tell a refusal that may pass from one that may not.
//
// Source: packages/backend/src/core/activitypub/ApRequestService.ts
func (s *RequestService) send(ctx context.Context, req *http.Request) error {
	res, err := s.client().Do(ctx, req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	// The answer of the other instance is of no use to the sender, but it is
	// read out, so that the connection of it may be used again.
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, federationBodyLimit))

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &StatusError{
			StatusCode: res.StatusCode,
			Message:    fmt.Sprintf("the request to %s answered with the status %d", req.URL.String(), res.StatusCode),
		}
	}

	return nil
}

// ValidateActivityPubContentType checks the kind of a document that another
// instance answered with.
//
// The upstream backend accepts the kinds `application/activity+json` and
// `application/ld+json` with the vocabulary of ActivityStreams, and it
// refuses every other kind, because a document of another kind is not a
// document of the federation.
//
// Source: packages/backend/src/core/activitypub/misc/validator.ts
func ValidateActivityPubContentType(contentType string) error {
	value := strings.ToLower(strings.TrimSpace(contentType))
	if value == "" {
		return errors.New("the answer of the other instance names no kind of document")
	}

	if strings.HasPrefix(value, ContentTypeActivityJSON) {
		return nil
	}

	if strings.HasPrefix(value, "application/ld+json;") && strings.Contains(value, "https://www.w3.org/ns/activitystreams") {
		return nil
	}

	return errors.New("the answer of the other instance is not a document of the federation")
}

// hostOfTarget returns the host of an address.
//
// The upstream backend reads the host of the address out of it with the class
// `URL` of the runtime of Node, and it writes it into the header of the host
// of the request.
func hostOfTarget(target string) string {
	parsed, err := url.Parse(target)
	if err != nil {
		return ""
	}
	return parsed.Host
}

// federationBodyLimit is the largest body of a document of the federation
// that the port reads.
//
// The upstream backend limits the size of the body of a post to an inbox to
// 64 kilobytes, because the activities of the federation are small, and the
// port reads the same amount out of the answers of the other instances.
const federationBodyLimit = 64 * 1024

// decodeDocument reads a document of the federation out of the bytes of it.
//
// The upstream backend reads the answer of the other instance with the method
// `json` of the runtime of Node, and it refuses an answer that is not an
// object of the JSON.
func decodeDocument(raw []byte) (IObject, error) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}

	object, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("the answer of the other instance is not an object of the JSON")
	}

	return object, nil
}
