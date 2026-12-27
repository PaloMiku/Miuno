/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/channel"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mfm"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the channel endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchChannelCreate     = "cd1e9f3e-5a12-4ab4-96f6-5d0a2cc32050"
	errIDNoSuchChannelShow       = "6f6c314b-7486-4897-8966-c04a66a02923"
	errIDNoSuchChannelUpdate     = "f9c5467f-d492-4c3c-9a8d-a70dacc86512"
	errIDAccessDeniedChannel     = "1fb7cb09-d46a-4fdf-b8df-057788cce513"
	errIDNoSuchFileChannelUpdate = "e86c14a4-0da2-4032-8df3-e737a04c7f3b"
	errIDNoSuchChannelFollow     = "c0031718-d573-4e85-928e-10039f1fbb68"
	errIDAlreadyFollowingChannel = "7db31665-651e-40c1-8e6e-28e9ad829a2d"
	errIDNoSuchChannelUnfollow   = "19959ee9-0153-4c51-bbd9-a98c49dc59d6"
	errIDNoSuchChannelFavorite   = "4938f5f3-6167-4c04-9149-6607b7542861"
	errIDNoSuchChannelUnfavorite = "353c68dd-131a-476c-aa99-88a345e83668"
	errIDNoSuchChannelTimeline   = "4d0eeeba-a02c-4c3c-9966-ef60d38d2e7f"
	errIDNoSuchChannelMute       = "7174361e-d58f-31d6-2e7c-6fb830786a3f"
	errIDAlreadyMutingChannel    = "5a251978-769a-da44-3e89-3931e43bb592"
	errIDExpiresAtIsPast         = "42b32236-df2c-a45f-fdbf-def67268f749"
	errIDNoSuchChannelUnmute     = "e7998769-6e94-d9c2-6b8f-94a527314aba"
	errIDNotMutingChannel        = "14d55962-6ea8-d990-1333-d6bef78dc2ab"
	errIDNoSuchChannelMember     = "fb8ee2d1-96b1-4cf0-a420-9ce893faf585"
	errIDCannotChangeOwner       = "20b5225d-fc1e-4254-b7e7-8eb983953f0a"
	errIDNoSuchChannelThread     = "51cb2c52-a646-4312-a77c-e0c0f0cd485c"
)

// channelColorPattern matches a hexadecimal color of a channel.
var channelColorPattern = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// channelsCreate makes a channel.
//
// The rules are the ones of the upstream channels/create endpoint.
func channelsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	// The role of the account has to allow it.
	policies, err := req.Deps.Users.Policies(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if allowed, ok := policies["canCreateChannel"].(bool); ok && !allowed {
		return nil, apierr.NewRolePolicyDenied()
	}

	name, ok := req.Params["name"].(string)
	if !ok || name == "" || len(name) > 128 {
		return nil, apierr.NewInvalidParam()
	}

	opts := channel.CreateOptions{Name: name}

	// The parameters below are nullable in the upstream, and the editor of the
	// channel sends an empty one as null. A null therefore means that the
	// value is left out rather than that it is wrong.
	if raw, present := req.Params["description"]; present && raw != nil {
		description, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		if len(description) > 2048 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Description = &description
	}

	if raw, present := req.Params["bannerId"]; present && raw != nil {
		bannerID, ok := raw.(string)
		if !ok || !idPattern.MatchString(bannerID) {
			return nil, apierr.NewInvalidParam()
		}
		opts.BannerID = &bannerID
	}

	if raw, present := req.Params["color"]; present {
		color, ok := raw.(string)
		if !ok || !channelColorPattern.MatchString(color) {
			return nil, apierr.NewInvalidParam()
		}
		opts.Color = &color
	}

	if raw, present := req.Params["isSensitive"]; present && raw != nil {
		sensitive, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.IsSensitive = &sensitive
	}

	if raw, present := req.Params["allowRenoteToExternal"]; present && raw != nil {
		allow, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.AllowRenoteToExternal = &allow
	}

	if raw, present := req.Params["postingPermission"]; present && raw != nil {
		permission, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch permission {
		case channel.PostingPermissionEveryone, channel.PostingPermissionMembers, channel.PostingPermissionManagers:
			opts.PostingPermission = &permission
		default:
			return nil, apierr.NewInvalidParam()
		}
	}

	if raw, present := req.Params["rules"]; present {
		values, err := channelTextList(raw)
		if err != nil {
			return nil, err
		}
		opts.Rules = values
	}

	// The banner of the channel has to be a file of the account.
	if opts.BannerID != nil {
		file, err := channelBanner(ctx, req, me, *opts.BannerID)
		if err != nil {
			return nil, err
		}
		if file == nil {
			return nil, newChannelError("No such file.", "NO_SUCH_FILE", errIDNoSuchChannelCreate, http.StatusBadRequest)
		}
	}

	service := req.Deps.Channels

	created, err := service.Create(ctx, me, opts)
	if err != nil {
		return nil, err
	}

	return service.Pack(ctx, created, channel.PackOptions{Me: me})
}

// channelsShow shows a channel.
//
// The rules are the ones of the upstream channels/show endpoint.
func channelsShow(ctx context.Context, req *api.Request) (any, error) {
	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Channels

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelShow, http.StatusBadRequest)
	}

	return service.Pack(ctx, found, channel.PackOptions{Me: me, Detailed: true})
}

// channelsUpdate changes a channel.
//
// The rules are the ones of the upstream channels/update endpoint.
func channelsUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Channels

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelUpdate, http.StatusBadRequest)
	}

	// Only the owner of the channel and a moderator may change it.
	moderator, err := req.Deps.Users.IsModerator(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if (found.UserID == nil || *found.UserID != me.ID) && !moderator {
		return nil, newChannelError(
			"You do not have edit privilege of the channel.",
			"ACCESS_DENIED", errIDAccessDeniedChannel, http.StatusBadRequest)
	}

	opts := channel.UpdateOptions{}

	if raw, present := req.Params["name"]; present {
		name, ok := raw.(string)
		if !ok || name == "" || len(name) > 128 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Name = &name
	}

	// The parameters below are nullable in the upstream. A null description
	// removes the description of the channel, and a null on the others leaves
	// the value alone.
	if raw, present := req.Params["description"]; present {
		if raw == nil {
			opts.ClearDescription = true
		} else {
			description, ok := raw.(string)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			if len(description) > 2048 {
				return nil, apierr.NewInvalidParam()
			}
			opts.Description = &description
		}
	}

	if raw, present := req.Params["bannerId"]; present {
		if value, ok := raw.(string); ok && value != "" {
			if !idPattern.MatchString(value) {
				return nil, apierr.NewInvalidParam()
			}
			file, err := channelBanner(ctx, req, me, value)
			if err != nil {
				return nil, err
			}
			if file == nil {
				return nil, newChannelError("No such file.", "NO_SUCH_FILE", errIDNoSuchFileChannelUpdate, http.StatusBadRequest)
			}
			opts.BannerID = &value
		} else {
			opts.ClearBanner = true
		}
	}

	if raw, present := req.Params["pinnedNoteIds"]; present {
		values, err := channelIDList(raw)
		if err != nil {
			return nil, err
		}
		opts.SetPinnedNotes = true
		opts.PinnedNoteIDs = values
	}

	if raw, present := req.Params["color"]; present {
		color, ok := raw.(string)
		if !ok || !channelColorPattern.MatchString(color) {
			return nil, apierr.NewInvalidParam()
		}
		opts.Color = &color
	}

	if raw, present := req.Params["isArchived"]; present && raw != nil {
		archived, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.IsArchived = &archived
	}

	if raw, present := req.Params["isSensitive"]; present && raw != nil {
		sensitive, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.IsSensitive = &sensitive
	}

	if raw, present := req.Params["allowRenoteToExternal"]; present && raw != nil {
		allow, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.AllowRenoteToExternal = &allow
	}

	if raw, present := req.Params["postingPermission"]; present && raw != nil {
		permission, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch permission {
		case channel.PostingPermissionEveryone, channel.PostingPermissionMembers, channel.PostingPermissionManagers:
			opts.PostingPermission = &permission
		default:
			return nil, apierr.NewInvalidParam()
		}
	}

	// The editor sends the whole list rather than a change of it, so a list
	// that is there replaces the rules of the channel.
	if raw, present := req.Params["rules"]; present {
		values, err := channelTextList(raw)
		if err != nil {
			return nil, err
		}
		opts.SetRules = true
		opts.Rules = values
	}

	if err := service.Update(ctx, found, opts); err != nil {
		if errors.Is(err, channel.ErrInvalidPinnedNotes) {
			return nil, apierr.NewInvalidParam()
		}
		return nil, err
	}

	updated, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}

	return service.Pack(ctx, updated, channel.PackOptions{Me: me})
}

// channelsFollow makes the caller follow a channel.
//
// The rules are the ones of the upstream channels/follow endpoint.
func channelsFollow(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Channels

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelFollow, http.StatusBadRequest)
	}

	if err := service.Follow(ctx, me.ID, channelID); err != nil {
		if errors.Is(err, channel.ErrAlreadyFollowing) {
			return nil, newChannelError(
				"You are already following that channel.",
				"ALREADY_FOLLOWING", errIDAlreadyFollowingChannel, http.StatusBadRequest)
		}
		return nil, err
	}

	return nil, nil
}

// channelsUnfollow makes the caller stop following a channel.
//
// The rules are the ones of the upstream channels/unfollow endpoint.
func channelsUnfollow(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Channels

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelUnfollow, http.StatusBadRequest)
	}

	if err := service.Unfollow(ctx, me.ID, channelID); err != nil {
		return nil, err
	}

	return nil, nil
}

// channelsFavorite marks a channel as a favorite of the caller.
//
// The rules are the ones of the upstream channels/favorite endpoint.
func channelsFavorite(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	service := channelService(req)

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelFavorite, http.StatusBadRequest)
	}

	if err := service.Favorite(ctx, me.ID, channelID); err != nil {
		return nil, err
	}

	return nil, nil
}

// channelsUnfavorite takes a channel out of the favorites of the caller.
//
// The rules are the ones of the upstream channels/unfavorite endpoint.
func channelsUnfavorite(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	service := channelService(req)

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelUnfavorite, http.StatusBadRequest)
	}

	if err := service.Unfavorite(ctx, me.ID, channelID); err != nil {
		return nil, err
	}

	return nil, nil
}

// channelsFollowed lists the channels the caller follows.
//
// The rules are the ones of the upstream channels/followed endpoint.
func channelsFollowed(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := channelPageOptions(req)
	if err != nil {
		return nil, err
	}
	opts.Followed = me.ID

	return packChannels(ctx, req, me, opts)
}

// channelsOwned lists the channels the caller owns.
//
// The rules are the ones of the upstream channels/owned endpoint.
func channelsOwned(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := channelPageOptions(req)
	if err != nil {
		return nil, err
	}
	opts.Owner = me.ID
	opts.OnlyActive = true

	return packChannels(ctx, req, me, opts)
}

// channelsMyFavorites lists the channels the caller marked as favorites.
//
// The rules are the ones of the upstream channels/my-favorites endpoint.
func channelsMyFavorites(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := channelPageOptions(req)
	if err != nil {
		return nil, err
	}
	opts.Favorited = me.ID

	return packChannels(ctx, req, me, opts)
}

// channelsFeatured lists the channels that hold the newest notes.
//
// The rules are the ones of the upstream channels/featured endpoint.
func channelsFeatured(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Channels

	channels, err := service.List(ctx, channel.ListOptions{
		Limit:       10,
		OnlyActive:  true,
		OnlyNoted:   true,
		ByLastNoted: true,
	})
	if err != nil {
		return nil, err
	}

	return packChannelList(ctx, req, channels, me)
}

// channelsSearch looks the channels up.
//
// The rules are the ones of the upstream channels/search endpoint.
func channelsSearch(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	query, ok := req.Params["query"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	opts, err := channelPageOptions(req)
	if err != nil {
		return nil, err
	}
	opts.Query = query
	opts.OnlyActive = true

	if raw, present := req.Params["type"]; present {
		kind, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch kind {
		case "nameAndDescription":
		case "nameOnly":
			opts.NameOnly = true
		default:
			return nil, apierr.NewInvalidParam()
		}
	}

	return packChannels(ctx, req, me, opts)
}

// channelsTimeline lists the notes of a channel.
//
// The rules are the ones of the upstream channels/timeline endpoint.
func channelsTimeline(ctx context.Context, req *api.Request) (any, error) {
	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := channelTimelineOptions(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Channels

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelTimeline, http.StatusBadRequest)
	}

	notes, err := service.Timeline(ctx, found, me, opts)
	if err != nil {
		return nil, err
	}
	countActiveUser(ctx, req, me)

	return packNotes(ctx, req, notes, me)
}

// channelsMuteCreate mutes a channel for the caller.
//
// The rules are the ones of the upstream channels/mute/create endpoint.
func channelsMuteCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	var expiresAt *time.Time
	if raw, present := req.Params["expiresAt"]; present {
		value, ok := raw.(float64)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		moment := time.UnixMilli(int64(value))
		if !moment.After(time.Now()) {
			return nil, newChannelError(
				"Cannot set past date to \"expiresAt\".",
				"EXPIRES_AT_IS_PAST", errIDExpiresAtIsPast, http.StatusBadRequest)
		}
		expiresAt = &moment
	}

	service := req.Deps.Channels

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such Channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelMute, http.StatusBadRequest)
	}

	muted, err := service.IsMuted(ctx, me.ID, channelID)
	if err != nil {
		return nil, err
	}
	if muted {
		return nil, newChannelError(
			"You are already muting that user.",
			"ALREADY_MUTING_CHANNEL", errIDAlreadyMutingChannel, http.StatusBadRequest)
	}

	if err := service.Mute(ctx, me.ID, channelID, expiresAt); err != nil {
		if errors.Is(err, channel.ErrAlreadyMuting) {
			return nil, newChannelError(
				"You are already muting that user.",
				"ALREADY_MUTING_CHANNEL", errIDAlreadyMutingChannel, http.StatusBadRequest)
		}
		return nil, err
	}

	return nil, nil
}

// channelsMuteDelete takes a channel out of the muted channels of the caller.
//
// The rules are the ones of the upstream channels/mute/delete endpoint.
func channelsMuteDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Channels

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such Channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelUnmute, http.StatusBadRequest)
	}

	muted, err := service.IsMuted(ctx, me.ID, channelID)
	if err != nil {
		return nil, err
	}
	if !muted {
		return nil, newChannelError(
			"You are not muting that channel.",
			"NOT_MUTING_CHANNEL", errIDNotMutingChannel, http.StatusBadRequest)
	}

	if err := service.Unmute(ctx, me.ID, channelID); err != nil {
		return nil, err
	}

	return nil, nil
}

// channelsMuteList lists the channels the caller muted.
//
// The rules are the ones of the upstream channels/mute/list endpoint.
func channelsMuteList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := channelPageOptions(req)
	if err != nil {
		return nil, err
	}
	opts.Muted = me.ID

	return packChannels(ctx, req, me, opts)
}

// channelsRead marks a channel as read.
//
// The channel of the port is a community the account returns to, so the
// marker of the moment it was read is written on the instance rather than
// kept by one client: every device of the account sees the same unread
// channels.
func channelsRead(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	service := channelService(req)

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelShow, http.StatusBadRequest)
	}

	if err := service.MarkRead(ctx, me.ID, channelID, time.Now()); err != nil {
		return nil, err
	}

	return nil, nil
}

// channelsMembers lists the members of a channel.
//
// The members are the accounts that joined the channel, in the order they
// joined it. A visitor may read the page of a public channel, the way the
// visitor may read its notes.
func channelsMembers(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}

	service := channelService(req)

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelShow, http.StatusBadRequest)
	}

	opts, err := channelMemberPageOptions(req)
	if err != nil {
		return nil, err
	}

	members, err := service.Members(ctx, channelID, opts)
	if err != nil {
		return nil, err
	}

	// The owner opens the first page whether or not the owner joined the
	// channel: the page names every role of the channel, and the owner is the
	// one role that is not a membership row.
	firstPage := opts.SinceID == nil && opts.UntilID == nil
	ids := make([]string, 0, len(members)+1)
	for _, member := range members {
		ids = append(ids, member.UserID)
	}
	if firstPage && found.UserID != nil && !containsID(ids, *found.UserID) {
		ids = append(ids, *found.UserID)
	}
	accounts, err := req.Deps.Users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*sqlc.User, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}

	visible := make([]*sqlc.User, 0, len(members)+1)
	roles := make([]string, 0, len(members)+1)
	if firstPage && found.UserID != nil {
		if owner, ok := byID[*found.UserID]; ok && !owner.IsSuspended {
			visible = append(visible, owner)
			roles = append(roles, channel.RoleOwner)
		}
	}

	// The members are rendered in the order they joined, and an account that
	// is gone or suspended leaves no empty role behind.
	for _, member := range members {
		if found.UserID != nil && member.UserID == *found.UserID {
			continue
		}
		account, ok := byID[member.UserID]
		if !ok || account.IsSuspended {
			continue
		}
		visible = append(visible, account)
		roles = append(roles, member.Role)
	}

	packed, err := req.Deps.Users.PackMany(ctx, visible, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(packed))
	for i := range packed {
		out = append(out, map[string]any{
			"user": packed[i],
			"role": roles[i],
		})
	}
	return out, nil
}

// channelsMemberUpdate gives a member of a channel another role.
//
// The owner appoints the moderators, so the role of a member is changed by the
// owner. The role of the owner is the channel itself and does not change here.
func channelsMemberUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	role, ok := req.Params["role"].(string)
	if !ok || (role != channel.RoleMember && role != channel.RoleModerator) {
		return nil, apierr.NewInvalidParam()
	}

	service := channelService(req)

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelMember, http.StatusBadRequest)
	}

	if found.UserID == nil || *found.UserID != me.ID {
		moderator, err := req.Deps.Users.IsModerator(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if !moderator {
			return nil, newChannelError(
				"You do not have edit privilege of the channel.",
				"ACCESS_DENIED", errIDAccessDeniedChannel, http.StatusBadRequest)
		}
	}

	if err := service.SetMemberRole(ctx, found, userID, role); err != nil {
		switch {
		case errors.Is(err, channel.ErrNotMember):
			return nil, newChannelError(
				"No such member.", "NO_SUCH_MEMBER", errIDNoSuchChannelMember, http.StatusBadRequest)
		case errors.Is(err, channel.ErrCannotChangeOwner):
			return nil, newChannelError(
				"The owner of the channel is not a member row.",
				"CANNOT_CHANGE_OWNER", errIDCannotChangeOwner, http.StatusBadRequest)
		}
		return nil, err
	}

	return nil, nil
}

// channelsMemberRemove takes an account out of the members of a channel.
//
// The owner and the moderators keep the members, and only the owner may take
// a moderator out. The account that is removed may join again under the
// posting rule of the channel.
func channelsMemberRemove(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	channelID, err := requiredIDParam(req.Params, "channelId")
	if err != nil {
		return nil, err
	}
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	service := channelService(req)

	found, err := service.FindByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelMember, http.StatusBadRequest)
	}

	owner := found.UserID != nil && *found.UserID == me.ID
	if owner && userID == me.ID {
		return nil, newChannelError(
			"The owner of the channel may not be removed.",
			"CANNOT_CHANGE_OWNER", errIDCannotChangeOwner, http.StatusBadRequest)
	}

	role, err := service.MemberRole(ctx, channelID, userID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, newChannelError(
			"No such member.", "NO_SUCH_MEMBER", errIDNoSuchChannelMember, http.StatusBadRequest)
	}

	if !owner {
		moderator, err := req.Deps.Users.IsModerator(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		channelModerator, err := service.IsChannelModerator(ctx, channelID, me.ID)
		if err != nil {
			return nil, err
		}
		if !moderator && !channelModerator {
			return nil, newChannelError(
				"You do not have edit privilege of the channel.",
				"ACCESS_DENIED", errIDAccessDeniedChannel, http.StatusBadRequest)
		}
		// A moderator keeps the moderators, and only the owner takes one out.
		if !moderator && role == channel.RoleModerator {
			return nil, newChannelError(
				"You do not have edit privilege of the channel.",
				"ACCESS_DENIED", errIDAccessDeniedChannel, http.StatusBadRequest)
		}
	}

	if err := service.Unfollow(ctx, userID, channelID); err != nil {
		return nil, err
	}

	return nil, nil
}

// containsID reports whether the identifier is in the list.
func containsID(ids []string, id string) bool {
	for _, item := range ids {
		if item == id {
			return true
		}
	}
	return false
}

// channelsThreadClose opens or closes a channel thread.
//
// The author of the thread, the owner of the channel, a moderator of the
// channel and a moderator of the instance may close it. A closed thread takes
// no new reply, and the replies that are there stay readable.
func channelsThreadClose(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}
	closed, ok := req.Params["closed"].(bool)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	root, err := req.Deps.Notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, newChannelError("No such thread.", "NO_SUCH_THREAD", errIDNoSuchChannelThread, http.StatusBadRequest)
	}
	if root.ChannelID == nil {
		return nil, apierr.NewInvalidParam()
	}

	service := channelService(req)

	found, err := service.FindByID(ctx, *root.ChannelID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newChannelError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannelShow, http.StatusBadRequest)
	}

	if root.UserID != me.ID {
		moderator, err := channelManager(ctx, req, me, found)
		if err != nil {
			return nil, err
		}
		if !moderator {
			return nil, newChannelError(
				"You do not have edit privilege of the channel.",
				"ACCESS_DENIED", errIDAccessDeniedChannel, http.StatusBadRequest)
		}
	}

	wasClosed := root.IsClosed

	if err := service.CloseThread(ctx, root, closed); err != nil {
		if errors.Is(err, channel.ErrInvalidThread) {
			return nil, apierr.NewInvalidParam()
		}
		return nil, err
	}

	// The webhooks of the author of the thread hear of a state that changed.
	if wasClosed != closed {
		root.IsClosed = closed
		notifyThreadChange(ctx, req, me, found, root, "channelThreadStatus", map[string]any{"isClosed": closed})
	}

	return map[string]any{
		"noteId":   root.ID,
		"isClosed": closed,
	}, nil
}

// channelsThreadAnswer names the reply the author of a question chose.
//
// Only the author of the question chooses the answer, and the answer is a
// reply of the same thread. An answer that is left out clears the answer
// rather than keeping a name of a reply that was chosen before.
func channelsThreadAnswer(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	root, err := req.Deps.Notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, newChannelError("No such thread.", "NO_SUCH_THREAD", errIDNoSuchChannelThread, http.StatusBadRequest)
	}
	if root.ChannelID == nil {
		return nil, apierr.NewInvalidParam()
	}
	if root.UserID != me.ID {
		return nil, newChannelError(
			"Only the author of the question chooses the answer.",
			"ACCESS_DENIED", errIDAccessDeniedChannel, http.StatusBadRequest)
	}

	var answer *sqlc.Note
	if raw, present := req.Params["answerId"]; present && raw != nil {
		answerID, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		if answerID != "" {
			answer, err = req.Deps.Notes.FindByID(ctx, answerID)
			if err != nil {
				return nil, err
			}
			if answer == nil {
				return nil, apierr.NewInvalidParam()
			}
		}
	}

	service := channelService(req)

	previousAnswerID := ""
	if root.AcceptedAnswerID != nil {
		previousAnswerID = *root.AcceptedAnswerID
	}

	if err := service.SetAcceptedAnswer(ctx, root, answer); err != nil {
		if errors.Is(err, channel.ErrInvalidThread) || errors.Is(err, channel.ErrInvalidAnswer) {
			return nil, apierr.NewInvalidParam()
		}
		return nil, err
	}

	var accepted any
	nextAnswerID := ""
	if answer != nil {
		accepted = answer.ID
		nextAnswerID = answer.ID
	}

	// The webhooks of the author of the thread hear of an answer that
	// changed. The channel is read after the change, so a failure of the read
	// is a notice in the log rather than an answer to the caller.
	if previousAnswerID != nextAnswerID {
		root.AcceptedAnswerID = nil
		if answer != nil {
			root.AcceptedAnswerID = &answer.ID
		}
		target, err := service.FindByID(ctx, *root.ChannelID)
		if err != nil {
			slog.Default().Warn("the change of a channel thread was not told to the webhooks", "noteId", root.ID, "error", err)
		} else if target != nil {
			notifyThreadChange(ctx, req, me, target, root, "channelThreadAnswer", map[string]any{"answerId": accepted})
		}
	}

	return map[string]any{
		"noteId":           root.ID,
		"acceptedAnswerId": accepted,
	}, nil
}

// channelManager reports whether the account runs the channel: the owner, a
// moderator of the channel or a moderator of the instance.
func channelManager(ctx context.Context, req *api.Request, me *sqlc.User, c *sqlc.Channel) (bool, error) {
	if c.UserID != nil && *c.UserID == me.ID {
		return true, nil
	}
	moderator, err := req.Deps.Users.IsModerator(ctx, me.ID)
	if err != nil {
		return false, err
	}
	if moderator {
		return true, nil
	}
	return req.Deps.Channels.IsChannelModerator(ctx, c.ID, me.ID)
}

// channelMemberPageOptions reads the pagination of the member list.
func channelMemberPageOptions(req *api.Request) (channel.MemberListOptions, error) {
	opts := channel.MemberListOptions{Limit: 30}

	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return opts, apierr.NewInvalidParam()
		}
		opts.Limit = int(value)
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return opts, err
	}
	opts.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return opts, err
	}
	opts.UntilID = untilID

	return opts, nil
}

// channelService returns the channel domain.
func channelService(req *api.Request) *channel.Service {
	return req.Deps.Channels
}

// notifyThreadChange tells the webhooks of the author of a channel thread of
// a change of the state of the thread.
//
// The change is written already, so a failure of the notification is a notice
// in the log rather than an answer to the caller.
func notifyThreadChange(ctx context.Context, req *api.Request, me *sqlc.User, c *sqlc.Channel, root *sqlc.Note, eventType string, extra map[string]any) {
	if req.Deps.Webhooks == nil {
		return
	}
	packedChannel, err := req.Deps.Channels.Pack(ctx, c, channel.PackOptions{})
	if err != nil {
		slog.Default().Warn("the change of a channel thread was not told to the webhooks", "noteId", root.ID, "error", err)
		return
	}
	packedNote, err := req.Deps.Notes.Pack(ctx, root, me, note.PackOptions{Detail: true})
	if err != nil {
		slog.Default().Warn("the change of a channel thread was not told to the webhooks", "noteId", root.ID, "error", err)
		return
	}
	packedOperator, err := req.Deps.Users.Pack(ctx, me, user.PackOptions{Schema: user.SchemaLite})
	if err != nil {
		slog.Default().Warn("the change of a channel thread was not told to the webhooks", "noteId", root.ID, "error", err)
		return
	}

	content := map[string]any{
		"channel":  packedChannel,
		"note":     packedNote,
		"operator": packedOperator,
	}
	for key, value := range extra {
		content[key] = value
	}

	if err := req.Deps.Webhooks.Notify(ctx, root.UserID, eventType, content); err != nil {
		slog.Default().Warn("the change of a channel thread was not told to the webhooks", "noteId", root.ID, "event", eventType, "error", err)
	}
}

// channelBanner returns the file that is the banner of a channel.
//
// The rules are the ones of the upstream channels/create endpoint: the banner
// has to be a file of the account that owns the channel.
func channelBanner(ctx context.Context, req *api.Request, me *sqlc.User, id string) (*sqlc.DriveFile, error) {
	service := channelService(req)

	file, err := service.Banner(ctx, id)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, nil
	}
	if file.UserID == nil || *file.UserID != me.ID {
		return nil, nil
	}
	return file, nil
}

// channelPageOptions reads the parameters of the lists of the channels.
//
// The rules are the ones of the upstream channels endpoints, which validate
// the parameters with a JSON schema.
func channelPageOptions(req *api.Request) (channel.ListOptions, error) {
	opts := channel.ListOptions{Limit: 5}

	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return opts, apierr.NewInvalidParam()
		}
		opts.Limit = int(value)
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return opts, err
	}
	opts.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return opts, err
	}
	opts.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return opts, err
	}
	opts.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return opts, err
	}
	opts.UntilDate = untilDate

	return opts, nil
}

// channelTimelineOptions reads the parameters of the timeline of a channel.
func channelTimelineOptions(req *api.Request) (channel.TimelineOptions, error) {
	opts := channel.TimelineOptions{Limit: 10}

	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return opts, apierr.NewInvalidParam()
		}
		opts.Limit = int(value)
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return opts, err
	}
	opts.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return opts, err
	}
	opts.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return opts, err
	}
	opts.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return opts, err
	}
	opts.UntilDate = untilDate

	if raw, present := req.Params["hashtag"]; present && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		// A hashtag is stored the way a note stores it: the caller may write
		// the mark of the hashtag and the width of the characters it uses.
		tag := mfm.NormalizeTag(strings.TrimPrefix(value, "#"))
		if tag == "" || len([]rune(tag)) > 128 {
			return opts, apierr.NewInvalidParam()
		}
		opts.Hashtag = &tag
	}

	withFiles, err := boolParam(req.Params, "withFiles")
	if err != nil {
		return opts, err
	}
	opts.WithFiles = withFiles != nil && *withFiles

	return opts, nil
}

// packChannels renders the channels of a list in the packed form that the API
// returns.
func packChannels(ctx context.Context, req *api.Request, me *sqlc.User, opts channel.ListOptions) (any, error) {
	service := channelService(req)

	channels, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}
	return packChannelList(ctx, req, channels, me)
}

// packChannelList renders the channels of a list in the packed form that the
// API returns.
func packChannelList(ctx context.Context, req *api.Request, channels []*sqlc.Channel, me *sqlc.User) (any, error) {
	service := channelService(req)

	packed, err := service.PackMany(ctx, channels, channel.PackOptions{Me: me})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, c := range packed {
		out = append(out, c)
	}
	return out, nil
}

// channelIDList reads a list of identifiers.
func channelIDList(raw any) ([]string, error) {
	switch value := raw.(type) {
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			id, ok := item.(string)
			if !ok || !idPattern.MatchString(id) {
				return nil, apierr.NewInvalidParam()
			}
			out = append(out, id)
		}
		return out, nil
	case []string:
		out := make([]string, 0, len(value))
		for _, id := range value {
			if !idPattern.MatchString(id) {
				return nil, apierr.NewInvalidParam()
			}
			out = append(out, id)
		}
		return out, nil
	default:
		return nil, apierr.NewInvalidParam()
	}
}

// channelTextList reads a list of short texts.
//
// The rules of a channel are words an owner writes, not documents and not
// references to another row: an empty list is a list, and a text is held to
// the width of the columns that hold it.
func channelTextList(raw any) ([]string, error) {
	values, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(values))
	for _, item := range values {
		value, ok := item.(string)
		if !ok || value == "" || utf16Length(value) > 64 {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, value)
	}
	return out, nil
}

// newChannelError renders an error of the channel endpoints.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newChannelError(message, code, id string, status int) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: status,
	}
}
