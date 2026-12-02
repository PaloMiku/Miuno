/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerUserStatus adds the endpoint of the status an account sets for
// itself.
//
// The endpoint lives in the namespace of the port: the upstream backend has
// no status of the kind to be compatible with.
func registerUserStatus(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "miuno/i/update-status",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Write the emoji, the name, the expiry and the presence of the status of the caller.",
		Handler:           miunoUserStatusUpdate,
	})
}
