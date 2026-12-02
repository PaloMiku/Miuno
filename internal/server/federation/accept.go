/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"net/http"
	"strconv"
	"strings"
)

// The content types that the upstream backend asks the caller with.
//
// The rules are the ones of the upstream constraint apOrHtml of the
// ActivityPubServerService, which asks the caller for the page of the
// browser, for the document of ActivityPub and for the document of the linked
// data.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
const HTMLType = "text/html"

// acceptsHTML reports whether the caller of the request wants a page of the
// browser rather than a document of the federation.
//
// The upstream backend derives the kind of the answer out of the header
// `Accept` of the request: it asks the caller for the page of the browser, for
// the document of ActivityPub and for the document of the linked data, and it
// answers with the page of the browser when it is the one that the caller
// wants most. A caller that names none of them gets the page of the browser
// as well.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func acceptsHTML(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	if accept == "" {
		// The upstream backend answers with the page of the browser when the
		// caller names no kind of answer at all, because the library of it
		// answers with the first of the kinds that it asked for.
		return true
	}

	best := negotiate(accept)
	return best != ActivityJSON && best != LDJSON
}

// acceptEntry is one entry of the header `Accept`.
type acceptEntry struct {
	// Type is the type of the entry.
	Type string
	// Subtype is the subtype of the entry.
	Subtype string
	// Params holds the parameters of the entry.
	Params map[string]string
	// Q is the weight of the entry.
	Q float64
	// Index is the place of the entry in the header.
	Index int
}

// parseAccept reads the header `Accept`.
//
// The rules are the ones of the upstream negotiator, which reads the entries
// of the header and keeps the weight of them.
func parseAccept(accept string) []acceptEntry {
	parts := strings.Split(accept, ",")
	entries := make([]acceptEntry, 0, len(parts))

	for i, part := range parts {
		entry, ok := parseAcceptEntry(strings.TrimSpace(part), i)
		if !ok {
			continue
		}
		entries = append(entries, entry)
	}

	return entries
}

// parseAcceptEntry reads one entry of the header `Accept`.
func parseAcceptEntry(text string, index int) (acceptEntry, bool) {
	parts := strings.SplitN(text, "/", 2)
	if len(parts) != 2 {
		return acceptEntry{}, false
	}

	entry := acceptEntry{
		Type:   strings.TrimSpace(parts[0]),
		Q:      1,
		Params: map[string]string{},
		Index:  index,
	}

	rest := parts[1]
	if at := strings.IndexByte(rest, ';'); at >= 0 {
		for _, param := range strings.Split(rest[at+1:], ";") {
			key, value, ok := strings.Cut(param, "=")
			if !ok {
				continue
			}
			key = strings.ToLower(strings.TrimSpace(key))
			value = strings.Trim(strings.TrimSpace(value), `"`)
			if key == "q" {
				weight, err := strconv.ParseFloat(value, 64)
				if err != nil {
					continue
				}
				entry.Q = weight
				break
			}
			entry.Params[key] = value
		}
		rest = rest[:at]
	}

	entry.Subtype = strings.TrimSpace(rest)
	if entry.Type == "" || entry.Subtype == "" {
		return acceptEntry{}, false
	}

	return entry, true
}

// priority is the place of a content type among the ones that the caller
// asked for.
//
// The fields are the ones of the upstream negotiator.
type priority struct {
	// Q is the weight of the answer.
	Q float64
	// S is the specificity of the answer.
	S int
	// O is the place of the entry of the header that matched.
	O int
	// I is the place of the content type among the ones that were asked for.
	I int
}

// negotiate returns the content type that the caller of the request wants
// most among the page of the browser, the document of ActivityPub and the
// document of the linked data.
//
// The rules are the ones of the upstream negotiator, which weighs the
// answers by the weight of the header and by how exact the entry of the
// header that matched them is.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func negotiate(accept string) string {
	candidates := []string{HTMLType, ActivityJSON, LDJSON}
	entries := parseAccept(accept)

	var (
		best    priority
		bestSet bool
	)

	for i, contentType := range candidates {
		candidate, _ := parseAcceptEntry(contentType, i)
		p, ok := priorityOf(candidate, entries)
		if !ok {
			continue
		}
		if !bestSet || betterPriority(p, best) {
			best = p
			bestSet = true
		}
	}

	if !bestSet {
		return ""
	}
	return candidates[best.I]
}

// priorityOf returns the place of the given content type among the ones that
// the caller asked for.
//
// The rules are the ones of the upstream negotiator: the entry of the header
// that names the content type the most exactly wins, and the weight of the
// header breaks the tie.
func priorityOf(candidate acceptEntry, entries []acceptEntry) (priority, bool) {
	best := priority{Q: 0, S: 0, O: -1, I: candidate.Index}

	for _, entry := range entries {
		specificity, ok := specificityOf(candidate, entry)
		if !ok {
			continue
		}

		p := priority{Q: entry.Q, S: specificity, O: entry.Index, I: candidate.Index}

		// The upstream negotiator prefers the entry that names the content
		// type the most exactly, and it weighs the entries of the header
		// only when they are equally exact.
		if p.S > best.S || (p.S == best.S && (p.Q > best.Q || (p.Q == best.Q && p.O < best.O))) {
			best = p
		}
	}

	if best.Q <= 0 {
		return best, false
	}
	return best, true
}

// specificityOf returns how exact the given entry of the header is for the
// given content type.
//
// The rules are the ones of the upstream negotiator: an entry that names the
// type exactly is more exact than an entry that names it with a star, and an
// entry that names the subtype exactly is more exact than an entry that names
// it with a star.
func specificityOf(candidate, entry acceptEntry) (int, bool) {
	specificity := 0
	if strings.EqualFold(entry.Type, candidate.Type) {
		specificity |= 4
	} else if entry.Type != "*" {
		return 0, false
	}

	if strings.EqualFold(entry.Subtype, candidate.Subtype) {
		specificity |= 2
	} else if entry.Subtype != "*" {
		return 0, false
	}

	// The parameters of the entry have to be the ones of the content type,
	// and a star stands for any of them.
	for key, value := range entry.Params {
		actual, ok := candidate.Params[key]
		if value != "*" && (!ok || !strings.EqualFold(value, actual)) {
			return 0, false
		}
		specificity |= 1
	}

	return specificity, true
}

// betterPriority reports whether the first answer is the one that the caller
// wants more than the second one.
//
// The rules are the ones of the upstream negotiator: the answer with the
// heavier weight wins, and the answer of the more exact entry of the header
// wins when the weights are the same.
func betterPriority(first, second priority) bool {
	if first.Q != second.Q {
		return first.Q > second.Q
	}
	if first.S != second.S {
		return first.S > second.S
	}
	if first.O != second.O {
		return first.O < second.O
	}
	return first.I < second.I
}
