/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package httpgzip writes gzip answers for HTTP responses and matches the
// Accept-Encoding header of the client against them.
package httpgzip

import (
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// MinSize is the smallest body that is worth compressing.
const MinSize = 1024

// pool holds the writers of the compressed answers.
var pool = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

// Accepts reports whether the client accepts a gzip answer.
func Accepts(header string) bool {
	wildcard := false
	for _, item := range strings.Split(header, ",") {
		parts := strings.Split(item, ";")
		coding := strings.ToLower(strings.TrimSpace(parts[0]))
		q := 1.0
		for _, param := range parts[1:] {
			param = strings.TrimSpace(param)
			if value, ok := strings.CutPrefix(param, "q="); ok {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
					q = parsed
				}
			}
		}
		switch coding {
		case "gzip":
			return q > 0
		case "*":
			wildcard = q > 0
		}
	}
	return wildcard
}

// Writer writes a gzip answer and drops the length of the uncompressed body,
// which would no longer match the body that is sent.
type Writer struct {
	http.ResponseWriter
	writer     *gzip.Writer
	writeBody  bool
	compressed bool
}

// NewWriter wraps an answer. writeBody is false for a HEAD answer, which still
// answers with the coding of the body that a GET answer would carry.
func NewWriter(w http.ResponseWriter, writeBody bool) *Writer {
	gw := &Writer{ResponseWriter: w, writeBody: writeBody, compressed: true}
	if writeBody {
		gw.writer = pool.Get().(*gzip.Writer)
		gw.writer.Reset(w)
	}
	return gw
}

// WriteHeader writes the status of the compressed answer. A not modified
// answer carries no body and must not carry a coding.
func (w *Writer) WriteHeader(code int) {
	if w.compressed && code != http.StatusNotModified {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Del("Content-Length")
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write writes the body through the gzip writer.
func (w *Writer) Write(p []byte) (int, error) {
	if !w.writeBody {
		return len(p), nil
	}
	return w.writer.Write(p)
}

// Close finishes the compressed answer and returns the writer to the pool.
func (w *Writer) Close() error {
	if w.writer == nil {
		return nil
	}
	err := w.writer.Close()
	pool.Put(w.writer)
	w.writer = nil
	return err
}
