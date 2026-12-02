/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// TestUserListEndpointsAreServed holds the restored feature in the API.
//
// The endpoints were retired with the feature and the tables of the feature
// were kept, so the return serves them again: an endpoint that a client of the
// upstream backend calls and this backend does not register is a page of the
// client that fails, which is what the return is for.
func TestUserListEndpointsAreServed(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	for _, name := range []string{
		"i/export-user-lists",
		"i/import-user-lists",
		"notes/user-list-timeline",
		"users/lists/create",
		"users/lists/create-from-public",
		"users/lists/delete",
		"users/lists/favorite",
		"users/lists/get-memberships",
		"users/lists/list",
		"users/lists/pull",
		"users/lists/push",
		"users/lists/show",
		"users/lists/unfavorite",
		"users/lists/update",
		"users/lists/update-membership",
	} {
		if _, ok := registry.Lookup(name); !ok {
			t.Errorf("the endpoint %q of the restored feature is not registered", name)
		}
	}
}
