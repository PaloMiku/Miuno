/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"strings"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/ai"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/core/translate"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// noteTranslateLimiter counts the AI translations of an instance that names no
// Redis.
//
// It is the counterpart of the limiter of the request, the way the limiter of
// the sign in route is: the limiter of the request counts in the Redis of the
// instance when it names one, and this one counts in the process otherwise.
var noteTranslateLimiter = ratelimit.NewLimiter()

// The errors of the endpoints that are left of the notes.
//
// The identifiers are the ones of the upstream backend, so that a client of the
// upstream backend reacts the same way to this backend.
const (
	errIDTranslateUnavailable              = "50a70314-2d8a-431b-b433-efa5cc56444c"
	errIDTranslateNoSuchNote               = "bea9b03f-36e0-49c5-a4db-627a029f8971"
	errIDTranslateCannotTranslateInvisible = "ea29f2ca-c368-43b3-aaf1-5ac3e74bbe5d"
)

// notesShowPartialBulk returns the part of the notes with the given
// identifiers.
//
// The part of a note holds the identifier of the note, the reactions of the
// note and the custom emojis of the reactions.
//
// The rules are the ones of the upstream notes/show-partial-bulk endpoint.
func notesShowPartialBulk(ctx context.Context, req *api.Request) (any, error) {
	noteIDs, err := noteIDList(req.Params, "noteIds", 1, 100)
	if err != nil {
		return nil, err
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Notes

	partial, err := service.Partial(ctx, noteIDs, me)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(partial))
	for _, p := range partial {
		out = append(out, p)
	}
	return out, nil
}

// notesTranslate translates a note.
//
// The rules are the ones of the upstream notes/translate endpoint.
func notesTranslate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	// The upstream backend refuses the translation when the role of the caller
	// does not let it use the translator.
	policies, err := req.Deps.Users.PoliciesOf(ctx, &me.ID)
	if err != nil {
		return nil, err
	}
	if allowed, ok := policies["canUseTranslator"].(bool); ok && !allowed {
		return nil, newNoteError("Translate of notes unavailable.", "UNAVAILABLE", errIDTranslateUnavailable)
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	targetLang, ok := req.Params.String("targetLang")
	if !ok || targetLang == "" {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Notes

	found, err := service.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDTranslateNoSuchNote)
	}

	visible, err := notequery.VisibleForMe(ctx, req.Deps.Queries, found, me)
	if err != nil {
		return nil, err
	}
	if !visible {
		return nil, newNoteError(
			"Cannot translate invisible note.",
			"CANNOT_TRANSLATE_INVISIBLE_NOTE", errIDTranslateCannotTranslateInvisible)
	}

	// A note that holds no content of its own may not be translated.
	packed, err := service.Pack(ctx, found, me, note.PackOptions{Detail: true})
	if err != nil {
		return nil, err
	}
	if hidden, _ := packed["isHidden"].(bool); hidden {
		return nil, newNoteError(
			"Cannot translate invisible note.",
			"CANNOT_TRANSLATE_INVISIBLE_NOTE", errIDTranslateCannotTranslateInvisible)
	}

	text := ""
	if found.Text != nil {
		text = *found.Text
	}
	if found.CW != nil {
		text = *found.CW + "\n-----\n" + text
	}

	// The upstream backend answers with nothing when the note holds no text.
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}

	// The administration configures the translation feature in the database
	// with OpenAI-compatible providers and a fallback chain. An instance that
	// holds no such setting keeps the translator of its configuration file,
	// which is the way it translated before the feature existed.
	if req.Deps.AI != nil {
		configured, err := req.Deps.AI.TranslateConfigured(ctx)
		if err != nil {
			return nil, err
		}
		if configured {
			if allowed, ok := policies["canUseAiTranslate"].(bool); !ok || !allowed {
				return nil, newNoteError("AI translation is not available to you.", "UNAVAILABLE", errIDTranslateUnavailable)
			}
			result, err := req.Deps.AI.Translate(ctx, ai.TranslateRequest{
				TargetLang: targetLang,
				Text:       text,
				UserID:     me.ID,
				Limiter:    limiterOf(req, noteTranslateLimiter),
			})
			switch {
			case errors.Is(err, ai.ErrQuotaExceeded):
				return nil, apierr.NewRateLimitExceeded()
			case errors.Is(err, ai.ErrFeatureDisabled), errors.Is(err, ai.ErrUnavailable):
				return nil, newNoteError("AI translation is not available.", "UNAVAILABLE", errIDTranslateUnavailable)
			case err != nil:
				return nil, err
			}
			return map[string]any{
				"sourceLang": result.SourceLang,
				"text":       result.Text,
			}, nil
		}
	}

	translator, err := translate.FromConfig(req.Deps.Config)
	if err != nil {
		return nil, err
	}
	if translator == nil {
		return nil, newNoteError("Translate of notes unavailable.", "UNAVAILABLE", errIDTranslateUnavailable)
	}

	// A service of a language model is paid by the token, so the role of the
	// caller has to allow it on its own: an instance that lets everybody
	// translate a note with a free service lets nobody spend the budget of a
	// model.
	if translator.IsAI() {
		if allowed, ok := policies["canUseAiTranslate"].(bool); !ok || !allowed {
			return nil, newNoteError("AI translation is not available to you.", "UNAVAILABLE", errIDTranslateUnavailable)
		}
	}

	// The quota is the number of the translations of one user in an hour, and
	// the configuration names it beside the model that spends it.
	perHour := config.DefaultAITranslateLimitPerHour
	if cfg := req.Deps.Config; cfg != nil && cfg.Translate.AI.LimitPerHour > 0 {
		perHour = cfg.Translate.AI.LimitPerHour
	}

	result, err := translator.Translate(ctx, translate.Request{
		TargetLang: targetLang,
		Text:       text,
		UserID:     me.ID,
		Limiter:    limiterOf(req, noteTranslateLimiter),
		MaxPerHour: perHour,
	})
	if errors.Is(err, translate.ErrQuotaExceeded) {
		return nil, apierr.NewRateLimitExceeded()
	}
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"sourceLang": result.SourceLang,
		"text":       result.Text,
	}, nil
}

// noteIDList reads a list of identifiers of the notes.
//
// The checks are the ones of the upstream backend, which validates the
// parameters with a JSON schema.
func noteIDList(params api.Params, name string, min, max int) ([]string, error) {
	raw, present := params[name]
	if !present {
		return nil, apierr.NewInvalidParam()
	}

	items, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if len(items) < min || len(items) > max {
		return nil, apierr.NewInvalidParam()
	}

	ids := make([]string, 0, len(items))
	for _, item := range items {
		id, ok := item.(string)
		if !ok || !idPattern.MatchString(id) {
			return nil, apierr.NewInvalidParam()
		}
		ids = append(ids, id)
	}
	return ids, nil
}
