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
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	reactionpkg "github.com/PaloMiku/miuno/internal/core/reaction"
	"github.com/PaloMiku/miuno/internal/core/reactionbuffering"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// PackOptions configures the packing of a note.
type PackOptions struct {
	// Detail adds the fields that only the detailed form holds.
	Detail bool
	// SkipHide keeps the content of a note that the caller may not see.
	SkipHide bool
	// WithReactionAndUserPairCache adds the cache of the reactions, which
	// only the streams use.
	WithReactionAndUserPairCache bool
}

// PackNote packs the note with the given identifier for the viewer.
//
// It is the entry point of the packages that pack the notes of the
// notifications, so that they do not have to know the package of the notes.
//
// The rules are the ones of the upstream NotificationEntityService, which
// packs the note of a notification in its detailed form.
func (s *Service) PackNote(ctx context.Context, noteID string, me *sqlc.User) (map[string]any, error) {
	n, err := s.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return nil, nil
	}

	return s.Pack(ctx, n, me, PackOptions{Detail: true})
}

// PackNotes packs the notes with the given identifiers in the detailed form,
// in one batch of queries, and answers with them by their identifiers.
//
// It is the packing of a page of notifications: every notification of the page
// points at a note, and a note that is not there is left out of the answer so
// that the caller leaves its notification out as well.
func (s *Service) PackNotes(ctx context.Context, noteIDs []string, me *sqlc.User) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	if len(noteIDs) == 0 {
		return out, nil
	}

	notes, err := s.FindByIDs(ctx, noteIDs)
	if err != nil {
		return nil, err
	}
	packed, err := s.PackMany(ctx, notes, me, PackOptions{Detail: true})
	if err != nil {
		return nil, err
	}
	for i := range notes {
		out[notes[i].ID] = packed[i]
	}
	return out, nil
}

// PackPinnedNotes packs the notes with the given identifiers.
//
// The rules are the ones of the upstream UserEntityService: the notes keep
// the order of the identifiers, the ones that are not there are left out, and
// every note is packed in its detailed form.
func (s *Service) PackPinnedNotes(ctx context.Context, noteIDs []string, me *sqlc.User) ([]any, error) {
	out := []any{}
	if len(noteIDs) == 0 {
		return out, nil
	}

	notes, err := s.FindByIDs(ctx, noteIDs)
	if err != nil {
		return nil, err
	}

	byID := map[string]*sqlc.Note{}
	for _, n := range notes {
		byID[n.ID] = n
	}

	ordered := make([]*sqlc.Note, 0, len(noteIDs))
	for _, id := range noteIDs {
		if n, ok := byID[id]; ok {
			ordered = append(ordered, n)
		}
	}
	if len(ordered) == 0 {
		return out, nil
	}

	// The authors of the pins are read for the whole list rather than once
	// for every note of it.
	p := s.newPacker(me)
	if err := p.prefetch(ctx, ordered); err != nil {
		return nil, err
	}

	for _, n := range ordered {
		packed, err := p.pack(ctx, n, PackOptions{Detail: true})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}

	return out, nil
}

// Pack renders a note in the packed form that the API returns.
//
// The fields that the upstream implementation leaves undefined are left out
// of the result, so that the JSON matches the upstream one.
//
// The federated fields of the upstream schema are always empty here, because
// the port has no federation.
func (s *Service) Pack(ctx context.Context, n *sqlc.Note, me *sqlc.User, opts PackOptions) (map[string]any, error) {
	p := s.newPacker(me)
	if n == nil {
		return p.pack(ctx, n, opts)
	}
	if err := p.prefetchLotteries(ctx, []*sqlc.Note{n}); err != nil {
		return nil, err
	}
	return p.pack(ctx, n, opts)
}

// PackMany renders the notes of a batch in the packed form that the API
// returns, in the order of the batch.
//
// The rules are the ones of the upstream NoteEntityService.packMany: the
// authors, the files, the polls, the votes and the reactions of the batch are
// read once for the whole batch rather than once per note. The notes that the
// notes of the batch answer or renote are read with the batch as well, because
// the port loads them itself where the upstream backend joins them, and they
// are packed out of the same reads. A timeline of a hundred notes costs a
// handful of queries rather than a round of them per note.
func (s *Service) PackMany(ctx context.Context, notes []*sqlc.Note, me *sqlc.User, opts PackOptions) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(notes))
	if len(notes) == 0 {
		return out, nil
	}

	p := s.newPacker(me)
	if err := p.prefetch(ctx, notes); err != nil {
		return nil, err
	}

	for _, n := range notes {
		packed, err := p.pack(ctx, n, opts)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}

	return out, nil
}

// PackCreated renders a note that was just written for the account that wrote
// it.
//
// The note exists when this runs, so the packing may not fail the call: a
// caller that was told the writing failed sends the note again, and the retry
// is a second note. A packing that fails is written to the log, and the answer
// is the form that the row of the note and the account hold.
func (s *Service) PackCreated(ctx context.Context, n *sqlc.Note, me *sqlc.User) map[string]any {
	packed, err := s.Pack(ctx, n, me, PackOptions{Detail: true})
	if err == nil {
		return packed
	}

	slog.Default().Warn("the note was written but it could not be packed", "note", n.ID, "error", err)
	return packedFromRow(n, me)
}

// packedFromRow renders a written note from the row and its author alone.
//
// It is the answer of the last resort of PackCreated: the database that could
// not answer the packing may still hold the note, and the client has to learn
// of the note rather than send it again. The form holds the fields the schema
// requires, and the lists that the packing reads from the database are empty.
func packedFromRow(n *sqlc.Note, author *sqlc.User) map[string]any {
	createdAt, err := mid.ParseAID(n.ID)
	if err != nil {
		createdAt = time.Now()
	}

	reactions, err := decodeReactions(n.Reactions)
	if err != nil {
		reactions = map[string]int{}
	}
	reactions = convertReactions(reactions)

	reactionCount := 0
	for _, count := range reactions {
		reactionCount += count
	}

	out := map[string]any{
		"id":                 n.ID,
		"createdAt":          isoString(createdAt),
		"userId":             n.UserID,
		"user":               packedUserFromRow(author),
		"text":               n.Text,
		"cw":                 n.CW,
		"visibility":         string(n.Visibility),
		"localOnly":          n.LocalOnly,
		"reactionAcceptance": n.ReactionAcceptance,
		"renoteCount":        int(n.RenoteCount),
		"repliesCount":       int(n.RepliesCount),
		"reactionCount":      reactionCount,
		"reactions":          reactions,
		"reactionEmojis":     map[string]string{},
		"fileIds":            stringSlice(n.FileIDs),
		"files":              []any{},
		"replyId":            n.ReplyID,
		"renoteId":           n.RenoteID,
		"isClosed":           n.IsClosed,
		"acceptedAnswerId":   n.AcceptedAnswerID,
	}

	if n.Visibility == "specified" {
		out["visibleUserIds"] = stringSlice(n.VisibleUserIDs)
	}
	if len(n.Tags) > 0 {
		out["tags"] = stringSlice(n.Tags)
	}
	if len(n.Mentions) > 0 {
		out["mentions"] = stringSlice(n.Mentions)
	}

	return out
}

// packedUserFromRow renders the author of a written note from the row alone.
func packedUserFromRow(u *sqlc.User) map[string]any {
	avatarURL := ""
	if u.AvatarURL != nil {
		avatarURL = *u.AvatarURL
	}

	return map[string]any{
		"id":                u.ID,
		"name":              u.Name,
		"username":          u.Username,
		"host":              u.Host,
		"avatarUrl":         avatarURL,
		"avatarBlurhash":    u.AvatarBlurhash,
		"avatarDecorations": []any{},
		"emojis":            map[string]string{},
		"isBot":             u.IsBot,
		"isCat":             u.IsCat,
		"onlineStatus":      "unknown",
		"badgeRoles":        []any{},
	}
}

// packer packs a note, and holds what the notes of a batch share.
//
// A nil value in one of the maps means that the row is not there, which is not
// the same thing as a row that was not read yet: the second value of the
// lookup tells the two apart.
type packer struct {
	service *Service
	me      *sqlc.User

	// userCache holds what the packing of the authors of the batch shares.
	userCache *user.PackCache

	// notes holds the notes that were read.
	notes map[string]*sqlc.Note
	// authors holds the accounts that were read.
	authors map[string]*sqlc.User
	// users holds the packed form of the accounts.
	users map[string]map[string]any
	// files holds the packed form of the files.
	files map[string]any
	// polls holds the polls of the notes.
	polls map[string]*sqlc.Poll
	// lotteries holds the activities attached to notes, keyed by note ID.
	lotteries map[string]sqlc.NoteLottery
	// lotteryCounts holds the active participant counts, keyed by lottery ID.
	lotteryCounts map[string]int64
	// lotteryParticipation holds the viewer's active state, keyed by lottery ID.
	lotteryParticipation map[string]string
	// votes holds the choices the viewer voted for, by note.
	votes map[string][]int
	// reactions holds the reaction the viewer gave, by note.
	reactions map[string]string
	// reactionSnapshots holds the reaction counts and pair cache read for
	// the notes of the batch.
	reactionSnapshots map[string]reactionbuffering.Snapshot
	// reactionSnapshotRead tells which notes have been looked up in the
	// reaction snapshot query.
	reactionSnapshotRead map[string]bool
	// channels holds the packed form of the channels.
	channels map[string]map[string]any
	// following tells whether the viewer follows an author.
	following map[string]bool
	// emojiURLs holds the addresses of the custom emojis of the batch, by
	// the host of their note and the name of the emoji.
	emojiURLs map[string]string
	// emojiRead tells which of the emojis of the batch were looked up, so
	// that a name that names no emoji is not read again.
	emojiRead map[string]bool
	// emojis reads the custom emojis of the instance.
	emojis *emoji.Service
	// instance holds the settings of the instance, which the hiding of the
	// note of a visitor reads.
	instance *meta.Meta
}

// newPacker returns a packer for the viewer.
func (s *Service) newPacker(me *sqlc.User) *packer {
	return &packer{
		service:              s,
		me:                   me,
		userCache:            s.users.NewPackCache(me),
		notes:                map[string]*sqlc.Note{},
		authors:              map[string]*sqlc.User{},
		users:                map[string]map[string]any{},
		files:                map[string]any{},
		polls:                map[string]*sqlc.Poll{},
		lotteries:            map[string]sqlc.NoteLottery{},
		lotteryCounts:        map[string]int64{},
		lotteryParticipation: map[string]string{},
		votes:                map[string][]int{},
		reactions:            map[string]string{},
		reactionSnapshots:    map[string]reactionbuffering.Snapshot{},
		reactionSnapshotRead: map[string]bool{},
		channels:             map[string]map[string]any{},
		following:            map[string]bool{},
		emojiURLs:            map[string]string{},
		emojiRead:            map[string]bool{},
		emojis:               emoji.NewService(s.pool, s.queries),
	}
}

// prefetch reads what the notes of a batch share.
func (p *packer) prefetch(ctx context.Context, notes []*sqlc.Note) error {
	for _, n := range notes {
		p.notes[n.ID] = n
	}

	related, err := p.related(ctx, notes)
	if err != nil {
		return err
	}

	batch := make([]*sqlc.Note, 0, len(notes)+len(related))
	batch = append(batch, notes...)
	batch = append(batch, related...)

	authorIDs := make([]string, 0, len(batch))
	noteIDs := make([]string, 0, len(batch))
	fileIDs := []string{}
	pollIDs := []string{}
	for _, n := range batch {
		authorIDs = append(authorIDs, n.UserID)
		noteIDs = append(noteIDs, n.ID)
		fileIDs = append(fileIDs, n.FileIDs...)
		if n.HasPoll {
			pollIDs = append(pollIDs, n.ID)
		}
	}
	if err := p.prefetchLotteries(ctx, batch); err != nil {
		return err
	}

	authors, err := p.service.users.FindByIDs(ctx, authorIDs)
	if err != nil {
		return err
	}
	for _, author := range authors {
		p.authors[author.ID] = author
	}

	// The authors of the page are packed together, so that the roles, the
	// decorations and the emojis of the page are read once for the batch.
	packedAuthors, err := p.service.users.PackMany(ctx, authors, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     p.me,
		Cache:  p.userCache,
	})
	if err != nil {
		return err
	}
	for i, author := range authors {
		p.users[author.ID] = packedAuthors[i]
	}

	if err := p.prefetchEmojis(ctx, batch); err != nil {
		return err
	}

	if err := p.loadFiles(ctx, fileIDs); err != nil {
		return err
	}
	if err := p.loadPolls(ctx, pollIDs); err != nil {
		return err
	}
	if err := p.loadVotes(ctx, noteIDs); err != nil {
		return err
	}
	if err := p.loadReactions(ctx, noteIDs); err != nil {
		return err
	}
	return p.loadReactionSnapshots(ctx, noteIDs)
}

func (p *packer) prefetchLotteries(ctx context.Context, notes []*sqlc.Note) error {
	noteIDs := make([]string, 0, len(notes))
	for _, n := range notes {
		noteIDs = append(noteIDs, n.ID)
	}
	if len(noteIDs) == 0 {
		return nil
	}
	lotteries, err := p.service.queries.NoteLotteryByNoteIDs(ctx, noteIDs)
	if err != nil {
		return fmt.Errorf("note: read lotteries of the packed notes: %w", err)
	}
	lotteryIDs := make([]string, 0, len(lotteries))
	for _, lottery := range lotteries {
		if lottery.NoteID == nil {
			continue
		}
		p.lotteries[*lottery.NoteID] = lottery
		lotteryIDs = append(lotteryIDs, lottery.ID)
	}
	if len(lotteryIDs) == 0 {
		return nil
	}
	counts, err := p.service.queries.NoteLotteryParticipantCountsByLotteryIDs(ctx, lotteryIDs)
	if err != nil {
		return fmt.Errorf("note: count participants of packed lotteries: %w", err)
	}
	for _, count := range counts {
		p.lotteryCounts[count.LotteryID] = count.ParticipantCount
	}
	if p.me == nil {
		return nil
	}
	states, err := p.service.queries.NoteLotteryMyParticipationStatesByLotteryIDs(ctx, sqlc.NoteLotteryMyParticipationStatesByLotteryIDsParams{
		Column1: lotteryIDs,
		UserID:  p.me.ID,
	})
	if err != nil {
		return fmt.Errorf("note: read the viewer's lottery participation states: %w", err)
	}
	for _, state := range states {
		p.lotteryParticipation[state.LotteryID] = state.State
	}
	return nil
}

// related reads the notes that the notes of a batch answer or renote.
func (p *packer) related(ctx context.Context, notes []*sqlc.Note) ([]*sqlc.Note, error) {
	ids := []string{}
	for _, n := range notes {
		if n.ReplyID != nil {
			ids = append(ids, *n.ReplyID)
		}
		if n.RenoteID != nil {
			ids = append(ids, *n.RenoteID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	if err := p.loadNotes(ctx, ids); err != nil {
		return nil, err
	}

	out := make([]*sqlc.Note, 0, len(ids))
	for _, id := range ids {
		if n := p.notes[id]; n != nil {
			out = append(out, n)
		}
	}
	return out, nil
}

// loadNotes reads the notes of a batch that were not read yet.
func (p *packer) loadNotes(ctx context.Context, ids []string) error {
	missing := []string{}
	for _, id := range ids {
		if _, ok := p.notes[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	notes, err := p.service.FindByIDs(ctx, missing)
	if err != nil {
		return err
	}
	for _, n := range notes {
		p.notes[n.ID] = n
	}
	for _, id := range missing {
		if _, ok := p.notes[id]; !ok {
			p.notes[id] = nil
		}
	}
	return nil
}

// loadFiles reads and packs the files of a batch that were not read yet.
func (p *packer) loadFiles(ctx context.Context, ids []string) error {
	missing := []string{}
	for _, id := range ids {
		if _, ok := p.files[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	files, err := p.service.drive.FindByIDs(ctx, missing)
	if err != nil {
		return err
	}

	opts := drive.PackOptions{}
	if p.service.cfg != nil {
		opts.VideoThumbnailGenerator = p.service.cfg.VideoThumbnailGenerator
		opts.InstanceURL = strings.TrimSuffix(p.service.cfg.URL, "/")
		opts.MediaProxy = p.service.cfg.MediaProxy
	}
	if p.service.pool != nil {
		if instance, err := meta.Load(ctx, p.service.pool); err == nil {
			opts.ProxyRemoteFiles = instance.ProxyRemoteFiles
		}
	}

	for _, file := range files {
		packed, err := drive.Pack(file, opts)
		if err != nil {
			return err
		}
		p.files[file.ID] = packed
	}
	for _, id := range missing {
		if _, ok := p.files[id]; !ok {
			p.files[id] = nil
		}
	}
	return nil
}

// loadPolls reads the polls of a batch that were not read yet.
func (p *packer) loadPolls(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	polls, err := p.service.queries.NotePollsOfNotes(ctx, ids)
	if err != nil {
		return fmt.Errorf("note: read the polls: %w", err)
	}

	for i := range polls {
		p.polls[polls[i].NoteID] = &polls[i]
	}
	return nil
}

// loadVotes reads the choices the viewer voted for, for every note of a batch.
func (p *packer) loadVotes(ctx context.Context, ids []string) error {
	if p.me == nil || len(ids) == 0 {
		return nil
	}

	rows, err := p.service.queries.NotePollVotesOfUser(ctx, sqlc.NotePollVotesOfUserParams{
		UserID:  p.me.ID,
		NoteIDs: ids,
	})
	if err != nil {
		return fmt.Errorf("note: read the votes: %w", err)
	}

	voted := map[string][]int{}
	for _, row := range rows {
		voted[row.NoteID] = append(voted[row.NoteID], int(row.Choice))
	}

	for _, id := range ids {
		p.votes[id] = voted[id]
	}
	return nil
}

// loadReactions reads the reaction the viewer gave, for every note of a batch.
func (p *packer) loadReactions(ctx context.Context, ids []string) error {
	if p.me == nil || len(ids) == 0 {
		return nil
	}

	rows, err := p.service.queries.NoteReactionsOfUser(ctx, sqlc.NoteReactionsOfUserParams{
		UserID:  p.me.ID,
		NoteIDs: ids,
	})
	if err != nil {
		return fmt.Errorf("note: read the reactions: %w", err)
	}

	given := map[string]string{}
	for _, row := range rows {
		given[row.NoteID] = convertLegacyReaction(row.Reaction)
	}

	for _, id := range ids {
		p.reactions[id] = given[id]
	}
	return nil
}

// loadReactionSnapshots reads the consistent reaction counts and pair caches
// of the notes that were not read yet.
func (p *packer) loadReactionSnapshots(ctx context.Context, ids []string) error {
	missing := make([]string, 0, len(ids))
	for _, id := range ids {
		if p.reactionSnapshotRead[id] {
			continue
		}
		p.reactionSnapshotRead[id] = true
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return nil
	}

	snapshots, err := reactionbuffering.Load(ctx, p.service.queries, missing)
	if err != nil {
		return fmt.Errorf("note: read the reaction snapshots: %w", err)
	}
	for id, snapshot := range snapshots {
		p.reactionSnapshots[id] = snapshot
	}
	return nil
}

func (p *packer) reactionSnapshot(ctx context.Context, id string) (reactionbuffering.Snapshot, bool, error) {
	if !p.reactionSnapshotRead[id] {
		if err := p.loadReactionSnapshots(ctx, []string{id}); err != nil {
			return reactionbuffering.Snapshot{}, false, err
		}
	}
	snapshot, ok := p.reactionSnapshots[id]
	return snapshot, ok, nil
}

// prefetchEmojis reads the custom emojis of the emojis of the text and of the
// reactions of the whole batch in one query.
//
// The names of the reactions that wait in the buffer of the reactions are not
// in the row of the note, so a name that the buffer adds is read on its own
// when the note is packed. The names of the row are the names the page reads
// in the steady state.
func (p *packer) prefetchEmojis(ctx context.Context, notes []*sqlc.Note) error {
	groups := make([]emoji.EmojiNames, 0, len(notes)*2)
	hosts := make([]string, 0, len(notes)*2)
	for _, n := range notes {
		host := hostOf(p.authors[n.UserID])

		// The text of a note names the emojis of the instance of the author,
		// and a note of this instance names none: the client of the instance
		// knows its own emojis.
		if host != "" && len(n.Emojis) > 0 {
			groups = append(groups, emoji.EmojiNames{Names: n.Emojis, OwnerHost: host})
			hosts = append(hosts, host)
		}

		// A row whose reactions cannot be read is left to the packing of the
		// note, which reads the row again and answers the error of it.
		reactions, err := decodeReactions(n.Reactions)
		if err != nil {
			continue
		}
		if names := reactionEmojiNames(reactions); len(names) > 0 {
			groups = append(groups, emoji.EmojiNames{Names: names, OwnerHost: host})
			hosts = append(hosts, host)
		}
	}
	if len(groups) == 0 {
		return nil
	}

	read, err := p.emojis.PopulateEmojisMany(ctx, groups)
	if err != nil {
		return err
	}
	for i, note := range groups {
		for _, raw := range note.Names {
			p.emojiRead[emojiKey(hosts[i], raw)] = true
		}
		for raw, url := range read[i] {
			p.emojiURLs[emojiKey(hosts[i], raw)] = url
		}
	}
	return nil
}

// populateEmojis answers with the addresses of the custom emojis of a note.
//
// The names of the batch were read with the prefetch, and a name that was not
// there - the name a buffered reaction added - is read in one query for the
// note.
func (p *packer) populateEmojis(ctx context.Context, names []string, ownerHost string) (map[string]string, error) {
	out := map[string]string{}
	if len(names) == 0 {
		return out, nil
	}

	missing := make([]string, 0, len(names))
	for _, raw := range names {
		if !p.emojiRead[emojiKey(ownerHost, raw)] {
			missing = append(missing, raw)
		}
	}
	if len(missing) > 0 {
		read, err := p.emojis.PopulateEmojisMany(ctx, []emoji.EmojiNames{{Names: missing, OwnerHost: ownerHost}})
		if err != nil {
			return nil, err
		}
		for _, raw := range missing {
			p.emojiRead[emojiKey(ownerHost, raw)] = true
		}
		for raw, url := range read[0] {
			p.emojiURLs[emojiKey(ownerHost, raw)] = url
		}
	}

	for _, raw := range names {
		if url := p.emojiURLs[emojiKey(ownerHost, raw)]; url != "" {
			out[raw] = url
		}
	}
	return out, nil
}

// emojiKey names an emoji of a note of an author of the host.
func emojiKey(ownerHost, raw string) string {
	return ownerHost + "\x00" + raw
}

// reactionEmojiNames reads the names of the custom emojis of other instances
// out of the reactions of a note.
//
// The rules are the ones of the upstream NoteEntityService: a reaction that is
// a custom emoji of another instance is a name that holds a host and does not
// hold the host of the instance itself.
func reactionEmojiNames(reactions map[string]int) []string {
	names := make([]string, 0, len(reactions))
	for reaction := range reactions {
		if !strings.HasPrefix(reaction, ":") || !strings.Contains(reaction, "@") {
			continue
		}
		if strings.Contains(reaction, "@.") {
			continue
		}
		names = append(names, strings.Trim(reaction, ":"))
	}
	return names
}

// reactionEmojis answers with the addresses of the custom emojis of the
// reactions of a note.
//
// The rules are the ones of the upstream NoteEntityService: the emoji of the
// instance itself is not answered, because the client of the instance knows
// it already, and a reaction of another instance names the emoji with the
// host of the instance of the emoji.
func (p *packer) reactionEmojis(ctx context.Context, names []string, author *sqlc.User) (map[string]string, error) {
	if len(names) == 0 {
		return map[string]string{}, nil
	}

	return p.populateEmojis(ctx, names, hostOf(author))
}

// noteEmojis answers with the addresses of the custom emojis of the text of a
// note.
//
// The rules are the ones of the upstream NoteEntityService: the answer is
// given for a note of another instance only, because the client of the
// instance knows the emoji of the instance itself.
func (p *packer) noteEmojis(ctx context.Context, n *sqlc.Note, author *sqlc.User) (map[string]string, error) {
	if author.Host == nil || *author.Host == "" {
		return nil, nil
	}
	if len(n.Emojis) == 0 {
		return map[string]string{}, nil
	}

	return p.populateEmojis(ctx, n.Emojis, *author.Host)
}

// hostOf answers with the host of an account, and with the empty text for an
// account of the instance.
func hostOf(u *sqlc.User) string {
	if u == nil || u.Host == nil {
		return ""
	}
	return *u.Host
}

// pack renders a note out of what its packer read.
func (p *packer) pack(ctx context.Context, n *sqlc.Note, opts PackOptions) (map[string]any, error) {
	if n == nil {
		return nil, errors.New("note: cannot pack a missing note")
	}

	createdAt, err := mid.ParseAID(n.ID)
	if err != nil {
		return nil, fmt.Errorf("note: read the creation time: %w", err)
	}

	author, err := p.author(ctx, n.UserID)
	if err != nil {
		return nil, err
	}
	if author == nil {
		return nil, fmt.Errorf("note: the author of the note %s is missing", n.ID)
	}

	packedUser, err := p.packedUser(ctx, author)
	if err != nil {
		return nil, err
	}

	snapshot, hasSnapshot, err := p.reactionSnapshot(ctx, n.ID)
	if err != nil {
		return nil, err
	}
	var reactions map[string]int
	var cachedPairs []string
	if hasSnapshot {
		reactions = snapshot.Reactions
		cachedPairs = snapshot.Pairs
	} else {
		reactions, err = decodeReactions(n.Reactions)
		if err != nil {
			return nil, err
		}
		cachedPairs = n.ReactionAndUserPairCache
	}
	reactions = convertReactions(reactions)

	reactionCount := 0
	for _, count := range reactions {
		reactionCount += count
	}

	// The custom emojis of the reactions of the note are the ones of another
	// instance: the emoji of the instance itself is known to the client
	// already, and the name of it holds the host of the instance, which the
	// rule of the upstream backend reads as the instance of the emoji.
	reactionEmojis, err := p.reactionEmojis(ctx, reactionEmojiNames(reactions), author)
	if err != nil {
		return nil, err
	}

	// The custom emojis of the text of the note are answered for a note of
	// another instance only: the client of the instance knows the emoji of
	// the instance itself.
	noteEmojis, err := p.noteEmojis(ctx, n, author)
	if err != nil {
		return nil, err
	}

	files, err := p.packFiles(ctx, n.FileIDs)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		"id":                 n.ID,
		"createdAt":          isoString(createdAt),
		"userId":             n.UserID,
		"user":               packedUser,
		"text":               n.Text,
		"cw":                 n.CW,
		"visibility":         string(n.Visibility),
		"localOnly":          n.LocalOnly,
		"reactionAcceptance": n.ReactionAcceptance,
		"renoteCount":        int(n.RenoteCount),
		"repliesCount":       int(n.RepliesCount),
		"reactionCount":      reactionCount,
		"reactions":          reactions,
		"reactionEmojis":     reactionEmojis,
		"fileIds":            stringSlice(n.FileIDs),
		"files":              files,
		"replyId":            n.ReplyID,
		"renoteId":           n.RenoteID,
		"isClosed":           n.IsClosed,
		"acceptedAnswerId":   n.AcceptedAnswerID,
	}
	if lottery, ok := p.lotteries[n.ID]; ok {
		lotteryView := map[string]any{
			"id":               lottery.ID,
			"state":            lottery.State,
			"winnerCount":      lottery.WinnerCount,
			"endsAt":           isoString(lottery.EndsAt.Time),
			"participantCount": p.lotteryCounts[lottery.ID],
			"beaconRound":      lottery.BeaconRound,
			"seedCommit":       lottery.SeedCommit,
		}
		if lottery.FrozenAt.Valid {
			lotteryView["frozenAt"] = isoString(lottery.FrozenAt.Time)
			lotteryView["participantsHash"] = lottery.ParticipantsHash
		}
		if lottery.DrawnAt.Valid {
			lotteryView["drawnAt"] = isoString(lottery.DrawnAt.Time)
			lotteryView["proof"] = json.RawMessage(lottery.Proof)
		}
		if lottery.CancelledAt.Valid {
			lotteryView["cancelledAt"] = isoString(lottery.CancelledAt.Time)
		}
		if p.me != nil {
			lotteryView["myParticipation"] = p.lotteryParticipation[lottery.ID] == "joined"
		}
		out["lottery"] = lotteryView
	}

	if noteEmojis != nil {
		out["emojis"] = noteEmojis
	}

	// The upstream backend writes the address of a note of another instance
	// in the vocabulary of the federation, and it writes nothing for a note
	// of this instance.
	if n.URI != nil && *n.URI != "" {
		out["uri"] = *n.URI
	}
	if n.URL != nil && *n.URL != "" {
		out["url"] = *n.URL
	}
	// The moment of the edit is written only for a note that was edited, so
	// that a note that never was looks the same as the notes of the upstream
	// backend, which holds no such field.
	if sqlc.HasMoment(n.UpdatedAt) {
		out["updatedAt"] = isoString(sqlc.Moment(n.UpdatedAt))
	}

	if n.Visibility == "specified" {
		out["visibleUserIds"] = stringSlice(n.VisibleUserIDs)
	}
	if len(n.Tags) > 0 {
		out["tags"] = stringSlice(n.Tags)
	}
	if len(n.Mentions) > 0 {
		out["mentions"] = stringSlice(n.Mentions)
	}
	if n.HasPoll {
		out["hasPoll"] = true
	}
	if n.ChannelID != nil {
		out["channelId"] = *n.ChannelID

		packedChannel, err := p.packChannel(ctx, *n.ChannelID)
		if err != nil {
			return nil, err
		}
		if packedChannel != nil {
			out["channel"] = packedChannel
		}
	}
	if opts.WithReactionAndUserPairCache {
		out["reactionAndUserPairCache"] = stringSlice(cachedPairs)
	}

	if opts.Detail {
		// The number of the clips that hold the note is written for a note
		// that is packed in full alone, the way the upstream backend writes
		// it: a timeline does not read it.
		out["clippedCount"] = int(n.ClippedCount)

		if n.ReplyID != nil {
			reply, err := p.note(ctx, *n.ReplyID)
			if err != nil {
				return nil, err
			}
			if reply == nil {
				out["reply"] = nil
			} else {
				packed, err := p.pack(ctx, reply, PackOptions{
					Detail:                       false,
					SkipHide:                     opts.SkipHide,
					WithReactionAndUserPairCache: opts.WithReactionAndUserPairCache,
				})
				if err != nil {
					return nil, err
				}
				out["reply"] = packed
			}
		}

		if n.RenoteID != nil {
			renote, err := p.note(ctx, *n.RenoteID)
			if err != nil {
				return nil, err
			}
			if renote == nil {
				out["renote"] = nil
			} else {
				packed, err := p.pack(ctx, renote, PackOptions{
					Detail:                       true,
					SkipHide:                     opts.SkipHide,
					WithReactionAndUserPairCache: opts.WithReactionAndUserPairCache,
				})
				if err != nil {
					return nil, err
				}
				out["renote"] = packed
			}
		}

		if n.HasPoll {
			poll, err := p.packPoll(ctx, n)
			if err != nil {
				return nil, err
			}
			out["poll"] = poll
		}

		if p.me != nil && len(reactions) > 0 {
			reaction, err := p.myReaction(ctx, n.ID)
			if err != nil {
				return nil, err
			}
			if reaction != "" {
				out["myReaction"] = reaction
			}
		}
	}

	// The visibility of a note follows the setting of its author.
	if out["visibility"] == "public" || out["visibility"] == "home" {
		if author.MakeNotesFollowersOnlyBefore != nil &&
			shouldHideNoteByTime(int(*author.MakeNotesFollowersOnlyBefore), createdAt, time.Now()) {
			out["visibility"] = "followers"
		}
	}

	if !opts.SkipHide {
		hidden, err := p.shouldHide(ctx, n, out)
		if err != nil {
			return nil, err
		}
		if hidden {
			hideNote(out)
		}
	}

	return out, nil
}

// author reads the author of a note.
func (p *packer) author(ctx context.Context, id string) (*sqlc.User, error) {
	if author, ok := p.authors[id]; ok {
		return author, nil
	}

	author, err := p.service.users.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	p.authors[id] = author
	return author, nil
}

// packedUser renders the author of a note.
func (p *packer) packedUser(ctx context.Context, author *sqlc.User) (map[string]any, error) {
	if packed, ok := p.users[author.ID]; ok {
		return packed, nil
	}

	packed, err := p.service.users.Pack(ctx, author, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     p.me,
		Cache:  p.userCache,
	})
	if err != nil {
		return nil, err
	}
	p.users[author.ID] = packed
	return packed, nil
}

// note reads a note of the batch, or the note itself when the batch does not
// hold it.
func (p *packer) note(ctx context.Context, id string) (*sqlc.Note, error) {
	if n, ok := p.notes[id]; ok {
		return n, nil
	}

	n, err := p.service.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	p.notes[id] = n
	return n, nil
}

// packChannel renders the channel a note belongs to.
//
// It returns nil when the channel does not exist, so that the field is left
// out of the packed note.
func (p *packer) packChannel(ctx context.Context, id string) (map[string]any, error) {
	if packed, ok := p.channels[id]; ok {
		return packed, nil
	}

	c, err := p.service.channelByID(ctx, id)
	if err != nil {
		return nil, err
	}

	var packed map[string]any
	if c != nil {
		var userID any
		if c.UserID != nil {
			userID = *c.UserID
		}

		packed = map[string]any{
			"id":                    c.ID,
			"name":                  c.Name,
			"color":                 c.Color,
			"isSensitive":           c.IsSensitive,
			"allowRenoteToExternal": c.AllowRenoteToExternal,
			"userId":                userID,
		}
	}
	p.channels[id] = packed
	return packed, nil
}

// packFiles renders the files of a note.
func (p *packer) packFiles(ctx context.Context, ids []string) ([]any, error) {
	if len(ids) == 0 {
		return []any{}, nil
	}

	if err := p.loadFiles(ctx, ids); err != nil {
		return nil, err
	}

	out := make([]any, 0, len(ids))
	for _, id := range ids {
		if packed := p.files[id]; packed != nil {
			out = append(out, packed)
		}
	}
	return out, nil
}

// packFiles renders the files of a note that is packed on its own.
func (s *Service) packFiles(ctx context.Context, ids []string) ([]any, error) {
	return s.newPacker(nil).packFiles(ctx, ids)
}

// packPoll renders the poll of a note.
func (p *packer) packPoll(ctx context.Context, n *sqlc.Note) (map[string]any, error) {
	poll, ok := p.polls[n.ID]
	if !ok {
		found, err := p.service.queries.PollOfNote(ctx, n.ID)
		if err != nil {
			return nil, fmt.Errorf("note: read the poll: %w", err)
		}
		poll = &found
		p.polls[n.ID] = poll
	}

	voted, err := p.pollVotes(ctx, n.ID)
	if err != nil {
		return nil, err
	}

	return packPollOf(poll, voted), nil
}

// packPoll renders the poll of a note that is packed on its own.
func (s *Service) packPoll(ctx context.Context, n *sqlc.Note, me *sqlc.User) (map[string]any, error) {
	return s.newPacker(me).packPoll(ctx, n)
}

// packPollOf renders a poll and the choices an account voted for.
func packPollOf(poll *sqlc.Poll, voted []int) map[string]any {
	choices := make([]any, 0, len(poll.Choices))
	for i, choice := range poll.Choices {
		votes := 0
		if i < len(poll.Votes) {
			votes = int(poll.Votes[i])
		}
		choices = append(choices, map[string]any{
			"text":    choice,
			"votes":   votes,
			"isVoted": false,
		})
	}

	// A poll that takes a single choice holds one vote per voter, so only the
	// first one counts.
	if !poll.Multiple && len(voted) > 1 {
		voted = voted[:1]
	}
	for _, choice := range voted {
		if choice >= 0 && choice < len(choices) {
			entry := choices[choice].(map[string]any)
			entry["isVoted"] = true
		}
	}

	var expiresAt any
	if sqlc.HasMoment(poll.ExpiresAt) {
		expiresAt = isoString(sqlc.Moment(poll.ExpiresAt))
	}

	return map[string]any{
		"multiple":  poll.Multiple,
		"expiresAt": expiresAt,
		"choices":   choices,
	}
}

// pollVotes returns the choices the viewer voted for.
func (p *packer) pollVotes(ctx context.Context, noteID string) ([]int, error) {
	if p.me == nil {
		return nil, nil
	}
	if voted, ok := p.votes[noteID]; ok {
		return voted, nil
	}

	choices, err := p.service.queries.PollVoteChoices(ctx, sqlc.PollVoteChoicesParams{
		NoteID: noteID,
		UserID: p.me.ID,
	})
	if err != nil {
		return nil, fmt.Errorf("note: read the votes: %w", err)
	}

	out := make([]int, 0, len(choices))
	for _, choice := range choices {
		out = append(out, int(choice))
	}

	p.votes[noteID] = out
	return out, nil
}

// myReaction returns the reaction the viewer gave to a note.
func (p *packer) myReaction(ctx context.Context, noteID string) (string, error) {
	if reaction, ok := p.reactions[noteID]; ok {
		return reaction, nil
	}
	if p.me == nil {
		return "", nil
	}

	reaction, err := p.service.queries.NoteReactionOf(ctx, sqlc.NoteReactionOfParams{
		NoteID: noteID,
		UserID: p.me.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		p.reactions[noteID] = ""
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("note: read the reaction: %w", err)
	}

	given := convertLegacyReaction(reaction.Reaction)
	p.reactions[noteID] = given
	return given, nil
}

// instanceOf returns the settings of the instance.
//
// It reads them once per packer: the batch of a timeline reads the setting
// that hides the notes of a visitor for every note of it, and it is one row.
func (p *packer) instanceOf(ctx context.Context) (*meta.Meta, error) {
	if p.instance != nil {
		return p.instance, nil
	}

	instance, err := meta.Load(ctx, p.service.pool)
	if err != nil {
		return nil, err
	}
	p.instance = instance
	return instance, nil
}

// follows reports whether the viewer follows the account.
func (p *packer) follows(ctx context.Context, userID string) (bool, error) {
	if following, ok := p.following[userID]; ok {
		return following, nil
	}

	following, err := p.service.queries.FollowingPairExists(ctx, sqlc.FollowingPairExistsParams{
		FollowerID: p.me.ID,
		FolloweeID: userID,
	})
	if err != nil {
		return false, fmt.Errorf("note: read the followings: %w", err)
	}

	p.following[userID] = following
	return following, nil
}

// shouldHide reports whether the caller may not see the content of the note.
//
// The rules are the ones of the upstream NoteEntityService.
func (p *packer) shouldHide(ctx context.Context, n *sqlc.Note, packed map[string]any) (bool, error) {
	me := p.me
	if me != nil && me.ID == n.UserID {
		return false, nil
	}

	author, ok := packed["user"].(map[string]any)
	if !ok {
		return false, nil
	}

	// A visitor may not read a note at all when the instance hides the
	// content of the visitors.
	if me == nil {
		instance, err := p.instanceOf(ctx)
		if err != nil {
			return false, err
		}
		if !notequery.VisitorMayRead(instance.UGCVisibilityForVisitor, n) {
			return true, nil
		}
	}

	if requireSignin, _ := author["requireSigninToViewContents"].(bool); requireSignin && me == nil {
		return true, nil
	}

	hiddenBefore := packedInt(author["makeNotesHiddenBefore"])
	if _, ok := author["makeNotesHiddenBefore"]; ok &&
		shouldHideNoteByTime(hiddenBefore, mustTime(packed["createdAt"]), time.Now()) {
		return true, nil
	}

	// The rules are read from the visibility of the packed note and not from
	// the column of the note: the setting of the author lowers the
	// visibility of a note of the past to "followers" after the note was
	// written, and the column still holds the visibility the note was
	// written with.
	switch visibility, _ := packed["visibility"].(string); visibility {
	case "specified":
		if me == nil {
			return true, nil
		}
		return !contains(n.VisibleUserIDs, me.ID), nil
	case "followers":
		if me == nil {
			return true, nil
		}
		// The upstream backend looks at the note that is replied to, which
		// only the detailed form holds.
		if reply, ok := packed["reply"].(map[string]any); ok {
			if replyUserID, _ := reply["userId"].(string); replyUserID == me.ID {
				return false, nil
			}
		}
		if contains(n.Mentions, me.ID) {
			return false, nil
		}

		following, err := p.follows(ctx, n.UserID)
		if err != nil {
			return false, err
		}
		return !following, nil
	default:
		return false, nil
	}
}

// hideNote removes the content of a note the caller may not see.
func hideNote(packed map[string]any) {
	delete(packed, "visibleUserIds")
	packed["fileIds"] = []string{}
	packed["files"] = []any{}
	packed["text"] = nil
	delete(packed, "poll")
	packed["cw"] = nil
	packed["isHidden"] = true
}

// decodeReactions reads the reactions of a note.
//
// The names are read as the row holds them. The row holds a local custom
// emoji without the host of the instance, and the changes that wait in the
// Redis hold the same name, so the host is written into the names only after
// the changes are merged (see upstream convertLegacyReactions, which reads
// mergeReactions() first): two names that read the same would otherwise be
// counted apart.
//
// The counts the row holds are read as they are, even a count of zero: the
// changes of the Redis may lower a count of one to zero, and the entry only
// leaves the answer once the changes are merged and read together (see
// convertReactions).
func decodeReactions(raw []byte) (map[string]int, error) {
	out := map[string]int{}
	if len(raw) == 0 {
		return out, nil
	}

	var stored map[string]int
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, fmt.Errorf("note: read the reactions: %w", err)
	}

	for reaction, count := range stored {
		out[reaction] += count
	}
	return out, nil
}

// convertReactions renders the names of the reactions the way the upstream
// backend does now.
//
// The rules are the ones of the upstream ReactionService.convertLegacyReactions:
// two names that read the same after the conversion are counted together, and
// a reaction that no account holds any more is not answered. The upstream
// backend leaves an entry behind when an account takes a reaction back, and
// the changes of the Redis may take the last one away, so the entries of a
// count of zero or less are left out here, after the merge, the way the
// upstream backend leaves them out after its merge.
func convertReactions(reactions map[string]int) map[string]int {
	out := make(map[string]int, len(reactions))
	for reaction, count := range reactions {
		if count <= 0 {
			continue
		}
		out[convertLegacyReaction(reaction)] += count
	}
	return out
}

// convertLegacyReaction renders the name of a reaction the way the upstream
// backend does now.
//
// The rules are the ones of the upstream ReactionService.convertLegacyReaction,
// which the package of the reactions holds; the note reads the reactions of a
// note through it, so that a client sees the host of a local custom emoji in
// the name and may answer the reaction.
func convertLegacyReaction(reaction string) string {
	return reactionpkg.ConvertLegacy(reaction)
}

// shouldHideNoteByTime reports whether a note is hidden by a time limit.
//
// A negative limit counts the seconds since the note was written, a positive
// limit is a moment in time.
func shouldHideNoteByTime(hiddenBefore int, createdAt, now time.Time) bool {
	if hiddenBefore <= 0 {
		elapsed := now.Sub(createdAt).Seconds()
		return elapsed >= float64(-hiddenBefore)
	}
	return createdAt.Unix() <= int64(hiddenBefore)
}

// VisibleToFederation reports whether another instance may read the note.
//
// The public federation surface serves the notes that are public or for the
// home timeline, unless they stay on the instance. The author may lower that
// visibility for the notes it wrote before a moment, and the rule is read here
// rather than at every route so that a note that the author hid cannot be read
// by its address after the setting changed.
func VisibleToFederation(n *sqlc.Note, author *sqlc.User, now time.Time) bool {
	if n == nil || author == nil || n.LocalOnly {
		return false
	}
	if n.Visibility != "public" && n.Visibility != "home" {
		return false
	}

	createdAt, err := mid.ParseAID(n.ID)
	if err != nil {
		return false
	}
	if author.MakeNotesHiddenBefore != nil &&
		shouldHideNoteByTime(int(*author.MakeNotesHiddenBefore), createdAt, now) {
		return false
	}
	if author.MakeNotesFollowersOnlyBefore != nil &&
		shouldHideNoteByTime(int(*author.MakeNotesFollowersOnlyBefore), createdAt, now) {
		return false
	}

	return true
}

// packedInt reads an integer field of a packed map.
//
// The packing writes an int into the map, and the JSON of the stream reads
// every number back as a float64. The field is read here rather than asserted
// at each call, because the assertion of one type fails on the other and the
// setting silently reads as zero.
func packedInt(value any) int {
	switch value := value.(type) {
	case int:
		return value
	case int32:
		return int(value)
	case int64:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}

// mustTime reads the creation time of a packed note.
func mustTime(value any) time.Time {
	text, _ := value.(string)
	parsed, _ := time.Parse("2006-01-02T15:04:05.000Z", text)
	return parsed
}

// isoString renders a time the way the JavaScript toISOString does.
func isoString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// momentOf returns the moment a column holds, and nothing when the column
// holds none.
//
// The rows of the tree hold their moments in the type of the driver, and the
// options of a note hold them as the moments of the language, which are
// nothing when they are not there.
func momentOf(column pgtype.Timestamptz) *time.Time {
	if !column.Valid {
		return nil
	}
	moment := column.Time
	return &moment
}

// stringSlice renders a list of strings, never as null.
func stringSlice(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// momentAt returns the moment a caller names, and nothing when the caller
// names none.
//
// The rows of the tree hold their moments in the type of the driver, and a
// column that holds no moment is a column that holds nothing.
func momentAt(moment *time.Time) pgtype.Timestamptz {
	if moment == nil {
		return pgtype.Timestamptz{}
	}
	return sqlc.At(*moment)
}
