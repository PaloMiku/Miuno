/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import "time"

// Span is the width of a bucket of the counters of a chart.
type Span string

const (
	// SpanHour is the width of an hour.
	SpanHour Span = "hour"
	// SpanDay is the width of a day.
	SpanDay Span = "day"
)

// Duration returns the width of the span.
func (s Span) Duration() time.Duration {
	if s == SpanDay {
		return 24 * time.Hour
	}
	return time.Hour
}

// Bucket returns the start of the bucket that holds the moment.
//
// The buckets of the upstream backend begin at the hour and at the day of the
// coordinated universal time.
func (s Span) Bucket(t time.Time) time.Time {
	t = t.UTC()
	if s == SpanDay {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, time.UTC)
}

// Table returns the name of the table that holds the counters of the span.
func (s Span) Table(name string) string {
	if s == SpanDay {
		return "__chart_day__" + name
	}
	return "__chart__" + name
}
