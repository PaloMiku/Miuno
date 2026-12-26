/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package httpsig signs and verifies the HTTP Signatures of the requests of
// the federation.
//
// The upstream backend signs the requests it sends to the inboxes of the
// other instances and verifies the requests it receives, and it uses the
// package `@peertube/http-signature` for it. That package is a port of the
// reference implementation of the draft of Cavage, and the port here follows
// the same rules, so that a request signed by either implementation is
// accepted by the other.
//
// The rules of the port are:
//
//   - the signature covers a list of headers, and the list is named in the
//     `headers` parameter of the signature;
//   - the header `(request-target)` names the method and the path of the
//     request, and it is the way the path is protected, because a server that
//     answers to several paths may be asked to sign one of them;
//   - the algorithm is `rsa-sha256`, and the signature is the base64 of the
//     raw signature of the signing string;
//   - the signing string is the lines of the named headers, in the order of
//     the list, joined with a newline, and the name of every header is in
//     lower case.
package httpsig

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The name of the header that holds the signature.
//
// The upstream backend reads the signature of the header `Signature`, and it
// writes it there as well. The header `Authorization` holds the signature of
// the other implementations of the draft, and the port reads it too.
const (
	// HeaderSignature is the header the upstream backend writes.
	HeaderSignature = "Signature"

	// HeaderAuthorization is the header the other implementations write.
	HeaderAuthorization = "Authorization"
)

// AlgorithmRSASHA256 is the algorithm the port signs with.
//
// The upstream backend signs with `rsa-sha256`, and the port signs the
// requests it sends the same way.
const AlgorithmRSASHA256 = "rsa-sha256"

// AlgorithmHS2019 is the algorithm of a signature that names no algorithm of
// its own.
//
// The draft of RFC 9421 writes `hs2019` and leaves the algorithm to the key
// that the identifier of the key names: a key of RSA is read as
// `rsa-sha256`, a key of Ed25519 as `ed25519-sha512`. The instances of the
// federation that sign with it are of the federation today, and the
// upstream backend takes their signatures, so the port takes them too.
const AlgorithmHS2019 = "hs2019"

// parseAlgorithms are the algorithms the reading of a signature takes.
//
// The package `@peertube/http-signature` takes the algorithms of the
// families of RSA, DSA, ECDSA and Ed25519 over the hashes of SHA-1, SHA-256
// and SHA-512, and the name `hs2019`. The port takes the same table without
// the hashes of SHA-1, whose hash is retired, and without the keys of DSA,
// whose key type the language of the port has laid aside: the refusal of the
// two is a deviation of the port the registry of the project carries.
var parseAlgorithms = map[string]bool{
	"rsa-sha256":     true,
	"rsa-sha512":     true,
	"ecdsa-sha256":   true,
	"ecdsa-sha512":   true,
	"ed25519-sha256": true,
	"ed25519-sha512": true,
	AlgorithmHS2019:  true,
}

// The headers that the upstream backend signs.
//
// A post to an inbox is signed with the target of the request, the day, the
// host and the digest of the body, and a get of an object is signed with the
// target of the request, the day and the host.
//
// The rules are the ones of the upstream
// `packages/backend/src/core/activitypub/ApRequestService.ts`.
var (
	// SignedHeadersPost are the headers of a post to an inbox.
	SignedHeadersPost = []string{"(request-target)", "date", "host", "digest"}

	// SignedHeadersGet are the headers of a get of an object.
	SignedHeadersGet = []string{"(request-target)", "date", "host"}
)

// DefaultClockSkew is the allowed difference between the day of a request
// and the day of the machine, in seconds.
//
// The package `@peertube/http-signature` allows five minutes by default, and
// the upstream backend keeps that default.
const DefaultClockSkew = 300 * time.Second

// ErrNoSignature reports that the request carries no signature at all.
var ErrNoSignature = errors.New("httpsig: the request carries no signature")

// ErrBadSignature reports that the signature of the request does not match
// the request.
var ErrBadSignature = errors.New("httpsig: the signature does not match the request")

// ErrExpired reports that the request is too old or too far in the future.
var ErrExpired = errors.New("httpsig: the request is out of the allowed time")

// ErrMissingHeader reports that a header named by the signature is not in
// the request.
var ErrMissingHeader = errors.New("httpsig: a header of the signature is missing")

// Format is the format of a signature of a request.
type Format string

const (
	// FormatCavage is the format of draft-cavage-http-signatures.
	FormatCavage Format = "cavage"

	// FormatRFC9421 is the format of RFC 9421.
	FormatRFC9421 Format = "rfc9421"
)

// Signature is a parsed signature of a request.
type Signature struct {
	// Format is the format the signature was written in.
	Format Format

	// KeyID is the identifier of the key that signed the request.
	//
	// The upstream backend names the key of an account with the address of
	// the account and the fragment `#main-key`, and the key of a remote
	// account is named the same way by the instance of the account.
	KeyID string

	// Algorithm is the algorithm of the signature, in lower case.
	Algorithm string

	// Headers are the names of the headers the signature covers, in the
	// order of the signature, in lower case.
	Headers []string

	// Signature is the base64 of the raw signature.
	Signature string

	// SigningString is the string the signature was made of.
	SigningString string
}

// SignedRequest is a request that carries a signature, ready to be sent.
//
// It holds the signing string next to the request, so that a caller may
// write the signature of the request down, or check it.
type SignedRequest struct {
	// Method is the method of the request.
	Method string

	// URL is the address of the request.
	URL string

	// Headers are the headers of the request, and the header of the
	// signature is among them.
	Headers http.Header

	// SigningString is the string the signature was made of.
	SigningString string

	// Signature is the header of the signature.
	Signature string
}

// Sign makes the signature of a request.
//
// The key is the private key of the account, and the keyID names it.
//
// The headers are the headers of the request, and the ones the signature
// covers are read out of them. The name of the header `Host` is written in
// the request as it is given, because the port writes the header of the host
// itself and the agent of the HTTP client of Go would write it again.
//
// The rules are the ones of the upstream
// `packages/backend/src/core/activitypub/ApRequestService.ts`.
func Sign(method, url string, headers http.Header, key *rsa.PrivateKey, keyID string, signedHeaders []string) (*SignedRequest, error) {
	if key == nil {
		return nil, errors.New("httpsig: the key of the signature is missing")
	}
	if keyID == "" {
		return nil, errors.New("httpsig: the identifier of the key is missing")
	}

	target, err := targetOf(method, url)
	if err != nil {
		return nil, err
	}

	// The headers are read in lower case, because the signing string names
	// them in lower case.
	lower := lowerHeaders(headers)

	signingString, err := buildSigningString(signedHeaders, lower, target, "", keyID, AlgorithmRSASHA256, nil)
	if err != nil {
		return nil, err
	}

	digest := sha256.Sum256([]byte(signingString))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, fmt.Errorf("httpsig: sign the request: %w", err)
	}

	header := fmt.Sprintf(
		`keyId="%s",algorithm="%s",headers="%s",signature="%s"`,
		keyID, AlgorithmRSASHA256, strings.Join(signedHeaders, " "),
		base64.StdEncoding.EncodeToString(signature),
	)

	out := &http.Header{}
	for name, values := range headers {
		for _, value := range values {
			out.Add(name, value)
		}
	}
	out.Set(HeaderSignature, header)

	return &SignedRequest{
		Method:        method,
		URL:           url,
		Headers:       *out,
		SigningString: signingString,
		Signature:     header,
	}, nil
}

// Options are the options of the reading of a signature.
//
// The package `@peertube/http-signature` takes the same options, and the
// upstream backend leaves them at their default.
type Options struct {
	// ClockSkew is the allowed difference between the day of the request and
	// the day of the machine.
	//
	// A value of zero turns the check off, which is what the differential
	// tests need: their requests carry a day that is fixed in a file, and it
	// goes out of the allowed time as the days pass.
	ClockSkew time.Duration

	// Required names the headers the signature must cover.
	//
	// An empty list adds no requirement, which is the rule of the library of
	// the upstream backend and the one the differential vectors need: they
	// read the signatures of every shape they were generated in.
	//
	// The upstream backend asks for more than the library: the post to an
	// inbox of it must cover `(request-target)`, `host` and `date`. Without
	// the requirement a signature covers the day alone, and a request whose
	// signature covers the day alone may be replayed at another path, or on
	// another instance, for the whole window of the skew.
	Required []string
}

// defaultOptions are the options the port uses when a caller names none.
func defaultOptions() Options {
	return Options{ClockSkew: DefaultClockSkew}
}

// Parse reads the signature of a request.
//
// The signature is read out of the header `Signature` or out of the header
// `Authorization`, and the signing string is rebuilt out of the headers of
// the request.
//
// The rules are the ones of the package `@peertube/http-signature`, which is
// the package the upstream backend reads the signatures with.
func Parse(r *http.Request) (*Signature, error) {
	return ParseWithOptions(r, defaultOptions())
}

// ParseWithOptions reads the signature of a request, with the given options.
//
// The rules are the ones of the package `@peertube/http-signature`, which is
// the package the upstream backend reads the signatures with.
func ParseWithOptions(r *http.Request, opts Options) (*Signature, error) {
	if r == nil {
		return nil, ErrNoSignature
	}

	if len(headerValuesCI(r.Header, HeaderSignatureInput)) > 0 {
		return parseRFC9421(r, opts)
	}

	raw := r.Header.Get(HeaderSignature)
	if raw == "" {
		raw = r.Header.Get(HeaderAuthorization)
	}
	if raw == "" {
		return nil, ErrNoSignature
	}

	// The header of the other implementations of the draft begins with the
	// name of the scheme, and the header of the upstream backend does not.
	// The package `@peertube/http-signature` tells the two apart by the name
	// of the header it found the value in, and it refuses a header whose
	// scheme is not "Signature". The port accepts the value with or without
	// the scheme, so that a request of either shape is read.
	raw = strings.TrimSpace(raw)
	if lower := strings.ToLower(raw); strings.HasPrefix(lower, "signature") {
		raw = strings.TrimSpace(raw[len("signature"):])
	}

	params, err := parseParams(raw)
	if err != nil {
		return nil, err
	}

	keyID := paramOf(params, "keyId")
	if keyID == "" {
		return nil, errors.New("httpsig: the signature names no key")
	}
	algorithm := strings.ToLower(paramOf(params, "algorithm"))
	if algorithm == "" {
		return nil, errors.New("httpsig: the signature names no algorithm")
	}
	if !parseAlgorithms[algorithm] {
		return nil, fmt.Errorf("httpsig: the algorithm %q is not supported", algorithm)
	}
	rawSignature := paramOf(params, "signature")
	if rawSignature == "" {
		return nil, errors.New("httpsig: the signature carries no signature")
	}

	// The parameters `created` and `expires` hold a window of their own, and
	// the library holds them to the window at the reading of the signature,
	// before the key that signed the request is known.
	if err := checkSignatureWindow(params, opts.ClockSkew); err != nil {
		return nil, err
	}

	headers := paramOf(params, "headers")
	if headers == "" {
		headers = "date"
	}
	signedHeaders := strings.Fields(headers)

	if err := checkRequired(signedHeaders, opts.Required); err != nil {
		return nil, err
	}

	lower := lowerHeadersOfRequest(r)
	target, err := targetOf(r.Method, r.URL.String())
	if err != nil {
		return nil, err
	}

	signingString, err := buildSigningString(signedHeaders, lower, target, requestLineOf(r), keyID, algorithm, params)
	if err != nil {
		return nil, err
	}

	return &Signature{
		Format:        FormatCavage,
		KeyID:         keyID,
		Algorithm:     algorithm,
		Headers:       signedHeaders,
		Signature:     rawSignature,
		SigningString: signingString,
	}, nil
}

// VerifyWithOptions checks the signature of a request against a public key,
// with the given options.
//
// The rules are the ones of the package `@peertube/http-signature`, which is
// the package the upstream backend verifies the signatures with.
func VerifyWithOptions(r *http.Request, publicKeyPEM string, opts Options) (*Signature, error) {
	sig, err := ParseWithOptions(r, opts)
	if err != nil {
		return nil, err
	}

	if sig.Format != FormatRFC9421 {
		if err := CheckSkew(r, opts.ClockSkew); err != nil {
			return nil, err
		}
	}

	key, err := publicKeyOfPEM(publicKeyPEM)
	if err != nil {
		return nil, err
	}

	if err := verifyWithKey(sig.Algorithm, sig.Signature, sig.SigningString, key); err != nil {
		return nil, err
	}

	return sig, nil
}

// VerifySigningString checks a signature against a public key, with the
// string the signature was made of.
//
// The upstream backend puts the signature of the request into the data of the
// job of the inbox of the instance, and the processor of that queue verifies
// the activity against it, because the request itself is gone by then. The
// algorithm travels with the signature in the data of the job, and the name
// `hs2019` is resolved from the key the way the library resolves it.
//
// The rules are the ones of the package `@peertube/http-signature`, which is
// the package the upstream backend verifies the signatures with.
func VerifySigningString(algorithm string, signature string, signingString string, publicKeyPEM string) error {
	key, err := publicKeyOfPEM(publicKeyPEM)
	if err != nil {
		return err
	}

	return verifyWithKey(algorithm, signature, signingString, key)
}

// publicKeyOfPEM reads the public key of a PEM block.
//
// The keys of the federation travel as the PEM of the standard of the
// subjectPublicKeyInfo, and the keys of RSA of the older instances travel as
// the PEM of the PKCS#1.
func publicKeyOfPEM(publicKeyPEM string) (any, error) {
	block, _ := pem.Decode([]byte(publicKeyPEM))
	if block == nil {
		return nil, errors.New("httpsig: the public key is not a PEM block")
	}

	switch block.Type {
	case "PUBLIC KEY":
		key, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("httpsig: read the public key: %w", err)
		}
		return key, nil
	case "RSA PUBLIC KEY":
		key, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("httpsig: read the public key: %w", err)
		}
		return key, nil
	default:
		return nil, fmt.Errorf("httpsig: the public key is of the unknown type %q", block.Type)
	}
}

// verifyWithKey checks a signature over a signing string against a public
// key, with the algorithm the signature names.
//
// The package `@peertube/http-signature` reads the algorithm from the type of
// the key: the family the algorithm names has to be the family of the key,
// and the name `hs2019` is read as the algorithm of the key. The keys of RSA
// answer over the hash the algorithm names, the keys of ECDSA answer the
// same way over their DER signature, and a key of Ed25519 answers on its
// own, for its signature carries no hash of the string.
func verifyWithKey(algorithm string, signature string, signingString string, key any) error {
	raw, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return fmt.Errorf("httpsig: read the signature: %w", err)
	}

	switch key := key.(type) {
	case *rsa.PublicKey:
		hash, err := resolveAlgorithm(algorithm, "rsa")
		if err != nil {
			return err
		}
		name, sum, err := digestOf(hash, signingString)
		if err != nil {
			return err
		}
		if err := rsa.VerifyPKCS1v15(key, name, sum, raw); err != nil {
			return ErrBadSignature
		}
		return nil
	case *ecdsa.PublicKey:
		hash, err := resolveAlgorithm(algorithm, "ecdsa")
		if err != nil {
			return err
		}
		_, sum, err := digestOf(hash, signingString)
		if err != nil {
			return err
		}
		if !ecdsa.VerifyASN1(key, sum, raw) {
			return ErrBadSignature
		}
		return nil
	case ed25519.PublicKey:
		// The hash the algorithm names is nominal for a key of Ed25519: the
		// signature of the family carries the hash inside itself.
		if _, err := resolveAlgorithm(algorithm, "ed25519"); err != nil {
			return err
		}
		if !ed25519.Verify(key, []byte(signingString), raw) {
			return ErrBadSignature
		}
		return nil
	default:
		return errors.New("httpsig: the public key is of a family the port does not verify")
	}
}

// resolveAlgorithm reads the hash an algorithm names, from the type of the
// key that carried the signature.
//
// The package `@peertube/http-signature` refuses a signature whose family is
// not the family of the key, and it reads `hs2019` as the algorithm of the
// key: the keys of Ed25519 answer over the hash of SHA-512, and the keys of
// the other families answer over the hash of SHA-256.
func resolveAlgorithm(algorithm string, keyType string) (string, error) {
	if algorithm == AlgorithmRSAV15SHA256 {
		if keyType != "rsa" {
			return "", fmt.Errorf("httpsig: the algorithm %q does not match the key of %s", algorithm, keyType)
		}
		return "sha256", nil
	}

	if algorithm == AlgorithmHS2019 {
		if keyType == "ed25519" {
			return "sha512", nil
		}
		return "sha256", nil
	}

	family, hash, found := strings.Cut(algorithm, "-")
	if !found {
		return "", fmt.Errorf("httpsig: the algorithm %q names no hash", algorithm)
	}
	if family != keyType {
		return "", fmt.Errorf("httpsig: the algorithm %q does not match the key of %s", algorithm, keyType)
	}

	return hash, nil
}

// digestOf makes the digest of a signing string, under the hash the
// algorithm names.
func digestOf(hash string, signingString string) (crypto.Hash, []byte, error) {
	switch hash {
	case "sha256":
		sum := sha256.Sum256([]byte(signingString))
		return crypto.SHA256, sum[:], nil
	case "sha512":
		sum := sha512.Sum512([]byte(signingString))
		return crypto.SHA512, sum[:], nil
	default:
		return 0, nil, fmt.Errorf("httpsig: the hash %q is not supported", hash)
	}
}

// Digest returns the digest of a body, the way the header `Digest` holds it.
//
// The upstream backend writes the digest of the body of a post in the header
// `Digest`, and the header names the algorithm of the hash and the hash
// itself, separated by an equal sign.
func Digest(body []byte) string {
	sum := sha256.Sum256(body)
	return "SHA-256=" + base64.StdEncoding.EncodeToString(sum[:])
}

// buildSigningString builds the string the signature is made of.
//
// The lines are the headers the signature names, in the order of the list,
// and the name of every header is in lower case.
//
// The parameters of the signature carry the values of the pseudo-headers
// `(created)`, `(expires)` and `(opaque)`, and the request line is the line
// the pseudo-header `request-line` signs. The port signs none of the four
// itself: they are read out of the signatures of the other instances alone.
//
// The rules are the ones of the package `@peertube/http-signature`, which is
// the package the upstream backend signs the requests with.
func buildSigningString(signedHeaders []string, headers http.Header, target, requestLine, keyID, algorithm string, params map[string]string) (string, error) {
	lines := make([]string, 0, len(signedHeaders))

	for _, name := range signedHeaders {
		lower := strings.ToLower(name)

		switch lower {
		case "(request-target)":
			lines = append(lines, "(request-target): "+target)
		case "request-line":
			if requestLine == "" {
				return "", fmt.Errorf("httpsig: the header %q is not the port's to sign", name)
			}
			lines = append(lines, requestLine)
		case "(keyid)":
			lines = append(lines, "(keyid): "+keyID)
		case "(algorithm)":
			lines = append(lines, "(algorithm): "+algorithm)
		case "(created)", "(expires)", "(opaque)":
			value, ok := params[strings.Trim(lower, "()")]
			if !ok {
				return "", fmt.Errorf("%w: the signature names no %s", ErrMissingHeader, strings.Trim(lower, "()"))
			}
			lines = append(lines, lower+": "+value)
		default:
			value := headers.Get(lower)
			if value == "" {
				return "", fmt.Errorf("%w: %s", ErrMissingHeader, lower)
			}
			lines = append(lines, lower+": "+value)
		}
	}

	return strings.Join(lines, "\n"), nil
}

// targetOf returns the target of a request, the way `(request-target)` names
// it.
//
// The target is the method in lower case and the path of the request with its
// query.
//
// The rules are the ones of the package `@peertube/http-signature`.
func targetOf(method, url string) (string, error) {
	if url == "" {
		return "", errors.New("httpsig: the request has no address")
	}

	// The path of the address is read with the standard library of the
	// language, so that the query is kept the way it was written.
	parsed, err := parseURL(url)
	if err != nil {
		return "", err
	}

	path := parsed.Path
	if path == "" {
		path = "/"
	}
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}

	return strings.ToLower(method) + " " + path, nil
}

// requestLineOf returns the line the pseudo-header `request-line` signs.
//
// The line is the method, the target of the request the way the sender
// wrote it, and the version of the protocol, the way the library builds it
// out of the request of the server of node.
//
// The rules are the ones of the package `@peertube/http-signature`.
func requestLineOf(r *http.Request) string {
	uri := r.RequestURI
	if uri == "" {
		// The requests the server of the language reads carry the target the
		// way the sender wrote it, and the requests the tests make do not:
		// the target is read out of the address instead, so that the line is
		// the one the library would have built.
		uri = r.URL.RequestURI()
	}
	proto := r.Proto
	if proto == "" {
		proto = "HTTP/1.1"
	}

	return r.Method + " " + uri + " " + proto
}

// parseURL reads the address of a request.
func parseURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("httpsig: read the address of the request: %w", err)
	}
	return parsed, nil
}

// CheckSkew checks that the request is not too old and not too far in the
// future.
//
// The rules are the ones of the package `@peertube/http-signature`, which
// allows five minutes by default. A skew of zero turns the check off.
//
// The route of the inbox of the instance checks the window before it puts the
// activity into the queue, because the day of the request is the only part of
// it that tells a replayed activity from a fresh one: a signature covers the
// day, so a signature that is checked once is valid for as long as the window
// lets it be replayed.
func CheckSkew(r *http.Request, skew time.Duration) error {
	if skew <= 0 {
		return nil
	}

	value := r.Header.Get("Date")
	if value == "" {
		value = r.Header.Get("X-Date")
	}
	if value == "" {
		return nil
	}

	return checkDateValue(value, skew)
}

// checkSignatureWindow holds the parameters `created` and `expires` of a
// signature to the window of the clock skew, the way the library holds them
// at the reading of the signature.
//
// A signature that names itself made further in the future than the window
// lets, or expired longer ago than the window lets, is out of the window,
// whatever the day of the request says. A window of zero turns the check
// off, the way it turns the check of the day off.
//
// A parameter that is not a number is refused whatever the window is, where
// the library reads it into a value that compares against nothing: the port
// refuses instead of accepting what it cannot hold to a window, and the
// deviation is one the registry of the project carries.
func checkSignatureWindow(params map[string]string, skew time.Duration) error {
	now := time.Now().Unix()
	window := int64(skew / time.Second)

	if value, ok := params["created"]; ok {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return errors.New("httpsig: the parameter created is not a number")
		}
		if skew > 0 && n-now > window {
			return ErrExpired
		}
	}

	if value, ok := params["expires"]; ok {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return errors.New("httpsig: the parameter expires is not a number")
		}
		if skew > 0 && now-n > window {
			return ErrExpired
		}
	}

	return nil
}

// checkDateValue checks that a day of a header is within the window of the
// clock skew.
func checkDateValue(value string, skew time.Duration) error {
	date, err := http.ParseTime(value)
	if err != nil {
		return fmt.Errorf("httpsig: read the day of the request: %w", err)
	}

	difference := time.Since(date)
	if difference < 0 {
		difference = -difference
	}
	if difference > skew {
		return ErrExpired
	}

	return nil
}

// checkRequired checks that the signature covers the headers the caller asks
// for.
//
// The names are compared without regard to the case, and a header that is not
// in the list is a header the sender did not sign: a request whose signature
// covers the day alone may be moved to another path or to another instance for
// the whole window of the skew, which is what the upstream backend refuses.
func checkRequired(signed, required []string) error {
	for _, want := range required {
		found := false
		for _, name := range signed {
			if strings.EqualFold(name, want) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%w: %s", ErrMissingHeader, want)
		}
	}
	return nil
}

// lowerHeaders returns the headers of a request with their names in lower
// case.
func lowerHeaders(headers http.Header) http.Header {
	out := http.Header{}
	for name, values := range headers {
		for _, value := range values {
			out.Add(strings.ToLower(name), value)
		}
	}
	return out
}

// lowerHeadersOfRequest returns the headers of a request with their names in
// lower case.
//
// The server of Go takes the header of the host out of the headers of the
// request and holds it in the field `Host` of it, so a signature that covers
// the host cannot be checked with the headers alone, and the host is read
// back from the request itself.
func lowerHeadersOfRequest(r *http.Request) http.Header {
	out := lowerHeaders(r.Header)
	if r.Host != "" {
		out.Set("host", r.Host)
	}
	return out
}

// paramOf reads a parameter of a signature.
//
// The names of the parameters of the draft are in camel case (`keyId`), and
// the other implementations of the draft write them in lower case
// (`keyid`), so the name is read without regard to the case.
func paramOf(params map[string]string, name string) string {
	if value, ok := params[name]; ok {
		return value
	}
	return params[strings.ToLower(name)]
}

// parseParams reads the parameters of a signature.
//
// The parameters are the pairs of a name and a value, separated by commas,
// and the value of a name is in quotes.
//
// The rules are the ones of the package `@peertube/http-signature`.
func parseParams(raw string) (map[string]string, error) {
	out := map[string]string{}

	for _, part := range splitParams(raw) {
		name, value, found := strings.Cut(part, "=")
		if !found {
			return nil, fmt.Errorf("httpsig: the parameter %q is malformed", part)
		}
		out[strings.TrimSpace(name)] = strings.Trim(strings.TrimSpace(value), `"`)
	}

	return out, nil
}

// splitParams splits the parameters of a signature at the commas that are
// outside of the quotes.
func splitParams(raw string) []string {
	var parts []string
	var current strings.Builder
	inQuotes := false

	for _, c := range raw {
		switch {
		case c == '"':
			inQuotes = !inQuotes
			current.WriteRune(c)
		case c == ',' && !inQuotes:
			parts = append(parts, current.String())
			current.Reset()
		default:
			current.WriteRune(c)
		}
	}

	if current.Len() > 0 {
		parts = append(parts, current.String())
	}

	return parts
}
