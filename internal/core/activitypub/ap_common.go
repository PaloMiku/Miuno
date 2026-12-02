/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"math"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/net/idna"
	"golang.org/x/text/unicode/norm"
)

// nfkc is the compatibility normalisation of Unicode.
//
// The upstream backend writes a text with the method `normalize` of the
// runtime of Node and the form `NFKC`.
//
// Source: packages/backend/src/misc/normalize-for-search.ts
var nfkc = norm.NFKC

// The rules that the port and the upstream backend share when they read the
// documents of the federation.
//
// The upstream backend reads them in the files of the services of it, and the
// port holds them in this file, because the services of the port reach into
// the database of the instance in different ways and the rules of the
// documents of the federation do not change with them.

// The profile that writes the name of a host in the punycode.
//
// The upstream backend writes the name of the host of an address in the
// punycode with the function `domainToASCII` of the runtime of Node, which
// writes the name of the host in small letters and writes the name of the
// host in the punycode.
//
// The function of the runtime of Node refuses a name of a host that holds
// nothing but the characters that the standard of the names of the domains
// allows, and the port refuses them as well, so that the port and the
// upstream backend read the same host out of the same address.
//
// The profile does not refuse the name of a host that begins or ends with a
// dash, because the function of the runtime of Node keeps it.
//
// Source: packages/backend/src/core/UtilityService.ts
var punycodeProfile = idna.New(
	idna.MapForLookup(),
	idna.CheckHyphens(false),
	idna.StrictDomainName(false),
)

// toASCII writes the name of a host in the punycode.
//
// The upstream backend writes the name of the host of an address in the
// punycode with the function `domainToASCII` of the runtime of Node.
//
// The port returns the name of the host unchanged when the punycode of it
// cannot be written, because the function of the runtime of Node returns the
// empty string in that case, and the port needs the name of the host to
// refuse the addresses that lie on another host.
//
// Source: packages/backend/src/core/UtilityService.ts
func toASCII(host string) string {
	ascii, err := punycodeProfile.ToASCII(host)
	if err != nil {
		return host
	}
	return ascii
}

// punyHostOf returns the name of the host of an address, in the punycode.
//
// The upstream backend reads the name of the host out of the address with the
// class `URL` of the runtime of Node, and it writes the name of the host in
// the punycode and the port of the address behind it.
//
// Source: packages/backend/src/core/UtilityService.ts
func punyHostOf(uri string) (string, error) {
	parsed, err := parseAPURL(uri)
	if err != nil {
		return "", err
	}

	return punyHostName(parsed.host), nil
}

// punyHostName writes the name of a host in the punycode.
//
// The upstream backend writes the name of the host in the punycode with the
// function `domainToASCII` of the runtime of Node, and it writes it in small
// letters.
//
// The port of the address is not a part of the name of the host, and the
// upstream backend writes the name of the host in the punycode without it,
// and it writes the port of the address behind the name of the host.
//
// Source: packages/backend/src/core/UtilityService.ts
func punyHostName(host string) string {
	name, port := host, ""
	if index := strings.LastIndex(host, ":"); index >= 0 && !strings.Contains(host[index+1:], "]") {
		name = host[:index]
		port = host[index+1:]
	}

	name = strings.ToLower(toASCII(name))
	if port == "" {
		return name
	}

	return name + ":" + port
}

// The forms of the moment of the creation of a note that the runtime of Node
// reads out of a document of the federation.
//
// The class `Date` of the runtime of Node reads the date alone and the
// moment of the day without the mark of the zone of it, and it reads the
// moment of the day with the mark of the zone of it.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
const (
	apDateLayout      = "2006-01-02"
	apDateTimeLayout  = "2006-01-02T15:04:05"
	apDateTimeMsLayot = "2006-01-02T15:04:05.000"
)

// ParseAPTime reads a moment out of the text of a document of the
// federation, such as the moment the note was written or the moment the
// sharing of it was carried out.
//
// The upstream backend reads the moment of the creation of a note with the
// class `Date` of the runtime of Node, and it refuses the moment when the
// class of it reads no moment at all.
//
// The port reads the moment with the forms of the text of it that the class
// of the runtime of Node reads, and it reads the moment without the mark of
// the zone of it as the moment of the zone of the instance.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func ParseAPTime(text string) (time.Time, bool) {
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		apDateTimeMsLayot,
		apDateTimeLayout,
		apDateLayout,
	} {
		moment, err := time.Parse(layout, text)
		if err != nil {
			continue
		}
		return moment.UTC(), true
	}

	return time.Time{}, false
}

// APMomentState tells what a field of a document of the federation named for
// a moment.
type APMomentState int

const (
	// APMomentUnset tells that the field named no moment, the way a field
	// that is not there, and the values that are false in the runtime of
	// Node, name nothing.
	APMomentUnset APMomentState = iota

	// APMomentValid tells that the field named a moment that the runtime of
	// Node reads.
	APMomentValid

	// APMomentUnreadable tells that the field holds something that the
	// runtime of Node reads no moment out of.
	APMomentUnreadable
)

// APMoment reads a moment out of the value of a field of a document of the
// federation the way the class `Date` of the runtime of Node reads one.
//
// The upstream backend hands the value of the field to the class `Date` of
// the runtime of Node, and the class of it reads a moment out of a text that
// names one and out of a number of the milliseconds from the epoch alike,
// and it reads the truth of the runtime of Node as the millisecond that
// follows the epoch. The values that are false in the runtime of Node name
// no moment, and the values that the class of it cannot read name no moment
// either.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func APMoment(value APObject) (time.Time, APMomentState) {
	switch typed := value.(type) {
	case nil:
		return time.Time{}, APMomentUnset
	case string:
		if typed == "" {
			return time.Time{}, APMomentUnset
		}
		if moment, ok := ParseAPTime(typed); ok {
			return moment, APMomentValid
		}
		return time.Time{}, APMomentUnreadable
	case float64:
		// The class `Date` of the runtime of Node reads no moment out of a
		// number that lies outside of the range of the moments of it, which
		// holds the hundred million days that follow the epoch.
		if math.IsNaN(typed) || math.IsInf(typed, 0) || math.Abs(typed) > 8640000000000000 {
			return time.Time{}, APMomentUnreadable
		}
		if typed == 0 {
			return time.Time{}, APMomentUnset
		}
		return time.UnixMilli(int64(typed)), APMomentValid
	case bool:
		if !typed {
			return time.Time{}, APMomentUnset
		}
		return time.UnixMilli(1), APMomentValid
	}
	return time.Time{}, APMomentUnreadable
}

// StatusError is the refusal of the instance of the port.
//
// The upstream backend throws it when it refuses a document of the federation
// with a status of the answer of it, and it tells the failures of the client
// from the failures of the server with the status of the answer.
//
// Source: packages/backend/src/misc/status-error.ts
type StatusError struct {
	// StatusCode is the status of the refusal.
	StatusCode int

	// Message is the description of the refusal.
	Message string
}

// Error returns the description of the refusal.
func (e *StatusError) Error() string {
	return "activitypub: " + e.Message
}

// IsClientError reports whether the refusal is the one of the client.
//
// The upstream backend tells a refusal of the client from a refusal of the
// server by the status of the answer, and a refusal of the client is a
// refusal of the status of the fourth hundred.
//
// Source: packages/backend/src/misc/status-error.ts
func (e *StatusError) IsClientError() bool {
	return e.StatusCode >= 400 && e.StatusCode < 500
}

// IsRetryable reports whether the refusal may pass.
//
// The upstream backend lets the refusals of the server pass, and it lets the
// refusals of the client pass when the client is too many requests.
//
// Source: packages/backend/src/misc/status-error.ts
func (e *StatusError) IsRetryable() bool {
	return !e.IsClientError() || e.StatusCode == 429
}

// checkHTTPS reports whether the address of a document of the federation is
// one the instance reads.
//
// The upstream backend refuses the address of the plain web with the check of
// the scheme of it, and it is the deployment that decides whether the plain
// web is read at all: the check of the upstream backend reads the variable
// `NODE_ENV`, and the WebFinger of it reads `MISSKEY_WEBFINGER_USE_HTTP`.
//
// The port reads one setting of its configuration for both, which is off
// until the operator turns it on, because a deployment of the port has no
// `NODE_ENV` to read and a build of the port has no test mode. Read
// `../docs/comparison.md` for the entry of the fork.
//
// Source: packages/backend/src/misc/check-https.ts
func checkHTTPS(url string) bool {
	if strings.HasPrefix(url, "https://") {
		return true
	}
	return strings.HasPrefix(url, "http://") && allowInsecureFederation.Load()
}

// allowInsecureFederation reports whether the instance reads the documents of
// the federation over the plain web.
//
// It is a value of the process rather than a field of every service, because
// the reading of a document happens in the services of the accounts, of the
// notes and of the files, and every one of them would carry the same field.
var allowInsecureFederation atomic.Bool

// SetAllowInsecureFederation tells the package whether the instance reads the
// documents of the federation over the plain web.
//
// The command of the instance calls it once, from the configuration, before
// the server of the instance serves a request.
func SetAllowInsecureFederation(allow bool) {
	allowInsecureFederation.Store(allow)
}

// truncateRunes cuts a text off after the given number of the characters of
// it.
//
// The upstream backend cuts a text off with the function `substring` of the
// library `stringz`, which counts the characters of the text the way the
// library counts them.
//
// The port cuts it off the same way, and the file `ap_characters.go` holds
// the expression that counts the characters of a text.
//
// Source: packages/backend/src/misc/truncate.ts
func truncateRunes(text string, size int) string {
	return truncateCharacters(text, size)
}

// isTruthy reports whether a value of a document of the federation holds in
// the sense of the truthy test of the JavaScript.
//
// The upstream backend reads the fields of a document that are only
// informational with a truthy test, so the null of JSON, the empty text, the
// zero and the false are a field that the document does not set, and a text
// that holds something, an object and an array are a field it sets.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func isTruthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0 && !math.IsNaN(v)
	case string:
		return v != ""
	default:
		return true
	}
}

// normalizeTags writes the topics of an account in the form that the
// instance looks them up with.
//
// The upstream backend writes the topics of an account in the compatibility
// normalisation of Unicode before it lower cases them, so that a topic that
// is written in full width characters is the same topic as the one that is
// written in half width characters.
//
// Source: packages/backend/src/misc/normalize-for-search.ts
func normalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		out = append(out, normalizeForSearch(tag))
	}
	return out
}

// normalizeForSearch writes a text in the form that the instance looks it up
// with.
//
// The upstream backend writes the text in the compatibility normalisation of
// Unicode before it lower cases it.
//
// Source: packages/backend/src/misc/normalize-for-search.ts
func normalizeForSearch(text string) string {
	return strings.ToLower(normalizeNFKC(text))
}

// normalizeNFKC writes a text in the compatibility normalisation of Unicode.
//
// The upstream backend writes the text with the method `normalize` of the
// runtime of Node and the form `NFKC`.
//
// Source: packages/backend/src/misc/normalize-for-search.ts
func normalizeNFKC(text string) string {
	return nfkc.String(text)
}
