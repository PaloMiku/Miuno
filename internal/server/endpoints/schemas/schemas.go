/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package schemas holds the shapes of the entities and of the answers of the
// API.
//
// The description of the API is generated from the registry of the endpoints,
// and the shape of an answer is part of the registry: the handler of an
// endpoint answers with a map, so the shape cannot be read from a type of the
// port, and it is declared beside the answer instead.
//
// The shapes of the entities are declared once, in the components of the
// registry, and the answers name them: the shape of a note is the shape of a
// note wherever a note is answered, and the client of the instance reads the
// same entity from every endpoint that answers one.
package schemas

import "github.com/PaloMiku/miuno/internal/server/api"

func notificationReceiveRuleSchema() api.Schema {
	return api.Object(map[string]api.Schema{
		"type": api.String().WithEnum("all", "following", "follower", "mutualFollow", "followingOrFollower", "never"),
	}, "type")
}

// Register adds the shapes of the entities and the answers of the endpoints to
// the registry.
//
// The endpoints are registered before this runs: a shape of an answer names
// the endpoint it belongs to, and the registration describes the answers of
// the endpoints that are already there.
func Register(r *api.Registry) {
	registerComponents(r)
	registerPortComponents(r)

	for name, response := range responses {
		if _, ok := r.Lookup(name); !ok {
			continue
		}
		r.SetResponse(name, response)
	}
	for name, response := range portResponses() {
		if _, ok := r.Lookup(name); !ok {
			continue
		}
		r.SetResponse(name, response)
	}
}
