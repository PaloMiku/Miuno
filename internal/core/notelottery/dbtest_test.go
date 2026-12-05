//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notelottery_test

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/notelottery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

type capturedLotteryNotification struct {
	recipientID    string
	notificationID string
	eventType      string
	lotteryID      string
}

type lotteryNotificationWriter struct {
	mu         sync.Mutex
	err        error
	deliveries []capturedLotteryNotification
	callCount  int
}

func (w *lotteryNotificationWriter) CreateNoteLotteryNotification(_ context.Context, recipientID, notificationID, eventType, lotteryID string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.callCount++
	if w.err != nil {
		return w.err
	}
	w.deliveries = append(w.deliveries, capturedLotteryNotification{
		recipientID: recipientID, notificationID: notificationID, eventType: eventType, lotteryID: lotteryID,
	})
	return nil
}

func (w *lotteryNotificationWriter) snapshot() []capturedLotteryNotification {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]capturedLotteryNotification(nil), w.deliveries...)
}

//go:embed testdata/sql/dbtest_test/anAccount-01.sql
var accountFixture string

//go:embed testdata/sql/dbtest_test/aNote-01.sql
var noteFixture string

//go:embed testdata/sql/dbtest_test/changeAudit-01.sql
var changeAuditFixture string

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func anAccount(t *testing.T, ctx context.Context, pool *db.Pool, name string) string {
	t.Helper()
	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, accountFixture, id, name); err != nil {
		t.Fatalf("create account %s: %v", name, err)
	}
	return id
}

func aNote(t *testing.T, ctx context.Context, pool *db.Pool, ownerID string) string {
	t.Helper()
	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx, noteFixture, id, ownerID); err != nil {
		t.Fatalf("create note: %v", err)
	}
	return id
}

func TestLotteryLifecycleKeepsSnapshotWinnersAndAudit(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	writer := &lotteryNotificationWriter{}
	service := notelottery.NewService(pool, queries).WithNotifications(writer)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	noteID := aNote(t, ctx, pool, alice)
	endsAt := time.Unix(1692803367+60, 0).UTC()
	now := endsAt.Add(-10 * time.Second)

	lottery, err := service.Create(ctx, alice, noteID, 1, endsAt, now)
	if err != nil {
		t.Fatalf("create lottery: %v", err)
	}
	credential, err := service.JoinWithCredential(ctx, lottery.ID, alice, now)
	if err != nil {
		t.Fatalf("alice joins: %v", err)
	}
	retriedCredential, err := service.JoinWithCredential(ctx, lottery.ID, alice, now.Add(time.Second))
	if err != nil || retriedCredential != credential {
		t.Fatalf("retry credential is %q, want %q; error %v", retriedCredential, credential, err)
	}
	if err := service.Join(ctx, lottery.ID, bob, now); err != nil {
		t.Fatalf("bob joins: %v", err)
	}
	if err := service.Leave(ctx, lottery.ID, bob, now); err != nil {
		t.Fatalf("bob leaves: %v", err)
	}
	if err := service.Leave(ctx, lottery.ID, bob, now.Add(time.Second)); err != nil {
		t.Fatalf("repeated bob leave: %v", err)
	}
	if err := service.Join(ctx, lottery.ID, bob, now); err != nil {
		t.Fatalf("bob rejoins: %v", err)
	}
	if _, err := service.Freeze(ctx, lottery.ID, now); !errors.Is(err, notelottery.ErrBeforeDeadline) {
		t.Fatalf("early freeze error is %v", err)
	}

	snapshot, err := service.Freeze(ctx, lottery.ID, endsAt)
	if err != nil {
		t.Fatalf("freeze lottery: %v", err)
	}
	if len(snapshot) != 2 || snapshot[0].Position != 1 || snapshot[1].Position != 2 {
		t.Fatalf("frozen participant order is %+v", snapshot)
	}
	if _, err := service.Freeze(ctx, lottery.ID, endsAt); !errors.Is(err, notelottery.ErrNotOpen) {
		t.Fatalf("duplicate freeze error is %v", err)
	}
	proof := proofForTest(t, lottery, []string{snapshot[0].UserID, snapshot[1].UserID}, endsAt)
	if err := service.RecordWinners(ctx, lottery.ID, proof.Winners, proof.Raw, endsAt.Add(time.Second)); err != nil {
		t.Fatalf("record result: %v", err)
	}
	if err := service.ProcessNotificationOutbox(ctx, endsAt.Add(2*time.Second), nil); err != nil {
		t.Fatalf("deliver winner notification: %v", err)
	}
	deliveries := writer.snapshot()
	if len(deliveries) != 1 || deliveries[0].recipientID != proof.Winners[0] || deliveries[0].eventType != "winner" || deliveries[0].lotteryID != lottery.ID {
		t.Fatalf("winner notifications are %+v", deliveries)
	}

	winners, err := service.Winners(ctx, lottery.ID)
	if err != nil || len(winners) != 1 || winners[0].UserID != proof.Winners[0] {
		t.Fatalf("winners are %+v, error %v", winners, err)
	}
	state, err := service.Read(ctx, lottery.ID)
	if err != nil || state == nil || state.State != notelottery.StateDrawn {
		t.Fatalf("lottery state is %+v, error %v", state, err)
	}
	events, err := service.Audit(ctx, lottery.ID)
	if err != nil || len(events) != 7 || events[0].Action != "created" || events[5].Action != "participants_frozen" || events[6].Action != "draw_recorded" {
		t.Fatalf("audit events are %+v, error %v", events, err)
	}
	if _, err := pool.Exec(ctx, changeAuditFixture, events[0].ID); err == nil {
		t.Fatal("audit event update succeeded")
	}
}

func TestInvalidWinnerRollsBackTheResult(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := notelottery.NewService(pool, sqlc.New(pool))
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	noteID := aNote(t, ctx, pool, alice)
	endsAt := time.Unix(1692803367+60, 0).UTC()
	now := endsAt.Add(-time.Second)
	lottery, err := service.Create(ctx, alice, noteID, 1, endsAt, now)
	if err != nil {
		t.Fatalf("create lottery: %v", err)
	}
	if err := service.Join(ctx, lottery.ID, alice, now); err != nil {
		t.Fatalf("alice joins: %v", err)
	}
	snapshot, err := service.Freeze(ctx, lottery.ID, endsAt)
	if err != nil {
		t.Fatalf("freeze lottery: %v", err)
	}
	proof := proofForTest(t, lottery, []string{snapshot[0].UserID}, endsAt)
	if err := service.RecordWinners(ctx, lottery.ID, []string{bob}, proof.Raw, endsAt); !errors.Is(err, notelottery.ErrInvalidDrawProof) {
		t.Fatalf("invalid winner error is %v", err)
	}
	winners, err := service.Winners(ctx, lottery.ID)
	if err != nil || len(winners) != 0 {
		t.Fatalf("invalid result left winners %+v, error %v", winners, err)
	}
	state, err := service.Read(ctx, lottery.ID)
	if err != nil || state == nil || state.State != notelottery.StateFrozen {
		t.Fatalf("lottery state is %+v, error %v", state, err)
	}
}

func proofForTest(t *testing.T, lottery *sqlc.NoteLottery, participantIDs []string, frozenAt time.Time) struct {
	notelottery.DrawProof
	Raw json.RawMessage
} {
	t.Helper()
	proof, err := notelottery.BuildProof(
		lottery.ID,
		*lottery.SourceNoteID,
		lottery.WinnerCount,
		lottery.EndsAt.Time,
		frozenAt,
		participantIDs,
		lottery.Seed,
		uint64(*lottery.BeaconRound),
		"95a9f9f5b231b7714de1553105d8ffdf3dcda24cfdb1e689319bccf79a9c8ce430a91b811fbfaf763900bc998b5d686a",
	)
	if err != nil {
		t.Fatalf("build valid draw proof: %v", err)
	}
	raw, err := json.Marshal(proof)
	if err != nil {
		t.Fatalf("encode valid draw proof: %v", err)
	}
	return struct {
		notelottery.DrawProof
		Raw json.RawMessage
	}{DrawProof: proof, Raw: raw}
}

func TestCancellationRequiresOwnerAndOpenState(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	writer := &lotteryNotificationWriter{}
	service := notelottery.NewService(pool, sqlc.New(pool)).WithNotifications(writer)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	noteID := aNote(t, ctx, pool, alice)
	now := time.Now().UTC().Truncate(time.Microsecond)
	lottery, err := service.Create(ctx, alice, noteID, 1, now.Add(time.Hour), now)
	if err != nil {
		t.Fatalf("create lottery: %v", err)
	}
	if err := service.Cancel(ctx, lottery.ID, bob, now); !errors.Is(err, notelottery.ErrNoteNotOwned) {
		t.Fatalf("non-owner cancellation error is %v", err)
	}
	if err := service.Join(ctx, lottery.ID, bob, now); err != nil {
		t.Fatalf("bob joins: %v", err)
	}
	if err := service.Cancel(ctx, lottery.ID, alice, now); err != nil {
		t.Fatalf("owner cancellation: %v", err)
	}
	if err := service.ProcessNotificationOutbox(ctx, now, nil); err != nil {
		t.Fatalf("deliver cancellation notifications: %v", err)
	}
	deliveries := writer.snapshot()
	if len(deliveries) != 2 {
		t.Fatalf("cancellation notifications are %+v, want owner and participant", deliveries)
	}
	if deliveries[0].eventType != "cancelled" || deliveries[1].eventType != "cancelled" {
		t.Fatalf("cancellation event types are %+v", deliveries)
	}
	if err := service.Join(ctx, lottery.ID, bob, now); !errors.Is(err, notelottery.ErrNotOpen) {
		t.Fatalf("join after cancellation error is %v", err)
	}
}

func TestAdminListAndCancellationCommitBothAuditRecords(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	writer := &lotteryNotificationWriter{}
	service := notelottery.NewService(pool, queries).WithNotifications(writer)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	firstNote := aNote(t, ctx, pool, alice)
	secondNote := aNote(t, ctx, pool, alice)
	now := time.Now().UTC().Truncate(time.Microsecond)
	first, err := service.Create(ctx, alice, firstNote, 1, now.Add(time.Hour), now)
	if err != nil {
		t.Fatalf("create first lottery: %v", err)
	}
	second, err := service.Create(ctx, alice, secondNote, 1, now.Add(2*time.Hour), now)
	if err != nil {
		t.Fatalf("create second lottery: %v", err)
	}
	if err := service.Join(ctx, first.ID, bob, now); err != nil {
		t.Fatalf("join first lottery: %v", err)
	}

	page, err := service.AdminList(ctx, notelottery.StateOpen, "", 1)
	if err != nil || len(page) != 1 {
		t.Fatalf("first admin page is %+v; error %v", page, err)
	}
	if page[0].ID != second.ID {
		t.Fatalf("newest lottery is %q, want %q", page[0].ID, second.ID)
	}
	page, err = service.AdminList(ctx, notelottery.StateOpen, page[0].ID, 1)
	if err != nil || len(page) != 1 || page[0].ID != first.ID {
		t.Fatalf("cursor page is %+v; error %v", page, err)
	}
	if err := service.CancelForModeration(ctx, first.ID, alice, "  \t  ", now); !errors.Is(err, notelottery.ErrInvalidCancellationReason) {
		t.Fatalf("blank moderator reason error is %v", err)
	}
	if err := service.CancelForModeration(ctx, first.ID, alice, "  spam promotion  ", now); err != nil {
		t.Fatalf("moderator cancellation: %v", err)
	}
	lottery, err := service.Read(ctx, first.ID)
	if err != nil || lottery == nil || lottery.State != notelottery.StateCancelled {
		t.Fatalf("moderator cancellation state is %+v; error %v", lottery, err)
	}
	audit, err := service.Audit(ctx, first.ID)
	if err != nil || len(audit) != 3 {
		t.Fatalf("moderator audit is %+v; error %v", audit, err)
	}
	var actionPayload map[string]string
	if err := json.Unmarshal(audit[len(audit)-1].Payload, &actionPayload); err != nil {
		t.Fatalf("decode moderator audit payload: %v", err)
	}
	if audit[len(audit)-1].Action != "moderator_cancelled" || actionPayload["reason"] != "spam promotion" {
		t.Fatalf("moderator audit event is %+v with payload %+v", audit[len(audit)-1], actionPayload)
	}
	var logType, logReason string
	if err := pool.QueryRow(ctx, `SELECT type, info->>'reason' FROM moderation_log WHERE "userId" = $1`, alice).Scan(&logType, &logReason); err != nil {
		t.Fatalf("read moderation log: %v", err)
	}
	if logType != "cancelNoteLottery" || logReason != "spam promotion" {
		t.Fatalf("moderation log is type %q reason %q", logType, logReason)
	}
	if err := service.ProcessNotificationOutbox(ctx, now, nil); err != nil {
		t.Fatalf("deliver admin cancellation notifications: %v", err)
	}
	if got := len(writer.snapshot()); got != 2 {
		t.Fatalf("admin cancellation delivered %d notifications, want owner and participant", got)
	}
	cancelled, err := service.AdminList(ctx, notelottery.StateCancelled, "", 10)
	if err != nil || len(cancelled) != 1 || cancelled[0].ID != first.ID {
		t.Fatalf("cancelled admin listing is %+v; error %v", cancelled, err)
	}
	if _, err := service.Freeze(ctx, second.ID, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("freeze second lottery: %v", err)
	}
	if err := service.CancelForModeration(ctx, second.ID, alice, "late moderation", now.Add(2*time.Hour)); !errors.Is(err, notelottery.ErrNotOpen) {
		t.Fatalf("cancellation after freeze error is %v", err)
	}
}

func TestNotificationOutboxRetriesWithStableNotificationIDs(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	writer := &lotteryNotificationWriter{err: errors.New("temporary delivery failure")}
	service := notelottery.NewService(pool, sqlc.New(pool)).WithNotifications(writer)
	alice := anAccount(t, ctx, pool, "alice")
	bob := anAccount(t, ctx, pool, "bob")
	noteID := aNote(t, ctx, pool, alice)
	now := time.Now().UTC().Truncate(time.Microsecond)
	lottery, err := service.Create(ctx, alice, noteID, 1, now.Add(time.Hour), now)
	if err != nil {
		t.Fatalf("create lottery: %v", err)
	}
	if err := service.Join(ctx, lottery.ID, bob, now); err != nil {
		t.Fatalf("bob joins: %v", err)
	}
	if err := service.Cancel(ctx, lottery.ID, alice, now); err != nil {
		t.Fatalf("cancel lottery: %v", err)
	}
	firstPass := now.Add(time.Second)
	if err := service.ProcessNotificationOutbox(ctx, firstPass, nil); err == nil {
		t.Fatal("failed notification pass returned no error")
	}
	var retryRows int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.note_lottery_notification_outbox WHERE lottery_id = $1 AND attempts = 1 AND delivered_at IS NULL AND available_at > $2 AND last_error = 'notification delivery failed'`, lottery.ID, firstPass).Scan(&retryRows); err != nil {
		t.Fatalf("read scheduled retry rows: %v", err)
	}
	if retryRows != 2 {
		t.Fatalf("scheduled retry rows = %d, want 2", retryRows)
	}

	writer.mu.Lock()
	writer.err = nil
	writer.mu.Unlock()
	if err := service.ProcessNotificationOutbox(ctx, firstPass.Add(time.Minute), nil); err != nil {
		t.Fatalf("retry notification delivery: %v", err)
	}
	var deliveredRows int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.note_lottery_notification_outbox WHERE lottery_id = $1 AND delivered_at IS NOT NULL AND attempts = 2`, lottery.ID).Scan(&deliveredRows); err != nil {
		t.Fatalf("read delivered rows: %v", err)
	}
	if deliveredRows != 2 || len(writer.snapshot()) != 2 {
		t.Fatalf("delivered rows = %d, notifications = %+v; want two deliveries", deliveredRows, writer.snapshot())
	}
}

func TestConcurrentJoinCreatesOneParticipation(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := notelottery.NewService(pool, sqlc.New(pool))
	alice := anAccount(t, ctx, pool, "alice")
	noteID := aNote(t, ctx, pool, alice)
	now := time.Now().UTC().Truncate(time.Microsecond)
	lottery, err := service.Create(ctx, alice, noteID, 1, now.Add(time.Hour), now)
	if err != nil {
		t.Fatalf("create lottery: %v", err)
	}

	start := make(chan struct{})
	type joinResult struct {
		credential string
		err        error
	}
	results := make(chan joinResult, 2)
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			credential, err := service.JoinWithCredential(ctx, lottery.ID, alice, now)
			results <- joinResult{credential: credential, err: err}
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	credentials := make([]string, 0, 2)
	for result := range results {
		if result.err != nil {
			t.Fatalf("concurrent join returned %v", result.err)
		}
		credentials = append(credentials, result.credential)
	}
	if len(credentials) != 2 || credentials[0] == "" || credentials[0] != credentials[1] {
		t.Fatalf("concurrent joins returned different credentials: %q", credentials)
	}
	var joinAudits int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.note_lottery_audit WHERE lottery_id = $1 AND action = 'joined'`, lottery.ID).Scan(&joinAudits); err != nil {
		t.Fatalf("count join audit events: %v", err)
	}
	if joinAudits != 1 {
		t.Fatalf("concurrent joins wrote %d audit events, want 1", joinAudits)
	}
}

type beaconStub struct {
	signature string
	rounds    []uint64
	err       error
}

func (b *beaconStub) Fetch(_ context.Context, round uint64) (string, error) {
	b.rounds = append(b.rounds, round)
	return b.signature, b.err
}

type concurrentBeaconStub struct {
	mu        sync.Mutex
	calls     int
	rounds    []uint64
	signature string
	bothFetch chan struct{}
}

func (b *concurrentBeaconStub) Fetch(ctx context.Context, round uint64) (string, error) {
	b.mu.Lock()
	b.calls++
	b.rounds = append(b.rounds, round)
	if b.calls == 2 {
		close(b.bothFetch)
	}
	b.mu.Unlock()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-b.bothFetch:
		return b.signature, nil
	case <-ctx.Done():
		return "", ctx.Err()
	case <-timer.C:
		return "", errors.New("second worker did not reach the beacon")
	}
}

func TestDueLotteryRetriesTheCommittedRoundAndStoresVerifiableProof(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := notelottery.NewService(pool, sqlc.New(pool))
	alice := anAccount(t, ctx, pool, "alice")
	noteID := aNote(t, ctx, pool, alice)
	endsAt := time.Unix(1692803367+60, 0).UTC()
	createdAt := endsAt.Add(-time.Second)
	lottery, err := service.Create(ctx, alice, noteID, 1, endsAt, createdAt)
	if err != nil {
		t.Fatalf("create lottery: %v", err)
	}
	if err := service.Join(ctx, lottery.ID, alice, createdAt); err != nil {
		t.Fatalf("join lottery: %v", err)
	}

	beacon := &beaconStub{signature: "not-a-signature"}
	if err := service.ProcessDue(ctx, endsAt, beacon); err == nil {
		t.Fatal("an invalid beacon signature completed a draw")
	}
	state, err := service.Read(ctx, lottery.ID)
	if err != nil || state.State != notelottery.StateFrozen {
		t.Fatalf("failed draw state is %+v, error %v; want frozen", state, err)
	}

	// A new service instance models a process restart: the frozen state and
	// committed round must be enough to resume without in-memory job state.
	service = notelottery.NewService(pool, sqlc.New(pool))
	beacon.signature = "95a9f9f5b231b7714de1553105d8ffdf3dcda24cfdb1e689319bccf79a9c8ce430a91b811fbfaf763900bc998b5d686a"
	if err := service.ProcessDue(ctx, endsAt, beacon); err != nil {
		t.Fatalf("retry committed beacon round: %v", err)
	}
	if len(beacon.rounds) != 2 || beacon.rounds[0] != 42 || beacon.rounds[1] != 42 {
		t.Fatalf("worker requested rounds %v, want round 42 on both attempts", beacon.rounds)
	}
	state, err = service.Read(ctx, lottery.ID)
	if err != nil || state.State != notelottery.StateDrawn || !json.Valid(state.Proof) {
		t.Fatalf("successful draw state is %+v, error %v", state, err)
	}
	var proof notelottery.DrawProof
	if err := json.Unmarshal(state.Proof, &proof); err != nil {
		t.Fatalf("decode persisted proof: %v", err)
	}
	if err := notelottery.VerifyProof(proof); err != nil {
		t.Fatalf("verify persisted proof: %v", err)
	}
}

func TestJoinRacingDeadlineFreezeIsSerialized(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := notelottery.NewService(pool, sqlc.New(pool))
	owner := anAccount(t, ctx, pool, "deadline owner")
	participant := anAccount(t, ctx, pool, "deadline participant")
	noteID := aNote(t, ctx, pool, owner)
	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	endsAt := createdAt.Add(time.Second)
	lottery, err := service.Create(ctx, owner, noteID, 1, endsAt, createdAt)
	if err != nil {
		t.Fatalf("create lottery: %v", err)
	}

	start := make(chan struct{})
	joinResult := make(chan error, 1)
	freezeResult := make(chan error, 1)
	go func() {
		<-start
		joinResult <- service.Join(ctx, lottery.ID, participant, endsAt.Add(-time.Nanosecond))
	}()
	go func() {
		<-start
		_, err := service.Freeze(ctx, lottery.ID, endsAt)
		freezeResult <- err
	}()
	close(start)

	joinErr := <-joinResult
	if joinErr != nil && !errors.Is(joinErr, notelottery.ErrNotOpen) {
		t.Fatalf("deadline-racing join returned %v", joinErr)
	}
	if err := <-freezeResult; err != nil {
		t.Fatalf("freeze at the deadline: %v", err)
	}
	snapshot, err := service.Participants(ctx, lottery.ID)
	if err != nil {
		t.Fatalf("read frozen participants: %v", err)
	}
	wantParticipants := 0
	if joinErr == nil {
		wantParticipants = 1
	}
	if len(snapshot) != wantParticipants {
		t.Fatalf("frozen snapshot has %d participants after join error %v, want %d", len(snapshot), joinErr, wantParticipants)
	}
}

func TestConcurrentDueWorkersPersistOneDrawAndNotification(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	writer := &lotteryNotificationWriter{}
	firstWorker := notelottery.NewService(pool, sqlc.New(pool)).WithNotifications(writer)
	secondWorker := notelottery.NewService(pool, sqlc.New(pool)).WithNotifications(writer)
	owner := anAccount(t, ctx, pool, "multi worker owner")
	noteID := aNote(t, ctx, pool, owner)
	endsAt := time.Unix(1692803367+60, 0).UTC()
	createdAt := endsAt.Add(-time.Second)
	lottery, err := firstWorker.Create(ctx, owner, noteID, 1, endsAt, createdAt)
	if err != nil {
		t.Fatalf("create lottery: %v", err)
	}
	if err := firstWorker.Join(ctx, lottery.ID, owner, createdAt); err != nil {
		t.Fatalf("join lottery: %v", err)
	}

	beacon := &concurrentBeaconStub{
		signature: "95a9f9f5b231b7714de1553105d8ffdf3dcda24cfdb1e689319bccf79a9c8ce430a91b811fbfaf763900bc998b5d686a",
		bothFetch: make(chan struct{}),
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var workers sync.WaitGroup
	for _, service := range []*notelottery.Service{firstWorker, secondWorker} {
		workers.Add(1)
		go func(service *notelottery.Service) {
			defer workers.Done()
			<-start
			results <- service.ProcessDue(ctx, endsAt, beacon)
		}(service)
	}
	close(start)
	workers.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatalf("concurrent worker failed: %v", err)
		}
	}

	beacon.mu.Lock()
	if beacon.calls != 2 || len(beacon.rounds) != 2 || beacon.rounds[0] != 42 || beacon.rounds[1] != 42 {
		t.Fatalf("concurrent workers fetched %d rounds %v, want the same round 42", beacon.calls, beacon.rounds)
	}
	beacon.mu.Unlock()
	state, err := firstWorker.Read(ctx, lottery.ID)
	if err != nil || state.State != notelottery.StateDrawn {
		t.Fatalf("lottery state is %+v, error %v; want drawn", state, err)
	}
	winners, err := firstWorker.Winners(ctx, lottery.ID)
	if err != nil || len(winners) != 1 {
		t.Fatalf("persisted winners are %+v, error %v; want one winner", winners, err)
	}
	audit, err := firstWorker.Audit(ctx, lottery.ID)
	if err != nil {
		t.Fatalf("read draw audit: %v", err)
	}
	drawRecords := 0
	for _, event := range audit {
		if event.Action == "draw_recorded" {
			drawRecords++
		}
	}
	if drawRecords != 1 {
		t.Fatalf("audit contains %d draw records, want one", drawRecords)
	}
	if err := firstWorker.ProcessNotificationOutbox(ctx, endsAt.Add(time.Second), nil); err != nil {
		t.Fatalf("deliver winner notification: %v", err)
	}
	if err := secondWorker.ProcessNotificationOutbox(ctx, endsAt.Add(time.Second), nil); err != nil {
		t.Fatalf("repeat notification outbox scan: %v", err)
	}
	if got := len(writer.snapshot()); got != 1 {
		t.Fatalf("concurrent workers delivered %d notifications, want one", got)
	}
}
