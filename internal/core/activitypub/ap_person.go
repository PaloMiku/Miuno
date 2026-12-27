/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The limits of the texts of the document of an account of another instance.
//
// The upstream backend cuts the texts of the document of an account off,
// because the accounts of the other networks write texts of any length into
// the document of them, and the port keeps the accounts of them readable.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
const (
	// personNameLength is the longest name of an account of another
	// instance.
	personNameLength = 128

	// personSummaryLength is the longest description of an account of
	// another instance.
	personSummaryLength = 2048

	// personFollowedMessageLength is the longest message that an account of
	// another instance shows to the accounts that follow it.
	personFollowedMessageLength = 256

	// personTagLimit is the largest number of topics of an account of
	// another instance.
	personTagLimit = 32
)

// The reasons an account of another instance cannot be read.
//
// The upstream backend throws an error with the text of them, and the port
// throws the same error with the same text, so that a caller of the port and
// a caller of the upstream backend refuse the same documents.
var (
	// ErrInvalidActorType is returned when the document of an account of
	// another instance is of another kind.
	ErrInvalidActorType = errors.New("invalid Actor type")

	// ErrInvalidActorID is returned when the document of an account of
	// another instance holds no identifier.
	ErrInvalidActorID = errors.New("invalid Actor: wrong id")

	// ErrInvalidActorInbox is returned when the document of an account of
	// another instance holds no inbox.
	ErrInvalidActorInbox = errors.New("invalid Actor: wrong inbox")

	// ErrInvalidActorInboxHost is returned when the inbox of the document
	// of an account of another instance lies on another host.
	ErrInvalidActorInboxHost = errors.New("invalid Actor: inbox has different host")

	// ErrInvalidActorCollection is returned when the outbox, the followers
	// or the following of the document of an account of another instance
	// holds no address.
	ErrInvalidActorCollection = errors.New("invalid Actor: wrong collection")

	// ErrInvalidActorUsername is returned when the name of the account of
	// another instance is of no shape.
	ErrInvalidActorUsername = errors.New("invalid Actor: wrong username")

	// ErrInvalidActorName is returned when the name of the account of
	// another instance is of no shape.
	ErrInvalidActorName = errors.New("invalid Actor: wrong name")

	// ErrInvalidActorSummary is returned when the description of the
	// account of another instance is of no shape.
	ErrInvalidActorSummary = errors.New("invalid Actor: wrong summary")

	// ErrInvalidActorIDHost is returned when the identifier of the
	// document of an account of another instance lies on another host.
	ErrInvalidActorIDHost = errors.New("invalid Actor: id has different host")

	// ErrInvalidActorPublicKeyID is returned when the identifier of the key
	// of the account of another instance is of no shape.
	ErrInvalidActorPublicKeyID = errors.New("invalid Actor: publicKey.id is not a string")

	// ErrInvalidActorPublicKeyIDHost is returned when the identifier of the
	// key of the account of another instance lies on another host.
	ErrInvalidActorPublicKeyIDHost = errors.New("invalid Actor: publicKey.id has different host")

	// ErrCannotResolveLocalUser is returned when the port is asked to
	// fetch an account of the instance of the port from another instance.
	ErrCannotResolveLocalUser = errors.New("cannot resolve local user")

	// ErrRefusingToCreatePersonWithoutID is returned when the document of
	// an account of another instance holds no identifier.
	ErrRefusingToCreatePersonWithoutID = errors.New("refusing to create person without id")

	// ErrRefusingToUpdatePersonWithoutID is returned when the document of
	// an account of another instance holds no identifier.
	ErrRefusingToUpdatePersonWithoutID = errors.New("refusing to update person without id")
)

// Resolver reads a document of the federation out of the instance of it.
//
// The upstream backend reads the documents of the federation with the class
// `Resolver` of the service `ApResolverService`, which fetches them over
// HTTP(S) and reads them out of the database of the instance when they lie
// on the instance of the port.
//
// The port declares the resolver as an interface, because the service of the
// upstream backend and the service of the port reach into the database of the
// instance in different ways. The wave that ports the service of the
// upstream backend fills this interface in.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
type Resolver interface {
	// Resolve returns the document of the federation that the address
	// names.
	Resolve(ctx context.Context, value APObject) (IObject, error)

	// ResolveCollection returns the collection of the federation that the
	// address names.
	ResolveCollection(ctx context.Context, value APObject) (ICollection, error)
}

// FeaturedNotesLimit is the number of the notes of the featured collection
// of an account of another instance that the instance of the port holds as
// the pinned notes of the account.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
const FeaturedNotesLimit = 5

// RemoteAccount is an account of another instance.
//
// The upstream backend reads the accounts of the other instances out of the
// table of the users of the instance, and it holds them as the models
// `MiRemoteUser` and `MiLocalUser`.
//
// The port holds the fields of the account of another instance that the
// models of the federation need, and it leaves the rest of the model to the
// caller of the port.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type RemoteAccount struct {
	// ID is the identifier of the account in the database of the instance.
	ID string

	// Username is the name of the account, without the name of the host.
	Username string

	// UsernameLower is the name of the account in small letters.
	UsernameLower string

	// Host is the name of the host of the account.
	Host string

	// URI is the address of the account.
	URI string

	// Inbox is the address of the inbox of the account.
	Inbox string

	// SharedInbox is the address of the shared inbox of the account.
	SharedInbox *string

	// FollowersURI is the address of the collection of the followers of the
	// account.
	FollowersURI *string

	// Featured is the address of the collection of the featured notes of
	// the account.
	Featured *string

	// Name is the name of the account as the instances of the other
	// networks show it, and it is nothing when the account holds none.
	Name *string

	// IsLocked tells that the accounts that follow the account have to be
	// accepted by it.
	IsLocked bool

	// IsBot tells that the account acts for a program and not for a
	// person.
	IsBot bool

	// IsCat tells that the account is the account of a cat.
	IsCat bool

	// IsExplorable tells that the account shows up in the pages of the
	// instance that hold the accounts, and it is nothing when the document
	// of the account holds nothing about it.
	//
	// The upstream backend writes the field of the document of the account
	// into the column of the instance, and the column of the instance holds
	// the truth of it when the document of the account holds nothing.
	IsExplorable *bool

	// IsSuspended tells that the account is suspended.
	IsSuspended bool

	// RequireSigninToViewContents tells that the contents of the account
	// are only for the accounts that signed in.
	RequireSigninToViewContents bool

	// MakeNotesFollowersOnlyBefore is the moment before which the notes
	// of the account are only for the accounts that follow it.
	MakeNotesFollowersOnlyBefore *int32

	// MakeNotesHiddenBefore is the moment before which the notes of the
	// account are hidden.
	MakeNotesHiddenBefore *int32

	// MovedToURI is the address of the account that the account moved to,
	// and it is nothing when the account did not move.
	MovedToURI *string

	// AlsoKnownAs are the other addresses of the account.
	AlsoKnownAs []string

	// Tags are the topics of the account.
	Tags []string

	// Emojis are the names of the emojis of the account.
	Emojis []string

	// LastFetchedAt is the moment the document of the account was read the
	// last time.
	LastFetchedAt *string

	// AvatarURL is the address of the picture of the account.
	//
	// The upstream backend reads it out of the field `icon` of the document
	// of the account, and it keeps the address of the copy of the picture in
	// the drive of the instance. The port keeps the address of the picture
	// on the instance of it, because the port does not keep a copy of the
	// pictures of the accounts of the other instances yet.
	AvatarURL *string

	// BannerURL is the address of the picture of the top of the page of the
	// account, read the same way the address of the avatar of it is.
	BannerURL *string
}

// PersonProfile is the profile of an account of another instance.
//
// The upstream backend holds the profile of an account in the table of the
// profiles of the instance, and it reads the fields of it out of the
// document of the account.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type PersonProfile struct {
	// Description is the description of the account in the markup of
	// Misskey.
	Description *string

	// FollowedMessage is the message that the account shows to the accounts
	// that follow it.
	FollowedMessage *string

	// URL is the address of the page of the account.
	URL *string

	// Fields are the fields of the profile of the account.
	Fields []ProfileField

	// FollowingVisibility tells who may read the list of the accounts that
	// the account follows.
	FollowingVisibility string

	// FollowersVisibility tells who may read the list of the accounts that
	// follow the account.
	FollowersVisibility string

	// Birthday is the day of the birth of the account.
	Birthday *string

	// Location is the place of the account.
	Location *string
}

// PersonPublicKey is the key of an account of another instance.
//
// The upstream backend holds the key of an account in the table of the keys
// of the instance.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type PersonPublicKey struct {
	// KeyID is the address of the key.
	KeyID string

	// KeyPEM is the key in the PEM form.
	KeyPEM string
}

// PersonDocument is the account of another instance as it is read out of the
// document of it.
//
// The upstream backend reads the account, the profile of it and the key of it
// out of the document of the account, and it writes them into the database of
// the instance.
//
// The port holds the three of them in one struct, because the upstream
// backend writes them in one transaction.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type PersonDocument struct {
	// Account is the account of the other instance.
	Account RemoteAccount

	// Profile is the profile of the account.
	Profile PersonProfile

	// Key is the key of the account, and it is nothing when the document of
	// the account holds no key.
	Key *PersonPublicKey

	// AvatarURLRead tells that the field `icon` of the document of the
	// account answered the question of the picture of the account: it either
	// named an address the instance may read, or it took the picture the
	// account held away. The upstream backend keeps the picture the account
	// held when the field names a picture the instance cannot read, and it
	// takes the picture away only when the field names no picture at all.
	//
	// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:258
	AvatarURLRead bool

	// BannerURLRead answers for the field `image` of the document of the
	// account the way AvatarURLRead answers for the field `icon` of it.
	BannerURLRead bool
}

// AccountStore reads and writes the accounts of the other instances.
//
// The upstream backend reads and writes the accounts of the other instances
// with the repositories of the users, the profiles and the keys of the
// instance.
//
// The port declares the store as an interface, because the upstream backend
// holds three repositories and the port holds one store with the queries of
// all of them in it, and because the port and the upstream backend reach
// into the database of the instance in different ways.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type AccountStore interface {
	// FindPersonByURI returns the account of the instance that the
	// address names, and nothing when the instance holds no such account.
	FindPersonByURI(ctx context.Context, uri string) (*RemoteAccount, error)

	// FindPersonByID returns the account of the instance with the
	// identifier, and nothing when the instance holds no such account.
	FindPersonByID(ctx context.Context, id string) (*RemoteAccount, error)

	// InsertPerson writes the account of another instance into the
	// database of the instance.
	InsertPerson(ctx context.Context, document PersonDocument) error

	// UpdatePerson writes the changes of the account of another instance
	// into the database of the instance.
	UpdatePerson(ctx context.Context, document PersonDocument) error

	// UpdatePersonFeatured writes the notes that the featured collection of
	// an account of another instance holds into the database of the
	// instance, and it takes the ones the instance held there already out.
	//
	// The upstream backend writes them in the one transaction with the
	// taking out of the ones the account held, so the account holds no
	// note twice and no note of a half of a change.
	//
	// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:703
	UpdatePersonFeatured(ctx context.Context, userID string, noteIDs []string) error
}

// EmojiExtractor reads the emojis of an account out of the tags of its
// document.
//
// The upstream backend reads them with the service `ApNoteService`, because
// the emojis of an account and the emojis of a note are read the same way.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type EmojiExtractor interface {
	// ExtractEmojis returns the emojis that the tags of the document hold.
	ExtractEmojis(ctx context.Context, tags APObject, host string) ([]Emoji, error)
}

// NoteResolver writes the notes of the other instances into the database of
// the instance.
//
// The upstream backend writes them with the service `ApNoteService`.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type NoteResolver interface {
	// ResolveNote returns the note of the instance that the address names,
	// and it fetches the note from the instance of it when the instance of
	// the port does not know it yet.
	ResolveNote(ctx context.Context, value APObject, resolver Resolver) (*RemoteNote, error)
}

// PersonService reads and writes the accounts of the other instances.
//
// The upstream backend reads the accounts of the other instances with the
// service `ApPersonService`, which validates the document of an account,
// writes it into the database of the instance, and fetches the account again
// when the instance of the port does not know it yet.
//
// The port declares the parts of the upstream backend that the service of it
// needs as interfaces, because the upstream backend holds one service with
// all of them in it, and because the port and the upstream backend reach into
// the database of the instance in different ways.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type PersonService struct {
	// Host is the name of the host of the instance of the port.
	//
	// The upstream backend holds the name of the host of the instance in
	// its settings, and it uses it to tell an account of the instance from
	// an account of another instance.
	Host string

	// InstanceURL is the address of the instance of the port.
	InstanceURL string

	// Accounts reads and writes the accounts of the other instances.
	//
	// The upstream backend reads and writes the accounts of the other
	// instances with the repositories of the users, the profiles and the
	// keys of the instance.
	Accounts AccountStore

	// Resolver reads the documents of the federation out of the instances
	// of the other networks.
	//
	// The upstream backend reads them with the service
	// `ApResolverService`.
	Resolver Resolver

	// Emojis reads the emojis of an account out of the tags of its
	// document.
	//
	// The upstream backend reads them with the service `ApNoteService`.
	Emojis EmojiExtractor

	// Notes writes the notes of the other instances into the database of
	// the instance.
	//
	// The upstream backend writes them with the service `ApNoteService`.
	Notes NoteResolver

	// MFM turns the HTML of the description of an account into the markup
	// of Misskey.
	//
	// The upstream backend turns it with the service `ApMfmService`.
	MFM MFMService
}

// ValidateActor checks the document of an account of another instance.
//
// The upstream backend refuses the document of an account of another
// instance when it is of another kind, when it holds no identifier, when it
// holds no inbox, when the inbox of it lies on another host, when the
// outbox, the followers or the following of it lies on another host, when the
// name of the account is of no shape, or when the identifier of it lies on
// another host.
//
// The upstream backend cuts the name and the description of the account off,
// because the accounts of the other networks write texts of any length into
// the document of them, and the port keeps the accounts of them readable.
//
// The upstream backend drops the shared inbox of the account when it lies on
// another host, and it keeps the rest of the document.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) ValidateActor(object IObject, uri string) (IObject, error) {
	expectHost, err := s.punyHost(uri)
	if err != nil {
		return nil, err
	}

	kind, _ := APType(object)
	if !IsActor(object) {
		return nil, newAPError("%s '%s'", ErrInvalidActorType, kind)
	}

	id, ok := object["id"].(string)
	if !ok || id == "" {
		return nil, ErrInvalidActorID
	}

	inbox, ok := object["inbox"].(string)
	if !ok || inbox == "" {
		return nil, ErrInvalidActorInbox
	}

	inboxHost, err := s.punyHost(inbox)
	if err != nil {
		return nil, ErrInvalidActorInboxHost
	}
	if inboxHost != expectHost {
		return nil, ErrInvalidActorInboxHost
	}

	// The upstream backend drops the shared inbox of the account when it
	// lies on another host, because the shared inbox of the account is the
	// address that the activities of the instance are delivered to, and an
	// address of another host would send them to the wrong instance.
	// The upstream backend reads the shared inbox of the account out of the
	// field `sharedInbox` of the document of it, and out of the field
	// `sharedInbox` of the field `endpoints` of it, and it takes the first
	// one that is there.
	var sharedInboxObject any
	if value, exists := object["sharedInbox"]; exists && value != nil {
		sharedInboxObject = value
	} else if endpoints, hasEndpoints := object["endpoints"].(map[string]any); hasEndpoints {
		sharedInboxObject = endpoints["sharedInbox"]
	}
	if sharedInboxObject != nil {
		sharedInbox, err := APID(sharedInboxObject)
		if err != nil || sharedInbox == "" || s.punyHostOrEmpty(sharedInbox) != expectHost {
			s.dropSharedInbox(object)
		}
	}

	for _, collection := range []string{"outbox", "followers", "following"} {
		value, ok := object[collection]
		if !ok || value == nil {
			continue
		}

		collectionURI, err := APID(value)
		if err != nil {
			return nil, newAPError("%s %s", ErrInvalidActorCollection, collection)
		}
		if collectionURI == "" {
			return nil, newAPError("%s %s", ErrInvalidActorCollection, collection)
		}

		host, err := s.punyHost(collectionURI)
		if err != nil {
			return nil, newAPError("invalid Actor: %s has different host", collection)
		}
		if host != expectHost {
			return nil, newAPError("invalid Actor: %s has different host", collection)
		}
	}

	username, ok := object["preferredUsername"].(string)
	if !ok || !validActorUsername(username) {
		return nil, ErrInvalidActorUsername
	}

	// These fields are only informational, and some AP software allows these
	// fields to be very long. If they are too long, we cut them off. This way
	// we can at least see these users and their activities.
	//
	// The upstream backend reads the name of the account with the truthy test
	// of it (`if (x.name)`), so a document that writes no name at all, writes
	// the null of JSON, or writes the empty text that Mastodon writes when the
	// name of the account is not set all name an account and are no failure.
	// Only a name that is there and is not a text is the document of no
	// account.
	if name, ok := object["name"]; ok {
		switch text := name.(type) {
		case nil:
			// The null of JSON is the name that the document does not set.
		case string:
			if text == "" {
				// The empty text means the name is not set.
				delete(object, "name")
			} else {
				object["name"] = truncateRunes(text, personNameLength)
			}
		default:
			if isTruthy(name) {
				return nil, ErrInvalidActorName
			}
		}
	}

	// The summary follows the same rule of the truthy test as the name: the
	// null of JSON and the empty text are a document that sets no summary,
	// and only a summary that is there and is not a text is no document of an
	// account.
	if summary, ok := object["summary"]; ok {
		switch text := summary.(type) {
		case nil:
		case string:
			if text != "" {
				object["summary"] = truncateRunes(text, personSummaryLength)
			}
		default:
			if isTruthy(summary) {
				return nil, ErrInvalidActorSummary
			}
		}
	}

	idHost, err := s.punyHost(id)
	if err != nil {
		return nil, ErrInvalidActorIDHost
	}
	if idHost != expectHost {
		return nil, ErrInvalidActorIDHost
	}

	if publicKey, ok := object["publicKey"]; ok && publicKey != nil {
		key, ok := publicKey.(map[string]any)
		if !ok {
			return nil, ErrInvalidActorPublicKeyID
		}

		keyID, ok := key["id"].(string)
		if !ok {
			return nil, ErrInvalidActorPublicKeyID
		}

		keyHost, err := s.punyHost(keyID)
		if err != nil {
			return nil, ErrInvalidActorPublicKeyIDHost
		}
		if keyHost != expectHost {
			return nil, ErrInvalidActorPublicKeyIDHost
		}
	}

	return object, nil
}

// dropSharedInbox drops the shared inbox of an account of another instance
// out of the document of it.
//
// The upstream backend drops the shared inbox of the account out of the field
// `sharedInbox` of the document of it, and out of the field `sharedInbox` of
// the field `endpoints` of it.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) dropSharedInbox(object IObject) {
	delete(object, "sharedInbox")
	if endpoints, ok := object["endpoints"].(map[string]any); ok {
		delete(endpoints, "sharedInbox")
	}
}

// ReadPersonDocument reads the account of another instance out of the
// document of it.
//
// The upstream backend reads the account, the profile of it and the key of it
// out of the document of the account, and it writes them into the database of
// the instance.
//
// The port takes the document that the resolver gave it, so that the rules of
// the account can be checked on their own.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) ReadPersonDocument(ctx context.Context, person IObject, uri string) (*PersonDocument, error) {
	validated, err := s.ValidateActor(person, uri)
	if err != nil {
		return nil, err
	}

	host, err := s.punyHost(uri)
	if err != nil {
		return nil, err
	}

	fields := s.AnalyzeAttachments(validated["attachment"])

	tags := normalizeTags(ExtractApHashtags(validated["tag"]))
	if len(tags) > personTagLimit {
		tags = tags[:personTagLimit]
	}

	kind, _ := APType(validated)
	isBot := kind == "Service" || kind == "Application"

	url, _ := OneAPHrefNullable(validated["url"])

	personID, _ := validated["id"].(string)
	if personID == "" {
		return nil, ErrRefusingToCreatePersonWithoutID
	}

	if url != "" && !checkHTTPS(url) {
		return nil, newAPError("unexpected schema of person url: %s", url)
	}

	emojis := []string{}
	if s.Emojis != nil {
		found, err := s.Emojis.ExtractEmojis(ctx, validated["tag"], host)
		if err == nil {
			for _, emoji := range found {
				emojis = append(emojis, emoji.Name)
			}
		}
	}

	avatarURL, avatarRead := personImage(validated["icon"])
	bannerURL, bannerRead := personImage(validated["image"])

	account := RemoteAccount{
		Username:                     personUsername(validated),
		UsernameLower:                strings.ToLower(personUsername(validated)),
		Host:                         host,
		URI:                          personID,
		Inbox:                        personInbox(validated),
		SharedInbox:                  personSharedInbox(validated),
		FollowersURI:                 personFollowersURI(validated),
		Featured:                     personFeatured(validated),
		Name:                         personName(validated),
		IsLocked:                     personManuallyApprovesFollowers(validated),
		IsBot:                        isBot,
		IsCat:                        validated["isCat"] == true,
		IsExplorable:                 personDiscoverable(validated),
		RequireSigninToViewContents:  validated["requireSigninToViewContents"] == true,
		MakeNotesFollowersOnlyBefore: personInt32(validated["makeNotesFollowersOnlyBefore"]),
		MakeNotesHiddenBefore:        personInt32(validated["makeNotesHiddenBefore"]),
		MovedToURI:                   personMovedTo(validated),
		AlsoKnownAs:                  personAlsoKnownAs(validated),
		AvatarURL:                    avatarURL,
		BannerURL:                    bannerURL,
		Tags:                         tags,
		Emojis:                       emojis,
	}

	// The name of an account of another instance may hold the characters that
	// write the direction of the text, and they turn the text that follows
	// them upside down on the instance of the port. The port strips them out
	// of the name, because the name of the account is shown to the accounts of
	// the instance, and the account of another instance is not asked whether
	// it may do it.
	if account.Name != nil {
		stripped := user.StripControlCharacters(*account.Name)
		if stripped == "" {
			account.Name = nil
		} else {
			account.Name = &stripped
		}
	}

	profile := PersonProfile{
		Fields:   fields,
		Birthday: personBirthday(validated),
		Location: personLocation(validated),
	}

	// The upstream backend reads the visibility of the lists of the account
	// on the path of the creation as well (ApPersonService.person, line 328),
	// not only on the path of the update: the insert of a new account of
	// another instance writes the columns of the visibility, and a visibility
	// of the empty string is a value that the type of the database refuses.
	followingVisibility, err := s.isPublicCollection(ctx, validated["following"], s.Resolver)
	if err != nil {
		followingVisibility = "private"
	}
	followersVisibility, err := s.isPublicCollection(ctx, validated["followers"], s.Resolver)
	if err != nil {
		followersVisibility = "private"
	}
	profile.FollowingVisibility = followingVisibility
	profile.FollowersVisibility = followersVisibility

	// The upstream backend keeps the markup of the description of the
	// account when the account holds one, and it turns the HTML of the
	// description of the account into the markup of it otherwise.
	if summary, ok := validated["_misskey_summary"].(string); ok && summary != "" {
		profile.Description = pointerOf(truncateRunes(summary, personSummaryLength))
	} else if summary, ok := validated["summary"].(string); ok && summary != "" {
		profile.Description = pointerOf(s.HTMLToMFM(truncateRunes(summary, personSummaryLength), validated["tag"]))
	}

	if followedMessage, ok := validated["_misskey_followedMessage"]; ok && followedMessage != nil {
		text, ok := followedMessage.(string)
		if !ok {
			return nil, newAPError("invalid Actor: wrong followedMessage")
		}
		profile.FollowedMessage = pointerOf(truncateRunes(text, personFollowedMessageLength))
	}

	if url != "" {
		profile.URL = pointerOf(url)
	}

	var key *PersonPublicKey
	if publicKey, ok := validated["publicKey"].(map[string]any); ok {
		keyID, _ := publicKey["id"].(string)
		keyPEM, _ := publicKey["publicKeyPem"].(string)
		key = &PersonPublicKey{KeyID: keyID, KeyPEM: keyPEM}
	}

	return &PersonDocument{
		Account:       account,
		Profile:       profile,
		Key:           key,
		AvatarURLRead: avatarRead,
		BannerURLRead: bannerRead,
	}, nil
}

// FetchPerson returns the account of the instance that the address names.
//
// The upstream backend returns the account of the instance when the address
// lies on the instance of the port, and it returns the account of another
// instance when the instance of the port holds it already.
//
// It returns nothing when the instance of the port holds no such account.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) FetchPerson(ctx context.Context, uri string) (*RemoteAccount, error) {
	if s.Accounts == nil {
		return nil, newAPError("fetchPerson: the store of the accounts is missing")
	}

	// The upstream backend asks the database of the instance for the account
	// of the instance by the identifier that the address ends with, and the
	// question falls through to the address when the identifier names no
	// account: the row of an account of the instance holds no address of its
	// own, but a row may hold the address that the note of another instance
	// names it by.
	//
	// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
	if s.InstanceURL != "" && strings.HasPrefix(uri, strings.TrimSuffix(s.InstanceURL, "/")+"/") {
		if id := uri[strings.LastIndex(uri, "/")+1:]; id != "" {
			exist, err := s.Accounts.FindPersonByID(ctx, id)
			if err != nil || exist != nil {
				return exist, err
			}
		}
	}

	return s.Accounts.FindPersonByURI(ctx, uri)
}

// CreatePerson writes the account of another instance into the database of
// the instance.
//
// The upstream backend fetches the document of the account from the instance
// of it, it checks the document of it, and it writes the account, the profile
// of it and the key of it into the database of the instance.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) CreatePerson(ctx context.Context, uri string, resolver Resolver) (*RemoteAccount, error) {
	if s.Accounts == nil {
		return nil, newAPError("createPerson: the store of the accounts is missing")
	}
	if s.Resolver == nil {
		return nil, newAPError("createPerson: the resolver is missing")
	}
	if resolver == nil {
		resolver = s.Resolver
	}

	host, err := s.punyHost(uri)
	if err != nil {
		return nil, err
	}
	if host == s.punyHostOf(s.Host) {
		return nil, ErrCannotResolveLocalUser
	}

	object, err := resolver.Resolve(ctx, uri)
	if err != nil {
		return nil, err
	}
	if object == nil {
		return nil, newAPError("createPerson: the resolver returned nothing")
	}

	if _, ok := object["id"]; !ok {
		return nil, newAPError("invalid object.id: %v", object["id"])
	}

	document, err := s.ReadPersonDocument(ctx, object, uri)
	if err != nil {
		return nil, err
	}

	if err := s.Accounts.InsertPerson(ctx, *document); err != nil {
		// The upstream backend reads the account out of the database of the
		// instance again when the database of it refuses the account,
		// because the address of the account may be an alias of the address
		// of an account that the instance holds already.
		if !isDuplicateKeyError(err) {
			return nil, err
		}

		exist, err := s.Accounts.FindPersonByURI(ctx, document.Account.URI)
		if err != nil {
			return nil, err
		}
		if exist == nil {
			return nil, newAPError("already registered")
		}

		// The upstream backend reads the featured notes of the account the
		// instance held already as well, because the address that the caller
		// asked for may name the account the instance holds under another
		// address, and the featured notes of it are new all the same.
		s.updateFeaturedOf(ctx, exist.ID, resolver)

		return exist, nil
	}

	// The upstream backend reads the account out of the database of the
	// instance again, because the database of it holds the identifier of
	// the account and the values that the database of it sets by itself.
	stored, err := s.Accounts.FindPersonByURI(ctx, document.Account.URI)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, newAPError("failed to create user: user is null")
	}

	s.updateFeaturedOf(ctx, stored.ID, resolver)

	return stored, nil
}

// UpdatePerson writes the changes of the account of another instance into the
// database of the instance.
//
// The upstream backend ignores the address of an account that the instance of
// the port does not know yet, and it ignores the address of an account of the
// instance of the port.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) UpdatePerson(ctx context.Context, uri string, resolver Resolver, hint IObject) (*RemoteAccount, error) {
	if s.Accounts == nil {
		return nil, newAPError("updatePerson: the store of the accounts is missing")
	}
	if s.Resolver == nil {
		return nil, newAPError("updatePerson: the resolver is missing")
	}

	// URIがこのサーバーを指しているならスキップ
	if s.IsURILocal(uri) {
		return nil, nil
	}

	exist, err := s.FetchPerson(ctx, uri)
	if err != nil {
		return nil, err
	}
	if exist == nil {
		return nil, nil
	}

	if resolver == nil {
		resolver = s.Resolver
	}

	object := hint
	if object == nil {
		object, err = resolver.Resolve(ctx, uri)
		if err != nil {
			return nil, err
		}
		if object == nil {
			return nil, newAPError("updatePerson: the resolver returned nothing")
		}
	}

	document, err := s.ReadPersonDocument(ctx, object, uri)
	if err != nil {
		return nil, err
	}

	personID := document.Account.URI
	if personID == "" {
		return nil, ErrRefusingToUpdatePersonWithoutID
	}

	if document.Profile.URL != nil {
		url := *document.Profile.URL
		if !checkHTTPS(url) {
			return nil, newAPError("unexpected schema of person url: %s", url)
		}

		urlHost, err := s.punyHost(url)
		if err != nil {
			return nil, newAPError("person url <> uri host mismatch: %s <> %s", url, personID)
		}
		idHost, err := s.punyHost(personID)
		if err != nil {
			return nil, newAPError("person url <> uri host mismatch: %s <> %s", url, personID)
		}
		if urlHost != idHost {
			return nil, newAPError("person url <> uri host mismatch: %s <> %s", url, personID)
		}
	}

	// The visibility of the lists of the account is read inside
	// ReadPersonDocument, and the resolver of the caller of the update is
	// the one the questions of the update go through, so the values of the
	// document are replaced with the ones the caller reads.
	followingVisibility, err := s.isPublicCollection(ctx, object["following"], resolver)
	if err != nil {
		followingVisibility = "private"
	}
	followersVisibility, err := s.isPublicCollection(ctx, object["followers"], resolver)
	if err != nil {
		followersVisibility = "private"
	}
	document.Profile.FollowingVisibility = followingVisibility
	document.Profile.FollowersVisibility = followersVisibility

	document.Account.ID = exist.ID
	document.Account.Host = exist.Host

	// The field of the picture of the document that names a picture the
	// instance cannot read answers nothing, and the account keeps the
	// picture it held, the way the upstream backend keeps it: the reading of
	// the picture of the document of the account fails, and the account is
	// not made to lose the picture it held over it.
	if !document.AvatarURLRead {
		document.Account.AvatarURL = exist.AvatarURL
	}
	if !document.BannerURLRead {
		document.Account.BannerURL = exist.BannerURL
	}

	if err := s.Accounts.UpdatePerson(ctx, *document); err != nil {
		return nil, err
	}

	updated, err := s.Accounts.FindPersonByID(ctx, exist.ID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return exist, nil
	}

	s.updateFeaturedOf(ctx, updated.ID, resolver)

	return updated, nil
}

// updateFeaturedOf reads the featured notes of the account and logs the
// failure of the reading alone, the way the upstream backend logs it: the
// account the instance read stays the account it is when the collection of
// the featured notes of it cannot be read.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:475
func (s *PersonService) updateFeaturedOf(ctx context.Context, userID string, resolver Resolver) {
	if err := s.UpdateFeatured(ctx, userID, resolver); err != nil {
		slog.Default().Warn("ap: read the featured notes of the account", "user", userID, "error", err)
	}
}

// ResolvePerson returns the account of the instance that the address names.
//
// The upstream backend returns the account of the instance when the instance
// of the port holds it already, and it fetches the account from the instance
// of it and writes it into the database of the instance otherwise.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) ResolvePerson(ctx context.Context, uri string, resolver Resolver) (*RemoteAccount, error) {
	exist, err := s.FetchPerson(ctx, uri)
	if err != nil {
		return nil, err
	}
	if exist != nil {
		return exist, nil
	}

	return s.CreatePerson(ctx, uri, resolver)
}

// AnalyzeAttachments reads the fields of the profile of an account out of the
// attachments of the document of it.
//
// The upstream backend keeps only the attachments that are of the kind
// `PropertyValue` and that hold a name and a value, and it turns the HTML of
// the value of the field into the markup of Misskey.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) AnalyzeAttachments(attachments APObject) []ProfileField {
	fields := []ProfileField{}

	for _, item := range toArrayAP(attachments) {
		attachment, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if !IsPropertyValue(attachment) {
			continue
		}

		name, _ := attachment["name"].(string)
		value, _ := attachment["value"].(string)

		fields = append(fields, ProfileField{
			Name:  name,
			Value: s.HTMLToMFM(value, nil),
		})
	}

	return fields
}

// isPublicCollection reports whether the collection of the federation of an
// account of another instance is open to everybody.
//
// The upstream backend fetches the collection and reads the first page of it
// out of it, and it tells a collection that holds no page from a collection
// that holds one.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *PersonService) isPublicCollection(ctx context.Context, collection APObject, resolver Resolver) (string, error) {
	if collection == nil {
		return "private", nil
	}

	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return "private", newAPError("isPublicCollection: the resolver is missing")
	}

	resolved, err := resolver.ResolveCollection(ctx, collection)
	if err != nil {
		return "private", err
	}
	if resolved == nil {
		return "private", nil
	}

	// The upstream backend tells the collection that holds a first page of
	// it from the collection that holds none of it by the truth of the field
	// of it, and the empty list of the items of a collection is a truth.
	if truthyOf(resolved["first"]) || truthyOf(resolved["items"]) || truthyOf(resolved["orderedItems"]) {
		return "public", nil
	}

	return "private", nil
}

// UpdateFeatured reads the featured notes of an account of another instance
// and writes them into the database of the instance as the notes that the
// account pins.
//
// The upstream backend resolves the collection of the featured notes of the
// account, and it reads the notes of the kind `Note` out of the items of it,
// and it writes the first five of them into the table of the pinned notes
// under the account, after it took the ones the account held there already
// out. The identifier of every pin is made under the moment of the one
// before it, so that the order of the collection stays the order of the
// pins of the account.
//
// The upstream backend takes a failure of the reading as a failure of the
// reading alone, and the account that the collection belongs to keeps the
// account that it is: the caller of the reading logs the failure and holds
// the account it read.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:703
func (s *PersonService) UpdateFeatured(ctx context.Context, userID string, resolver Resolver) error {
	if s.Accounts == nil {
		return newAPError("updateFeatured: the store of the accounts is missing")
	}
	if s.Notes == nil {
		return newAPError("updateFeatured: the service of the notes is missing")
	}

	account, err := s.Accounts.FindPersonByID(ctx, userID)
	if err != nil {
		return err
	}

	// Only the account of another instance holds the collection of the
	// featured notes of it in a document, and the account without the
	// address of the collection holds no note that the instance may pin.
	if account == nil || account.Host == "" || account.Featured == nil || *account.Featured == "" {
		return nil
	}

	featuredHost, err := punyHostOf(*account.Featured)
	if err != nil || featuredHost != punyHostName(account.Host) {
		return nil
	}

	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return newAPError("updateFeatured: the resolver is missing")
	}

	collection, err := resolver.ResolveCollection(ctx, *account.Featured)
	if err != nil {
		return err
	}

	// The upstream backend reads the field that belongs to the kind of the
	// collection: an `OrderedCollection` holds its items in `orderedItems`,
	// while a `Collection` holds them in `items`.
	var items APObject
	if IsCollection(collection) {
		items = collection["items"]
	} else {
		items = collection["orderedItems"]
	}

	// The upstream backend reads the notes out of the items of the
	// collection until the first five of the kind `Note` are in, and the
	// items of another kind stand between them. The port reads the items
	// in the order of the collection, and it stops the reading when the
	// five notes are in, because the notes behind the fifth one are held
	// by the account the same way the ones in front of it are. It also
	// resolves at most ten items, so that a collection of other objects
	// cannot keep the reader busy.
	notes := make([]string, 0, FeaturedNotesLimit)
	resolvedItems := 0
	for _, item := range toArrayAP(items) {
		if len(notes) == FeaturedNotesLimit || resolvedItems == 10 {
			break
		}

		resolvedItems++
		resolved, err := resolver.Resolve(ctx, item)
		if err != nil {
			return err
		}
		if kind, _ := APType(resolved); kind != "Note" {
			continue
		}

		note, err := s.Notes.ResolveNote(ctx, resolved, resolver)
		if err != nil {
			return err
		}
		if note == nil {
			continue
		}
		notes = append(notes, note.ID)
	}

	return s.Accounts.UpdatePersonFeatured(ctx, userID, notes)
}

// IsURILocal reports whether the address lies on the instance of the port.
//
// The upstream backend tells the addresses of the instance apart by the name
// of the host of them.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *PersonService) IsURILocal(uri string) bool {
	host, err := s.punyHost(uri)
	if err != nil {
		return false
	}
	return host == s.punyHostOf(s.Host)
}

// punyHost returns the name of the host of an address.
//
// The upstream backend reads the name of the host out of the address with the
// class `URL` of the runtime of Node, and it writes it in the punycode.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *PersonService) punyHost(uri string) (string, error) {
	parsed, err := parseAPURL(uri)
	if err != nil {
		return "", err
	}

	return s.punyHostOf(parsed.host), nil
}

// punyHostOrEmpty returns the name of the host of an address, and the empty
// text when the address holds no host.
//
// The upstream backend reads the name of the host of an address with the
// class `URL` of the runtime of Node, and it throws when the address holds
// no host, and the port reads the empty text in that place.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *PersonService) punyHostOrEmpty(uri string) string {
	host, err := s.punyHost(uri)
	if err != nil {
		return ""
	}
	return host
}

// punyHostOf writes the name of a host in the punycode.
//
// The upstream backend writes the name of the host in the punycode with the
// function `domainToASCII` of the library of the standard of the names of the
// domains.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *PersonService) punyHostOf(host string) string {
	return punyHostName(host)
}

// HTMLToMFM turns the HTML of the description of an account into the markup
// of Misskey.
//
// The upstream backend turns it with the service `ApMfmService`, which asks
// the service `MfmService` of it to do the work.
//
// The port asks the caller for the conversion, because the markup of the
// description of an account is turned into the HTML of it by the same rules
// that turn the markup of a note into the HTML of it.
//
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
func (s *PersonService) HTMLToMFM(html string, tags APObject) string {
	if s.MFM == nil {
		return html
	}
	return s.MFM.HTMLToMFM(html, tags)
}

// validActorUsername reports whether the name of an account of another
// instance is of a shape that the instance accepts.
//
// The upstream backend accepts the name when it starts with a word character,
// when it ends with one, and when it holds nothing else than word characters,
// dashes and dots in between.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func validActorUsername(username string) bool {
	if len(username) == 0 || len(username) > 128 {
		return false
	}

	for i, ch := range username {
		switch {
		case ch == '_' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9':
		case ch == '-' || ch == '.':
			if i == 0 || i == len(username)-1 {
				return false
			}
		default:
			return false
		}
	}

	return true
}

// personUsername reads the name of an account of another instance.
func personUsername(person IObject) string {
	username, _ := person["preferredUsername"].(string)
	return username
}

// personInbox reads the address of the inbox of an account of another
// instance.
func personInbox(person IObject) string {
	inbox, _ := person["inbox"].(string)
	return inbox
}

// personSharedInbox reads the address of the shared inbox of an account of
// another instance.
//
// The upstream backend reads it out of the field `sharedInbox` of the
// document of the account, and out of the field `sharedInbox` of the field
// `endpoints` of it when the first one holds nothing.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func personSharedInbox(person IObject) *string {
	if sharedInbox, ok := person["sharedInbox"].(string); ok && sharedInbox != "" {
		return pointerOf(sharedInbox)
	}
	if endpoints, ok := person["endpoints"].(map[string]any); ok {
		if sharedInbox, ok := endpoints["sharedInbox"].(string); ok && sharedInbox != "" {
			return pointerOf(sharedInbox)
		}
	}
	return nil
}

// personFollowersURI reads the address of the collection of the followers of
// an account of another instance.
func personFollowersURI(person IObject) *string {
	value, ok := person["followers"]
	if !ok || value == nil {
		return nil
	}

	uri, err := APID(value)
	if err != nil || uri == "" {
		return nil
	}
	return pointerOf(uri)
}

// personFeatured reads the address of the collection of the featured notes of
// an account of another instance.
func personFeatured(person IObject) *string {
	value, ok := person["featured"]
	if !ok || value == nil {
		return nil
	}

	uri, err := APID(value)
	if err != nil || uri == "" {
		return nil
	}
	return pointerOf(uri)
}

// personName reads the name of an account of another instance.
func personName(person IObject) *string {
	name, ok := person["name"].(string)
	if !ok || name == "" {
		return nil
	}
	return pointerOf(name)
}

// personManuallyApprovesFollowers reads whether the accounts that follow an
// account of another instance have to be accepted by it.
//
// The upstream backend writes the field of the document of the account into
// the column of the instance, and the field of the document that holds
// nothing leaves the column of the instance empty.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func personManuallyApprovesFollowers(person IObject) bool {
	return truthyOf(person["manuallyApprovesFollowers"])
}

// personDiscoverable reads whether an account of another instance shows up in
// the pages of the instance that hold the accounts.
//
// The upstream backend writes the field of the document of the account into
// the column of the instance, and the field of the document that holds
// nothing leaves the column of the instance at the truth that the column of
// it holds by itself.
//
// The port reads the field of the document as the truth of it, and it holds
// nothing when the document of the account holds nothing about it.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func personDiscoverable(person IObject) *bool {
	value, ok := person["discoverable"]
	if !ok || value == nil {
		return nil
	}

	explorable := truthyOf(value)
	return &explorable
}

// personMovedTo reads the address of the account that an account of another
// instance moved to.
func personMovedTo(person IObject) *string {
	movedTo, ok := person["movedTo"].(string)
	if !ok || movedTo == "" {
		return nil
	}
	return pointerOf(movedTo)
}

// personAlsoKnownAs reads the other addresses of an account of another
// instance.
//
// The upstream backend reads the addresses out of the field `alsoKnownAs` of
// the document of the account, and it reads the list of them whether the
// field holds one address or a list of them.
//
// Source: packages/backend/src/misc/prelude/array.ts
func personAlsoKnownAs(person IObject) []string {
	value, ok := person["alsoKnownAs"]
	if !ok || value == nil {
		return nil
	}

	out := make([]string, 0)
	for _, item := range toArrayAP(value) {
		if address, ok := item.(string); ok {
			out = append(out, address)
		}
	}
	return out
}

// personImage reads the address of a picture of an account of another
// instance out of the field `icon` or `image` of the document of it, and it
// tells whether the field answered.
//
// The upstream backend hands the picture to the service `ApImageService` and
// keeps the address of the copy of it in the drive of the instance. The port
// keeps the address of the picture on the instance of it, and it refuses an
// address that is not the address of a safe connection, the way the upstream
// backend refuses the documents of the pictures of it.
//
// The field of the picture may be a list of them, and the first picture that
// holds an address is taken, the way the upstream backend takes it.
//
// The field that holds no picture at all, or a picture that holds no
// address, answers that the account takes the picture it held away, and the
// field that names a picture the instance cannot read answers nothing: the
// upstream backend keeps the picture the account held when the reading of
// the picture of the document fails, and it takes the picture away only when
// the document names none.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:258
func personImage(value APObject) (*string, bool) {
	// The upstream backend takes the first entry of a list that holds a
	// truthy address, and it does not go on to the next entry when that
	// address cannot be read as a picture.
	image := value
	if list, ok := value.([]any); ok {
		image = nil
		for _, item := range list {
			if object, ok := item.(map[string]any); ok && isTruthy(object["url"]) {
				image = object
				break
			}
		}
	}

	object, ok := image.(map[string]any)
	if !ok {
		// A field that holds nothing names no picture, and the account takes
		// the picture it held away. A field that holds something else names
		// no picture the instance can read either, but it does not answer.
		return nil, image == nil
	}
	address, ok := object["url"].(string)
	if !ok {
		// An address that is not there takes the picture away, and an address
		// that is not a text names no picture the instance can read.
		return nil, object["url"] == nil
	}
	if address == "" || !checkHTTPS(address) {
		return nil, false
	}
	return pointerOf(address), true
}

// personInt32 reads a number of the document of an account of another
// instance.
//
// The upstream backend hands the value of the document to the database of the
// instance, and the database reads a number and a text that names a number
// alike, and it refuses a value that does not name a number. The port reads
// the values that the database would have read, and it refuses the others,
// because a moment that is not a number names no moment, and the refusal of
// the field must not stop the reading of the account.
func personInt32(value APObject) *int32 {
	switch typed := value.(type) {
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != math.Trunc(typed) || typed < math.MinInt32 || typed > math.MaxInt32 {
			return nil
		}
		number := int32(typed)
		return &number
	case string:
		number, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 32)
		if err != nil {
			return nil
		}
		return pointerOf(int32(number))
	case int32:
		return &typed
	case int:
		if typed < math.MinInt32 || typed > math.MaxInt32 {
			return nil
		}
		number := int32(typed)
		return &number
	}
	return nil
}

// personBirthday reads the day of the birth of an account of another
// instance.
//
// The upstream backend reads it out of the field `vcard:bday` of the
// document of the account, and it keeps the date out of it when the field
// holds nothing that looks like a date.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func personBirthday(person IObject) *string {
	value, ok := person["vcard:bday"].(string)
	if !ok {
		return nil
	}

	// The upstream backend anchors the date at the beginning of the field,
	// so a date that follows other text names no birthday.
	if len(value) >= 10 && validBirthday(value[:10]) {
		return pointerOf(value[:10])
	}

	return nil
}

// validBirthday reports whether the text is a date of the form
// `YYYY-MM-DD`.
func validBirthday(text string) bool {
	if len(text) != 10 {
		return false
	}
	if text[4] != '-' || text[7] != '-' {
		return false
	}

	for i, ch := range text {
		if i == 4 || i == 7 {
			continue
		}
		if ch < '0' || ch > '9' {
			return false
		}
	}

	return true
}

// personLocation reads the place of an account of another instance.
func personLocation(person IObject) *string {
	location, ok := person["vcard:Address"].(string)
	if !ok || location == "" {
		return nil
	}
	return pointerOf(location)
}

// truthyOf reports whether the value of a field of a document of the
// federation is a truth.
//
// The runtime of Node tells the values that are a truth from the values that
// are not, and the values that are not a truth are the false word, the zero,
// the empty text, the empty list and the nothing.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func truthyOf(value APObject) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		return typed != ""
	case float64:
		return typed != 0
	case int:
		return typed != 0
	case int32:
		return typed != 0
	case int64:
		return typed != 0
	case []any:
		return typed != nil
	case map[string]any:
		return typed != nil
	}
	return true
}

// isDuplicateKeyError reports whether the failure of the database of the
// instance is the refusal of a row that is there already.
//
// The upstream backend tells the refusal of a row that is there already from
// the other failures of the database of the instance by the code of the
// failure, which is the code of the uniqueness of the database.
//
// Source: packages/backend/src/misc/is-duplicate-key-value-error.ts
func isDuplicateKeyError(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

// pointerOf returns the address of a value.
func pointerOf[T any](value T) *T {
	return &value
}

// momentOf returns the moment a column holds, and nothing when the column
// holds none.
//
// The rows of the tree hold their moments in the type of the driver, and the
// documents of the network hold them as the moments of the language, which
// are nothing when they are not there.
func momentOf(column pgtype.Timestamptz) *time.Time {
	if !column.Valid {
		return nil
	}
	moment := column.Time
	return &moment
}

// momentAt returns the moment a caller names, and nothing when the caller
// names none.
//
// The rows of the tree hold their moments in the type of the driver, and a
// column that holds no moment is a column that holds nothing.
func momentAt(moment *time.Time) pgtype.Timestamptz {
	if moment == nil {
		return pgtype.Timestamptz{}
	}
	return sqlc.At(*moment)
}
