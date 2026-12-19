/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package metrics

import (
	"bytes"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// contentType is the content type of the exposition format version 0.0.4.
//
// The version is the one of the format this package writes, and a scraper
// picks the parser of its document by it.
const contentType = "text/plain; version=0.0.4; charset=utf-8"

// buffer is the document that is being written.
type buffer struct {
	bytes.Buffer
}

// Handler answers with the measures of the instance.
//
// Every scrape builds its document in memory and writes it in one call, so a
// write that fails half way leaves no half written document behind it.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body := Document()

		w.Header().Set("Content-Type", contentType)

		// The measures move with every request, so a stored copy of them is a
		// copy that lies.
		w.Header().Set("Cache-Control", "no-store")

		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write(body)
	})
}

// Document returns the measures of the instance in the exposition format.
//
// The measures that are asked for rather than counted - the queues of the
// instance are the one of them - are asked for once for the document, and every
// series of that measure reads the answer of that one question (see
// `ObserveQueues`).
func Document() []byte {
	buf := &buffer{}
	buf.Grow(8192)
	writeDocument(buf, beginScrape())
	return buf.Bytes()
}

// writeDocument writes every series of the registry under the help and the
// type of its name.
//
// The registry is walked once per name, in the order the names were declared,
// and every name is walked with the series of that name in the order they
// were declared: a document that is written the same way twice is a document
// that a person may diff.
//
// The lock is held for the whole document and not for a series: a scrape that
// took the help of a name before a series of that name was declared would
// write a series under the entry of a name it does not belong to.
//
// The lock is not held for the questions that the measures ask of the instance:
// a scrape that held the registry while it waited for Redis would make a second
// scrape wait for the first one and would make the declaration of a series wait
// for both. The scrape that is being written is handed to the series, so that
// the series of one document read the answer of one question.
func writeDocument(buf *buffer, scrape *scrapeState) {
	setScrape(scrape)
	defer setScrape(nil)

	mu.Lock()
	defer mu.Unlock()

	for _, name := range names {
		entry := metrics[name]

		_, _ = buf.WriteString("# HELP ")
		_, _ = buf.WriteString(name)
		_ = buf.WriteByte(' ')
		writeHelp(&buf.Buffer, entry.help)
		_ = buf.WriteByte('\n')

		_, _ = buf.WriteString("# TYPE ")
		_, _ = buf.WriteString(name)
		_ = buf.WriteByte(' ')
		_, _ = buf.WriteString(entry.kind)
		_ = buf.WriteByte('\n')

		for _, s := range entry.series {
			s.writeTo(buf)
		}
	}
}

// sample writes one sample of a counter or of a gauge.
//
// The value is written with the precision of the shortest text that reads back
// as the same float, which is what the clients of the format write and what a
// reader of the document expects of a measure that the instance counts.
func (b *buffer) sample(name string, labels []Label, value float64) {
	_, _ = b.WriteString(name)
	b.labels(labels, "", "")
	_ = b.WriteByte(' ')
	writeValue(&b.Buffer, -1, value)
	_ = b.WriteByte('\n')
}

// histogram writes the samples of a histogram.
//
// The buckets are cumulative, the way the format reads them: the bucket of a
// bound holds the samples of that bound and of every bound under it, so the
// count of the bucket is the sum of the counts up to it. The bucket of the last
// bound is the count of the samples, which the format names under `+Inf`.
//
// The sum and the count are written with the names the format gives them,
// `_sum` and `_count`, and they come after the buckets, because a reader that
// walks the document once reads the buckets first.
func (b *buffer) histogram(name string, labels []Label, h *Histogram) {
	count, sum, buckets := h.snapshot()

	var cumulative uint64
	for i, bound := range h.bounds {
		cumulative += buckets[i]
		b.writeBucket(name, labels, formatFloat(bound), float64(cumulative))
	}
	b.writeBucket(name, labels, "+Inf", float64(count))

	_, _ = b.WriteString(name)
	_, _ = b.WriteString("_sum")
	b.labels(labels, "", "")
	_ = b.WriteByte(' ')
	writeValue(&b.Buffer, -1, sum)
	_ = b.WriteByte('\n')

	_, _ = b.WriteString(name)
	_, _ = b.WriteString("_count")
	b.labels(labels, "", "")
	_ = b.WriteByte(' ')
	writeValue(&b.Buffer, -1, float64(count))
	_ = b.WriteByte('\n')
}

// labels writes the labels of a sample, sorted by the name of the label, and
// one more label when the caller names one.
//
// The format does not ask for an order, and the readers of the format that
// tell one series from another by its text do: a stable order is the only way
// the same series is the same text between two scrapes, and it is what makes
// a diff of two documents readable by a person.
func (b *buffer) labels(labels []Label, extraName, extraValue string) {
	if len(labels) == 0 && extraName == "" {
		return
	}

	_ = b.WriteByte('{')

	first := true
	write := func(name, value string) {
		if !first {
			_ = b.WriteByte(',')
		}
		first = false
		_, _ = b.WriteString(name)
		_, _ = b.WriteString(`="`)
		writeLabelValue(&b.Buffer, value)
		_ = b.WriteByte('"')
	}

	if extraName == "" {
		for _, label := range labels {
			write(label.Name, label.Value)
		}
		_ = b.WriteByte('}')
		return
	}

	// The label of a bucket sorts where its name puts it, and not at the end
	// for the sake of the caller that named it.
	placed := false
	for _, label := range labels {
		if !placed && label.Name > extraName {
			write(extraName, extraValue)
			placed = true
		}
		write(label.Name, label.Value)
	}
	if !placed {
		write(extraName, extraValue)
	}

	_ = b.WriteByte('}')
}

// writeBucket writes the sample of one bucket of a histogram.
func (b *buffer) writeBucket(name string, labels []Label, bound string, value float64) {
	_, _ = b.WriteString(name)
	_, _ = b.WriteString("_bucket")
	b.labels(labels, "le", bound)
	_ = b.WriteByte(' ')
	writeValue(&b.Buffer, -1, value)
	_ = b.WriteByte('\n')
}

// writeHelp writes the help text of a name.
//
// The backslash and the newline are the two characters the format gives a
// meaning to inside the text, so the two of them are the two it escapes.
func writeHelp(buf *bytes.Buffer, text string) {
	for _, r := range text {
		switch r {
		case '\\':
			buf.WriteString(`\\`)
		case '\n':
			buf.WriteString(`\n`)
		default:
			buf.WriteRune(r)
		}
	}
}

// writeLabelValue writes the value of a label.
//
// The format gives a meaning to the backslash, the double quote and the
// newline inside a value, so the three of them are escaped.
func writeLabelValue(buf *bytes.Buffer, value string) {
	for _, r := range value {
		switch r {
		case '\\':
			buf.WriteString(`\\`)
		case '"':
			buf.WriteString(`\"`)
		case '\n':
			buf.WriteString(`\n`)
		default:
			buf.WriteRune(r)
		}
	}
}

// writeValue writes a float in the notation of the format.
//
// The two special values are written with the names of the format and not
// with the names of Go, and a zero is written as a zero, because the negative
// zero is a value that no reader of the format asks for and Go spells it when
// it is asked for the shortest text of it.
func writeValue(buf *bytes.Buffer, precision int, value float64) {
	switch {
	case math.IsInf(value, 1):
		buf.WriteString("+Inf")
	case math.IsInf(value, -1):
		buf.WriteString("-Inf")
	case math.IsNaN(value):
		buf.WriteString("NaN")
	case value == 0:
		buf.WriteByte('0')
	default:
		buf.Write(strconv.AppendFloat(nil, value, 'g', precision, 64))
	}
}

// formatFloat returns a float in the notation of the format.
func formatFloat(value float64) string {
	var buf bytes.Buffer
	writeValue(&buf, -1, value)
	return buf.String()
}

// sortedLabels returns the labels of a series sorted by the name of the label.
func sortedLabels(labels []Label) []Label {
	sorted := slices.Clone(labels)
	slices.SortFunc(sorted, func(a, b Label) int { return strings.Compare(a.Name, b.Name) })
	return sorted
}

// identity returns the labels of a series as the text that tells it from
// another series of the same name.
func identity(labels []Label) string {
	var b strings.Builder
	for _, label := range labels {
		b.WriteString(label.Name)
		b.WriteByte('=')
		b.WriteString(label.Value)
		b.WriteByte(';')
	}
	return b.String()
}
