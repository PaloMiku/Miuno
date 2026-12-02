/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerDiscovery adds the endpoints of the discovery of the instance.
//
// The upstream backend has no such endpoints: it answers the notes of the
// instance with the timelines, and the client of the upstream backend builds
// its page of discovery out of them. The port adds a feed of its own, so that
// the client of the instance can offer one page that holds every view of the
// discovery.
func registerDiscovery(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "miuno/discovery/notes",
		Tags:        []string{"notes", "discovery"},
		Description: "Show the notes of the feed of the discovery of the instance.",
		Handler:     miunoDiscoveryNotes,
	})
}
