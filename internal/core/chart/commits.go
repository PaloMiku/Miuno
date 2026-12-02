/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The lengths of the periods of the counters of the accounts that registered
// recently.
const (
	activeUsersWeek  = 7 * 24 * time.Hour
	activeUsersMonth = 30 * 24 * time.Hour
	activeUsersYear  = 365 * 24 * time.Hour
)

// NotesUpdated writes the change of a note down.
//
// The rules are the ones of the upstream NotesChart.update and of the upstream
// PerUserNotesChart.update: the note counts towards the notes of the instance
// and towards the notes of its author, and the counters that tell the kinds
// of the notes apart follow it.
//
// The upstream backend counts a note of another instance towards the counters
// of the remote notes, and a note of this instance towards the counters of
// the local ones.
//
// A note that is only visible to the accounts it names does not count towards
// the notes of its author.
func NotesUpdated(ctx context.Context, pool *db.Pool, n *sqlc.Note, additional bool) error {
	total, inc, dec := change(additional)

	normal, renote, reply, withFile := 0, 0, 0, 0
	if n.ReplyID == nil && n.RenoteID == nil {
		normal = total
	}
	if n.RenoteID != nil {
		renote = total
	}
	if n.ReplyID != nil {
		reply = total
	}
	if len(n.FileIDs) > 0 {
		withFile = total
	}

	commit := Commit{Amounts: map[string]int{
		prefixOf(n.UserHost) + ".total":          total,
		prefixOf(n.UserHost) + ".inc":            inc,
		prefixOf(n.UserHost) + ".dec":            dec,
		prefixOf(n.UserHost) + ".diffs.normal":   normal,
		prefixOf(n.UserHost) + ".diffs.reply":    reply,
		prefixOf(n.UserHost) + ".diffs.renote":   renote,
		prefixOf(n.UserHost) + ".diffs.withFile": withFile,
	}}
	if err := NewCounter(pool, Notes).Commit(ctx, commit, nil); err != nil {
		return err
	}

	if n.Visibility == "specified" {
		return nil
	}
	if prefixOf(n.UserHost) == "remote" && !chartsForRemoteUsers(ctx, pool) {
		return nil
	}

	group := n.UserID
	perUser := Commit{Amounts: map[string]int{
		"total":          total,
		"inc":            inc,
		"dec":            dec,
		"diffs.normal":   normal,
		"diffs.reply":    reply,
		"diffs.renote":   renote,
		"diffs.withFile": withFile,
	}}
	return NewCounter(pool, PerUserNotes).Commit(ctx, perUser, &group)
}

// UsersUpdated writes the change of an account down.
//
// The rules are the ones of the upstream UsersChart.update: the account counts
// towards the accounts of the instance.
//
// The upstream backend counts an account of another instance towards the
// counters of the remote accounts, and an account of this instance towards
// the counters of the local ones.
func UsersUpdated(ctx context.Context, pool *db.Pool, account *sqlc.User, additional bool) error {
	total, inc, dec := change(additional)

	commit := Commit{Amounts: map[string]int{
		prefixOf(account.Host) + ".total": total,
		prefixOf(account.Host) + ".inc":   inc,
		prefixOf(account.Host) + ".dec":   dec,
	}}
	return NewCounter(pool, Users).Commit(ctx, commit, nil)
}

// DriveUpdated writes the change of a file of the drive down.
//
// The rules are the ones of the upstream DriveChart.update and of the upstream
// PerUserDriveChart.update: the file counts towards the files of the instance
// and towards the files of the account that owns it.
//
// The upstream backend counts a file of another instance towards the counters
// of the remote files, and a file of this instance towards the counters of
// the local ones.
//
// The upstream backend holds the size of the file in kilobytes as a number
// that may have a fraction, and the column of the counter holds a whole
// number. The port rounds the size of every file, where the upstream backend
// rounds the sum of the sizes.
func DriveUpdated(ctx context.Context, pool *db.Pool, f *sqlc.DriveFile, additional bool) error {
	size := int(math.Round(float64(f.Size) / 1000))

	incCount, incSize, decCount, decSize := 0, 0, 0, 0
	totalCount, totalSize := 0, 0
	if additional {
		incCount, incSize = 1, size
		totalCount, totalSize = 1, size
	} else {
		decCount, decSize = 1, size
		totalCount, totalSize = -1, -size
	}

	prefix := prefixOf(f.UserHost)
	commit := Commit{Amounts: map[string]int{
		prefix + ".incCount": incCount,
		prefix + ".incSize":  incSize,
		prefix + ".decCount": decCount,
		prefix + ".decSize":  decSize,
	}}
	if err := NewCounter(pool, Drive).Commit(ctx, commit, nil); err != nil {
		return err
	}

	if f.UserID == nil {
		return nil
	}

	group := *f.UserID
	perUser := Commit{Amounts: map[string]int{
		"totalCount": totalCount,
		"totalSize":  totalSize,
		"incCount":   incCount,
		"incSize":    incSize,
		"decCount":   decCount,
		"decSize":    decSize,
	}}
	return NewCounter(pool, PerUserDrive).Commit(ctx, perUser, &group)
}

// ActiveUserRead writes that an account read a note down.
//
// The rules are the ones of the upstream ActiveUsersChart.read: the account
// counts towards the accounts that read a note, and towards the accounts that
// registered recently or long ago.
func ActiveUserRead(ctx context.Context, pool *db.Pool, u *sqlc.User) error {
	created, err := mid.ParseAID(u.ID)
	if err != nil {
		return fmt.Errorf("chart: read the moment of the account: %w", err)
	}

	age := time.Since(created)

	items := map[string][]string{
		"read": {u.ID},
	}
	if age < activeUsersWeek {
		items["registeredWithinWeek"] = []string{u.ID}
	} else if age > activeUsersWeek {
		items["registeredOutsideWeek"] = []string{u.ID}
	}
	if age < activeUsersMonth {
		items["registeredWithinMonth"] = []string{u.ID}
	} else if age > activeUsersMonth {
		items["registeredOutsideMonth"] = []string{u.ID}
	}
	if age < activeUsersYear {
		items["registeredWithinYear"] = []string{u.ID}
	} else if age > activeUsersYear {
		items["registeredOutsideYear"] = []string{u.ID}
	}

	return NewCounter(pool, ActiveUsers).Commit(ctx, Commit{Items: items}, nil)
}

// ActiveUserWrite writes that an account wrote a note down.
//
// The rules are the ones of the upstream ActiveUsersChart.write: the account
// counts towards the accounts that wrote a note.
func ActiveUserWrite(ctx context.Context, pool *db.Pool, u *sqlc.User) error {
	commit := Commit{Items: map[string][]string{
		"write": {u.ID},
	}}
	return NewCounter(pool, ActiveUsers).Commit(ctx, commit, nil)
}

// FollowingUpdated writes the change of a follow down.
//
// The rules are the ones of the upstream PerUserFollowingChart.update: the
// account that follows counts towards the accounts it follows, and the
// account that is followed counts towards the accounts that follow it.
//
// The upstream backend counts the follow of the account of another instance
// towards the counters of the remote accounts, and the follow of the account
// of this instance towards the counters of the local ones. The account that
// follows and the account that is followed are counted apart, so that a
// follow of an account of this instance by an account of another instance
// counts towards the followers of the local one and towards the followings of
// the remote one.
func FollowingUpdated(ctx context.Context, pool *db.Pool, follower, followee *sqlc.User, follow bool) error {
	total, inc, dec := change(follow)

	prefixFollower := prefixOf(follower.Host)
	group := follower.ID
	commit := Commit{Amounts: map[string]int{
		prefixFollower + ".followings.total": total,
		prefixFollower + ".followings.inc":   inc,
		prefixFollower + ".followings.dec":   dec,
	}}
	if err := NewCounter(pool, PerUserFollowing).Commit(ctx, commit, &group); err != nil {
		return err
	}

	prefixFollowee := prefixOf(followee.Host)
	group = followee.ID
	commit = Commit{Amounts: map[string]int{
		prefixFollowee + ".followers.total": total,
		prefixFollowee + ".followers.inc":   inc,
		prefixFollowee + ".followers.dec":   dec,
	}}
	return NewCounter(pool, PerUserFollowing).Commit(ctx, commit, &group)
}

// ReactionAdded writes that an account reacted to a note down.
//
// The rules are the ones of the upstream PerUserReactionsChart.update: the
// reaction counts towards the reactions that the notes of the author of the
// note received.
//
// The upstream backend counts a reaction of an account of another instance
// towards the counters of the remote reactions, and a reaction of an account
// of this instance towards the counters of the local ones.
func ReactionAdded(ctx context.Context, pool *db.Pool, reactor *sqlc.User, n *sqlc.Note) error {
	if prefixOf(reactor.Host) == "remote" && !chartsForRemoteUsers(ctx, pool) {
		return nil
	}

	commit := Commit{Amounts: map[string]int{
		prefixOf(reactor.Host) + ".count": 1,
	}}

	group := n.UserID
	return NewCounter(pool, PerUserReactions).Commit(ctx, commit, &group)
}

// prefixOf returns the prefix of the counters of the chart that belong to an
// object of an instance.
//
// The rules are the ones of the upstream charts: the objects of this instance
// count towards the counters of the local ones, and the objects of another
// instance count towards the counters of the remote ones.
//
// Source: packages/backend/src/core/chart/charts/notes.ts,
// packages/backend/src/core/chart/charts/users.ts,
// packages/backend/src/core/chart/charts/drive.ts
func prefixOf(host *string) string {
	if host == nil || *host == "" {
		return "local"
	}
	return "remote"
}

// ProfileVisitedByUser writes that an account looked at the profile of
// another account down.
//
// The rules are the ones of the upstream PerUserPvChart.commitByUser: the
// visit counts towards the visits of the profile, and towards the accounts
// that visited it.
func ProfileVisitedByUser(ctx context.Context, pool *db.Pool, target *sqlc.User, visitorID string) error {
	commit := Commit{
		Amounts: map[string]int{"pv.user": 1},
		Items:   map[string][]string{"upv.user": {visitorID}},
	}

	group := target.ID
	return NewCounter(pool, PerUserPv).Commit(ctx, commit, &group)
}

// ProfileVisitedByVisitor writes that a visitor looked at the profile of an
// account down.
//
// The rules are the ones of the upstream PerUserPvChart.commitByVisitor: the
// visit counts towards the visits of the profile, and towards the visitors
// that came to it.
func ProfileVisitedByVisitor(ctx context.Context, pool *db.Pool, target *sqlc.User, address string) error {
	commit := Commit{
		Amounts: map[string]int{"pv.visitor": 1},
		Items:   map[string][]string{"upv.visitor": {address}},
	}

	group := target.ID
	return NewCounter(pool, PerUserPv).Commit(ctx, commit, &group)
}

// ApRequestDelivered writes the result of a delivery of the federation down.
//
// The rules are the ones of the upstream ApRequestChart: the worker of the
// delivery commits `deliverSucceeded` for a delivery that the other instance
// accepted, and `deliverFail` for one that it refused or that the network
// lost. A delivery that the worker refused itself - a host that the instance
// does not federate with, a host that is suspended - is neither of them.
//
// Source: packages/backend/src/queue/processors/DeliverProcessorService.ts
func ApRequestDelivered(ctx context.Context, pool *db.Pool, succeeded bool) error {
	name := "deliverFailed"
	if succeeded {
		name = "deliverSucceeded"
	}
	commit := Commit{Amounts: map[string]int{name: 1}}
	return NewCounter(pool, ApRequest).Commit(ctx, commit, nil)
}

// ApRequestReceived writes an activity that the instance received down.
//
// The rules are the ones of the upstream ApRequestChart.inbox: the worker of
// the inbox commits `inboxReceived` for every activity that passed the checks
// of the signature, whether the instance carried it out or not.
//
// Source: packages/backend/src/queue/processors/InboxProcessorService.ts
func ApRequestReceived(ctx context.Context, pool *db.Pool) error {
	commit := Commit{Amounts: map[string]int{"inboxReceived": 1}}
	return NewCounter(pool, ApRequest).Commit(ctx, commit, nil)
}

// FederationDelivered writes the result of a delivery of the federation down
// into the chart of the traffic of the federation.
//
// The rules are the ones of the upstream FederationChart.deliverd: a delivery
// that the other instance answered counts the instance of it among the
// instances that were delivered to, and a delivery that failed counts it
// among the instances that the requests of the instance stalled on. The chart
// counts the instances themselves, so the host of the instance is the item
// that the counter holds, and it is named in the punycode, so that an
// instance that the addresses of the federation name with a port that the
// scheme does not need is one instance, and not two.
//
// Source: packages/backend/src/core/chart/charts/federation.ts
func FederationDelivered(ctx context.Context, pool *db.Pool, host string, succeeded bool) error {
	name := "stalled"
	if succeeded {
		name = "deliveredInstances"
	}
	commit := Commit{Items: map[string][]string{name: {federatedinstance.ToPuny(host)}}}
	return NewCounter(pool, Federation).Commit(ctx, commit, nil)
}

// FederationInbox writes an activity that the instance received down into the
// chart of the traffic of the federation.
//
// The rules are the ones of the upstream FederationChart.inbox: the instance
// that the activity came from counts among the instances that the instance of
// the port heard from.
//
// Source: packages/backend/src/core/chart/charts/federation.ts
func FederationInbox(ctx context.Context, pool *db.Pool, host string) error {
	commit := Commit{Items: map[string][]string{"inboxInstances": {federatedinstance.ToPuny(host)}}}
	return NewCounter(pool, Federation).Commit(ctx, commit, nil)
}

// change returns the change of a counter that counts the things that came
// and the things that went.
//
// The first number is the change of the total, the second one the change of
// the things that came and the third one the change of the things that went.
func change(additional bool) (int, int, int) {
	if additional {
		return 1, 1, 0
	}
	return -1, 0, 1
}

// chartsForRemoteUsers tells whether the charts of the accounts count the
// accounts of the other instances.
//
// The upstream backend reads the settings of the instance before every commit
// of the chart of an account of another instance, and the port reads the
// settings the process holds for a moment, so a commit that is asked for by a
// note or a reaction of another instance is not held by the database.
func chartsForRemoteUsers(ctx context.Context, pool *db.Pool) bool {
	settings, err := meta.Load(ctx, pool)
	if err != nil || settings == nil {
		return false
	}
	return settings.EnableChartsForRemoteUser
}

// chartsForInstancesOfTheFederation tells whether the instance counts the
// charts of the instances of the federation.
//
// The upstream backend reads the settings of the instance before every
// commit of the chart of an instance of the federation, and the port reads
// the settings the process holds for a moment, so a commit that is asked for
// by a note of another instance is not held by the database.
func chartsForInstancesOfTheFederation(ctx context.Context, pool *db.Pool) bool {
	settings, err := meta.Load(ctx, pool)
	if err != nil || settings == nil {
		return false
	}
	return settings.EnableChartsForFederatedInstances
}

// InstanceNote writes the change of a note of an instance of the federation
// down into the chart of that instance.
//
// The rules are the ones of the upstream InstanceChart.updateNote: the total
// of the notes moves with the note, the change of the period is counted in
// the counter of the change, and the kinds of the note are counted apart.
//
// Source: packages/backend/src/core/chart/charts/instance.ts (updateNote)
func InstanceNote(ctx context.Context, pool *db.Pool, n *sqlc.Note, additional bool) error {
	if n.UserHost == nil {
		return nil
	}
	if !chartsForInstancesOfTheFederation(ctx, pool) {
		return nil
	}

	total, inc, dec := change(additional)

	normal, renote, reply, withFile := 0, 0, 0, 0
	if n.ReplyID == nil && n.RenoteID == nil {
		normal = total
	}
	if n.RenoteID != nil {
		renote = total
	}
	if n.ReplyID != nil {
		reply = total
	}
	if len(n.FileIDs) > 0 {
		withFile = total
	}

	group := federatedinstance.ToPuny(*n.UserHost)
	commit := Commit{Amounts: map[string]int{
		"notes.total":          total,
		"notes.inc":            inc,
		"notes.dec":            dec,
		"notes.diffs.normal":   normal,
		"notes.diffs.reply":    reply,
		"notes.diffs.renote":   renote,
		"notes.diffs.withFile": withFile,
	}}
	return NewCounter(pool, Instance).Commit(ctx, commit, &group)
}

// InstanceNewUser writes the joining of an account of another instance down
// into the chart of the instance of it.
//
// The rules are the ones of the upstream InstanceChart.newUser: the account
// counts towards the total of the accounts of the instance and towards the
// change of the period.
//
// Source: packages/backend/src/core/chart/charts/instance.ts (newUser)
func InstanceNewUser(ctx context.Context, pool *db.Pool, host string) error {
	if !chartsForInstancesOfTheFederation(ctx, pool) {
		return nil
	}

	group := federatedinstance.ToPuny(host)
	commit := Commit{Amounts: map[string]int{
		"users.total": 1,
		"users.inc":   1,
	}}
	return NewCounter(pool, Instance).Commit(ctx, commit, &group)
}

// InstanceFollowing writes the change of a relation an account of another
// instance holds to an account of the instance down into the chart of the
// instance of the follower.
//
// Source: packages/backend/src/core/chart/charts/instance.ts (updateFollowing)
func InstanceFollowing(ctx context.Context, pool *db.Pool, host string, additional bool) error {
	return instanceRelation(ctx, pool, host, additional, "following")
}

// InstanceFollowers writes the change of a relation an account of the
// instance holds to an account of another instance down into the chart of
// the instance of the followee.
//
// Source: packages/backend/src/core/chart/charts/instance.ts (updateFollowers)
func InstanceFollowers(ctx context.Context, pool *db.Pool, host string, additional bool) error {
	return instanceRelation(ctx, pool, host, additional, "followers")
}

// instanceRelation writes the change of one family of the counters of the
// relations of an instance of the federation down.
func instanceRelation(ctx context.Context, pool *db.Pool, host string, additional bool, family string) error {
	if !chartsForInstancesOfTheFederation(ctx, pool) {
		return nil
	}

	total, inc, dec := change(additional)
	group := federatedinstance.ToPuny(host)
	commit := Commit{Amounts: map[string]int{
		family + ".total": total,
		family + ".inc":   inc,
		family + ".dec":   dec,
	}}
	return NewCounter(pool, Instance).Commit(ctx, commit, &group)
}

// InstanceDrive writes the change of the files of the drive of an instance
// of the federation down into the chart of that instance.
//
// The rules are the ones of the upstream InstanceChart.updateDrive: the total
// of the files moves with the file, and the change of the period is counted
// in the counter of the kind of the change.
//
// The upstream backend counts a file that was taken on into the counters of
// the taking away as well, where the counters of the taking away of the
// drive of the instance itself hold the kind of the change they count: the
// counters of the taking away are written the way the ones of the drive of
// the instance are written here, so that the chart of an instance tells the
// files that left it apart from the ones that reached it.
//
// Source: packages/backend/src/core/chart/charts/instance.ts (updateDrive)
func InstanceDrive(ctx context.Context, pool *db.Pool, f *sqlc.DriveFile, additional bool) error {
	if f.UserHost == nil {
		return nil
	}
	if !chartsForInstancesOfTheFederation(ctx, pool) {
		return nil
	}

	size := int(math.Round(float64(f.Size) / 1000))

	incFiles, incUsage, decFiles, decUsage := 0, 0, 0, 0
	totalFiles := 0
	if additional {
		incFiles, incUsage = 1, size
		totalFiles = 1
	} else {
		decFiles, decUsage = 1, size
		totalFiles = -1
	}

	group := federatedinstance.ToPuny(*f.UserHost)
	commit := Commit{Amounts: map[string]int{
		"drive.totalFiles": totalFiles,
		"drive.incFiles":   incFiles,
		"drive.incUsage":   incUsage,
		"drive.decFiles":   decFiles,
		"drive.decUsage":   decUsage,
	}}
	return NewCounter(pool, Instance).Commit(ctx, commit, &group)
}

// TickFederation counts the five counters of the chart of the federation
// that the instance follows anew, the way the minor tick of the upstream
// backend does every time it runs: the instances of the federation the
// instance follows (sub), the ones that follow it (pub), the ones it does
// both with (pubsub), and the ones of them that are known and answering
// (subActive, pubActive).
//
// The upstream backend sets the counters to the numbers it counted, and the
// port sets them the same way, so a counter that the events of the instance
// cannot follow (a relation that the instance never heard of) is corrected
// with every tick of it.
//
// Source: packages/backend/src/core/chart/charts/federation.ts (tickMinor)
func TickFederation(ctx context.Context, pool *db.Pool) error {
	queries := sqlc.New(pool)

	settings, err := meta.Load(ctx, pool)
	if err != nil {
		return err
	}
	blocked := []string{}
	if settings != nil {
		for _, host := range settings.BlockedHosts {
			blocked = append(blocked, host, "%."+host)
		}
	}

	traffic, err := queries.InstanceChartTrafficOfFederation(ctx, blocked)
	if err != nil {
		return fmt.Errorf("chart: count the instances of the federation: %w", err)
	}

	commit := Commit{Values: map[string]int{
		"sub":       int(traffic.Sub),
		"pub":       int(traffic.Pub),
		"pubsub":    int(traffic.Pubsub),
		"subActive": int(traffic.SubActive),
		"pubActive": int(traffic.PubActive),
	}}
	return NewCounter(pool, Federation).Commit(ctx, commit, nil)
}
