/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"html/template"
	"net/http"
	"strings"
)

// serveEmbedPage answers with an embedded page of the instance.
//
// The upstream backend answers with the page of the embedded frontend, and it
// takes the header that keeps the page from being framed away, because the
// page of the embedded frontend is meant to be framed.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveEmbedPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Del("X-Frame-Options")

	rest := strings.TrimPrefix(r.URL.Path, "/embed/")
	parts := strings.SplitN(rest, "/", 3)

	switch {
	case len(parts) == 3 && parts[0] == "user-timeline":
		s.serveEmbedUserTimeline(w, r, parts[2])
	case len(parts) == 2 && parts[0] == "notes":
		s.serveEmbedNote(w, r, parts[1])
	default:
		s.renderEmbed(w, r, nil)
	}
}

// serveEmbedUserTimeline answers with the embedded page of the timeline of an
// account.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveEmbedUserTimeline(w http.ResponseWriter, r *http.Request, id string) {
	pool := s.pool()
	if pool == nil {
		s.renderEmbed(w, r, nil)
		return
	}

	accounts := s.deps.Users
	account, err := accounts.FindByID(r.Context(), id)
	if err != nil {
		s.describeError("look up the account of the embedded page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if account == nil || account.Host != nil {
		return
	}

	packed, err := accounts.Pack(r.Context(), account, user.PackOptions{Schema: user.SchemaLite})
	if err != nil {
		s.describeError("pack the account of the embedded page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	ctx, err := clientContext(map[string]any{"user": packed})
	if err != nil {
		s.describeError("render the object of the embedded page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.renderEmbed(w, r, &ctx)
}

// serveEmbedNote answers with the embedded page of a note.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveEmbedNote(w http.ResponseWriter, r *http.Request, id string) {
	pool := s.pool()
	if pool == nil {
		s.renderEmbed(w, r, nil)
		return
	}

	notes := s.deps.Notes
	found, err := notes.FindByID(r.Context(), id)
	if err != nil {
		s.describeError("look up the note of the embedded page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if found == nil {
		return
	}
	if found.Visibility == "specified" || found.Visibility == "followers" {
		return
	}
	if found.UserHost != nil {
		return
	}

	packed, err := notes.Pack(r.Context(), found, nil, note.PackOptions{Detail: true})
	if err != nil {
		s.describeError("pack the note of the embedded page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	ctx, err := clientContext(map[string]any{"note": packed})
	if err != nil {
		s.describeError("render the object of the embedded page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.renderEmbed(w, r, &ctx)
}

// renderEmbed answers with the page of the embedded frontend.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) renderEmbed(w http.ResponseWriter, r *http.Request, ctx *template.JS) {
	reqCtx := r.Context()

	page, err := s.page(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	settings, err := s.settings(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	page.Title = s.instanceName(settings)
	if ctx != nil {
		page.EmbedCtxJSON = *ctx
	}

	w.Header().Set("Cache-Control", "public, max-age=3600")

	body, err := render("baseEmbed", page)
	if err != nil {
		s.describeError("render the embedded page", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeHTML(w, r, body)
}

// serveInfoCardPage answers with the card of the information of the instance.
//
// The card is the page that a service of the web shows when it shows a link
// to the instance, and it holds the name and the description of the instance.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveInfoCardPage(w http.ResponseWriter, r *http.Request) {
	reqCtx := r.Context()

	w.Header().Del("X-Frame-Options")

	settings, err := s.settings(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	name := s.instanceName(settings)
	if settings.Name == nil || *settings.Name == "" {
		name = s.instanceURL()
	}

	var out strings.Builder
	out.WriteString("<!DOCTYPE html>")
	out.WriteString(comment)
	out.WriteString("<html><head>")
	out.WriteString(`<meta charset="UTF-8" />`)
	out.WriteString(`<meta name="application-name" content="` + appinfo.Name + `" />`)
	out.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1.0" />`)
	out.WriteString("<title>" + template.HTMLEscapeString(name) + "</title>")
	out.WriteString(`<link rel="stylesheet" href="/static-assets/misc/info-card.css" />`)
	out.WriteString("</head><body>")
	out.WriteString(`<a id="a" href="` + template.HTMLEscapeString(s.instanceURL()) + `" target="_blank" rel="noopener noreferrer">`)
	out.WriteString(`<header id="banner"`)
	if settings.BannerURL != nil && *settings.BannerURL != "" {
		out.WriteString(` style="background-image: url(` + template.HTMLEscapeString(*settings.BannerURL) + `);"`)
	}
	out.WriteString(">")
	out.WriteString(`<div id="title">` + template.HTMLEscapeString(name) + "</div>")
	out.WriteString("</header></a>")
	out.WriteString(`<div id="content"><div id="description">`)
	if settings.Description != nil {
		out.WriteString(template.HTMLEscapeString(*settings.Description))
	}
	out.WriteString("</div></div></body></html>")

	s.writeHTML(w, r, out.String())
}

const toolPageHead = `<!DOCTYPE html><html lang="en"><head>` +
	`<meta charset="UTF-8" />` +
	`<meta name="viewport" content="width=device-width, initial-scale=1" />` +
	`<meta name="application-name" content="` + appinfo.Name + `" />` +
	`<link rel="stylesheet" href="/static-assets/misc/tools.css" />`

// serveBiosPage answers with the tool that repairs the state of the browser.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveBiosPage(w http.ResponseWriter, r *http.Request) {
	reqCtx := r.Context()

	page, err := s.page(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	body := toolPageHead +
		`<title>Repair tool · ` + appinfo.Name + `</title></head><body>` +
		`<header><a href="/">` + appinfo.Name + `</a> <small>` + template.HTMLEscapeString(page.Data.Version) + `</small></header>` +
		`<main><h1>Repair tool</h1>
		<p>Local storage can contain sign-in tokens. Keep the values private.</p>
		<button id="ls">Edit local storage</button><div id="content"></div></main>` +
		`<script src="/static-assets/misc/bios.js"></script></body></html>`

	s.writeHTML(w, r, body)
}

// serveCliPage answers with the simple client of the instance.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveCliPage(w http.ResponseWriter, r *http.Request) {
	reqCtx := r.Context()

	page, err := s.page(reqCtx)
	if err != nil {
		s.describeError("read the settings of the instance", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	body := toolPageHead +
		`<title>Simple client · ` + appinfo.Name + `</title></head><body>` +
		`<header><a href="/">` + appinfo.Name + `</a> <small>` + template.HTMLEscapeString(page.Data.Version) + `</small></header>` +
		`<main><h1>Simple client</h1>
		<div id="form"><label for="text">New note</label>
		<textarea id="text" rows="4"></textarea><button id="submit">Post</button></div>
		<div id="tl"></div></main>` +
		`<script src="/static-assets/misc/cli.js"></script></body></html>`

	s.writeHTML(w, r, body)
}

// serveFlushPage answers with the page that clears the preferences and the
// cache of the browser.
//
// The upstream backend asks the browser to clear its data only when the
// request of the page comes from the instance itself over HTTPS, because the
// header of the browser is allowed only there.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) serveFlushPage(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" {
		if s.originIsSecureAndLocal(origin) {
			w.Header().Set("Clear-Site-Data", `"*"`)
		}
	}
	w.Header().Set("Set-Cookie", "http-flush-failed=1; Path=/flush; Max-Age=60")

	body := toolPageHead +
		`<title>Clear preferences and cache · ` + appinfo.Name + `</title></head><body>` +
		`<header><a href="/">` + appinfo.Name + `</a></header>` +
		`<main><h1>Clear preferences and cache</h1>
		<div id="msg" role="log"></div></main>` +
		`<script src="/static-assets/misc/flush.js"></script></body></html>`

	s.writeHTML(w, r, body)
}

// originIsSecureAndLocal reports whether the given origin is the address of
// the instance itself over HTTPS.
//
// The upstream backend sends the header that clears the data of the browser
// only when the request comes from the instance itself over HTTPS, because
// the browser refuses the header otherwise.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) originIsSecureAndLocal(origin string) bool {
	rest, ok := strings.CutPrefix(origin, "https://")
	if !ok {
		return false
	}
	host, _, _ := strings.Cut(rest, "/")
	if s.cfg == nil {
		return false
	}
	return strings.EqualFold(host, s.cfg.Host)
}
