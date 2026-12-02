/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

// The definitions of the charts of the instance.
//
// The rules are the ones of the upstream charts
// (packages/backend/src/core/chart/charts/entities). The name of a chart
// names the tables of its counters, and the name of a counter names the
// column of the table.
//
// The counters of the remote accounts are part of every chart that has them,
// and the port counts the accounts and the notes of the other instances
// towards them.
var (
	// ActiveUsers counts the accounts that read or wrote a note.
	ActiveUsers = &Definition{
		Name: "active_users",
		Columns: []Column{
			{Name: "readWrite", Intersection: []string{"read", "write"}},
			{Name: "read", UniqueIncrement: true},
			{Name: "write", UniqueIncrement: true},
			{Name: "registeredWithinWeek", UniqueIncrement: true},
			{Name: "registeredWithinMonth", UniqueIncrement: true},
			{Name: "registeredWithinYear", UniqueIncrement: true},
			{Name: "registeredOutsideWeek", UniqueIncrement: true},
			{Name: "registeredOutsideMonth", UniqueIncrement: true},
			{Name: "registeredOutsideYear", UniqueIncrement: true},
		},
	}

	// Drive counts the files of the drive.
	Drive = &Definition{
		Name: "drive",
		Columns: []Column{
			{Name: "local.incCount"},
			{Name: "local.incSize"},
			{Name: "local.decCount"},
			{Name: "local.decSize"},
			{Name: "remote.incCount"},
			{Name: "remote.incSize"},
			{Name: "remote.decCount"},
			{Name: "remote.decSize"},
		},
	}

	// Notes counts the notes of the instance.
	Notes = &Definition{
		Name: "notes",
		Columns: []Column{
			{Name: "local.total", Accumulate: true},
			{Name: "local.inc"},
			{Name: "local.dec"},
			{Name: "local.diffs.normal"},
			{Name: "local.diffs.reply"},
			{Name: "local.diffs.renote"},
			{Name: "local.diffs.withFile"},
			{Name: "remote.total", Accumulate: true},
			{Name: "remote.inc"},
			{Name: "remote.dec"},
			{Name: "remote.diffs.normal"},
			{Name: "remote.diffs.reply"},
			{Name: "remote.diffs.renote"},
			{Name: "remote.diffs.withFile"},
		},
	}

	// Users counts the accounts of the instance.
	Users = &Definition{
		Name: "users",
		Columns: []Column{
			{Name: "local.total", Accumulate: true},
			{Name: "local.inc", Range: RangeSmall},
			{Name: "local.dec", Range: RangeSmall},
			{Name: "remote.total", Accumulate: true},
			{Name: "remote.inc", Range: RangeSmall},
			{Name: "remote.dec", Range: RangeSmall},
		},
	}

	// PerUserNotes counts the notes of every account.
	PerUserNotes = &Definition{
		Name:    "per_user_notes",
		Grouped: true,
		Columns: []Column{
			{Name: "total", Accumulate: true},
			{Name: "inc", Range: RangeSmall},
			{Name: "dec", Range: RangeSmall},
			{Name: "diffs.normal", Range: RangeSmall},
			{Name: "diffs.reply", Range: RangeSmall},
			{Name: "diffs.renote", Range: RangeSmall},
			{Name: "diffs.withFile", Range: RangeSmall},
		},
	}

	// PerUserDrive counts the files of the drive of every account.
	PerUserDrive = &Definition{
		Name:    "per_user_drive",
		Grouped: true,
		Columns: []Column{
			{Name: "totalCount", Accumulate: true},
			{Name: "totalSize", Accumulate: true},
			{Name: "incCount", Range: RangeSmall},
			{Name: "incSize"},
			{Name: "decCount", Range: RangeSmall},
			{Name: "decSize"},
		},
	}

	// PerUserFollowing counts the follows of every account.
	PerUserFollowing = &Definition{
		Name:    "per_user_following",
		Grouped: true,
		Columns: []Column{
			{Name: "local.followings.total", Accumulate: true},
			{Name: "local.followings.inc", Range: RangeSmall},
			{Name: "local.followings.dec", Range: RangeSmall},
			{Name: "local.followers.total", Accumulate: true},
			{Name: "local.followers.inc", Range: RangeSmall},
			{Name: "local.followers.dec", Range: RangeSmall},
			{Name: "remote.followings.total", Accumulate: true},
			{Name: "remote.followings.inc", Range: RangeSmall},
			{Name: "remote.followings.dec", Range: RangeSmall},
			{Name: "remote.followers.total", Accumulate: true},
			{Name: "remote.followers.inc", Range: RangeSmall},
			{Name: "remote.followers.dec", Range: RangeSmall},
		},
	}

	// PerUserPv counts the visits of the profile of every account.
	PerUserPv = &Definition{
		Name:    "per_user_pv",
		Grouped: true,
		Columns: []Column{
			{Name: "upv.user", UniqueIncrement: true, Range: RangeSmall},
			{Name: "pv.user", Range: RangeSmall},
			{Name: "upv.visitor", UniqueIncrement: true, Range: RangeSmall},
			{Name: "pv.visitor", Range: RangeSmall},
		},
	}

	// PerUserReactions counts the reactions of every account.
	PerUserReactions = &Definition{
		Name:    "per_user_reaction",
		Grouped: true,
		Columns: []Column{
			{Name: "local.count", Range: RangeSmall},
			{Name: "remote.count", Range: RangeSmall},
		},
	}

	// ApRequest counts the requests of the federation.
	//
	// The counters are the ones of the upstream chart of the requests of
	// ActivityPub (packages/backend/src/core/chart/charts/entities/ap-request.ts).
	ApRequest = &Definition{
		Name: "ap_request",
		Columns: []Column{
			{Name: "deliverFailed"},
			{Name: "deliverSucceeded"},
			{Name: "inboxReceived"},
		},
	}

	// Federation counts the traffic of the federation.
	//
	// The counters are the ones of the upstream chart of the federation
	// (packages/backend/src/core/chart/charts/entities/federation.ts). The
	// counters that count the distinct instances hold the instances
	// themselves, and the counters of the kinds of the traffic hold the
	// number of the instances of them.
	Federation = &Definition{
		Name: "federation",
		Columns: []Column{
			{Name: "deliveredInstances", UniqueIncrement: true, Range: RangeSmall},
			{Name: "inboxInstances", UniqueIncrement: true, Range: RangeSmall},
			{Name: "stalled", UniqueIncrement: true, Range: RangeSmall},
			{Name: "sub", Accumulate: true, Range: RangeSmall},
			{Name: "pub", Accumulate: true, Range: RangeSmall},
			{Name: "pubsub", Accumulate: true, Range: RangeSmall},
			{Name: "subActive", Accumulate: true, Range: RangeSmall},
			{Name: "pubActive", Accumulate: true, Range: RangeSmall},
		},
	}

	// Instance counts the traffic of every instance of the federation.
	//
	// The counters are the ones of the upstream chart of the instances
	// (packages/backend/src/core/chart/charts/entities/instance.ts). The
	// chart holds one row for every instance, and the group of the row is
	// the name of the host of the instance.
	Instance = &Definition{
		Name:    "instance",
		Grouped: true,
		Columns: []Column{
			{Name: "requests.failed", Range: RangeSmall},
			{Name: "requests.succeeded", Range: RangeSmall},
			{Name: "requests.received", Range: RangeSmall},
			{Name: "notes.total", Accumulate: true},
			{Name: "notes.inc"},
			{Name: "notes.dec"},
			{Name: "notes.diffs.normal"},
			{Name: "notes.diffs.reply"},
			{Name: "notes.diffs.renote"},
			{Name: "notes.diffs.withFile"},
			{Name: "users.total", Accumulate: true},
			{Name: "users.inc", Range: RangeSmall},
			{Name: "users.dec", Range: RangeSmall},
			{Name: "following.total", Accumulate: true},
			{Name: "following.inc", Range: RangeSmall},
			{Name: "following.dec", Range: RangeSmall},
			{Name: "followers.total", Accumulate: true},
			{Name: "followers.inc", Range: RangeSmall},
			{Name: "followers.dec", Range: RangeSmall},
			{Name: "drive.totalFiles", Accumulate: true},
			{Name: "drive.incFiles"},
			{Name: "drive.decFiles"},
			{Name: "drive.incUsage"},
			{Name: "drive.decUsage"},
		},
	}
)
