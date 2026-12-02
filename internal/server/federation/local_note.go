/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
)

// RenderLocalNote returns the document of a note of the instance.
//
// The upstream backend reads the note of the instance together with the files,
// the mentions, the quote and the question of it inside `resolveLocal`, because
// its renderer holds the repositories of the instance. The port keeps those
// queries in the service of the federation, so the reader of the documents of
// the instance asks this service for the document.
//
// dive tells whether the note that the note answers is written into the
// document whole. The upstream backend writes it whole when one of its own
// notes is read by the address of it, so that the instance that asked does not
// ask for the note that it answers as well.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *Service) RenderLocalNote(ctx context.Context, noteID string, dive bool) (activitypub.IObject, error) {
	row, err := s.findNote(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, nil
	}

	shape, err := s.noteOf(ctx, row)
	if err != nil {
		return nil, err
	}

	if dive && row.ReplyID != nil {
		answer, err := s.findNote(ctx, *row.ReplyID)
		if err != nil {
			return nil, err
		}

		// A note of the instance holds no address of its own, so the note it
		// answers is written into the document whole. A note of another
		// instance is named by its address, and the instance that reads the
		// document fetches it by that address.
		if answer != nil && (answer.URI == nil || *answer.URI == "") {
			answerShape, err := s.noteOf(ctx, answer)
			if err != nil {
				return nil, err
			}

			document, err := s.renderer.RenderNote(answerShape)
			if err != nil {
				return nil, err
			}

			shape.InReplyTo = document
		}
	}

	return s.renderer.RenderNote(shape)
}
