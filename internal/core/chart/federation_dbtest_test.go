//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package chart

import (
	"context"
	_ "embed"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/federation_dbtest_test/TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew-01.sql
var sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew01 string

//go:embed testdata/sql/federation_dbtest_test/TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew-02.sql
var sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew02 string

//go:embed testdata/sql/federation_dbtest_test/TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew-03.sql
var sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew03 string

//go:embed testdata/sql/federation_dbtest_test/TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew-04.sql
var sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew04 string

//go:embed testdata/sql/federation_dbtest_test/TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew-05.sql
var sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew05 string

//go:embed testdata/sql/federation_dbtest_test/TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew-06.sql
var sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew06 string

//go:embed testdata/sql/federation_dbtest_test/TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew-07.sql
var sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew07 string

// TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew checks that the
// tick of the chart of the federation counts the instances of the federation
// the instance follows (sub), the ones that follow it (pub), the ones it
// does both with (pubsub) and the ones of them that are known and answering
// (subActive, pubActive) from the tables the counters follow.
//
// The counters count the relations of the federation that the instance never
// heard of as well, so the minor tick of the upstream backend counts them
// anew from the tables instead of raising them by the events of the
// instance.
//
// Source: packages/backend/src/core/chart/charts/federation.ts (tickMinor)
func TestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	// The settings of the instance name one instance of the federation as
	// one the instance federates with not at all, and they are put back the
	// way they were at the end.
	if _, err := pool.Exec(ctx, sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew01); err != nil {
		t.Fatalf("write the settings of the instance: %v", err)
	}
	meta.Forget()
	defer func() {
		if _, err := pool.Exec(ctx, sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew02); err != nil {
			t.Errorf("put the settings of the instance back: %v", err)
		}
		meta.Forget()
	}()

	// The instance of the port, and the instances of the federation: one
	// that answers, one that stopped answering, one the instance of the port
	// suspended, and one it blocked.
	accounts := map[string]string{"local": "local"}
	if _, err := pool.Exec(ctx, sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew03); err != nil {
		t.Fatalf("write the account of the instance: %v", err)
	}
	for _, host := range []string{"remote.example", "gone.example", "suspended.example", "blocked.example"} {
		id := mid.AID(time.Now())
		accounts[host] = id
		if _, err := pool.Exec(ctx, sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew04,
			id, host, host, "https://"+host+"/users/"+host); err != nil {
			t.Fatalf("write the account of %s: %v", host, err)
		}
	}
	for _, instance := range []struct {
		host  string
		state string
		gone  bool
	}{
		{"remote.example", "none", false},
		{"gone.example", "none", true},
		{"suspended.example", "manuallySuspended", false},
		{"blocked.example", "none", false},
	} {
		if _, err := pool.Exec(ctx, sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew05,
			mid.AID(time.Now()), instance.host, instance.state, instance.gone); err != nil {
			t.Fatalf("write the instance %s: %v", instance.host, err)
		}
	}

	// The relations: the instance follows remote.example and gone.example,
	// remote.example and gone.example follow the instance, and the instance
	// that is blocked and the one that is suspended follow it as well. The
	// host of the follower and of the followee is what the tick counts, and
	// the account of the instance holds no host.
	relations := []struct {
		follower, followee string
	}{
		{"local", "remote.example"},
		{"local", "gone.example"},
		{"remote.example", "local"},
		{"gone.example", "local"},
		{"blocked.example", "local"},
		{"suspended.example", "local"},
	}
	for index, relation := range relations {
		followerHost, follower := hostOf(relation.follower, accounts)
		followeeHost, followee := hostOf(relation.followee, accounts)
		if _, err := pool.Exec(ctx, sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew06,
			mid.AID(time.Now().Add(time.Duration(index)*time.Millisecond)), follower, followee, followerHost, followeeHost); err != nil {
			t.Fatalf("write the relation %s -> %s: %v", relation.follower, relation.followee, err)
		}
	}

	if err := TickFederation(ctx, pool); err != nil {
		t.Fatalf("count the traffic of the federation anew: %v", err)
	}

	var sub, pub, pubsub, subActive, pubActive int
	if err := pool.QueryRow(ctx, sqlFixturefederationdbtesttestTestTheTickOfTheChartOfTheFederationCountsTheTrafficAnew07).Scan(&sub, &pub, &pubsub, &subActive, &pubActive); err != nil {
		t.Fatalf("read the chart of the federation: %v", err)
	}
	if sub != 2 || pub != 2 || pubsub != 2 {
		t.Fatalf("the chart of the federation holds sub %d, pub %d, pubsub %d, want 2, 2, 2", sub, pub, pubsub)
	}
	if subActive != 1 || pubActive != 1 {
		t.Fatalf("the chart of the federation holds subActive %d, pubActive %d, want 1, 1", subActive, pubActive)
	}
}

// hostOf answers the identifier of the account a name of the test names and
// the host the row of a relation holds for it, or nothing for the account of
// the instance.
func hostOf(name string, accounts map[string]string) (*string, string) {
	id := accounts[name]
	if name == "local" {
		return nil, id
	}
	return &name, id
}
