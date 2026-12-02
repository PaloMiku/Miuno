/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// notificationListOptions describes a request for a list of notifications.
//
// The rules are the ones of the upstream i/notifications endpoint.
type notificationListOptions struct {
	// sinceID is the identifier of the newest notification of the list.
	sinceID *string
	// untilID is the identifier of the oldest notification of the list.
	untilID *string
	// limit is the number of notifications the list holds.
	limit int
	// markAsRead marks the notifications of the caller as read.
	markAsRead bool
	// includeTypes keeps only the notifications of those kinds.
	includeTypes []string
	// excludeTypes throws the notifications of those kinds away.
	excludeTypes []string
}

// readNotificationList reads the parameters of a list of notifications.
//
// The rules are the ones of the upstream i/notifications endpoint. The limit
// is between one and a hundred notifications, and the kinds of the
// notifications are the ones the upstream backend knows, plus the ones it no
// longer makes.
func readNotificationList(req *api.Request) (notificationListOptions, error) {
	out := notificationListOptions{
		limit:      10,
		markAsRead: true,
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.sinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.untilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	if sinceDate != nil {
		id := mid.AID(*sinceDate)
		out.sinceID = &id
	}

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	if untilDate != nil {
		id := mid.AID(*untilDate)
		out.untilID = &id
	}

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.limit = int(limit)
	}

	if raw, present := req.Params["markAsRead"]; present {
		markAsRead, ok := raw.(bool)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.markAsRead = markAsRead
	}

	includeTypes, err := notificationTypesParam(req.Params, "includeTypes")
	if err != nil {
		return out, err
	}
	out.includeTypes = includeTypes

	excludeTypes, err := notificationTypesParam(req.Params, "excludeTypes")
	if err != nil {
		return out, err
	}
	out.excludeTypes = excludeTypes

	return out, nil
}

// notificationTypesParam reads a list of the kinds of the notifications.
//
// The rules are the ones of the upstream i/notifications endpoint. The kinds
// that the upstream backend no longer makes are accepted as well, so that the
// clients of the older versions keep working.
func notificationTypesParam(params api.Params, name string) ([]string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}

	list, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(list))
	for _, item := range list {
		value, ok := item.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		if !notificationTypeKnown(value) {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, value)
	}

	return out, nil
}

// notificationTypeKnown reports whether the kind is one that the upstream
// backend knows.
func notificationTypeKnown(value string) bool {
	for _, kind := range notification.Types {
		if kind == value {
			return true
		}
	}
	for _, kind := range notification.ObsoleteTypes {
		if kind == value {
			return true
		}
	}
	return false
}

// notificationService returns the notification service of the instance.
func notificationService(req *api.Request) *notification.Service {
	return req.Deps.Notifications
}

// iNotifications answers with the notifications of the caller.
//
// The rules are the ones of the upstream i/notifications endpoint.
func iNotifications(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readNotificationList(req)
	if err != nil {
		return nil, err
	}

	// The kinds that the caller does not want are thrown away.
	includeTypes := withoutObsoleteTypes(opts.includeTypes)
	excludeTypes := withoutObsoleteTypes(opts.excludeTypes)

	// The list is empty when the caller wants no notification at all.
	if opts.includeTypes != nil && len(opts.includeTypes) == 0 {
		return []any{}, nil
	}
	if everyTypeExcluded(excludeTypes) {
		return []any{}, nil
	}

	service := notificationService(req)

	notifications, err := service.GetNotifications(ctx, me.ID, notification.ListOptions{
		SinceID:      opts.sinceID,
		UntilID:      opts.untilID,
		Limit:        opts.limit,
		IncludeTypes: includeTypes,
		ExcludeTypes: excludeTypes,
	})
	if err != nil {
		return nil, err
	}

	// The notifications are marked as read.
	if opts.markAsRead {
		if err := service.ReadAll(ctx, me.ID, false); err != nil {
			return nil, err
		}
	}

	packed, err := service.PackMany(ctx, notifications, me)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// iNotificationsGrouped answers with the notifications of the caller, with the
// reactions and the renotes of the same note gathered.
//
// The rules are the ones of the upstream i/notifications-grouped endpoint.
func iNotificationsGrouped(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readNotificationList(req)
	if err != nil {
		return nil, err
	}

	includeTypes := withoutObsoleteTypes(opts.includeTypes)
	excludeTypes := withoutObsoleteTypes(opts.excludeTypes)

	if opts.includeTypes != nil && len(opts.includeTypes) == 0 {
		return []any{}, nil
	}
	if everyTypeExcluded(excludeTypes) {
		return []any{}, nil
	}

	service := notificationService(req)

	notifications, err := service.GetNotifications(ctx, me.ID, notification.ListOptions{
		SinceID:      opts.sinceID,
		UntilID:      opts.untilID,
		Limit:        opts.limit,
		IncludeTypes: includeTypes,
		ExcludeTypes: excludeTypes,
	})
	if err != nil {
		return nil, err
	}

	if len(notifications) == 0 {
		return []any{}, nil
	}

	// The notifications are marked as read.
	if opts.markAsRead {
		if err := service.ReadAll(ctx, me.ID, false); err != nil {
			return nil, err
		}
	}

	grouped := groupNotifications(notifications)
	if len(grouped) > opts.limit {
		grouped = grouped[:opts.limit]
	}

	packed, err := service.PackMany(ctx, grouped, me)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// groupNotifications gathers the reactions and the renotes of the same note.
//
// The rules are the ones of the upstream i/notifications-grouped endpoint. The
// reactions of a note and the renotes of a note are told apart by the note
// they are about.
func groupNotifications(notifications []sqlc.Notification) []sqlc.Notification {
	if len(notifications) == 0 {
		return nil
	}

	out := []sqlc.Notification{notifications[0]}

	for i := 1; i < len(notifications); i++ {
		current := notifications[i]
		previous := notifications[i-1]
		last := &out[len(out)-1]

		if previous.Type == "reaction" && current.Type == "reaction" && previous.NoteID == current.NoteID {
			if last.Type != "reaction:grouped" {
				out[len(out)-1] = sqlc.Notification{
					Type:      "reaction:grouped",
					ID:        "",
					CreatedAt: previous.CreatedAt,
					NoteID:    previous.NoteID,
					Reactions: []sqlc.NotificationReaction{{
						UserID:   previous.NotifierID,
						Reaction: previous.Reaction,
					}},
				}
				last = &out[len(out)-1]
			}
			last.Reactions = append(last.Reactions, sqlc.NotificationReaction{
				UserID:   current.NotifierID,
				Reaction: current.Reaction,
			})
			last.ID = current.ID
			continue
		}

		if previous.Type == "renote" && current.Type == "renote" && previous.TargetNoteID == current.TargetNoteID {
			if last.Type != "renote:grouped" {
				out[len(out)-1] = sqlc.Notification{
					Type:      "renote:grouped",
					ID:        "",
					CreatedAt: current.CreatedAt,
					NoteID:    previous.NoteID,
					UserIDs:   []string{previous.NotifierID},
				}
				last = &out[len(out)-1]
			}
			last.UserIDs = append(last.UserIDs, current.NotifierID)
			last.ID = current.ID
			continue
		}

		out = append(out, current)
	}

	return out
}

// withoutObsoleteTypes throws the kinds the upstream backend no longer makes
// away.
//
// The rules are the ones of the upstream i/notifications endpoint.
func withoutObsoleteTypes(types []string) []string {
	if types == nil {
		return nil
	}

	out := make([]string, 0, len(types))
	for _, kind := range types {
		if notificationTypeObsolete(kind) {
			continue
		}
		out = append(out, kind)
	}
	return out
}

// notificationTypeObsolete reports whether the kind is one that the upstream
// backend no longer makes.
func notificationTypeObsolete(value string) bool {
	for _, kind := range notification.ObsoleteTypes {
		if kind == value {
			return true
		}
	}
	return false
}

// everyTypeExcluded reports whether the list throws every kind away.
//
// The rules are the ones of the upstream i/notifications endpoint.
func everyTypeExcluded(excludeTypes []string) bool {
	if len(excludeTypes) == 0 {
		return false
	}
	for _, kind := range notification.Types {
		found := false
		for _, excluded := range excludeTypes {
			if excluded == kind {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// notificationsCreate makes a notification for the caller.
//
// The rules are the ones of the upstream notifications/create endpoint.
func notificationsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	body, ok := req.Params.String("body")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	header, err := optionalString(req.Params, "header")
	if err != nil {
		return nil, err
	}
	icon, err := optionalString(req.Params, "icon")
	if err != nil {
		return nil, err
	}

	// The header and the icon of the notification are the ones of the
	// application, unless the caller gives its own.
	if header == nil && req.User != nil {
		header = req.User.AccessTokenName
	}
	if icon == nil && req.User != nil {
		icon = req.User.AccessTokenIconURL
	}

	if err := notificationService(req).Create(ctx, me.ID, sqlc.Notification{
		Type:         "app",
		CustomBody:   body,
		CustomHeader: header,
		CustomIcon:   icon,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// notificationsFlush throws the notifications of the caller away.
//
// The rules are the ones of the upstream notifications/flush endpoint.
func notificationsFlush(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := notificationService(req).FlushAll(ctx, me.ID); err != nil {
		return nil, err
	}

	return nil, nil
}

// notificationsMarkAllAsRead marks the notifications of the caller as read.
//
// The rules are the ones of the upstream notifications/mark-all-as-read
// endpoint.
func notificationsMarkAllAsRead(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := notificationService(req).ReadAll(ctx, me.ID, true); err != nil {
		return nil, err
	}

	return nil, nil
}

// notificationsTest makes a test notification for the caller.
//
// The rules are the ones of the upstream notifications/test-notification
// endpoint.
func notificationsTest(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := notificationService(req).Create(ctx, me.ID, sqlc.Notification{
		Type: "test",
	}); err != nil {
		return nil, err
	}

	return nil, nil
}
