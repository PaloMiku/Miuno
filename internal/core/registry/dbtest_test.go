//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package registry_test

import (
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/registry"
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

// anAccount writes an account down and answers with its identifier.
//
// The registry belongs to an account, and the table of the registry holds a
// key that points at one, so a test that writes an item needs an account.
func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) string {
	t.Helper()

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturedbtesttestanAccount01, id, name); err != nil {
		t.Fatalf("write the account %s: %v", name, err)
	}
	return id
}

// The items of the instance and the items of an application are apart.
//
// The upstream implementation separates the two by their domain, and a domain
// that is not there is the domain of the instance itself. The condition that
// holds both cases is written in the query of the compiler, and it is what
// this test is written for: an item of the instance is not an item of an
// application, and the other way round.
func TestTheItemsOfTheInstanceAndOfAnApplicationAreApart(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := registry.NewService(pool, sqlc.New(pool))

	account := anAccount(t, ctx, pool, "owner")
	scope := []string{"client", "theme"}
	key := "theme"

	if err := service.Set(ctx, account, nil, scope, key, "dark"); err != nil {
		t.Fatalf("write the item of the instance: %v", err)
	}

	domain := "app.example.com"
	if err := service.Set(ctx, account, &domain, scope, key, "light"); err != nil {
		t.Fatalf("write the item of the application: %v", err)
	}

	// The item of the instance is the item of the instance, and the item of
	// the application does not answer for it.
	item, err := service.Item(ctx, account, nil, scope, key)
	if err != nil {
		t.Fatalf("read the item of the instance: %v", err)
	}
	if item == nil {
		t.Fatalf("the item of the instance is not among the items of the registry")
	}
	if item.Domain != nil {
		t.Errorf("the item of the instance carries the domain %q", *item.Domain)
	}

	item, err = service.Item(ctx, account, &domain, scope, key)
	if err != nil {
		t.Fatalf("read the item of the application: %v", err)
	}
	if item == nil {
		t.Fatalf("the item of the application is not among the items of the registry")
	}
	if item.Domain == nil || *item.Domain != domain {
		t.Errorf("the item of the application carries the domain %v, want %q", item.Domain, domain)
	}

	// A domain that is not the one of an item does not answer for it, and a
	// domain that is not there does not answer for the item of an
	// application.
	other := "other.example.com"
	item, err = service.Item(ctx, account, &other, scope, key)
	if err != nil {
		t.Fatalf("read the item of another application: %v", err)
	}
	if item != nil {
		t.Fatalf("the item of another application answered for the item of the instance")
	}
}

// An item that is written twice is one item.
//
// The upstream implementation writes the item when it is there and inserts it
// otherwise, and the item of a scope is named by its key: an item that is
// written twice under the same key is one item with the value of the last
// write.
func TestAnItemWrittenTwiceIsOneItem(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := registry.NewService(pool, sqlc.New(pool))

	account := anAccount(t, ctx, pool, "writer")
	scope := []string{"client"}
	key := "theme"

	if err := service.Set(ctx, account, nil, scope, key, "dark"); err != nil {
		t.Fatalf("write the item: %v", err)
	}
	if err := service.Set(ctx, account, nil, scope, key, "light"); err != nil {
		t.Fatalf("write the item again: %v", err)
	}

	items, err := service.Items(ctx, account, nil, scope)
	if err != nil {
		t.Fatalf("read the items: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("the scope holds %d items, want the one that was written twice", len(items))
	}

	var value any
	if err := json.Unmarshal(items[0].Value, &value); err != nil {
		t.Fatalf("read the value of the item: %v", err)
	}
	if value != "light" {
		t.Errorf("the item holds %v, want the value of the last write", value)
	}
}

// An item that is not there is not an error.
//
// The endpoint tells "no such key" from a failure of the database, and the
// answer of the service for an item that is not there is no item and no
// failure.
func TestAnItemThatIsNotThereIsNotAnError(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := registry.NewService(pool, sqlc.New(pool))

	account := anAccount(t, ctx, pool, "reader")

	item, err := service.Item(ctx, account, nil, []string{"client"}, "theme")
	if err != nil {
		t.Fatalf("read an item that is not there: %v", err)
	}
	if item != nil {
		t.Fatalf("an item that is not there answered for one")
	}
}

// An item that is taken away is gone.
//
// The upstream implementation takes away every item that matches, which is
// one item at most, because the key and the scope name an item.
func TestAnItemTakenAwayIsGone(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := registry.NewService(pool, sqlc.New(pool))

	account := anAccount(t, ctx, pool, "remover")
	scope := []string{"client"}
	key := "theme"

	if err := service.Set(ctx, account, nil, scope, key, "dark"); err != nil {
		t.Fatalf("write the item: %v", err)
	}
	if err := service.Remove(ctx, account, nil, scope, key); err != nil {
		t.Fatalf("take the item away: %v", err)
	}

	item, err := service.Item(ctx, account, nil, scope, key)
	if err != nil {
		t.Fatalf("read the item that was taken away: %v", err)
	}
	if item != nil {
		t.Fatalf("the item that was taken away is still among the items of the registry")
	}
}

// The scopes of a user are the scopes of one domain and the scopes of
// another.
//
// The upstream implementation groups the scopes by their domain, and it
// compares the scopes by their parts, so that two scopes with the same parts
// are the same scope.
func TestTheScopesAreGroupedByTheirDomain(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := registry.NewService(pool, sqlc.New(pool))

	account := anAccount(t, ctx, pool, "grouper")
	domain := "app.example.com"

	if err := service.Set(ctx, account, nil, []string{"client"}, "theme", "dark"); err != nil {
		t.Fatalf("write the item of the instance: %v", err)
	}
	if err := service.Set(ctx, account, nil, []string{"client", "theme"}, "colour", "blue"); err != nil {
		t.Fatalf("write the second item of the instance: %v", err)
	}
	if err := service.Set(ctx, account, &domain, []string{"client"}, "theme", "light"); err != nil {
		t.Fatalf("write the item of the application: %v", err)
	}

	scopes, err := service.ScopesAndDomains(ctx, account)
	if err != nil {
		t.Fatalf("read the scopes: %v", err)
	}
	if len(scopes) != 2 {
		t.Fatalf("the account holds %d groups of scopes, want the instance and the application", len(scopes))
	}

	if scopes[0].Domain != nil {
		t.Errorf("the first group carries the domain %q, want the instance", *scopes[0].Domain)
	}
	if len(scopes[0].Scopes) != 2 {
		t.Errorf("the instance holds %d scopes, want the two of them", len(scopes[0].Scopes))
	}
	if scopes[1].Domain == nil || *scopes[1].Domain != domain {
		t.Errorf("the second group carries the domain %v, want %q", scopes[1].Domain, domain)
	}
	if len(scopes[1].Scopes) != 1 {
		t.Errorf("the application holds %d scopes, want the one of it", len(scopes[1].Scopes))
	}
}
