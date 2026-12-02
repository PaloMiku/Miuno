/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"encoding/json"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/meta"
)

// The colours of the manifest of the instance.
//
// The rules are the ones of the manifestHandler of the ClientServerService of
// the upstream backend.
const (
	// manifestBackgroundColor is the colour behind the application of the
	// instance.
	manifestBackgroundColor = "#F3EFFF"
	// manifestThemeColor is the colour of the theme of the instance.
	manifestThemeColor = "#7B5CFF"
)

// The pictures of the icon of the application of the instance.
//
// The rules are the ones of the manifestHandler of the ClientServerService of
// the upstream backend, which names the pictures of the assets of the instance
// when the administration names none.
const (
	manifestIcon192 = "/static-assets/icons/192.png"
	manifestIcon512 = "/static-assets/icons/512.png"
	manifestSplash  = "/static-assets/splash.png"
)

// serveManifest answers the manifest of the instance.
//
// The rules are the ones of the manifestHandler of the ClientServerService of
// the upstream backend: the manifest holds the name of the instance, the
// pictures of the icon of it and the parts of it that the administration
// changes.
func (s *Server) serveManifest(w http.ResponseWriter, r *http.Request) {
	if s.deps == nil || s.deps.Pool == nil {
		writeError(w, NewInternalError())
		return
	}

	settings, err := meta.Load(r.Context(), s.deps.Pool)
	if err != nil {
		s.logger.Error("failed to read the settings of the instance", "error", err)
		writeError(w, NewInternalError())
		return
	}

	manifest := map[string]any{
		"short_name":       shortNameOfManifest(settings, s.cfg.Host),
		"name":             nameOfManifest(settings, s.cfg.Host),
		"start_url":        "/",
		"display":          "standalone",
		"background_color": manifestBackgroundColor,
		"theme_color":      themeColorOfManifest(settings),
		"icons": []any{
			map[string]any{
				"src":     iconOfManifest(settings.App192IconURL, manifestIcon192),
				"sizes":   "192x192",
				"type":    "image/png",
				"purpose": "maskable",
			},
			map[string]any{
				"src":     iconOfManifest(settings.App512IconURL, manifestIcon512),
				"sizes":   "512x512",
				"type":    "image/png",
				"purpose": "maskable",
			},
			map[string]any{
				"src":     manifestSplash,
				"sizes":   "300x300",
				"type":    "image/png",
				"purpose": "any",
			},
		},
		"share_target": map[string]any{
			"action":  "/share/",
			"method":  "GET",
			"enctype": "application/x-www-form-urlencoded",
			"params":  map[string]any{"title": "title", "text": "text", "url": "url"},
		},
		"shortcuts": []any{
			map[string]any{"name": "Safemode", "url": "/?safemode=true"},
		},
	}

	// The administration may change the parts of the manifest that it holds.
	if settings.ManifestJSONOverride != nil && *settings.ManifestJSONOverride != "" {
		override := map[string]any{}
		if err := json.Unmarshal([]byte(*settings.ManifestJSONOverride), &override); err != nil {
			s.logger.Error("failed to read the override of the manifest of the instance", "error", err)
			writeError(w, NewInternalError())
			return
		}
		for name, value := range override {
			manifest[name] = value
		}
	}

	w.Header().Set("Cache-Control", "max-age=300")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(manifest); err != nil {
		s.logger.Error("failed to encode the manifest of the instance", "error", err)
	}
}

// shortNameOfManifest returns the short name of the instance.
//
// The rules are the ones of the manifestHandler of the ClientServerService of
// the upstream backend: the short name of the instance is the name of it, and
// the name of the machine of it is the last thing.
func shortNameOfManifest(settings *meta.Meta, host string) string {
	if settings.ShortName != nil && *settings.ShortName != "" {
		return *settings.ShortName
	}
	return nameOfManifest(settings, host)
}

// nameOfManifest returns the name of the instance.
//
// The rules are the ones of the manifestHandler of the ClientServerService of
// the upstream backend: the name of the instance is the name of it, and the
// name of the machine of it is the last thing.
func nameOfManifest(settings *meta.Meta, host string) string {
	if settings.Name != nil && *settings.Name != "" {
		return *settings.Name
	}
	return host
}

// themeColorOfManifest returns the colour of the theme of the instance.
//
// The rules are the ones of the manifestHandler of the ClientServerService of
// the upstream backend: the colour of the instance is the colour of its theme,
// and the colour of the theme of the upstream backend is the last thing.
func themeColorOfManifest(settings *meta.Meta) string {
	if settings.ThemeColor != nil && *settings.ThemeColor != "" {
		return *settings.ThemeColor
	}
	return manifestThemeColor
}

// iconOfManifest returns the picture of the icon of the application of the
// instance.
//
// The rules are the ones of the manifestHandler of the ClientServerService of
// the upstream backend: the picture of the administration is the one of the
// manifest, and the picture of the assets of the instance is the last thing.
func iconOfManifest(icon *string, fallback string) string {
	if icon != nil && *icon != "" {
		return *icon
	}
	return fallback
}
