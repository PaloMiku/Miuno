/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package sqlc holds the rows of the database of the instance and the queries
// that read and write them.
//
// The rows are the ones the compiler of the queries writes, so the field
// names mirror the column names of the upstream Misskey schema. The list of
// the columns of a row and the scanner that reads it are the two halves of
// one pair, and they live beside the row they read.
//
// The federated columns are back, because the restore migration 0004 puts
// them back into the database.
package sqlc

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Now returns the moment a row is written at.
//
// The columns that hold a moment are nullable, and the compiler of the
// queries writes them as the type of the driver, so a moment that is
// written has to say that it is there.
func Now() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Now(), Valid: true}
}

// At returns the moment a row is written at.
//
// The moment of the caller is the moment that is written; a moment that
// is not there is the zero moment.
func At(moment time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: moment, Valid: !moment.IsZero()}
}

// Moment returns the moment a column holds.
//
// A column that holds nothing is the zero moment, because the schema
// says the moment may be unknown and the compiler of the queries writes
// that unknown as a moment that is not there.
func Moment(column pgtype.Timestamptz) time.Time {
	if !column.Valid {
		return time.Time{}
	}
	return column.Time
}

// HasMoment reports whether a column holds a moment.
//
// It is the answer to the question the tree asked with `!= nil` before
// the compiler of the queries took the rows.
func HasMoment(column pgtype.Timestamptz) bool {
	return column.Valid
}

// Nullable converts a nullable string into a plain one.
func Nullable(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// SplitSimpleArray reads the values of a column that holds a list of values
// separated by commas.
//
// The upstream backend stores such a list in a column of text, the way the
// simple-array column of the library it uses does.
func SplitSimpleArray(value *string) []string {
	if value == nil {
		return nil
	}
	if *value == "" {
		return []string{}
	}
	return strings.Split(*value, ",")
}

// JoinSimpleArray writes the values of a column that holds a list of values
// separated by commas.
//
// The upstream backend leaves the column empty when the list is empty.
func JoinSimpleArray(values []string) *string {
	if len(values) == 0 {
		return nil
	}
	joined := strings.Join(values, ",")
	return &joined
}

// JSONObject reads the document of a jsonb column that holds an object.
//
// The compiler of the queries writes a jsonb column as the bytes of the
// column, and the tree reads the document out of them. A column that holds
// nothing is a document that is not there.
func JSONObject(column []byte) (map[string]any, error) {
	if len(column) == 0 {
		return nil, nil
	}
	out := map[string]any{}
	if err := json.Unmarshal(column, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// StringGroups reads the groups of a jsonb column that holds a list of lists
// of words.
//
// The compiler of the queries writes a jsonb column as the bytes of the
// column, and the tree reads the groups out of them. A column that holds
// nothing is a list of no groups.
func StringGroups(column []byte) ([][]string, error) {
	if len(column) == 0 {
		return nil, nil
	}
	out := [][]string{}
	if err := json.Unmarshal(column, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// IsLocal reports whether the user lives on this instance.
//
// The upstream backend tells a local account from a remote one by the host of
// the account: a null host means that the account lives on this instance.
//
// Source: packages/backend/src/models/User.ts:246
func (u *User) IsLocal() bool { return u.Host == nil || *u.Host == "" }

// IsRemote reports that the account lives on another instance.
func (u *User) IsRemote() bool { return !u.IsLocal() }

// Thread returns the thread the note belongs to.
//
// A note that replies to another one belongs to the thread of that other one,
// and a note that starts a thread belongs to the thread of its own.
//
// The rules are the ones of the upstream NoteCreateService, which writes the
// thread of a note as the thread of the note it replies to, and the upstream
// notes/thread-muting endpoints, which mute the thread of a note and not the
// note itself.
func (n *Note) Thread() string {
	if n.ThreadID != nil && *n.ThreadID != "" {
		return *n.ThreadID
	}
	return n.ID
}

// Notification is one notification of an account.
//
// The upstream backend keeps the notifications in a stream of Redis and writes
// them as plain objects, so the fields that do not belong to the kind of the
// notification stay empty.
type Notification struct {
	// ID is the identifier of the notification.
	ID string
	// CreatedAt is the moment the notification was made.
	CreatedAt time.Time
	// Type is the kind of the notification, for example `follow`.
	Type string
	// NotifierID is the account that caused the notification. It is empty
	// when the notification has no notifier.
	NotifierID string
	// NoteID is the note the notification is about.
	NoteID string
	// TargetNoteID is the note a renote notification renotes.
	TargetNoteID string
	// Reaction is the reaction a reaction notification is about.
	Reaction string
	// Message is the message a follow request acceptance carries.
	Message *string
	// RoleID is the role a role notification assigns.
	RoleID string
	// Achievement is the achievement an achievement notification is about.
	Achievement string
	// ExportedEntity is the kind of the entity an export notification is
	// about.
	ExportedEntity string
	// FileID is the file an export notification holds.
	FileID string
	// AppAccessTokenID is the access token an app notification comes from.
	AppAccessTokenID *string
	// CustomBody is the body an app notification carries.
	CustomBody string
	// CustomHeader is the header an app notification carries.
	CustomHeader *string
	// CustomIcon is the icon an app notification carries.
	CustomIcon *string
	// NoteDraftID is the draft a scheduled note notification is about.
	NoteDraftID string
	// TicketID is the ticket a ticket notification is about. The kind exists
	// only in the port, so it has no upstream counterpart.
	TicketID string
	// InvitationID is the invitation a chat room invitation notification is
	// about.
	InvitationID string
	// Reactions holds the reactions of a grouped reaction notification.
	Reactions []NotificationReaction
	// UserIDs holds the accounts of a grouped renote notification.
	UserIDs []string
}

// NotificationReaction is one reaction of a grouped reaction notification.
type NotificationReaction struct {
	// UserID is the account that gave the reaction.
	UserID string
	// Reaction is the reaction itself.
	Reaction string
}

// HasNotifier reports whether the notification has an account that caused it.
//
// The rules are the ones of the upstream NotificationService, which leaves the
// notifier out of the notifications that have none.
func (n Notification) HasNotifier() bool {
	return n.NotifierID != ""
}

// The presences an account chooses by hand.
//
// The four are the ones the presence menu of the client offers. An account
// that picked none of them has no row of its own yet, and reads as the
// presence the backend computes from its activity.
const (
	PresenceOnline       = "online"
	PresenceBusy         = "busy"
	PresenceDND          = "dnd"
	PresenceInvisibility = "invisibility"
)
