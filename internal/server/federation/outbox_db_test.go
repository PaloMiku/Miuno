//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

// TestTheClaimOfTheOutboxTakesTheOldestEventOfEachNote checks the order of the
// outbox: the events of one note are delivered in the order they were
// written, and the events of two notes are told apart.
//
// A page carries the oldest event of every note and nothing that is behind
// one, so an event of a note that was edited or withdrawn waits for the write
// that came before it.
func TestTheClaimOfTheOutboxTakesTheOldestEventOfEachNote(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)

	write := func(noteID, payload string) {
		t.Helper()
		if err := queries.NoteFederationEventCreate(ctx, sqlc.NoteFederationEventCreateParams{
			NoteID:  noteID,
			Payload: []byte(payload),
		}); err != nil {
			t.Fatalf("write the event %s: %v", payload, err)
		}
	}

	write("a", `{"step":1}`)
	write("a", `{"step":2}`)
	write("b", `{"step":3}`)
	write("a", `{"step":4}`)
	write("b", `{"step":5}`)

	claim := func(token string) []sqlc.NoteFederationEventClaimRow {
		t.Helper()
		events, err := queries.NoteFederationEventClaim(ctx, sqlc.NoteFederationEventClaimParams{
			LeaseToken: &token,
			Batch:      noteDeliveryBatch,
		})
		if err != nil {
			t.Fatalf("claim the events: %v", err)
		}
		return events
	}

	acknowledge := func(token string, events []sqlc.NoteFederationEventClaimRow) {
		t.Helper()
		ids := make([]int64, 0, len(events))
		for _, event := range events {
			ids = append(ids, event.ID)
		}
		written, err := queries.NoteFederationEventAck(ctx, sqlc.NoteFederationEventAckParams{
			IDs:        ids,
			LeaseToken: &token,
		})
		if err != nil {
			t.Fatalf("acknowledge the events: %v", err)
		}
		if written != int64(len(events)) {
			t.Fatalf("%d of the %d events were acknowledged", written, len(events))
		}
	}

	// The payload of an event is a document of the database, so it comes back
	// with the spacing of the type rather than the one it was written with.
	expect := func(events []sqlc.NoteFederationEventClaimRow, want ...int) {
		t.Helper()
		got := make([]int, 0, len(events))
		for _, event := range events {
			var payload struct{ Step int }
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				t.Fatalf("read the event: %v", err)
			}
			got = append(got, payload.Step)
		}
		if len(got) != len(want) {
			t.Fatalf("the page holds the steps %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("the page holds the steps %v, want %v", got, want)
			}
		}
	}

	first := claim("one")
	expect(first, 1, 3)

	// A claim that runs beside this one takes nothing of the page: the lease
	// of the events is held by the first.
	expect(claim("two"))

	acknowledge("one", first)

	// The events behind the page are the ones of the next claim, and they are
	// read in the order they were written.
	second := claim("two")
	expect(second, 2, 5)

	acknowledge("two", second)

	expect(claim("three"), 4)
}
