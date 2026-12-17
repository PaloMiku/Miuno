/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/ai"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// noteSummaryLimiter counts the AI summaries of an instance that names no
// Redis, the way noteTranslateLimiter counts the translations.
var noteSummaryLimiter = ratelimit.NewLimiter()

const (
	errIDSummaryUnavailable              = "8f2b6d1c-4a7e-4c9d-9e3f-6b1a2d5c7e0f"
	errIDSummaryNoSuchNote               = "2c5e9a74-1b3d-4f8e-a6c2-7d9e0f1a3b5c"
	errIDSummaryCannotSummarizeInvisible = "b4d7e2f1-6c8a-4e3b-9f5d-0a2c4e6b8d1f"
)

// notesSummary summarizes a note with the AI feature of the instance.
//
// The visibility checks are the ones of the translation of a note: a note
// that the caller may not read is answered as invisible, and a note that
// holds no text answers with nothing.
func notesSummary(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	policies, err := req.Deps.Users.PoliciesOf(ctx, &me.ID)
	if err != nil {
		return nil, err
	}
	if allowed, ok := policies["canUseAiSummary"].(bool); !ok || !allowed {
		return nil, newNoteError("AI summary is not available to you.", "UNAVAILABLE", errIDSummaryUnavailable)
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Notes
	found, err := service.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDSummaryNoSuchNote)
	}

	visible, err := notequery.VisibleForMe(ctx, req.Deps.Queries, found, me)
	if err != nil {
		return nil, err
	}
	if !visible {
		return nil, newNoteError(
			"Cannot summarize invisible note.",
			"CANNOT_SUMMARIZE_INVISIBLE_NOTE", errIDSummaryCannotSummarizeInvisible)
	}

	packed, err := service.Pack(ctx, found, me, note.PackOptions{Detail: true})
	if err != nil {
		return nil, err
	}
	if hidden, _ := packed["isHidden"].(bool); hidden {
		return nil, newNoteError(
			"Cannot summarize invisible note.",
			"CANNOT_SUMMARIZE_INVISIBLE_NOTE", errIDSummaryCannotSummarizeInvisible)
	}

	text := ""
	if found.Text != nil {
		text = *found.Text
	}
	if found.CW != nil {
		text = *found.CW + "\n-----\n" + text
	}
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}

	if req.Deps.AI == nil {
		return nil, newNoteError("AI summary is not available.", "UNAVAILABLE", errIDSummaryUnavailable)
	}
	result, err := req.Deps.AI.Summarize(ctx, ai.SummaryRequest{
		Text:    text,
		UserID:  me.ID,
		Limiter: limiterOf(req, noteSummaryLimiter),
	})
	switch {
	case errors.Is(err, ai.ErrQuotaExceeded):
		return nil, apierr.NewRateLimitExceeded()
	case errors.Is(err, ai.ErrFeatureDisabled), errors.Is(err, ai.ErrUnavailable):
		return nil, newNoteError("AI summary is not available.", "UNAVAILABLE", errIDSummaryUnavailable)
	case err != nil:
		return nil, err
	}

	return map[string]any{
		"summary": result.Summary,
	}, nil
}
