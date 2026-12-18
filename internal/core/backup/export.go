/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// ExportOptions describes an export of the data of an account.
type ExportOptions struct {
	// User is the account the data belongs to.
	User *sqlc.User
	// Entity names the kind of the data to export.
	Entity string
	// ExcludeMuting leaves the muted accounts out of an export of the
	// accounts the account follows.
	ExcludeMuting bool
	// ExcludeInactive leaves the accounts that have been quiet for long out
	// of an export of the accounts the account follows.
	ExcludeInactive bool
}

// Export writes the data of an account to a file of the drive.
//
// The rules are the ones of the upstream export endpoints: the export is put
// into the queue of the database and the worker writes the file, and an
// instance that runs no queue makes the export at once.
func (s *Service) Export(ctx context.Context, opts ExportOptions) (*sqlc.DriveFile, error) {
	if opts.User == nil {
		return nil, errors.New("backup: the export has no owner")
	}
	if s.queue != nil {
		if err := s.enqueueExport(ctx, opts); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return s.ExportNow(ctx, opts)
}

// ExportNow writes the data of an account to a file of the drive.
//
// The file is named after the kind of the data and the moment of the export,
// the way the upstream backend names it, and the account is told about it
// with a notification.
func (s *Service) ExportNow(ctx context.Context, opts ExportOptions) (*sqlc.DriveFile, error) {
	if opts.User == nil {
		return nil, errors.New("backup: the export has no owner")
	}

	body, err := s.build(ctx, opts)
	if err != nil {
		return nil, err
	}

	name := exportName(opts.Entity, time.Now())

	path, err := writeTemp(body)
	if err != nil {
		return nil, err
	}
	defer os.Remove(path)

	file, err := s.drive().Create(ctx, drive.CreateOptions{
		User:  opts.User,
		Path:  path,
		Name:  name,
		Ext:   exportExt(opts.Entity),
		Force: true,
	})
	if err != nil {
		return nil, err
	}

	if err := s.notifications().Create(ctx, opts.User.ID, sqlc.Notification{
		Type:           "exportCompleted",
		ExportedEntity: opts.Entity,
		FileID:         file.ID,
	}); err != nil {
		return nil, err
	}

	return file, nil
}

// build renders the contents of an export.
func (s *Service) build(ctx context.Context, opts ExportOptions) ([]byte, error) {
	switch opts.Entity {
	case EntityFollowing:
		return s.exportFollowing(ctx, opts)
	case EntityBlocking:
		return s.exportBlocking(ctx, opts)
	case EntityMuting:
		return s.exportMuting(ctx, opts)
	case EntityNote:
		return s.exportNotes(ctx, opts)
	case EntityFavorite:
		return s.exportFavorites(ctx, opts)
	case EntityUserList:
		return s.exportUserLists(ctx, opts)
	case EntityClip:
		return s.exportClips(ctx, opts)
	case EntityAntenna:
		return s.exportAntennas(ctx, opts)
	default:
		return nil, fmt.Errorf("backup: unknown kind of export %q", opts.Entity)
	}
}

// exportName returns the name of the file of an export.
//
// The rules are the ones of the upstream export processors: the name is the
// kind of the data, the moment of the export and the extension of the file.
func exportName(entity string, moment time.Time) string {
	stamp := moment.Format("2006-01-02-15-04-05")

	switch entity {
	case EntityFollowing:
		return "following-" + stamp + ".csv"
	case EntityBlocking:
		return "blocking-" + stamp + ".csv"
	case EntityMuting:
		return "mute-" + stamp + ".csv"
	case EntityNote:
		return "notes-" + stamp + ".json"
	case EntityFavorite:
		return "favorites-" + stamp + ".json"
	case EntityUserList:
		return "user-lists-" + stamp + ".csv"
	case EntityClip:
		return "clips-" + stamp + ".json"
	case EntityAntenna:
		return "antennas-" + stamp + ".json"
	default:
		return entity + "-" + stamp + ".txt"
	}
}

// exportExt returns the extension of the file of an export.
//
// The rules are the ones of the upstream export processors, which name the
// extension of the file themselves.
func exportExt(entity string) string {
	switch entity {
	case EntityNote, EntityFavorite, EntityClip, EntityAntenna:
		return "json"
	default:
		return "csv"
	}
}

// exportFollowing renders the accounts the account follows.
//
// The rules are the ones of the upstream ExportFollowingProcessorService: the
// accounts are written in the order the follows were made, every line holds
// the name of the account and whether the replies of it are wanted, and the
// muted accounts and the accounts that have been quiet for long may be left
// out.
func (s *Service) exportFollowing(ctx context.Context, opts ExportOptions) ([]byte, error) {
	muted := map[string]bool{}
	if opts.ExcludeMuting {
		muteeIDs, err := s.queries.BackupMutedIDs(ctx, opts.User.ID)
		if err != nil {
			return nil, fmt.Errorf("backup: read the muted accounts: %w", err)
		}
		for _, id := range muteeIDs {
			muted[id] = true
		}
	}

	rows, err := s.queries.BackupFollowing(ctx, opts.User.ID)
	if err != nil {
		return nil, fmt.Errorf("backup: read the follows: %w", err)
	}

	out := []byte{}
	for _, row := range rows {
		if muted[row.FolloweeID] {
			continue
		}

		// The upstream backend leaves the accounts that have been quiet for
		// ninety days out of the export.
		if opts.ExcludeInactive {
			if sqlc.HasMoment(row.UpdatedAt) && time.Since(sqlc.Moment(row.UpdatedAt)) > 90*24*time.Hour {
				continue
			}
		}

		out = append(out, fmt.Sprintf("%s,withReplies=%t\n", s.acct(row.Username, row.Host), row.WithReplies)...)
	}

	return out, nil
}

// exportBlocking renders the accounts the account blocks.
//
// The rules are the ones of the upstream ExportBlockingProcessorService: the
// accounts are written in the order the blocks were made, and every line holds
// the name of the account.
func (s *Service) exportBlocking(ctx context.Context, opts ExportOptions) ([]byte, error) {
	rows, err := s.queries.BackupBlocking(ctx, opts.User.ID)
	if err != nil {
		return nil, fmt.Errorf("backup: read the blocks: %w", err)
	}

	out := []byte{}
	for _, row := range rows {
		out = append(out, fmt.Sprintf("%s\n", s.acct(row.Username, row.Host))...)
	}

	return out, nil
}

// exportMuting renders the accounts the account mutes.
//
// The rules are the ones of the upstream ExportMutingProcessorService: the
// accounts are written in the order the mutes were made, the mutes that end
// are left out, and every line holds the name of the account.
func (s *Service) exportMuting(ctx context.Context, opts ExportOptions) ([]byte, error) {
	rows, err := s.queries.BackupMuting(ctx, opts.User.ID)
	if err != nil {
		return nil, fmt.Errorf("backup: read the mutes: %w", err)
	}

	out := []byte{}
	for _, row := range rows {
		out = append(out, fmt.Sprintf("%s\n", s.acct(row.Username, row.Host))...)
	}

	return out, nil
}

// exportNotes renders the notes of the account.
//
// The rules are the ones of the upstream ExportNotesProcessorService: the
// notes are written in the order they were made, and every note holds its
// files and its poll.
func (s *Service) exportNotes(ctx context.Context, opts ExportOptions) ([]byte, error) {
	rows, err := s.queries.BackupNotes(ctx, opts.User.ID)
	if err != nil {
		return nil, fmt.Errorf("backup: read the notes: %w", err)
	}

	out := []any{}
	for i := range rows {
		n := &rows[i]

		files, err := s.filesOf(ctx, n.FileIDs)
		if err != nil {
			return nil, err
		}

		poll, err := s.pollOf(ctx, n.ID)
		if err != nil {
			return nil, err
		}

		out = append(out, noteJSON(n, files, poll))
	}

	return json.Marshal(out)
}

// exportFavorites renders the notes the account marked as favorites.
//
// The rules are the ones of the upstream ExportFavoritesProcessorService: the
// favorites are written in the order they were made, and every favorite holds
// the note it points at.
func (s *Service) exportFavorites(ctx context.Context, opts ExportOptions) ([]byte, error) {
	favorites, err := s.queries.BackupFavorites(ctx, opts.User.ID)
	if err != nil {
		return nil, fmt.Errorf("backup: read the favorites: %w", err)
	}

	authors := &authorCache{service: s.users(), cache: map[string]*sqlc.User{}}

	out := []any{}
	for _, f := range favorites {
		packed, err := s.packedNote(ctx, f.NoteID, authors)
		if err != nil {
			return nil, err
		}
		if packed == nil {
			continue
		}

		out = append(out, map[string]any{
			"id":        f.ID,
			"createdAt": isoStringOf(f.ID),
			"note":      packed,
		})
	}

	return json.Marshal(out)
}

// packedNote renders a note the way the upstream export processors of the
// clips and of the favorites render it.
//
// It returns nil when the note is gone.
func (s *Service) packedNote(ctx context.Context, noteID string, authors *authorCache) (map[string]any, error) {
	found, err := note.NewService(s.pool, s.queries, s.cfg).FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, nil
	}

	author, err := authors.get(ctx, found.UserID)
	if err != nil {
		return nil, err
	}

	// The notes the author hid stay out of the export.
	if hiddenBefore(author, mustMoment(found.ID), time.Now()) {
		return nil, nil
	}

	poll, err := s.pollOf(ctx, found.ID)
	if err != nil {
		return nil, err
	}

	return noteExportJSON(found, author, poll), nil
}

// noteExportJSON renders a note the way the export processors of the clips and
// of the favorites render it.
//
// The files of the note are not written, because the upstream processors of
// the clips and of the favorites write the identifiers of them alone.
func noteExportJSON(found *sqlc.Note, author *sqlc.User, poll any) map[string]any {
	return map[string]any{
		"id":                 found.ID,
		"text":               found.Text,
		"createdAt":          isoStringOf(found.ID),
		"fileIds":            stringList(found.FileIDs),
		"replyId":            found.ReplyID,
		"renoteId":           found.RenoteID,
		"poll":               poll,
		"cw":                 found.CW,
		"visibility":         found.Visibility,
		"visibleUserIds":     stringList(found.VisibleUserIDs),
		"localOnly":          found.LocalOnly,
		"reactionAcceptance": found.ReactionAcceptance,
		"uri":                found.URI,
		"url":                found.URL,
		"user":               userJSON(author),
	}
}

// filesOf returns the packed files of a note.
//
// The rules are the ones of the upstream export processor of the notes, which
// packs the files of the note for the owner of it.
func (s *Service) filesOf(ctx context.Context, ids []string) ([]any, error) {
	files, err := s.drive().FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	packed, err := drive.PackMany(files, drive.PackOptions{Self: true, VideoThumbnailGenerator: s.cfg.VideoThumbnailGenerator})
	if err != nil {
		return nil, err
	}
	if packed == nil {
		return []any{}, nil
	}
	return packed, nil
}

// pollOf returns the poll of a note.
//
// The rules are the ones of the upstream export processors: the poll is the
// row of the poll table, and a note without a poll has none.
func (s *Service) pollOf(ctx context.Context, noteID string) (any, error) {
	poll, err := s.queries.PollOfNote(ctx, noteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("backup: look up the poll: %w", err)
	}

	var expiresAt any
	if sqlc.HasMoment(poll.ExpiresAt) {
		expiresAt = isoString(sqlc.Moment(poll.ExpiresAt))
	}

	return map[string]any{
		"noteId":         poll.NoteID,
		"expiresAt":      expiresAt,
		"multiple":       poll.Multiple,
		"choices":        stringList(poll.Choices),
		"votes":          intList(poll.Votes),
		"noteVisibility": poll.NoteVisibility,
		"userId":         poll.UserID,
		"channelId":      poll.ChannelID,
	}, nil
}

// noteJSON renders a note the way the upstream export processor of the notes
// renders it.
func noteJSON(n *sqlc.Note, files []any, poll any) map[string]any {
	return map[string]any{
		"id":                 n.ID,
		"text":               n.Text,
		"createdAt":          isoStringOf(n.ID),
		"fileIds":            stringList(n.FileIDs),
		"files":              files,
		"replyId":            n.ReplyID,
		"renoteId":           n.RenoteID,
		"poll":               poll,
		"cw":                 n.CW,
		"visibility":         n.Visibility,
		"visibleUserIds":     stringList(n.VisibleUserIDs),
		"localOnly":          n.LocalOnly,
		"reactionAcceptance": n.ReactionAcceptance,
		"uri":                n.URI,
		"url":                n.URL,
	}
}

// userJSON renders an account the way the upstream export processors of the
// clips and of the favorites render it.
//
// The account of another instance carries the name of the instance of it and
// the address of it in the vocabulary of the federation.
func userJSON(account *sqlc.User) map[string]any {
	if account == nil {
		return map[string]any{
			"id":       nil,
			"name":     nil,
			"username": nil,
			"host":     nil,
			"uri":      nil,
		}
	}

	return map[string]any{
		"id":       account.ID,
		"name":     account.Name,
		"username": account.Username,
		"host":     account.Host,
		"uri":      account.URI,
	}
}

// intList renders a list of numbers as a list of JSON values.
func intList(values []int32) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

// mustMoment returns the moment an identifier was made at.
//
// The moment of a well formed identifier is always there, so a broken one
// stands for the beginning of the world.
func mustMoment(id string) time.Time {
	moment, err := mid.ParseAID(id)
	if err != nil {
		return time.Time{}
	}
	return moment
}

// authorCache keeps the accounts of the authors of the notes of an export, so
// that a note of the same author does not look the author up again.
type authorCache struct {
	service *user.Service
	cache   map[string]*sqlc.User
}

// get returns the account with the given identifier.
//
// It returns nil when there is no such account.
func (a *authorCache) get(ctx context.Context, id string) (*sqlc.User, error) {
	if account, ok := a.cache[id]; ok {
		return account, nil
	}

	account, err := a.service.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	a.cache[id] = account
	return account, nil
}

// exportUserLists renders the lists of accounts of the account.
//
// The rules are the ones of the upstream ExportUserListsProcessorService:
// every line holds the name of the list, the account of the member, and
// whether the replies of the member are in the timeline of the list. A list
// without members writes no line, which is what the upstream worker does as
// well: the file names members, not lists.
func (s *Service) exportUserLists(ctx context.Context, opts ExportOptions) ([]byte, error) {
	rows, err := s.queries.UserListExportRows(ctx, opts.User.ID)
	if err != nil {
		return nil, fmt.Errorf("backup: read the lists of accounts: %w", err)
	}

	out := []byte{}
	for _, row := range rows {
		out = append(out, fmt.Sprintf("%s,%s,withReplies=%t\n",
			row.ListName, s.acct(row.Username, row.Host), row.WithReplies)...)
	}

	return out, nil
}

// exportPageSize is the number of the rows an export reads in one statement.
//
// The upstream workers read a hundred rows at a time, and the exports of the
// port read the same number, so that a large export does not hold the whole of
// the data of an account in memory at once.
const exportPageSize = 100

// exportClips renders the clips of the account.
//
// The rules are the ones of the upstream ExportClipsProcessorService: the
// clips are written in the order they were made, every clip holds the notes it
// holds, and a note is written the way the export of the favorites writes it.
// A note that the caller may not read, and a note that its author hid, stay
// out of the export.
//
// The upstream worker streams the file and writes the clips one by one. This
// port builds the same array in memory instead, because a clip holds at most
// as many notes as the policy allows and the array is what the file holds.
func (s *Service) exportClips(ctx context.Context, opts ExportOptions) ([]byte, error) {
	out := []any{}

	var clipCursor *string
	for {
		clips, err := s.clips().ForExport(ctx, opts.User.ID, clipCursor, exportPageSize)
		if err != nil {
			return nil, err
		}
		if len(clips) == 0 {
			break
		}
		clipCursor = &clips[len(clips)-1].ID

		for _, found := range clips {
			notes, err := s.exportedClipNotes(ctx, found.ID, opts.User.ID)
			if err != nil {
				return nil, err
			}

			var lastClippedAt any
			if sqlc.HasMoment(found.LastClippedAt) {
				lastClippedAt = isoString(sqlc.Moment(found.LastClippedAt))
			}

			out = append(out, map[string]any{
				"id":            found.ID,
				"name":          found.Name,
				"description":   found.Description,
				"lastClippedAt": lastClippedAt,
				"clipNotes":     notes,
			})
		}
	}

	return json.Marshal(out)
}

// exportedClipNotes renders the notes of a clip for an export.
func (s *Service) exportedClipNotes(ctx context.Context, clipID, ownerID string) ([]any, error) {
	out := []any{}
	now := time.Now()

	var cursor *string
	for {
		rows, err := s.clips().NotesForExport(ctx, clipID, ownerID, cursor, exportPageSize)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			break
		}
		cursor = &rows[len(rows)-1].ClipNoteID

		for i := range rows {
			row := &rows[i]

			// The field names the account of the author `User`, because the
			// compiler names an embedded row after the table it comes from.
			if hiddenBefore(&row.User, mustMoment(row.Note.ID), now) {
				continue
			}

			poll, err := s.pollOf(ctx, row.Note.ID)
			if err != nil {
				return nil, err
			}

			out = append(out, map[string]any{
				"id":        row.ClipNoteID,
				"createdAt": isoStringOf(row.ClipNoteID),
				"note":      noteExportJSON(&row.Note, &row.User, poll),
			})
		}
	}

	return out, nil
}

// exportAntennas renders the antennas of an account.
//
// The rules are the ones of the upstream ExportAntennasProcessorService: a
// file holds a list of antennas, and every antenna carries the name, the
// source, the words, the accounts and the flags of it. An antenna of a list of
// accounts carries the accounts of the list rather than the identifier of the
// list, because the list may not be there on the instance that imports the
// file, so `userListAccts` holds them and it is null for an antenna of another
// source.
//
// The identifier of an antenna and the moment it was used are left out, the
// way the upstream processor leaves them out: an import makes new antennas of
// its own.
func (s *Service) exportAntennas(ctx context.Context, opts ExportOptions) ([]byte, error) {
	rows, err := s.antennas().List(ctx, opts.User.ID)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(rows))
	for i := range rows {
		found := &rows[i]

		var listAccts any
		if found.UserListID != nil {
			members, err := s.userlists().MemberIDs(ctx, *found.UserListID)
			if err != nil {
				return nil, err
			}
			accounts, err := s.users().FindByIDs(ctx, members)
			if err != nil {
				return nil, err
			}
			accts := make([]any, 0, len(accounts))
			for j := range accounts {
				accts = append(accts, s.acct(accounts[j].Username, accounts[j].Host))
			}
			listAccts = accts
		}

		out = append(out, map[string]any{
			"name":                           found.Name,
			"src":                            string(found.Src),
			"keywords":                       groupsJSON(found.Keywords),
			"excludeKeywords":                groupsJSON(found.ExcludeKeywords),
			"users":                          stringList(found.Users),
			"userListAccts":                  listAccts,
			"caseSensitive":                  found.CaseSensitive,
			"localOnly":                      found.LocalOnly,
			"excludeBots":                    found.ExcludeBots,
			"withReplies":                    found.WithReplies,
			"withFile":                       found.WithFile,
			"excludeNotesInSensitiveChannel": found.ExcludeNotesInSensitiveChannel,
		})
	}

	return json.Marshal(out)
}

// groupsJSON renders the groups of words of an antenna for an export.
func groupsJSON(encoded []byte) []any {
	groups := make([][]string, 0)
	if len(encoded) > 0 {
		_ = json.Unmarshal(encoded, &groups)
	}

	out := make([]any, 0, len(groups))
	for _, group := range groups {
		words := make([]any, 0, len(group))
		for _, word := range group {
			words = append(words, word)
		}
		out = append(out, words)
	}
	return out
}
