/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package reaction implements the reactions of the notes.
//
// The upstream implementation lives in the ReactionService and in the
// NoteReactionEntityService (packages/backend/src/core). This port brings both
// over, minus the parts that only exist for federation.
package reaction

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/featured"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/reactionbuffering"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mfm"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// Fallback is the reaction a caller gets when it asks for one the instance
// does not allow.
//
// The value is the one of the upstream ReactionService.
const Fallback = "❤"

// PairCacheMax is the number of the pairs of the user and the reaction a
// note holds.
//
// The value is the one of the upstream const.ts.
const PairCacheMax = 16

// afterWriteTimeout bounds the best-effort steps that follow a written
// reaction.
const afterWriteTimeout = 30 * time.Second

// The reasons a reaction cannot be given or taken back.
//
// The names are the codes the upstream backend answers with.
var (
	// ErrAlreadyReacted is returned when the caller gave the same reaction
	// twice.
	ErrAlreadyReacted = errors.New("ALREADY_REACTED")
	// ErrYouHaveBeenBlocked is returned when the author of the note blocked
	// the caller.
	ErrYouHaveBeenBlocked = errors.New("YOU_HAVE_BEEN_BLOCKED")
	// ErrCannotReactToRenote is returned when the note is a pure renote.
	ErrCannotReactToRenote = errors.New("CANNOT_REACT_TO_RENOTE")
	// ErrNotReacted is returned when the caller did not react to the note.
	ErrNotReacted = errors.New("NOT_REACTED")
	// ErrNoteNotAccessible is returned when the caller may not see the note.
	//
	// The upstream backend does not map this error, so it answers with an
	// internal error. This port keeps the reason, so that the caller may be
	// told what went wrong.
	ErrNoteNotAccessible = errors.New("NOTE_NOT_ACCESSIBLE")
)

// legacies maps the old names of the reactions to the emoji the upstream
// backend uses now.
//
// The rules are the ones of the upstream ReactionService.
var legacies = map[string]string{
	"like":     "👍",
	"love":     "❤",
	"laugh":    "😆",
	"hmm":      "🤔",
	"surprise": "😮",
	"congrats": "🎉",
	"angry":    "💢",
	"confused": "😥",
	"rip":      "😇",
	"pudding":  "🍮",
	"star":     "⭐",
}

var (
	// customEmojiPattern matches a custom emoji.
	//
	// The upstream backend accepts the name of a custom emoji of the
	// instance with and without the host of the instance written as a dot,
	// and the port accepts the host of another instance behind it, because
	// the reaction of an account of that instance carries it
	// (decodeCustomEmojiRegexp).
	customEmojiPattern = regexp.MustCompile(`^:([\p{L}\p{N}\p{M}_+\-]+)(?:@([\w.\-]+))?:$`)

	// decodePattern matches a stored custom emoji reaction, with or without
	// the host of the instance.
	//
	// The name holds the same characters the names of the emojis of the
	// instance hold (emoji.ValidName); the host is the one of the upstream
	// decodeCustomEmojiRegexp, which holds the letters of the ASCII, the
	// digits, the underscore, the dot and the hyphen of a hostname.
	decodePattern = regexp.MustCompile(`^:([\p{L}\p{N}\p{M}_+\-]+)(?:@([\w.\-]+))?:$`)
)

// Service provides the operations of the reaction domain.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	users   *user.Service
	emojis  *emoji.Service

	// deliverer delivers the activities of the reactions to the instances
	// of the other networks.
	deliverer Deliverer

	// bufferingEnabled reports whether counter movements wait in the durable
	// outbox instead of updating the note row in the reaction transaction.
	bufferingEnabled func() bool
}

// NewService returns a Service that reads from the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	s := &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		users:   user.NewService(pool, queries, cfg),
		emojis:  emoji.NewService(pool, queries),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// WithDeliverer makes the service deliver its activities through the given
// deliverer.
//
// A nil deliverer is ignored, and the service delivers nothing.
func WithDeliverer(d Deliverer) ServiceOption {
	return func(s *Service) {
		if d != nil {
			s.deliverer = d
		}
	}
}

// WithReactionBufferingEnabled tells the service whether reaction counter
// movements wait in the durable outbox.
func WithReactionBufferingEnabled(enabled func() bool) ServiceOption {
	return func(s *Service) {
		s.bufferingEnabled = enabled
	}
}

func (s *Service) buffersReactions() bool {
	return s.bufferingEnabled != nil && s.bufferingEnabled()
}

// Create gives the reaction of a caller to a note.
//
// The rules are the ones of the upstream ReactionService.create.
func (s *Service) Create(ctx context.Context, me *sqlc.User, n *sqlc.Note, reaction string) error {
	if n.UserID != me.ID {
		blocked, err := s.blocked(ctx, n.UserID, me.ID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrYouHaveBeenBlocked
		}
	}

	visible, err := notequery.VisibleForMeByID(ctx, s.queries, n, me.ID)
	if err != nil {
		return err
	}
	if !visible {
		return ErrNoteNotAccessible
	}

	// A note that renotes another note without content of its own may not be
	// reacted to.
	if isRenote(n) && !isQuote(n) {
		return ErrCannotReactToRenote
	}

	resolved, custom, err := s.resolve(ctx, me, n, reaction)
	if err != nil {
		return err
	}

	existing, err := s.find(ctx, n.ID, me.ID)
	if err != nil {
		return err
	}
	if existing != nil && existing.Reaction == resolved {
		return ErrAlreadyReacted
	}

	id := mid.AID(time.Now())
	buffered := s.buffersReactions()

	// The rows of the reaction and the counts they move are one change of
	// the note: a replacement takes the reaction it had back and writes the
	// new one in the same transaction, and a buffered movement is persisted
	// in the outbox in that transaction as well.
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		movements := make([]countChange, 0, 2)
		if existing != nil {
			if err := q.NoteReactionDelete(ctx, existing.ID); err != nil {
				return fmt.Errorf("reaction: delete the reaction: %w", err)
			}
			if err := countMovement(ctx, q, n, existing.Reaction, existing.UserID, -1, buffered, &movements); err != nil {
				return err
			}
		}
		if err := q.NoteReactionCreate(ctx, sqlc.NoteReactionCreateParams{
			ID:       id,
			UserID:   me.ID,
			NoteID:   n.ID,
			Reaction: resolved,
		}); err != nil {
			// A reaction that another request of the instance wrote between the
			// reading of the row and this writing is the reaction that is there
			// already, and the caller hears it the way it hears the one it read.
			// The deliveries of the federation arrive again as a matter of
			// course, so the answer of the second one is not a failure of the
			// instance.
			if isDuplicateReaction(err) {
				return ErrAlreadyReacted
			}
			return fmt.Errorf("reaction: insert the reaction: %w", err)
		}
		if err := countMovement(ctx, q, n, resolved, me.ID, 1, buffered, &movements); err != nil {
			return err
		}
		if !buffered || len(movements) == 0 {
			return nil
		}
		return reactionbuffering.Enqueue(ctx, q, n.ID, movementsOf(movements))
	})
	if err != nil {
		return err
	}

	if buffered {
		reactionbuffering.Notify()
	}

	// Everything after the transaction is derived from the committed
	// reaction, and none of it may fail the call. It runs after the answer
	// so that a slow chart, notification or delivery does not hold the
	// caller.
	go s.afterCreate(ctx, existing, n, me, resolved, custom, id)

	return nil
}

// afterCreate runs the best-effort steps that follow a committed reaction.
func (s *Service) afterCreate(ctx context.Context, existing *sqlc.NoteReaction, n *sqlc.Note, me *sqlc.User, resolved string, custom *emoji.Emoji, id string) {
	background, cancel := context.WithTimeout(context.WithoutCancel(ctx), afterWriteTimeout)
	defer cancel()

	// The watchers of the note hear of the reaction it had no more, the
	// way the taking back of a reaction tells them.
	if existing != nil {
		s.announceRemoval(background, existing, n)
	}

	// The charts of the instance count the reaction. The reaction is there
	// whatever happens here, so a failure of the chart is a notice in the log
	// rather than an answer to the caller, which would react a second time.
	if err := chart.ReactionAdded(background, s.pool, me, n); err != nil {
		slog.Default().Warn("a step after the reaction failed", "step", "count the reaction in the charts", "error", err)
	}

	s.publish(background, n, "reacted", map[string]any{
		"reaction": Decode(resolved),
		"emoji":    emojiOf(custom),
		"userId":   me.ID,
	})

	// The note may join the rankings of the instance.
	//
	// The upstream backend does this for a note of another account only.
	if n.UserID != me.ID {
		featured.NewService(s.pool, s.queries, s.cfg).Highlight(n, 1)
	}

	// The author of the note is told of the reaction. The reaction is
	// there whatever the telling makes of itself, so a failure of the
	// telling is a notice in the log rather than an answer to the caller,
	// which would react a second time.
	if err := notification.NewService(s.pool, s.queries, s.cfg).Create(background, n.UserID, sqlc.Notification{
		Type:       "reaction",
		NotifierID: me.ID,
		NoteID:     n.ID,
		Reaction:   resolved,
	}); err != nil {
		slog.Default().Warn("a step after the reaction failed", "step", "tell the author of the note", "error", err)
	}

	// The instances of the other networks are told of the reaction of an
	// account of the instance.
	//
	// Source: packages/backend/src/core/ReactionService.ts:267
	s.deliver(background, func(d Deliverer) error {
		return d.DeliverLike(background, &sqlc.NoteReaction{ID: id, UserID: me.ID, NoteID: n.ID, Reaction: resolved}, n, me)
	}, n, me)
}

// publish announces a change of a note.
//
// The upstream backend publishes the change on the channel of the note, which
// the connections that watch the note listen to.
func (s *Service) publish(_ context.Context, n *sqlc.Note, kind string, body map[string]any) {
	stream.Default.Publish(stream.Event{
		Type: "noteStream",
		Body: stream.NoteStreamEvent{
			ID:             n.ID,
			UserID:         n.UserID,
			Visibility:     string(n.Visibility),
			VisibleUserIDs: n.VisibleUserIDs,
			Type:           kind,
			Body:           body,
		},
	})
}

// Delete takes the reaction of a caller back from a note.
//
// The rules are the ones of the upstream ReactionService.delete.
func (s *Service) Delete(ctx context.Context, me *sqlc.User, n *sqlc.Note) error {
	existing, err := s.find(ctx, n.ID, me.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrNotReacted
	}

	return s.remove(ctx, existing, n)
}

// remove deletes a reaction and takes its count back.
func (s *Service) remove(ctx context.Context, existing *sqlc.NoteReaction, n *sqlc.Note) error {
	buffered := s.buffersReactions()
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		movements := make([]countChange, 0, 1)
		if err := q.NoteReactionDelete(ctx, existing.ID); err != nil {
			return fmt.Errorf("reaction: delete the reaction: %w", err)
		}
		if err := countMovement(ctx, q, n, existing.Reaction, existing.UserID, -1, buffered, &movements); err != nil {
			return err
		}
		if !buffered || len(movements) == 0 {
			return nil
		}
		return reactionbuffering.Enqueue(ctx, q, n.ID, movementsOf(movements))
	})
	if err != nil {
		return err
	}

	if buffered {
		reactionbuffering.Notify()
	}

	background, cancel := context.WithTimeout(context.WithoutCancel(ctx), afterWriteTimeout)
	go func() {
		defer cancel()
		s.announceRemoval(background, existing, n)
	}()
	return nil
}

// announceRemoval tells the watchers of the note and the instances of the
// other networks that the reaction is gone.
//
// The upstream backend reads the account that reacts out of the row of
// the reaction, so the delivery follows that account and not the caller.
// The reaction is taken back whatever the delivery makes of itself, so a
// failure of the read of the account is a notice in the log rather than
// an answer to the caller, which would take the reaction back a second
// time.
//
// Source: packages/backend/src/core/ReactionService.ts:328
func (s *Service) announceRemoval(ctx context.Context, existing *sqlc.NoteReaction, n *sqlc.Note) {
	s.publish(ctx, n, "unreacted", map[string]any{
		"reaction": ConvertLegacy(existing.Reaction),
		"userId":   existing.UserID,
	})

	author, err := s.users.FindByID(ctx, existing.UserID)
	if err != nil {
		slog.Default().Warn("a step after the reaction failed", "step", "read the account that reacted", "error", err)
		return
	}
	s.deliver(ctx, func(d Deliverer) error {
		return d.DeliverUndoLike(ctx, existing, n, author)
	}, n, author)
}

// countChange is one movement of the counters of a note that a change of
// a reaction makes.
type countChange struct {
	reaction string
	userID   string
	delta    int
}

// countMovement moves the counters of a note inside the transaction of the
// rows of the reaction, or collects the movement for the durable outbox when
// the buffering path is on.
func countMovement(ctx context.Context, q *sqlc.Queries, n *sqlc.Note, reaction, userID string, delta int, buffered bool, movements *[]countChange) error {
	if buffered {
		*movements = append(*movements, countChange{reaction: reaction, userID: userID, delta: delta})
		return nil
	}

	if err := q.NoteReactionCount(ctx, sqlc.NoteReactionCountParams{
		ID:      n.ID,
		Column2: reaction,
		Column3: int32(delta),
		Column4: PairCacheMax,
		Column5: userID + "/" + reaction,
	}); err != nil {
		return fmt.Errorf("reaction: count the reaction: %w", err)
	}
	return nil
}

func movementsOf(changes []countChange) []reactionbuffering.Movement {
	out := make([]reactionbuffering.Movement, 0, len(changes))
	for _, change := range changes {
		out = append(out, reactionbuffering.Movement{
			UserID:   change.userID,
			Reaction: change.reaction,
			Delta:    change.delta,
		})
	}
	return out
}

// find returns the reaction of a caller for a note.
//
// It returns nil when the caller did not react to the note.
func (s *Service) find(ctx context.Context, noteID, userID string) (*sqlc.NoteReaction, error) {
	reaction, err := s.queries.NoteReactionOf(ctx, sqlc.NoteReactionOfParams{
		NoteID: noteID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reaction: read the reaction: %w", err)
	}
	return &reaction, nil
}

// List returns the reactions of a note.
//
// The rules are the ones of the upstream notes/reactions endpoint.
func (s *Service) List(ctx context.Context, n *sqlc.Note, opts ListOptions) ([]*sqlc.NoteReaction, error) {
	var filter *string
	if opts.Type != "" {
		value := reactionFilterOf(opts.Type)
		filter = &value
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	muted := emoji.MuteSet{}
	if opts.Me != nil {
		var err error
		muted, err = s.users.HardMutedEmojis(ctx, opts.Me.ID)
		if err != nil {
			return nil, err
		}
	}

	rows, err := s.queries.NoteReactionListOfNote(ctx, sqlc.NoteReactionListOfNoteParams{
		NoteID:   n.ID,
		Reaction: filter,
		SinceID:  opts.SinceID,
		UntilID:  opts.UntilID,
		Limit:    int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("reaction: read the reactions: %w", err)
	}

	out := make([]*sqlc.NoteReaction, 0, len(rows))
	for i := range rows {
		if muted.Muted(rows[i].Reaction) {
			continue
		}
		out = append(out, &rows[i])
	}
	return out, nil
}

// reactionFilterOf returns the value of the reaction column that a request for
// the reactions of one kind names.
//
// The rules are the ones of the upstream notes/reactions endpoint: the
// upstream backend stores a local custom emoji reaction without the host of
// the instance, while a client may ask for it with the host written as a dot,
// so only that suffix is rewritten. Every other kind of reaction - a Unicode
// emoji or the custom emoji of another instance - is named as it is stored.
func reactionFilterOf(typ string) string {
	if strings.HasSuffix(typ, "@.:") {
		return strings.TrimSuffix(typ, "@.:") + ":"
	}
	return typ
}

// ListOptions describes a request for the reactions of a note.
type ListOptions struct {
	// Me is the caller, whose hard-muted emojis are left out.
	Me *sqlc.User
	// Limit is the number of the reactions the list holds.
	Limit int
	// Type keeps only the reactions of one kind.
	Type string
	// SinceID is the identifier of the newest reaction of the list.
	SinceID *string
	// UntilID is the identifier of the oldest reaction of the list.
	UntilID *string
}

// resolve decides the reaction that is written down.
//
// The rules are the ones of the upstream ReactionService.create: a note that
// only accepts the heart takes no other reaction, and a note that holds the
// heart for the accounts of the other instances alone takes no other reaction
// from one of them.
func (s *Service) resolve(ctx context.Context, me *sqlc.User, n *sqlc.Note, reaction string) (string, *emoji.Emoji, error) {
	// A remote account may only give the heart when the note holds the heart
	// for the accounts of the other instances alone.
	remote := !me.IsLocal()
	if n.ReactionAcceptance != nil {
		switch *n.ReactionAcceptance {
		case "likeOnly":
			return Fallback, nil, nil
		case "likeOnlyForRemote", "nonSensitiveOnlyForLocalLikeOnlyForRemote":
			if remote {
				return Fallback, nil, nil
			}
		}
	}

	if reaction == "" {
		return Fallback, nil, nil
	}

	// A custom emoji, either of the instance or of the instance the account
	// that reacts lives on.
	//
	// The upstream backend looks the emoji of the account of the other
	// instance up by the host of that account, and it writes the host into
	// the name of the reaction, so that the client of the instance tells
	// the emoji of the instance from the emoji of another one.
	if match := customEmojiPattern.FindStringSubmatch(reaction); match != nil {
		name := emoji.NormalizeName(match[1])
		reacterHost := ""
		if me.Host != nil {
			reacterHost = *me.Host
		}

		var found *emoji.Emoji
		if reacterHost == "" {
			local, err := s.emojis.FindByName(ctx, name)
			if err != nil {
				return "", nil, err
			}
			found = local
		} else {
			remoteEmoji, err := s.emojis.FindByHostAndName(ctx, reacterHost, name)
			if err != nil {
				return "", nil, err
			}
			found = remoteEmoji
		}
		if found == nil {
			return Fallback, nil, nil
		}

		// An emoji that stays on this instance may only react where the
		// client allows it: the author of the note and, when the note is a
		// renote, the author of the renote belong to the instance of the
		// account that reacts.
		if found.LocalOnly && !canUseLocalOnlyEmoji(me, n) {
			return Fallback, nil, nil
		}

		// The emoji may be reserved for the roles of the instance.
		if len(found.RoleIDs) > 0 {
			roles, err := s.users.Roles(ctx, me.ID)
			if err != nil {
				return "", nil, err
			}
			allowed := false
			for _, role := range roles {
				for _, id := range found.RoleIDs {
					if role.ID == id {
						allowed = true
					}
				}
			}
			if !allowed {
				return Fallback, nil, nil
			}
		}

		// A sensitive emoji is not a reaction of a note that only accepts
		// the reactions that are not sensitive.
		if found.IsSensitive && n.ReactionAcceptance != nil {
			switch *n.ReactionAcceptance {
			case "nonSensitiveOnly", "nonSensitiveOnlyForLocalLikeOnlyForRemote":
				return Fallback, nil, nil
			}
		}

		// The emoji of an instance whose media are silenced is not a
		// reaction of an account of that instance.
		if remote && s.mediaSilenced(ctx, reacterHost) {
			return Fallback, nil, nil
		}

		// The host of the instance is written into the name of the reaction
		// when the account that reacts lives on another one, the way the
		// upstream backend stores it.
		if reacterHost != "" {
			return ":" + name + "@" + reacterHost + ":", found, nil
		}
		return ":" + name + ":", found, nil
	}

	return Normalize(reaction), nil, nil
}

// canUseLocalOnlyEmoji reports whether the account may react with an emoji
// that stays on this instance.
//
// The rule is the one of the client: the author of the note has to live on the
// instance of the account, and a renote whose author lives elsewhere does not
// accept the emoji either.
func canUseLocalOnlyEmoji(me *sqlc.User, n *sqlc.Note) bool {
	meHost := ""
	if me.Host != nil {
		meHost = *me.Host
	}
	noteHost := ""
	if n.UserHost != nil {
		noteHost = *n.UserHost
	}
	if noteHost != meHost {
		return false
	}
	if n.RenoteID != nil {
		renoteHost := ""
		if n.RenoteUserHost != nil {
			renoteHost = *n.RenoteUserHost
		}
		if renoteHost != "" && renoteHost != meHost {
			return false
		}
	}
	return true
}

// mediaSilenced reports whether the media of an instance are silenced.
//
// The rule is the one of the upstream UtilityService.isMediaSilencedHost,
// which holds the name of the host against the list of the settings of the
// instance.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *Service) mediaSilenced(ctx context.Context, host string) bool {
	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return false
	}
	for _, silenced := range settings.MediaSilencedHosts {
		if strings.EqualFold(host, silenced) {
			return true
		}
	}
	return false
}

// emojiOf renders the picture of the custom emoji of a reaction.
//
// The upstream backend sends the picture of the emoji with the reaction, so
// that a client that watches the note may show it without asking the
// instance for it. A reaction that is not a custom emoji has no picture.
func emojiOf(e *emoji.Emoji) map[string]any {
	if e == nil {
		return nil
	}

	url := e.OriginalURL
	if e.PublicURL != nil {
		url = *e.PublicURL
	}

	// The name of the emoji of this instance carries the host of this
	// instance, the way the upstream backend writes it.
	name := e.Name + "@."
	if e.Host != nil {
		name = e.Name + "@" + *e.Host
	}

	return map[string]any{
		"name": name,
		"url":  url,
	}
}

// Normalize renders a reaction the way the upstream backend stores it.
//
// The rules are the ones of the upstream ReactionService.normalize.
func Normalize(reaction string) string {
	if reaction == "" {
		return Fallback
	}

	// The old names of the reactions.
	if replacement, ok := legacies[reaction]; ok {
		return replacement
	}

	if !isEmoji(reaction) {
		return Fallback
	}

	// The variant selector is taken off, unless the emoji holds a joiner,
	// because such an emoji needs it.
	if !strings.ContainsRune(reaction, '‍') {
		reaction = strings.ReplaceAll(reaction, "️", "")
	}
	return reaction
}

// ConvertLegacy renders a stored reaction the way the upstream backend
// publishes it.
//
// The rules are the ones of the upstream ReactionService.convertLegacyReaction:
// the host of a local custom emoji is written into the name first, and the
// legacy names are mapped afterwards.
func ConvertLegacy(reaction string) string {
	reaction = Decode(reaction)
	if replacement, ok := legacies[reaction]; ok {
		return replacement
	}
	return reaction
}

// Decode renders a stored custom emoji reaction with the host of the instance
// written as a dot.
//
// The rules are the ones of the upstream ReactionService.decodeReaction: the
// row of a reaction holds a local custom emoji without the host of the
// instance, while a client tells a local emoji from the emoji of another
// instance by that host (`:name@.:`), so the name is read back with it. A
// reaction that is not a custom emoji, and one that already names a host, is
// read as it is.
func Decode(reaction string) string {
	match := decodePattern.FindStringSubmatch(reaction)
	if match == nil {
		return reaction
	}
	if match[2] != "" {
		return reaction
	}
	return ":" + emoji.NormalizeName(match[1]) + "@.:"
}

// isEmoji reports whether the text is one emoji of the Unicode standard.
//
// The reader of the markup of the notes holds the expression of the emoji of
// the upstream data, and a reaction has to be one complete emoji sequence
// rather than ordinary text that holds an emoji somewhere.
func isEmoji(text string) bool {
	return mfm.IsUnicodeEmoji(text)
}

// isRenote reports whether the note renotes another note.
//
// The rule is the one of the upstream isRenote.
func isRenote(n *sqlc.Note) bool {
	return n.RenoteID != nil
}

// isQuote reports whether the note holds content of its own.
//
// The rule is the one of the upstream isQuote.
func isQuote(n *sqlc.Note) bool {
	return n.Text != nil || n.CW != nil || n.ReplyID != nil || n.HasPoll || len(n.FileIDs) > 0
}

// blocked reports whether the first user blocked the second one.
func (s *Service) blocked(ctx context.Context, blockerID, blockeeID string) (bool, error) {
	blocked, err := s.queries.NoteReactionBlocked(ctx, sqlc.NoteReactionBlockedParams{
		BlockerID: blockerID,
		BlockeeID: blockeeID,
	})
	if err != nil {
		return false, fmt.Errorf("reaction: read the blockings: %w", err)
	}
	return blocked, nil
}

// VisibleForMe reports whether the caller may see the note.
//
// The rules are the ones of the upstream NoteEntityService.isVisibleForMe,
// kept in the notequery package so that every caller of a note agrees on them.
func (s *Service) VisibleForMe(ctx context.Context, n *sqlc.Note, me *sqlc.User) (bool, error) {
	meID := ""
	if me != nil {
		meID = me.ID
	}
	return notequery.VisibleForMeByID(ctx, s.queries, n, meID)
}

// isDuplicateReaction reports whether the database refused the reaction
// because the account reacts to the note already.
//
// The two requests of the instance that read the row of the reaction at the
// same time both find nothing, and both write it: the second writing is
// refused by the unique constraint of the row, which is the shape of the
// refusal that the caller reads as the reaction that is there already.
func isDuplicateReaction(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
