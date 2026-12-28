/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package endpoints holds the handlers of the public API.
//
// The endpoints are added to a registry explicitly, so that every tool that
// inspects the registry, such as the writer of the description of the API,
// sees them without any hidden wiring.
//
// The registry is also where the answer to "may this caller call this" lives.
// The credential, the privilege and the policy of the roles are declared per
// endpoint and read by the dispatcher before the handler runs, so a handler
// asks for the account only to get the row it works on: a handler that asked
// for the privilege as well would be a second copy of a rule that already had
// its answer.
//
// The declarations of the endpoints are read by the dispatcher and by the
// table of the parameters, and the two of them are held to each other by the
// tests of the packages: a test reads the registry and the table of the
// parameters and names every endpoint that one of them has and the other one
// does not, and that is the only way a reader can tell an endpoint that is
// open from an endpoint that forgot to close.
package endpoints

import (
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints/schemas"
)

// Register adds every endpoint of this package to the registry.
//
// The endpoints of a domain are registered by a function of their own, in a file
// of their own, so that a change to the notes is a diff of the notes and a domain
// is reviewed in one piece. The order of the calls is the order the domains had
// in the one function that registered them all, which is the order of the
// upstream documentation rather than a rule of the registry: the registry sorts
// what it answers.
func Register(r *api.Registry) {
	registerAuth(r)
	registerUsers(r)
	registerUserLists(r)
	registerClips(r)
	registerAntennas(r)
	registerFlash(r)
	registerNovels(r)
	registerBooks(r)
	registerGallery(r)
	registerPages(r)
	registerArcade(r)
	registerBubbleGame(r)
	registerReversi(r)
	registerChat(r)
	registerNotes(r)
	registerMeta(r)
	registerI(r)
	registerFollowing(r)
	registerBlocking(r)
	registerMute(r)
	registerRenoteMute(r)
	registerNotifications(r)
	registerDrive(r)
	registerChannels(r)
	registerHashtags(r)
	registerRoles(r)
	registerApp(r)
	registerMarket(r)
	registerMiunoEmoji(r)
	registerMiunoAvatarDecorations(r)
	registerOAuth(r)
	registerUserStatus(r)
	registerAnnouncements(r)
	registerInvite(r)
	registerMisc(r)
	registerUsername(r)
	registerEmailAddress(r)
	registerMy(r)
	registerPromo(r)
	registerSw(r)
	registerMiauth(r)
	registerMCPOAuth(r)
	registerAdmin(r)
	registerCharts(r)
	registerV2(r)
	registerAp(r)
	registerFederation(r)
	registerAdminStorage(r)
	registerNativeRoutes(r)

	// The shapes of the entities and of the answers are the description of
	// the endpoints, so they are added after the endpoints are there.
	schemas.Register(r)
}
