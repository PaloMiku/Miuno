//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package reversi

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var sqlFixturedbtesttestanAccount01 string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// aService returns the service of the games of the instance.
//
// The delay of the start is an hour, so that a test starts a game itself
// rather than waits for the timer.
func aService(pool *db.Pool) *Service {
	service := NewService(sqlc.New(pool), user.NewService(pool, sqlc.New(pool), &config.Config{}))
	service.readyDelay = time.Hour
	service.randomInt = func(int) int { return 0 }
	return service
}

// anAccount writes an account down and answers with it.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) *sqlc.User {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}
	account, err := user.NewService(pool, sqlc.New(pool), &config.Config{}).FindByID(ctx, id)
	if err != nil {
		t.Fatalf("read the account %s: %v", name, err)
	}
	return account
}

// TestAMatchInvitesAndStartsTheGame checks the invitations of two accounts
// and the game the second one makes.
func TestAMatchInvitesAndStartsTheGame(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	game, err := service.MatchSpecificUser(ctx, alice, bob, false)
	if err != nil {
		t.Fatalf("invite bob: %v", err)
	}
	if game != nil {
		t.Fatal("the invitation answered with a game")
	}
	if invitations := service.Invitations(bob.ID); len(invitations) != 1 || invitations[0] != alice.ID {
		t.Fatalf("the invitations of bob are %v", invitations)
	}

	game, err = service.MatchSpecificUser(ctx, bob, alice, false)
	if err != nil {
		t.Fatalf("answer the invitation: %v", err)
	}
	if game == nil {
		t.Fatal("the invitation answered with no game")
	}
	if game.User1ID != alice.ID || game.User2ID != bob.ID || game.IsStarted || game.IsEnded {
		t.Fatalf("the game is %+v", game)
	}
	if len(service.Invitations(bob.ID)) != 0 {
		t.Fatal("the invitation is still there")
	}

	if game, err = service.MatchSpecificUser(ctx, bob, alice, false); err != nil || game == nil || game.ID == "" {
		t.Fatalf("the game of the two accounts is not reused: %v, %v", game, err)
	}

	if err := service.GameReady(ctx, game.ID, alice.ID, true); err != nil {
		t.Fatalf("alice is ready: %v", err)
	}
	if err := service.GameReady(ctx, game.ID, bob.ID, true); err != nil {
		t.Fatalf("bob is ready: %v", err)
	}
	service.startWhenReady(game.ID)

	started, err := service.Get(ctx, game.ID)
	if err != nil {
		t.Fatalf("read the started game: %v", err)
	}
	if !started.IsStarted || started.Black == nil || *started.Black != 1 {
		t.Fatalf("the game did not start as the fixed color: %+v", started)
	}
	if started.CRC32 == nil {
		t.Fatal("the started game has no checksum")
	}
}

// TestAnyUserMatchesTheNewestWaiting checks the queue of the accounts that
// want to play anybody.
func TestAnyUserMatchesTheNewestWaiting(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	game, err := service.MatchAnyUser(ctx, alice, false, false)
	if err != nil || game != nil {
		t.Fatalf("alice waits: %v, %v", game, err)
	}
	game, err = service.MatchAnyUser(ctx, bob, true, false)
	if err != nil {
		t.Fatalf("bob is matched: %v", err)
	}
	if game == nil || game.User1ID != alice.ID || game.User2ID != bob.ID {
		t.Fatalf("the game is %+v", game)
	}
	if !game.NoIrregularRules {
		t.Fatal("the game does not keep the rules bob asked for")
	}
}

// TestCancelWithdrawsTheInvitation checks the withdrawal of an invitation.
func TestCancelWithdrawsTheInvitation(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	if _, err := service.MatchSpecificUser(ctx, alice, bob, false); err != nil {
		t.Fatalf("invite bob: %v", err)
	}
	service.CancelMatchSpecific(alice.ID, bob.ID)
	if invitations := service.Invitations(bob.ID); len(invitations) != 0 {
		t.Fatalf("the invitations of bob are %v", invitations)
	}
}

// TestAMoveIsWrittenAndTheChecksumChanges checks that a stone of the player
// whose turn it is reaches the table.
func TestAMoveIsWrittenAndTheChecksumChanges(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	game := aStartedGame(t, ctx, service, alice, bob)

	before := *game.CRC32
	if err := service.PutStone(ctx, game.ID, alice.ID, 19, nil); err != nil {
		t.Fatalf("put the stone: %v", err)
	}

	updated, err := service.Get(ctx, game.ID)
	if err != nil {
		t.Fatalf("read the game: %v", err)
	}
	if updated.CRC32 == nil || *updated.CRC32 == before {
		t.Fatalf("the checksum did not change: %v", updated.CRC32)
	}
	rows, err := DecodeLogs(updated.Logs)
	if err != nil || len(rows) != 1 || len(rows[0]) != 4 || rows[0][3] != 19 {
		t.Fatalf("the logs are %v, %v", rows, err)
	}
}

// TestSurrenderEndsTheGame checks the end of a game that one player gave up.
func TestSurrenderEndsTheGame(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	game := aStartedGame(t, ctx, service, alice, bob)

	if err := service.Surrender(ctx, game.ID, alice.ID); err != nil {
		t.Fatalf("surrender: %v", err)
	}
	ended, err := service.Get(ctx, game.ID)
	if err != nil {
		t.Fatalf("read the game: %v", err)
	}
	if !ended.IsEnded || ended.WinnerID == nil || *ended.WinnerID != bob.ID {
		t.Fatalf("the game is %+v", ended)
	}
	if ended.SurrenderedUserID == nil || *ended.SurrenderedUserID != alice.ID {
		t.Fatalf("the account that gave up is %v", ended.SurrenderedUserID)
	}

	if err := service.Surrender(ctx, game.ID, alice.ID); !errors.Is(err, ErrGameEnded) {
		t.Fatalf("the second surrender answers %v, want ErrGameEnded", err)
	}
}

// TestTheTimeoutEndsTheGame checks the end of a game whose turn ran out.
func TestTheTimeoutEndsTheGame(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := aService(pool)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")

	now := time.Now()
	service.now = func() time.Time { return now }
	id := mid.AID(now.Add(-100 * time.Second))
	black := int32(1)
	crc := "0"
	if err := sqlc.New(pool).ReversiGameCreate(ctx, sqlc.ReversiGameCreateParams{
		ID:      id,
		User1ID: alice.ID,
		User2ID: bob.ID,
		Map:     append([]string(nil), defaultMap...),
	}); err != nil {
		t.Fatalf("write the game: %v", err)
	}
	if err := sqlc.New(pool).ReversiGameStart(ctx, sqlc.ReversiGameStartParams{
		Moment: pgtype.Timestamptz{Time: now.Add(-100 * time.Second), Valid: true},
		Black:  black,
		CRC32:  crc,
		ID:     id,
	}); err != nil {
		t.Fatalf("start the game: %v", err)
	}

	if err := service.CheckTimeout(ctx, id); err != nil {
		t.Fatalf("check the timeout: %v", err)
	}
	ended, err := service.Get(ctx, id)
	if err != nil {
		t.Fatalf("read the game: %v", err)
	}
	if !ended.IsEnded || ended.WinnerID == nil || *ended.WinnerID != bob.ID {
		t.Fatalf("the game is %+v", ended)
	}
	if ended.TimeoutUserID == nil || *ended.TimeoutUserID != alice.ID {
		t.Fatalf("the account that ran out of time is %v", ended.TimeoutUserID)
	}
}

// aStartedGame makes a game whose two players are ready and answers it.
func aStartedGame(t *testing.T, ctx context.Context, service *Service, alice, bob *sqlc.User) *sqlc.ReversiGame {
	t.Helper()

	game, err := service.MatchSpecificUser(ctx, alice, bob, false)
	if err != nil || game != nil {
		t.Fatalf("invite bob: %v, %v", game, err)
	}
	game, err = service.MatchSpecificUser(ctx, bob, alice, false)
	if err != nil || game == nil {
		t.Fatalf("answer the invitation: %v, %v", game, err)
	}
	if err := service.GameReady(ctx, game.ID, alice.ID, true); err != nil {
		t.Fatalf("alice is ready: %v", err)
	}
	if err := service.GameReady(ctx, game.ID, bob.ID, true); err != nil {
		t.Fatalf("bob is ready: %v", err)
	}
	service.startWhenReady(game.ID)

	started, err := service.Get(ctx, game.ID)
	if err != nil || !started.IsStarted {
		t.Fatalf("the game did not start: %v, %v", started, err)
	}
	return started
}
