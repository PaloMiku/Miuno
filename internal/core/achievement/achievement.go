/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package achievement

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Achievement is one achievement of an account.
//
// The fields are the ones the upstream backend writes into the profile of the
// account, so that a client of the upstream backend reads the same
// achievements here.
type Achievement struct {
	// Name is the name of the achievement.
	Name string `json:"name"`
	// UnlockedAt is the moment the achievement was given, in milliseconds
	// since the epoch.
	UnlockedAt int64 `json:"unlockedAt"`
}

// Service hands the achievements to the accounts.
type Service struct {
	queries       *sqlc.Queries
	pool          *db.Pool
	cfg           *config.Config
	notifications *notification.Service
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{
		queries:       queries,
		pool:          pool,
		cfg:           cfg,
		notifications: notification.NewService(pool, queries, cfg),
	}
}

// Create gives the achievement to the account.
//
// The rules are the ones of the upstream AchievementService: an achievement
// that is not in the list of the types is not given at all, an achievement the
// account holds already is not given twice, and the account is told about the
// achievement with a notification.
func (s *Service) Create(ctx context.Context, userID, name string) error {
	if !IsType(name) {
		return nil
	}

	now := time.Now()

	granted, err := s.write(ctx, userID, name, now)
	if err != nil {
		return err
	}
	if !granted {
		return nil
	}

	// The account is told about the achievement.
	return s.notifications.Create(ctx, userID, sqlc.Notification{
		Type:        "achievementEarned",
		Achievement: name,
	})
}

// write writes the achievement into the profile of the account.
//
// It reports whether the achievement was written, which it is not when the
// account holds it already.
//
// The upstream backend reads the profile, appends the achievement to it and
// writes the whole list back. The port does the same inside a transaction
// that holds the row of the profile, so that two accounts that claim an
// achievement at the same time do not lose one of them.
func (s *Service) write(ctx context.Context, userID, name string, now time.Time) (bool, error) {
	granted := false

	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		raw, err := s.queries.WithTx(tx).AchievementProfileForUpdate(ctx, userID)
		if err != nil {
			return fmt.Errorf("achievement: read the achievements of the account: %w", err)
		}

		achievements := []Achievement{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &achievements); err != nil {
				return fmt.Errorf("achievement: read the achievements of the account: %w", err)
			}
		}

		for _, a := range achievements {
			if a.Name == name {
				return nil
			}
		}

		achievements = append(achievements, Achievement{
			Name:       name,
			UnlockedAt: now.UnixMilli(),
		})

		encoded, err := json.Marshal(achievements)
		if err != nil {
			return fmt.Errorf("achievement: write the achievements of the account: %w", err)
		}
		if err := s.queries.WithTx(tx).AchievementProfileSet(ctx, sqlc.AchievementProfileSetParams{
			Achievements: encoded,
			UserID:       userID,
		}); err != nil {
			return fmt.Errorf("achievement: write the achievements of the account: %w", err)
		}

		granted = true
		return nil
	})
	if err != nil {
		return false, err
	}

	return granted, nil
}
