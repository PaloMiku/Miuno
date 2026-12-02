/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/blog"
	notecore "github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The handlers of the documents of the federation.
//
// The upstream backend serves the documents of the notes, of the accounts and
// of the other objects of the instance with the service of the server of
// ActivityPub.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts

// followCollectionPageSize is the number of the accounts of one page of the
// collections of the followers and of the accounts that are followed.
const followCollectionPageSize = 10

// pageOfFollows returns the accounts of one page of a collection and the
// cursor of the next page.
//
// The query reads one account more than the page holds, so that the extra
// account tells whether there is a next page. The extra account is not part
// of the page, and the cursor is the relation of the last account of the page,
// which is the column the query orders and filters the relations by.
func pageOfFollows(accounts []followedAccount) ([]followedAccount, string) {
	if len(accounts) <= followCollectionPageSize {
		return accounts, ""
	}

	page := accounts[:followCollectionPageSize]
	return page, page[len(page)-1].RelationID
}

// serveNote answers with the document of a note of the instance.
//
// The upstream backend answers with the status of a request that is not
// allowed when the instance does not federate, with the status of a request
// for something that is not there when the note does not exist or when it may
// not be read by the other instances, and it sends the caller to the note of
// the other instance when the note belongs to one.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveNote(w http.ResponseWriter, r *http.Request) {
	s.writeVaryAccept(w)

	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	note, err := s.findNote(r.Context(), noteIDOf(r))
	if err != nil {
		s.logger.Error("look up the note of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// The upstream backend serves only the notes that the other instances may
	// read, and it leaves out the notes that stay on the instance.
	if note == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	visible, err := s.federationVisible(r.Context(), note)
	if err != nil {
		s.logger.Error("read the visibility of the note of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if !visible {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// The upstream backend sends the caller to the note of the other instance
	// when the note belongs to one, because the other instance knows the note
	// better. It redirects with the status of a temporary move, because the
	// note may come back to this instance.
	//
	// Source: packages/backend/src/server/ActivityPubServerService.ts
	if note.UserHost != nil && *note.UserHost != "" {
		if note.URI == nil || *note.URI == "" || s.isSelfHost(note.UserHost) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, *note.URI, http.StatusFound)
		return
	}

	shape, err := s.noteOf(r.Context(), note)
	if err != nil {
		s.logger.Error("render the note of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	document, err := s.renderer.RenderNote(shape)
	if err != nil {
		s.logger.Error("render the note of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeDocument(w, r, s.renderer.AddContext(document))
}

// serveNoteActivity answers with the activity of the creation of a note of the
// instance.
//
// The upstream backend serves only the notes of the instance itself, because
// the activity of a note of another instance belongs to the other instance.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveNoteActivity(w http.ResponseWriter, r *http.Request) {
	s.writeVaryAccept(w)

	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	note, err := s.findNote(r.Context(), noteIDOf(r))
	if err != nil {
		s.logger.Error("look up the note of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if note == nil || note.UserHost != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	visible, err := s.federationVisible(r.Context(), note)
	if err != nil {
		s.logger.Error("read the visibility of the note of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if !visible {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	shape, err := s.noteOf(r.Context(), note)
	if err != nil {
		s.logger.Error("render the note of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	activity, err := s.packActivity(r, note, shape)
	if err != nil {
		s.logger.Error("render the activity of the note of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeDocument(w, r, s.renderer.AddContext(activity))
}

// packActivity builds the activity of the creation of a note.
//
// The upstream backend builds the activity of the creation of a note, and it
// builds the activity of the announcement of a note when the note renotes
// another one and holds nothing of its own.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) packActivity(r *http.Request, row *sqlc.Note, note *activitypub.Note) (activitypub.IObject, error) {
	// The upstream backend announces the note only when it renotes another
	// note and holds nothing of its own, because a note that holds something
	// of its own is a new note that quotes another one.
	if isPureRenote(row) {
		renote, err := s.findNote(r.Context(), *row.RenoteID)
		if err != nil {
			return nil, err
		}
		if renote == nil {
			return nil, errors.New("federation: the renoted note is not there")
		}

		uri := instanceURL(s.cfg) + "/notes/" + renote.ID
		if renote.URI != nil && *renote.URI != "" {
			uri = *renote.URI
		}

		return s.renderer.RenderAnnounce(uri, note)
	}

	document, err := s.renderer.RenderNote(note)
	if err != nil {
		return nil, err
	}
	return s.renderer.RenderCreate(document, note), nil
}

// isPureRenote reports whether the note renotes another note and holds
// nothing of its own.
//
// The rules are the ones of the upstream misc/is-renote, which the upstream
// backend uses to tell a note that announces another note from a note that
// holds something of its own.
//
// Source: packages/backend/src/misc/is-renote.ts
func isPureRenote(note *sqlc.Note) bool {
	if note == nil || note.RenoteID == nil {
		return false
	}
	if note.Text != nil || note.CW != nil || note.ReplyID != nil || note.HasPoll {
		return false
	}
	return len(note.FileIDs) == 0
}

// serveUser answers with the document of an account of the instance.
//
// The upstream backend answers with the status of a request that is not
// allowed when the instance does not federate, with the status of a request
// for something that is not there when the account does not exist, and it
// sends the caller to the account of the other instance when the account
// belongs to one.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveUser(w http.ResponseWriter, r *http.Request) {
	s.writeVaryAccept(w)

	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	account, err := s.findUser(r.Context(), userIDOf(r))
	if err != nil {
		s.logger.Error("look up the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeAccount(w, r, account)
}

// serveAcctPath answers with the document of the account that the address of
// the page of it names.
//
// The framework of the port cannot name a part of a path of a route, so the
// route is served by the prefix that the addresses of the pages of the
// accounts begin with, and the name of the account is read out of the path of
// the request.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveAcctPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	acct := strings.TrimPrefix(r.URL.Path, "/")
	if acct == "" {
		http.NotFound(w, r)
		return
	}

	s.serveAcct(w, r, acct)
}

// serveAcct answers with the document of the account that the address names.
//
// The upstream backend answers with the document of the account of the
// instance, and it asks for the address of the account with the name of it
// and with the name of the instance of it.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveAcct(w http.ResponseWriter, r *http.Request, acct string) {
	s.writeVaryAccept(w)

	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	acct = strings.TrimPrefix(acct, "@")

	username, host := splitAcct(acct)
	if username == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	var (
		account *sqlc.User
		err     error
	)

	if host == "" || s.isSelfHost(&host) {
		account, err = s.findUserByUsername(r.Context(), username)
	} else {
		account, err = s.findRemoteUserByUsername(r.Context(), username, host)
	}
	if err != nil {
		s.logger.Error("look up the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeAccount(w, r, account)
}

// writeAccount answers with the document of an account.
//
// The upstream backend sends the caller to the account of the other instance
// when the account belongs to one, and it answers with the document of the
// account of the instance itself otherwise.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) writeAccount(w http.ResponseWriter, r *http.Request, account *sqlc.User) {
	if account == nil || account.IsSuspended {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// The upstream backend sends the caller to the account of the other
	// instance when the account belongs to one, and it redirects with the
	// status of a permanent move, because the address of the account of the
	// other instance does not change.
	//
	// Source: packages/backend/src/server/ActivityPubServerService.ts
	if !account.IsLocal() {
		if account.URI == nil || *account.URI == "" || s.isSelfHost(account.Host) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, *account.URI, http.StatusMovedPermanently)
		return
	}

	shape, err := s.localUserOf(r.Context(), account)
	if err != nil {
		s.logger.Error("render the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if shape == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	document, err := s.renderer.RenderPerson(shape)
	if err != nil {
		s.logger.Error("render the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeDocument(w, r, s.renderer.AddContext(document))
}

// servePublicKey answers with the key of an account of the instance.
//
// The upstream backend serves the key of the account of the instance only,
// and it answers with the status of a request that is not allowed when the
// account belongs to another instance.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) servePublicKey(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	account, err := s.findLocalUser(r.Context(), r.PathValue("user"))
	if err != nil {
		s.logger.Error("look up the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if account == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	shape, err := s.localUserOf(r.Context(), account)
	if err != nil {
		s.logger.Error("render the key of the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if shape == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	s.writeDocument(w, r, s.renderer.AddContext(s.renderer.RenderKey(shape, "#main-key")))
}

// serveEmoji answers with the document of an emoji of the instance.
//
// The upstream backend serves the emoji of the instance only, and it answers
// with the status of a request for something that is not there when the
// emoji does not exist or when it stays on the instance.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveEmoji(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	emoji, err := s.findEmoji(r.Context(), r.PathValue("emoji"))
	if err != nil {
		s.logger.Error("look up the emoji of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if emoji == nil || emoji.LocalOnly {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	shape := emojiOf(emoji)
	s.writeDocument(w, r, s.renderer.AddContext(s.renderer.RenderEmoji(&shape)))
}

// serveLike answers with the document of a reaction of the instance.
//
// The upstream backend answers with the status of a request for something that
// is not there when the reaction does not exist or when the note of it does
// not exist.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveLike(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	reaction, err := s.findReaction(r.Context(), r.PathValue("like"))
	if err != nil {
		s.logger.Error("look up the reaction of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if reaction == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	note, err := s.findNote(r.Context(), reaction.NoteID)
	if err != nil {
		s.logger.Error("look up the note of the reaction of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if note == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	visible, err := s.federationVisible(r.Context(), note)
	if err != nil {
		s.logger.Error("read the visibility of the note of the reaction of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if !visible {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	uri := instanceURL(s.cfg) + "/notes/" + note.ID
	if note.URI != nil && *note.URI != "" {
		uri = *note.URI
	}

	document := s.renderer.RenderLike(reaction.ID, reaction.UserID, reaction.NoteID, uri, reaction.Reaction)
	s.attachEmojiTag(r.Context(), document, reaction.Reaction)
	s.writeDocument(w, r, s.renderer.AddContext(document))
}

// serveFollow answers with the document of the following of an account of the
// instance of an account of another instance.
//
// The upstream backend answers with the status of a request for something that
// is not there when the follower or the followee does not exist.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveFollow(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	follower, err := s.findLocalUser(r.Context(), r.PathValue("follower"))
	if err != nil {
		s.logger.Error("look up the follower of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	followee, err := s.findRemoteUser(r.Context(), r.PathValue("followee"))
	if err != nil {
		s.logger.Error("look up the followee of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if follower == nil || followee == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	s.writeFollow(w, r, follower, followee, "")
}

// serveFollowRequest answers with the document of the following of an account
// of the instance of an account of another instance, before the following is
// finished.
//
// The upstream backend answers with the status of a request for something that
// is not there when the request does not exist.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveFollowRequest(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	request, err := s.findFollowRequest(r.Context(), r.PathValue("followRequestId"))
	if err != nil {
		s.logger.Error("look up the request of the following of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if request == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	follower, err := s.findLocalUser(r.Context(), request.FollowerID)
	if err != nil {
		s.logger.Error("look up the follower of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	followee, err := s.findRemoteUser(r.Context(), request.FolloweeID)
	if err != nil {
		s.logger.Error("look up the followee of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if follower == nil || followee == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	requestID := textOf(request.RequestID)
	if requestID == "" {
		requestID = request.ID
	}

	s.writeFollow(w, r, follower, followee, requestID)
}

// writeFollow answers with the document of the following.
//
// The upstream backend writes the address of the account that follows and the
// address of the account that is followed into the document of it.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) writeFollow(w http.ResponseWriter, r *http.Request, follower, followee *sqlc.User, requestID string) {
	followerURI := instanceURL(s.cfg) + "/users/" + follower.ID
	followeeURI := ""
	if followee.URI != nil {
		followeeURI = *followee.URI
	}

	document := s.renderer.RenderFollow(follower.ID, followerURI, followee.ID, followeeURI, requestID)
	s.writeDocument(w, r, s.renderer.AddContext(document))
}

// serveOutbox answers with the collection of the notes of an account of the
// instance.
//
// The upstream backend answers with the index of the collection, and it
// answers with a page of it when the caller asks for one.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveOutbox(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	account, err := s.findLocalUser(r.Context(), r.PathValue("user"))
	if err != nil {
		s.logger.Error("look up the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if account == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	query := r.URL.Query()
	sinceID := query.Get("since_id")
	untilID := query.Get("until_id")

	// The upstream backend refuses a request that asks for two ranges at
	// once, because it cannot serve them both.
	if (sinceID != "") && (untilID != "") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	partOf := instanceURL(s.cfg) + "/users/" + account.ID + "/outbox"
	total := int(account.NotesCount)
	blogAvailable := s.deps != nil && s.deps.Blog != nil && !account.IsSuspended && !account.IsDeleted
	if blogAvailable {
		count, err := s.deps.Blog.OutboxCount(r.Context(), account.ID)
		if err != nil {
			s.logger.Error("count the articles of the outbox", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		total += count
	}

	if query.Get("page") != "true" {
		document := s.renderer.RenderOrderedCollection(
			partOf,
			total,
			partOf+"?page=true",
			partOf+"?page=true&since_id=000000000000000000000000",
			nil,
		)
		s.writeDocument(w, r, s.renderer.AddContext(document))
		return
	}

	notes, err := s.notesOfUser(r.Context(), account.ID, 20, sinceID, untilID)
	if err != nil {
		s.logger.Error("read the notes of the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	now := time.Now()
	type outboxEntry struct {
		id   string
		note *sqlc.Note
		post *blog.Post
	}
	visible := make([]outboxEntry, 0, len(notes))
	for _, note := range notes {
		if notecore.VisibleToFederation(note, account, now) {
			visible = append(visible, outboxEntry{id: note.ID, note: note})
		}
	}
	if blogAvailable {
		posts, err := s.deps.Blog.OutboxPage(r.Context(), account.ID, sinceID, untilID, 20)
		if err != nil {
			s.logger.Error("read the articles of the outbox", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		for i := range posts {
			if posts[i].OutboxID != nil {
				visible = append(visible, outboxEntry{id: *posts[i].OutboxID, post: &posts[i]})
			}
		}
	}
	sort.Slice(visible, func(i, j int) bool { return visible[i].id > visible[j].id })
	if len(visible) > 20 {
		if sinceID != "" {
			visible = visible[len(visible)-20:]
		} else {
			visible = visible[:20]
		}
	}

	activities := make([]activitypub.IObject, 0, len(visible))
	for _, entry := range visible {
		if entry.post != nil {
			activities = append(activities, s.renderer.RenderBlogCreate(entry.post))
			continue
		}
		shape, err := s.noteOf(r.Context(), entry.note)
		if err != nil {
			s.logger.Error("render the note of the account of the request", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		activity, err := s.packActivity(r, entry.note, shape)
		if err != nil {
			s.logger.Error("render the activity of the note of the account of the request", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		activities = append(activities, activity)
	}

	var prev, next string
	if len(visible) > 0 {
		prev = partOf + "?page=true&since_id=" + visible[0].id
		next = partOf + "?page=true&until_id=" + visible[len(visible)-1].id
	}

	document := s.renderer.RenderOrderedCollectionPage(
		partOf+"?page=true",
		total,
		activities,
		partOf,
		prev,
		next,
	)
	s.writeDocument(w, r, s.renderer.AddContext(document))
}

// serveFollowers answers with the collection of the followers of an account of
// the instance.
//
// The upstream backend answers with the status of a request that is not
// allowed when the followers of the account are not for everybody, and it
// answers with a page of the collection when the caller asks for one.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveFollowers(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	account, err := s.findLocalUser(r.Context(), r.PathValue("user"))
	if err != nil {
		s.logger.Error("look up the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if account == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	visibility, err := s.followersVisibilityOf(r.Context(), account.ID)
	if err != nil {
		s.logger.Error("read the visibility of the followers of the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// The upstream backend refuses the collection when the followers of the
	// account are not for everybody, and it lets the other instances keep the
	// answer for a while.
	if visibility == "private" || visibility == "followers" {
		w.Header().Set("Cache-Control", "public, max-age=30")
		w.WriteHeader(http.StatusForbidden)
		return
	}

	partOf := instanceURL(s.cfg) + "/users/" + account.ID + "/followers"

	if r.URL.Query().Get("page") != "true" {
		document := s.renderer.RenderOrderedCollection(
			partOf,
			int(account.FollowersCount),
			partOf+"?page=true",
			"",
			nil,
		)
		s.writeDocument(w, r, s.renderer.AddContext(document))
		return
	}

	users, err := s.followersOf(r.Context(), account.ID, followCollectionPageSize, r.URL.Query().Get("cursor"))
	if err != nil {
		s.logger.Error("read the followers of the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	page, cursor := pageOfFollows(users)

	items := make([]any, 0, len(page))
	for _, user := range page {
		items = append(items, s.renderer.RenderFollowUser(user.ID, textOf(user.Host), textOf(user.URI)))
	}

	var next string
	if cursor != "" {
		next = partOf + "?page=true&cursor=" + cursor
	}

	document := s.renderer.RenderOrderedCollectionPage(
		partOf+"?page=true",
		int(account.FollowersCount),
		items,
		partOf,
		"",
		next,
	)
	s.writeDocument(w, r, s.renderer.AddContext(document))
}

// serveFollowing answers with the collection of the accounts that an account
// of the instance follows.
//
// The upstream backend answers with the status of a request that is not
// allowed when the accounts that are followed are not for everybody, and it
// answers with a page of the collection when the caller asks for one.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveFollowing(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	account, err := s.findLocalUser(r.Context(), r.PathValue("user"))
	if err != nil {
		s.logger.Error("look up the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if account == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	visibility, err := s.followingVisibilityOf(r.Context(), account.ID)
	if err != nil {
		s.logger.Error("read the visibility of the accounts that are followed by the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if visibility == "private" || visibility == "followers" {
		w.Header().Set("Cache-Control", "public, max-age=30")
		w.WriteHeader(http.StatusForbidden)
		return
	}

	partOf := instanceURL(s.cfg) + "/users/" + account.ID + "/following"

	if r.URL.Query().Get("page") != "true" {
		document := s.renderer.RenderOrderedCollection(
			partOf,
			int(account.FollowingCount),
			partOf+"?page=true",
			"",
			nil,
		)
		s.writeDocument(w, r, s.renderer.AddContext(document))
		return
	}

	users, err := s.followingOf(r.Context(), account.ID, followCollectionPageSize, r.URL.Query().Get("cursor"))
	if err != nil {
		s.logger.Error("read the accounts that are followed by the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	page, cursor := pageOfFollows(users)

	items := make([]any, 0, len(page))
	for _, user := range page {
		items = append(items, s.renderer.RenderFollowUser(user.ID, textOf(user.Host), textOf(user.URI)))
	}

	var next string
	if cursor != "" {
		next = partOf + "?page=true&cursor=" + cursor
	}

	document := s.renderer.RenderOrderedCollectionPage(
		partOf+"?page=true",
		int(account.FollowingCount),
		items,
		partOf,
		"",
		next,
	)
	s.writeDocument(w, r, s.renderer.AddContext(document))
}

// serveFeatured answers with the collection of the notes that an account of
// the instance pinned.
//
// The upstream backend serves the notes that the other instances may read
// only.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) serveFeatured(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}

	account, err := s.findLocalUser(r.Context(), r.PathValue("user"))
	if err != nil {
		s.logger.Error("look up the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if account == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	notes, err := s.pinnedNotesOf(r.Context(), account.ID)
	if err != nil {
		s.logger.Error("read the pinned notes of the account of the request", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	items := make([]activitypub.IObject, 0, len(notes))
	for _, note := range notes {
		if !notecore.VisibleToFederation(note, account, time.Now()) {
			continue
		}
		shape, err := s.noteOf(r.Context(), note)
		if err != nil {
			s.logger.Error("render the pinned note of the account of the request", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		document, err := s.renderer.RenderNote(shape)
		if err != nil {
			s.logger.Error("render the pinned note of the account of the request", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		items = append(items, document)
	}

	partOf := instanceURL(s.cfg) + "/users/" + account.ID + "/collections/featured"
	collection := s.renderer.RenderOrderedCollection(partOf, len(items), "", "", items)
	s.writeDocument(w, r, s.renderer.AddContext(collection))
}

// federationVisible reports whether the other instances may read the note.
//
// The upstream backend serves the notes that are public or that are for the
// home timeline of the author of them, and it leaves out the notes that stay
// on the instance. The settings of the author may lower or hide the notes it
// wrote before a moment, so the rule reads the author as well.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) federationVisible(ctx context.Context, note *sqlc.Note) (bool, error) {
	if note == nil {
		return false, nil
	}
	author, err := s.findUser(ctx, note.UserID)
	if err != nil {
		return false, err
	}
	return notecore.VisibleToFederation(note, author, time.Now()), nil
}

// splitAcct reads the name of an account and the instance of it out of the
// address of it.
//
// The rules are the ones of the upstream misc/acct, which reads the name out
// of the part that lies before the first sign of the address, and which reads
// the instance out of the part that lies between the first sign and the
// second one.
func splitAcct(acct string) (string, string) {
	acct = strings.TrimPrefix(acct, "@")

	first := strings.IndexByte(acct, '@')
	if first < 0 {
		return acct, ""
	}

	host := acct[first+1:]
	if second := strings.IndexByte(host, '@'); second >= 0 {
		host = host[:second]
	}

	return acct[:first], host
}
