/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package objectstorage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// The names of the parts of the signature of the fourth version of the Amazon
// Web Services.
const (
	// signatureAlgorithm is the name of the signature.
	signatureAlgorithm = "AWS4-HMAC-SHA256"
	// signatureService is the name of the service of the object storage.
	signatureService = "s3"
	// signatureTerminator is the word that ends the key of the signature.
	signatureTerminator = "aws4_request"
)

// emptyPayloadHash is the hash of the contents that hold nothing.
//
// The rules are the ones of the signature of the fourth version of the Amazon
// Web Services, which hashes the contents of the request even when they hold
// nothing.
const emptyPayloadHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// signer signs the requests of the object storage.
//
// The upstream backend lets the library of the Amazon Web Services sign its
// requests. The port writes the signature itself, for it needs no library of
// its own.
type signer struct {
	// accessKey is the name of the account of the object storage.
	accessKey string
	// secretKey is the key of the account of the object storage.
	secretKey string
	// region is the region the bucket lives in.
	region string
	// now tells the time of the request.
	now func() time.Time
}

// sign signs the request.
//
// The rules are the ones of the signature of the fourth version of the Amazon
// Web Services, as the documentation of it tells them: the request is written
// down in a canonical form, the form is hashed, and the hash is signed with
// the key of the account.
//
// The payload hash is the hash of the contents of the request. The headers
// that are named in the list are signed beside the ones every request holds.
func (s signer) sign(req *http.Request, payloadHash string, headers []string) error {
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	host := req.Host
	if host == "" {
		host = req.URL.Host
	}

	names := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	for _, name := range headers {
		if req.Header.Get(name) == "" {
			continue
		}
		lower := strings.ToLower(name)
		if lower == "host" || lower == "x-amz-content-sha256" || lower == "x-amz-date" {
			continue
		}
		names = append(names, lower)
	}
	sort.Strings(names)

	var canonicalHeaders strings.Builder
	for _, name := range names {
		value := ""
		if name == "host" {
			value = host
		} else {
			value = req.Header.Get(name)
		}
		canonicalHeaders.WriteString(name)
		canonicalHeaders.WriteString(":")
		canonicalHeaders.WriteString(trimValue(value))
		canonicalHeaders.WriteString("\n")
	}

	signedHeaders := strings.Join(names, ";")

	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalPath(req.URL.Path),
		canonicalQuery(req.URL.Query()),
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := strings.Join([]string{dateStamp, s.region, signatureService, signatureTerminator}, "/")

	stringToSign := strings.Join([]string{
		signatureAlgorithm,
		amzDate,
		scope,
		hashOfString(canonicalRequest),
	}, "\n")

	signature := hex.EncodeToString(hmacSHA256(s.signingKey(dateStamp), stringToSign))

	req.Header.Set("Authorization", fmt.Sprintf(
		"%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		signatureAlgorithm, s.accessKey, scope, signedHeaders, signature))

	return nil
}

// signingKey returns the key that signs the request.
//
// The rules are the ones of the signature of the fourth version of the Amazon
// Web Services, which derives the key of the signature from the key of the
// account, the day, the region and the name of the service.
func (s signer) signingKey(dateStamp string) []byte {
	date := hmacSHA256([]byte("AWS4"+s.secretKey), dateStamp)
	region := hmacSHA256(date, s.region)
	service := hmacSHA256(region, signatureService)
	return hmacSHA256(service, signatureTerminator)
}

// canonicalPath returns the path of the request in the form the signature
// wants it.
//
// The rules are the ones of the signature of the fourth version of the Amazon
// Web Services: every part of the path is written as the percent of the code
// of every character of it that is not a letter, a number, a dash, an
// underline, a dot or a tilde, and the slashes are kept as they are.
func canonicalPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = uriEncode(part)
	}
	return strings.Join(parts, "/")
}

// canonicalQuery returns the query of the request in the form the signature
// wants it.
//
// The rules are the ones of the signature of the fourth version of the Amazon
// Web Services: the names and the values are written as the percent of the
// code of every character of them that is not a letter, a number, a dash, an
// underline, a dot or a tilde, and they are put in the order of their names.
func canonicalQuery(values url.Values) string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)

	parts := []string{}
	for _, name := range names {
		items := append([]string(nil), values[name]...)
		sort.Strings(items)
		for _, item := range items {
			parts = append(parts, uriEncode(name)+"="+uriEncode(item))
		}
	}
	return strings.Join(parts, "&")
}

// uriEncode writes a text the way the signature of the fourth version of the
// Amazon Web Services wants it.
//
// The rules are the ones of the reference of the signature, which keeps the
// letters, the numbers, the dashes, the underlines, the dots and the tildes
// as they are, and writes the other characters as the percent of their code.
func uriEncode(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			out.WriteByte(c)
		default:
			out.WriteString("%")
			out.WriteString(strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return out.String()
}

// trimValue trims a value of a header the way the signature of the fourth
// version of the Amazon Web Services wants it.
//
// The rules are the ones of the reference of the signature, which trims the
// spaces at the ends of the value and writes the spaces that follow each
// other as one.
func trimValue(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

// hashOfString returns the hash of a text.
func hashOfString(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// hmacSHA256 returns the message of a key.
func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(message))
	return mac.Sum(nil)
}
