/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import "testing"

func TestRenderFollowUsesCanonicalLocalRequestID(t *testing.T) {
	const site = "https://miuno.example"
	const local = site + "/users/alice"
	const remote = "https://other.example/users/bob"
	const row = "00000000ab"
	renderer := &Renderer{InstanceURL: site}

	for _, tc := range []struct {
		name, followerID, follower, followeeID, followee, requestID, want string
	}{
		{"local pending request", "alice", local, "bob", remote, row, site + "/follows/" + row},
		{"explicit remote request", "bob", remote, "alice", local, "https://other.example/follows/123", "https://other.example/follows/123"},
		{"pair ID", "alice", local, "bob", remote, "", site + "/follows/alice/bob"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderer.RenderFollow(tc.followerID, tc.follower, tc.followeeID, tc.followee, tc.requestID)
			if got["id"] != tc.want {
				t.Fatalf("Follow id = %q, want %q", got["id"], tc.want)
			}
		})
	}
}
