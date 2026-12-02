/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package assets

import (
	"embed"
	"io/fs"
)

// Backend holds the static files that the backend carries with it.
//
// The upstream backend keeps them in the directory of the assets of its own
// package, and the port keeps them inside of itself, because the files of the
// backend belong to the backend and the port is the backend.
//
// The pictures of the emoji are not here. They are far too many and far too
// big to be carried inside of a program, so the instance reads them out of
// the directory of its assets.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
//
//go:embed backend
var backend embed.FS

// BackendFS returns the files that the backend carries with it.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which serves the files of the backend under the path /static-assets.
func BackendFS() fs.FS {
	tree, err := fs.Sub(backend, "backend")
	if err != nil {
		// The files are inside of the program, so this may not happen.
		panic("assets: the files of the backend are not there: " + err.Error())
	}
	return tree
}
