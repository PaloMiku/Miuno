/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Follows tells whether a user follows another one.
//
// The upstream backend reads the followings from a cache, which the connection
// of the stream keeps up to date. The port hands the followings of the
// connection to the filter, so that the stream does not read the table of the
// followings for every note.
type Follows func(userID string) bool

// WithMyRenoteReaction adds the reaction of the caller to the note that a
// pure renote renotes.
//
// The rules are the ones of the upstream NoteEntityService.
func (s *Service) WithMyRenoteReaction(ctx context.Context, packed map[string]any, me *sqlc.User) (map[string]any, error) {
	if me == nil {
		return packed, nil
	}
	if !isRenotePacked(packed) || isQuotePacked(packed) {
		return packed, nil
	}

	renote, ok := packed["renote"].(map[string]any)
	if !ok || renote == nil {
		return packed, nil
	}
	if reactions, ok := renote["reactions"].(map[string]int); ok && len(reactions) == 0 {
		return packed, nil
	}

	reaction, err := s.populateMyReaction(ctx, renote, me.ID)
	if err != nil {
		return nil, err
	}

	// The upstream backend always writes the field, and leaves it undefined
	// when the caller gave no reaction. An undefined field is left out of the
	// JSON, so the field is only written when the caller gave a reaction.
	out, _ := deepClone(packed).(map[string]any)
	outRenote, _ := deepClone(renote).(map[string]any)
	if reaction != "" {
		outRenote["myReaction"] = reaction
	}
	out["renote"] = outRenote

	return out, nil
}

// populateMyReaction returns the reaction a user gave to a note.
//
// The rules are the ones of the upstream NoteEntityService.
func (s *Service) populateMyReaction(ctx context.Context, packed map[string]any, userID string) (string, error) {
	reactions, _ := packed["reactions"].(map[string]int)
	count := 0
	for _, value := range reactions {
		count += value
	}
	if count == 0 {
		return "", nil
	}

	// The cache of the pairs of the user and the reaction holds the reactions
	// of the note, as long as it is not shorter than the number of the
	// reactions.
	if pairs, ok := packed["reactionAndUserPairCache"].([]string); ok && count <= len(pairs) {
		for _, pair := range pairs {
			if !strings.HasPrefix(pair, userID) {
				continue
			}
			parts := strings.SplitN(pair, "/", 2)
			if len(parts) != 2 {
				continue
			}
			return convertLegacyReaction(parts[1]), nil
		}
		return "", nil
	}

	// The upstream backend does not read the reaction of a note that is
	// younger than two seconds, because the reaction cannot have arrived
	// yet.
	id, _ := packed["id"].(string)
	createdAt, err := mid.ParseAID(id)
	if err == nil && createdAt.Add(2*time.Second).After(time.Now()) {
		return "", nil
	}

	reaction, err := s.queries.NoteReactionOf(ctx, sqlc.NoteReactionOfParams{
		NoteID: id,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("note: read the reaction: %w", err)
	}
	return convertLegacyReaction(reaction.Reaction), nil
}

// StreamFilter hides the content of the notes the caller may not see.
//
// It returns the note to send, and whether the note may be sent at all. The
// rules are the ones of the upstream NoteStreamingHidingService.
func (s *Service) StreamFilter(ctx context.Context, packed map[string]any, meID string, follows Follows) (map[string]any, bool, error) {
	if meID == "" {
		instance, err := meta.Load(ctx, s.pool)
		if err != nil {
			return nil, false, err
		}
		mayRead, err := visitorMayReadPackedNote(instance.UGCVisibilityForVisitor, packed)
		if err != nil {
			return nil, false, err
		}
		if !mayRead {
			return nil, false, nil
		}
	}

	chain := renoteChain(packed)

	shouldHide := make([]bool, len(chain))
	shouldHideReply := make([]bool, len(chain))

	anyHidden := false
	anyReplyHidden := false

	for i, n := range chain {
		hidden, err := s.shouldHidePackedNote(ctx, n, meID, follows)
		if err != nil {
			return nil, false, err
		}
		shouldHide[i] = hidden
		if hidden {
			anyHidden = true
		}

		reply, ok := n["reply"].(map[string]any)
		if !ok || reply == nil {
			continue
		}
		hidden, err = s.shouldHidePackedNote(ctx, reply, meID, follows)
		if err != nil {
			return nil, false, err
		}
		shouldHideReply[i] = hidden
		if hidden {
			anyReplyHidden = true
		}
	}

	if !anyHidden && !anyReplyHidden {
		// Nothing has to be hidden, so the note is sent as it is.
		return packed, true, nil
	}

	// A note that renotes another note without content of its own is not sent
	// at all when the note it renotes has to be hidden.
	if anyHidden {
		for _, n := range chain {
			if isRenotePacked(n) && !isQuotePacked(n) {
				return nil, false, nil
			}
		}
	}

	cloned, _ := deepClone(packed).(map[string]any)

	current := cloned
	for i := range chain {
		if shouldHide[i] {
			hideNote(current)
		}
		if shouldHideReply[i] {
			if reply, ok := current["reply"].(map[string]any); ok && reply != nil {
				hideNote(reply)
			}
		}
		next, ok := current["renote"].(map[string]any)
		if !ok || next == nil {
			break
		}
		current = next
	}

	return cloned, true, nil
}

// shouldHidePackedNote reports whether the caller may not see the content of
// the packed note.
//
// The rules are the ones of the upstream NoteEntityService.
func (s *Service) shouldHidePackedNote(ctx context.Context, packed map[string]any, meID string, follows Follows) (bool, error) {
	if restrictedPrivateNotesHidden(ctx, packed) {
		return true, nil
	}

	authorID, _ := packed["userId"].(string)
	if meID != "" && meID == authorID {
		return false, nil
	}

	if meID == "" {
		instance, err := meta.Load(ctx, s.pool)
		if err != nil {
			return false, err
		}
		mayRead, err := visitorMayReadPackedNote(instance.UGCVisibilityForVisitor, packed)
		if err != nil {
			return false, err
		}
		if !mayRead {
			return true, nil
		}
	}

	author, _ := packed["user"].(map[string]any)
	if requireSignin, _ := author["requireSigninToViewContents"].(bool); requireSignin && meID == "" {
		return true, nil
	}

	hiddenBefore := packedInt(author["makeNotesHiddenBefore"])
	if _, ok := author["makeNotesHiddenBefore"]; ok &&
		shouldHideNoteByTime(hiddenBefore, mustTime(packed["createdAt"]), time.Now()) {
		return true, nil
	}

	switch visibility, _ := packed["visibility"].(string); visibility {
	case "specified":
		if meID == "" {
			return true, nil
		}
		visible, _ := packed["visibleUserIds"].([]string)
		return !contains(visible, meID), nil
	case "followers":
		if meID == "" {
			return true, nil
		}
		// A reply to a note of the caller is visible to the caller.
		if reply, ok := packed["reply"].(map[string]any); ok && reply != nil {
			if replyUserID, _ := reply["userId"].(string); replyUserID == meID {
				return false, nil
			}
		}
		// A mention of the caller is visible to the caller.
		if mentions, ok := packed["mentions"].([]string); ok && contains(mentions, meID) {
			return false, nil
		}
		following, err := s.follows(ctx, meID, authorID, follows)
		if err != nil {
			return false, err
		}
		return !following, nil
	}

	return false, nil
}

// visitorMayReadPackedNote reports whether a visitor may read a packed note
// under the setting of the instance.
//
// The setting "local" hides the notes of the other instances from a visitor.
// The packed note names the host of its author, which is the host the note
// lives on.
func visitorMayReadPackedNote(ugcVisibilityForVisitor string, packed map[string]any) (bool, error) {
	switch ugcVisibilityForVisitor {
	case "none":
		return false, nil
	case "local":
		author, ok := packed["user"].(map[string]any)
		if !ok {
			return false, errors.New("note: the packed note holds no author")
		}
		return packedHost(author) == "", nil
	default:
		return true, nil
	}
}

// packedHost returns the host of a packed account.
//
// The packages of the port keep the host of an account as a pointer, and a
// packed note that a test builds may hold the text alone, so both shapes are
// read.
func packedHost(author map[string]any) string {
	switch host := author["host"].(type) {
	case string:
		return host
	case *string:
		if host != nil {
			return *host
		}
	}
	return ""
}

// follows reports whether the caller follows the author of a note.
func (s *Service) follows(ctx context.Context, meID, authorID string, follows Follows) (bool, error) {
	if follows != nil {
		return follows(authorID), nil
	}

	following, err := s.queries.FollowingPairExists(ctx, sqlc.FollowingPairExistsParams{
		FollowerID: meID,
		FolloweeID: authorID,
	})
	if err != nil {
		return false, fmt.Errorf("note: read the followings: %w", err)
	}
	return following, nil
}

// renoteChain returns the note and the notes it renotes.
func renoteChain(packed map[string]any) []map[string]any {
	chain := []map[string]any{}

	current := packed
	for current != nil {
		chain = append(chain, current)
		next, ok := current["renote"].(map[string]any)
		if !ok || next == nil {
			break
		}
		current = next
	}

	return chain
}

// isRenotePacked reports whether the note renotes another note.
//
// The rule is the one of the upstream isRenotePacked.
func isRenotePacked(packed map[string]any) bool {
	value, ok := packed["renoteId"]
	if !ok || value == nil {
		return false
	}
	if text, ok := value.(string); ok {
		return text != ""
	}
	if pointer, ok := value.(*string); ok {
		return pointer != nil && *pointer != ""
	}
	return false
}

// isQuotePacked reports whether the note holds content of its own.
//
// The rule is the one of the upstream isQuotePacked.
func isQuotePacked(packed map[string]any) bool {
	if hasText(packed, "text") {
		return true
	}
	if hasText(packed, "cw") {
		return true
	}
	if value, ok := packed["replyId"]; ok && value != nil {
		if text, ok := value.(string); ok {
			if text != "" {
				return true
			}
		}
		if pointer, ok := value.(*string); ok && pointer != nil && *pointer != "" {
			return true
		}
	}
	if value, ok := packed["poll"]; ok && value != nil {
		return true
	}
	if files, ok := packed["fileIds"].([]string); ok && len(files) > 0 {
		return true
	}
	return false
}

// hasText reports whether the field of a packed note holds a text.
//
// The packed note keeps the empty texts as null, so the field is missing when
// the note has none.
func hasText(packed map[string]any, name string) bool {
	switch value := packed[name].(type) {
	case nil:
		return false
	case *string:
		return value != nil
	case string:
		return value != ""
	default:
		return true
	}
}

// deepClone copies the plain data of a packed note.
//
// The upstream implementation clones the note before it hides a part of it, so
// that the note that the other connections receive stays untouched.
func deepClone(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = deepClone(item)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = deepClone(item)
		}
		return out
	case []string:
		out := make([]string, len(typed))
		copy(out, typed)
		return out
	default:
		return value
	}
}
