/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CanonicalReaction returns a reaction name in the form used to compare
// reactions with the hard-muted emojis of an account.
//
// A local custom emoji is stored without a host, while the API may name it
// with the local host written as a dot. Both forms, and the host of a remote
// custom emoji, are normalized here so that a mute matches every spelling of
// the same emoji.
func CanonicalReaction(reaction string) string {
	if len(reaction) < 2 || reaction[0] != ':' || reaction[len(reaction)-1] != ':' {
		return reaction
	}

	inner := reaction[1 : len(reaction)-1]
	name := inner
	host := ""
	if at := strings.LastIndex(inner, "@"); at >= 0 {
		name = inner[:at]
		host = inner[at+1:]
	}
	name = NormalizeName(name)
	if host == "" || host == "." {
		return ":" + name + ":"
	}
	return ":" + name + "@" + strings.ToLower(host) + ":"
}

// MuteSet holds the hard-muted emojis of an account in a form that is cheap
// to compare against a reaction.
type MuteSet map[string]struct{}

// NewMuteSet builds a MuteSet from the entries stored on an account profile.
func NewMuteSet(entries []string) MuteSet {
	out := make(MuteSet, len(entries))
	for _, entry := range entries {
		if entry == "" {
			continue
		}
		out[CanonicalReaction(entry)] = struct{}{}
	}
	return out
}

// DecodeMuteSet reads the JSON column of the hard-muted emojis of an account.
func DecodeMuteSet(raw []byte) (MuteSet, error) {
	if len(raw) == 0 {
		return MuteSet{}, nil
	}
	var entries []string
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("emoji: read the hard-muted emojis: %w", err)
	}
	return NewMuteSet(entries), nil
}

// Muted reports whether a reaction matches one of the muted emojis.
func (s MuteSet) Muted(reaction string) bool {
	if len(s) == 0 {
		return false
	}
	_, ok := s[CanonicalReaction(reaction)]
	return ok
}
