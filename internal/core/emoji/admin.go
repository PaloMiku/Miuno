/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The reasons an operation on a custom emoji can fail.
var (
	// ErrNoSuchEmoji is returned when no emoji has the name or the
	// identifier.
	ErrNoSuchEmoji = errors.New("emoji: no such emoji")
	// ErrDuplicateName is returned when the instance holds an emoji with the
	// name already.
	ErrDuplicateName = errors.New("emoji: the name is taken")
	// ErrVersionConflict is returned when the emoji changed since the moment
	// the caller read it.
	ErrVersionConflict = errors.New("emoji: the emoji changed since it was read")
)

// asDuplicateName turns the refusal of the database of a name that is taken
// into the error of the package, so that the caller answers the same way
// whether the check before the write or the index caught the duplicate.
func asDuplicateName(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrDuplicateName
	}
	return err
}

// emojiQueryPattern matches the names of the emojis that a query names.
//
// The rules are the ones of the upstream admin/emoji/list endpoint.
var emojiQueryPattern = regexp.MustCompile(`:([\p{L}\p{N}\p{M}_]*):`)

// Detailed is a custom emoji of the instance with all of its columns.
//
// The upstream backend packs the custom emojis of the administration in the
// detailed form, which holds the name, the aliases and the address of the
// emoji. This port holds the columns of the row as well, so that the
// administration may read them.
type Detailed struct {
	// ID is the identifier of the emoji.
	ID string
	// UpdatedAt is the moment the emoji changed.
	UpdatedAt time.Time
	// Name is the name of the emoji.
	Name string
	// Aliases lists the other names of the emoji.
	Aliases []string
	// Category is the category of the emoji.
	Category *string
	// PublicURL is the address of the emoji.
	PublicURL string
	// OriginalURL is the address the emoji had before it was moved.
	OriginalURL string
	// Type is the kind of the contents of the emoji.
	Type *string
	// License is the license of the emoji.
	License *string
	// IsSensitive marks the emoji as sensitive.
	IsSensitive bool
	// LocalOnly keeps the emoji on this instance.
	LocalOnly bool
	// Host is the instance the emoji belongs to. A null value means that the
	// emoji belongs to this instance.
	//
	// The rules are the ones of the upstream MiEmoji.host.
	Host *string
	// URI is the ActivityPub identifier of the emoji of another instance.
	//
	// The rules are the ones of the upstream MiEmoji.uri.
	URI *string
	// RoleIDs lists the roles that may use the emoji as a reaction.
	RoleIDs []string
}

// ListOptions describes a list of the custom emojis.
type ListOptions struct {
	// Limit is the number of emojis the list holds.
	Limit int
	// SinceID is the identifier of the newest row of the list.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	UntilID *string
	// SinceDate is the moment the newest row of the list was made at.
	SinceDate *time.Time
	// UntilDate is the moment the oldest row of the list was made at.
	UntilDate *time.Time
	// Query holds the text the list is filtered by.
	Query *string
}

// List returns the custom emojis of the instance.
//
// The rules are the ones of the upstream admin/emoji/list endpoint: the list
// holds the newest emoji first, unless the caller names a starting point, and
// a query that names the emojis holds those emojis only.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]*Detailed, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	// The upstream backend reads every emoji of the instance when the caller
	// names a text, and it keeps the text out of the query of the database.
	var listLimit *int64
	if opts.Query == nil {
		value := int64(limit)
		listLimit = &value
	}

	var (
		rows []sqlc.Emoji
		err  error
	)
	if bounds.Ascending {
		rows, err = s.queries.EmojiListAsc(ctx, sqlc.EmojiListAscParams{
			SinceID:   bounds.SinceID,
			UntilID:   bounds.UntilID,
			ListLimit: listLimit,
		})
	} else {
		rows, err = s.queries.EmojiListDesc(ctx, sqlc.EmojiListDescParams{
			SinceID:   bounds.SinceID,
			UntilID:   bounds.UntilID,
			ListLimit: listLimit,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emojis: %w", err)
	}

	out := make([]*Detailed, 0, len(rows))
	for _, row := range rows {
		out = append(out, detailedOf(row))
	}

	if opts.Query == nil {
		return out, nil
	}

	// The upstream backend keeps one emoji more than it promised, because it
	// cuts the list with the index of the limit.
	filtered := []*Detailed{}
	for _, e := range out {
		if matchesQuery(e, *opts.Query) {
			filtered = append(filtered, e)
		}
	}
	if len(filtered) > limit+1 {
		filtered = filtered[:limit+1]
	}

	return filtered, nil
}

// All returns every custom emoji of the instance, the oldest first.
//
// The rules are the ones of the upstream ExportCustomEmojisProcessorService,
// which reads the emojis of the instance in the order of their identifiers.
func (s *Service) All(ctx context.Context) ([]*Detailed, error) {
	rows, err := s.queries.EmojiAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emojis: %w", err)
	}

	out := make([]*Detailed, 0, len(rows))
	for _, row := range rows {
		out = append(out, detailedOf(row))
	}
	return out, nil
}

// AddOptions describes a custom emoji to make.
type AddOptions struct {
	// Name is the name of the emoji.
	Name string
	// Category is the category of the emoji.
	Category *string
	// Aliases lists the other names of the emoji.
	Aliases []string
	// OriginalURL is the address the emoji had before it was moved.
	OriginalURL string
	// PublicURL is the address of the emoji.
	PublicURL string
	// Type is the kind of the contents of the emoji.
	Type *string
	// License is the license of the emoji.
	License *string
	// IsSensitive marks the emoji as sensitive.
	IsSensitive bool
	// LocalOnly keeps the emoji on this instance.
	LocalOnly bool
	// Host is the instance the emoji belongs to. A null value means that the
	// emoji belongs to this instance.
	//
	// The rules are the ones of the upstream MiEmoji.host.
	Host *string
	// URI is the ActivityPub identifier of the emoji of another instance.
	//
	// The rules are the ones of the upstream MiEmoji.uri.
	URI *string
	// RoleIDs lists the roles that may use the emoji as a reaction.
	RoleIDs []string
}

// Add makes a custom emoji.
//
// The rules are the ones of the upstream CustomEmojiService.add.
func (s *Service) Add(ctx context.Context, opts AddOptions) (*Detailed, error) {
	params := newCreateParams(opts)

	if err := s.queries.EmojiCreate(ctx, params); err != nil {
		return nil, fmt.Errorf("emoji: insert the emoji: %w", asDuplicateName(err))
	}

	emoji, err := s.FindByID(ctx, params.ID)
	if err != nil {
		return nil, err
	}
	if emoji != nil {
		publishAdded(s.PackDetailed(emoji))
	}

	return emoji, nil
}

// newCreateParams reads the options of a custom emoji to make in the form the
// query that makes it reads.
//
// The columns of the aliases and of the roles hold no null, so a caller that
// names none of them leaves the lists empty.
func newCreateParams(opts AddOptions) sqlc.EmojiCreateParams {
	now := sqlc.Now()

	aliases := opts.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	roleIDs := opts.RoleIDs
	if roleIDs == nil {
		roleIDs = []string{}
	}

	return sqlc.EmojiCreateParams{
		ID:          mid.AID(now.Time),
		UpdatedAt:   now,
		Name:        opts.Name,
		Aliases:     aliases,
		Category:    opts.Category,
		PublicURL:   opts.PublicURL,
		OriginalURL: opts.OriginalURL,
		Type:        opts.Type,
		License:     opts.License,
		IsSensitive: opts.IsSensitive,
		LocalOnly:   opts.LocalOnly,
		RoleIDs:     roleIDs,
		Host:        opts.Host,
		URI:         opts.URI,
	}
}

// detailedOfCreate renders the row a create writes in the detailed form of
// the administration.
func detailedOfCreate(params sqlc.EmojiCreateParams) *Detailed {
	return &Detailed{
		ID:          params.ID,
		UpdatedAt:   sqlc.Moment(params.UpdatedAt),
		Name:        params.Name,
		Aliases:     params.Aliases,
		Category:    params.Category,
		PublicURL:   params.PublicURL,
		OriginalURL: params.OriginalURL,
		Type:        params.Type,
		License:     params.License,
		IsSensitive: params.IsSensitive,
		LocalOnly:   params.LocalOnly,
		Host:        params.Host,
		URI:         params.URI,
		RoleIDs:     params.RoleIDs,
	}
}

// updateParamsOf reads the properties of a change of a custom emoji into the
// parameters of the query of the write.
//
// Only the properties that the caller names are given, so that the columns the
// caller does not name stay as the row holds them.
func updateParamsOf(sets map[string]any, id string) sqlc.EmojiUpdateIfUnchangedParams {
	params := sqlc.EmojiUpdateIfUnchangedParams{UpdatedAt: sqlc.Now(), ID: id}

	if value, ok := sets["name"]; ok {
		params.GivenName = true
		if value != nil {
			name := value.(string)
			params.Name = &name
		}
	}
	if value, ok := sets["category"]; ok {
		params.GivenCategory = true
		if value != nil {
			category := value.(string)
			params.Category = &category
		}
	}
	if value, ok := sets["aliases"]; ok {
		params.GivenAliases = true
		params.Aliases = value.([]string)
	}
	if value, ok := sets["license"]; ok {
		params.GivenLicense = true
		if value != nil {
			license := value.(string)
			params.License = &license
		}
	}
	if value, ok := sets["isSensitive"]; ok {
		params.GivenIsSensitive = true
		isSensitive := value.(bool)
		params.IsSensitive = &isSensitive
	}
	if value, ok := sets["localOnly"]; ok {
		params.GivenLocalOnly = true
		localOnly := value.(bool)
		params.LocalOnly = &localOnly
	}
	if value, ok := sets["originalUrl"]; ok {
		params.GivenOriginalURL = true
		originalURL := value.(string)
		params.OriginalURL = &originalURL
	}
	if value, ok := sets["publicUrl"]; ok {
		params.GivenPublicURL = true
		publicURL := value.(string)
		params.PublicURL = &publicURL
	}
	if value, ok := sets["type"]; ok {
		params.GivenType = true
		if value != nil {
			kind := value.(string)
			params.Type = &kind
		}
	}
	if value, ok := sets["roleIdsThatCanBeUsedThisEmojiAsReaction"]; ok {
		params.GivenRoleIDs = true
		params.RoleIDs = value.([]string)
	}
	return params
}

// updateParamsWithoutExpectation reads the parameters of a write that checks
// no version into the parameters of the write of the upstream backend.
//
// The upstream backend names no moment of the read, so the write of that form
// is the one of the query without the check.
func updateParamsWithoutExpectation(guarded sqlc.EmojiUpdateIfUnchangedParams) sqlc.EmojiUpdateParams {
	return sqlc.EmojiUpdateParams{
		GivenName:        guarded.GivenName,
		Name:             guarded.Name,
		GivenCategory:    guarded.GivenCategory,
		Category:         guarded.Category,
		GivenAliases:     guarded.GivenAliases,
		Aliases:          guarded.Aliases,
		GivenLicense:     guarded.GivenLicense,
		License:          guarded.License,
		GivenIsSensitive: guarded.GivenIsSensitive,
		IsSensitive:      guarded.IsSensitive,
		GivenLocalOnly:   guarded.GivenLocalOnly,
		LocalOnly:        guarded.LocalOnly,
		GivenOriginalURL: guarded.GivenOriginalURL,
		OriginalURL:      guarded.OriginalURL,
		GivenPublicURL:   guarded.GivenPublicURL,
		PublicURL:        guarded.PublicURL,
		GivenType:        guarded.GivenType,
		Type:             guarded.Type,
		GivenRoleIDs:     guarded.GivenRoleIDs,
		RoleIDs:          guarded.RoleIDs,
		UpdatedAt:        guarded.UpdatedAt,
		ID:               guarded.ID,
	}
}

// Update changes a custom emoji.
//
// The rules are the ones of the upstream CustomEmojiService.update: only the
// properties that the caller names change, and the moment of the change is
// always written.
//
// The upstream backend sends the emoji to the clients again when its name
// changes, because the clients hold the custom emojis under their name.
func (s *Service) Update(ctx context.Context, id string, sets map[string]any) (*Detailed, error) {
	return s.update(ctx, id, sets, nil)
}

// UpdateIfUnchanged changes a custom emoji only when it still holds the moment
// the caller read it.
//
// It is the write of a caller that names the moment it read the emoji, and it
// returns ErrVersionConflict when another administrator changed the emoji in
// the meantime. The upstream backend has no such check; the port adds it so
// that two administrations do not overwrite each other without noticing.
func (s *Service) UpdateIfUnchanged(ctx context.Context, id string, sets map[string]any, expected time.Time) (*Detailed, error) {
	return s.update(ctx, id, sets, &expected)
}

func (s *Service) update(ctx context.Context, id string, sets map[string]any, expected *time.Time) (*Detailed, error) {
	before, err := s.FindLocalByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, ErrNoSuchEmoji
	}

	params := updateParamsOf(sets, id)

	if expected != nil {
		guarded := params
		guarded.ExpectedUpdatedAt = pgtype.Timestamptz{Time: *expected, Valid: true}
		changed, err := s.queries.EmojiUpdateIfUnchanged(ctx, guarded)
		if err != nil {
			return nil, fmt.Errorf("emoji: update the emoji: %w", asDuplicateName(err))
		}
		if changed == 0 {
			return nil, ErrVersionConflict
		}
	} else if err := s.queries.EmojiUpdate(ctx, updateParamsWithoutExpectation(params)); err != nil {
		return nil, fmt.Errorf("emoji: update the emoji: %w", asDuplicateName(err))
	}

	after, err := s.FindLocalByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if after == nil {
		return nil, nil
	}

	if before != nil && before.Name != after.Name {
		publishDeleted(s.PackDetailed(before))
		publishAdded(s.PackDetailed(after))
		return after, nil
	}

	publishUpdated(s.PackDetailed(after))

	return after, nil
}

// FindByID returns the custom emoji with the given identifier.
//
// It returns nil when there is no such emoji.
func (s *Service) FindByID(ctx context.Context, id string) (*Detailed, error) {
	row, err := s.queries.EmojiOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("emoji: look up the emoji: %w", err)
	}
	return detailedOf(row), nil
}

// FindLocalByID returns the custom emoji of this instance with the given
// identifier.
//
// It returns nil when the emoji does not exist or belongs to another instance.
func (s *Service) FindLocalByID(ctx context.Context, id string) (*Detailed, error) {
	emoji, err := s.FindByID(ctx, id)
	if err != nil || emoji == nil {
		return nil, err
	}
	if emoji.Host != nil {
		return nil, nil
	}
	return emoji, nil
}

// FindDetailedByName returns the custom emoji with the given name.
//
// It returns nil when there is no such emoji.
func (s *Service) FindDetailedByName(ctx context.Context, name string) (*Detailed, error) {
	row, err := s.queries.EmojiOfName(ctx, NormalizeName(TrimName(name)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("emoji: look up the emoji: %w", err)
	}
	return detailedOf(row), nil
}

// CheckDuplicate reports whether the instance holds an emoji with the given
// name.
//
// The rules are the ones of the upstream CustomEmojiService.checkDuplicate.
func (s *Service) CheckDuplicate(ctx context.Context, name string) (bool, error) {
	exists, err := s.queries.EmojiCheckDuplicate(ctx, NormalizeName(TrimName(name)))
	if err != nil {
		return false, fmt.Errorf("emoji: check the name of the emoji: %w", err)
	}
	return exists, nil
}

// Delete takes a custom emoji of this instance away.
func (s *Service) Delete(ctx context.Context, id string) error {
	emoji, err := s.FindLocalByID(ctx, id)
	if err != nil {
		return err
	}
	if emoji == nil {
		return ErrNoSuchEmoji
	}

	if err := s.queries.EmojiDelete(ctx, id); err != nil {
		return fmt.Errorf("emoji: delete the emoji: %w", err)
	}

	publishDeleted(s.PackDetailed(emoji))

	return nil
}

// DeleteBulk takes the custom emojis with the given identifiers away.
//
// The rules are the ones of the upstream CustomEmojiService.deleteBulk: the
// emojis that do not exist are left out.
func (s *Service) DeleteBulk(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	emojis, err := s.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}

	if err := s.queries.EmojiDeleteBulk(ctx, ids); err != nil {
		return fmt.Errorf("emoji: delete the emojis: %w", err)
	}

	if len(emojis) > 0 {
		publishDeleted(s.packDetailed(emojis)...)
	}

	return nil
}

// FindByIDs returns the custom emojis with the given identifiers.
func (s *Service) FindByIDs(ctx context.Context, ids []string) ([]*Detailed, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := s.queries.EmojiOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("emoji: read the emojis: %w", err)
	}

	out := make([]*Detailed, 0, len(rows))
	for _, row := range rows {
		out = append(out, detailedOf(row))
	}
	return out, nil
}

// AddAliasesBulk adds the given aliases to the emojis with the given
// identifiers.
//
// The rules are the ones of the upstream CustomEmojiService.addAliasesBulk: an
// alias that the emoji holds already is not added twice.
func (s *Service) AddAliasesBulk(ctx context.Context, ids, aliases []string) error {
	if len(ids) == 0 {
		return nil
	}

	if err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		rows, err := q.EmojiOfIDs(ctx, ids)
		if err != nil {
			return fmt.Errorf("emoji: read the emojis: %w", err)
		}
		for _, e := range rows {
			merged := append([]string(nil), e.Aliases...)
			seen := make(map[string]struct{}, len(merged)+len(aliases))
			for _, alias := range merged {
				seen[alias] = struct{}{}
			}
			for _, alias := range aliases {
				if _, ok := seen[alias]; !ok {
					seen[alias] = struct{}{}
					merged = append(merged, alias)
				}
			}
			if err := q.EmojiSetAliases(ctx, sqlc.EmojiSetAliasesParams{
				Aliases:   merged,
				UpdatedAt: sqlc.Now(),
				ID:        e.ID,
			}); err != nil {
				return fmt.Errorf("emoji: add the aliases: %w", err)
			}
		}
		return nil
	}); err != nil {
		return err
	}

	return s.publishUpdatedByID(ctx, ids)
}

// SetAliasesBulk sets the aliases of the emojis with the given identifiers.
//
// The rules are the ones of the upstream CustomEmojiService.setAliasesBulk.
func (s *Service) SetAliasesBulk(ctx context.Context, ids, aliases []string) error {
	if len(ids) == 0 {
		return nil
	}

	if err := s.queries.EmojiSetAliasesBulk(ctx, sqlc.EmojiSetAliasesBulkParams{
		Aliases:   aliases,
		UpdatedAt: sqlc.Now(),
		IDs:       ids,
	}); err != nil {
		return fmt.Errorf("emoji: set the aliases: %w", err)
	}
	return s.publishUpdatedByID(ctx, ids)
}

// RemoveAliasesBulk takes the given aliases away from the emojis with the
// given identifiers.
//
// The rules are the ones of the upstream CustomEmojiService.removeAliasesBulk.
func (s *Service) RemoveAliasesBulk(ctx context.Context, ids, aliases []string) error {
	if len(ids) == 0 {
		return nil
	}

	if err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		rows, err := q.EmojiOfIDs(ctx, ids)
		if err != nil {
			return fmt.Errorf("emoji: read the emojis: %w", err)
		}
		removed := make(map[string]struct{}, len(aliases))
		for _, alias := range aliases {
			removed[alias] = struct{}{}
		}
		for _, e := range rows {
			kept := []string{}
			for _, alias := range e.Aliases {
				if _, ok := removed[alias]; !ok {
					kept = append(kept, alias)
				}
			}
			if err := q.EmojiSetAliases(ctx, sqlc.EmojiSetAliasesParams{
				Aliases:   kept,
				UpdatedAt: sqlc.Now(),
				ID:        e.ID,
			}); err != nil {
				return fmt.Errorf("emoji: take the aliases away: %w", err)
			}
		}
		return nil
	}); err != nil {
		return err
	}

	return s.publishUpdatedByID(ctx, ids)
}

// SetCategoryBulk sets the category of the emojis with the given identifiers.
//
// The rules are the ones of the upstream CustomEmojiService.setCategoryBulk.
func (s *Service) SetCategoryBulk(ctx context.Context, ids []string, category *string) error {
	if len(ids) == 0 {
		return nil
	}

	if err := s.queries.EmojiSetCategoryBulk(ctx, sqlc.EmojiSetCategoryBulkParams{
		Category:  category,
		UpdatedAt: sqlc.Now(),
		IDs:       ids,
	}); err != nil {
		return fmt.Errorf("emoji: set the category: %w", err)
	}
	return s.publishUpdatedByID(ctx, ids)
}

// SetLicenseBulk sets the license of the emojis with the given identifiers.
//
// The rules are the ones of the upstream CustomEmojiService.setLicenseBulk.
func (s *Service) SetLicenseBulk(ctx context.Context, ids []string, license *string) error {
	if len(ids) == 0 {
		return nil
	}

	if err := s.queries.EmojiSetLicenseBulk(ctx, sqlc.EmojiSetLicenseBulkParams{
		License:   license,
		UpdatedAt: sqlc.Now(),
		IDs:       ids,
	}); err != nil {
		return fmt.Errorf("emoji: set the license: %w", err)
	}
	return s.publishUpdatedByID(ctx, ids)
}

// PackDetailed renders a custom emoji in the detailed form that the API
// returns.
//
// The rules are the ones of the upstream EmojiEntityService.packDetailed.
func (s *Service) PackDetailed(e *Detailed) map[string]any {
	if e == nil {
		return nil
	}

	// The upstream backend falls back to the original address of the emoji,
	// which keeps the old emojis working.
	url := e.OriginalURL
	if e.PublicURL != "" {
		url = e.PublicURL
	}

	out := map[string]any{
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
	return out
}

// PackEntity renders a custom emoji in the form of the row of the instance.
//
// The upstream backend writes the row of the emoji into the log of the
// moderators, so the form holds the columns of the row and not the columns
// of the answer of the API.
func (s *Service) PackEntity(e *Detailed) map[string]any {
	if e == nil {
		return nil
	}

	return map[string]any{
		"id":          e.ID,
		"updatedAt":   e.UpdatedAt.UTC().Format(time.RFC3339),
		"name":        e.Name,
		"host":        e.Host,
		"uri":         e.URI,
		"type":        e.Type,
		"aliases":     stringSlice(e.Aliases),
		"category":    e.Category,
		"publicUrl":   e.PublicURL,
		"originalUrl": e.OriginalURL,
		"license":     e.License,
		"isSensitive": e.IsSensitive,
		"localOnly":   e.LocalOnly,
		"roleIdsThatCanBeUsedThisEmojiAsReaction": stringSlice(e.RoleIDs),
	}
}

// matchesQuery reports whether the emoji matches the text of a query.
//
// The rules are the ones of the upstream admin/emoji/list endpoint: a query
// that names the emojis holds those emojis only, and every other query holds
// the emojis whose name, aliases or category hold the text.
func matchesQuery(e *Detailed, query string) bool {
	if names := emojiQueryPattern.FindAllString(query, -1); names != nil {
		for _, name := range names {
			if name == ":"+e.Name+":" {
				return true
			}
		}
		return false
	}

	if strings.Contains(e.Name, query) {
		return true
	}
	for _, alias := range e.Aliases {
		if strings.Contains(alias, query) {
			return true
		}
	}
	if e.Category != nil && strings.Contains(*e.Category, query) {
		return true
	}
	return false
}

// detailedOf renders a row of the emoji table in the detailed form of the
// administration.
func detailedOf(row sqlc.Emoji) *Detailed {
	return &Detailed{
		ID:          row.ID,
		UpdatedAt:   sqlc.Moment(row.UpdatedAt),
		Name:        row.Name,
		Aliases:     row.Aliases,
		Category:    row.Category,
		PublicURL:   row.PublicURL,
		OriginalURL: row.OriginalURL,
		Type:        row.Type,
		License:     row.License,
		IsSensitive: row.IsSensitive,
		LocalOnly:   row.LocalOnly,
		Host:        row.Host,
		URI:         row.URI,
		RoleIDs:     row.RoleIDs,
	}
}

// containsString reports whether the list holds the value.
func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
