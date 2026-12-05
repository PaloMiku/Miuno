/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notelottery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/metrics"
)

const dueLotteryBatchSize = 100

// ProcessDue freezes and draws persisted due lotteries. Failed beacon lookups
// leave their lotteries frozen so the same committed round can be retried.
func (s *Service) ProcessDue(ctx context.Context, now time.Time, beacon BeaconClient) error {
	if beacon == nil {
		return fmt.Errorf("note lottery: beacon client is required")
	}
	due, err := s.queries.NoteLotteryDue(ctx, pgtype.Timestamptz{Time: now, Valid: true})
	if err != nil {
		return fmt.Errorf("note lottery: scan due lotteries: %w", err)
	}
	var failures []error
	for _, lottery := range due[:min(len(due), dueLotteryBatchSize)] {
		if err := s.processDueLottery(ctx, lottery.ID, now, beacon); err != nil {
			metrics.NoteLotteryDrawFailed()
			failures = append(failures, fmt.Errorf("lottery %s: %w", lottery.ID, err))
		}
	}
	return errors.Join(failures...)
}

func (s *Service) processDueLottery(ctx context.Context, lotteryID string, now time.Time, beacon BeaconClient) error {
	lottery, err := s.Read(ctx, lotteryID)
	if err != nil {
		return err
	}
	if lottery.State == StateOpen {
		if lottery.EndsAt.Time.After(now) {
			return nil
		}
		if _, err := s.Freeze(ctx, lotteryID, time.Time{}); err != nil && !errors.Is(err, ErrNotOpen) {
			return fmt.Errorf("freeze participant list: %w", err)
		}
		lottery, err = s.Read(ctx, lotteryID)
		if err != nil {
			return err
		}
	}
	if lottery.State != StateFrozen {
		return nil
	}
	if !lottery.FrozenAt.Valid || lottery.SourceNoteID == nil || len(lottery.Seed) != 32 ||
		lottery.SeedCommit == nil || lottery.BeaconRound == nil || *lottery.BeaconRound < 1 {
		return ErrInvalidDrawProof
	}
	signature, err := beacon.Fetch(ctx, uint64(*lottery.BeaconRound))
	if err != nil {
		return fmt.Errorf("fetch committed beacon round %d: %w", *lottery.BeaconRound, err)
	}
	snapshot, err := s.Participants(ctx, lotteryID)
	if err != nil {
		return fmt.Errorf("read frozen participants: %w", err)
	}
	participantIDs := make([]string, len(snapshot))
	for i, participant := range snapshot {
		participantIDs[i] = participant.UserID
	}
	proof, err := BuildProof(
		lottery.ID,
		*lottery.SourceNoteID,
		lottery.WinnerCount,
		lottery.EndsAt.Time,
		lottery.FrozenAt.Time,
		participantIDs,
		lottery.Seed,
		uint64(*lottery.BeaconRound),
		signature,
	)
	if err != nil {
		return fmt.Errorf("build and verify draw proof: %w", err)
	}
	if lottery.SeedCommit == nil || proof.SeedCommit != *lottery.SeedCommit {
		return ErrInvalidDrawProof
	}
	encoded, err := json.Marshal(proof)
	if err != nil {
		return fmt.Errorf("encode draw proof: %w", err)
	}
	err = s.RecordWinners(ctx, lotteryID, proof.Winners, encoded, now)
	if errors.Is(err, ErrNotOpen) {
		current, readErr := s.Read(ctx, lotteryID)
		if readErr == nil && current.State == StateDrawn {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("persist verified result: %w", err)
	}
	metrics.NoteLotteryDrawSucceeded()
	return nil
}
