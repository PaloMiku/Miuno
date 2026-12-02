/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerNotifications adds the endpoints of the notifications of an account.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerNotifications(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "notifications/create",
		Tags:              []string{"notifications"},
		AppPermission:     "write:notifications",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Minute, Max: 10},
		Description:       "Make a notification for the account.",
		Handler:           notificationsCreate,
	})

	r.Register(api.Spec{
		Name:              "notifications/flush",
		Tags:              []string{"notifications", "account"},
		AppPermission:     "write:notifications",
		RequireCredential: true,
		Description:       "Throw the notifications of the account away.",
		Handler:           notificationsFlush,
	})

	r.Register(api.Spec{
		Name:              "notifications/mark-all-as-read",
		Tags:              []string{"notifications", "account"},
		AppPermission:     "write:notifications",
		RequireCredential: true,
		Description:       "Mark the notifications of the account as read.",
		Handler:           notificationsMarkAllAsRead,
	})

	r.Register(api.Spec{
		Name:              "notifications/test-notification",
		Tags:              []string{"notifications"},
		AppPermission:     "write:notifications",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Minute, Max: 10},
		Description:       "Make a test notification for the account.",
		Handler:           notificationsTest,
	})
}
