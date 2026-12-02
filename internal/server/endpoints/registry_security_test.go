/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// TestMovedAccountsAreRefusedByTheInteractiveEndpoints checks the endpoints
// that the upstream backend marks with prohibitMoved.
//
// An account that moved to another account is a reader of the instance rather
// than a participant in it: the account may still read, and it may still take
// its data away, but it may not write a note, change a relation, upload a
// file, or change a list.
func TestMovedAccountsAreRefusedByTheInteractiveEndpoints(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	names := []string{
		"channels/create",
		"channels/favorite",
		"channels/follow",
		"channels/mute/create",
		"channels/mute/delete",
		"channels/mute/list",
		"channels/unfavorite",
		"channels/unfollow",
		"drive/files/create",
		"drive/files/upload-from-url",
		"following/create",
		"i/import-blocking",
		"i/import-following",
		"i/import-muting",
		"i/pin",
		"mute/create",
		"notes/create",
		"notes/drafts/count",
		"notes/drafts/create",
		"notes/drafts/delete",
		"notes/drafts/list",
		"notes/drafts/update",
		"notes/favorites/create",
		"notes/polls/vote",
		"notes/reactions/create",
		"renote-mute/create",
	}

	for _, name := range names {
		spec, ok := registry.Lookup(name)
		if !ok {
			t.Errorf("the endpoint %q is not registered", name)
			continue
		}
		if !spec.ProhibitMoved {
			t.Errorf("the endpoint %q does not refuse an account that moved", name)
		}
	}
}

// TestAnApplicationMayRevokeItsOwnToken checks the declaration of
// i/revoke-token.
//
// The endpoint reads the caller itself, because the token that is taken away
// may be the token that names the caller. A secure endpoint or an endpoint
// that demands a credential would refuse the application token before the
// handler can apply the rule that an application may take away only the token
// it is using.
func TestAnApplicationMayRevokeItsOwnToken(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	spec, ok := registry.Lookup("i/revoke-token")
	if !ok {
		t.Fatal("i/revoke-token is not registered")
	}
	if spec.Secure {
		t.Error("i/revoke-token refuses an application token")
	}
	if spec.RequireCredential {
		t.Error("i/revoke-token demands a credential before its handler")
	}
	if spec.AppPermission != "" {
		t.Errorf("i/revoke-token demands the application permission %q", spec.AppPermission)
	}
}

// TestTheMarketChangesAreForTheClientAlone checks the declarations of the
// market endpoints that change a resource.
//
// The market is a feature of the client of the instance, and it names no
// application permission: a token of an application was never granted a
// scope that covers it. The endpoints that change a resource therefore take
// the native token of the account alone, the way the endpoints of the marks
// and of the tickets do.
func TestTheMarketChangesAreForTheClientAlone(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	for _, name := range []string{
		"miuno/market/publish",
		"miuno/market/remove",
		"miuno/market/moderate",
	} {
		spec, ok := registry.Lookup(name)
		if !ok {
			t.Errorf("the endpoint %q is not registered", name)
			continue
		}

		// An endpoint that names a privilege is closed to an application by
		// the dispatcher. The two that name none must close themselves.
		if spec.NeedsPrivilege() {
			continue
		}
		if !spec.RequireCredential || !spec.Secure {
			t.Errorf("the endpoint %q takes a token of an application", name)
		}
	}
}
