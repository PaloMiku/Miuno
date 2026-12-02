/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package search

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/PaloMiku/miuno/internal/db"
)

// IndexName is the name of the index that the notes are searched through.
//
// The upstream backend names no index of its own: its documentation tells the
// operator to make one, and the example of it is named
// `idx_note_text_with_pgroonga`. The port names the one it makes, so that the
// command of the instance and the check of the instance agree on the index
// they look for.
const IndexName = "note_text_pgroonga"

// extensionName is the name of the extension that holds the index.
const extensionName = "pgroonga"

//go:embed sql/inspect.sql
var inspectSQL string

//go:embed sql/extension.sql
var extensionSQL string

//go:embed sql/index.sql
var indexSQL string

//go:embed sql/analyze.sql
var analyzeSQL string

// IndexStatement returns the statement that makes the index of pgroonga over
// the text of the notes.
//
// None of the pieces of the statement is optional:
//
//   - The operator class is the one of the full text search of the text. The
//     pattern of LIKE is answered by that class and by the class of the
//     regular expressions, and by no other one of them.
//   - The tokenizer cuts letters and digits into pairs of characters as well
//     as it cuts the characters of a language that writes no spaces. The
//     default one cuts only the latter, so that a pattern that holds a part of
//     a Latin word finds nothing at all: measured over a corpus of 336
//     thousand notes, `LIKE '%earch%'` named 34217 of them without an index
//     and none of them with the index of the default tokenizer.
//
// The index is made over `lower(text)` rather than over `text`, because the
// search asks for the notes with the pattern of `LOWER(note.text) LIKE ?`
// (the pattern of the upstream `searchNoteByLike`).
//
// Source: https://pgroonga.github.io/reference/operators/like.html
func IndexStatement() string {
	return indexSQL
}

// Status tells what the database of the instance holds for the search.
type Status struct {
	// Extension is whether the database has the extension of pgroonga.
	Extension bool
	// Index is whether the notes are indexed by it.
	Index bool
}

// Ready reports whether the search of the notes reads an index.
func (s Status) Ready() bool {
	return s.Extension && s.Index
}

// Inspect tells what the database of the instance holds for the search.
//
// The index is told from its definition rather than from its name, so that an
// index that an operator made by hand and named otherwise is found as well.
func Inspect(ctx context.Context, pool *db.Pool) (Status, error) {
	var status Status
	if err := pool.QueryRow(ctx, inspectSQL, extensionName).Scan(&status.Extension, &status.Index); err != nil {
		return Status{}, fmt.Errorf("search: read the state of the index: %w", err)
	}
	return status, nil
}

// MakeIndex makes the extension and the index of pgroonga over the notes.
//
// The index is made without a lock of the notes, because an instance that is
// already serving them is the one that runs this, and the notes of it are
// written while the index is made. The build of the index of a table of the
// size of an instance of a few thousand accounts takes seconds rather than
// minutes: 336 thousand notes take 2.7 s on the machine the measurement of
// docs/chinese-search.md comes from.
func MakeIndex(ctx context.Context, pool *db.Pool) error {
	if _, err := pool.Exec(ctx, extensionSQL); err != nil {
		return fmt.Errorf("search: make the extension of %s: %w", extensionName, err)
	}
	if _, err := pool.Exec(ctx, IndexStatement()); err != nil {
		return fmt.Errorf("search: make the index %s: %w", IndexName, err)
	}

	// The planner guesses how many notes a pattern names from the statistics
	// of the table, and the guess is what decides whether the index is read.
	if _, err := pool.Exec(ctx, analyzeSQL); err != nil {
		return fmt.Errorf("search: read the statistics of the notes: %w", err)
	}

	return nil
}
