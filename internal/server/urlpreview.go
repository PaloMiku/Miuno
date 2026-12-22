/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/keyword"
	"github.com/PaloMiku/miuno/internal/urlpreview"
)

// The upstream identifiers of the errors of the preview of a link.
//
// The clients of the upstream backend match on them instead of on the message
// of the error.
const (
	// ErrIDURLPreviewDisabled is the identifier of the error of a preview that
	// the instance does not allow.
	ErrIDURLPreviewDisabled = "58b36e13-d2f5-0323-b0c6-76aa9dabefb8"
	// ErrIDURLPreviewFailed is the identifier of the error of a preview that
	// the instance failed to read.
	ErrIDURLPreviewFailed = "09d01cb5-53b9-4856-82e5-38a50c290a3b"
)

// previewCache holds the summaries of the pages of the web.
//
// The upstream backend keeps them in the memory of the instance for an hour,
// and it keeps a hundred of them.
var previewCache = urlpreview.NewCache(urlpreview.DefaultCacheTTL, urlpreview.DefaultCacheSize)

// serveURLPreview answers the preview of a page of the web.
//
// The upstream backend answers the preview of a link at the path /url, and the
// frontend of the upstream project asks for it there.
func (s *Server) serveURLPreview(w http.ResponseWriter, r *http.Request) {
	if s.deps == nil || s.deps.Pool == nil {
		writeError(w, NewInternalError())
		return
	}

	query := r.URL.Query()

	addresses, ok := query["url"]
	if !ok || len(addresses) != 1 {
		// The upstream backend refuses a call that names no address or more
		// than one with the status of a client error and without a body.
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	address := addresses[0]

	// Some sites name the page in the fragment of the address. Lift the route
	// into the path before the address becomes the key of the cache, so that
	// the hash-routed address and the plain one share a summary.
	address = urlpreview.NormalizeHashRoute(address)

	languages, ok := query["lang"]
	if ok && len(languages) > 1 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	language := ""
	if ok {
		language = languages[0]
	}

	settings, err := meta.Load(r.Context(), s.deps.Pool)
	if err != nil {
		s.logger.Error("failed to read the settings of the instance", "error", err)
		writeError(w, NewInternalError())
		return
	}

	if !settings.URLPreviewEnabled {
		writeError(w, &APIError{
			Message:        "URL preview is disabled",
			Code:           "URL_PREVIEW_DISABLED",
			ID:             ErrIDURLPreviewDisabled,
			Kind:           KindClient,
			HTTPStatusCode: http.StatusForbidden,
		})
		return
	}

	summary, err := s.previewOf(r.Context(), settings, address, language)
	if err != nil {
		s.logger.Warn("failed to read the preview of the page", "url", address, "error", err)
		w.Header().Set("Cache-Control", "max-age=86400, immutable")
		writeError(w, &APIError{
			Message:        "Failed to get preview",
			Code:           "URL_PREVIEW_FAILED",
			ID:             ErrIDURLPreviewFailed,
			Kind:           KindClient,
			HTTPStatusCode: http.StatusUnprocessableEntity,
		})
		return
	}

	// The upstream backend holds the icon and the picture of the page behind
	// the proxy of the media of the instance. The cache keeps the summary as
	// the port reads it, so the answer is the copy of it.
	result := *summary
	proxy := s.cfg.MediaProxyURL()
	result.Icon = wrapMedia(proxy, summary.Icon)
	result.Thumbnail = wrapMedia(proxy, summary.Thumbnail)

	// The upstream backend marks a page as sensitive when it holds one of the
	// words of the list of the instance, unless the page says so itself.
	if !result.Sensitive {
		result.Sensitive = keyword.Included(result.URL, settings.URLPreviewSensitiveList)
	}

	w.Header().Set("Cache-Control", "max-age=86400, immutable")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		s.logger.Error("failed to encode the preview of the page", "url", address, "error", err)
	}
}

// previewOf reads the summary of a page of the web.
func (s *Server) previewOf(ctx context.Context, settings *meta.Meta, address, language string) (*urlpreview.Result, error) {
	options := urlpreview.Options{
		Lang:                   language,
		FollowRedirects:        settings.URLPreviewAllowRedirect,
		UserAgent:              s.previewUserAgent(settings),
		OperationTimeout:       time.Duration(settings.URLPreviewTimeout) * time.Millisecond,
		ContentLengthLimit:     settings.URLPreviewMaximumContentLength,
		ContentLengthRequired:  settings.URLPreviewRequireContentLength,
		Proxy:                  s.cfg.Proxy,
		AllowedPrivateNetworks: s.cfg.AllowedPrivateNetworks,
	}

	key := address + "@" + language

	return previewCache.Fetch(ctx, key, func(ctx context.Context) (*urlpreview.Result, error) {
		if settings.URLPreviewSummaryProxyURL != nil && *settings.URLPreviewSummaryProxyURL != "" {
			return urlpreview.SummalyFromProxy(ctx, *settings.URLPreviewSummaryProxyURL, address, options)
		}
		return urlpreview.Summaly(ctx, address, options)
	})
}

// previewUserAgent returns the agent the instance sends to the servers of the
// pages of the web.
//
// The upstream backend names the agent of the library of the upstream project
// and the address of the instance, and it uses the setting of the instance
// when the setting names one.
func (s *Server) previewUserAgent(settings *meta.Meta) string {
	if settings.URLPreviewUserAgent != nil && *settings.URLPreviewUserAgent != "" {
		return *settings.URLPreviewUserAgent
	}
	return fmt.Sprintf("SummalyBot/%s (%s; +https://github.com/misskey-dev/summaly/blob/master/README.md)",
		urlpreview.Version, s.cfg.URL)
}

// wrapMedia holds the address of a picture of the web behind the proxy of the
// media of the instance.
//
// The upstream backend names the address of the icon and of the picture of a
// page this way.
func wrapMedia(proxy string, address *string) *string {
	if address == nil {
		return nil
	}
	wrapped := proxy + "/preview.webp?url=" + urlpreview.EncodeURIComponent(*address) + "&preview=1"
	return &wrapped
}
