/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package federation describes the federation surface of the upstream Misskey
// backend that this port serves.
//
// The lists in this file are the authoritative federation manifest. They are
// derived from the upstream sources at commit
// 8802b29c1336a29c39dfcdd98a1045b9bdef36e (misskey-dev/misskey, branch
// develop) and are kept next to the implementation so that the port cannot
// silently drop a federated endpoint.
//
// A dedicated test asserts that every listed endpoint is registered and that
// every listed path is served, which turns "the port speaks ActivityPub" into
// an executable invariant rather than a promise in a document.
//
// The manifest was a removal manifest first: the port took the federation
// away and the lists named what had to stay away. The lists of this file are
// now the same lists with the other direction, and the names of them follow:
// FederatedEndpoints is what the port serves and FederatedPaths is what the
// port answers.
//
// The database part of the federation is described by the Restored* lists of
// this file: they name the objects the restore migration puts back. They are
// kept apart from the Federated* lists on purpose, because the removal
// migration 0001 has already run on every installation and can no longer be
// undone, while the restore migration 0004 has to be able to rebuild exactly
// what the removal took away.
package federationmanifest

import "sort"

// FederatedEndpoints lists the API endpoints that only exist to serve
// federation and that this port therefore serves.
//
// Source: packages/backend/src/server/api/endpoint-list.ts
var FederatedEndpoints = []string{
	// ActivityPub object resolution.
	"ap/get",
	"ap/show",

	// Federation directory.
	"federation/followers",
	"federation/following",
	"federation/instances",
	"federation/show-instance",
	"federation/stats",
	"federation/update-remote-user",
	"federation/users",

	// Federation administration.
	"admin/federation/delete-all-files",
	"admin/federation/refresh-remote-instance-metadata",
	"admin/federation/remove-all-following",
	"admin/federation/update-instance",

	// Relay administration. A relay is an ActivityPub relay server.
	"admin/relays/add",
	"admin/relays/list",
	"admin/relays/remove",

	// Cached copies of files uploaded by remote users.
	"admin/drive/clean-remote-files",

	// Importing custom emoji from a remote instance.
	"admin/emoji/list-remote",

	// Federation charts.
	"charts/ap-request",
	"charts/federation",
	"charts/instance",

	// The deliver and inbox queues only carry ActivityPub traffic.
	"admin/queue/deliver-delayed",
	"admin/queue/inbox-delayed",

	// Forwarding a report of the abuse to the instance of the reported
	// account.
	"admin/forward-abuse-user-report",
}

// TrimmedEndpoints lists the endpoints that survived the removal of the
// federation but lost their federated parts.
//
// The list is empty now. The federation is here, so every endpoint of the
// port answers for the other instances as well, and the map of the endpoints
// that lost a part of themselves is kept only as the shape of the rule that
// held them.
//
// Source: packages/backend/src/server/api/endpoints
var TrimmedEndpoints = map[string]string{}

// FederatedPaths lists the HTTP routes outside of /api that only exist to
// serve federation.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// WellKnownServerService.ts and NodeinfoServerService.ts
var FederatedPaths = []string{
	// ActivityPub inbox and outbox.
	"POST /inbox",
	"POST /users/:user/inbox",
	"GET /users/:user/outbox",
	"GET /users/:user/followers",
	"GET /users/:user/following",
	"GET /users/:user/collections/featured",
	"GET /users/:user/publickey",

	// ActivityPub representations of local objects.
	"GET /notes/:note",
	"GET /notes/:note/activity",
	"GET /users/:user",
	"GET /@:acct",
	"GET /emojis/:emoji",
	"GET /likes/:like",
	"GET /follows/:follower/:followee",
	"GET /follows/:followRequestId",

	// WebFinger and host-meta discovery.
	"GET /.well-known/webfinger",
	"GET /.well-known/host-meta",
	"GET /.well-known/host-meta.json",

	// NodeInfo.
	"GET /.well-known/nodeinfo",
	"GET /nodeinfo/2.0",
	"GET /nodeinfo/2.1",
}

// KeptWellKnownPaths lists the discovery routes that stay even though they
// live under the same prefix as the federated ones.
var KeptWellKnownPaths = []string{
	"GET /.well-known/oauth-authorization-server",
	"GET /.well-known/change-password",
}

// RemovedTables lists the database tables that only exist for federation.
//
// The name is about the removal migration 0001, which dropped these tables
// on every installation. The restore migration 0004 puts them back, and the
// Restored* lists of this file name what it puts back.
//
// Source: packages/backend/src/models
var RemovedTables = []string{
	"instance", // metadata about a remote server
	"relay",    // ActivityPub relay servers
}

// RemovedColumns lists the columns that only exist for federation.
//
// The name is about the removal migration 0001, which dropped these columns
// on every installation. The restore migration 0004 puts them back, and the
// Restored* lists of this file name what it puts back.
//
// Every entry was read off the upstream entity definitions in
// packages/backend/src/models.
var RemovedColumns = map[string][]string{
	"user": {
		"host",          // the instance the account lives on, null for local users
		"inbox",         // ActivityPub inbox of a remote account
		"sharedInbox",   // ActivityPub shared inbox of a remote account
		"uri",           // ActivityPub object identifier
		"followersUri",  // ActivityPub followers collection
		"featured",      // ActivityPub featured collection
		"lastFetchedAt", // when the remote account metadata was last refreshed
	},
	// The user.token column is the native application access token and stays:
	// it authenticates the mobile clients and has nothing to do with
	// federation.
	//
	// The user.movedToUri and user.alsoKnownAs columns stay as well: they hold
	// the address of an account of this instance, and the migration of an
	// account to another account of this instance needs them.
	"user_profile": {
		"userHost",       // host of the user
		"url",            // ActivityPub url of a remote user, written by ApPersonService only
		"mutedInstances", // list of instances muted by the user
	},
	"emoji": {
		"host", // host of the instance the emoji was fetched from
		"uri",  // ActivityPub object identifier
	},
	"poll": {
		"userHost", // host of the author of the note the poll belongs to
	},
	"follow_request": {
		"followerHost",
		"followerInbox",
		"followerSharedInbox",
		"followeeHost",
		"followeeInbox",
		"followeeSharedInbox",
	},
	"note": {
		"uri",                  // ActivityPub object identifier
		"url",                  // ActivityPub object url
		"userHost",             // host of the author
		"replyUserHost",        // host of the replied user
		"renoteUserHost",       // host of the renoted user
		"mentionedRemoteUsers", // serialised mentions of remote users
	},
	"drive_file": {
		"userHost", // host of the uploader
		"uri",      // ActivityPub object identifier
		"src",      // original remote url of a cached file
	},
	"hashtag": {
		"mentionedRemoteUserIds", // users mentioned from remote instances
		"mentionedRemoteUsersCount",
		"attachedRemoteUserIds", // users attached from remote instances
		"attachedRemoteUsersCount",
	},
	"following": {
		"followerHost",
		"followerInbox",
		"followerSharedInbox",
		"followeeHost",
		"followeeInbox",
		"followeeSharedInbox",
	},
	"meta": {
		"federation",
		"federationHosts",
		"silencedHosts",
		"blockedHosts",
		"mediaSilencedHosts",
		"enableChartsForFederatedInstances",
		"enableStatsForFederatedInstances",
	},
}

// RemovedQueues lists the job queues that only carry ActivityPub traffic.
//
// The name is about the removal migration of the queues, which dropped the
// workers of these two queues on every installation.
//
// Source: packages/backend/src/queue/types.ts
var RemovedQueues = []string{
	"deliver", // outgoing ActivityPub delivery
	"inbox",   // incoming ActivityPub activities
}

// RemovedServices lists the upstream service files that the removal took
// away.
//
// The port has counterparts of most of them now, under
// `internal/core/activitypub` and `internal/server/federation`. The list is
// kept because it names the shape of the upstream backend that the port
// follows.
//
// Source: packages/backend/src
var RemovedServices = []string{
	"core/activitypub/ApAudienceService.ts",
	"core/activitypub/ApDbResolverService.ts",
	"core/activitypub/ApDeliverManagerService.ts",
	"core/activitypub/ApInboxService.ts",
	"core/activitypub/ApLoggerService.ts",
	"core/activitypub/ApMfmService.ts",
	"core/activitypub/ApRendererService.ts",
	"core/activitypub/ApRequestService.ts",
	"core/activitypub/ApResolverService.ts",
	"core/activitypub/JsonLdService.ts",
	"core/activitypub/misc/check-against-url.ts",
	"core/activitypub/misc/contexts.ts",
	"core/activitypub/misc/validator.ts",
	"core/activitypub/models/ApImageService.ts",
	"core/activitypub/models/ApMentionService.ts",
	"core/activitypub/models/ApNoteService.ts",
	"core/activitypub/models/ApPersonService.ts",
	"core/activitypub/models/ApQuestionService.ts",
	"core/activitypub/models/icon.ts",
	"core/activitypub/models/identifier.ts",
	"core/activitypub/models/tag.ts",
	"core/FederatedInstanceService.ts",
	"core/FetchInstanceMetadataService.ts",
	"core/RemoteUserResolveService.ts",
	"core/RemoteLoggerService.ts",
	"core/WebfingerService.ts",
	"core/RelayService.ts",
	"server/ActivityPubServerService.ts",
	"server/NodeinfoServerService.ts",
	"queue/processors/DeliverProcessorService.ts",
	"queue/processors/InboxProcessorService.ts",
	"queue/processors/CleanRemoteFilesProcessorService.ts",
	"queue/processors/CleanRemoteNotesProcessorService.ts",
}

// RemovedKeyMaterial lists the key material that only federation needs.
//
// The name is about the removal migration 0001, which dropped these tables on
// every installation. The restore migration 0004 puts them back.
//
// Source: packages/backend/src/models/UserKeypair.ts, UserPublickey.ts
var RemovedKeyMaterial = []string{
	"user_keypair",   // per user RSA key pair used to sign ActivityPub objects
	"user_publickey", // public half of the key pair
}

// RestoredTables lists the database tables that the restore migration 0004
// creates.
//
// The list holds every table the removal migration 0001 dropped, so that the
// restore migration puts back exactly what the removal took away. The tables
// of the removal manifest and the tables of this list are the same set, and
// they are kept as two lists because the removal migration has already run on
// every installation and cannot be replayed, while the restore migration has
// to be written against the upstream definitions.
//
// The definitions themselves are not written here: they are read out of the
// upstream schema by tools/federationrestore, so that the restored tables are
// the very tables the upstream backend uses.
//
// Source: packages/backend/src/models
var RestoredTables = []string{
	"instance", // metadata about a remote server
	"relay",    // ActivityPub relay servers
}

// RestoredKeyMaterial lists the key material that the restore migration 0004
// creates.
//
// Source: packages/backend/src/models/UserKeypair.ts, UserPublickey.ts
var RestoredKeyMaterial = []string{
	"user_keypair",   // per user RSA key pair used to sign ActivityPub objects
	"user_publickey", // public half of the key pair
}

// RestoredChartTables lists the chart tables that the restore migration 0004
// creates.
//
// They are the charts that only aggregate federated traffic, so the removal
// migration dropped them along with the other federated objects. Their names
// are derived from the name of the chart by the upstream backend.
//
// Source: packages/backend/src/core/chart/core.ts,
// packages/backend/src/core/chart/charts/federation.ts, ap-request.ts, instance.ts
var RestoredChartTables = []string{
	"__chart__ap_request",
	"__chart__federation",
	"__chart__instance",
	"__chart_day__ap_request",
	"__chart_day__federation",
	"__chart_day__instance",
}

// RestoredColumns lists the columns that the restore migration 0004 adds to
// the tables that stay.
//
// It holds the same columns as RemovedColumns, because the removal migration
// dropped them from the tables of the port and the restore migration has to
// put them back. The definitions are read out of the upstream schema by
// tools/federationrestore, so that a restored column has the type, the
// default and the comment of the upstream column.
//
// Source: packages/backend/src/models
var RestoredColumns = map[string][]string{
	"user": {
		"host",          // the instance the account lives on, null for local users
		"inbox",         // ActivityPub inbox of a remote account
		"sharedInbox",   // ActivityPub shared inbox of a remote account
		"uri",           // ActivityPub object identifier
		"followersUri",  // ActivityPub followers collection
		"featured",      // ActivityPub featured collection
		"lastFetchedAt", // when the remote account metadata was last refreshed
	},
	"user_profile": {
		"userHost",       // host of the user
		"url",            // ActivityPub url of a remote user, written by ApPersonService only
		"mutedInstances", // list of instances muted by the user
	},
	"emoji": {
		"host", // host of the instance the emoji was fetched from
		"uri",  // ActivityPub object identifier
	},
	"poll": {
		"userHost", // host of the author of the note the poll belongs to
	},
	"follow_request": {
		"followerHost",
		"followerInbox",
		"followerSharedInbox",
		"followeeHost",
		"followeeInbox",
		"followeeSharedInbox",
	},
	"note": {
		"uri",                  // ActivityPub object identifier
		"url",                  // ActivityPub object url
		"userHost",             // host of the author
		"replyUserHost",        // host of the replied user
		"renoteUserHost",       // host of the renoted user
		"mentionedRemoteUsers", // serialised mentions of remote users
	},
	"drive_file": {
		"userHost", // host of the uploader
		"uri",      // ActivityPub object identifier
		"src",      // original remote url of a cached file
	},
	"hashtag": {
		"mentionedRemoteUserIds", // users mentioned from remote instances
		"mentionedRemoteUsersCount",
		"attachedRemoteUserIds", // users attached from remote instances
		"attachedRemoteUsersCount",
	},
	"following": {
		"followerHost",
		"followerInbox",
		"followerSharedInbox",
		"followeeHost",
		"followeeInbox",
		"followeeSharedInbox",
	},
	"meta": {
		"federation",
		"federationHosts",
		"silencedHosts",
		"blockedHosts",
		"mediaSilencedHosts",
		"enableChartsForFederatedInstances",
		"enableStatsForFederatedInstances",
	},
}

// RestoredEnumTypes lists the enum types that the restore migration 0004
// creates.
//
// The removal migration dropped them along with the tables that used them, so
// the restore migration has to bring them back before those tables are
// created.
//
// Source: packages/backend/src/models/Instance.ts, Relay.ts
var RestoredEnumTypes = []string{
	"instance_suspensionstate_enum",
	"relay_status_enum",
}

// IsFederatedEndpoint reports whether the given endpoint name is one of the
// endpoints that only exist to serve federation.
func IsFederatedEndpoint(name string) bool {
	for _, n := range FederatedEndpoints {
		if n == name {
			return true
		}
	}
	return false
}

// SortedFederatedEndpoints returns the federated endpoints in alphabetical
// order.
func SortedFederatedEndpoints() []string {
	out := append([]string(nil), FederatedEndpoints...)
	sort.Strings(out)
	return out
}
