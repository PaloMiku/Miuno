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
	"time"

	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/langmap"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the account endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchAvatar           = "539f3a45-f215-4f81-a9a8-31293640207f"
	errIDNoSuchBanner           = "0d8f5629-f210-41c2-9433-735831a58595"
	errIDAvatarNotAnImage       = "f419f9f8-2f4d-46b1-9fb4-49d3a2fd7191"
	errIDBannerNotAnImage       = "75aedb19-2afd-4e6d-87fc-67941256fa60"
	errIDAvatarIsSensitive      = "71bb5e53-4742-4609-b465-36081e131208"
	errIDBannerIsSensitive      = "e148b34c-9f33-4300-93e0-7817008fb366"
	errIDInvalidRegexp          = "0d786918-10df-41cd-8f33-8dec7d9a89a5"
	errIDTooManyMutedWords      = "010665b1-a211-42d2-bc64-8f6609d79785"
	errIDRestrictedByRole       = "8feff0ba-5ab5-585b-31f4-4df816663fad"
	errIDNameContainsProhibited = "0b3f9f6a-2f4d-4b1f-9fb4-49d3a2fd7191"
	errIDNoSuchNotePin          = "56734f8b-3928-431e-bf80-6ff87df40cb3"
	errIDPinLimitExceeded       = "72dab508-c64d-498f-8740-a8eec1ba385a"
	errIDAlreadyPinned          = "8b18c2b7-68fe-4edb-9892-c0cbaeb6c913"
	errIDNoSuchNoteUnpin        = "454170ce-9d63-4a43-9da1-ea10afe81e21"
	errIDNoSuchUserUpdateMemo   = "6fef56f3-e765-4957-88e5-c6f65329b8a5"
	errIDNoSuchUserAlsoKnownAs  = "fcd2eef9-a9b2-4c4f-8624-038099e90aa5"
	errIDForbiddenToSetYourself = "25c90186-4ab0-49c8-9bba-a1fa6c202ba4"
	errIDUriNull                = "bf326f31-d430-4f97-9933-5d61e4d48a23"
	errIDNoSuchPinnedPage       = "8e01b590-7eb9-431b-a239-860e086c408e"
)

// followApprovalMaxSeconds is the longest time a client may ask an account
// to wait before it may follow it.
//
// The rules are the ones of the upstream i/update endpoint.
const followApprovalMaxSeconds = 30 * 24 * 60 * 60

// birthdayPattern matches the birthday of an account.
var birthdayPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// iUpdate changes the profile of the account of the caller.
//
// The rules are the ones of the upstream i/update endpoint.
func iUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readUpdateOptions(req.Params)
	if err != nil {
		return nil, err
	}
	if opts.PinnedPageID.Set && !opts.PinnedPageID.Null {
		found, err := req.Deps.Pages.Find(ctx, opts.PinnedPageID.Value)
		if err != nil {
			return nil, err
		}
		if found == nil || found.UserID != me.ID {
			return nil, newAccountError("No such page.", "NO_SUCH_PAGE", errIDNoSuchPinnedPage)
		}
	}
	if opts.NotificationRecieveConfig.Set {
		opts.NotificationRecieveConfig.Value = notification.FilterReceiveConfig(opts.NotificationRecieveConfig.Value)
	}

	service := req.Deps.Users

	// The accounts the account is known as are the accounts of this instance,
	// and their addresses are written.
	knownAs, err := readAlsoKnownAs(ctx, req, service, me)
	if err != nil {
		return nil, err
	}
	opts.AlsoKnownAs = knownAs

	// The private fields of the account are only given to a caller that
	// holds the native token of the account.
	opts.IncludeSecrets = req.User != nil && req.User.AccessTokenID == ""

	packed, err := service.Update(ctx, me, opts)
	if err != nil {
		return nil, translateUpdateError(err)
	}

	// The upstream implementation accepts the follow requests of the account
	// when it takes the lock off.
	if opts.IsLocked.Set && !opts.IsLocked.Value && me.IsLocked {
		followee, err := service.FindByID(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if followee != nil {
			followingService := req.Deps.Following
			if err := followingService.AcceptAllFollowRequests(ctx, followee); err != nil {
				return nil, err
			}
		}
	}

	return packed, nil
}

// iPin pins a note of the account of the caller.
//
// The rules are the ones of the upstream i/pin endpoint.
func iPin(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	if err := service.Pin(ctx, me, noteID); err != nil {
		switch {
		case errors.Is(err, user.ErrNoSuchNote):
			return nil, newAccountError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNotePin)
		case errors.Is(err, user.ErrPinLimitExceeded):
			return nil, newAccountError("You can not pin notes any more.", "PIN_LIMIT_EXCEEDED", errIDPinLimitExceeded)
		case errors.Is(err, user.ErrAlreadyPinned):
			return nil, newAccountError("That note has already been pinned.", "ALREADY_PINNED", errIDAlreadyPinned)
		}
		return nil, err
	}

	return service.Pack(ctx, me, user.PackOptions{
		Schema: user.SchemaMeDetailed,
		Me:     me,
	})
}

// iUnpin takes the pin of a note of the account of the caller back.
//
// The rules are the ones of the upstream i/unpin endpoint.
func iUnpin(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	if err := service.Unpin(ctx, me, noteID); err != nil {
		if errors.Is(err, user.ErrNoSuchNote) {
			return nil, newAccountError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteUnpin)
		}
		return nil, err
	}

	return service.Pack(ctx, me, user.PackOptions{
		Schema: user.SchemaMeDetailed,
		Me:     me,
	})
}

// usersUpdateMemo writes the personal memo the caller wrote about a user.
//
// The rules are the ones of the upstream users/update-memo endpoint.
func usersUpdateMemo(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	targetID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	memo, present := req.Params["memo"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}
	text, ok := memo.(string)
	if !ok && memo != nil {
		return nil, apierr.NewInvalidParam()
	}
	if memo == nil {
		text = ""
	}

	service := req.Deps.Users

	target, err := service.FindByID(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserUpdateMemo)
	}

	// An empty memo deletes the memo of the user.
	if text == "" {
		if err := req.Deps.Queries.UserMemoDelete(ctx, sqlc.UserMemoDeleteParams{
			UserID:       me.ID,
			TargetUserID: target.ID,
		}); err != nil {
			return nil, err
		}
		return nil, nil
	}

	if err := req.Deps.Queries.UserMemoSet(ctx, sqlc.UserMemoSetParams{
		ID:           mid.AID(time.Now()),
		UserID:       me.ID,
		TargetUserID: target.ID,
		Memo:         text,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// readUpdateOptions reads the parameters of the account update.
//
// The rules are the ones of the upstream i/update endpoint.
func readUpdateOptions(params api.Params) (user.UpdateOptions, error) {
	var opts user.UpdateOptions

	name, err := optionalText(params, "name")
	if err != nil {
		return opts, err
	}
	if name.Set && !name.Null {
		if len(name.Value) < 1 || len(name.Value) > 50 {
			return opts, apierr.NewInvalidParam()
		}
	}
	opts.Name = name

	description, err := optionalText(params, "description")
	if err != nil {
		return opts, err
	}
	if description.Set && !description.Null {
		if len(description.Value) < 1 || len(description.Value) > 1500 {
			return opts, apierr.NewInvalidParam()
		}
	}
	opts.Description = description

	followedMessage, err := optionalText(params, "followedMessage")
	if err != nil {
		return opts, err
	}
	if followedMessage.Set && !followedMessage.Null {
		if len(followedMessage.Value) < 1 || len(followedMessage.Value) > 256 {
			return opts, apierr.NewInvalidParam()
		}
	}
	opts.FollowedMessage = followedMessage

	location, err := optionalText(params, "location")
	if err != nil {
		return opts, err
	}
	if location.Set && !location.Null {
		if len(location.Value) < 1 || len(location.Value) > 50 {
			return opts, apierr.NewInvalidParam()
		}
	}
	opts.Location = location

	birthday, err := optionalText(params, "birthday")
	if err != nil {
		return opts, err
	}
	if birthday.Set && !birthday.Null && !birthdayPattern.MatchString(birthday.Value) {
		return opts, apierr.NewInvalidParam()
	}
	opts.Birthday = birthday

	lang, err := optionalText(params, "lang")
	if err != nil {
		return opts, err
	}
	if lang.Set && !lang.Null && !langmap.Has(lang.Value) {
		return opts, apierr.NewInvalidParam()
	}
	opts.Lang = lang

	chatScope, err := optionalEnum(params, "chatScope", "everyone", "followers", "following", "mutual", "none")
	if err != nil {
		return opts, err
	}
	opts.ChatScope = chatScope

	followingVisibility, err := optionalEnum(params, "followingVisibility", "public", "followers", "private")
	if err != nil {
		return opts, err
	}
	opts.FollowingVisibility = followingVisibility

	followersVisibility, err := optionalEnum(params, "followersVisibility", "public", "followers", "private")
	if err != nil {
		return opts, err
	}
	opts.FollowersVisibility = followersVisibility

	mutedWords, err := optionalMuteWords(params, "mutedWords")
	if err != nil {
		return opts, err
	}
	opts.MutedWords = mutedWords

	hardMutedWords, err := optionalMuteWords(params, "hardMutedWords")
	if err != nil {
		return opts, err
	}
	opts.HardMutedWords = hardMutedWords

	hardMutedEmojis, err := optionalStringList(params, "hardMutedEmojis")
	if err != nil {
		return opts, err
	}
	opts.HardMutedEmojis = hardMutedEmojis

	notificationConfig, err := optionalObject(params, "notificationRecieveConfig")
	if err != nil {
		return opts, err
	}
	opts.NotificationRecieveConfig = notificationConfig

	emailNotificationTypes, err := optionalStringList(params, "emailNotificationTypes")
	if err != nil {
		return opts, err
	}
	opts.EmailNotificationTypes = emailNotificationTypes

	mutedInstances, err := optionalStringList(params, "mutedInstances")
	if err != nil {
		return opts, err
	}
	opts.MutedInstances = mutedInstances

	fields, err := optionalFields(params, "fields")
	if err != nil {
		return opts, err
	}
	opts.Fields = fields

	decorations, err := optionalDecorations(params, "avatarDecorations")
	if err != nil {
		return opts, err
	}
	opts.AvatarDecorations = decorations

	avatarID, err := optionalID(params, "avatarId")
	if err != nil {
		return opts, err
	}
	opts.AvatarID = avatarID

	bannerID, err := optionalID(params, "bannerId")
	if err != nil {
		return opts, err
	}
	opts.BannerID = bannerID

	pinnedPageID, err := optionalID(params, "pinnedPageId")
	if err != nil {
		return opts, err
	}
	opts.PinnedPageID = pinnedPageID

	booleans := []struct {
		name string
		out  *user.Optional[bool]
	}{
		{"isLocked", &opts.IsLocked},
		{"isExplorable", &opts.IsExplorable},
		{"hideOnlineStatus", &opts.HideOnlineStatus},
		{"publicReactions", &opts.PublicReactions},
		{"carefulBot", &opts.CarefulBot},
		{"autoAcceptFollowed", &opts.AutoAcceptFollowed},
		{"noCrawle", &opts.NoCrawle},
		{"preventAiLearning", &opts.PreventAiLearning},
		{"requireSigninToViewContents", &opts.RequireSigninToViewContents},
		{"isBot", &opts.IsBot},
		{"isCat", &opts.IsCat},
		{"injectFeaturedNote", &opts.InjectFeaturedNote},
		{"receiveAnnouncementEmail", &opts.ReceiveAnnouncementEmail},
		{"alwaysMarkNsfw", &opts.AlwaysMarkNsfw},
		{"autoSensitive", &opts.AutoSensitive},
	}
	for _, entry := range booleans {
		value, err := optionalBool(params, entry.name)
		if err != nil {
			return opts, err
		}
		*entry.out = value
	}

	numbers := []struct {
		name string
		out  *user.Optional[int32]
		max  int
	}{
		{"followApprovalLocalSeconds", &opts.FollowApprovalLocalSeconds, followApprovalMaxSeconds},
		{"followApprovalRemoteSeconds", &opts.FollowApprovalRemoteSeconds, followApprovalMaxSeconds},
		{"makeNotesFollowersOnlyBefore", &opts.MakeNotesFollowersOnlyBefore, 0},
		{"makeNotesHiddenBefore", &opts.MakeNotesHiddenBefore, 0},
	}
	for _, entry := range numbers {
		value, err := optionalInt(params, entry.name)
		if err != nil {
			return opts, err
		}
		if value.Set && !value.Null && entry.max > 0 && (value.Value < 0 || int(value.Value) > entry.max) {
			return opts, apierr.NewInvalidParam()
		}
		*entry.out = value
	}

	return opts, nil
}

// alsoKnownAsMaxItems is the longest list of accounts an account may be known
// as.
//
// The rules are the ones of the upstream i/update endpoint.
const alsoKnownAsMaxItems = 10

// readAlsoKnownAs reads the accounts the account is known as.
//
// The rules are the ones of the upstream i/update endpoint: the list holds at
// most ten accounts, every account of it must be known to the instance, the
// account may not name itself, and an account that moved already may not
// change the list.
//
// The upstream backend resolves the account of another instance when the
// caller names it, and it holds the address of the account in the vocabulary
// of the federation.
func readAlsoKnownAs(ctx context.Context, req *api.Request, service *user.Service, me *sqlc.User) (user.Optional[[]string], error) {
	raw, present := req.Params["alsoKnownAs"]
	if !present {
		return user.None[[]string](), nil
	}

	// The upstream backend checks the shape of the list before the handler of
	// the endpoint runs, so a list that is not a list of ten texts at most is
	// refused with the invalid parameter error.
	list, ok := raw.([]any)
	if !ok {
		return user.None[[]string](), apierr.NewInvalidParam()
	}
	if len(list) > alsoKnownAsMaxItems {
		return user.None[[]string](), apierr.NewInvalidParam()
	}

	seen := map[string]bool{}
	for _, item := range list {
		line, ok := item.(string)
		if !ok {
			return user.None[[]string](), apierr.NewInvalidParam()
		}
		if seen[line] {
			return user.None[[]string](), apierr.NewInvalidParam()
		}
		seen[line] = true
	}

	// An account that moved already may not change the accounts it is known
	// as.
	if me.MovedToURI != nil {
		return user.None[[]string](), apierr.NewAccountMoved()
	}

	addresses := []string{}
	known := map[string]bool{}
	for _, item := range list {
		line := item.(string)

		// Every account of the list must be known to the instance.
		if line == "" {
			return user.None[[]string](), newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserAlsoKnownAs)
		}
		knownAs, err := resolveAcct(ctx, req, service, line)
		if err != nil {
			return user.None[[]string](), err
		}
		if knownAs == nil {
			return user.None[[]string](), newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserAlsoKnownAs)
		}
		if knownAs.ID == me.ID {
			return user.None[[]string](), newAccountError(
				"You can't set yourself as your own alias.", "FORBIDDEN_TO_SET_YOURSELF", errIDForbiddenToSetYourself)
		}

		// The upstream backend holds the address of the account of another
		// instance in the vocabulary of the federation, and the address of an
		// account of this instance in the address of the web.
		address := service.URIOf(knownAs.ID)
		if !knownAs.IsLocal() {
			if knownAs.URI == nil || *knownAs.URI == "" {
				return user.None[[]string](), newAccountError(
					"The URI of the account is not set.", "URI_NULL", errIDUriNull)
			}
			address = *knownAs.URI
		}
		if known[address] {
			continue
		}
		known[address] = true
		addresses = append(addresses, address)
	}

	return user.Some(addresses), nil
}

// resolveAcct returns the account that the address of an account names.
//
// The upstream backend resolves the account of another instance with the
// service `RemoteUserResolveService`, and it looks the account of this
// instance up in the database of the instance.
//
// An address that ends with an at sign names an account of an instance whose
// name is empty, because the parser of the addresses of the upstream backend
// splits the address at the at sign and keeps the empty text behind it. Such
// an address names no account.
//
// Source: packages/backend/src/server/api/endpoints/i/update.ts
func resolveAcct(ctx context.Context, req *api.Request, service *user.Service, acct string) (*sqlc.User, error) {
	username, host := user.ParseAcct(acct)
	if host != nil {
		resolved, err := resolveRemoteUser(ctx, req, username, host)
		if err != nil {
			return nil, nil
		}
		return resolved, nil
	}
	return service.FindByUsername(ctx, username)
}

// optionalText reads a text parameter that the client may leave out.
func optionalText(params api.Params, name string) (user.Optional[string], error) {
	raw, present := params[name]
	if !present {
		return user.None[string](), nil
	}
	if raw == nil {
		return user.Null[string](), nil
	}
	value, ok := raw.(string)
	if !ok {
		return user.None[string](), apierr.NewInvalidParam()
	}
	return user.Some(value), nil
}

// optionalBool reads a boolean parameter that the client may leave out.
func optionalBool(params api.Params, name string) (user.Optional[bool], error) {
	raw, present := params[name]
	if !present {
		return user.None[bool](), nil
	}
	value, ok := raw.(bool)
	if !ok {
		return user.None[bool](), apierr.NewInvalidParam()
	}
	return user.Some(value), nil
}

// optionalInt reads a number parameter that the client may leave out.
func optionalInt(params api.Params, name string) (user.Optional[int32], error) {
	raw, present := params[name]
	if !present {
		return user.None[int32](), nil
	}
	if raw == nil {
		return user.Null[int32](), nil
	}
	value, ok := raw.(float64)
	if !ok || value != float64(int32(value)) {
		return user.None[int32](), apierr.NewInvalidParam()
	}
	return user.Some(int32(value)), nil
}

// optionalID reads an identifier parameter that the client may leave out.
func optionalID(params api.Params, name string) (user.Optional[string], error) {
	value, err := optionalText(params, name)
	if err != nil {
		return value, err
	}
	if value.Set && !value.Null && !idPattern.MatchString(value.Value) {
		return user.None[string](), apierr.NewInvalidParam()
	}
	return value, nil
}

// optionalEnum reads a parameter that holds one of the given values.
func optionalEnum(params api.Params, name string, allowed ...string) (user.Optional[string], error) {
	value, err := optionalText(params, name)
	if err != nil {
		return value, err
	}
	if !value.Set || value.Null {
		return value, nil
	}
	for _, candidate := range allowed {
		if candidate == value.Value {
			return value, nil
		}
	}
	return user.None[string](), apierr.NewInvalidParam()
}

// optionalStringList reads a list of texts that the client may leave out.
func optionalStringList(params api.Params, name string) (user.Optional[[]string], error) {
	raw, present := params[name]
	if !present || raw == nil {
		return user.None[[]string](), nil
	}
	list, ok := raw.([]any)
	if !ok {
		return user.None[[]string](), apierr.NewInvalidParam()
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		value, ok := item.(string)
		if !ok {
			return user.None[[]string](), apierr.NewInvalidParam()
		}
		out = append(out, value)
	}
	return user.Some(out), nil
}

// optionalObject reads an object that the client may leave out.
func optionalObject(params api.Params, name string) (user.Optional[map[string]any], error) {
	raw, present := params[name]
	if !present || raw == nil {
		return user.None[map[string]any](), nil
	}
	value, ok := raw.(map[string]any)
	if !ok {
		return user.None[map[string]any](), apierr.NewInvalidParam()
	}
	return user.Some(value), nil
}

// optionalMuteWords reads the muted words that the client may leave out.
//
// The upstream implementation accepts a list of words and a list of lists of
// words.
func optionalMuteWords(params api.Params, name string) (user.Optional[[]user.MuteWord], error) {
	raw, present := params[name]
	if !present || raw == nil {
		return user.None[[]user.MuteWord](), nil
	}
	list, ok := raw.([]any)
	if !ok {
		return user.None[[]user.MuteWord](), apierr.NewInvalidParam()
	}

	out := make([]user.MuteWord, 0, len(list))
	for _, item := range list {
		switch value := item.(type) {
		case string:
			out = append(out, user.MuteWord{Words: []string{value}})
		case []any:
			words := make([]string, 0, len(value))
			for _, entry := range value {
				word, ok := entry.(string)
				if !ok {
					return user.None[[]user.MuteWord](), apierr.NewInvalidParam()
				}
				words = append(words, word)
			}
			out = append(out, user.MuteWord{Words: words, IsList: true})
		default:
			return user.None[[]user.MuteWord](), apierr.NewInvalidParam()
		}
	}
	return user.Some(out), nil
}

// optionalFields reads the fields of the profile that the client may leave
// out.
func optionalFields(params api.Params, name string) (user.Optional[[]user.Field], error) {
	raw, present := params[name]
	if !present || raw == nil {
		return user.None[[]user.Field](), nil
	}
	list, ok := raw.([]any)
	if !ok {
		return user.None[[]user.Field](), apierr.NewInvalidParam()
	}
	if len(list) > 16 {
		return user.None[[]user.Field](), apierr.NewInvalidParam()
	}

	out := make([]user.Field, 0, len(list))
	for _, item := range list {
		object, ok := item.(map[string]any)
		if !ok {
			return user.None[[]user.Field](), apierr.NewInvalidParam()
		}
		fieldName, ok := object["name"].(string)
		if !ok {
			return user.None[[]user.Field](), apierr.NewInvalidParam()
		}
		fieldValue, ok := object["value"].(string)
		if !ok {
			return user.None[[]user.Field](), apierr.NewInvalidParam()
		}
		out = append(out, user.Field{Name: fieldName, Value: fieldValue})
	}
	return user.Some(out), nil
}

// optionalDecorations reads the decorations of the avatar that the client
// may leave out.
func optionalDecorations(params api.Params, name string) (user.Optional[[]user.AvatarDecoration], error) {
	raw, present := params[name]
	if !present || raw == nil {
		return user.None[[]user.AvatarDecoration](), nil
	}
	list, ok := raw.([]any)
	if !ok {
		return user.None[[]user.AvatarDecoration](), apierr.NewInvalidParam()
	}
	if len(list) > 16 {
		return user.None[[]user.AvatarDecoration](), apierr.NewInvalidParam()
	}

	out := make([]user.AvatarDecoration, 0, len(list))
	for _, item := range list {
		object, ok := item.(map[string]any)
		if !ok {
			return user.None[[]user.AvatarDecoration](), apierr.NewInvalidParam()
		}
		id, ok := object["id"].(string)
		if !ok || !idPattern.MatchString(id) {
			return user.None[[]user.AvatarDecoration](), apierr.NewInvalidParam()
		}

		decoration := user.AvatarDecoration{ID: id}
		if angle, ok := object["angle"]; ok && angle != nil {
			value, ok := angle.(float64)
			if !ok {
				return user.None[[]user.AvatarDecoration](), apierr.NewInvalidParam()
			}
			decoration.Angle = value
		}
		if flipH, ok := object["flipH"]; ok && flipH != nil {
			value, ok := flipH.(bool)
			if !ok {
				return user.None[[]user.AvatarDecoration](), apierr.NewInvalidParam()
			}
			decoration.FlipH = value
		}
		if offsetX, ok := object["offsetX"]; ok && offsetX != nil {
			value, ok := offsetX.(float64)
			if !ok {
				return user.None[[]user.AvatarDecoration](), apierr.NewInvalidParam()
			}
			decoration.OffsetX = value
		}
		if offsetY, ok := object["offsetY"]; ok && offsetY != nil {
			value, ok := offsetY.(float64)
			if !ok {
				return user.None[[]user.AvatarDecoration](), apierr.NewInvalidParam()
			}
			decoration.OffsetY = value
		}
		out = append(out, decoration)
	}
	return user.Some(out), nil
}

// translateUpdateError turns the reasons of a failed update into the errors
// the upstream backend answers with.
func translateUpdateError(err error) error {
	switch {
	case errors.Is(err, user.ErrNoSuchAvatar):
		return newAccountError("No such avatar file.", "NO_SUCH_AVATAR", errIDNoSuchAvatar)
	case errors.Is(err, user.ErrNoSuchBanner):
		return newAccountError("No such banner file.", "NO_SUCH_BANNER", errIDNoSuchBanner)
	case errors.Is(err, user.ErrAvatarNotAnImage):
		return newAccountError("The file specified as an avatar is not an image.", "AVATAR_NOT_AN_IMAGE", errIDAvatarNotAnImage)
	case errors.Is(err, user.ErrBannerNotAnImage):
		return newAccountError("The file specified as a banner is not an image.", "BANNER_NOT_AN_IMAGE", errIDBannerNotAnImage)
	case errors.Is(err, user.ErrAvatarIsSensitive):
		return newAccountError("The file specified as an avatar is marked as sensitive.", "AVATAR_IS_SENSITIVE", errIDAvatarIsSensitive)
	case errors.Is(err, user.ErrBannerIsSensitive):
		return newAccountError("The file specified as a banner is marked as sensitive.", "BANNER_IS_SENSITIVE", errIDBannerIsSensitive)
	case errors.Is(err, user.ErrInvalidRegexp):
		return newAccountError("Invalid Regular Expression.", "INVALID_REGEXP", errIDInvalidRegexp)
	case errors.Is(err, user.ErrTooManyMutedWords):
		return newAccountError("Too many muted words.", "TOO_MANY_MUTED_WORDS", errIDTooManyMutedWords)
	case errors.Is(err, user.ErrRestrictedByRole):
		return newAccountError("This feature is restricted by your role.", "RESTRICTED_BY_ROLE", errIDRestrictedByRole)
	case errors.Is(err, user.ErrNameContainsProhibitedWords):
		// The upstream backend answers this one with the status of an
		// unprocessable entity.
		return &apierr.APIError{
			Message:        "Your new name contains prohibited words.",
			Code:           "YOUR_NAME_CONTAINS_PROHIBITED_WORDS",
			ID:             errIDNameContainsProhibited,
			Kind:           apierr.KindClient,
			HTTPStatusCode: http.StatusUnprocessableEntity,
		}
	}
	return err
}

// newAccountError renders an error of the account endpoints.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newAccountError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
