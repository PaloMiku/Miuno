/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/identicon"
)

// The pictures that the upstream backend sends the client to when it has no
// icon of its own.
//
// The port builds no client of its own, so the pictures live in the folder of
// the static assets of the upstream frontend, the way they live there.
const (
	// defaultAvatar is the picture of the avatar of the instance.
	defaultAvatar = "/static-assets/avatar.png"
	// unknownUser is the picture of the account that is not known.
	unknownUser = "/static-assets/user-unknown.png"
)

// serveIdenticon answers with the icon of an account.
//
// The rules are the ones of the upstream ServerService, which answers with the
// icon of the account when the instance draws the icons of the accounts, and
// which sends the client to the picture of the instance when it does not.
func (s *Server) serveIdenticon(w http.ResponseWriter, r *http.Request) {
	seed := r.PathValue("x")
	if seed == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")

	enabled, err := s.identiconsEnabled(r.Context())
	if err != nil {
		s.logger.Error("read the settings of the instance", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if !enabled {
		http.Redirect(w, r, defaultAvatar, http.StatusFound)
		return
	}

	picture, err := identicon.Generate(seed)
	if err != nil {
		s.logger.Error("draw the icon of the request", "seed", seed, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Length", strconv.Itoa(len(picture)))
	if _, err := w.Write(picture); err != nil {
		s.logger.Error("write the icon of the request", "seed", seed, "error", err)
	}
}

// serveAvatar sends the client to the avatar of an account.
//
// The rules are the ones of the upstream ServerService, which sends the client
// to the avatar of the account when it has one, and which sends it to the icon
// of the account when it has none. The account that is not known is answered
// with the picture of the unknown account.
func (s *Server) serveAvatar(w http.ResponseWriter, r *http.Request) {
	acct := r.PathValue("acct")

	username, host := splitAcct(acct)
	if username == "" {
		serveUnknownAvatar(w, r)
		return
	}

	// The port has no other instance, so an address that names another one
	// belongs to no account of this instance. The name of this instance is
	// the host of its address, with the port when the address carries one:
	// the client writes the address of a mention with the port, so the host
	// of the settings alone would refuse the accounts of the instance.
	if host != "" && !strings.EqualFold(host, hostOfInstance(s.cfg)) {
		serveUnknownAvatar(w, r)
		return
	}

	if s.deps == nil || s.deps.Pool == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	service := s.deps.Users

	account, err := service.FindByUsername(r.Context(), username)
	if err != nil {
		s.logger.Error("look up the account of the request", "acct", acct, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if account == nil || account.IsSuspended {
		serveUnknownAvatar(w, r)
		return
	}

	target, err := service.AvatarURL(r.Context(), account)
	if err != nil {
		s.logger.Error("read the avatar of the account", "acct", acct, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.Redirect(w, r, target, http.StatusFound)
}

// serveUnknownAvatar sends the client to the picture of the account that is
// not known.
//
// The answer is not kept, because the account it names may be there the next
// time: a browser that keeps the picture of the unknown account for a day
// answers with it long after the account was made, or after the rule that
// reads the name of an account of the instance was corrected.
func serveUnknownAvatar(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, unknownUser, http.StatusFound)
}

// identiconsEnabled reports whether the instance draws the icons of the
// accounts that have no picture of their own.
//
// The rules are the ones of the upstream ServerService, which reads the
// setting of the instance.
func (s *Server) identiconsEnabled(ctx context.Context) (bool, error) {
	if s.deps == nil || s.deps.Pool == nil {
		return false, nil
	}

	instance, err := meta.Load(ctx, s.deps.Pool)
	if err != nil {
		return false, err
	}

	return instance.EnableIdenticonGeneration, nil
}

// hostOfInstance returns the host of the address of the instance.
//
// The address names the host, and the settings name it as well for the
// deployment that serves the instance behind another address. The name holds
// the port of the address, because the client addresses a mention of an
// account of the instance with the port the address carries.
func hostOfInstance(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	if parsed, err := url.Parse(cfg.URL); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return cfg.Host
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
