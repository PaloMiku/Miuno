/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"sync"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// NotePacker packs the notes that an account pins.
//
// The upstream backend packs them with the NoteEntityService, which knows the
// package of the accounts. The port takes the packer from the outside, so that
// the package of the accounts does not have to know the package of the notes,
// which knows the package of the accounts itself.
type NotePacker interface {
	// PackPinnedNotes packs the notes with the given identifiers.
	//
	// The notes keep the order of the identifiers, and the ones that are not
	// there are left out.
	PackPinnedNotes(ctx context.Context, noteIDs []string, me *sqlc.User) ([]any, error)
}

// The packers of the notes that accounts pin.
//
// The packers are kept per pool of the database rather than in one variable of
// the package, because a process may hold more than one instance of the port:
// the tests of it give every test an instance of its own and run them at the
// same time, and one variable would be the packer of whichever test set it
// last.
var (
	packerMu   sync.RWMutex
	notePacker = map[*db.Pool]NotePacker{}
)

// SetNotePacker sets the packer of the notes that the accounts pin.
//
// The upstream backend packs the notes of the pins inside the entity service
// of the accounts. The port takes the packer from the outside, so that the
// package of the accounts does not have to know the package of the notes.
func SetNotePacker(pool *db.Pool, packer NotePacker) {
	packerMu.Lock()
	defer packerMu.Unlock()

	notePacker[pool] = packer
}

// currentNotePacker returns the packer of the notes that the accounts of the
// instance of the pool pin.
func currentNotePacker(pool *db.Pool) NotePacker {
	packerMu.RLock()
	defer packerMu.RUnlock()

	return notePacker[pool]
}
