/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package rss

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// momentLayout is one form of a moment of a feed.
type momentLayout struct {
	// layout is the form of the moment.
	layout string
	// local tells that the runtime of the upstream backend reads the moment as
	// a moment of the place of the instance when it holds no zone.
	local bool
}

// The forms of the moments of the feeds.
//
// The rules are the ones of the Date of the runtime of the upstream backend,
// which reads the moments of the feeds in many forms.
var momentLayouts = []momentLayout{
	// The forms that hold a zone.
	{layout: time.RFC3339Nano},
	{layout: time.RFC3339},
	{layout: "2006-01-02T15:04:05Z0700"},
	{layout: "2006-01-02T15:04:05Z07:00"},
	{layout: "2006-01-02T15:04Z0700"},
	{layout: time.RFC1123Z},
	{layout: time.RFC1123},
	{layout: time.RFC822Z},
	{layout: time.RFC822},
	{layout: "2 Jan 2006 15:04:05 -0700"},
	{layout: "2 Jan 2006 15:04:05 MST"},
	{layout: "2 Jan 2006 15:04 -0700"},
	{layout: "2 Jan 2006 15:04 MST"},

	// The forms that hold no zone; the runtime of the upstream backend reads
	// them as the moments of the place of the instance.
	{layout: "2006-01-02T15:04:05.999999999", local: true},
	{layout: "2006-01-02T15:04:05", local: true},
	{layout: "2006-01-02T15:04", local: true},
	{layout: "2006-01-02 15:04:05.999999999", local: true},
	{layout: "2006-01-02 15:04:05", local: true},
	{layout: "2006-01-02 15:04", local: true},
	{layout: "Mon, 2 Jan 2006 15:04:05", local: true},
	{layout: "Mon, 2 Jan 2006 15:04", local: true},
	{layout: "Mon, 2 Jan 2006", local: true},
	{layout: "2 Jan 2006 15:04:05", local: true},
	{layout: "2 Jan 2006 15:04", local: true},
	{layout: "2 Jan 2006", local: true},
	{layout: "Jan 2, 2006 15:04:05", local: true},
	{layout: "Jan 2, 2006 15:04", local: true},
	{layout: "Jan 2, 2006", local: true},
	{layout: "January 2, 2006 15:04:05", local: true},
	{layout: "January 2, 2006 15:04", local: true},
	{layout: "January 2, 2006", local: true},
	{layout: "2006/01/02 15:04:05", local: true},
	{layout: "2006/01/02 15:04", local: true},
	{layout: "2006/01/02", local: true},

	// The forms that hold a day alone; the runtime of the upstream backend
	// reads them as the moments of the day in the zone of the world.
	{layout: "2006-01-02"},
	{layout: "2006-01"},
	{layout: "2006"},
}

// The names of the zones that the feeds of the news use.
//
// The rules are the ones of the Date of the runtime of the upstream backend,
// which knows the names of the zones of the past.
var legacyZones = map[string]string{
	"EST": "-0500",
	"EDT": "-0400",
	"CST": "-0600",
	"CDT": "-0500",
	"MST": "-0700",
	"MDT": "-0600",
	"PST": "-0800",
	"PDT": "-0700",
}

// legacyZonePattern finds the name of a zone at the end of a moment.
var legacyZonePattern = regexp.MustCompile(`(?i)\b(EST|EDT|CST|CDT|MST|MDT|PST|PDT)\s*$`)

// parseMoment reads a moment of a feed.
//
// The rules are the ones of the Date of the runtime of the upstream backend: a
// moment that holds a zone is the moment of that zone, and a moment that holds
// no zone is a moment of the place of the instance, unless it holds a day
// alone, which is a moment of the day in the zone of the world.
func parseMoment(text string) (time.Time, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return time.Time{}, fmt.Errorf("rss: the moment is empty")
	}

	// The runtime of the upstream backend leaves out the name of the zone that
	// follows the moment in brackets.
	if index := strings.Index(text, " ("); index >= 0 && strings.HasSuffix(text, ")") {
		text = strings.TrimSpace(text[:index])
	}

	// The names of the zones of the past are the moments of a zone.
	text = legacyZonePattern.ReplaceAllStringFunc(text, func(match string) string {
		name := strings.ToUpper(strings.TrimSpace(match))
		if offset, ok := legacyZones[name]; ok {
			return offset
		}
		return match
	})

	for _, candidate := range momentLayouts {
		if candidate.local {
			if moment, err := time.ParseInLocation(candidate.layout, text, time.Local); err == nil {
				return moment, nil
			}
			continue
		}
		if moment, err := time.Parse(candidate.layout, text); err == nil {
			return moment, nil
		}
	}

	return time.Time{}, fmt.Errorf("rss: the moment %q may not be read", text)
}
