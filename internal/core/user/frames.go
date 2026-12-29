// SPDX-FileCopyrightText: Miuno
// SPDX-License-Identifier: AGPL-3.0-only

package user

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/arcade"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

type AvatarFrame struct {
	ID, Name, Path, Category string
}

var builtinFrames = []AvatarFrame{
	{arcade.LanternFrame, "福灯迎春 · 2027", arcade.LanternFramePath, "Miuno 2027"},
	{"miunoOrbit", "Miuno · 星轨", "/client-assets/frames/miuno.svg", "Miuno"},
	{"miku01", "Miku · 01", "/client-assets/frames/miku.svg", "Miuno"},
}

func builtinFrame(id string) (AvatarFrame, bool) {
	for _, frame := range builtinFrames {
		if id == frame.ID {
			return frame, true
		}
	}
	return AvatarFrame{}, false
}

// Theme selection is a client preference. Only the two built-in theme
// families can unlock frames here. The event has its own server-side proof.
func (s *Service) UnlockedFrames(ctx context.Context, userID string) ([]AvatarFrame, error) {
	lantern, err := arcade.HasLanternFrame(ctx, s.queries, userID)
	if err != nil {
		return nil, err
	}
	rows, err := s.queries.RegistryItems(ctx, sqlc.RegistryItemsParams{UserID: userID, Scope: []string{"client", "themeFrames"}})
	if err != nil {
		return nil, err
	}
	owned := map[string]bool{arcade.LanternFrame: lantern}
	for _, row := range rows {
		if string(row.Value) != "true" {
			continue
		}
		switch row.Key {
		case "miuno":
			owned["miunoOrbit"] = true
		case "miku":
			owned["miku01"] = true
		}
	}
	var frames []AvatarFrame
	for _, frame := range builtinFrames {
		if owned[frame.ID] {
			frames = append(frames, frame)
		}
	}
	return frames, nil
}
