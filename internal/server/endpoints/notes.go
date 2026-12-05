/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notelottery"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The errors of the notes endpoints.
//
// The identifiers are the ones of the upstream backend, so that a client of
// the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchNote                = "24fcbfc6-2e37-42b6-8388-c29b3861a08d"
	errIDContentRestrictedByUser   = "fbcc002d-37d9-4944-a6b0-d9e29f2d33ab"
	errIDContentRestrictedByServer = "145f88d2-b03d-4087-8143-a78928883c4b"
)

// idPattern matches the identifier format of the upstream backend.
//
// The upstream backend validates the identifiers with the format
// `misskey:id`, which is one or more letters and digits.
var idPattern = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

// notesCreate creates a note.
func notesCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	opts, err := noteCreateOptions(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Notes

	created, err := service.Create(ctx, me, opts)
	if err != nil {
		return nil, noteCreateError(err)
	}

	// The note is committed when the packing runs, so the packing may not fail
	// the call: the caller would send the note again, and the retry is a
	// second note. PackCreated answers the note that the row holds instead.
	return map[string]any{"createdNote": service.PackCreated(ctx, created, me)}, nil
}

// notesShow returns the note with the given identifier.
func notesShow(ctx context.Context, req *api.Request) (any, error) {
	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Notes

	found, err := service.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, apierr.NewNoSuchNote()
	}

	author, err := service.Users().FindByID(ctx, found.UserID)
	if err != nil {
		return nil, err
	}

	if author != nil && author.RequireSigninToViewContents && me == nil {
		return nil, newNoteError(
			"Content restricted by user. Please sign in to view.",
			"CONTENT_RESTRICTED_BY_USER", errIDContentRestrictedByUser)
	}

	// An account that blocked the caller sees nothing of it.
	//
	// The lists of notes keep the notes of such an account out of their
	// answer, and the read of a note by its identifier must do the same,
	// because a caller that was blocked must not learn of the notes of the
	// account that blocked it.
	//
	// The rules are the ones of the upstream
	// QueryService.generateBlockedUserQueryForNotes, which look at the author
	// of the note, of the note it replies to and of the note it renotes.
	if me != nil {
		blockers, err := req.Deps.UserReactions.Blockers(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if notequery.IsUserRelated(found, blockers, false) {
			return nil, apierr.NewNoSuchNote()
		}
	}

	if me == nil {
		instance, err := meta.Load(ctx, req.Deps.Pool)
		if err != nil {
			return nil, err
		}
		if !notequery.VisitorMayRead(instance.UGCVisibilityForVisitor, found) {
			return nil, newNoteError(
				"Content restricted by server settings. Please sign in to view.",
				"CONTENT_RESTRICTED_BY_SERVER", errIDContentRestrictedByServer)
		}
	}

	return service.Pack(ctx, found, me, note.PackOptions{Detail: true})
}

// utf16Length counts a text the way the upstream backend counts it.
//
// The upstream backend refuses a body that is longer than MAX_NOTE_TEXT_LENGTH
// with the `maxLength` of a JSON schema
// (packages/backend/src/server/api/endpoints/notes/create.ts:148-153), and the
// schema counts the units of UTF-16 rather than the code points: a character
// outside the basic plane is two units there, so a body of 1501 emojis is over
// a limit of 3000 on the other side and under it in a count of code points.
func utf16Length(text string) int {
	return len(utf16.Encode([]rune(text)))
}

// noteCreateOptions reads the parameters of the create endpoint.
//
// The checks are the ones of the upstream backend, which validates the
// parameters with a JSON schema.
func noteCreateOptions(req *api.Request) (note.CreateOptions, error) {
	var opts note.CreateOptions
	opts.CreatedAt = time.Now()

	params := req.Params

	if raw, present := params["visibility"]; present {
		visibility, ok := raw.(string)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		switch visibility {
		case "public", "home", "followers", "specified":
			opts.Visibility = visibility
		default:
			return opts, apierr.NewInvalidParam()
		}
	}

	if raw, present := params["visibleUserIds"]; present {
		ids, err := idList(raw)
		if err != nil {
			return opts, err
		}
		opts.VisibleUserIDs = ids
	}

	if raw, present := params["cw"]; present && raw != nil {
		cw, ok := raw.(string)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		if length := len([]rune(cw)); length < 1 || length > 100 {
			return opts, apierr.NewInvalidParam()
		}
		opts.CW = &cw
	}

	if raw, present := params["localOnly"]; present {
		localOnly, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		opts.LocalOnly = localOnly
	}

	if raw, present := params["reactionAcceptance"]; present && raw != nil {
		acceptance, ok := raw.(string)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		switch acceptance {
		case "likeOnly", "likeOnlyForRemote", "nonSensitiveOnly", "nonSensitiveOnlyForLocalLikeOnlyForRemote":
			opts.ReactionAcceptance = &acceptance
		default:
			return opts, apierr.NewInvalidParam()
		}
	}

	for _, name := range []string{"noExtractMentions", "noExtractHashtags", "noExtractEmojis"} {
		raw, present := params[name]
		if !present {
			continue
		}
		value, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		switch name {
		case "noExtractMentions":
			opts.NoExtractMentions = value
		case "noExtractHashtags":
			opts.NoExtractHashtags = value
		case "noExtractEmojis":
			opts.NoExtractEmojis = value
		}
	}

	if raw, present := params["replyId"]; present && raw != nil {
		id, ok := raw.(string)
		if !ok || !idPattern.MatchString(id) {
			return opts, apierr.NewInvalidParam()
		}
		opts.ReplyID = &id
	}

	if raw, present := params["renoteId"]; present && raw != nil {
		id, ok := raw.(string)
		if !ok || !idPattern.MatchString(id) {
			return opts, apierr.NewInvalidParam()
		}
		opts.RenoteID = &id
	}

	if raw, present := params["channelId"]; present && raw != nil {
		id, ok := raw.(string)
		if !ok || !idPattern.MatchString(id) {
			return opts, apierr.NewInvalidParam()
		}
		opts.ChannelID = &id
	}

	// The body of the note.
	//
	// The upstream backend accepts an empty body only when the note holds
	// something else, such as a renote or a poll.
	hasText := false
	if raw, present := params["text"]; present && raw != nil {
		text, ok := raw.(string)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		if length := utf16Length(text); length < 1 || length > note.MaxNoteTextLength {
			return opts, apierr.NewInvalidParam()
		}
		opts.Text = &text
		hasText = true
	}

	// The files of the note.
	//
	// The upstream backend accepts the files under the name `mediaIds` as
	// well, and takes the files under the name `fileIds` when both are
	// given.
	fileIDs, hasFiles, err := fileList(params, "fileIds", "mediaIds")
	if err != nil {
		return opts, err
	}
	opts.FileIDs = fileIDs

	// The poll of the note.
	var hasPoll bool
	if raw, present := params["poll"]; present && raw != nil {
		poll, err := pollOptions(raw)
		if err != nil {
			return opts, err
		}
		opts.Poll = poll
		hasPoll = true
	}
	var hasLottery bool
	if raw, present := params["lottery"]; present && raw != nil {
		lottery, err := lotteryOptions(raw)
		if err != nil {
			return opts, err
		}
		opts.Lottery = lottery
		hasLottery = true
	}

	// A note without a renote, files, poll, or lottery needs a
	// body that holds more than spaces.
	if opts.RenoteID == nil && !hasFiles && !hasPoll && !hasLottery {
		if !hasText || strings.TrimSpace(*opts.Text) == "" {
			return opts, apierr.NewInvalidParam()
		}
	}

	return opts, nil
}

func lotteryOptions(raw any) (*note.LotteryOptions, error) {
	values, ok := raw.(map[string]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	endsAtValue, hasEndsAt := values["endsAt"]
	winnerCountValue, hasWinnerCount := values["winnerCount"]
	if !hasEndsAt || !hasWinnerCount {
		return nil, apierr.NewInvalidParam()
	}
	endsAtMillis, ok := integerValue(endsAtValue)
	if !ok || endsAtMillis <= 0 {
		return nil, apierr.NewInvalidParam()
	}
	winnerCount, ok := integerValue(winnerCountValue)
	if !ok || winnerCount < 1 || winnerCount > 1000 {
		return nil, apierr.NewInvalidParam()
	}
	endsAt := time.UnixMilli(int64(endsAtMillis)).UTC()
	if !endsAt.After(time.Now()) {
		return nil, apierr.NewInvalidParam()
	}
	return &note.LotteryOptions{EndsAt: endsAt, WinnerCount: int32(winnerCount)}, nil
}

func integerValue(raw any) (int64, bool) {
	switch value := raw.(type) {
	case int:
		return int64(value), true
	case int64:
		return value, true
	case float64:
		if value != float64(int64(value)) {
			return 0, false
		}
		return int64(value), true
	default:
		return 0, false
	}
}

// fileList reads the files of the create endpoint.
//
// It reports whether the caller named files at all, because the upstream
// backend asks for a body when it did not.
func fileList(params api.Params, names ...string) ([]string, bool, error) {
	for _, name := range names {
		raw, present := params[name]
		if !present {
			continue
		}

		items, ok := raw.([]any)
		if !ok {
			return nil, false, apierr.NewInvalidParam()
		}
		// The upstream backend wants at least one file and at most sixteen,
		// and it wants every file to be named only once.
		if len(items) < 1 || len(items) > 16 {
			return nil, false, apierr.NewInvalidParam()
		}

		ids := make([]string, 0, len(items))
		seen := map[string]bool{}
		for _, item := range items {
			id, ok := item.(string)
			if !ok || !idPattern.MatchString(id) {
				return nil, false, apierr.NewInvalidParam()
			}
			if seen[id] {
				return nil, false, apierr.NewInvalidParam()
			}
			seen[id] = true
			ids = append(ids, id)
		}
		return ids, true, nil
	}
	return nil, false, nil
}

// idList reads a list of identifiers of the create endpoint.
func idList(raw any) ([]string, error) {
	items, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	ids := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		id, ok := item.(string)
		if !ok || !idPattern.MatchString(id) {
			return nil, apierr.NewInvalidParam()
		}
		if seen[id] {
			return nil, apierr.NewInvalidParam()
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}

// pollOptions reads the poll of the create endpoint.
func pollOptions(raw any) (*note.PollOptions, error) {
	poll, ok := raw.(map[string]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	rawChoices, present := poll["choices"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}
	choices, ok := rawChoices.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if len(choices) < note.MinPollChoices || len(choices) > note.MaxPollChoices {
		return nil, apierr.NewInvalidParam()
	}

	out := &note.PollOptions{}
	seen := map[string]bool{}
	for _, item := range choices {
		text, ok := item.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		if length := utf16Length(text); length < 1 || length > note.MaxPollChoiceLength {
			return nil, apierr.NewInvalidParam()
		}
		// The upstream backend wants every choice to be named only once.
		if seen[text] {
			return nil, apierr.NewInvalidParam()
		}
		seen[text] = true
		out.Choices = append(out.Choices, text)
	}

	if raw, present := poll["multiple"]; present {
		multiple, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		out.Multiple = multiple
	}

	// The upstream backend takes the moment the poll ends from
	// `expiredAfter` when it is given, and from `expiresAt` otherwise.
	// `expiredAfter` counts the milliseconds from now, `expiresAt` the
	// milliseconds since the epoch.
	if raw, present := poll["expiredAfter"]; present && raw != nil {
		expiredAfter, ok := raw.(float64)
		if !ok || expiredAfter < 1 {
			return nil, apierr.NewInvalidParam()
		}
		expiresAt := time.Now().Add(time.Duration(expiredAfter) * time.Millisecond)
		out.ExpiresAt = &expiresAt
		return out, nil
	}

	if raw, present := poll["expiresAt"]; present && raw != nil {
		expiresAt, ok := raw.(float64)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		moment := time.UnixMilli(int64(expiresAt))
		out.ExpiresAt = &moment
	}

	return out, nil
}

// noteCreateError renders the error of the create endpoint.
func noteCreateError(err error) error {
	switch {
	case errors.Is(err, notelottery.ErrLotteryDisabled):
		return lotteryError("Note lotteries are disabled by this instance.", "LOTTERY_DISABLED", http.StatusForbidden)
	case errors.Is(err, notelottery.ErrLotteryPolicyRejected):
		return lotteryError("You are not allowed to create note lotteries.", "LOTTERY_POLICY_REJECTED", http.StatusForbidden)
	case errors.Is(err, notelottery.ErrLotteryLimitExceeded):
		return newNoteError("You have reached the active lottery limit.", "LOTTERY_LIMIT_EXCEEDED", "07f0f26e-54f5-4711-a798-43bd3b956bea")
	case errors.Is(err, note.ErrInvalidLotteryNote):
		return newNoteError("The lottery settings are invalid.", "INVALID_LOTTERY", "75c3aa6a-b56f-4ed8-8399-31b869bac133")
	case errors.Is(err, note.ErrNoSuchFile):
		return newNoteError("Some files are not found.", "NO_SUCH_FILE", "b6992544-63e7-67f0-fa7f-32444b1b5306")
	case errors.Is(err, note.ErrNoSuchRenoteTarget):
		return newNoteError("No such renote target.", "NO_SUCH_RENOTE_TARGET", "b5c90186-4ab0-49c8-9bba-a1f76c282ba4")
	case errors.Is(err, note.ErrCannotReRenote):
		return newNoteError("You can not Renote a pure Renote.", "CANNOT_RENOTE_TO_A_PURE_RENOTE", "fd4cc33e-2a37-48dd-99cc-9b806eb2031a")
	case errors.Is(err, note.ErrRenoteVisibility):
		return newNoteError("You can not Renote due to target visibility.", "CANNOT_RENOTE_DUE_TO_VISIBILITY", "be9529e9-fe72-4de0-ae43-0b363c4938af")
	case errors.Is(err, note.ErrCannotRenoteOutsideOfChannel):
		return newNoteError("Cannot renote outside of channel.", "CANNOT_RENOTE_OUTSIDE_OF_CHANNEL", "33510210-8452-094c-6227-4a6c05d99f00")
	case errors.Is(err, note.ErrNoSuchReplyTarget):
		return newNoteError("No such reply target.", "NO_SUCH_REPLY_TARGET", "749ee0f6-d3da-459a-bf02-282e2da4292c")
	case errors.Is(err, note.ErrCannotReplyToPureRenote):
		return newNoteError("You can not reply to a pure Renote.", "CANNOT_REPLY_TO_A_PURE_RENOTE", "3ac74a84-8fd5-4bb0-870f-01804f82ce15")
	case errors.Is(err, note.ErrCannotReplyToInvisibleNote):
		return newNoteError("You cannot reply to an invisible Note.", "CANNOT_REPLY_TO_AN_INVISIBLE_NOTE", "b98980fa-3780-406c-a935-b6d0eeee10d1")
	case errors.Is(err, note.ErrCannotReplyToSpecifiedVisibilityNoteWithExtendedVisibility):
		return newNoteError("You cannot reply to a specified visibility note with extended visibility.", "CANNOT_REPLY_TO_SPECIFIED_VISIBILITY_NOTE_WITH_EXTENDED_VISIBILITY", "ed940410-535c-4d5e-bfa3-af798671e93c")
	case errors.Is(err, note.ErrYouHaveBeenBlocked):
		return newNoteError("You have been blocked by this user.", "YOU_HAVE_BEEN_BLOCKED", "b390d7e1-8a5e-46ed-b625-06271cafd3d3")
	case errors.Is(err, note.ErrContainsProhibitedWords):
		return newNoteError("Cannot post because it contains prohibited words.", "CONTAINS_PROHIBITED_WORDS", "aa6e01d3-a85c-669d-758a-76aab43af334")
	case errors.Is(err, note.ErrContainsTooManyMentions):
		return newNoteError("Cannot post because it exceeds the allowed number of mentions.", "CONTAINS_TOO_MANY_MENTIONS", "4de0363a-3046-481b-9b0f-feff3e211025")
	case errors.Is(err, note.ErrCannotCreateAlreadyExpiredPoll):
		return newNoteError("Poll is already expired.", "CANNOT_CREATE_ALREADY_EXPIRED_POLL", "04da457d-b083-4055-9082-955525eda5a5")
	case errors.Is(err, note.ErrNoSuchChannel):
		return newNoteError("No such channel.", "NO_SUCH_CHANNEL", "b1653923-5453-4edc-b786-7c4f39bb0bbb")
	case errors.Is(err, note.ErrPostingNotAllowed):
		return newNoteError("You are not allowed to post in this channel.", "POSTING_NOT_ALLOWED", "b1653923-5453-4edc-b786-7c4f39bb0bbb")
	case errors.Is(err, note.ErrThreadClosed):
		return newNoteError("The thread is closed.", "THREAD_CLOSED", "abe3fe10-b7cd-4512-90f3-e6d94cb0d78b")
	case errors.Is(err, note.ErrNoSuchChannelTag):
		return newNoteError("No such tag of the channel.", "NO_SUCH_CHANNEL_TAG", "e11821bf-b905-4833-9250-cc238ab41838")
	case errors.Is(err, note.ErrChannelTagRequired):
		return newNoteError("The channel requires a tag.", "CHANNEL_TAG_REQUIRED", "33c81dc7-939c-4e2a-ad26-d3963d1d8127")
	default:
		return err
	}
}

// newNoteError renders an error of the create endpoint.
func newNoteError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// currentUser returns the authenticated caller of a request.
func currentUser(ctx context.Context, req *api.Request) (*sqlc.User, error) {
	if req.User == nil {
		return nil, nil
	}
	service := req.Deps.Users
	return service.FindByID(ctx, req.User.ID)
}
