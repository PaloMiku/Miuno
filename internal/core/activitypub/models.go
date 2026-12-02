/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import "time"

// The types of this file are the shapes of the things that the renderer
// writes into the documents of the federation.
//
// The upstream backend writes the documents of the federation out of the
// models of its database, and it asks the repositories of the instance for
// the parts of the models that a document needs.
//
// The port does not read the models of the instance yet, because the models
// are still being ported, and the port must not lose the fields that the
// documents of the federation need while they are being ported. The port
// takes the shapes of this file instead, and the caller of the renderer
// fills them in.
//
// The fields of the types of this file carry the names of the fields of the
// upstream models, and the fields that the upstream models hold as nothing
// are pointers here, so that the port can tell the field that holds nothing
// from the field that holds the empty text.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts

// LocalUser is an account of the instance.
//
// The upstream backend renders the document of an account of the instance
// out of the model of it and out of the model of its profile.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type LocalUser struct {
	// ID is the identifier of the account.
	ID string

	// Username is the name of the account, without the name of the host.
	Username string

	// Name is the name of the account as the instances of the other
	// networks show it, and it is nothing when the account holds none.
	Name *string

	// Description is the description of the account in the markup of
	// Misskey, and it is nothing when the account holds none.
	Description *string

	// FollowedMessage is the message that the account shows to the
	// accounts that follow it, and it is nothing when the account holds
	// none.
	FollowedMessage *string

	// RequireSigninToViewContents tells that the contents of the account
	// are only for the accounts that signed in.
	RequireSigninToViewContents bool

	// MakeNotesFollowersOnlyBefore is the moment before which the notes
	// of the account are only for the accounts that follow it, and it is
	// nothing when the account holds none.
	MakeNotesFollowersOnlyBefore *int64

	// MakeNotesHiddenBefore is the moment before which the notes of the
	// account are hidden, and it is nothing when the account holds none.
	MakeNotesHiddenBefore *int64

	// IsLocked tells that the accounts that follow the account have to be
	// accepted by it.
	IsLocked bool

	// IsExplorable tells that the account shows up in the pages of the
	// instance that hold the accounts.
	IsExplorable bool

	// IsBot tells that the account acts for a program and not for a
	// person.
	IsBot bool

	// IsCat tells that the account is the account of a cat.
	IsCat bool

	// PublicKeyPEM is the public key of the account in the PEM form.
	PublicKeyPEM string

	// Avatar is the picture of the account, and it is nothing when the
	// account holds none.
	Avatar *DriveFile

	// Banner is the banner of the account, and it is nothing when the
	// account holds none.
	Banner *DriveFile

	// Tags are the topics of the account.
	Tags []string

	// Emojis are the emojis of the account.
	Emojis []Emoji

	// Fields are the fields of the profile of the account.
	Fields []ProfileField

	// MovedToURI is the address of the account that the account moved to,
	// and it is nothing when the account did not move.
	MovedToURI *string

	// AlsoKnownAs are the other addresses of the account, and it is
	// nothing when the account holds none.
	AlsoKnownAs []string

	// Birthday is the day of the birth of the account, in the form of the
	// card of the addresses, and it is nothing when the account holds
	// none.
	Birthday *string

	// Location is the place of the account, in the form of the card of the
	// addresses, and it is nothing when the account holds none.
	Location *string
}

// ProfileField is a field of the profile of an account.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type ProfileField struct {
	// Name is the name of the field.
	Name string

	// Value is the value of the field.
	Value string
}

// DriveFile is a file of the instance.
//
// The upstream backend renders the documents of the files out of their
// models.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type DriveFile struct {
	// URL is the address of the file.
	URL string

	// MediaType is the kind of the file, such as `image/png`.
	MediaType string

	// Comment is the name of the file, and it is nothing when the file
	// holds none.
	Comment *string

	// Width is the width of the picture of the file.
	Width *int

	// Height is the height of the picture of the file.
	Height *int

	// IsSensitive tells that the file holds something that the account of
	// it marked as sensitive.
	IsSensitive bool
}

// Emoji is an emoji of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type Emoji struct {
	// Name is the name of the emoji, without the marks that stand for it.
	Name string

	// URL is the address of the picture of the emoji.
	URL string

	// MediaType is the kind of the picture of the emoji, and it is nothing
	// when the emoji holds none.
	MediaType *string

	// License is the license of the emoji.
	License *string

	// Updated is the moment of the last change of the emoji.
	Updated string
}

// Mention is an account that a note mentions.
//
// The upstream backend renders the documents of the mentions out of the
// models of the accounts, and it tells the accounts of the instance from the
// accounts of the other instances by the name of the host of them.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type Mention struct {
	// ID is the identifier of the account.
	ID string

	// Username is the name of the account, without the name of the host.
	Username string

	// Host is the name of the host of the account, and it is empty for the
	// accounts of the instance.
	Host string

	// URI is the address of the account, and it holds the address of the
	// account of another instance, while the renderer writes the address
	// of the accounts of the instance itself.
	URI string
}

// Poll is a question of a note of the instance.
//
// The upstream backend renders the question of a note out of the model of the
// question and out of the counts of the votes of it.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type Poll struct {
	// Choices are the choices of the question.
	Choices []string

	// Votes are the counts of the votes of the choices, in the order of
	// them.
	Votes []int

	// Multiple tells that the accounts may choose more than one of the
	// choices.
	Multiple bool

	// ExpiresAt is the moment of the end of the question, and it is
	// nothing when the question never ends.
	ExpiresAt *time.Time
}

// Note is a note of the instance.
//
// The upstream backend renders the document of a note out of its model, out
// of the model of the question of it and out of the models of the files of
// it.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type Note struct {
	// ID is the identifier of the note.
	ID string

	// UserID is the identifier of the account that wrote the note.
	UserID string

	// Published is the moment of the creation of the note.
	//
	// The upstream backend reads the moment out of the identifier of the
	// note with the service `IdService`, and it writes it into the field
	// `published` of the document of the note. The port takes the moment
	// as an argument of the renderer, because the port does not know yet
	// which way of writing the identifiers the instance uses, and the
	// caller of the renderer reads the moment out of the identifier of
	// the note with the way of writing that the instance uses.
	Published time.Time

	// UpdatedAt is the moment of the last change of the note, and it is
	// nothing when the note was never edited.
	UpdatedAt *time.Time

	// Text is the markup of the note.
	Text string

	// CW is the topic of the note, and it is nothing when the note holds
	// none.
	//
	// The upstream backend holds the topic of a note as nothing when the
	// note has none, and it tells a note with a topic from a note without
	// one by it.
	CW *string

	// Visibility tells who may read the note.
	Visibility string

	// InReplyTo is the note that the note answers, and it is nothing when
	// the note answers none.
	//
	// The upstream backend writes the whole document of the note that the
	// note answers into the field `inReplyTo` of it, when the note that it
	// answers lies on the instance itself and the caller asks for it. The
	// port leaves the choice of it to the caller of the renderer, and the
	// caller writes either the address of the note that the note answers
	// or the document of it into this field.
	InReplyTo any

	// QuoteURI is the address of the note that the note quotes.
	QuoteURI *string

	// Tags are the topics of the note.
	Tags []string

	// Mentions are the accounts that the note mentions.
	Mentions []Mention

	// MentionedRemoteUsers are the accounts of the other instances that
	// the note mentions.
	//
	// The upstream backend reads the accounts of the other instances out
	// of the field `mentionedRemoteUsers` of the note, and it uses them to
	// write the addresses of the mentions into the HTML of the note.
	MentionedRemoteUsers []RemoteUser

	// Emojis are the emojis of the note.
	Emojis []Emoji

	// Attachments are the files of the note.
	Attachments []DriveFile

	// Poll is the question of the note.
	Poll *Poll
}
