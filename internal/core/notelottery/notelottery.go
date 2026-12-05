/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package notelottery owns the lifecycle and persistence of native note lotteries.
package notelottery

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/metrics"
	"github.com/PaloMiku/miuno/internal/mid"
)

var (
	ErrNoSuchLottery             = errors.New("note lottery: no such lottery")
	ErrNoteNotOwned              = errors.New("note lottery: note is missing or belongs to another account")
	ErrInvalidLottery            = errors.New("note lottery: invalid lottery")
	ErrNotOpen                   = errors.New("note lottery: lottery is not open")
	ErrBeforeDeadline            = errors.New("note lottery: deadline has not passed")
	ErrAlreadyParticipating      = errors.New("note lottery: account is already participating")
	ErrNotParticipating          = errors.New("note lottery: account is not participating")
	ErrInvalidWinnerCount        = errors.New("note lottery: invalid winner count")
	ErrWinnerNotInSnapshot       = errors.New("note lottery: winner is not in the frozen participant list")
	ErrInvalidDrawProof          = errors.New("note lottery: invalid draw proof JSON")
	ErrLotteryDisabled           = errors.New("note lottery: disabled by instance settings")
	ErrLotteryPolicyRejected     = errors.New("note lottery: account is not allowed to create lotteries")
	ErrLotteryLimitExceeded      = errors.New("note lottery: active lottery limit exceeded")
	ErrInvalidCancellationReason = errors.New("note lottery: invalid moderation cancellation reason")
)

const (
	StateOpen      = "open"
	StateFrozen    = "frozen"
	StateDrawn     = "drawn"
	StateCancelled = "cancelled"
)

// Service owns lottery state transitions and their audit records.
type Service struct {
	pool          *db.Pool
	queries       *sqlc.Queries
	notifications LotteryNotificationWriter
}

// LotteryNotificationWriter delivers persisted lottery events to accounts.
// The outbox stays in this package so lottery transitions and delivery intent
// share the same database transaction.
type LotteryNotificationWriter interface {
	CreateNoteLotteryNotification(ctx context.Context, recipientID, notificationID, eventType, lotteryID string) error
}

func NewService(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries}
}

func (s *Service) WithNotifications(writer LotteryNotificationWriter) *Service {
	s.notifications = writer
	return s
}

// RunDueWorker scans persisted lotteries immediately and every minute until
// ctx is cancelled. Draws remain recoverable across process restarts.
func (s *Service) RunDueWorker(ctx context.Context, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	client := NewQuicknetBeaconClient()
	process := func() {
		if err := s.ProcessDue(ctx, time.Now().UTC(), client); err != nil && ctx.Err() == nil {
			logger.Warn("note lottery worker could not process all due lotteries", "error", err)
		}
		if err := s.ProcessNotificationOutbox(ctx, time.Now().UTC(), logger); err != nil && ctx.Err() == nil {
			logger.Warn("note lottery worker could not deliver all notifications", "error", err)
		}
	}
	process()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			process()
		}
	}
}

// Create attaches a lottery to a note written by ownerID.
func (s *Service) Create(ctx context.Context, ownerID, noteID string, winnerCount int32, endsAt, now time.Time) (*sqlc.NoteLottery, error) {
	if ownerID == "" || noteID == "" || winnerCount < 1 || winnerCount > 1000 ||
		!endsAt.After(now) || endsAt.After(now.Add(365*24*time.Hour)) {
		return nil, ErrInvalidLottery
	}

	var created sqlc.NoteLottery
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		lottery, err := CreateInTx(ctx, s.queries.WithTx(tx), ownerID, noteID, winnerCount, endsAt, now)
		if err != nil {
			return err
		}
		created = *lottery
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// CreateInTx attaches a lottery to a note inside the caller's transaction.
// It is used by note creation so the note and its activity are all-or-nothing.
func CreateInTx(ctx context.Context, queries *sqlc.Queries, ownerID, noteID string, winnerCount int32, endsAt, now time.Time) (*sqlc.NoteLottery, error) {
	if ownerID == "" || noteID == "" || winnerCount < 1 || winnerCount > 1000 ||
		!endsAt.After(now) || endsAt.After(now.Add(365*24*time.Hour)) {
		return nil, ErrInvalidLottery
	}
	seed, err := NewSeed()
	if err != nil {
		return nil, fmt.Errorf("note lottery: create seed: %w", err)
	}
	seedCommit := SeedCommitment(seed[:])
	seedCommitText := hex.EncodeToString(seedCommit[:])
	beaconRound := int64(RoundAfterDeadline(endsAt))

	lottery, err := queries.NoteLotteryCreate(ctx, sqlc.NoteLotteryCreateParams{
		ID:          mid.AID(now),
		WinnerCount: winnerCount,
		EndsAt:      pgtype.Timestamptz{Time: endsAt, Valid: true},
		NoteID:      noteID,
		OwnerID:     ownerID,
		BeaconRound: &beaconRound,
		Seed:        seed[:],
		SeedCommit:  &seedCommitText,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoteNotOwned
	}
	if err != nil {
		return nil, fmt.Errorf("note lottery: create lottery: %w", err)
	}
	if err := audit(ctx, queries, lottery.ID, &ownerID, "created", map[string]any{
		"winnerCount": winnerCount,
		"endsAt":      endsAt,
		"chainHash":   QuicknetChainHash,
		"round":       lottery.BeaconRound,
		"seedCommit":  seedCommitText,
	}, now); err != nil {
		return nil, err
	}
	return &lottery, nil
}

// Join records one active participation for the account.
func (s *Service) Join(ctx context.Context, lotteryID, userID string, now time.Time) error {
	_, err := s.JoinWithCredential(ctx, lotteryID, userID, now)
	return err
}

// JoinWithCredential joins an account and returns its stable private proof.
// Repeated joins of an active participant return the same credential without
// appending another audit event.
func (s *Service) JoinWithCredential(ctx context.Context, lotteryID, userID string, now time.Time) (string, error) {
	var result string
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		lottery, err := queries.NoteLotteryForUpdate(ctx, lotteryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchLottery
		}
		if err != nil {
			return fmt.Errorf("note lottery: lock lottery for joining: %w", err)
		}
		enabled, err := queries.NoteLotteryInstanceEnabledForShare(ctx)
		if err != nil {
			return fmt.Errorf("note lottery: read instance setting for joining: %w", err)
		}
		if !enabled {
			return ErrLotteryDisabled
		}
		now, err = transitionTime(ctx, queries, now)
		if err != nil {
			return err
		}
		if lottery.State != StateOpen || !lottery.EndsAt.Time.After(now) {
			return ErrNotOpen
		}
		credential, err := newCredential()
		if err != nil {
			return fmt.Errorf("note lottery: make participation credential: %w", err)
		}

		participant, err := queries.NoteLotteryParticipantJoin(ctx, sqlc.NoteLotteryParticipantJoinParams{
			LotteryID:  lotteryID,
			UserID:     userID,
			JoinedAt:   pgtype.Timestamptz{Time: now, Valid: true},
			Credential: credential,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			participant, err = queries.NoteLotteryParticipantRead(ctx, sqlc.NoteLotteryParticipantReadParams{
				LotteryID: lotteryID,
				UserID:    userID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrAlreadyParticipating
			}
			if err != nil {
				return fmt.Errorf("note lottery: read current participation: %w", err)
			}
			if participant.State != "joined" {
				return ErrAlreadyParticipating
			}
			if participant.Credential == "" {
				participant, err = queries.NoteLotteryParticipantCredentialSet(ctx, sqlc.NoteLotteryParticipantCredentialSetParams{
					LotteryID:  lotteryID,
					UserID:     userID,
					Credential: credential,
				})
				if err != nil {
					return fmt.Errorf("note lottery: set missing participation credential: %w", err)
				}
			}
			result = participant.Credential
			return nil
		}
		if err != nil {
			return fmt.Errorf("note lottery: join participant: %w", err)
		}
		if err := audit(ctx, queries, lotteryID, &userID, "joined", map[string]string{"userId": userID}, now); err != nil {
			return err
		}
		result = participant.Credential
		return nil
	})
	if err != nil {
		return "", err
	}
	return result, nil
}

// Leave withdraws the account while keeping its participation history.
func (s *Service) Leave(ctx context.Context, lotteryID, userID string, now time.Time) error {
	return s.changeParticipation(ctx, lotteryID, userID, now)
}

func (s *Service) changeParticipation(ctx context.Context, lotteryID, userID string, now time.Time) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		lottery, err := queries.NoteLotteryForUpdate(ctx, lotteryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchLottery
		}
		if err != nil {
			return fmt.Errorf("note lottery: lock lottery: %w", err)
		}
		now, err = transitionTime(ctx, queries, now)
		if err != nil {
			return err
		}
		if lottery.State != StateOpen || !lottery.EndsAt.Time.After(now) {
			return ErrNotOpen
		}

		_, err = queries.NoteLotteryParticipantLeave(ctx, sqlc.NoteLotteryParticipantLeaveParams{
			LotteryID:   lotteryID,
			UserID:      userID,
			WithdrawnAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			participant, readErr := queries.NoteLotteryParticipantRead(ctx, sqlc.NoteLotteryParticipantReadParams{
				LotteryID: lotteryID,
				UserID:    userID,
			})
			if errors.Is(readErr, pgx.ErrNoRows) {
				return ErrNotParticipating
			}
			if readErr != nil {
				return fmt.Errorf("note lottery: read current participation: %w", readErr)
			}
			if participant.State == "withdrawn" {
				return nil
			}
			return ErrNotParticipating
		}
		if err != nil {
			return fmt.Errorf("note lottery: leave participant: %w", err)
		}
		return audit(ctx, queries, lotteryID, &userID, "left", map[string]string{"userId": userID}, now)
	})
}

func newCredential() (string, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(token[:]), nil
}

// Freeze records the ordered participant list once the deadline has passed.
func (s *Service) Freeze(ctx context.Context, lotteryID string, now time.Time) ([]sqlc.NoteLotterySnapshotEntry, error) {
	var snapshot []sqlc.NoteLotterySnapshotEntry
	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		lottery, err := queries.NoteLotteryForUpdate(ctx, lotteryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchLottery
		}
		if err != nil {
			return fmt.Errorf("note lottery: lock lottery for freezing: %w", err)
		}
		now, err = transitionTime(ctx, queries, now)
		if err != nil {
			return err
		}
		if lottery.State != StateOpen {
			return ErrNotOpen
		}
		if lottery.EndsAt.Time.After(now) {
			return ErrBeforeDeadline
		}
		if err := queries.NoteLotterySnapshotInsert(ctx, lotteryID); err != nil {
			return fmt.Errorf("note lottery: freeze participant list: %w", err)
		}
		snapshot, err = queries.NoteLotterySnapshotRead(ctx, lotteryID)
		if err != nil {
			return fmt.Errorf("note lottery: read frozen participant list: %w", err)
		}
		participantIDs := make([]string, len(snapshot))
		for i, participant := range snapshot {
			participantIDs[i] = participant.UserID
		}
		participantsHash := ParticipantsHash(participantIDs)
		participantsHashText := hex.EncodeToString(participantsHash[:])
		if _, err := queries.NoteLotteryFreeze(ctx, sqlc.NoteLotteryFreezeParams{
			ID:               lotteryID,
			FrozenAt:         pgtype.Timestamptz{Time: now, Valid: true},
			ParticipantsHash: &participantsHashText,
		}); err != nil {
			return fmt.Errorf("note lottery: persist frozen participant hash: %w", err)
		}
		return audit(ctx, queries, lotteryID, nil, "participants_frozen", map[string]any{
			"participantCount": len(snapshot),
			"participantsHash": participantsHashText,
		}, now)
	})
	if err != nil {
		return nil, err
	}
	return snapshot, nil
}

// RecordWinners persists a result supplied by the draw coordinator.
// The draw coordinator must verify the proof before calling this method.
func (s *Service) RecordWinners(ctx context.Context, lotteryID string, winnerIDs []string, proof json.RawMessage, now time.Time) error {
	if !json.Valid(proof) {
		return ErrInvalidDrawProof
	}
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		lottery, err := queries.NoteLotteryForUpdate(ctx, lotteryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchLottery
		}
		if err != nil {
			return fmt.Errorf("note lottery: lock lottery for result: %w", err)
		}
		if lottery.State != StateFrozen {
			return ErrNotOpen
		}
		snapshot, err := queries.NoteLotterySnapshotRead(ctx, lotteryID)
		if err != nil {
			return fmt.Errorf("note lottery: read snapshot for result: %w", err)
		}
		var drawProof DrawProof
		if err := json.Unmarshal(proof, &drawProof); err != nil {
			return fmt.Errorf("%w: decode proof: %v", ErrInvalidDrawProof, err)
		}
		if err := VerifyProof(drawProof); err != nil {
			return err
		}
		if lottery.SourceNoteID == nil || !lottery.FrozenAt.Valid || len(lottery.Seed) != 32 ||
			lottery.BeaconRound == nil || *lottery.BeaconRound <= 0 || lottery.SeedCommit == nil {
			return ErrInvalidDrawProof
		}
		participantIDs := make([]string, len(snapshot))
		for i, participant := range snapshot {
			participantIDs[i] = participant.UserID
		}
		if drawProof.LotteryID != lottery.ID || drawProof.NoteID != *lottery.SourceNoteID ||
			drawProof.WinnerCount != lottery.WinnerCount || drawProof.EndsAt != lottery.EndsAt.Time.UTC().Format(time.RFC3339Nano) ||
			drawProof.FrozenAt != lottery.FrozenAt.Time.UTC().Format(time.RFC3339Nano) ||
			drawProof.Round != uint64(*lottery.BeaconRound) || drawProof.Seed != hex.EncodeToString(lottery.Seed) ||
			drawProof.SeedCommit != *lottery.SeedCommit || !equalIDs(drawProof.ParticipantIDs, participantIDs) ||
			!equalIDs(drawProof.Winners, winnerIDs) {
			return ErrInvalidDrawProof
		}
		if lottery.ParticipantsHash == nil || drawProof.ParticipantsHash != *lottery.ParticipantsHash {
			return ErrInvalidDrawProof
		}
		if len(winnerIDs) > int(lottery.WinnerCount) {
			return ErrInvalidWinnerCount
		}
		eligible := make(map[string]struct{}, len(snapshot))
		for _, participant := range snapshot {
			eligible[participant.UserID] = struct{}{}
		}
		seen := make(map[string]struct{}, len(winnerIDs))
		for _, winnerID := range winnerIDs {
			if _, ok := eligible[winnerID]; !ok {
				return ErrWinnerNotInSnapshot
			}
			if _, duplicate := seen[winnerID]; duplicate {
				return ErrInvalidWinnerCount
			}
			seen[winnerID] = struct{}{}
		}
		for i, winnerID := range winnerIDs {
			if err := queries.NoteLotteryWinnerInsert(ctx, sqlc.NoteLotteryWinnerInsertParams{
				LotteryID: lotteryID,
				UserID:    winnerID,
				Position:  int32(i + 1),
			}); err != nil {
				return fmt.Errorf("note lottery: persist winner: %w", err)
			}
			if err := enqueueNotification(ctx, queries, lottery.ID, winnerID, "winner", now); err != nil {
				return err
			}
		}
		if _, err := queries.NoteLotteryDraw(ctx, sqlc.NoteLotteryDrawParams{
			ID:      lotteryID,
			DrawnAt: pgtype.Timestamptz{Time: now, Valid: true},
			Proof:   proof,
		}); err != nil {
			return fmt.Errorf("note lottery: mark result recorded: %w", err)
		}
		return audit(ctx, queries, lotteryID, nil, "draw_recorded", map[string]any{
			"winnerIds": winnerIDs,
			"proof":     proof,
		}, now)
	})
}

// Cancel cancels a lottery before its participant list is frozen.
func (s *Service) Cancel(ctx context.Context, lotteryID, ownerID string, now time.Time) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		lottery, err := queries.NoteLotteryForUpdate(ctx, lotteryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchLottery
		}
		if err != nil {
			return fmt.Errorf("note lottery: lock lottery for cancellation: %w", err)
		}
		now, err = transitionTime(ctx, queries, now)
		if err != nil {
			return err
		}
		if lottery.State != StateOpen {
			return ErrNotOpen
		}
		if !lottery.EndsAt.Time.After(now) {
			return ErrNotOpen
		}
		if lottery.OwnerID == nil || *lottery.OwnerID != ownerID {
			return ErrNoteNotOwned
		}
		if _, err := queries.NoteLotteryCancel(ctx, sqlc.NoteLotteryCancelParams{
			ID:          lotteryID,
			CancelledAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return fmt.Errorf("note lottery: cancel lottery: %w", err)
		}
		if err := enqueueCancellationNotifications(ctx, queries, lottery, now); err != nil {
			return err
		}
		return audit(ctx, queries, lotteryID, &ownerID, "cancelled", map[string]string{"state": StateCancelled}, now)
	})
}

// AdminList returns a cursor-paginated view for moderators managing lotteries.
func (s *Service) AdminList(ctx context.Context, state, beforeID string, pageSize int32) ([]sqlc.NoteLotteryAdminListRow, error) {
	if pageSize < 1 || pageSize > 101 {
		return nil, ErrInvalidLottery
	}
	var stateFilter, cursor *string
	if state != "" {
		stateFilter = &state
	}
	if beforeID != "" {
		cursor = &beforeID
	}
	rows, err := s.queries.NoteLotteryAdminList(ctx, sqlc.NoteLotteryAdminListParams{
		State:    stateFilter,
		BeforeID: cursor,
		PageSize: pageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("note lottery: list lotteries for moderation: %w", err)
	}
	return rows, nil
}

// CancelForModeration lets an administrator cancel an open lottery before the
// participant snapshot is frozen. The reason, audit record, and notifications
// commit with the state transition.
func (s *Service) CancelForModeration(ctx context.Context, lotteryID, actorID, reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 500 {
		return ErrInvalidCancellationReason
	}
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		lottery, err := queries.NoteLotteryForUpdate(ctx, lotteryID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSuchLottery
		}
		if err != nil {
			return fmt.Errorf("note lottery: lock lottery for moderation cancellation: %w", err)
		}
		now, err = transitionTime(ctx, queries, now)
		if err != nil {
			return err
		}
		if lottery.State != StateOpen || !lottery.EndsAt.Time.After(now) {
			return ErrNotOpen
		}
		if _, err := queries.NoteLotteryCancel(ctx, sqlc.NoteLotteryCancelParams{
			ID:          lotteryID,
			CancelledAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return fmt.Errorf("note lottery: cancel lottery for moderation: %w", err)
		}
		if err := enqueueCancellationNotifications(ctx, queries, lottery, now); err != nil {
			return err
		}
		payload := map[string]string{
			"state":  StateCancelled,
			"reason": reason,
		}
		if err := audit(ctx, queries, lotteryID, &actorID, "moderator_cancelled", payload, now); err != nil {
			return err
		}
		moderationInfo, err := json.Marshal(map[string]string{"lotteryId": lotteryID, "reason": reason})
		if err != nil {
			return fmt.Errorf("note lottery: encode moderation log: %w", err)
		}
		if err := queries.ModerationLogCreate(ctx, sqlc.ModerationLogCreateParams{
			ID:     mid.AID(now),
			UserID: actorID,
			Type:   "cancelNoteLottery",
			Info:   moderationInfo,
		}); err != nil {
			return fmt.Errorf("note lottery: write moderation log: %w", err)
		}
		return nil
	})
}

func transitionTime(ctx context.Context, queries *sqlc.Queries, supplied time.Time) (time.Time, error) {
	if !supplied.IsZero() {
		return supplied.UTC(), nil
	}
	now, err := queries.NoteLotteryClock(ctx)
	if err != nil {
		return time.Time{}, fmt.Errorf("note lottery: read database clock: %w", err)
	}
	if !now.Valid {
		return time.Time{}, fmt.Errorf("note lottery: database clock returned no time")
	}
	return now.Time.UTC(), nil
}

// CancelForNoteDeletionInTx cancels an open lottery as the note is deleted.
// A frozen activity retains its snapshot and result after its note is gone.
func CancelForNoteDeletionInTx(ctx context.Context, queries *sqlc.Queries, noteID string, now time.Time) error {
	lottery, err := queries.NoteLotteryForUpdateByNoteID(ctx, &noteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("note lottery: find activity of deleted note: %w", err)
	}
	if lottery.State != StateOpen {
		return nil
	}
	if _, err := queries.NoteLotteryCancel(ctx, sqlc.NoteLotteryCancelParams{
		ID:          lottery.ID,
		CancelledAt: pgtype.Timestamptz{Time: now, Valid: true},
	}); err != nil {
		return fmt.Errorf("note lottery: cancel activity of deleted note: %w", err)
	}
	if err := enqueueCancellationNotifications(ctx, queries, lottery, now); err != nil {
		return err
	}
	return audit(ctx, queries, lottery.ID, nil, "note_deleted", map[string]string{"state": StateCancelled}, now)
}

func enqueueCancellationNotifications(ctx context.Context, queries *sqlc.Queries, lottery sqlc.NoteLottery, now time.Time) error {
	participants, err := queries.NoteLotteryJoinedParticipantIDs(ctx, lottery.ID)
	if err != nil {
		return fmt.Errorf("note lottery: read cancellation recipients: %w", err)
	}
	recipients := make(map[string]struct{}, len(participants)+1)
	for _, recipientID := range participants {
		recipients[recipientID] = struct{}{}
	}
	if lottery.OwnerID != nil {
		recipients[*lottery.OwnerID] = struct{}{}
	}
	for recipientID := range recipients {
		if err := enqueueNotification(ctx, queries, lottery.ID, recipientID, "cancelled", now); err != nil {
			return err
		}
	}
	return nil
}

func enqueueNotification(ctx context.Context, queries *sqlc.Queries, lotteryID, recipientID, eventType string, now time.Time) error {
	if recipientID == "" {
		return nil
	}
	if err := queries.NoteLotteryNotificationOutboxInsert(ctx, sqlc.NoteLotteryNotificationOutboxInsertParams{
		ID:             mid.AID(now),
		LotteryID:      lotteryID,
		RecipientID:    recipientID,
		EventType:      eventType,
		NotificationID: mid.AID(now),
		AvailableAt:    pgtype.Timestamptz{Time: now, Valid: true},
	}); err != nil {
		return fmt.Errorf("note lottery: persist %s notification: %w", eventType, err)
	}
	return nil
}

// ProcessNotificationOutbox delivers pending notifications and safely leaves
// failed rows available for a later worker pass.
func (s *Service) ProcessNotificationOutbox(ctx context.Context, now time.Time, logger *slog.Logger) error {
	if s.notifications == nil {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	claimedUntil := now.Add(2 * time.Minute)
	rows, err := s.queries.NoteLotteryNotificationOutboxClaim(ctx, sqlc.NoteLotteryNotificationOutboxClaimParams{
		Now:          pgtype.Timestamptz{Time: now, Valid: true},
		ClaimedUntil: pgtype.Timestamptz{Time: claimedUntil, Valid: true},
		BatchSize:    100,
	})
	if err != nil {
		return fmt.Errorf("note lottery: claim notification outbox: %w", err)
	}
	var deliveryErrors []error
	for _, row := range rows {
		if err := s.notifications.CreateNoteLotteryNotification(ctx, row.RecipientID, row.NotificationID, row.EventType, row.LotteryID); err != nil {
			metrics.NoteLotteryNotificationFailed()
			delay := time.Duration(min(row.Attempts, 60)) * time.Minute
			nextAttempt := now.Add(delay)
			lastError := "notification delivery failed"
			if _, updateErr := s.queries.NoteLotteryNotificationOutboxRetry(ctx, sqlc.NoteLotteryNotificationOutboxRetryParams{
				ID:          row.ID,
				AvailableAt: pgtype.Timestamptz{Time: nextAttempt, Valid: true},
				LastError:   &lastError,
			}); updateErr != nil {
				deliveryErrors = append(deliveryErrors, fmt.Errorf("retry row %s: %w", row.ID, updateErr))
			}
			logger.Warn("note lottery notification delivery failed", "outbox_id", row.ID, "attempt", row.Attempts, "error", err)
			deliveryErrors = append(deliveryErrors, fmt.Errorf("deliver row %s: %w", row.ID, err))
			continue
		}
		if _, err := s.queries.NoteLotteryNotificationOutboxDelivered(ctx, sqlc.NoteLotteryNotificationOutboxDeliveredParams{
			ID:          row.ID,
			DeliveredAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			deliveryErrors = append(deliveryErrors, fmt.Errorf("mark row %s delivered: %w", row.ID, err))
			continue
		}
		metrics.NoteLotteryNotificationDelivered()
	}
	return errors.Join(deliveryErrors...)
}

func audit(ctx context.Context, queries *sqlc.Queries, lotteryID string, actorID *string, action string, payload any, now time.Time) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("note lottery: encode audit event: %w", err)
	}
	if err := queries.NoteLotteryAuditInsert(ctx, sqlc.NoteLotteryAuditInsertParams{
		ID:        mid.AID(now),
		LotteryID: lotteryID,
		ActorID:   actorID,
		Action:    action,
		Payload:   encoded,
	}); err != nil {
		return fmt.Errorf("note lottery: append audit event: %w", err)
	}
	return nil
}

// Read returns the current state of a lottery.
func (s *Service) Read(ctx context.Context, lotteryID string) (*sqlc.NoteLottery, error) {
	lottery, err := s.queries.NoteLotteryRead(ctx, lotteryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note lottery: read lottery: %w", err)
	}
	return &lottery, nil
}

// ByNoteID returns the lottery attached to a note, if any.
func (s *Service) ByNoteID(ctx context.Context, noteID string) (*sqlc.NoteLottery, error) {
	lottery, err := s.queries.NoteLotteryByNoteID(ctx, &noteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note lottery: read lottery of note: %w", err)
	}
	return &lottery, nil
}

// Participation returns the caller's participation record, if one exists.
func (s *Service) Participation(ctx context.Context, lotteryID, userID string) (*sqlc.NoteLotteryParticipant, error) {
	participant, err := s.queries.NoteLotteryParticipantRead(ctx, sqlc.NoteLotteryParticipantReadParams{
		LotteryID: lotteryID,
		UserID:    userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("note lottery: read participation: %w", err)
	}
	if participant.State == "joined" && participant.Credential == "" {
		credential, err := newCredential()
		if err != nil {
			return nil, fmt.Errorf("note lottery: make missing participation credential: %w", err)
		}
		participant, err = s.queries.NoteLotteryParticipantCredentialSet(ctx, sqlc.NoteLotteryParticipantCredentialSetParams{
			LotteryID:  lotteryID,
			UserID:     userID,
			Credential: credential,
		})
		if err != nil {
			return nil, fmt.Errorf("note lottery: set missing participation credential: %w", err)
		}
	}
	return &participant, nil
}

// ParticipantCount returns the current active participant count.
func (s *Service) ParticipantCount(ctx context.Context, lotteryID string) (int64, error) {
	count, err := s.queries.NoteLotteryParticipantCount(ctx, lotteryID)
	if err != nil {
		return 0, fmt.Errorf("note lottery: count active participants: %w", err)
	}
	return count, nil
}

func (s *Service) Participants(ctx context.Context, lotteryID string) ([]sqlc.NoteLotterySnapshotEntry, error) {
	participants, err := s.queries.NoteLotterySnapshotRead(ctx, lotteryID)
	if err != nil {
		return nil, fmt.Errorf("note lottery: read participant snapshot: %w", err)
	}
	return participants, nil
}

func (s *Service) Winners(ctx context.Context, lotteryID string) ([]sqlc.NoteLotteryWinner, error) {
	winners, err := s.queries.NoteLotteryWinnersRead(ctx, lotteryID)
	if err != nil {
		return nil, fmt.Errorf("note lottery: read winners: %w", err)
	}
	return winners, nil
}

func (s *Service) Audit(ctx context.Context, lotteryID string) ([]sqlc.NoteLotteryAudit, error) {
	events, err := s.queries.NoteLotteryAuditRead(ctx, lotteryID)
	if err != nil {
		return nil, fmt.Errorf("note lottery: read audit history: %w", err)
	}
	return events, nil
}
