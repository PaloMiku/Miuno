/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/meta"
)

func renderSplash(t *testing.T, data CommonData) string {
	t.Helper()
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "splash", data); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestBrandDefaultsAreLocal(t *testing.T) {
	service := &Service{}
	settings := &meta.Meta{}
	tests := map[string]string{
		"server error": service.serverErrorImageURL(settings),
		"not found":    service.notFoundImageURL(settings),
	}
	for name, url := range tests {
		t.Run(name, func(t *testing.T) {
			if !strings.HasPrefix(url, "/static-assets/miuno/illustrations/") {
				t.Fatalf("default image = %q, want a local Miuno illustration", url)
			}
		})
	}
	if info := service.infoImageURL(settings); info != "" {
		t.Fatalf("default information image = %q, want none: the instance ships no empty-result art", info)
	}
	if color := service.themeColor(settings); color != defaultThemeColor {
		t.Fatalf("theme color = %q, want %q", color, defaultThemeColor)
	}
}

func TestSplashDefaultsAreLocal(t *testing.T) {
	html := renderSplash(t, CommonData{})
	if !strings.Contains(html, `src="/static-assets/favicon.png"`) {
		t.Fatalf("splash icon = %q, want the transparent Miuno mark", html)
	}
	for _, marker := range []string{"#splashBar", "#splashBarInner", "@keyframes splashBar"} {
		if !strings.Contains(html, marker) {
			t.Fatalf("splash = %q, want the progress bar style %q", html, marker)
		}
	}
}

func TestSplashKeepsAdministratorIcon(t *testing.T) {
	icon := "https://cdn.example/icon.png"
	html := renderSplash(t, CommonData{IconURL: icon})
	if !strings.Contains(html, `src="`+icon+`"`) {
		t.Fatalf("splash icon = %q, want the administrator icon", html)
	}
}

func TestBrandDefaultsDoNotReplaceAdministratorImages(t *testing.T) {
	service := &Service{}
	serverError := "https://cdn.example/error.png"
	info := "https://cdn.example/info.png"
	notFound := "https://cdn.example/not-found.png"
	theme := "#123456"
	settings := &meta.Meta{
		ServerErrorImageURL: &serverError,
		InfoImageURL:        &info,
		NotFoundImageURL:    &notFound,
		ThemeColor:          &theme,
	}

	if got := service.serverErrorImageURL(settings); got != serverError {
		t.Fatalf("server error image = %q, want custom image", got)
	}
	if got := service.infoImageURL(settings); got != info {
		t.Fatalf("info image = %q, want custom image", got)
	}
	if got := service.notFoundImageURL(settings); got != notFound {
		t.Fatalf("not-found image = %q, want custom image", got)
	}
	if got := service.themeColor(settings); got != theme {
		t.Fatalf("theme color = %q, want custom color", got)
	}
}
