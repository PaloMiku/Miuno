/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/emoji"
)

// HardMutedEmojis returns the emojis of reactions the account hard-muted.
func (s *Service) HardMutedEmojis(ctx context.Context, userID string) (emoji.MuteSet, error) {
	profile, err := s.queries.UserProfileOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return emoji.MuteSet{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: read the hard-muted emojis: %w", err)
	}

	set, err := emoji.DecodeMuteSet(profile.HardMutedEmojis)
	if err != nil {
		return nil, err
	}
	return set, nil
}
