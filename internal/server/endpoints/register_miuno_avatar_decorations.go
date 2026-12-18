/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerMiunoAvatarDecorations adds the archive endpoints of the avatar
// decorations that the port owns.
func registerMiunoAvatarDecorations(r *api.Registry) {
	r.Register(api.Spec{
		Name:               "miuno/avatar-decoration/import-zip",
		Tags:               []string{"admin", "avatar-decorations"},
		RequireCredential:  true,
		RequiredRolePolicy: "canManageAvatarDecorations",
		Secure:             true,
		Description:        "Import avatar decorations from a zip archive and report what the import did.",
		Handler:            miunoAvatarDecorationsImportZip,
	})

	r.Register(api.Spec{
		Name:               "miuno/avatar-decoration/export",
		Tags:               []string{"avatar-decorations"},
		RequireCredential:  true,
		RequiredRolePolicy: "canManageAvatarDecorations",
		Secure:             true,
		Description:        "Export the avatar decorations into the drive of the caller and name the archive.",
		Handler:            miunoAvatarDecorationsExport,
	})
}
