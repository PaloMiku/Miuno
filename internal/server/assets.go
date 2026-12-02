/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"errors"
	"net/http"

	"github.com/PaloMiku/miuno/internal/assets"
	"github.com/PaloMiku/miuno/internal/frontend"
)

// The paths of the static files of the instance.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which names the paths of the static files the same way. The frontend of the
// upstream backend asks for them by name, so the port does not change them.
//
// The paths themselves live in the package `assets`, which serves the trees of
// the files of the instance.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
const (
	// fluentEmojiPath is the path of the pictures of the emoji of Fluent.
	fluentEmojiPath = "/fluent-emoji/"

	// twemojiPath is the path of the pictures of the emoji of Twemoji.
	twemojiPath = "/twemoji/"
)

// serveAssets registers the paths of the static files of the instance.
//
// The rules are the ones of the ClientServerService of the upstream backend:
// the files of the backend are served under the path /static-assets, the files
// of the frontend under the path /client-assets, the build of the frontend
// under the paths /vite and /embed_vite, the build that the service worker
// reads under the path /assets, the pictures of the emoji under the paths
// /fluent-emoji and /twemoji, and the files that lie outside of a tree under
// a path of their own.
//
// The trees are served by the prefix of their path and not by the router of
// the framework of the port, because the framework of the port makes the path
// of a request clean before it hands it over, and the upstream backend
// refuses a path that is not in its canonical form rather than sending the
// client to another address.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Server) serveAssets() {
	trees, err := assets.New(assets.Options{
		Backend:      assets.BackendFS(),
		ClientDir:    s.cfg.Frontend.ClientDir,
		ViteDir:      s.cfg.FrontendViteDir(),
		EmbedViteDir: s.cfg.FrontendEmbedViteDir(),
		DistDir:      s.cfg.FrontendDistDir(),
	})

	// missing holds the prefixes of the trees of the static files that are
	// not there.
	var missing []string
	if err != nil {
		// The upstream backend warns about a tree of the static files that is
		// not there and serves the rest of them, because a backend without the
		// build of the frontend still serves the API.
		var absent *assets.MissingError
		if errors.As(err, &absent) {
			s.logger.Warn("the trees of the static files are not there",
				"trees", absent.Trees)
			missing = absent.Trees
		} else {
			s.logger.Error("failed to read the trees of the static files", "error", err)
		}
	}

	// The state of the frontend of the instance is told once, so that the
	// operator knows that the browser of the user sees nothing when the build
	// of the frontend is not there.
	//
	// The upstream backend logs the same thing when it serves the build of
	// the frontend (packages/backend/src/server/web/ClientServerService.ts).
	status := frontend.Check(s.cfg.Frontend.Dir, s.cfg.Frontend.EmojiDir)
	if !status.OK() {
		s.logger.Warn("the frontend of the instance is not there",
			"dir", status.Dir,
			"detail", status.Describe())
	}

	for _, tree := range trees {
		s.HandlePrefix(tree.Prefix, tree.Handler())
	}

	// The trees of the static files that are not there answer with the not
	// found of them, and not with the page of the browser.
	//
	// The upstream backend registers the tree of the build of the frontend
	// only when the build of the frontend is there, and the router of it
	// answers with the not found of the tree for the paths that begin with
	// the prefix of it, because the router of the framework of the port hands
	// the paths that it does not know to the page of the browser.
	for _, tree := range missing {
		s.HandlePrefix(tree, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}))
	}

	// The pictures of the emoji are served out of the directory of the assets
	// of the emoji, and the upstream backend refuses a name that is not the
	// name of a picture of it.
	s.serveEmoji(fluentEmojiPath, s.cfg.FluentEmojiDir(), ".png")
	s.serveEmoji(twemojiPath, s.cfg.TwemojiDir(), ".svg")

	// The icon of the instance and the script of the embedding lie outside of
	// a tree, and the upstream backend serves them under a path of their own.
	//
	// The upstream backend gives them no cache of their own, because the
	// router of it holds no cache for the files that it serves outside of a
	// tree.
	//
	// The routes are registered without a method, because the router of the
	// framework of the port answers a call of another method with the method
	// not allowed of it, and the upstream backend answers with the not found
	// of it.
	s.HandleFunc("/favicon.ico", assets.File(assets.BackendFS(), "favicon.ico", 0).ServeHTTP)
	s.HandleFunc("/apple-touch-icon.png", assets.File(assets.BackendFS(), "apple-touch-icon.png", 0).ServeHTTP)
	s.HandleFunc("/embed.js", assets.File(assets.BackendFS(), "embed.js", assets.EmbedScriptMaxAge).ServeHTTP)

	// The service worker of the frontend is served out of the build of it.
	//
	// The service worker takes the instance down with it when it changes, so
	// the browser has to check it with the instance before it uses the copy
	// of it. The upstream backend keeps it for ten minutes instead, which
	// leaves a browser on the old worker for as long as that cache lives.
	s.HandleFunc("/sw.js", assets.RevalidatedFile(
		assets.Directory(s.cfg.FrontendServiceWorkerDir()),
		"sw.js",
	).ServeHTTP)
}

// serveEmoji registers the path of the pictures of the emoji.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which refuses a name that is not the name of a picture of the tree and keeps
// the browser from running anything of them but the style.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Server) serveEmoji(prefix, dir, suffix string) {
	tree := assets.Directory(dir)
	if tree == nil {
		return
	}

	s.HandlePrefix(prefix, assets.Emoji{
		Prefix: prefix,
		FS:     tree,
		Suffix: suffix,
	}.Handler())
}
