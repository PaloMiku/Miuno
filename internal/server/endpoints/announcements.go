/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/announcement"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the announcement endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchAnnouncement = "b57b5e1d-4f49-404a-9edb-46b00268f121"
)

// announcementsList returns the announcements of the instance.
//
// The rules are the ones of the upstream announcements endpoint: the list holds
// the announcements of the instance and the ones of the caller, and only the
// ones that are shown.
func announcementsList(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := readAnnouncementPageParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Announcements

	announcements, err := service.List(ctx, announcement.ListOptions{
		UserID:    userIDOf(me),
		IsActive:  page.isActive,
		SinceID:   page.sinceID,
		UntilID:   page.untilID,
		SinceDate: page.sinceDate,
		UntilDate: page.untilDate,
		Limit:     page.limit,
	})
	if err != nil {
		return nil, err
	}

	out := []any{}
	for i := range announcements {
		packed, err := service.Pack(ctx, &announcements[i], announcement.PackOptions{Me: me})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// announcementsShow shows an announcement.
//
// The rules are the ones of the upstream announcements/show endpoint: an
// announcement of an account is only shown to that account.
func announcementsShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	announcementID, err := requiredIDParam(req.Params, "announcementId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Announcements

	target, err := service.FindByID(ctx, announcementID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAnnouncementError("No such announcement.", "NO_SUCH_ANNOUNCEMENT", errIDNoSuchAnnouncement)
	}
	if target.UserID != nil && (me == nil || *target.UserID != me.ID) {
		return nil, newAnnouncementError("No such announcement.", "NO_SUCH_ANNOUNCEMENT", errIDNoSuchAnnouncement)
	}

	return service.Pack(ctx, target, announcement.PackOptions{Me: me})
}

// iReadAnnouncement marks an announcement as read.
//
// The rules are the ones of the upstream i/read-announcement endpoint: a
// read that cannot be written is ignored.
func iReadAnnouncement(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	announcementID, err := requiredIDParam(req.Params, "announcementId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Announcements

	if err := service.Read(ctx, me, announcementID); err != nil {
		return nil, err
	}

	return nil, nil
}

// announcementPageParams holds the pagination of the lists of the announcement
// domain.
type announcementPageParams struct {
	// isActive tells whether the list holds the announcements that are shown.
	isActive bool
	// sinceID is the identifier of the newest announcement of the list.
	sinceID *string
	// untilID is the identifier of the oldest announcement of the list.
	untilID *string
	// sinceDate is the moment of the newest announcement of the list.
	sinceDate *time.Time
	// untilDate is the moment of the oldest announcement of the list.
	untilDate *time.Time
	// limit is the number of announcements the list holds.
	limit int
}

// readAnnouncementPageParams reads the pagination of a list of the
// announcement domain.
//
// The rules are the ones of the upstream param definitions.
func readAnnouncementPageParams(req *api.Request) (announcementPageParams, error) {
	out := announcementPageParams{isActive: true, limit: 10}

	isActive, err := boolParam(req.Params, "isActive")
	if err != nil {
		return out, err
	}
	if isActive != nil {
		out.isActive = *isActive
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
	out.sinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.untilDate = untilDate

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.limit = int(limit)
	}

	return out, nil
}

// newAnnouncementError renders an error of the announcement endpoints.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newAnnouncementError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// userIDOf returns the identifier of an account, or nil when nobody signed in.
func userIDOf(me *sqlc.User) *string {
	if me == nil {
		return nil
	}
	return &me.ID
}
