/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"fmt"
	"net/url"
	"strings"
)

// SoftFailMask is the set of the faults that the check of an activity
// against the address it was read from tolerates.
//
// The upstream backend writes the faults of the check as the bits of a
// number, and it lets a caller of the check say which of them it tolerates.
// The port does the same.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
type SoftFailMask int

// The faults that the check of an activity against an address can find.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
const (
	// SoftFailStrict tolerates no fault at all.
	//
	// The upstream backend uses this mask when the lookup of an activity
	// was asked for by an account of the instance, because the account
	// wants the exact address of the activity and not a near one.
	SoftFailStrict SoftFailMask = 0

	// SoftFailNonCanonicalID tolerates an activity whose identifier is not
	// the address it was read from.
	//
	// The upstream backend allows this fault when the address of the
	// request and the address of the answer and the identifier of the
	// activity are not all the same, which happens when the instance of
	// the other network answers with the address of the activity instead
	// of the address of the note of it.
	SoftFailNonCanonicalID SoftFailMask = 1 << 0

	// SoftFailMisalignedOrigin tolerates an activity whose identifier lies
	// on a host that is one step deeper than the host of the request.
	//
	// The upstream backend keeps this fault in the list of the faults
	// although no path of the code sets it, because some of the
	// deployments of the other networks need it.
	SoftFailMisalignedOrigin SoftFailMask = 1 << 1

	// SoftFailCrossOrigin tolerates an activity whose identifier lies on
	// another host than the host of the request.
	//
	// The upstream backend lets this fault stand for the fault of the
	// origin that does not match either, because the two of them mean the
	// same thing to a reader of the activity.
	SoftFailCrossOrigin SoftFailMask = 1<<2 | SoftFailMisalignedOrigin

	// SoftFailAny tolerates every fault.
	//
	// The upstream backend writes that no path of the released code uses
	// this mask.
	SoftFailAny SoftFailMask = -1
)

// ActivityMatchError reports that an activity of the federation does not
// match the address that it was read from.
//
// The port writes the text of the errors of the upstream backend as they
// are, so that a caller of the port and a caller of the upstream backend
// refuse the same activities.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
type ActivityMatchError struct {
	Message string
}

func (e *ActivityMatchError) Error() string {
	return e.Message
}

// apURL is an address of a page of the federation.
//
// The upstream backend reads the addresses of the pages with the class `URL`
// of the runtime of Node, and the port reads them with the reader of the
// package `activitypub` itself, which holds the rules of that class.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
type apURL struct {
	// href is the address as the class `URL` of the runtime of Node writes
	// it.
	href string

	// protocol is the scheme of the address and the mark that stands for
	// it, such as `https:`.
	protocol string

	// host is the name of the host of the address and the port of it when
	// the address holds one.
	host string
}

// parseAPURL reads an address of a page the way the class `URL` of the
// runtime of Node reads it.
//
// The port reads the address by itself, because the class of the runtime of
// Node throws when the address holds a mark of the percent that stands for
// nothing, while the reader of the package `activitypub` keeps the address.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
func parseAPURL(raw string) (*apURL, error) {
	href, ok := normaliseURL(raw)
	if !ok {
		return nil, &ActivityMatchError{Message: fmt.Sprintf("Invalid URL: %s", raw)}
	}

	parsed, err := url.Parse(href)
	if err != nil {
		return nil, &ActivityMatchError{Message: fmt.Sprintf("Invalid URL: %s", raw)}
	}

	return &apURL{
		href:     href,
		protocol: parsed.Scheme + ":",
		host:     parsed.Host,
	}, nil
}

// withoutFragment returns the address without the mark of the fragment.
//
// The upstream backend writes the empty mark of the fragment into the
// addresses of the request and of the answer, because Mastodon sends the
// activities with a mark of the fragment in the address of them, and the
// identifier of an object never holds one.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
func (u *apURL) withoutFragment() *apURL {
	out := *u

	if index := strings.Index(out.href, "#"); index >= 0 {
		out.href = out.href[:index]
	}

	return &out
}

// withoutSynonymousSubdomain returns the address with the name of the host
// without the prefix `www.`.
//
// The upstream backend takes the prefix `www.` out of the name of the host,
// because the instances of the other networks serve the same document under
// the name of the host with the prefix and without it.
//
// The upstream backend takes the prefix out of the name of the host by
// writing the name of the host without it into the address of it, and the
// port does the same, so that the two of them hold the same address.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
func (u *apURL) withoutSynonymousSubdomain() *apURL {
	normalized := strings.TrimPrefix(u.host, "www.")
	if normalized == u.host {
		return u
	}

	out := *u
	out.href = strings.Replace(u.href, u.host, normalized, 1)

	// The name of the host of the address may have changed with it, and
	// the port of the address may have been written in it.
	if parsed, err := url.Parse(out.href); err == nil {
		out.host = parsed.Host
	}

	return &out
}

// hostFuzzyMatch reports whether the host of a candidate has the authority
// over the host of a request.
//
// The upstream backend lets the host of the candidate be one step deeper than
// the host of the request, and it holds the name of the host of the request
// to be the end of the name of the host of the candidate.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
func hostFuzzyMatch(requestHost string, candidateHost string) SoftFailMask {
	requestFqdn := requestHost
	if !strings.HasSuffix(requestFqdn, ".") {
		requestFqdn += "."
	}

	candidateFqdn := candidateHost
	if !strings.HasSuffix(candidateFqdn, ".") {
		candidateFqdn += "."
	}

	if requestFqdn == candidateFqdn {
		return SoftFailStrict
	}

	requestDNSDepth := len(strings.Split(requestFqdn, "."))
	candidateDNSDepth := len(strings.Split(candidateFqdn, "."))

	if candidateDNSDepth-requestDNSDepth != 1 {
		return SoftFailCrossOrigin
	}

	if strings.HasSuffix("."+candidateHost, "."+requestHost) {
		return SoftFailMisalignedOrigin
	}

	return SoftFailCrossOrigin
}

// AssertActivityMatchesURL checks an activity of the federation against the
// address that it was read from.
//
// The upstream backend reads an activity of the federation and checks it
// against the address it asked for it and the address it got, so that an
// instance of the other networks cannot make the instance of Misskey take
// an activity for the one of another instance.
//
// The check knows three faults:
//
//   - the identifier of the activity is not the address of the answer;
//   - the identifier of the activity is not the address of the request;
//   - the identifier of the activity lies on another host than the address
//     of the request.
//
// The caller says which of the faults it tolerates with the mask, and the
// check returns the faults that it found.
//
// Source: packages/backend/src/core/activitypub/misc/check-against-url.ts
func AssertActivityMatchesURL(requestURL string, activity IActivity, finalURL string, allowSoftfail SoftFailMask) (SoftFailMask, error) {
	// The activity must hold an identifier, because the check of the
	// authority of the instance over the activity rests on it.
	id, _ := activity["id"].(string)
	if id == "" {
		return 0, &ActivityMatchError{Message: "bad Activity: missing id field"}
	}

	var softfail SoftFailMask

	// The upstream backend throws the error when the caller does not
	// tolerate the fault, and it marks the fault when the caller does
	// tolerate it.
	requireSoftfail := func(needed SoftFailMask, message string) error {
		if allowSoftfail&needed != needed {
			return &ActivityMatchError{Message: message}
		}
		softfail |= needed
		return nil
	}

	requestURLParsed, err := parseAPURL(requestURL)
	if err != nil {
		return 0, err
	}
	requestURLParsed = requestURLParsed.withoutSynonymousSubdomain()

	idParsed, err := parseAPURL(id)
	if err != nil {
		return 0, err
	}
	idParsed = idParsed.withoutSynonymousSubdomain()

	finalURLParsed, err := parseAPURL(finalURL)
	if err != nil {
		return 0, err
	}
	finalURLParsed = finalURLParsed.withoutSynonymousSubdomain()

	// The upstream backend writes the empty mark of the fragment into the
	// addresses of the request and of the answer, and it leaves the
	// identifier of the activity alone.
	requestURLParsed = requestURLParsed.withoutFragment()
	finalURLParsed = finalURLParsed.withoutFragment()

	requestURLSecure := requestURLParsed.protocol == "https:"
	finalURLSecure := finalURLParsed.protocol == "https:"

	// The upstream backend refuses an activity that came over a connection
	// that was not safe, when the request was over a safe one.
	if requestURLSecure && !finalURLSecure {
		return 0, &ActivityMatchError{Message: fmt.Sprintf("bad Activity: id(%s) is not allowed to have http:// in the url", id)}
	}

	// The upstream backend compares the address of the answer with the
	// identifier of the activity.
	if finalURLParsed.href != idParsed.href {
		if err := requireSoftfail(SoftFailNonCanonicalID, fmt.Sprintf("bad Activity: id(%s) does not match response url(%s)", id, finalURLParsed.href)); err != nil {
			return 0, err
		}

		// The name of the host must match at least, because the
		// ActivityStreams asks for it.
		if idParsed.host != finalURLParsed.host {
			return 0, &ActivityMatchError{Message: fmt.Sprintf("bad Activity: id(%s) does not match response host(%s)", id, finalURLParsed.host)}
		}
	}

	// The upstream backend compares the address of the request with the
	// identifier of the activity.
	if requestURLParsed.href != idParsed.href {
		if err := requireSoftfail(SoftFailNonCanonicalID, fmt.Sprintf("bad Activity: id(%s) does not match request url(%s)", id, requestURLParsed.href)); err != nil {
			return 0, err
		}

		// The upstream backend lets the activity stand when the caller
		// allows the origin of it to be another one than the origin of
		// the request, but it does not let it stand when the origin of
		// the answer and the origin of the identifier do not match.
		hostResult := hostFuzzyMatch(requestURLParsed.host, idParsed.host)

		if err := requireSoftfail(hostResult, fmt.Sprintf("bad Activity: id(%s) is valid but is not the same origin as request url(%s)", id, requestURLParsed.href)); err != nil {
			return 0, err
		}
	}

	return softfail, nil
}
