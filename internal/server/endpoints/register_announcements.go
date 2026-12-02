/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerAnnouncements adds the endpoints of the announcements of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerAnnouncements(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "announcements",
		Tags:        []string{"meta"},
		Description: "Show the announcements of the instance.",
		Handler:     announcementsList,
	})

	r.Register(api.Spec{
		Name:        "announcements/show",
		Tags:        []string{"meta"},
		Description: "Show an announcement of the instance.",
		Handler:     announcementsShow,
	})
}
