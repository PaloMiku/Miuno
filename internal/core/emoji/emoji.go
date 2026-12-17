/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package emoji reads the custom emojis of the instance.
//
// The upstream backend keeps the custom emojis in the emoji table and packs
// them in two forms, the simple one and the detailed one. This port brings
// the simple one over, which is the one the client application reads.
package emoji

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Service reads the custom emojis of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
}

// NewService returns a Service that reads from the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries}
}

// Emoji is a custom emoji of the instance.
type Emoji struct {
	// ID is the identifier of the emoji.
	ID string
	// Name is the name of the emoji.
	Name string
	// Aliases lists the other names of the emoji.
	Aliases []string
	// Category is the category of the emoji.
	Category *string
	// PublicURL is the address of the emoji.
	PublicURL *string
	// OriginalURL is the address the emoji had before it was moved.
	OriginalURL string
	// LocalOnly keeps the emoji on this instance.
	LocalOnly bool
	// IsSensitive marks the emoji as sensitive.
	IsSensitive bool
	// RoleIDs lists the roles that may use the emoji as a reaction.
	RoleIDs []string
	// License is the license of the emoji.
	License *string
	// Host is the instance the emoji belongs to. A null value means that the
	// emoji belongs to this instance.
	//
	// The rules are the ones of the upstream MiEmoji.host.
	Host *string
}

// FindByName returns the custom emoji of the instance with the given name.
//
// It returns nil when the instance has no emoji with that name.
//
// The upstream backend looks the emoji up by its name and by the host of it,
// and the emoji of another instance has a host, so it is not found here.
func (s *Service) FindByName(ctx context.Context, name string) (*Emoji, error) {
	row, err := s.queries.EmojiOfLocalName(ctx, NormalizeName(TrimName(name)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emoji: %w", err)
	}
	return emojiOf(row), nil
}

// LocalURLsOfNames returns the addresses of the named emojis of the instance,
// read in one query.
func (s *Service) LocalURLsOfNames(ctx context.Context, names []string) (map[string]string, error) {
	out := map[string]string{}
	if len(names) == 0 {
		return out, nil
	}

	rows, err := s.queries.EmojiURLsOfLocalNames(ctx, names)
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emojis: %w", err)
	}

	for _, row := range rows {
		address := row.OriginalURL
		if row.PublicURL != "" {
			address = row.PublicURL
		}
		if address != "" {
			out[row.Name] = address
		}
	}
	return out, nil
}

// FindByHostAndName returns the custom emoji of another instance that the
// instance holds under the given host and name.
//
// The upstream backend reads the emoji of the instance that an account of
// that instance reacts with by the host of that account and the name of the
// emoji (ReactionService.create).
//
// Source: packages/backend/src/core/ReactionService.ts
func (s *Service) FindByHostAndName(ctx context.Context, host, name string) (*Emoji, error) {
	row, err := s.queries.EmojiOfHostAndName(ctx, sqlc.EmojiOfHostAndNameParams{
		Name: NormalizeName(TrimName(name)),
		Host: &host,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emoji: %w", err)
	}
	return emojiOf(row), nil
}

// EmojiNames is the custom emojis that one note names.
//
// OwnerHost is the host of the instance of the author of the note, which fills
// the place of the host that a name does not carry.
type EmojiNames struct {
	Names     []string
	OwnerHost string
}

// PopulateEmojis answers with the addresses of the custom emojis of the
// names it is given.
//
// The rules are the ones of the upstream CustomEmojiService.populateEmojis: a
// name is a name of an emoji and, at most, the host of the instance of the
// emoji, and the host of the owner of the note fills the place of the host
// that the name does not name. The emoji of the instance itself is not
// answered here, because the client of the instance knows it already.
//
// A name that names no emoji of the instance is left out of the answer.
//
// Source: packages/backend/src/core/CustomEmojiService.ts
func (s *Service) PopulateEmojis(ctx context.Context, names []string, ownerHost string) (map[string]string, error) {
	out, err := s.PopulateEmojisMany(ctx, []EmojiNames{{Names: names, OwnerHost: ownerHost}})
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

// PopulateEmojisMany answers with the addresses of the custom emojis of the
// notes of a batch, one answer for every note, in the order it is given.
//
// Every name of every note is read in one query: a page of notes of other
// instances names an emoji of every instance of it, and a query for every
// name turned the packing of the page into a round of queries.
func (s *Service) PopulateEmojisMany(ctx context.Context, notes []EmojiNames) ([]map[string]string, error) {
	out := make([]map[string]string, len(notes))
	for i := range out {
		out[i] = map[string]string{}
	}

	// The names of the notes are read as the pairs of a name and a host that
	// the query looks up, and the pair is read once for the batch.
	type pair struct{ name, host string }
	index := map[pair]int{}
	pairs := make([]pair, 0)
	named := make([][]struct {
		raw string
		at  int
	}, len(notes))

	for i, note := range notes {
		for _, raw := range note.Names {
			name, host, ok := parseEmojiString(raw, note.OwnerHost)
			if !ok || host == "" {
				continue
			}

			at, ok := index[pair{name, host}]
			if !ok {
				at = len(pairs)
				index[pair{name, host}] = at
				pairs = append(pairs, pair{name, host})
			}
			named[i] = append(named[i], struct {
				raw string
				at  int
			}{raw, at})
		}
	}

	if len(pairs) == 0 {
		return out, nil
	}

	names := make([]string, 0, len(pairs))
	hosts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		names = append(names, p.name)
		hosts = append(hosts, p.host)
	}

	rows, err := s.queries.EmojiURLsOfHostAndNames(ctx, sqlc.EmojiURLsOfHostAndNamesParams{
		Names: names,
		Hosts: hosts,
	})
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emojis: %w", err)
	}

	urls := make([]string, len(pairs))
	for _, row := range rows {
		if row.Host == nil {
			continue
		}
		at, ok := index[pair{row.Name, *row.Host}]
		if !ok {
			continue
		}
		url := row.OriginalURL
		if row.PublicURL != "" {
			url = row.PublicURL
		}
		if url != "" {
			urls[at] = url
		}
	}

	for i, named := range named {
		for _, n := range named {
			if urls[n.at] == "" {
				continue
			}
			out[i][n.raw] = urls[n.at]
		}
	}
	return out, nil
}

// emojiHostPattern matches the host of the instance of a custom emoji when it
// is named.
var emojiHostPattern = regexp.MustCompile(`^[\w.-]+$`)

// parseEmojiString reads the name of a custom emoji and the host of the
// instance of it.
//
// The rules are the ones of the upstream CustomEmojiService.parseEmojiStr: a
// host of "." is the instance itself, a name without a host belongs to the
// instance of the owner of the note, and a host that is the host of the
// instance is the instance itself as well. The name is a name of the instance
// itself, so it is normalized and checked by the rule of every emoji name.
func parseEmojiString(raw, ownerHost string) (string, string, bool) {
	namePart := raw
	hostPart := ""
	if at := strings.IndexByte(raw, '@'); at >= 0 {
		namePart = raw[:at]
		hostPart = raw[at+1:]
		if !emojiHostPattern.MatchString(hostPart) {
			return "", "", false
		}
	}

	name := NormalizeName(namePart)
	if !ValidName(name) {
		return "", "", false
	}

	var host string
	switch hostPart {
	case ".":
		host = ""
	case "":
		host = ownerHost
	default:
		host = hostPart
	}

	return name, host, true
}

// Detailed renders a custom emoji in the detailed form that the API returns.
//
// The rules are the ones of the upstream EmojiEntityService.packDetailed.
func (s *Service) Detailed(e *Emoji) map[string]any {
	// The upstream backend falls back to the original address of the emoji,
	// which keeps the old emojis working.
	url := e.OriginalURL
	if e.PublicURL != nil {
		url = *e.PublicURL
	}

	return map[string]any{
		"id":          e.ID,
		"aliases":     stringSlice(e.Aliases),
		"name":        e.Name,
		"category":    e.Category,
		"host":        e.Host,
		"url":         url,
		"license":     e.License,
		"isSensitive": e.IsSensitive,
		"localOnly":   e.LocalOnly,
		"roleIdsThatCanBeUsedThisEmojiAsReaction": stringSlice(e.RoleIDs),
	}
}

// Simple returns the custom emojis of the instance in the simple form.
//
// The rules are the ones of the upstream EmojiEntityService.packSimple.
//
// The upstream backend only packs the emojis of the instance itself, because
// the emojis of the other instances are not federated.
func (s *Service) Simple(ctx context.Context) ([]any, error) {
	rows, err := s.queries.EmojiSimple(ctx)
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emojis: %w", err)
	}

	out := []any{}
	for _, row := range rows {
		packed := map[string]any{
			"aliases":  stringSlice(row.Aliases),
			"name":     row.Name,
			"category": row.Category,
			"url":      row.PublicURL,
		}
		if row.LocalOnly {
			packed["localOnly"] = true
		}
		if row.IsSensitive {
			packed["isSensitive"] = true
		}
		if len(row.RoleIDs) > 0 {
			packed["roleIdsThatCanBeUsedThisEmojiAsReaction"] = stringSlice(row.RoleIDs)
		}

		out = append(out, packed)
	}
	return out, nil
}

// emojiOf renders a row of the emoji table in the form the service reads.
func emojiOf(row sqlc.Emoji) *Emoji {
	publicURL := row.PublicURL
	return &Emoji{
		ID:          row.ID,
		Name:        row.Name,
		Aliases:     row.Aliases,
		Category:    row.Category,
		PublicURL:   &publicURL,
		OriginalURL: row.OriginalURL,
		LocalOnly:   row.LocalOnly,
		IsSensitive: row.IsSensitive,
		RoleIDs:     row.RoleIDs,
		License:     row.License,
		Host:        row.Host,
	}
}

// stringSlice renders a list of strings, never as null.
func stringSlice(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
