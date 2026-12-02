/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerMiunoEmoji adds the endpoints of the custom emojis that the port owns.
//
// The import and the export of an archive are endpoints of the upstream
// namespace, and their answers are the answers of the upstream backend. The
// port does the work while the request runs, so it can answer what the work did;
// the endpoints of this namespace answer that, and the compatible endpoints are
// left as they are.
func registerMiunoEmoji(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "miuno/emoji/import-zip",
		Tags:              []string{"admin", "emoji"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		Description:       "Import custom emojis from a zip archive and report what the import did.",
		Handler:           miunoEmojiImportZip,
	})

	r.Register(api.Spec{
		Name:              "miuno/emoji/export",
		Tags:              []string{"emoji"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Export the custom emojis into the drive of the caller and name the archive.",
		Handler:           miunoEmojiExport,
	})
}
