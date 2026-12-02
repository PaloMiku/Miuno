//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webhookqueue

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

//go:embed testdata/sql/webhookqueue_dbtest_test/aWebhook-01.sql
var sqlFixturewebhookqueuedbtesttestaWebhook01 string

//go:embed testdata/sql/webhookqueue_dbtest_test/aWebhook-02.sql
var sqlFixturewebhookqueuedbtesttestaWebhook02 string

//go:embed testdata/sql/webhookqueue_dbtest_test/latestStatus-01.sql
var sqlFixturewebhookqueuedbtesttestlatestStatus01 string

// aWebhook writes an account and a webhook of it down and answers with the
// identifier of the webhook.
func aWebhook(t *testing.T, ctx context.Context, pool *db.Pool, target string) (userID string, webhookID string) {
	t.Helper()

	userID = mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturewebhookqueuedbtesttestaWebhook01, userID, "hook-"+userID); err != nil {
		t.Fatalf("write the account: %v", err)
	}

	webhookID = mid.AID(time.Now())
	if _, err := pool.Exec(ctx, sqlFixturewebhookqueuedbtesttestaWebhook02, webhookID, userID, target); err != nil {
		t.Fatalf("write the webhook: %v", err)
	}
	return userID, webhookID
}

// latestStatus reads the status that the webhook recorded for its last request.
func latestStatus(t *testing.T, ctx context.Context, pool *db.Pool, webhookID string) *int32 {
	t.Helper()

	var status *int32
	if err := pool.QueryRow(ctx, sqlFixturewebhookqueuedbtesttestlatestStatus01, webhookID).Scan(&status); err != nil {
		t.Fatalf("read the status of the webhook: %v", err)
	}
	return status
}

// TestTheDeliveryRecordsTheStatusOfTheAnswer holds that the status of the
// answer of a webhook is the status of the answer, and that a request that
// never reached the webhook is recorded as a failure.
func TestTheDeliveryRecordsTheStatusOfTheAnswer(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)

	p := &Processor{Pool: pool, Queries: queries, Config: &config.Config{AllowedPrivateNetworks: []string{"127.0.0.1/32"}}}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	userID, hookID := aWebhook(t, ctx, pool, server.URL)
	data, err := json.Marshal(jobData{
		Type:      "note",
		Content:   map[string]any{},
		WebhookID: hookID,
		UserID:    userID,
		To:        server.URL,
		Secret:    "secret",
	})
	if err != nil {
		t.Fatalf("encode the job: %v", err)
	}

	if _, err := p.Handle(ctx, &queue.Job{Data: data}); err != nil {
		t.Fatalf("carry out the delivery: %v", err)
	}
	if status := latestStatus(t, ctx, pool, hookID); status == nil || *status != http.StatusInternalServerError {
		t.Fatalf("the webhook records the status %v, and it records the status of the answer", status)
	}
}

// TestTheDeliveryOfAnAddressThatIsNotThereFails holds that a webhook that
// cannot be reached is recorded and that the job is failed, so that the queue
// tries it again.
func TestTheDeliveryOfAnAddressThatIsNotThereFails(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)

	p := &Processor{Pool: pool, Queries: queries, Config: &config.Config{AllowedPrivateNetworks: []string{"127.0.0.1/32"}}}

	// A server that is closed before the delivery names an address that
	// nothing listens on.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	target := server.URL
	server.Close()

	userID, hookID := aWebhook(t, ctx, pool, target)
	data, err := json.Marshal(jobData{
		Type:      "note",
		Content:   map[string]any{},
		WebhookID: hookID,
		UserID:    userID,
		To:        target,
		Secret:    "secret",
	})
	if err != nil {
		t.Fatalf("encode the job: %v", err)
	}

	if _, err := p.Handle(ctx, &queue.Job{Data: data}); err == nil {
		t.Fatal("the delivery of an address that is not there passed")
	}
	if status := latestStatus(t, ctx, pool, hookID); status == nil || *status != 1 {
		t.Fatalf("the webhook records the status %v, and it records the failed request", status)
	}
}
