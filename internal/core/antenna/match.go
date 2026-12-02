/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package antenna

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Rules are the rules of an antenna, read once for a subscription of the
// stream.
//
// The upstream backend matches every note against every antenna when the note
// is written, and it keeps the notes that hit in the timeline of the antenna.
// This port reads the notes of an antenna from the notes of the instance, so
// the channel of an antenna reads the rules when it opens and matches every
// note that the stream publishes against them.
type Rules struct {
	// OwnerID is the account the antenna belongs to.
	OwnerID string
	// Src is the source of the notes of the antenna.
	Src string
	// Keywords holds the groups of words a note has to hold.
	Keywords [][]string
	// ExcludeKeywords holds the groups of words that keep a note out.
	ExcludeKeywords [][]string
	// Users holds the accounts an antenna of the source users watches, or
	// the ones it leaves out when its source is users_blacklist, as full
	// addresses.
	Users map[string]bool
	// Members holds the accounts of the list an antenna of the source list
	// watches, as identifiers.
	Members map[string]bool
	// CaseSensitive compares the words of the antenna with the case of the
	// note.
	CaseSensitive bool
	// LocalOnly keeps only the notes of the accounts of this instance.
	LocalOnly bool
	// ExcludeBots leaves out the notes of the accounts marked as bots.
	ExcludeBots bool
	// WithReplies keeps the replies of the notes.
	WithReplies bool
	// WithFile keeps only the notes that hold a file.
	WithFile bool
	// ExcludeNotesInSensitiveChannel leaves out the notes of a channel
	// marked as sensitive.
	ExcludeNotesInSensitiveChannel bool

	// localHost is the host of this instance, which completes the address
	// of a local account.
	localHost string
}

// RulesOf reads the rules of an antenna.
//
// The members of the list an antenna of the source list watches are read
// here, once for the subscription, because the match of a note may not wait
// for the database: the stream matches a note for every connection that
// watches the antenna.
func (s *Service) RulesOf(ctx context.Context, found *sqlc.Antenna) (*Rules, error) {
	keywords, err := decodeGroups(found.Keywords)
	if err != nil {
		return nil, err
	}
	excluded, err := decodeGroups(found.ExcludeKeywords)
	if err != nil {
		return nil, err
	}

	rules := &Rules{
		OwnerID:                        found.UserID,
		Src:                            string(found.Src),
		Keywords:                       cleanGroups(keywords),
		ExcludeKeywords:                cleanGroups(excluded),
		Users:                          s.acctSet(found.Users),
		Members:                        map[string]bool{},
		CaseSensitive:                  found.CaseSensitive,
		LocalOnly:                      found.LocalOnly,
		ExcludeBots:                    found.ExcludeBots,
		WithReplies:                    found.WithReplies,
		WithFile:                       found.WithFile,
		ExcludeNotesInSensitiveChannel: found.ExcludeNotesInSensitiveChannel,
		localHost:                      strings.ToLower(s.cfg.Host),
	}

	if rules.Src == SrcList && found.UserListID != nil {
		ids, err := s.queries.UserListMembershipUserIDs(ctx, *found.UserListID)
		if err != nil {
			return nil, fmt.Errorf("antenna: read the members of the list of accounts: %w", err)
		}
		for _, id := range ids {
			rules.Members[id] = true
		}
	}

	return rules, nil
}

// Match tells whether a note belongs to the antenna.
//
// The rules are the ones of the upstream AntennaService.checkHitAntenna, over
// the note as the stream publishes it: the packed note, whose fields are the
// ones the client reads.
//
// The visibility of the note is not one of the rules here. The two rules the
// upstream match holds, the note that only the accounts it names may see and
// the note that only the followers of its author may see, are the rules of
// every channel of the stream, and the channel of an antenna asks whether the
// caller may see the note before it asks the antenna.
func (r *Rules) Match(note map[string]any) bool {
	author := packedMap(note, "user")
	if author == nil {
		return false
	}

	if r.ExcludeNotesInSensitiveChannel {
		if channel := packedMap(note, "channel"); channel != nil {
			if sensitive, _ := channel["isSensitive"].(bool); sensitive {
				return false
			}
		}
	}

	if r.ExcludeBots {
		if bot, _ := author["isBot"].(bool); bot {
			return false
		}
	}

	if r.LocalOnly {
		if host := packedString(author, "host"); host != "" {
			return false
		}
	}

	if !r.WithReplies && packedString(note, "replyId") != "" {
		return false
	}

	switch r.Src {
	case SrcList:
		// An antenna of a list watches the accounts of the list, and it
		// watches no account when the list is not there.
		if !r.Members[packedString(note, "userId")] {
			return false
		}
	case SrcUsers:
		if !r.Users[r.acctOf(author)] {
			return false
		}
	case SrcUsersBlacklist:
		if r.Users[r.acctOf(author)] {
			return false
		}
	}

	text, holdsText := packedText(note)

	if len(r.Keywords) > 0 {
		// A note without a word of its own holds no keyword.
		if !holdsText || !r.matchesAny(r.Keywords, text) {
			return false
		}
	}

	if len(r.ExcludeKeywords) > 0 {
		if !holdsText || r.matchesAny(r.ExcludeKeywords, text) {
			return false
		}
	}

	if r.WithFile && len(packedStrings(note, "fileIds")) == 0 {
		return false
	}

	return true
}

// matchesAny reports whether the text holds every word of one of the groups.
//
// The groups are the cleaned ones: an empty word is no word at all, and a group
// that holds no word is dropped, so a group of empty words matches nothing.
func (r *Rules) matchesAny(groups [][]string, text string) bool {
	lowered := strings.ToLower(text)

	for _, group := range groups {
		if len(group) == 0 {
			continue
		}

		matched := true
		for _, word := range group {
			subject := text
			if !r.CaseSensitive {
				subject = lowered
				word = strings.ToLower(word)
			}
			if !strings.Contains(subject, word) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}

	return false
}

// cleanGroups drops the empty words and the groups that hold no word.
//
// The rules are the ones of the upstream match, which cleans the words of the
// antenna before it looks for them: a group of empty words is a group of no
// word, and an antenna of no word watches every note.
func cleanGroups(groups [][]string) [][]string {
	out := make([][]string, 0, len(groups))
	for _, group := range groups {
		words := make([]string, 0, len(group))
		for _, word := range group {
			if word != "" {
				words = append(words, word)
			}
		}
		if len(words) > 0 {
			out = append(out, words)
		}
	}
	return out
}

// acctOf renders the author of a note as the address the antenna compares.
//
// The rules are the ones of the upstream UtilityService.getFullApAccount: an
// account of another instance is its name and the host of that instance, and
// an account of this instance is its name and the host of this one.
func (r *Rules) acctOf(author map[string]any) string {
	username := packedString(author, "username")
	if username == "" {
		return ""
	}

	host := packedString(author, "host")
	if host == "" {
		host = r.localHost
	}

	return strings.ToLower(username) + "@" + strings.ToLower(host)
}

// acctSet renders the accounts of an antenna as the addresses it compares.
func (s *Service) acctSet(names []string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, name := range s.accts(names) {
		out[name] = true
	}
	return out
}

// decodeGroups reads the groups of words of a jsonb column.
func decodeGroups(encoded []byte) ([][]string, error) {
	if len(encoded) == 0 {
		return nil, nil
	}

	var groups [][]string
	if err := json.Unmarshal(encoded, &groups); err != nil {
		return nil, fmt.Errorf("antenna: read the words of the antenna: %w", err)
	}
	return groups, nil
}

// packedText returns the text of a packed note, which is what the words of an
// antenna are looked for in.
//
// The second answer tells whether the note holds a text or a content warning
// at all, which is the difference the upstream match makes between a note of
// no word and a note of an empty one.
func packedText(note map[string]any) (string, bool) {
	text, holdsText := packedNullableString(note, "text")
	warning, holdsWarning := packedNullableString(note, "cw")

	// The upstream match joins the two with a line break, so that a word
	// that ends one and begins the other is not found.
	return text + "\n" + warning, holdsText || holdsWarning
}

// packedString reads a text field of a packed note.
//
// The fields that are not there are kept as null by the packing, so a field
// that holds no value reads as an empty text.
func packedString(node map[string]any, name string) string {
	text, _ := packedNullableString(node, name)
	return text
}

// packedNullableString reads a text field of a packed note, and tells whether
// the field was there.
func packedNullableString(node map[string]any, name string) (string, bool) {
	switch value := node[name].(type) {
	case string:
		return value, true
	case *string:
		if value == nil {
			return "", false
		}
		return *value, true
	default:
		return "", false
	}
}

// packedStrings reads a list of texts of a packed note.
func packedStrings(node map[string]any, name string) []string {
	switch value := node[name].(type) {
	case []string:
		return value
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return out
	default:
		return nil
	}
}

// packedMap reads a nested object of a packed note.
func packedMap(node map[string]any, name string) map[string]any {
	value, ok := node[name].(map[string]any)
	if !ok {
		return nil
	}
	return value
}
