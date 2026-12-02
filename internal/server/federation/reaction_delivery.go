/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DeliverLike tells the instances of the other networks that an account of
// the instance reacted to a note.
//
// The rules are the ones of the upstream ReactionService.create: the liking
// is carried in the name of the account that reacts, it goes to the account
// that wrote the note when that account lives on another instance, and to the
// followers of the account that reacts when the note is public, for the home
// of the account, or for its followers alone. A note that is only for the
// accounts it names goes to those of them that live on other instances.
//
// Source: packages/backend/src/core/ReactionService.ts:267
func (s *Service) DeliverLike(ctx context.Context, reaction *sqlc.NoteReaction, note *sqlc.Note, me *sqlc.User) error {
	deliverer := s.deliverer
	if deliverer == nil || deliverer.Renderer == nil {
		return nil
	}

	like := deliverer.Renderer.RenderLike(reaction.ID, reaction.UserID, reaction.NoteID, noteURIFromModel(note), reaction.Reaction)
	s.attachEmojiTag(ctx, like, reaction.Reaction)

	return s.deliverReaction(ctx, deliverer.Renderer.AddContext(like), reaction, note, me, true)
}

// DeliverUndoLike tells the instances of the other networks that an account
// of the instance took its reaction back.
//
// The rules are the ones of the upstream ReactionService.delete: the taking
// back is carried in the name of the account that reacts, and it goes to the
// account that wrote the note and to the followers of the account that
// reacts, whatever the visibility of the note is.
//
// Source: packages/backend/src/core/ReactionService.ts:328
func (s *Service) DeliverUndoLike(ctx context.Context, reaction *sqlc.NoteReaction, note *sqlc.Note, me *sqlc.User) error {
	deliverer := s.deliverer
	if deliverer == nil || deliverer.Renderer == nil {
		return nil
	}

	like := deliverer.Renderer.RenderLike(reaction.ID, reaction.UserID, reaction.NoteID, noteURIFromModel(note), reaction.Reaction)
	s.attachEmojiTag(ctx, like, reaction.Reaction)
	undo := deliverer.Renderer.RenderUndo(like, reaction.UserID)

	return s.deliverReaction(ctx, deliverer.Renderer.AddContext(undo), reaction, note, me, false)
}

// deliverReaction works out the inboxes of a reaction and puts the deliveries
// into the queue of the delivery.
//
// The upstream backend collects the inboxes with the manager of the delivery
// from the recipes of it, and the port asks the deliverer of the instance for
// the same work.
func (s *Service) deliverReaction(ctx context.Context, document activitypub.IObject, reaction *sqlc.NoteReaction, note *sqlc.Note, me *sqlc.User, toFollowers bool) error {
	deliverer := s.deliverer
	if deliverer == nil || deliverer.Manager == nil {
		return nil
	}

	// The account that wrote the note hears of the reaction when it lives on
	// another instance.
	if note.UserHost != nil {
		author, err := s.userByID(ctx, note.UserID)
		if err != nil {
			return err
		}
		if author != nil && author.IsRemote() {
			if err := deliverer.DeliverToUser(ctx, reaction.UserID, document, remoteAccountOf(author)); err != nil {
				return fmt.Errorf("federation: deliver the reaction to the author of the note: %w", err)
			}
		}
	}

	// The followers of the account that reacts hear of the reaction when the
	// note is public, for the home of the account, or for its followers
	// alone. The taking back of a reaction is told to the followers whatever
	// the visibility of the note is.
	if toFollowers {
		switch note.Visibility {
		case "public", "home", "followers":
			if err := deliverer.DeliverToFollowers(ctx, reaction.UserID, document); err != nil {
				return fmt.Errorf("federation: deliver the reaction to the followers: %w", err)
			}
		case "specified":
			targets, err := s.remoteVisibleUsersOf(ctx, note)
			if err != nil {
				return err
			}
			if err := deliverer.DeliverToUsers(ctx, reaction.UserID, document, targets); err != nil {
				return fmt.Errorf("federation: deliver the reaction to the accounts the note names: %w", err)
			}
		}
	} else {
		if err := deliverer.DeliverToFollowers(ctx, reaction.UserID, document); err != nil {
			return fmt.Errorf("federation: deliver the taking back of the reaction to the followers: %w", err)
		}
	}

	return nil
}

// userByID returns the account with the given identifier, and nothing when
// the instance holds no such account.
//
// Source: packages/backend/src/core/ReactionService.ts
func (s *Service) userByID(ctx context.Context, id string) (*sqlc.User, error) {
	user, err := s.queries().UserOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the account: %w", err)
	}
	return &user, nil
}

// remoteVisibleUsersOf returns the accounts of the other instances that a
// note that is only for the accounts it names is for.
//
// The upstream backend reads the accounts out of the identifiers the note
// names, and it keeps the accounts of the instance out of the delivery,
// which reaches the accounts of the other instances only.
//
// Source: packages/backend/src/core/ReactionService.ts:279
func (s *Service) remoteVisibleUsersOf(ctx context.Context, note *sqlc.Note) ([]*activitypub.RemoteAccount, error) {
	if len(note.VisibleUserIDs) == 0 {
		return nil, nil
	}

	rows, err := s.queries().FederationRemoteUsersOfIDs(ctx, note.VisibleUserIDs)
	if err != nil {
		return nil, fmt.Errorf("federation: read the accounts the note names: %w", err)
	}

	out := make([]*activitypub.RemoteAccount, 0, len(rows))
	for i := range rows {
		out = append(out, remoteAccountOf(&rows[i]))
	}
	return out, nil
}

// emojiOfLocal returns the custom emoji of the instance with the given name,
// and nothing when the instance holds no emoji with that name.
//
// The upstream backend reads the emojis of the reactions out of the cache of
// the custom emojis of the instance (localEmojisCache), and the port reads
// them out of the table of them.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts:310
func (s *Service) emojiOfLocal(ctx context.Context, name string) (*sqlc.Emoji, error) {
	emoji, err := s.queries().EmojiOfLocalName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: read the emoji: %w", err)
	}
	return &emoji, nil
}

// attachEmojiTag puts the document of the custom emoji of a reaction into the
// activity of the liking of a note.
//
// The upstream backend writes the emoji into the field `tag` of the activity
// when the reaction names a custom emoji of the instance that is not kept on
// the instance, so that the instance of the account that wrote the note shows
// the picture of it.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts:310
func (s *Service) attachEmojiTag(ctx context.Context, like activitypub.IObject, reaction string) {
	if !strings.HasPrefix(reaction, ":") {
		return
	}

	name := strings.ReplaceAll(reaction, ":", "")
	emoji, err := s.emojiOfLocal(ctx, name)
	if err != nil || emoji == nil || emoji.LocalOnly {
		return
	}

	tags, _ := like["tag"].([]any)
	shape := emojiOf(emoji)
	like["tag"] = append(tags, s.renderer.RenderEmoji(&shape))
}

// noteURIFromModel returns the address of a note of the instance.
//
// The upstream backend names the object of the liking by the address of the
// note of another instance when the note holds one, and by the address of the
// note of the instance otherwise.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts:310
func noteURIFromModel(note *sqlc.Note) string {
	if note.URI != nil && *note.URI != "" {
		return *note.URI
	}
	return ""
}
