/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/piprate/json-gold/ld"

	"github.com/PaloMiku/miuno/internal/core/jsonld"
	"github.com/PaloMiku/miuno/internal/core/keypair"
)

// The reasons the reader of the documents of the linked data refuses a
// document.
//
// The upstream backend throws them with the identifiers of the errors of it,
// and the port throws errors with the same texts, so that a caller of the
// port and a caller of the upstream backend refuse the same documents.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
var (
	// ErrJSONLdCacheOverflow reports that the cache of the contexts of the
	// documents holds too many of them.
	ErrJSONLdCacheOverflow = errors.New("context cache overflow")

	// ErrJSONLdCacheFrozen reports that the cache of the contexts of the
	// documents is frozen.
	ErrJSONLdCacheFrozen = errors.New("attempt to insert into frozen context cache")
)

// JSONLdCacheLimit is the number of the contexts that the cache of the
// reader of the documents of the linked data holds.
//
// The upstream backend holds the number of them in the code of the file of
// the service of it, and it refuses the context that would make the cache
// hold more of them.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
const JSONLdCacheLimit = 256

// JSONLdLoaderTimeout is the time that the reader of the documents of the
// linked data waits for a context of another instance.
//
// The upstream backend holds the time in the field `loderTimeout` of the
// class `JSONLd` of it.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
const JSONLdLoaderTimeout = 5000 * time.Millisecond

// JSONLdDocumentLoader reads the contexts of the documents of the linked data
// out of the other instances.
//
// The upstream backend reads them with the service `HttpRequestService` of
// it, and it asks for them with the kinds of the documents of the linked
// data.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
type JSONLdDocumentLoader interface {
	// LoadDocument reads the document of the linked data at the address.
	LoadDocument(ctx context.Context, url string) (any, error)
}

// JSONLd expands and compacts the documents of the linked data.
//
// The upstream backend expands and compacts them with the class `JSONLd` of
// the service `JsonLdService`, and it signs the documents of the federation
// with the signature of the linked data.
//
// The port uses the library `github.com/piprate/json-gold`, which implements
// the same algorithms as the library `jsonld` of the runtime of Node that
// the upstream backend uses, and the port writes the differential tests
// against the vectors of the library of the runtime of Node, so that a drift
// in either of them is caught.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
type JSONLd struct {
	// loader reads the contexts of the documents of the linked data out of
	// the other instances.
	loader JSONLdDocumentLoader

	// cache holds the contexts that the reader of the documents of the
	// linked data has read already.
	cache map[string]any

	// frozen tells that the reader of the documents of the linked data may
	// not ask the other instances for a context anymore.
	frozen bool

	// debug tells that the reader of the documents of the linked data writes
	// what it does into the log of the instance.
	debug bool

	// preLoad tells that the reader of the documents of the linked data
	// answers the contexts that it holds already without asking the other
	// instances for them.
	preLoad bool
}

// NewJSONLd returns a reader of the documents of the linked data.
//
// The upstream backend asks the service of it for a reader every time it
// needs one, because the reader holds the cache of the contexts of it.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func NewJSONLd(loader JSONLdDocumentLoader) *JSONLd {
	return &JSONLd{
		loader:  loader,
		cache:   map[string]any{},
		preLoad: true,
		debug:   false,
		frozen:  false,
	}
}

// Freeze stops the reader of the documents of the linked data from asking
// the other instances for a context.
//
// The upstream backend freezes the reader when it verifies a signature of the
// linked data, because the signature covers the context of the document, and
// a context that is read after the signature was made would not be the
// context that was signed.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) Freeze() {
	j.frozen = true
}

// IsFrozen reports whether the reader of the documents of the linked data is
// frozen.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) IsFrozen() bool {
	return j.frozen
}

// CheckForForbiddenDirectives refuses a document that carries a directive
// that the upstream backend refuses.
//
// The upstream backend walks the whole document, and it refuses the first
// directive it finds.
//
// The port asks the package `internal/core/jsonld` for the answer, because
// the package holds the rules of the directives already.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) CheckForForbiddenDirectives(value any) error {
	return jsonld.CheckForbiddenDirectives(value)
}

// Compact writes the document of the linked data into its short form.
//
// The upstream backend compacts the document with the library `jsonld` of the
// runtime of Node, and it uses the compacted form of it to compute the
// signature of the linked data.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) Compact(_ context.Context, document any, context any) (any, error) {
	processor := ld.NewJsonLdProcessor()
	options := j.options()

	compacted, err := processor.Compact(document, context, options)
	if err != nil {
		return nil, fmt.Errorf("activitypub: compact the document: %w", err)
	}

	return compacted, nil
}

// Normalize writes the document of the linked data into its canonical form.
//
// The upstream backend normalizes the document with the library `jsonld` of
// the runtime of Node, and it uses the canonical form of it to compute the
// signature of the linked data.
//
// The port asks for the form of the lines of the quads, because the library
// `jsonld` of the runtime of Node writes the canonical form of a document as
// the text of it.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) Normalize(_ context.Context, document any) (string, error) {
	processor := ld.NewJsonLdProcessor()
	options := j.options()
	options.Format = "application/n-quads"

	normalized, err := processor.Normalize(document, options)
	if err != nil {
		return "", fmt.Errorf("activitypub: normalize the document: %w", err)
	}

	text, ok := normalized.(string)
	if !ok {
		return "", errors.New("activitypub: the canonical form of the document is not a text")
	}

	return text, nil
}

// SignRsaSignature2017 signs the document of the federation with the
// signature of the linked data.
//
// The upstream backend signs the document with the library `slacc` of the
// runtime of Node, and it makes the signature over the data of the
// verification, which is the hash of the canonical form of the options of
// the signature followed by the hash of the canonical form of the document.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) SignRsaSignature2017(ctx context.Context, document IObject, privateKeyPEM string, creator string, domain string, created time.Time) (IObject, error) {
	options := map[string]any{
		"type":    "RsaSignature2017",
		"creator": creator,
		"nonce":   randomNonce(),
		"created": created.UTC().Format("2006-01-02T15:04:05.000Z"),
	}

	if domain != "" {
		options["domain"] = domain
	}

	toBeSigned, err := j.createVerifyData(ctx, document, options)
	if err != nil {
		return nil, err
	}

	key, err := keypair.ParsePrivateKey(privateKeyPEM)
	if err != nil {
		return nil, err
	}

	digest := sha256.Sum256([]byte(toBeSigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, fmt.Errorf("activitypub: sign the document: %w", err)
	}

	out := make(IObject, len(document)+1)
	for name, value := range document {
		out[name] = value
	}

	out["signature"] = map[string]any{
		"type":           "RsaSignature2017",
		"creator":        creator,
		"nonce":          options["nonce"],
		"created":        options["created"],
		"signatureValue": base64.StdEncoding.EncodeToString(signature),
	}
	if domain != "" {
		out["signature"].(map[string]any)["domain"] = domain
	}

	return out, nil
}

// VerifyRsaSignature2017 checks the signature of the linked data of a
// document of the federation.
//
// The upstream backend computes the data of the verification out of the
// document and out of the signature of it, and it checks the signature
// against the public key of the account that made it.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) VerifyRsaSignature2017(ctx context.Context, document IObject, publicKeyPEM string) (bool, error) {
	signature, ok := document["signature"].(map[string]any)
	if !ok {
		return false, errors.New("activitypub: the document carries no signature")
	}

	toBeSigned, err := j.createVerifyData(ctx, document, signature)
	if err != nil {
		return false, err
	}

	value, _ := signature["signatureValue"].(string)
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return false, fmt.Errorf("activitypub: read the signature: %w", err)
	}

	key, err := keypair.ParsePublicKey(publicKeyPEM)
	if err != nil {
		return false, err
	}

	digest := sha256.Sum256([]byte(toBeSigned))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], raw); err != nil {
		return false, nil
	}

	return true, nil
}

// createVerifyData returns the data that the signature of the linked data is
// made over.
//
// The upstream backend writes the options of the signature into the
// vocabulary of the identity of it, and it takes the kind, the identifier
// and the signature itself out of it, and it writes the document without its
// signature into the canonical form of it.
//
// The data is the hash of the canonical form of the options followed by the
// hash of the canonical form of the document.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) createVerifyData(ctx context.Context, document IObject, options map[string]any) (string, error) {
	transformedOptions := make(map[string]any, len(options)+1)
	for name, value := range options {
		transformedOptions[name] = value
	}
	transformedOptions["@context"] = "https://w3id.org/identity/v1"
	delete(transformedOptions, "type")
	delete(transformedOptions, "id")
	delete(transformedOptions, "signatureValue")

	canonizedOptions, err := j.Normalize(ctx, transformedOptions)
	if err != nil {
		return "", err
	}
	optionsHash := sha256Hex(canonizedOptions)

	transformedData := make(IObject, len(document))
	for name, value := range document {
		transformedData[name] = value
	}
	delete(transformedData, "signature")

	canonizedData, err := j.Normalize(ctx, transformedData)
	if err != nil {
		return "", err
	}
	documentHash := sha256Hex(canonizedData)

	return optionsHash + documentHash, nil
}

// options returns the options of the reader of the documents of the linked
// data.
//
// The upstream backend asks the library `jsonld` of the runtime of Node for
// the URDNA2015 form of the document, which is the form that the signature of
// the linked data is made over.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (j *JSONLd) options() *ld.JsonLdOptions {
	options := ld.NewJsonLdOptions("")
	options.Algorithm = ld.AlgorithmURDNA2015
	options.DocumentLoader = &jsonLdLoader{jsonLd: j}
	return options
}

// jsonLdLoader reads the contexts of the documents of the linked data.
//
// The upstream backend reads them with the reader of the file of the service
// of it, and it keeps them in the cache of it.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
type jsonLdLoader struct {
	// jsonLd is the reader that holds the cache of the contexts.
	jsonLd *JSONLd
}

// LoadDocument reads the document of the linked data at the address.
//
// The upstream backend answers the contexts that it holds already without
// asking the other instances for them, and it refuses to read a context
// when the reader is frozen.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func (l *jsonLdLoader) LoadDocument(url string) (*ld.RemoteDocument, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return nil, fmt.Errorf("activitypub: invalid URL %s", url)
	}

	if l.jsonLd != nil && l.jsonLd.preLoad {
		if document, found := preloadedContext(url); found {
			return &ld.RemoteDocument{DocumentURL: url, Document: document}, nil
		}
	}

	if l.jsonLd == nil {
		return nil, errors.New("activitypub: the reader of the documents is missing")
	}

	if cached, found := l.jsonLd.cache[url]; found {
		return &ld.RemoteDocument{DocumentURL: url, Document: cached}, nil
	}

	if l.jsonLd.frozen {
		return nil, ErrJSONLdCacheFrozen
	}

	if l.jsonLd.loader == nil {
		return nil, fmt.Errorf("activitypub: the reader of the contexts is missing")
	}

	document, err := l.jsonLd.loader.LoadDocument(context.Background(), url)
	if err != nil {
		return nil, err
	}

	if err := l.jsonLd.CheckForForbiddenDirectives(document); err != nil {
		return nil, err
	}

	if len(l.jsonLd.cache) >= JSONLdCacheLimit {
		return nil, ErrJSONLdCacheOverflow
	}
	l.jsonLd.cache[url] = document

	return &ld.RemoteDocument{DocumentURL: url, Document: document}, nil
}

// preloadedContext returns the context of the documents of the linked data
// that the upstream backend holds already.
//
// The upstream backend holds three of them, and it names them by the address
// of them.
//
// Source: packages/backend/src/core/activitypub/misc/contexts.ts
func preloadedContext(url string) (any, bool) {
	switch url {
	case "https://w3id.org/identity/v1":
		return preloadedIDV1, true
	case "https://w3id.org/security/v1":
		return preloadedSecurityV1, true
	case "https://www.w3.org/ns/activitystreams":
		return preloadedActivityStreams, true
	}
	return nil, false
}

// sha256Hex returns the hash of a text, written in the hexadecimal form of
// it.
//
// The upstream backend writes the hash of the canonical form of the options
// and of the document with the method `sha256` of the runtime of Node, and it
// writes it in the hexadecimal form of it.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// randomNonce returns the nonce of a signature of the linked data.
//
// The upstream backend writes sixteen bytes of randomness into it, and it
// writes them in the hexadecimal form of them.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func randomNonce() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return ""
	}
	return hex.EncodeToString(buffer)
}
