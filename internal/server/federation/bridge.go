/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The bridge between the rows of the database and the shapes that the
// renderer of the federation takes.
//
// The upstream backend hands the models of its database to the renderer of the
// federation, and the port hands it the shapes of the file `models.go` of the
// package of the federation, because the renderer of the port does not read
// the database itself.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts

// localUserOf builds the shape of an account of the instance out of its row.
//
// It returns nil when the account is not an account of the instance.
//
// The upstream backend reads the profile of the account and the key of it, and
// it renders the document of the account out of them.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (s *Service) localUserOf(ctx context.Context, u *sqlc.User) (*activitypub.LocalUser, error) {
	if u == nil || !u.IsLocal() {
		return nil, nil
	}

	profile, err := s.profileOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	key, err := s.publicKeyOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	out := &activitypub.LocalUser{
		ID:                           u.ID,
		Username:                     u.Username,
		Name:                         u.Name,
		RequireSigninToViewContents:  u.RequireSigninToViewContents,
		MakeNotesFollowersOnlyBefore: int64Ptr(u.MakeNotesFollowersOnlyBefore),
		MakeNotesHiddenBefore:        int64Ptr(u.MakeNotesHiddenBefore),
		IsLocked:                     u.IsLocked,
		IsExplorable:                 u.IsExplorable,
		IsBot:                        u.IsBot,
		IsCat:                        u.IsCat,
		PublicKeyPEM:                 key,
		Tags:                         u.Tags,
		MovedToURI:                   u.MovedToURI,
	}

	if profile != nil {
		out.Description = profile.Description
		out.FollowedMessage = profile.FollowedMessage
		out.Birthday = profile.Birthday
		out.Location = profile.Location
		out.Fields = fieldsOf(profile)
		out.AlsoKnownAs = alsoKnownAsOf(u)
	}

	avatar, err := s.fileOf(ctx, u.AvatarID)
	if err != nil {
		return nil, err
	}
	if avatar != nil {
		out.Avatar = driveFileOf(avatar)
	}

	banner, err := s.fileOf(ctx, u.BannerID)
	if err != nil {
		return nil, err
	}
	if banner != nil {
		out.Banner = driveFileOf(banner)
	}

	emojis, err := emojisOf(ctx, s.queries(), u.Emojis)
	if err != nil {
		return nil, err
	}
	out.Emojis = emojis

	return out, nil
}

// profileOf returns the profile of the account.
//
// It returns nil when the account holds no profile.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (s *Service) profileOf(ctx context.Context, userID string) (*sqlc.UserProfile, error) {
	profile, err := s.queries().UserProfileOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: read the profile of the account: %w", err)
	}
	return &profile, nil
}

// fileOf returns the file with the given identifier.
//
// It returns nil when the file does not exist.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (s *Service) fileOf(ctx context.Context, id *string) (*sqlc.DriveFile, error) {
	if id == nil || *id == "" {
		return nil, nil
	}

	file, err := s.queries().DriveFileOfID(ctx, *id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: read the file: %w", err)
	}
	return &file, nil
}

// filesOf returns the files with the given identifiers.
//
// The upstream backend reads the files of a note with the query that names
// their identifiers, and it keeps the order of the identifiers.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func filesOf(ctx context.Context, q *sqlc.Queries, ids []string) ([]activitypub.DriveFile, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := q.DriveFilesOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("federation: read the files: %w", err)
	}

	found := map[string]*sqlc.DriveFile{}
	for i := range rows {
		found[rows[i].ID] = &rows[i]
	}

	out := make([]activitypub.DriveFile, 0, len(ids))
	for _, id := range ids {
		if file, ok := found[id]; ok {
			out = append(out, *driveFileOf(file))
		}
	}
	return out, nil
}

// driveFileOf builds the shape of a file out of its row.
//
// The upstream backend writes the address of the file, the kind of it, the
// name of it and the size of the picture of it into the document of the file.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func driveFileOf(file *sqlc.DriveFile) *activitypub.DriveFile {
	if file == nil {
		return nil
	}

	out := &activitypub.DriveFile{
		URL:         drive.PublicURL(file),
		MediaType:   file.Type,
		Comment:     file.Comment,
		IsSensitive: file.IsSensitive,
	}

	if width, height, ok := propertiesOf(file); ok {
		out.Width = &width
		out.Height = &height
	}

	return out
}

// propertiesOf reads the size of the picture of a file out of its properties.
//
// The upstream backend reads the size of the picture out of the field
// `properties` of the file.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func propertiesOf(file *sqlc.DriveFile) (int, int, bool) {
	if len(file.Properties) == 0 {
		return 0, 0, false
	}

	var properties struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	}
	if err := json.Unmarshal(file.Properties, &properties); err != nil {
		return 0, 0, false
	}
	if properties.Width == 0 && properties.Height == 0 {
		return 0, 0, false
	}

	return properties.Width, properties.Height, true
}

// emojisOf returns the emojis with the given names.
//
// It returns the emojis of the instance only, because the upstream backend
// renders the emojis of the other instances into the document of the account
// of the instance that mentions them, and not into the document of the
// account itself.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func emojisOf(ctx context.Context, q *sqlc.Queries, names []string) ([]activitypub.Emoji, error) {
	if len(names) == 0 {
		return nil, nil
	}

	rows, err := q.FederationEmojisOfLocalNames(ctx, names)
	if err != nil {
		return nil, fmt.Errorf("federation: read the emojis: %w", err)
	}

	out := make([]activitypub.Emoji, 0, len(rows))
	for i := range rows {
		if rows[i].LocalOnly {
			continue
		}
		out = append(out, emojiOf(&rows[i]))
	}
	return out, nil
}

// emojiOf builds the shape of an emoji out of its row.
//
// The upstream backend writes the name of the emoji, the picture of it and
// the moment of the last change of it into the document of the emoji, and it
// writes the license of it into the field `_misskey_license` of it.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func emojiOf(emoji *sqlc.Emoji) activitypub.Emoji {
	out := activitypub.Emoji{
		Name:      emoji.Name,
		URL:       emoji.PublicURL,
		MediaType: emoji.Type,
	}

	if sqlc.HasMoment(emoji.UpdatedAt) {
		out.Updated = sqlc.Moment(emoji.UpdatedAt).UTC().Format("2006-01-02T15:04:05.000Z")
	}

	if emoji.License != nil {
		out.License = emoji.License
	}

	return out
}

// noteOf builds the shape of a note out of its row.
//
// The upstream backend reads the note, the accounts that it mentions and the
// questions and the files of it, and it renders the document of the note out
// of them.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (s *Service) noteOf(ctx context.Context, n *sqlc.Note) (*activitypub.Note, error) {
	return s.noteShape(ctx, s.queries(), n)
}

func (s *Service) noteShape(ctx context.Context, q *sqlc.Queries, n *sqlc.Note) (*activitypub.Note, error) {
	if n == nil {
		return nil, nil
	}

	text := ""
	if n.Text != nil {
		text = *n.Text
	}

	out := &activitypub.Note{
		ID:         n.ID,
		UserID:     n.UserID,
		Published:  publishedOf(n),
		UpdatedAt:  momentOf(n.UpdatedAt),
		Text:       text,
		CW:         n.CW,
		Visibility: string(n.Visibility),
		Tags:       n.Tags,
	}

	// The upstream backend writes the address of the note that the note
	// answers into the field `inReplyTo` of it, and it writes the whole
	// document of the note when it may, so that the other instances do not
	// have to ask for it.
	//
	// The port writes only the address of it, because the renderer of the
	// port does not dive into the note that the note answers.
	if n.ReplyID != nil {
		reply, err := findNote(ctx, q, *n.ReplyID)
		if err != nil {
			return nil, err
		}
		if reply != nil {
			if reply.URI != nil && *reply.URI != "" {
				out.InReplyTo = *reply.URI
			} else {
				out.InReplyTo = instanceURL(s.cfg) + "/notes/" + reply.ID
			}
		}
	}

	// The upstream backend writes the address of the note that the note
	// quotes into the field `_misskey_quote` of it.
	if n.RenoteID != nil {
		renote, err := findNote(ctx, q, *n.RenoteID)
		if err != nil {
			return nil, err
		}
		if renote != nil {
			if renote.URI != nil && *renote.URI != "" {
				out.QuoteURI = renote.URI
			} else {
				uri := instanceURL(s.cfg) + "/notes/" + renote.ID
				out.QuoteURI = &uri
			}
		}
	}

	mentions, err := mentionsOf(ctx, q, s.cfg, n.Mentions)
	if err != nil {
		return nil, err
	}
	out.Mentions = mentions

	remote, err := s.remoteUsersOf(n)
	if err != nil {
		return nil, err
	}
	out.MentionedRemoteUsers = remote

	emojis, err := emojisOf(ctx, q, n.Emojis)
	if err != nil {
		return nil, err
	}
	out.Emojis = emojis

	attachments, err := filesOf(ctx, q, n.FileIDs)
	if err != nil {
		return nil, err
	}
	out.Attachments = attachments

	poll, err := pollOf(ctx, q, n)
	if err != nil {
		return nil, err
	}
	out.Poll = poll

	return out, nil
}

// mentionsOf returns the accounts that the note mentions.
//
// It returns the accounts of the instance, because the accounts of the other
// instances are read out of the note itself.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func mentionsOf(ctx context.Context, q *sqlc.Queries, cfg *config.Config, ids []string) ([]activitypub.Mention, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := q.UsersOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("federation: read the mentioned accounts: %w", err)
	}

	out := make([]activitypub.Mention, 0, len(rows))
	for i := range rows {
		user := &rows[i]

		mention := activitypub.Mention{
			ID:       user.ID,
			Username: user.Username,
		}
		if !user.IsLocal() {
			mention.Host = *user.Host
		}
		if user.URI != nil {
			mention.URI = *user.URI
		} else if user.IsLocal() {
			mention.URI = instanceURL(cfg) + "/users/" + user.ID
		}

		out = append(out, mention)
	}
	return out, nil
}

// remoteUsersOf reads the accounts of the other instances that the note
// mentions.
//
// The upstream backend reads them out of the field `mentionedRemoteUsers` of
// the note, and it uses them to write the address of the mention into the
// HTML of the note.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (s *Service) remoteUsersOf(n *sqlc.Note) ([]activitypub.RemoteUser, error) {
	if n.MentionedRemoteUsers == "" {
		return nil, nil
	}

	var raw []struct {
		Username string `json:"username"`
		Host     string `json:"host"`
		URI      string `json:"uri"`
		URL      string `json:"url"`
	}
	if err := json.Unmarshal([]byte(n.MentionedRemoteUsers), &raw); err != nil {
		return nil, fmt.Errorf("federation: read the mentioned accounts of the other instances: %w", err)
	}

	out := make([]activitypub.RemoteUser, 0, len(raw))
	for _, item := range raw {
		out = append(out, activitypub.RemoteUser{
			Username: item.Username,
			Host:     item.Host,
			URI:      item.URI,
			URL:      item.URL,
		})
	}
	return out, nil
}

// pollOf returns the question of the note.
//
// It returns nil when the note holds no question.
//
// The upstream backend reads the question of the note out of the table of the
// questions, and it reads the counts of the votes of it out of the table of
// the votes.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func pollOf(ctx context.Context, q *sqlc.Queries, n *sqlc.Note) (*activitypub.Poll, error) {
	if !n.HasPoll {
		return nil, nil
	}

	poll, err := q.PollOfNote(ctx, n.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: read the question of the note: %w", err)
	}

	out := &activitypub.Poll{
		Choices:   poll.Choices,
		Multiple:  poll.Multiple,
		ExpiresAt: momentOf(poll.ExpiresAt),
	}

	out.Votes = make([]int, len(poll.Choices))
	for i, vote := range poll.Votes {
		out.Votes[i] = int(vote)
	}

	return out, nil
}

// fieldsOf returns the fields of the profile of the account.
//
// The upstream backend writes the fields of the profile of the account into
// the field `attachment` of the document of the account.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func fieldsOf(profile *sqlc.UserProfile) []activitypub.ProfileField {
	if len(profile.Fields) == 0 {
		return nil
	}

	var raw []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(profile.Fields, &raw); err != nil {
		return nil
	}

	out := make([]activitypub.ProfileField, 0, len(raw))
	for _, field := range raw {
		out = append(out, activitypub.ProfileField{Name: field.Name, Value: field.Value})
	}
	return out
}

// alsoKnownAsOf returns the other addresses of the account.
//
// The upstream backend writes them into the field `alsoKnownAs` of the
// document of the account.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func alsoKnownAsOf(u *sqlc.User) []string {
	if u.AlsoKnownAs == nil || *u.AlsoKnownAs == "" {
		return nil
	}

	var out []string
	for _, alias := range strings.Split(*u.AlsoKnownAs, ",") {
		alias = strings.TrimSpace(alias)
		if alias != "" {
			out = append(out, alias)
		}
	}
	return out
}

// publishedOf returns the moment of the creation of the note.
//
// The upstream backend reads the moment out of the identifier of the note
// with the service of the identifiers, and the port reads it out of the
// identifier with the same rule, because the identifiers of the port hold
// the moment of the creation of the object in them.
//
// Source: packages/backend/src/core/IdService.ts,
// packages/backend/src/core/activitypub/ApRendererService.ts
func publishedOf(n *sqlc.Note) time.Time {
	moment, err := mid.ParseAID(n.ID)
	if err != nil {
		return time.Time{}
	}
	return moment
}

// int64Ptr converts a pointer of an integer into a pointer of a wider
// integer.
//
// The upstream backend holds the moments of the notes of an account as
// numbers of milliseconds, and the shapes of the renderer of the port hold
// them as numbers of milliseconds too.
func int64Ptr(value *int32) *int64 {
	if value == nil {
		return nil
	}
	out := int64(*value)
	return &out
}
