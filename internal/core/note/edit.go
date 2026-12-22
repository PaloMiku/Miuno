/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package note

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/pollqueue"
	"github.com/PaloMiku/miuno/internal/core/search"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// EditOptions describes the changes of a note.
type EditOptions struct {
	// Text is the body of the note.
	Text *string
	// CW is the content warning of the note.
	CW *string
	// FileIDs are the files of the note, in the order the client sent them.
	FileIDs []string
	// ReplaceFiles tells whether the files of the note are replaced. An
	// empty list clears them.
	ReplaceFiles bool
	// Poll is the poll of the note, and it is nil when the poll is taken
	// away.
	Poll *PollOptions
	// ReplacePoll tells whether the poll of the note is replaced.
	ReplacePoll bool
}

// RemoteEditOptions describes the fields of a note of another instance that
// an edit of the other instance changes.
type RemoteEditOptions struct {
	// Text is the body of the note.
	Text *string
	// CW is the content warning of the note.
	CW *string
	// FileIDs are the files of the note, in the order the other instance
	// sent them.
	FileIDs []string
	// AttachedFileTypes are the kinds of the contents of the files.
	AttachedFileTypes []string
	// Mentions are the identifiers of the accounts the note mentions.
	Mentions []string
	// Emojis are the names of the emojis of the note.
	Emojis []string
	// Tags are the topics of the note.
	Tags []string
	// MentionedRemoteUsers are the accounts of the other instances that the
	// note mentions, as the JSON the note column holds.
	MentionedRemoteUsers []byte
	// Poll is the poll of the note, and it is nil when the note holds none.
	Poll *PollOptions
	// UpdatedAt is the moment of the edit.
	UpdatedAt time.Time
}

// Edit rewrites a note without deleting it.
//
// The body, the content warning, the files and the poll may change. The
// visibility, the local only flag, the reply and the renote stay as they are.
// The watchers of the note hear that it changed, and the instances of the
// other networks that may see the note hear of it with an activity of the
// update.
func (s *Service) Edit(ctx context.Context, author *sqlc.User, n *sqlc.Note, opts EditOptions) error {
	fileIDs := append([]string{}, n.FileIDs...)
	fileTypes := append([]string{}, n.AttachedFileTypes...)

	if opts.ReplaceFiles {
		files, err := s.filesOf(ctx, author.ID, opts.FileIDs)
		if err != nil {
			return err
		}
		if len(files) != len(opts.FileIDs) {
			return ErrNoSuchFile
		}

		fileIDs = make([]string, 0, len(files))
		fileTypes = make([]string, 0, len(files))
		for _, file := range files {
			fileIDs = append(fileIDs, file.ID)
			fileTypes = append(fileTypes, file.Type)
		}
	}

	existingPoll, err := s.pollOfNote(ctx, n.ID)
	if err != nil {
		return err
	}

	var poll *PollOptions
	pollChanged := false
	if opts.ReplacePoll {
		poll = opts.Poll
		pollChanged = !samePoll(existingPoll, opts.Poll)
	} else if existingPoll != nil {
		poll = &PollOptions{
			Choices:   existingPoll.Choices,
			Multiple:  existingPoll.Multiple,
			ExpiresAt: momentOf(existingPoll.ExpiresAt),
		}
	}

	tags, emojis, mentioned, err := s.extract(ctx,
		CreateOptions{Text: opts.Text, CW: opts.CW, Poll: poll}, opts.Text, nil)
	if err != nil {
		return err
	}

	// The author of the note that the note answers and the accounts the note
	// is only for are mentioned as well, the way the upstream backend adds
	// them when the note is made.
	if n.ReplyUserID != nil && *n.ReplyUserID != author.ID && !contains(mentioned, *n.ReplyUserID) {
		mentioned = append(mentioned, *n.ReplyUserID)
	}
	if n.Visibility == "specified" {
		for _, id := range n.VisibleUserIDs {
			if !contains(mentioned, id) {
				mentioned = append(mentioned, id)
			}
		}
	}

	remoteUsers, err := s.mentionedRemoteUsers(ctx, mentioned)
	if err != nil {
		return err
	}
	encodedMentioned, err := json.Marshal(remoteUsers)
	if err != nil {
		return fmt.Errorf("note: write the mentioned accounts of the other instances: %w", err)
	}

	// The lists of the note may not be null.
	if tags == nil {
		tags = []string{}
	}
	if emojis == nil {
		emojis = []string{}
	}
	if mentioned == nil {
		mentioned = []string{}
	}
	if fileIDs == nil {
		fileIDs = []string{}
	}
	if fileTypes == nil {
		fileTypes = []string{}
	}

	editedAt := time.Now()

	// The version that the edit replaces is kept before the note changes, so
	// that the history holds what the note said and the note holds what it
	// says.
	//
	// The moment of the version is the moment the note last changed: the
	// edit before this one, or the moment the note was made. The upstream
	// backend kept the table while it held note editing
	// (packages/backend/src/models/NoteEdit.ts); Sharkey keeps the versions
	// of a note, and so does the port.
	versionMoment := editedAt
	if sqlc.HasMoment(n.UpdatedAt) {
		versionMoment = sqlc.Moment(n.UpdatedAt)
	} else if created, err := mid.ParseAID(n.ID); err == nil {
		versionMoment = created
	}

	replaced := noteChanged(n, opts.Text, opts.CW, fileIDs, pollChanged)

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if replaced {
			previousFiles := n.FileIDs
			if previousFiles == nil {
				previousFiles = []string{}
			}

			if err := q.NoteEditCreate(ctx, sqlc.NoteEditCreateParams{
				ID:        mid.AID(editedAt),
				NoteID:    n.ID,
				Text:      n.Text,
				CW:        n.CW,
				FileIDs:   previousFiles,
				UpdatedAt: sqlc.At(versionMoment),
			}); err != nil {
				return fmt.Errorf("note: keep the version of the note: %w", err)
			}
		}

		if err := q.NoteEditApply(ctx, sqlc.NoteEditApplyParams{
			Text:                 opts.Text,
			CW:                   opts.CW,
			FileIDs:              fileIDs,
			AttachedFileTypes:    fileTypes,
			Mentions:             mentioned,
			Emojis:               emojis,
			Tags:                 tags,
			HasPoll:              poll != nil,
			MentionedRemoteUsers: encodedMentioned,
			UpdatedAt:            sqlc.At(editedAt),
			ID:                   n.ID,
		}); err != nil {
			return fmt.Errorf("note: edit the note: %w", err)
		}

		if pollChanged {
			if err := q.NotePollDelete(ctx, n.ID); err != nil {
				return fmt.Errorf("note: take the poll of the note away: %w", err)
			}

			if poll != nil {
				votes := make([]int32, len(poll.Choices))
				if err := q.NotePollCreate(ctx, sqlc.NotePollCreateParams{
					NoteID:         n.ID,
					ExpiresAt:      momentAt(poll.ExpiresAt),
					Multiple:       poll.Multiple,
					Choices:        poll.Choices,
					Votes:          votes,
					NoteVisibility: sqlc.PollNotevisibilityEnum(n.Visibility),
					UserID:         author.ID,
					ChannelID:      n.ChannelID,
					UserHost:       author.Host,
				}); err != nil {
					return fmt.Errorf("note: insert the poll: %w", err)
				}
			}
		}

		if s.deliverer == nil || n.LocalOnly || n.UserHost != nil {
			return nil
		}
		written, err := q.NoteOfID(ctx, n.ID)
		if err != nil {
			return fmt.Errorf("note: read the edited note: %w", err)
		}
		return s.recordDelivery(ctx, q, &written, FederationUpdate)
	})
	if err != nil {
		return err
	}

	n.Text = opts.Text
	n.CW = opts.CW
	n.FileIDs = fileIDs
	n.AttachedFileTypes = fileTypes
	n.Mentions = mentioned
	n.Emojis = emojis
	n.Tags = tags
	n.HasPoll = poll != nil
	n.MentionedRemoteUsers = string(encodedMentioned)
	n.UpdatedAt = sqlc.At(editedAt)

	body := map[string]any{
		"text":      opts.Text,
		"cw":        opts.CW,
		"updatedAt": isoString(editedAt),
	}
	if opts.ReplaceFiles {
		body["fileIds"] = fileIDs
		if files, err := s.packFiles(ctx, fileIDs); err != nil {
			slog.Default().Warn("pack the files of the edited note", "error", err)
		} else {
			body["files"] = files
		}
	}
	if pollChanged {
		if poll == nil {
			body["poll"] = nil
		} else if packed, err := s.packPoll(ctx, n, author); err != nil {
			slog.Default().Warn("pack the poll of the edited note", "error", err)
		} else {
			body["poll"] = packed
		}
	}
	s.publishChange(n, "updated", body)

	// The account of the note that the note answers hears of the change.
	if err := s.publishEdited(ctx, n, author.ID); err != nil {
		return err
	}

	// The body of the note is what the search of the instance matches, so
	// the note goes to the index again with the body that it holds now.
	search.IndexNote(s.cfg, n)

	if pollChanged && poll != nil && poll.ExpiresAt != nil {
		if err := pollqueue.Enqueue(ctx, s.currentQueue(), n.ID, *poll.ExpiresAt); err != nil {
			slog.Default().Warn("put the notification of the end of the edited poll into the queue", "error", err)
		}
	}

	return nil
}

// publishEdited tells the account of the note that the note answers that the
// answer was changed.
//
// The rules are the ones of the upstream NoteEditService: the account of the
// note that is answered hears of the change of the answer, unless it muted the
// thread of the note.
func (s *Service) publishEdited(ctx context.Context, n *sqlc.Note, authorID string) error {
	if n.ReplyUserID == nil || *n.ReplyUserID == "" || *n.ReplyUserID == authorID {
		return nil
	}

	replyUserID := *n.ReplyUserID

	muted, err := s.mutedAccounts(ctx, n, []string{replyUserID}, nil)
	if err != nil {
		return err
	}
	if muted[replyUserID] {
		return nil
	}

	packed, err := s.Pack(ctx, n, nil, PackOptions{
		Detail:                       true,
		SkipHide:                     true,
		WithReactionAndUserPairCache: true,
	})
	if err != nil {
		return err
	}

	publishMainEvent(replyUserID, stream.EventEdited, packed)

	return nil
}

// ApplyRemoteEdit writes the changes of a note of another instance down.
//
// The body, the content warning, the files, the poll, the mentions, the
// topics and the emojis of the note change, while the visibility of the note
// and the relations of it stay as the other instance wrote them. An edit that
// changes what the note shows keeps the version that it replaces, the way an
// edit of a note of the instance does.
//
// Source: packages/backend/src/core/NoteEditService.ts
func (s *Service) ApplyRemoteEdit(ctx context.Context, n *sqlc.Note, opts RemoteEditOptions) error {
	fileIDs := nonNilStrings(opts.FileIDs)
	fileTypes := nonNilStrings(opts.AttachedFileTypes)
	mentions := nonNilStrings(opts.Mentions)
	emojis := nonNilStrings(opts.Emojis)
	tags := nonNilStrings(opts.Tags)
	mentioned := opts.MentionedRemoteUsers
	if len(mentioned) == 0 {
		mentioned = []byte("[]")
	}

	editedAt := opts.UpdatedAt
	if editedAt.IsZero() {
		editedAt = time.Now()
	}

	existingPoll, err := s.pollOfNote(ctx, n.ID)
	if err != nil {
		return err
	}
	poll := opts.Poll
	pollChanged := !samePoll(existingPoll, poll)
	filesChanged := !sameFileIDs(n.FileIDs, fileIDs)
	replaced := noteChanged(n, opts.Text, opts.CW, fileIDs, pollChanged)

	versionMoment := editedAt
	if sqlc.HasMoment(n.UpdatedAt) {
		versionMoment = sqlc.Moment(n.UpdatedAt)
	} else if created, err := mid.ParseAID(n.ID); err == nil {
		versionMoment = created
	}

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if replaced {
			previousFiles := nonNilStrings(n.FileIDs)
			if err := q.NoteEditCreate(ctx, sqlc.NoteEditCreateParams{
				ID:        mid.AID(time.Now()),
				NoteID:    n.ID,
				Text:      n.Text,
				CW:        n.CW,
				FileIDs:   previousFiles,
				UpdatedAt: sqlc.At(versionMoment),
			}); err != nil {
				return fmt.Errorf("note: keep the version of the note: %w", err)
			}
		}

		if err := q.NoteEditApply(ctx, sqlc.NoteEditApplyParams{
			Text:                 opts.Text,
			CW:                   opts.CW,
			FileIDs:              fileIDs,
			AttachedFileTypes:    fileTypes,
			Mentions:             mentions,
			Emojis:               emojis,
			Tags:                 tags,
			HasPoll:              poll != nil,
			MentionedRemoteUsers: mentioned,
			UpdatedAt:            sqlc.At(editedAt),
			ID:                   n.ID,
		}); err != nil {
			return fmt.Errorf("note: edit the note of the other instance: %w", err)
		}

		if !pollChanged {
			return nil
		}
		if err := q.NotePollDelete(ctx, n.ID); err != nil {
			return fmt.Errorf("note: take the poll of the note away: %w", err)
		}
		if poll == nil {
			return nil
		}

		votes := make([]int32, len(poll.Choices))
		if err := q.NotePollCreate(ctx, sqlc.NotePollCreateParams{
			NoteID:         n.ID,
			ExpiresAt:      momentAt(poll.ExpiresAt),
			Multiple:       poll.Multiple,
			Choices:        poll.Choices,
			Votes:          votes,
			NoteVisibility: sqlc.PollNotevisibilityEnum(n.Visibility),
			UserID:         n.UserID,
			ChannelID:      n.ChannelID,
			UserHost:       n.UserHost,
		}); err != nil {
			return fmt.Errorf("note: insert the poll of the note of the other instance: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	n.Text = opts.Text
	n.CW = opts.CW
	n.FileIDs = fileIDs
	n.AttachedFileTypes = fileTypes
	n.Mentions = mentions
	n.Emojis = emojis
	n.Tags = tags
	n.HasPoll = poll != nil
	n.MentionedRemoteUsers = string(mentioned)
	n.UpdatedAt = sqlc.At(editedAt)

	body := map[string]any{
		"text":      opts.Text,
		"cw":        opts.CW,
		"updatedAt": isoString(editedAt),
	}
	if filesChanged {
		body["fileIds"] = fileIDs
		if files, err := s.packFiles(ctx, fileIDs); err != nil {
			slog.Default().Warn("pack the files of the edited note of the other instance", "error", err)
		} else {
			body["files"] = files
		}
	}
	if pollChanged {
		if poll == nil {
			body["poll"] = nil
		} else if packed, err := s.packPoll(ctx, n, nil); err != nil {
			slog.Default().Warn("pack the poll of the edited note of the other instance", "error", err)
		} else {
			body["poll"] = packed
		}
	}
	s.publishChange(n, "updated", body)

	if err := s.publishEdited(ctx, n, n.UserID); err != nil {
		return err
	}

	search.IndexNote(s.cfg, n)

	if pollChanged && poll != nil && poll.ExpiresAt != nil {
		if err := pollqueue.Enqueue(ctx, s.currentQueue(), n.ID, *poll.ExpiresAt); err != nil {
			slog.Default().Warn("put the notification of the end of the edited poll into the queue", "error", err)
		}
	}

	return nil
}

// sameFileIDs tells whether two lists of files name the same files in the
// same order.
func sameFileIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// nonNilStrings answers with the list, or with an empty list when the list is
// nothing, because the list columns of a note may not be null.
func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// pollOfNote reads the poll of a note.
//
// It answers with nothing when the note holds no poll.
func (s *Service) pollOfNote(ctx context.Context, noteID string) (*sqlc.Poll, error) {
	poll, err := s.queries.PollOfNote(ctx, noteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note: read the poll: %w", err)
	}
	return &poll, nil
}

// PackRevisions reads the versions of a note that its edits replaced.
//
// The versions are answered newest first, and each one carries the files of
// the moment it held the note, packed the way the client reads a file.
//
// The note table holds the version that stands, so the history holds only the
// versions that are gone: a note that was never edited answers with nothing.
func (s *Service) PackRevisions(ctx context.Context, noteID string) ([]map[string]any, error) {
	versions, err := s.queries.NoteEditsOfNote(ctx, noteID)
	if err != nil {
		return nil, fmt.Errorf("note: read the versions of the note: %w", err)
	}

	out := make([]map[string]any, 0, len(versions))
	for _, version := range versions {
		fileIDs := version.FileIDs
		if fileIDs == nil {
			fileIDs = []string{}
		}

		files := []any{}
		if len(fileIDs) > 0 {
			packed, err := s.packFiles(ctx, fileIDs)
			if err != nil {
				return nil, err
			}
			files = packed
		}

		out = append(out, map[string]any{
			"id":        version.ID,
			"text":      version.Text,
			"cw":        version.CW,
			"fileIds":   fileIDs,
			"files":     files,
			"updatedAt": isoString(sqlc.Moment(version.UpdatedAt)),
		})
	}

	return out, nil
}

// noteChanged reports whether an edit changes what the note shows.
//
// A version that differs from the one that stands is worth keeping; an edit
// that rewrites the same body with the same files is not, so the history of a
// note holds the moments it changed rather than the moments it was sent.
func noteChanged(n *sqlc.Note, text, cw *string, fileIDs []string, pollChanged bool) bool {
	if pollChanged {
		return true
	}
	if !sameOptionalString(n.Text, text) || !sameOptionalString(n.CW, cw) {
		return true
	}
	if len(fileIDs) != len(n.FileIDs) {
		return true
	}
	for i, id := range fileIDs {
		if n.FileIDs[i] != id {
			return true
		}
	}
	return false
}

// sameOptionalString tells whether two optional words are the same word.
//
// A missing word and the empty word are the same word here, because the
// column of the note holds nothing for both.
func sameOptionalString(a, b *string) bool {
	if a == nil || b == nil {
		return (a == nil && b == nil) || (a != nil && *a == "") || (b != nil && *b == "")
	}
	return *a == *b
}

// samePoll tells whether the poll of a note is the poll that the client sent.
//
// The moment the poll ends is compared to the millisecond, because that is
// the precision that the client sends and reads.
func samePoll(existing *sqlc.Poll, poll *PollOptions) bool {
	if existing == nil || poll == nil {
		return existing == nil && poll == nil
	}
	if existing.Multiple != poll.Multiple {
		return false
	}
	if len(existing.Choices) != len(poll.Choices) {
		return false
	}
	for i, choice := range existing.Choices {
		if choice != poll.Choices[i] {
			return false
		}
	}
	if sqlc.HasMoment(existing.ExpiresAt) != (poll.ExpiresAt != nil) {
		return false
	}
	if sqlc.HasMoment(existing.ExpiresAt) && sqlc.Moment(existing.ExpiresAt).UnixMilli() != poll.ExpiresAt.UnixMilli() {
		return false
	}
	return true
}
