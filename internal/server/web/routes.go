/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/announcement"
	"github.com/PaloMiku/miuno/internal/core/channel"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/notesummary"
)

// Register is the routes of the pages of the instance.
//
// The upstream backend registers the pages of it on the router of the web
// Register adds the routes of the pages of the instance to the given router.
//
// The upstream backend registers the pages of it on the router of the web
// framework of the instance, and the port registers them on the same router
// as the rest of the routes of the instance.
//
// The routes whose paths the documents of the federation share are left out
// of the registration, because the server of the port serves them with one
// handler that asks the caller with the header `Accept` of the request.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) Register(mux Mux) {
	mux.HandleFunc("GET "+blogAuthorPath+"{username}", s.serveBlogAuthorPage)
	mux.HandleFunc("GET "+blogAuthorPath+"{username}"+blogFeedSuffix, s.serveBlogAuthorFeed)
	mux.HandleFunc("GET "+blogPostPath+"{slug}", s.serveBlogPostPage)

	// The page of a play.

	// The page of a channel.
	mux.HandleFunc("GET /channels/{channel}", s.serveChannelPage)

	// The page of an announcement of the instance.
	mux.HandleFunc("GET /announcements/{announcementId}", s.serveAnnouncementPage)

	// The page of the tags, which no crawler may index.
	mux.HandleFunc("GET /tags/{tag}", func(w http.ResponseWriter, r *http.Request) {
		s.renderBase(w, r, true)
	})
	mux.HandleFunc("GET /user-tags/{tag}", func(w http.ResponseWriter, r *http.Request) {
		s.renderBase(w, r, true)
	})

	// The embedded pages of the instance.
	mux.HandlePrefix("/embed/", http.HandlerFunc(s.serveEmbedPage))

	// The page of the card of the information of the instance.
	mux.HandleFunc("GET /_info_card_", s.serveInfoCardPage)

	// The pages of the tools of the instance.
	mux.HandleFunc("GET /bios", s.serveBiosPage)
	mux.HandleFunc("GET /cli", s.serveCliPage)
	mux.HandleFunc("GET /flush", s.serveFlushPage)

	// The answer of a service that signed an account in.
	mux.HandleFunc("GET /oauth/{provider}/callback", s.serveOAuthCallback)

	// The exchange of the ticket that the answer of the service wrote for the
	// page that finishes the sign in.
	mux.HandleFunc("POST /oauth/ticket", s.serveOAuthTicket)
}

// Mux is the router that the pages of the instance are registered on.
//
// The framework of the port names the parts of the paths of the routes with
// braces, and it accepts a brace only where a whole part of the path lies.
type Mux interface {
	// HandleFunc registers a handler for the given pattern.
	HandleFunc(pattern string, handler http.HandlerFunc)

	// HandlePrefix registers a handler for the paths that begin with the
	// given prefix.
	HandlePrefix(prefix string, handler http.Handler)
}

// serveUserPage answers with the page of an account.
//
// The upstream backend answers with the page of the account when the account
// is there and when the instance lets the visitors see it, and it answers
// with the base page of the instance otherwise, because the account may be
// one of another instance and because a moderator has to be able to look at
// it with the API.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveUserPage(w http.ResponseWriter, r *http.Request) {
	reqCtx := r.Context()

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	// The address of the page of an account holds the name of the account and
	// the name of the instance of it, and it may hold the name of a part of
	// the page after them.
	acct, sub := splitUserPath(r.URL.Path)

	username, host := user.ParseAcct(acct)
	if username == "" {
		s.renderBase(w, r, false)
		return
	}

	pool := s.pool()
	if pool == nil {
		s.renderBase(w, r, false)
		return
	}

	accounts := s.deps.Users
	account, err := accounts.FindByUsernameAndHost(r.Context(), username, host)
	if err != nil {
		s.describeError("look up the account of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// The upstream backend looks the account up in the database of the
	// instance and answers with the base page of the instance when the
	// account is not there. It does not ask the other instance for the
	// account, because the page of an account of another instance is of no
	// use to a visitor.
	if account == nil || account.IsSuspended {
		s.renderBase(w, r, false)
		return
	}

	settings, err := s.settings(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// The upstream backend hides the accounts of the other instances from the
	// visitors when the instance lets them see only the accounts of this
	// instance, and it hides every account of them when the instance lets
	// them see nothing.
	if !s.visibleToVisitor(settings, account) {
		s.renderBase(w, r, false)
		return
	}

	profile, err := accounts.Profile(r.Context(), account.ID)
	if err != nil {
		s.describeError("read the profile of the account", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if profile == nil {
		s.renderBase(w, r, false)
		return
	}

	packed, err := accounts.Pack(r.Context(), account, user.PackOptions{Schema: user.SchemaDetailed})
	if err != nil {
		s.describeError("pack the account of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	view := profileView{
		NoCrawle:          profile.NoCrawle,
		PreventAiLearning: profile.PreventAiLearning,
		Description:       stringOrEmpty(profile.Description),
		Fields:            jsonFields(profile.Fields),
	}
	if profile.URL != nil {
		view.URL = *profile.URL
	}

	page, err := s.page(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	name, _ := packed["name"].(string)
	packedUsername, _ := packed["username"].(string)
	packedHost, _ := packed["host"].(string)

	title := titleOfUser(name, packedUsername, packedHost)
	page.Title = title + " | " + page.Data.InstanceName
	page.Desc = stringOf(packed, "description")
	page.HasDesc = true
	if avatar, _ := packed["avatarUrl"].(string); avatar != "" {
		page.Img = avatar
	}
	page.MetaBlock = userMetaBlock(packed, &view, s.instanceURL(), page.Data.FederationEnabled, sub, meLinks(view.Fields))
	page.OGBlock = userOGBlock(packed, title, s.instanceURL())

	ctx, err := clientContext(map[string]any{"user": packed})
	if err != nil {
		s.describeError("render the object of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	page.ClientCtxJSON = ctx

	s.writeRobots(w, &view)

	body, err := render("base", page)
	if err != nil {
		s.describeError("render the page of the account", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeBaseHTML(w, r, body)
}

// serveNotePage answers with the page of a note.
//
// The upstream backend answers with the page of the note when the note may be
// read by a visitor, and it answers with the base page of the instance
// otherwise.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveNotePage(w http.ResponseWriter, r *http.Request) {
	reqCtx := r.Context()

	pool := s.pool()
	if pool == nil {
		s.renderBase(w, r, false)
		return
	}

	notes := s.deps.Notes
	found, err := notes.FindByID(reqCtx, noteIDOf(r))
	if err != nil {
		s.describeError("look up the note of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if found == nil || (found.Visibility != "public" && found.Visibility != "home") {
		s.renderBase(w, r, false)
		return
	}

	settings, err := s.settings(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	accounts := s.deps.Users
	author, err := accounts.FindByID(r.Context(), found.UserID)
	if err != nil {
		s.describeError("look up the author of the note", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if author == nil {
		s.renderBase(w, r, false)
		return
	}

	// The upstream backend hides the notes of an account that asks for a
	// sign in to read them.
	if author.RequireSigninToViewContents {
		s.renderBase(w, r, false)
		return
	}

	if !s.noteVisibleToVisitor(settings, found) {
		s.renderBase(w, r, false)
		return
	}

	// The page is rendered on the client from this object. The detail of the
	// note is what carries its poll, which a visitor may read without an
	// account, so the whole note is packed.
	packed, err := notes.Pack(r.Context(), found, nil, note.PackOptions{Detail: true})
	if err != nil {
		s.describeError("pack the note of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	profile, err := accounts.Profile(r.Context(), found.UserID)
	if err != nil {
		s.describeError("read the profile of the author", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if profile == nil {
		s.renderBase(w, r, false)
		return
	}

	view := profileView{
		NoCrawle:          profile.NoCrawle,
		PreventAiLearning: profile.PreventAiLearning,
		Description:       stringOrEmpty(profile.Description),
	}

	page, err := s.page(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	packedAuthor := objectOf(packed, "user")
	name, _ := packedAuthor["name"].(string)
	username, _ := packedAuthor["username"].(string)
	host, _ := packedAuthor["host"].(string)

	title := titleOfUser(name, username, host)
	summary := notesummary.Summary(packed)

	page.Title = title + " | " + page.Data.InstanceName
	page.Desc = summary
	page.HasDesc = true
	if avatar, _ := packedAuthor["avatarUrl"].(string); avatar != "" {
		page.Img = avatar
	}
	page.MetaBlock = noteMetaBlock(packed, &view, s.instanceURL(), page.Data.FederationEnabled)
	page.OGBlock = noteOGBlock(packed, title, summary, s.instanceURL())

	ctx, err := clientContext(map[string]any{"note": packed})
	if err != nil {
		s.describeError("render the object of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	page.ClientCtxJSON = ctx

	s.writeRobots(w, &view)

	body, err := render("base", page)
	if err != nil {
		s.describeError("render the page of the note", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeBaseHTML(w, r, body)
}

// serveChannelPage answers with the page of a channel.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveChannelPage(w http.ResponseWriter, r *http.Request) {
	reqCtx := r.Context()

	pool := s.pool()
	if pool == nil {
		s.renderBase(w, r, false)
		return
	}

	channels := s.deps.Channels
	found, err := channels.FindByID(r.Context(), r.PathValue("channel"))
	if err != nil {
		s.describeError("look up the channel of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if found == nil {
		s.renderBase(w, r, false)
		return
	}

	packed, err := channels.Pack(r.Context(), found, channel.PackOptions{})
	if err != nil {
		s.describeError("pack the channel of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	page, err := s.page(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	name, _ := packed["name"].(string)
	description, _ := packed["description"].(string)

	page.Title = name + " | " + page.Data.InstanceName
	page.Desc = description
	page.HasDesc = description != ""
	page.OGBlock = channelOGBlock(packed, s.instanceURL())

	body, err := render("base", page)
	if err != nil {
		s.describeError("render the page of the channel", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeBaseHTML(w, r, body)
}

// serveAnnouncementPage answers with the page of an announcement of the
// instance.
//
// The upstream backend answers with the page of the announcement when the
// announcement is one of the instance, and it answers with the base page of
// the instance otherwise.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveAnnouncementPage(w http.ResponseWriter, r *http.Request) {
	reqCtx := r.Context()

	pool := s.pool()
	if pool == nil {
		s.renderBase(w, r, false)
		return
	}

	announcements := s.deps.Announcements
	found, err := announcements.FindByID(r.Context(), r.PathValue("announcementId"))
	if err != nil {
		s.describeError("look up the announcement of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if found == nil || found.UserID != nil {
		s.renderBase(w, r, false)
		return
	}

	packed, err := announcements.Pack(r.Context(), found, announcement.PackOptions{})
	if err != nil {
		s.describeError("pack the announcement of the page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	page, err := s.page(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	title, _ := packed["title"].(string)
	text, _ := packed["text"].(string)
	description := text
	if len(description) > 100 {
		description = description[:100] + "…"
	}

	page.Title = title + " | " + page.Data.InstanceName
	page.Desc = description
	page.HasDesc = true
	page.MetaBlock = announcementMetaBlock()
	page.OGBlock = announcementOGBlock(packed, description, s.instanceURL())

	body, err := render("base", page)
	if err != nil {
		s.describeError("render the page of the announcement", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeBaseHTML(w, r, body)
}

// writeRobots tells the crawlers that they may not learn from the account.
//
// The upstream backend writes the headers when the account asks for it.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) writeRobots(w http.ResponseWriter, view *profileView) {
	if !view.PreventAiLearning {
		return
	}
	w.Header().Set("X-Robots-Tag", "noimageai")
	w.Header().Add("X-Robots-Tag", "noai")
}

// visibleToVisitor reports whether a visitor may see the account.
//
// The rules are the ones of the upstream setting ugcVisibilityForVisitor.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) visibleToVisitor(settings *meta.Meta, account *sqlc.User) bool {
	switch settings.UGCVisibilityForVisitor {
	case "none":
		return false
	case "local":
		return account.Host == nil || *account.Host == ""
	default:
		return true
	}
}

// noteVisibleToVisitor reports whether a visitor may see the note.
//
// The rules are the ones of the upstream setting ugcVisibilityForVisitor.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) noteVisibleToVisitor(settings *meta.Meta, found *sqlc.Note) bool {
	switch settings.UGCVisibilityForVisitor {
	case "none":
		return false
	case "local":
		return found.UserHost == nil || *found.UserHost == ""
	default:
		return true
	}
}

// splitUserPath splits the address of the page of an account into the
// address of the account and the name of the part of the page.
//
// The upstream backend registers the route of the page of an account with the
// name of the account and with an optional part of the path after it.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func splitUserPath(path string) (acct string, sub string) {
	trimmed := strings.TrimPrefix(path, "/@")

	parts := strings.SplitN(trimmed, "/", 2)
	acct = parts[0]
	if len(parts) > 1 {
		sub = parts[1]
	}

	return acct, sub
}

// stringOrEmpty reads a text out of a pointer to a text.
func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// jsonFields reads the fields of the profile of an account.
//
// The fields of the profile of an account are a list of objects, and the
// upstream backend reads them out of the profile as they are.
func jsonFields(raw []byte) []any {
	if len(raw) == 0 {
		return []any{}
	}
	fields := []any{}
	if err := decodeJSON(raw, &fields); err != nil {
		return []any{}
	}
	return fields
}

// errNoDatabase reports that the instance holds no database.
var errNoDatabase = errors.New("web: the instance holds no database")
