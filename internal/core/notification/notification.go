/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package notification keeps the notifications of the accounts.
//
// The upstream backend keeps the notifications of a user in a stream of Redis
// and the moment the user read them in a key of its own. Both outlive the
// process of the backend. This port keeps both in the database of the
// instance, so that the notifications of an account survive a restart of it,
// and keeps the rules of the upstream NotificationService.
package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/role"
	"github.com/PaloMiku/miuno/internal/core/sw"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/notificationstore"
	"github.com/PaloMiku/miuno/internal/stream"
)

// NotePacker packs the note that a notification points at.
//
// The upstream backend packs the note with the NotificationEntityService, which
// uses the packing of the notes. The port takes the packer from the outside,
// so that the package of the notes does not have to know the package of the
// notifications.
type NotePacker interface {
	// PackNote packs the note for the viewer.
	PackNote(ctx context.Context, noteID string, me *sqlc.User) (map[string]any, error)
	// PackNotes packs a page of notes in one batch, by identifier.
	PackNotes(ctx context.Context, noteIDs []string, me *sqlc.User) (map[string]map[string]any, error)
}

// pushTimeout is the time the messages of the browser may take.
//
// The rules are the ones of the upstream PushNotificationService, which lets
// the service of the push answer in its own time.
const pushTimeout = 30 * time.Second

// The number of times a notification is written again when the identifier of
// it is already there.
//
// The upstream backend mints another identifier when its stream refuses the
// one it has, and it does it as often as it takes.
const writeAttempts = 8

// ReceiveConfig tells which notifications an account wants to receive.
//
// The rules are the ones of the upstream notification settings.
type ReceiveConfig struct {
	// Type is the kind of the rule: `all`, `never`, or a relation-based filter.
	Type string
}

// Service keeps the notifications of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	store   *notificationstore.Store
}

// NewService returns a Service that works on the given pool and queries.
//
// The service keeps its notifications in the store of the instance, so that
// every part of the backend sees the same ones.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	maxCount := 0
	if cfg != nil {
		maxCount = cfg.PerUserNotificationsMaxCount
	}

	return &Service{
		queries: queries,
		pool:    pool,
		cfg:     cfg,
		store:   notificationstore.NewStore(pool, maxCount),
	}
}

// SetNotePacker sets the packer of the notes that the notifications point at.
//
// The upstream backend packs the notes of the notifications with the
// NotificationEntityService, which uses the packing of the notes. The port
// takes the packer from the outside, so that the package of the notes does not
// have to know the package of the notifications.
func SetNotePacker(pool *db.Pool, packer NotePacker) {
	packerMu.Lock()
	defer packerMu.Unlock()

	notePacker[pool] = packer
}

// currentNotePacker returns the packer of the notes of the instance of the
// pool.
func currentNotePacker(pool *db.Pool) NotePacker {
	packerMu.RLock()
	defer packerMu.RUnlock()

	return notePacker[pool]
}

// Create makes a notification for an account.
//
// The rules are the ones of the upstream NotificationService. The notification
// is not made when the account does not want the notifications of that kind,
// when it muted the account that caused it, or when the account caused it
// itself.
func (s *Service) Create(ctx context.Context, notifieeID string, n sqlc.Notification) error {
	return s.create(ctx, notifieeID, n, false)
}

// CreateIdempotent uses the notification ID as a delivery key. It lets durable
// outbox workers retry after a process crash without creating duplicate items.
func (s *Service) CreateIdempotent(ctx context.Context, notifieeID string, n sqlc.Notification) error {
	return s.create(ctx, notifieeID, n, true)
}

func (s *Service) create(ctx context.Context, notifieeID string, n sqlc.Notification, idempotent bool) error {
	if notifieeID == "" {
		return nil
	}

	accepted, err := s.accepts(ctx, notifieeID, n)
	if err != nil {
		return err
	}
	if !accepted {
		return nil
	}

	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	if n.ID == "" {
		n.ID = mid.AID(n.CreatedAt)
	}

	// The upstream backend mints another identifier when its stream refuses
	// the one it has, and it does it as often as it takes.
	for attempt := 0; attempt < writeAttempts; attempt++ {
		err = s.store.Append(ctx, notifieeID, n)
		if !errors.Is(err, notificationstore.ErrDuplicate) {
			break
		}
		if idempotent {
			return nil
		}
		n.ID = mid.AID(n.CreatedAt)
	}
	if err != nil {
		return err
	}

	packed, err := s.Pack(ctx, n, &sqlc.User{ID: notifieeID})
	if err != nil {
		return err
	}
	if packed == nil {
		return nil
	}

	s.publishMain(notifieeID, "notification", packed)

	// The upstream backend sends the notification to the browsers of the
	// account as well. The message goes to the browsers in the background,
	// for the service of the push may be slow.
	s.push(ctx, notifieeID, sw.KindNotification, packed)

	// The upstream backend tells the connections of the account that it has an
	// unread notification, unless the notification was read in the meantime.
	// The test notification is told at once.
	delay := 2 * time.Second
	if n.Type == "test" {
		delay = 0
	}
	background := context.WithoutCancel(ctx)
	time.AfterFunc(delay, func() {
		ctx, cancel := context.WithTimeout(background, pushTimeout)
		defer cancel()

		read, ok, err := s.store.LatestRead(ctx, notifieeID)
		if err != nil {
			return
		}
		if ok && read >= n.ID {
			return
		}
		s.publishMain(notifieeID, "unreadNotification", packed)
	})

	return nil
}

// push sends a message to the browsers of an account.
//
// The rules are the ones of the upstream NotificationService, which sends the
// notifications of the accounts and the news that they read them all to the
// browsers of the accounts.
//
// The message goes to the browsers in the background, and the failure of it
// stops nothing, for the browsers are the ears of the accounts and not their
// mouths.
func (s *Service) push(ctx context.Context, userID, kind string, body any) {
	subscriptions := sw.NewService(s.pool, s.queries, s.cfg)

	go func() {
		// The message of the browser outlives the request that caused it.
		background, cancel := context.WithTimeout(context.WithoutCancel(ctx), pushTimeout)
		defer cancel()

		// A message that is lost is a silence to the account, which cannot
		// tell the message it never heard from the message that was never
		// sent, so the loss is a notice in the log.
		if err := subscriptions.Push(background, userID, kind, body); err != nil {
			slog.Default().Warn("the message of the browser was not sent", "user", userID, "kind", kind, "error", err)
		}
	}()
}

// ReadAll marks the notifications of an account as read.
//
// The rules are the ones of the upstream NotificationService. The event is
// only sent when the account had notifications that it did not read yet, or
// when the caller asks for it.
func (s *Service) ReadAll(ctx context.Context, userID string, force bool) error {
	latest, ok, err := s.store.Latest(ctx, userID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}

	previous, had, err := s.store.LatestRead(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.store.MarkRead(ctx, userID, latest.ID); err != nil {
		return err
	}

	if force || !had || previous < latest.ID {
		s.publishMain(userID, "readAllNotifications", nil)
		s.push(ctx, userID, sw.KindReadAllNotifications, nil)
	}

	return nil
}

// FlushAll throws the notifications of an account away.
func (s *Service) FlushAll(ctx context.Context, userID string) error {
	if err := s.store.Flush(ctx, userID); err != nil {
		return err
	}
	s.publishMain(userID, "notificationFlushed", nil)
	return nil
}

// ListOptions describes a request for a list of notifications.
type ListOptions struct {
	// SinceID is the identifier of the newest notification of the list.
	SinceID *string
	// UntilID is the identifier of the oldest notification of the list.
	UntilID *string
	// Limit is the number of notifications the list holds.
	Limit int
	// IncludeTypes keeps only the notifications of those kinds.
	IncludeTypes []string
	// ExcludeTypes throws the notifications of those kinds away.
	ExcludeTypes []string
}

// GetNotifications returns the notifications of an account.
//
// The rules are the ones of the upstream NotificationService. The list holds
// the notifications of the oldest to the newest when only a starting point is
// given, and from the newest to the oldest otherwise. The kinds that are
// filtered out do not shorten the list: the next page is read instead.
func (s *Service) GetNotifications(ctx context.Context, userID string, opts ListOptions) ([]sqlc.Notification, error) {
	sinceID := opts.SinceID
	untilID := opts.UntilID
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	muted, err := user.NewService(s.pool, s.queries, s.cfg).HardMutedEmojis(ctx, userID)
	if err != nil {
		return nil, err
	}

	for {
		page, err := s.store.Page(ctx, userID, sinceID, untilID, limit)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return nil, nil
		}

		filtered := filterTypes(page, opts.IncludeTypes, opts.ExcludeTypes)
		filtered = filterHardMutedNotifications(filtered, muted)
		if len(filtered) != 0 {
			return filtered, nil
		}

		// The filter threw every notification of the page away, so the page
		// after it is read.
		last := page[len(page)-1]
		if sinceID != nil && untilID == nil {
			id := last.ID
			sinceID = &id
		} else {
			id := last.ID
			untilID = &id
		}
	}
}

// filterTypes keeps the notifications of the kinds the caller wants.
//
// The rules are the ones of the upstream NotificationService: the wanted kinds
// win over the unwanted ones.
func filterTypes(notifications []sqlc.Notification, includeTypes, excludeTypes []string) []sqlc.Notification {
	out := make([]sqlc.Notification, 0, len(notifications))

	for _, n := range notifications {
		if len(includeTypes) > 0 {
			if !contains(includeTypes, n.Type) {
				continue
			}
			out = append(out, n)
			continue
		}
		if len(excludeTypes) > 0 && contains(excludeTypes, n.Type) {
			continue
		}
		out = append(out, n)
	}

	return out
}

// contains reports whether the list holds the value.
func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// Pack renders a notification.
//
// The rules are the ones of the upstream NotificationEntityService. A
// notification whose notifier is gone or suspended, or that the account
// muted, is left out.
func (s *Service) Pack(ctx context.Context, n sqlc.Notification, me *sqlc.User) (map[string]any, error) {
	return s.packOne(ctx, n, me, nil)
}

// batch holds what the packing of a page of notifications shares.
//
// The accounts that caused the notifications, their packed form, the accounts
// the viewer muted and the notes of the page are read once for the page rather
// than once per notification.
type batch struct {
	novelComments   map[string]sqlc.NovelNotificationCommentsRow
	notifiers       map[string]*sqlc.User
	packedNotifiers map[string]map[string]any
	muted           map[string]bool
	// notes holds the packed notes of the page, and notesRead tells whether
	// the packer of the notes was there to read them; a page without the
	// packer leaves its note notifications out.
	notes     map[string]map[string]any
	notesRead bool
	// hardMuted holds the emojis of reactions the viewer hard-muted.
	hardMuted     emoji.MuteSet
	hardMutedRead bool
}

// hardMutedSet reads the emojis of reactions the viewer hard-muted once for
// the page.
func (s *Service) hardMutedSet(ctx context.Context, me *sqlc.User, page *batch) (emoji.MuteSet, error) {
	if page != nil && page.hardMutedRead {
		return page.hardMuted, nil
	}
	if me == nil {
		if page != nil {
			page.hardMuted = emoji.MuteSet{}
			page.hardMutedRead = true
		}
		return emoji.MuteSet{}, nil
	}

	set, err := user.NewService(s.pool, s.queries, s.cfg).HardMutedEmojis(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if page != nil {
		page.hardMuted = set
		page.hardMutedRead = true
	}
	return set, nil
}

// filterHardMutedNotifications removes reaction notifications the viewer
// hard-muted.
func filterHardMutedNotifications(notifications []sqlc.Notification, muted emoji.MuteSet) []sqlc.Notification {
	if len(muted) == 0 {
		return notifications
	}
	out := make([]sqlc.Notification, 0, len(notifications))
	for _, n := range notifications {
		switch n.Type {
		case "reaction":
			if muted.Muted(n.Reaction) {
				continue
			}
			out = append(out, n)
		case "reaction:grouped":
			reactions := make([]sqlc.NotificationReaction, 0, len(n.Reactions))
			for _, r := range n.Reactions {
				if !muted.Muted(r.Reaction) {
					reactions = append(reactions, r)
				}
			}
			if len(reactions) == 0 {
				continue
			}
			n.Reactions = reactions
			out = append(out, n)
		default:
			out = append(out, n)
		}
	}
	return out
}

// PackMany renders the notifications of an account.
//
// The rules are the ones of the upstream NotificationEntityService. The
// notifications whose notifier is gone or suspended, or that the account
// muted, are left out.
func (s *Service) PackMany(ctx context.Context, notifications []sqlc.Notification, me *sqlc.User) ([]map[string]any, error) {
	if len(notifications) == 0 {
		return []map[string]any{}, nil
	}

	var commentIDs []string
	notifierIDs := make([]string, 0, len(notifications))
	for _, n := range notifications {
		if n.NovelCommentID != "" {
			commentIDs = append(commentIDs, n.NovelCommentID)
		}
		if n.HasNotifier() {
			notifierIDs = append(notifierIDs, n.NotifierID)
		}
	}

	users := user.NewService(s.pool, s.queries, s.cfg)
	found, err := users.FindByIDs(ctx, notifierIDs)
	if err != nil {
		return nil, err
	}
	packedAccounts, err := users.PackMany(ctx, found, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	page := &batch{
		notifiers:       make(map[string]*sqlc.User, len(found)),
		packedNotifiers: make(map[string]map[string]any, len(found)),
	}
	for i, account := range found {
		page.notifiers[account.ID] = account
		page.packedNotifiers[account.ID] = packedAccounts[i]
	}

	page.muted, err = s.mutedNotifiers(ctx, me)
	if err != nil {
		return nil, err
	}

	if len(commentIDs) > 0 {
		page.novelComments, err = s.novelComments(ctx, commentIDs, me)
		if err != nil {
			return nil, err
		}
	}

	noteIDs := make([]string, 0, len(notifications))
	seen := make(map[string]bool, len(notifications))
	for _, n := range notifications {
		if !noteTypes[n.Type] || n.NoteID == "" || seen[n.NoteID] {
			continue
		}
		seen[n.NoteID] = true
		noteIDs = append(noteIDs, n.NoteID)
	}
	if len(noteIDs) > 0 {
		if packer := currentNotePacker(s.pool); packer != nil {
			page.notes, err = packer.PackNotes(ctx, noteIDs, me)
			if err != nil {
				return nil, err
			}
			page.notesRead = true
		}
	}

	out := make([]map[string]any, 0, len(notifications))
	for _, n := range notifications {
		packed, err := s.packOne(ctx, n, me, page)
		if err != nil {
			return nil, err
		}
		if packed == nil {
			continue
		}
		out = append(out, packed)
	}

	return out, nil
}

// Resolve content at read time so deleted comments and private chapters stay private.
func (s *Service) novelComments(ctx context.Context, ids []string, me *sqlc.User) (map[string]sqlc.NovelNotificationCommentsRow, error) {
	if me == nil {
		return nil, nil
	}
	rows, err := s.queries.NovelNotificationComments(ctx, sqlc.NovelNotificationCommentsParams{Viewer: me.ID, IDs: ids})
	if err != nil {
		return nil, fmt.Errorf("notification: load novel comments: %w", err)
	}
	out := make(map[string]sqlc.NovelNotificationCommentsRow, len(rows))
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}

// packOne renders one notification.
//
// A page of notifications hands what it read for the whole page; a notification
// packed on its own reads the account that caused it and its note itself.
func (s *Service) packOne(ctx context.Context, n sqlc.Notification, me *sqlc.User, page *batch) (map[string]any, error) {
	users := user.NewService(s.pool, s.queries, s.cfg)

	var notifier *sqlc.User
	if n.HasNotifier() {
		if page != nil {
			notifier = page.notifiers[n.NotifierID]
		} else {
			found, err := users.FindByID(ctx, n.NotifierID)
			if err != nil {
				return nil, err
			}
			notifier = found
		}
		// The notifier is gone or suspended, so the notification is left out.
		if notifier == nil || notifier.IsSuspended {
			return nil, nil
		}

		muted := page != nil && page.muted[n.NotifierID]
		if page == nil {
			mutedNow, err := s.isMuted(ctx, me.ID, n.NotifierID)
			if err != nil {
				return nil, err
			}
			muted = mutedNow
		}
		if muted {
			return nil, nil
		}
	}

	out := map[string]any{
		"id":        n.ID,
		"createdAt": isoString(n.CreatedAt),
		"type":      n.Type,
	}

	if n.HasNotifier() {
		out["userId"] = n.NotifierID

		var packed map[string]any
		if page != nil {
			packed = page.packedNotifiers[n.NotifierID]
		}
		if packed == nil {
			var err error
			packed, err = users.Pack(ctx, notifier, user.PackOptions{
				Schema: user.SchemaLite,
				Me:     me,
			})
			if err != nil {
				return nil, err
			}
		}
		out["user"] = packed
	}

	if noteTypes[n.Type] && n.NoteID != "" {
		packed, err := s.packedNote(ctx, n.NoteID, me, page)
		if err != nil {
			return nil, err
		}
		// The note is gone, so the notification is left out.
		if packed == nil {
			return nil, nil
		}
		out["note"] = packed
	}

	if n.Type == "scheduledNotePostFailed" {
		packer := currentNoteDraftPacker(s.pool)
		if packer == nil || n.NoteDraftID == "" {
			return nil, nil
		}
		packed, err := packer.PackDraft(ctx, n.NoteDraftID, me)
		if err != nil {
			return nil, err
		}
		if packed == nil {
			return nil, nil
		}
		out["noteDraft"] = packed
	}

	if n.Type == "chatRoomInvitationReceived" {
		packer := currentChatInvitationPacker(s.pool)
		if packer == nil || n.InvitationID == "" {
			return nil, nil
		}
		packed, err := packer.PackInvitation(ctx, n.InvitationID, me)
		if err != nil {
			return nil, err
		}
		if packed == nil {
			return nil, nil
		}
		out["invitation"] = packed
	}

	if n.Type == "reaction" {
		muted, err := s.hardMutedSet(ctx, me, page)
		if err != nil {
			return nil, err
		}
		if muted.Muted(n.Reaction) {
			return nil, nil
		}
	}

	switch n.Type {
	case "reaction":
		out["reaction"] = n.Reaction
	case "followRequestAccepted":
		out["message"] = n.Message
	case "achievementEarned":
		out["achievement"] = n.Achievement
	case "roleAssigned":
		// The upstream implementation renders the role that the account
		// holds now.
		roles := role.NewService(s.pool, s.queries, s.cfg)

		target, err := roles.Find(ctx, n.RoleID)
		if err != nil {
			return nil, err
		}
		if target != nil {
			packed, err := roles.Pack(ctx, target)
			if err != nil {
				return nil, err
			}
			out["role"] = packed
		}
	case "exportCompleted":
		out["exportedEntity"] = n.ExportedEntity
		out["fileId"] = n.FileID
	case "novelCommentReply", "novelCommentLike":
		var comments map[string]sqlc.NovelNotificationCommentsRow
		if page != nil {
			comments = page.novelComments
		} else {
			var err error
			comments, err = s.novelComments(ctx, []string{n.NovelCommentID}, me)
			if err != nil {
				return nil, err
			}
		}
		comment, ok := comments[n.NovelCommentID]
		if !ok || comment.ReaderID == "" {
			return nil, nil
		}
		query := url.Values{"discussion": {comment.Kind}, "comment": {comment.ID}}
		if comment.ParagraphIndex != nil {
			query.Set("paragraph", strconv.Itoa(int(*comment.ParagraphIndex)))
		}
		out["readerUrl"] = "/novels/" + url.PathEscape(comment.ReaderID) + "?" + query.Encode()
		out["bookTitle"] = comment.Title
		out["excerpt"] = comment.Excerpt
	case "app":
		out["body"] = n.CustomBody
		out["header"] = n.CustomHeader
		out["icon"] = n.CustomIcon
	case "reaction:grouped":
		reactions, err := s.packReactions(ctx, n, me, page)
		if err != nil {
			return nil, err
		}
		// Every account of the group is gone, so the notification is left out.
		if len(reactions) == 0 {
			return nil, nil
		}
		out["reactions"] = reactions
	case "renote:grouped":
		accounts, err := s.packGroupUsers(ctx, n, me)
		if err != nil {
			return nil, err
		}
		// Every account of the group is gone, so the notification is left out.
		if len(accounts) == 0 {
			return nil, nil
		}
		out["users"] = accounts
	}

	return out, nil
}

// packedNote answers with the packed form of the note of a notification.
//
// A page of notifications hands the notes it read together; a notification
// packed on its own reads its note from the packer of the instance.
func (s *Service) packedNote(ctx context.Context, noteID string, me *sqlc.User, page *batch) (map[string]any, error) {
	if page == nil {
		packer := currentNotePacker(s.pool)
		if packer == nil {
			return nil, nil
		}
		return packer.PackNote(ctx, noteID, me)
	}

	if !page.notesRead {
		return nil, nil
	}
	return page.notes[noteID], nil
}

// packReactions renders the reactions of a grouped reaction notification.
func (s *Service) packReactions(ctx context.Context, n sqlc.Notification, me *sqlc.User, page *batch) ([]any, error) {
	muted, err := s.hardMutedSet(ctx, me, page)
	if err != nil {
		return nil, err
	}

	users := user.NewService(s.pool, s.queries, s.cfg)

	ids := make([]string, 0, len(n.Reactions))
	for _, r := range n.Reactions {
		ids = append(ids, r.UserID)
	}
	accounts, err := users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	packed, err := users.PackMany(ctx, accounts, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]map[string]any, len(accounts))
	for i, account := range accounts {
		byID[account.ID] = packed[i]
	}

	out := make([]any, 0, len(n.Reactions))
	for _, r := range n.Reactions {
		if muted.Muted(r.Reaction) {
			continue
		}
		account, ok := byID[r.UserID]
		if !ok {
			continue
		}
		out = append(out, map[string]any{
			"user":     account,
			"reaction": r.Reaction,
		})
	}

	return out, nil
}

// packGroupUsers renders the accounts of a grouped renote notification.
func (s *Service) packGroupUsers(ctx context.Context, n sqlc.Notification, me *sqlc.User) ([]any, error) {
	users := user.NewService(s.pool, s.queries, s.cfg)

	accounts, err := users.FindByIDs(ctx, n.UserIDs)
	if err != nil {
		return nil, err
	}
	packed, err := users.PackMany(ctx, accounts, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]map[string]any, len(accounts))
	for i, account := range accounts {
		byID[account.ID] = packed[i]
	}

	out := make([]any, 0, len(n.UserIDs))
	for _, id := range n.UserIDs {
		account, ok := byID[id]
		if !ok {
			continue
		}
		out = append(out, account)
	}

	return out, nil
}

// accepts reports whether the account wants the notification.
//
// The rules are the ones of the upstream NotificationService.
func (s *Service) accepts(ctx context.Context, notifieeID string, n sqlc.Notification) (bool, error) {
	if s.pool == nil {
		return true, nil
	}

	profile, err := user.NewService(s.pool, s.queries, s.cfg).Profile(ctx, notifieeID)
	if err != nil {
		return false, err
	}
	if profile == nil {
		return false, nil
	}

	rule := receiveRule(profile.NotificationRecieveConfig, n.Type)

	if rule.Type == "never" {
		return false, nil
	}

	if n.Type == "reaction" {
		mutedEmojis, err := emoji.DecodeMuteSet(profile.HardMutedEmojis)
		if err != nil {
			return false, err
		}
		if mutedEmojis.Muted(n.Reaction) {
			return false, nil
		}
	}

	hardMuted, err := s.isHardMutedNotification(ctx, notifieeID, profile.HardMutedWords, n)
	if err != nil {
		return false, err
	}
	if hardMuted {
		return false, nil
	}

	if !n.HasNotifier() {
		return true, nil
	}

	if notifieeID == n.NotifierID {
		return false, nil
	}

	muted, err := s.isMuted(ctx, notifieeID, n.NotifierID)
	if err != nil {
		return false, err
	}
	if muted {
		return false, nil
	}

	switch rule.Type {
	case "following":
		following, err := s.isFollowing(ctx, notifieeID, n.NotifierID)
		if err != nil {
			return false, err
		}
		return following, nil
	case "follower":
		following, err := s.isFollowing(ctx, n.NotifierID, notifieeID)
		if err != nil {
			return false, err
		}
		return following, nil
	case "mutualFollow":
		following, err := s.isFollowing(ctx, notifieeID, n.NotifierID)
		if err != nil {
			return false, err
		}
		if !following {
			return false, nil
		}
		follower, err := s.isFollowing(ctx, n.NotifierID, notifieeID)
		if err != nil {
			return false, err
		}
		return follower, nil
	case "followingOrFollower":
		following, err := s.isFollowing(ctx, notifieeID, n.NotifierID)
		if err != nil {
			return false, err
		}
		if following {
			return true, nil
		}
		follower, err := s.isFollowing(ctx, n.NotifierID, notifieeID)
		if err != nil {
			return false, err
		}
		return follower, nil
	}

	return true, nil
}

// receiveRule returns the rule of a kind of the notification settings.
//
// A broken setting does not stop the notifications, the way the upstream
// implementation does not stop them either.
func receiveRule(raw []byte, kind string) ReceiveConfig {
	if len(raw) == 0 {
		return ReceiveConfig{}
	}

	var settings map[string]ReceiveConfig
	if err := json.Unmarshal(raw, &settings); err != nil {
		return ReceiveConfig{}
	}

	rule := settings[kind]
	if rule.Type == "list" {
		return ReceiveConfig{Type: "never"}
	}
	return rule
}

// isMuted reports whether an account muted another one.
func (s *Service) isMuted(ctx context.Context, muterID, muteeID string) (bool, error) {
	muted, err := s.queries.MutingExists(ctx, sqlc.MutingExistsParams{
		MuterID: muterID,
		MuteeID: muteeID,
	})
	if err != nil {
		return false, fmt.Errorf("notification: read the mute: %w", err)
	}
	return muted, nil
}

// mutedNotifiers returns the accounts the viewer muted.
func (s *Service) mutedNotifiers(ctx context.Context, me *sqlc.User) (map[string]bool, error) {
	out := map[string]bool{}
	if me == nil {
		return out, nil
	}

	rows, err := s.queries.NotificationMutedNotifiers(ctx, me.ID)
	if err != nil {
		return nil, fmt.Errorf("notification: read the mutes: %w", err)
	}

	for _, id := range rows {
		out[id] = true
	}
	return out, nil
}

// isFollowing reports whether an account follows another one.
func (s *Service) isFollowing(ctx context.Context, followerID, followeeID string) (bool, error) {
	following, err := s.queries.FollowingExists(ctx, sqlc.FollowingExistsParams{
		FollowerID: followerID,
		FolloweeID: followeeID,
	})
	if err != nil {
		return false, fmt.Errorf("notification: read the following: %w", err)
	}
	return following, nil
}

// publishMain announces an event of the main channel to an account.
func (s *Service) publishMain(userID, eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   eventType,
			Body:   body,
		},
	})
}

// isoString renders a time the way the JavaScript toISOString does.
func isoString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}
