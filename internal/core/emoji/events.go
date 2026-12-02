/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji

import (
	"context"

	"github.com/PaloMiku/miuno/internal/stream"
)

// publishAdded tells every connection of the instance that a custom emoji is
// new.
//
// The rules are the ones of the upstream CustomEmojiService, which sends the
// emoji to every connection of the instance.
func publishAdded(packed map[string]any) {
	publishBroadcast(stream.EventEmojiAdded, map[string]any{"emoji": packed})
}

// publishUpdated tells every connection of the instance that custom emojis
// changed.
//
// The rules are the ones of the upstream CustomEmojiService.
func publishUpdated(packed ...map[string]any) {
	publishBroadcast(stream.EventEmojiUpdated, map[string]any{"emojis": packed})
}

// publishDeleted tells every connection of the instance that custom emojis are
// gone.
//
// The rules are the ones of the upstream CustomEmojiService.
func publishDeleted(packed ...map[string]any) {
	publishBroadcast(stream.EventEmojiDeleted, map[string]any{"emojis": packed})
}

// publishBroadcast tells every connection of the instance about an event.
//
// The upstream backend publishes the events of the broadcast on a channel of
// their own, which every connection of the instance listens to.
func publishBroadcast(eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: "broadcastStream",
		Body: stream.BroadcastStreamEvent{
			Type: eventType,
			Body: body,
		},
	})
}

// packDetailed renders custom emojis in the detailed form that the API
// returns.
func (s *Service) packDetailed(emojis []*Detailed) []map[string]any {
	out := make([]map[string]any, 0, len(emojis))
	for _, e := range emojis {
		out = append(out, s.PackDetailed(e))
	}
	return out
}

// publishUpdatedByID tells every connection of the instance that the custom
// emojis with the given identifiers changed.
//
// The rules are the ones of the upstream CustomEmojiService, which sends the
// emojis to every connection of the instance after a change of their aliases,
// of their category or of their license.
func (s *Service) publishUpdatedByID(ctx context.Context, ids []string) error {
	emojis, err := s.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	if len(emojis) == 0 {
		return nil
	}

	publishUpdated(s.packDetailed(emojis)...)

	return nil
}
