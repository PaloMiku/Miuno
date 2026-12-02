/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/announcement"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the announcements of the
// administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminInvalidAutoArchiveAtCreate = "2a892bd5-487d-46a2-a5fe-3d85ad51defe"
	errIDAdminNoSuchAnnouncementUpdate   = "d3aae5a7-6372-4cb4-b61c-f511ffc2d7cc"
	errIDAdminInvalidAutoArchiveAtUpdate = "01b83d7b-2fd5-4d7c-86c4-d03144d16355"
	errIDAdminNoSuchAnnouncementDelete   = "ecad8040-a276-4e85-bda9-015a708d291e"
)

// adminAnnouncementsCreate makes an announcement.
//
// The rules are the ones of the upstream admin/announcements/create endpoint: a
// moderator may make an announcement of the instance or of an account, and an
// announcement that is archived at a moment that has passed is refused.
func adminAnnouncementsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readAnnouncementCreateParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Announcements

	created, err := service.Create(ctx, opts)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := logAnnouncementAction(ctx, req, me, "create", created, nil, nil); err != nil {
		return nil, err
	}

	return service.Pack(ctx, created, announcement.PackOptions{})
}

// adminAnnouncementsList lists the announcements of the instance.
//
// The rules are the ones of the upstream admin/announcements/list endpoint:
// the list holds the announcements of the instance, unless the caller names an
// account, and it holds the ones that are shown unless the caller asks for
// others.
func adminAnnouncementsList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	opts, err := readAnnouncementListParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Announcements

	announcements, err := service.AdminList(ctx, opts)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(announcements))
	for _, a := range announcements {
		ids = append(ids, a.ID)
	}

	reads, err := service.ReadsOf(ctx, ids)
	if err != nil {
		return nil, err
	}

	now := time.Now()

	out := []any{}
	for _, a := range announcements {
		created, err := mid.ParseAID(a.ID)
		if err != nil {
			return nil, fmt.Errorf("endpoints: read the creation time of the announcement: %w", err)
		}

		// The upstream backend shows an announcement that is not shown and
		// whose moment of the archive has passed as one that is not shown.
		active := a.IsActive && (!sqlc.HasMoment(a.AutoArchiveAt) || sqlc.Moment(a.AutoArchiveAt).After(now))

		out = append(out, map[string]any{
			"id":                     a.ID,
			"createdAt":              created,
			"updatedAt":              nullableISOOf(a.UpdatedAt),
			"title":                  a.Title,
			"text":                   a.Text,
			"imageUrl":               nullableTextOf(a.ImageURL),
			"icon":                   a.Icon,
			"display":                a.Display,
			"isActive":               active,
			"autoArchiveAt":          nullableISOOf(a.AutoArchiveAt),
			"forExistingUsers":       a.ForExistingUsers,
			"silence":                a.Silence,
			"needConfirmationToRead": a.NeedConfirmationToRead,
			"userId":                 nullableTextOf(a.UserID),
			"reads":                  reads[a.ID],
		})
	}
	return out, nil
}

// adminAnnouncementsUpdate changes an announcement.
//
// The rules are the ones of the upstream admin/announcements/update endpoint:
// only the properties that the caller names change, and the picture of the
// announcement is always written.
func adminAnnouncementsUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	announcementID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	sets, err := readAnnouncementUpdateParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Announcements

	before, err := service.FindByID(ctx, announcementID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, newAdminError("No such announcement.", "NO_SUCH_ANNOUNCEMENT", errIDAdminNoSuchAnnouncementUpdate)
	}

	after, err := service.Update(ctx, announcementID, sets)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := logAnnouncementAction(ctx, req, me, "update", after, before, nil); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminAnnouncementsDelete takes an announcement away.
//
// The rules are the ones of the upstream admin/announcements/delete endpoint.
func adminAnnouncementsDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	announcementID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Announcements

	before, err := service.FindByID(ctx, announcementID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, newAdminError("No such announcement.", "NO_SUCH_ANNOUNCEMENT", errIDAdminNoSuchAnnouncementDelete)
	}

	if err := service.Delete(ctx, announcementID); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := logAnnouncementAction(ctx, req, me, "delete", before, nil, nil); err != nil {
		return nil, err
	}

	return nil, nil
}

// logAnnouncementAction records an action of the moderators about an
// announcement in the log of the moderators.
//
// The rules are the ones of the upstream AnnouncementService: an announcement
// of an account is logged apart from an announcement of the instance, and the
// account it belongs to is named in the log.
func logAnnouncementAction(ctx context.Context, req *api.Request, me *sqlc.User, action string, a *sqlc.Announcement, before *sqlc.Announcement, extra map[string]any) error {
	kind := "Global"
	if a.UserID != nil {
		kind = "User"
	}

	info := map[string]any{
		"announcementId": a.ID,
	}
	for key, value := range extra {
		info[key] = value
	}

	switch action {
	case "update":
		info["before"] = announcementEntity(before)
		info["after"] = announcementEntity(a)
	case "delete":
		info["announcement"] = announcementEntity(a)
	default:
		info["announcement"] = announcementEntity(a)
	}

	if a.UserID != nil {
		info["userId"] = *a.UserID

		account, err := req.Deps.Users.FindByID(ctx, *a.UserID)
		if err != nil {
			return err
		}
		if account != nil {
			info["userUsername"] = account.Username
		}
	}

	return moderationlog.New(req.Deps.Queries).Log(ctx, me.ID,
		action+kind+"Announcement", info)
}

// announcementEntity renders an announcement in the shape of the upstream
// entity, the way the log of the moderators holds it.
func announcementEntity(a *sqlc.Announcement) map[string]any {
	if a == nil {
		return nil
	}
	return map[string]any{
		"id":                     a.ID,
		"updatedAt":              nullableISOOf(a.UpdatedAt),
		"text":                   a.Text,
		"title":                  a.Title,
		"imageUrl":               nullableTextOf(a.ImageURL),
		"icon":                   a.Icon,
		"display":                a.Display,
		"needConfirmationToRead": a.NeedConfirmationToRead,
		"isActive":               a.IsActive,
		"autoArchiveAt":          nullableISOOf(a.AutoArchiveAt),
		"forExistingUsers":       a.ForExistingUsers,
		"silence":                a.Silence,
		"userId":                 nullableTextOf(a.UserID),
	}
}

// readAnnouncementCreateParams reads the parameters of an announcement to make.
//
// The rules are the ones of the upstream param definition of the
// admin/announcements/create endpoint.
func readAnnouncementCreateParams(req *api.Request) (announcement.CreateOptions, error) {
	var out announcement.CreateOptions

	title, err := requiredStringParam(req.Params, "title")
	if err != nil {
		return out, err
	}
	if title == "" {
		return out, apierr.NewInvalidParam()
	}
	out.Title = title

	text, err := requiredStringParam(req.Params, "text")
	if err != nil {
		return out, err
	}
	if text == "" {
		return out, apierr.NewInvalidParam()
	}
	out.Text = text

	// The upstream endpoint asks for the picture of the announcement, but it
	// lets the caller leave it out of the value.
	raw, present := req.Params["imageUrl"]
	if !present {
		return out, apierr.NewInvalidParam()
	}
	if raw != nil {
		imageURL, ok := raw.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.ImageURL = &imageURL
	}

	icon, err := enumParam(req.Params, "icon", "info", "info", "warning", "error", "success")
	if err != nil {
		return out, err
	}
	out.Icon = icon

	display, err := enumParam(req.Params, "display", "normal", "normal", "banner", "dialog")
	if err != nil {
		return out, err
	}
	out.Display = display

	for _, field := range []struct {
		name string
		to   *bool
	}{
		{"forExistingUsers", &out.ForExistingUsers},
		{"silence", &out.Silence},
		{"needConfirmationToRead", &out.NeedConfirmationToRead},
	} {
		flag, err := boolParam(req.Params, field.name)
		if err != nil {
			return out, err
		}
		if flag != nil {
			*field.to = *flag
		}
	}

	userID, err := nullableIDParam(req.Params, "userId")
	if err != nil {
		return out, err
	}
	out.UserID = userID

	autoArchiveAt, err := optionalNumberParam(req.Params, "autoArchiveAt")
	if err != nil {
		return out, err
	}
	// The moment of the archive is nullable in the upstream schema, and the
	// form of the administration sends null for an announcement that never
	// archives: null is no moment rather than a bad one.
	if autoArchiveAt.Set && !autoArchiveAt.Null {
		moment, err := momentOfMilliseconds(autoArchiveAt.Value.(int))
		if err != nil {
			return out, err
		}
		// The upstream backend refuses a moment of the archive that has passed.
		if !moment.After(time.Now()) {
			return out, newAdminError("Invalid auto archive date.", "INVALID_AUTO_ARCHIVE_AT", errIDAdminInvalidAutoArchiveAtCreate)
		}
		out.AutoArchiveAt = &moment
	}

	return out, nil
}

// readAnnouncementUpdateParams reads the parameters of a change of an
// announcement.
//
// The rules are the ones of the upstream param definition of the
// admin/announcements/update endpoint: a parameter that was not sent leaves the
// value alone, a parameter that was sent as null clears the value, and a
// parameter that was sent with a value changes it. The picture of the
// announcement is always written.
func readAnnouncementUpdateParams(req *api.Request) (map[string]any, error) {
	out := map[string]any{}

	for _, name := range []string{"title", "text"} {
		value, err := optionalTextParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if !value.Set {
			continue
		}
		if value.Null {
			return nil, apierr.NewInvalidParam()
		}
		text, _ := value.Value.(string)
		if text == "" {
			return nil, apierr.NewInvalidParam()
		}
		out[name] = text
	}

	// The upstream backend always writes the picture of the announcement: an
	// empty picture is no picture.
	imageURL, err := optionalTextParam(req.Params, "imageUrl")
	if err != nil {
		return nil, err
	}
	if imageURL.Set && !imageURL.Null {
		text, _ := imageURL.Value.(string)
		if text == "" {
			out["imageUrl"] = nil
		} else {
			out["imageUrl"] = text
		}
	} else {
		out["imageUrl"] = nil
	}

	for _, name := range []string{"icon", "display"} {
		value, err := optionalTextParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if !value.Set || value.Null {
			continue
		}
		text, _ := value.Value.(string)
		switch name {
		case "icon":
			if text != "info" && text != "warning" && text != "error" && text != "success" {
				return nil, apierr.NewInvalidParam()
			}
		case "display":
			if text != "normal" && text != "banner" && text != "dialog" {
				return nil, apierr.NewInvalidParam()
			}
		}
		out[name] = text
	}

	for _, name := range []string{
		"forExistingUsers",
		"silence",
		"needConfirmationToRead",
		"isActive",
	} {
		flag, err := optionalFlagParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if flag.Set {
			out[name] = flag.Value
		}
	}

	autoArchiveAt, err := optionalNumberParam(req.Params, "autoArchiveAt")
	if err != nil {
		return nil, err
	}
	if autoArchiveAt.Set {
		if autoArchiveAt.Null {
			out["autoArchiveAt"] = pgtype.Timestamptz{}
		} else {
			value, _ := autoArchiveAt.Value.(int)
			if value < 0 {
				return nil, newAdminError("Invalid auto archive date.", "INVALID_AUTO_ARCHIVE_AT", errIDAdminInvalidAutoArchiveAtUpdate)
			}
			moment, err := momentOfMilliseconds(value)
			if err != nil {
				return nil, newAdminError("Invalid auto archive date.", "INVALID_AUTO_ARCHIVE_AT", errIDAdminInvalidAutoArchiveAtUpdate)
			}
			out["autoArchiveAt"] = sqlc.At(moment)
		}
	}

	return out, nil
}

// readAnnouncementListParams reads the parameters of a list of the
// announcements of the administration.
//
// The rules are the ones of the upstream param definition of the
// admin/announcements/list endpoint.
func readAnnouncementListParams(req *api.Request) (announcement.AdminListOptions, error) {
	out := announcement.AdminListOptions{Status: "active", Limit: 10}

	userID, err := nullableIDParam(req.Params, "userId")
	if err != nil {
		return out, err
	}
	out.UserID = userID

	status, err := enumParam(req.Params, "status", "active", "all", "active", "archived")
	if err != nil {
		return out, err
	}
	out.Status = status

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.UntilDate = untilDate

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.Limit = int(limit)
	}

	return out, nil
}

// nullableIDParam reads an identifier parameter that the endpoint needs but
// that the caller may leave out.
//
// The rules are the ones of the upstream param definitions: a parameter that
// was not sent, and a parameter that was sent as null, are read as no
// identifier at all.
func nullableIDParam(params api.Params, name string) (*string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok || !idPattern.MatchString(value) {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// enumParam reads a parameter that holds one of a few values.
//
// The rules are the ones of the upstream param definitions: a parameter that
// was not sent takes the value the upstream backend gives it, and a parameter
// that holds another value is refused.
func enumParam(params api.Params, name, fallback string, allowed ...string) (string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return fallback, nil
	}

	value, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}

	for _, candidate := range allowed {
		if value == candidate {
			return value, nil
		}
	}

	return "", apierr.NewInvalidParam()
}

// momentOfMilliseconds reads a moment out of a number of milliseconds since
// the epoch.
//
// It refuses a number that is out of the range of a moment, the way the
// upstream backend refuses a moment that is not a date.
func momentOfMilliseconds(value int) (time.Time, error) {
	const maxMilliseconds = 8640000000000000
	if value > maxMilliseconds || value < -maxMilliseconds {
		return time.Time{}, apierr.NewInvalidParam()
	}
	return time.UnixMilli(int64(value)).UTC(), nil
}

// nullableISOOf renders a moment that may be missing.
func nullableISOOf(t pgtype.Timestamptz) any {
	if !t.Valid {
		return nil
	}
	return isoTime(t.Time)
}

// nullableTextOf renders a string that may be missing.
func nullableTextOf(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
