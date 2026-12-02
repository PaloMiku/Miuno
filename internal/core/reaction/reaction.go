/*
 * SPDX-FileCopyrightText: misskey-go contributors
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
	"unicode"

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

// The reasons a reaction cannot be given or taken back.
//
// The names are the codes the upstream backend answers with.
var (
	// ErrNoSuchNote is returned when the note does not exist.
	ErrNoSuchNote = errors.New("NO_SUCH_NOTE")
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
	if existing != nil {
		if existing.Reaction == resolved {
			return ErrAlreadyReacted
		}
		// A different reaction replaces the old one.
		if err := s.remove(ctx, existing, n); err != nil {
			return err
		}
	}

	id := mid.AID(time.Now())

	// The rows of the reaction and the counts they move are one change of
	// the note: they are written in one transaction, the way the note and
	// its counters are. A replacement takes the reaction it had back in
	// the same transaction, so a note never holds a reaction its counts
	// do not speak of.
	//
	// A deployment that keeps the counts in the buffer of Redis holds no
	// seat for the buffer in the transaction of the database, so the
	// movements of the buffer are collected here and applied once the
	// rows have committed.
	movements := make([]countChange, 0, 2)
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if existing != nil {
			if err := q.NoteReactionDelete(ctx, existing.ID); err != nil {
				return fmt.Errorf("reaction: delete the reaction: %w", err)
			}
			if err := countMovement(ctx, q, n, existing.Reaction, existing.UserID, -1, &movements); err != nil {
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
		return countMovement(ctx, q, n, resolved, me.ID, 1, &movements)
	})
	if err != nil {
		return err
	}

	// The counts that ride the buffer of Redis are applied after the rows
	// have committed.
	applyBuffered(ctx, n, movements)

	// The watchers of the note hear of the reaction it had no more, the
	// way the taking back of a reaction tells them.
	if existing != nil {
		s.announceRemoval(ctx, existing, n)
	}

	// The charts of the instance count the reaction. The reaction is there
	// whatever happens here, so a failure of the chart is a notice in the log
	// rather than an answer to the caller, which would react a second time.
	if err := chart.ReactionAdded(ctx, s.pool, me, n); err != nil {
		slog.Default().Warn("a step after the reaction failed", "step", "count the reaction in the charts", "error", err)
	}

	s.publish(ctx, n, "reacted", map[string]any{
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
	if err := notification.NewService(s.pool, s.queries, s.cfg).Create(ctx, n.UserID, sqlc.Notification{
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
	s.deliver(ctx, func(d Deliverer) error {
		return d.DeliverLike(ctx, &sqlc.NoteReaction{ID: id, UserID: me.ID, NoteID: n.ID, Reaction: resolved}, n, me)
	}, n, me)

	return nil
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
	movements := make([]countChange, 0, 1)
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.NoteReactionDelete(ctx, existing.ID); err != nil {
			return fmt.Errorf("reaction: delete the reaction: %w", err)
		}
		return countMovement(ctx, q, n, existing.Reaction, existing.UserID, -1, &movements)
	})
	if err != nil {
		return err
	}

	// The counts that ride the buffer of Redis are applied after the rows
	// have committed.
	applyBuffered(ctx, n, movements)

	s.announceRemoval(ctx, existing, n)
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

// countMovement moves the counters of a note inside the transaction of
// the rows of the reaction. A deployment that keeps the counts in the
// buffer of Redis collects the movement instead, for the buffer holds no
// seat in the transaction of the database; the caller hands the
// movements it collected to applyBuffered once the rows have committed.
func countMovement(ctx context.Context, q *sqlc.Queries, n *sqlc.Note, reaction, userID string, delta int, movements *[]countChange) error {
	if reactionbuffering.Enabled() {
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

// applyBuffered hands the movements of the counters that ride the buffer
// of Redis to the buffer. The rows of the reaction have committed at this
// point, so a movement the buffer refuses is a notice in the log rather
// than an answer to the caller, which would react a second time.
func applyBuffered(ctx context.Context, n *sqlc.Note, movements []countChange) {
	for _, m := range movements {
		var err error
		if m.delta > 0 {
			err = reactionbuffering.Create(ctx, n.ID, m.userID, m.reaction, n.ReactionAndUserPairCache)
		} else {
			err = reactionbuffering.Delete(ctx, n.ID, m.userID, m.reaction)
		}
		if err != nil {
			slog.Default().Warn("a step after the reaction failed", "step", "count the reaction in the buffer", "error", err)
		}
	}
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
		name := match[1]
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
	return ":" + match[1] + "@.:"
}

// isEmoji reports whether the text holds an emoji.
//
// The upstream backend uses the regular expression of the emoji data of
// Misskey, which holds every emoji of the Unicode standard. This port looks
// at the code points of the text instead, which tells the emoji of a
// reaction from an ordinary text.
func isEmoji(text string) bool {
	for _, r := range text {
		if isEmojiRune(r) {
			return true
		}
	}
	return false
}

// isEmojiRune reports whether the code point belongs to an emoji.
func isEmojiRune(r rune) bool {
	switch {
	case r >= 0x1F300 && r <= 0x1FAFF:
		return true
	case r >= 0x1F000 && r <= 0x1F2FF:
		return true
	case r >= 0x2600 && r <= 0x27BF:
		return true
	case r >= 0x2B00 && r <= 0x2BFF:
		return true
	case r >= 0x1F1E6 && r <= 0x1F1FF:
		return true
	case r == 0x00A9 || r == 0x00AE:
		return true
	case r == 0x203C || r == 0x2049 || r == 0x2122 || r == 0x2139:
		return true
	case r == 0x2194 || r == 0x2195 || r == 0x21A9 || r == 0x21AA:
		return true
	case r == 0x231A || r == 0x231B || r == 0x2328:
		return true
	case r == 0x23CF || r == 0x23E9 || r == 0x23EA || r == 0x23EB || r == 0x23EC:
		return true
	case r == 0x25AA || r == 0x25AB || r == 0x25B6 || r == 0x25C0:
		return true
	case r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299:
		return true
	case r == 0xFE0F || r == 0x200D:
		return true
	case unicode.In(r, unicode.So):
		return true
	}
	return false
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
