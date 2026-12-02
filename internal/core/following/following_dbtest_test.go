//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package following

import (
	"context"
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/following_dbtest_test/TestAcceptingRemoteFollowDoesNotSendAnotherFollow-01.sql
var sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow01 string

//go:embed testdata/sql/following_dbtest_test/TestAcceptingRemoteFollowDoesNotSendAnotherFollow-02.sql
var sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow02 string

//go:embed testdata/sql/following_dbtest_test/TestAcceptingRemoteFollowDoesNotSendAnotherFollow-03.sql
var sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow03 string

//go:embed testdata/sql/following_dbtest_test/TestAcceptingRemoteFollowDoesNotSendAnotherFollow-04.sql
var sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow04 string

//go:embed testdata/sql/following_dbtest_test/TestAcceptingRemoteFollowDoesNotSendAnotherFollow-05.sql
var sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow05 string

//go:embed testdata/sql/following_dbtest_test/TestAcceptingRemoteFollowDoesNotSendAnotherFollow-06.sql
var sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow06 string

//go:embed testdata/sql/following_dbtest_test/TestAcceptingRemoteFollowDoesNotSendAnotherFollow-07.sql
var sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow07 string

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

type recordingDeliverer struct{ follows int }

func (d *recordingDeliverer) DeliverFollow(context.Context, *sqlc.User, *sqlc.User, string) error {
	d.follows++
	return nil
}
func (*recordingDeliverer) DeliverUndoFollow(context.Context, *sqlc.User, *sqlc.User) error {
	return nil
}
func (*recordingDeliverer) DeliverAccept(context.Context, *sqlc.User, *sqlc.User, string) error {
	return nil
}
func (*recordingDeliverer) DeliverReject(context.Context, *sqlc.User, *sqlc.User, string) error {
	return nil
}

func TestAcceptingRemoteFollowDoesNotSendAnotherFollow(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	cfg := &config.Config{}
	queries := sqlc.New(pool)
	account := func(name string, host *string) *sqlc.User {
		t.Helper()
		id := mid.AID(time.Now())
		if _, err := pool.Exec(ctx, sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow01, id, name, host); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow02, id, host); err != nil {
			t.Fatal(err)
		}
		u, err := user.NewService(pool, queries, cfg).FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	host := "remote.example"
	local, remote := account("alice", nil), account("bob", &host)
	if _, err := pool.Exec(ctx, sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow03, host); err != nil {
		t.Fatal(err)
	}
	deliverer := &recordingDeliverer{}
	svc := NewService(pool, queries, cfg, WithDeliverer(deliverer))
	if err := svc.CreateFollowRequest(ctx, local, remote, nil, ""); err != nil {
		t.Fatal(err)
	}
	if deliverer.follows != 1 {
		t.Fatalf("sent %d follow requests, want 1", deliverer.follows)
	}
	if err := svc.AcceptFollowRequest(ctx, remote, local); err != nil {
		t.Fatal(err)
	}
	if deliverer.follows != 1 {
		t.Fatalf("sent %d follow requests after acceptance, want 1", deliverer.follows)
	}
	var following int
	if err := pool.QueryRow(ctx, sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow04, host).Scan(&following); err != nil || following != 1 {
		t.Fatalf("remote instance has %d local followers, want 1: %v", following, err)
	}
	if err := svc.Unfollow(ctx, local, remote, true); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow05, host).Scan(&following); err != nil || following != 0 {
		t.Fatalf("remote instance has %d local followers after unfollow, want 0: %v", following, err)
	}
	if err := svc.insertFollowing(ctx, local, remote, FollowOptions{Silent: true}, false); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow06, host).Scan(&following); err != nil || following != 1 {
		t.Fatalf("remote instance has %d follows of local users, want 1: %v", following, err)
	}
	if err := svc.Unfollow(ctx, remote, local, true); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, sqlFixturefollowingdbtesttestTestAcceptingRemoteFollowDoesNotSendAnotherFollow07, host).Scan(&following); err != nil || following != 0 {
		t.Fatalf("remote instance has %d follows after unfollow, want 0: %v", following, err)
	}
}
