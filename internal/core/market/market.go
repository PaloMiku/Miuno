/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package market keeps the resources of the market of the instance.
//
// The market is the market of the instance rather than one of a network: the
// plugins and the themes live on the instance that publishes them, and the
// operator of the instance decides through the roles of it who may publish
// and who may install. A resource carries the text of it rather than a
// package, because a plugin of the client is one script of AiScript and a
// theme is one declaration of JSON, and a package around either of them
// would be a box around a page.
package market

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The kinds of the resource of the market.
const (
	KindPlugin = "plugin"
	KindTheme  = "theme"
)

// The states of the resource.
//
// A resource that the instance lets a trusted developer publish lands in the
// market at once; one that the operator asks a look at waits in the state of
// the review until the operator moves it. The rules of who waits are the
// ones of the roles of the instance: the publisher that holds the policy of
// the trust publishes past the review.
const (
	StateReview    = "review"
	StatePublished = "published"
	StateArchived  = "archived"
)

// IsKind reports whether the name is a kind of the resource.
func IsKind(name string) bool {
	return name == KindPlugin || name == KindTheme
}

// IsState reports whether the name is a state of the resource.
func IsState(name string) bool {
	return name == StateReview || name == StatePublished || name == StateArchived
}

// Item is one resource of the market.
type Item struct {
	ID          string `json:"id"`
	UserID      string `json:"userId"`
	Kind        string `json:"kind"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
	State       string `json:"state"`
	Downloads   int    `json:"downloads"`
	SHA256      string `json:"sha256"`
	Size        int    `json:"size"`
	// CSS is the sheet of the styles of a theme, kept apart from the
	// colours of it so that an installer applies the colours, the sheet or
	// both of them as the account asks.
	CSS string `json:"css"`
	// LikeCount is the number of the accounts that like the resource.
	LikeCount int `json:"likeCount"`
	// FavoriteCount is the number of the accounts that keep the resource in
	// their favorites.
	FavoriteCount int `json:"favoriteCount"`
	// SourceURL is the address of the source of the resource: the repository
	// or the page that holds the text a reader copies.
	//
	// A plugin of the client runs with the account of an installer, so an
	// account that installs one wants to read what it runs. The market holds
	// the address rather than a claim that the text is the one of a
	// repository, because the market of the instance is not a forge.
	SourceURL string `json:"sourceUrl"`
	// CoverURL is the address of the picture that stands for the resource.
	CoverURL string `json:"coverUrl"`
	// Images are the addresses of the other pictures of the resource, which
	// the card of it shows beside the cover.
	Images []string `json:"images"`
	// Preview holds the colours of a theme, computed by the client that
	// published it.
	//
	// A theme is a declaration of the colours of the client, and the client
	// mixes and lightens the declared colours by functions of its own to
	// compile them. The market keeps the compiled colours rather than the
	// declaration, so that a card of the market draws the colours of a theme
	// without reading the text of every theme it lists.
	Preview map[string]string `json:"preview"`
}

// PublishOptions describes the publishing of a resource.
type PublishOptions struct {
	Kind        string
	Slug        string
	Name        string
	Description string
	Body        string
	// CSS is the sheet of the styles of a theme. It is empty for a plugin,
	// and for a theme that carries no sheet.
	CSS string
	// SourceURL is the address of the source of the resource, and CoverURL
	// is the address of the picture that stands for it. Both of them are
	// the addresses the browser reads, and empty means none.
	SourceURL string
	CoverURL  string
	// Images are the addresses of the other pictures of the resource.
	Images []string
	// Preview holds the colours of a theme, computed by the client that
	// publishes it. It is empty for a plugin.
	Preview map[string]string
	// Trusted reports whether the publisher publishes past the review. The
	// rule of it is the one of the roles of the instance, and the endpoint
	// reads it from the policies of the caller.
	Trusted bool
}

// Service keeps the resources of the market.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// ChecksumOf answers the digest of the text of a resource.
//
// The digest is the one the installer of the client checks the text against
// before it runs it, so that what the publisher wrote is what the installer
// reads.
func ChecksumOf(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// Publish lays a resource into the market.
//
// The slug is the name the account installs the resource under, and one slug
// carries one resource: a slug that is taken already refuses the publishing,
// because an installer that asks for a slug has to know what it gets.
func (s *Service) Publish(ctx context.Context, userID string, opts PublishOptions) (*Item, error) {
	now := sqlc.Now()
	id := mid.AID(now.Time)
	state := StateReview
	if opts.Trusted {
		state = StatePublished
	}

	sum := ChecksumOf(opts.Body)

	images := opts.Images
	if images == nil {
		images = []string{}
	}
	encodedImages, err := json.Marshal(images)
	if err != nil {
		return nil, fmt.Errorf("market: read the pictures of the resource: %w", err)
	}

	var preview []byte
	if len(opts.Preview) > 0 {
		preview, err = json.Marshal(opts.Preview)
		if err != nil {
			return nil, fmt.Errorf("market: read the colours of the resource: %w", err)
		}
	}

	if err := s.queries.MarketItemCreate(ctx, sqlc.MarketItemCreateParams{
		ID:          id,
		UserID:      userID,
		Kind:        opts.Kind,
		Slug:        opts.Slug,
		Name:        opts.Name,
		Description: &opts.Description,
		Now:         now,
		State:       state,
		SHA256:      sum,
		Size:        int32(len(opts.Body)),
		Body:        opts.Body,
		CSS:         &opts.CSS,
		SourceURL:   nullIfEmpty(opts.SourceURL),
		CoverURL:    nullIfEmpty(opts.CoverURL),
		Images:      encodedImages,
		Preview:     preview,
	}); err != nil {
		return nil, err
	}

	return s.FindByID(ctx, id)
}

// nullIfEmpty answers the text, and nothing when the text is empty.
//
// The columns of an address hold nothing rather than an empty text when the
// publisher named no address, so that a card of the market reads "no cover"
// the same way for a resource that was published before the column was there
// and one that was published after it.
func nullIfEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// FindByID answers the resource of the identifier, without the body of it.
func (s *Service) FindByID(ctx context.Context, id string) (*Item, error) {
	row, err := s.queries.MarketItemOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return itemOf(itemRow(row))
}

// The orders of the list of the market.
const (
	// SortNew lists the resources the newest one first, which is the order
	// of a market that the accounts have just found.
	SortNew = "new"
	// SortHot lists the resources the ones the accounts marked the most
	// first. The like counts once, the favorite counts more, because an
	// account that keeps a resource keeps it for longer than it likes it,
	// and the reading of the resource counts the least.
	SortHot = "hot"
	// SortDownloads lists the resources the ones that the accounts took the
	// text of the most first.
	SortDownloads = "downloads"
)

// IsSort reports whether the name is an order of the list of the market.
func IsSort(name string) bool {
	return name == SortNew || name == SortHot || name == SortDownloads
}

// ListOptions describes the reading of the market.
type ListOptions struct {
	// Kind narrows the list to the resources of one kind. An empty kind
	// lists every kind.
	Kind string
	// Query narrows the list to the resources whose name, slug or
	// description hold the text.
	Query string
	// Limit is the number of the resources the list holds.
	Limit int
	// Offset is the number of the resources the list skips.
	Offset int
	// Mine narrows the list to the resources of the account given. The
	// publisher of a resource reads the resources of its own in every state,
	// so the list of one's own leaves the state of the resources open unless
	// the caller names a state besides it.
	Mine string
	// State narrows the list to the resources of one state. An empty state
	// lists the published resources when the list is no list of one's own.
	// The endpoint that reads the list only honours a state for a moderator.
	State string
	// Sort is the order of the list. An empty order lists the newest
	// resources first.
	Sort string
	// Favorited narrows the list to the resources that the account of the
	// viewer keeps in its favorites. It reads the favorites of the viewer,
	// and it lists nothing when the caller names no viewer.
	Favorited bool
	// ViewerID is the account that reads the list, and the marks of it are
	// the marks the resources carry for that account.
	ViewerID string
}

// List answers the resources of the market, the newest one first.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]*Item, int, error) {
	// The list of the market answers the resources that are in the market.
	// The publisher of a resource reads the resources of its own in every
	// state the resources are in, and the moderator of the instance names
	// the state it reads; a visitor reads the published ones alone.
	var state *string
	switch {
	case opts.State != "":
		state = &opts.State
	case opts.Mine != "":
		state = nil
	default:
		published := StatePublished
		state = &published
	}

	var query *string
	if opts.Query != "" {
		pattern := "%" + opts.Query + "%"
		query = &pattern
	}

	var kind, mine, viewerID *string
	if opts.Kind != "" {
		kind = &opts.Kind
	}
	if opts.Mine != "" {
		mine = &opts.Mine
	}
	if opts.ViewerID != "" {
		viewerID = &opts.ViewerID
	}

	if opts.Favorited && opts.ViewerID == "" {
		return []*Item{}, 0, nil
	}

	limit := opts.Limit
	if limit <= 0 || limit > 100 {
		limit = 30
	}

	total, err := s.queries.MarketItemCount(ctx, sqlc.MarketItemCountParams{
		State:     state,
		Kind:      kind,
		Query:     query,
		Mine:      mine,
		Favorited: opts.Favorited,
		ViewerID:  viewerID,
	})
	if err != nil {
		return nil, 0, err
	}

	rows, err := s.queries.MarketItems(ctx, sqlc.MarketItemsParams{
		State:      state,
		Kind:       kind,
		Query:      query,
		Mine:       mine,
		Favorited:  opts.Favorited,
		ViewerID:   viewerID,
		Sort:       opts.Sort,
		ListLimit:  int64(limit),
		ListOffset: int64(opts.Offset),
	})
	if err != nil {
		return nil, 0, err
	}

	items := make([]*Item, 0, len(rows))
	for _, row := range rows {
		item, err := itemOf(itemRow(row))
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}

	return items, int(total), nil
}

// BodyOf answers the text of the resource and counts the download.
//
// The count is the one the market shows on the resource, and it counts the
// readings of the text rather than the views of the card, because the card
// is looked at and the text is taken away.
//
// The answer carries the sheet of the styles of a theme as well, because the
// colours of a theme and the sheet of it are two parts of one resource and the
// installer of the client applies them apart.
func (s *Service) BodyOf(ctx context.Context, id string) (string, string, string, error) {
	row, err := s.queries.MarketItemBody(ctx, sqlc.MarketItemBodyParams{
		ID:          id,
		ServedState: StatePublished,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", "", ErrNoSuchItem
		}
		return "", "", "", err
	}

	// The count of the downloads is a fact about the item and not a part of
	// the read: a count that cannot be written is a notice in the log
	// rather than an answer that sends a caller away who got what it asked
	// for.
	if err := s.queries.MarketItemCountDownload(ctx, id); err != nil {
		slog.Default().Warn("a step after the read failed", "step", "count the download of the item", "item", id, "error", err)
	}

	return row.Body, row.CSS, row.SHA256, nil
}

// BodyUnchecked answers the text of a resource in any state, and it counts
// no download.
//
// The moderation of the instance reads what the publisher wrote before the
// resource moves anywhere, so the reading of a resource that waits in the
// review is no taking away of it.
func (s *Service) BodyUnchecked(ctx context.Context, id string) (string, string, string, error) {
	row, err := s.queries.MarketItemBodyUnchecked(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", "", ErrNoSuchItem
		}
		return "", "", "", err
	}
	return row.Body, row.CSS, row.SHA256, nil
}

// SetState moves the resource between the states.
//
// The move is the one the operator of the instance makes: a resource out of
// the review into the market, or out of the market into the archive. The
// publisher moves nothing but the resources of its own, and the endpoints
// say who may.
func (s *Service) SetState(ctx context.Context, id, state string) error {
	if state != StateReview && state != StatePublished && state != StateArchived {
		return errorNoSuchState
	}
	return s.queries.MarketItemSetState(ctx, sqlc.MarketItemSetStateParams{
		State: state,
		ID:    id,
	})
}

// errorNoSuchState is the refusal of a state the market does not know.
var errorNoSuchState = errors.New("market: no such state")

// Delete throws the resource away.
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.queries.MarketItemDelete(ctx, id)
}
