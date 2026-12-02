/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package metrics

import "regexp"

// The grammar of the names of the exposition format.
//
// A name that no reader of the format may parse is refused when it is
// declared and not when it is written, so a document that is half written is
// never the way a bad name is found out: the process does not start instead.
var (
	// metricName is the grammar of the name of a metric.
	metricName = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*$`)
	// labelName is the grammar of the name of a label.
	//
	// The colon is left out on purpose: the format keeps the colon for the
	// names of the metrics that a reader writes, and refuses it in the name
	// of a label.
	labelName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

// validateName panics when the name is not the name of a metric.
func validateName(name string) {
	if !metricName.MatchString(name) {
		panic("metrics: " + name + " is not the name of a metric")
	}
}

// validateLabels panics when a label of the list cannot be written.
//
// A label that is written twice is refused as well: the format has no way to
// say which of the two values a reader is to believe.
func validateLabels(labels []Label) {
	seen := make(map[string]struct{}, len(labels))
	for _, label := range labels {
		if !labelName.MatchString(label.Name) {
			panic("metrics: " + label.Name + " is not the name of a label")
		}
		if _, twice := seen[label.Name]; twice {
			panic("metrics: the label " + label.Name + " is declared twice")
		}
		seen[label.Name] = struct{}{}
	}
}
