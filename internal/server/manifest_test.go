/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/core/meta"
)

func TestManifestBrandFallbacks(t *testing.T) {
	settings := &meta.Meta{}
	if got := themeColorOfManifest(settings); got != "#7B5CFF" {
		t.Fatalf("manifest theme = %q", got)
	}
	if got := iconOfManifest(nil, manifestIcon512); got != manifestIcon512 {
		t.Fatalf("manifest icon = %q", got)
	}
	customTheme := "#ABCDEF"
	customIcon := "https://cdn.example/icon.png"
	settings.ThemeColor = &customTheme
	if got := themeColorOfManifest(settings); got != customTheme {
		t.Fatalf("custom manifest theme = %q", got)
	}
	if got := iconOfManifest(&customIcon, manifestIcon512); got != customIcon {
		t.Fatalf("custom manifest icon = %q", got)
	}
}
