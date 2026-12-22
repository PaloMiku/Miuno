/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/keyword"
)

// The reasons a note of another instance cannot be read.
//
// The upstream backend throws an error with the text of them, and the port
// throws the same error with the same text, so that a caller of the port and
// a caller of the upstream backend refuse the same documents.
var (
	// ErrCannotResolveLocalNote is returned when the port is asked to fetch
	// a note of the instance of the port from another instance.
	ErrCannotResolveLocalNote = errors.New("cannot resolve local note")

	// ErrRefusingToCreateNoteWithoutID is returned when the document of a
	// note of another instance holds no identifier.
	ErrRefusingToCreateNoteWithoutID = errors.New("refusing to create note without id")
)

// RemoteNote is a note of another instance.
//
// The upstream backend reads the notes of the other instances out of the table
// of the notes of the instance, and it holds them as the model `MiNote`.
//
// The port holds the fields of the note of another instance that the models
// of the federation need, and it leaves the rest of the model to the caller
// of the port.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type RemoteNote struct {
	// ID is the identifier of the note in the database of the instance.
	ID string

	// UserID is the identifier of the account that wrote the note.
	UserID string

	// URI is the address of the note.
	URI string

	// URL is the address the note is read at.
	URL *string

	// Text is the markup of the note.
	Text *string

	// Name is the name of the note, which is the choice of a question that
	// the note answers.
	Name *string

	// CW is the topic of the note.
	CW *string

	// Published is the moment of the creation of the note, as the other
	// instance wrote it.
	Published string

	// CreatedAt is the moment of the creation of the note, in the zone of
	// the Greenwich.
	//
	// The upstream backend writes the moment of the creation of the note
	// into the identifier of the note, and the moment of the document of the
	// note is the moment of the creation of it.
	CreatedAt *time.Time

	// UserHost is the instance the author of the note lives on, and it is
	// nothing when the author lives on the instance of the port.
	UserHost *string

	// Visibility tells who may read the note.
	Visibility string

	// VisibleUserIDs are the identifiers of the accounts that may read a
	// note that is only for the accounts that it names.
	//
	// The upstream backend writes them into the column `visibleUserIds` of
	// the note, and the client of the instance reads the note only for the
	// accounts of them.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	VisibleUserIDs []string

	// ReplyID is the identifier of the note that the note answers.
	ReplyID *string

	// ReplyUserID is the identifier of the account that wrote the note the
	// note answers.
	//
	// The upstream backend writes it into the column `replyUserId` of the
	// note, so that a query may filter the notes of an account out without
	// joining the table of the notes.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	ReplyUserID *string

	// ReplyUserHost is the instance the account that wrote the note the note
	// answers lives on.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	ReplyUserHost *string

	// RenoteID is the identifier of the note that the note quotes.
	RenoteID *string

	// RenoteUserID is the identifier of the account that wrote the note the
	// note quotes.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	RenoteUserID *string

	// RenoteUserHost is the instance the account that wrote the note the
	// note quotes lives on.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	RenoteUserHost *string

	// Tags are the topics of the note.
	Tags []string

	// Mentions are the identifiers of the accounts that the note mentions.
	Mentions []string

	// MentionHrefs are the addresses of the mentions of the note, as the
	// document of the note holds them.
	//
	// The upstream backend counts the mentions of the note with them, and it
	// keeps the count of them even when the instance of the port does not
	// know the account of one of them yet.
	//
	// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
	MentionHrefs []string

	// MentionRawCount is the number of the mentions of the note, counted
	// before the mentions that repeat are removed.
	//
	// The upstream backend counts the mentions of the note twice, and it
	// takes the larger of the two counts, because the mentions of the
	// document of the note may name an account that the instance of the
	// port does not know yet.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	MentionRawCount int

	// Emojis are the names of the emojis of the note.
	Emojis []string

	// FileIDs are the identifiers of the files of the note.
	FileIDs []string

	// AttachedFileTypes are the kinds of the contents of the files of the
	// note, in the order of the files of it.
	//
	// The upstream backend writes the kinds of the contents of the files
	// into the column `attachedFileTypes` of the note, so that a query may
	// filter on them without joining the table of the files.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	AttachedFileTypes []string

	// HasPoll tells that the note holds a question.
	HasPoll bool

	// Poll is the question of the note.
	Poll *RemotePoll

	// MentionedRemoteUsers are the accounts of the other instances that the
	// note mentions.
	MentionedRemoteUsers []RemoteUser
}

// NoteStore reads and writes the notes of the other instances.
//
// The upstream backend reads and writes the notes of the other instances with
// the repositories of the notes, the questions and the users of the
// instance.
//
// The port declares the store as an interface, because the upstream backend
// holds three repositories and the port holds one store with the queries of
// all of them in it, and because the port and the upstream backend reach
// into the database of the instance in different ways.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type NoteStore interface {
	// FindNoteByURI returns the note of the instance that the address
	// names, and nothing when the instance holds no such note.
	FindNoteByURI(ctx context.Context, uri string) (*RemoteNote, error)

	// FindNoteByID returns the note of the instance with the identifier,
	// and nothing when the instance holds no such note. The row of a note
	// of the instance holds no address, so the notes of the instance are
	// looked up by the identifier, the way the upstream backend reads them
	// out of the repository of the notes (`getNoteFromApId`).
	FindNoteByID(ctx context.Context, id string) (*RemoteNote, error)

	// InsertNote writes the note of another instance into the database of
	// the instance.
	InsertNote(ctx context.Context, note RemoteNote) error
}

// PollStore reads and writes the questions of the notes of the other
// instances.
//
// The upstream backend reads and writes them with the repositories of the
// questions and of the notes and of the users of the instance.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
type PollStore interface {
	// FindNoteByURI returns the note of the instance that the address
	// names.
	FindNoteByURI(ctx context.Context, uri string) (*RemoteNote, error)

	// FindPollByNoteID returns the question of the note with the
	// identifier.
	FindPollByNoteID(ctx context.Context, noteID string) (*RemotePoll, error)

	// FindUserByID returns the account of the instance with the
	// identifier.
	FindUserByID(ctx context.Context, id string) (*RemoteAccount, error)

	// UpdatePollVotes writes the counts of the votes of a question into the
	// database of the instance.
	UpdatePollVotes(ctx context.Context, noteID string, votes []int) error
}

// AudienceParser reads the audience of a note of another instance.
//
// The upstream backend reads it with the service `ApAudienceService`, which
// reads the fields `to` and `cc` of the document of the note and tells the
// visibility of the note out of them.
//
// The port declares the parser as an interface, because the service of the
// upstream backend and the service of the port reach into the database of the
// instance in different ways. The wave that ports the service of the
// upstream backend fills this interface in.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
type AudienceParser interface {
	// ParseAudience returns the visibility of the note and the accounts
	// that may read it.
	ParseAudience(ctx context.Context, actor *RemoteAccount, to APObject, cc APObject, resolver Resolver) (Audience, error)
}

// Audience is the audience of a note of another instance.
//
// The upstream backend holds it as the type `AudienceInfo`, and it holds the
// visibility of the note and the accounts that may read it.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
type Audience struct {
	// UserHost is the instance the author of the note lives on, and it is
	// nothing when the author lives on the instance of the port.
	UserHost *string

	// Visibility tells who may read the note.
	Visibility string

	// MentionedUsers are the accounts that the note mentions.
	MentionedUsers []RemoteAccount

	// VisibleUsers are the accounts that may read a note that is only for
	// the accounts that it names.
	VisibleUsers []RemoteAccount
}

// MFMService turns the HTML of the markup of a note into the markup of
// Misskey.
//
// The upstream backend turns it with the service `ApMfmService`, which asks
// the service `MfmService` of it to do the work.
//
// The port declares the service as an interface, because the markup of a note
// is turned into the HTML of it by the same rules that turn the markup of a
// note into the markup of Misskey, and because the port asks the caller for
// the parts that it needs instead.
//
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
type MFMService interface {
	// HTMLToMFM turns the HTML of a text into the markup of Misskey.
	HTMLToMFM(html string, tags APObject) string
}

// NoteService reads and writes the notes of the other instances.
//
// The upstream backend reads the notes of the other instances with the
// service `ApNoteService`, which validates the document of the note, reads
// the markup of it, and writes the note into the database of the instance.
//
// The port declares the parts of the upstream backend that the service of it
// needs as interfaces, because the upstream backend holds one service with
// all of them in it, and because the port and the upstream backend reach into
// the database of the instance in different ways.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type NoteService struct {
	// Host is the name of the host of the instance of the port.
	Host string

	// Resolver reads the documents of the federation out of the instances
	// of the other networks.
	//
	// The upstream backend reads them with the service
	// `ApResolverService`.
	Resolver Resolver

	// Notes reads and writes the notes of the other instances.
	//
	// The upstream backend reads and writes them with the repositories of
	// the notes of the instance.
	Notes NoteStore

	// Persons reads and writes the accounts of the other instances.
	//
	// The upstream backend reads and writes them with the service
	// `ApPersonService`.
	Persons PersonResolver

	// Audience reads the audience of a note of another instance.
	//
	// The upstream backend reads it with the service `ApAudienceService`.
	Audience AudienceParser

	// Mentions reads the accounts that a note mentions.
	//
	// The upstream backend reads them with the service `ApMentionService`.
	Mentions *MentionService

	// Images reads the files of the notes of the other instances.
	//
	// The upstream backend reads them with the service `ApImageService`.
	Images *ImageService

	// Questions reads the questions of the notes of the other instances.
	//
	// The upstream backend reads them with the service `ApQuestionService`.
	Questions *QuestionService

	// MFM turns the HTML of the markup of a note into the markup of
	// Misskey.
	//
	// The upstream backend turns it with the service `ApMfmService`.
	MFM MFMService

	// ProhibitedWords are the words that the instance forbids in the notes
	// of the other instances.
	//
	// The upstream backend holds the words in the settings of the instance,
	// and it refuses the note of another instance that holds one of them.
	ProhibitedWords []string

	// Votes votes for the choice of a question of another instance.
	//
	// The upstream backend votes for the choice with the service
	// `PollService` of it.
	Votes PollVoter

	// Polls reads the questions of the notes of the other instances.
	//
	// The upstream backend reads them with the repository of the questions
	// of the instance.
	Polls PollReader

	// Emojis writes the custom emojis of the other instances into the
	// database of the instance.
	//
	// The upstream backend writes them with the repository of the emojis of
	// the instance. The port takes the store from the outside, and an
	// instance that holds no store reads the emojis of the documents
	// without keeping them.
	//
	// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
	Emojis EmojiStore
}

// PollReader reads the questions of the notes of the other instances.
//
// The upstream backend reads them with the repository of the questions of the
// instance.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type PollReader interface {
	// FindPollByNoteID returns the question of the note with the
	// identifier, and nothing when the instance holds no such question.
	FindPollByNoteID(ctx context.Context, noteID string) (*RemotePoll, error)
}

// PollVoter votes for the choice of a question of another instance.
//
// The upstream backend votes for the choice of a question with the service
// `PollService`, which writes the vote into the database of the instance and
// delivers it to the accounts that follow the question.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type PollVoter interface {
	// Vote writes the vote of the account for the choice of the question.
	Vote(ctx context.Context, actor *RemoteAccount, poll *RemotePoll, note RemoteNote, choice int) error
}

// EmojiStore reads and writes the custom emojis of the other instances.
//
// The upstream backend reads and writes them with the repository of the
// emojis of the instance.
//
// The port declares the store as an interface, because the upstream backend
// holds one repository and the port and the upstream backend reach into the
// database of the instance in different ways.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type EmojiStore interface {
	// FindEmojiByHostAndName returns the emojis of one host that the
	// instance holds under the names, and it holds nothing for a name the
	// instance does not know yet.
	FindEmojisByHostAndName(ctx context.Context, host string, names []string) (map[string]*RemoteEmoji, error)

	// InsertEmoji writes the emoji of another instance into the database of
	// the instance.
	InsertEmoji(ctx context.Context, host string, emoji RemoteEmoji) error

	// UpdateEmoji writes the changes of the emoji of another instance into
	// the database of the instance.
	UpdateEmoji(ctx context.Context, host string, emoji RemoteEmoji) error
}

// RemoteEmoji is the emoji that the document of a note or of an account of
// another instance holds.
//
// The upstream backend holds it as a row of the table of the emojis, and the
// port holds the parts of the row that the documents of the federation name.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type RemoteEmoji struct {
	// ID is the identifier of the row of the emoji in the database of the
	// instance.
	ID string

	// Name is the name of the emoji, without the marks that stand for it.
	Name string

	// URI is the identifier of the emoji on the instance of it, and it is
	// nothing when the document of the emoji holds none, or when the
	// document of it names the nothing that is there on purpose.
	URI *string

	// URINamed reports that the document of the emoji named the identifier
	// of it. A document that names nothing lets the row of the instance
	// hold the identifier it already holds, and a document that names the
	// nothing that is there lets the row hold nothing.
	URINamed bool

	// OriginalURL is the address of the picture of the emoji.
	OriginalURL string

	// PublicURL is the address the emoji is shown at.
	PublicURL string

	// Updated is the moment of the last change of the emoji, the way the
	// document of it names it.
	Updated string

	// UpdatedAt is the moment of the last change of the emoji that the row
	// of it holds, and it is nothing when the row holds none.
	UpdatedAt *time.Time

	// License is the license of the emoji, and it is nothing when the
	// document of it names none.
	License *string
}

// ValidateNote checks the document of a note of another instance.
//
// The upstream backend refuses the document of a note of another instance when
// it is of another kind, when the identifier of it lies on another host, when
// the account that wrote it lives on another host, when the moment of the
// creation of it is of no shape, and when the account that wrote it is not
// the account that sent the note.
//
// The upstream backend returns the error instead of throwing it, and the port
// does the same.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *NoteService) ValidateNote(object IObject, uri string, actor *RemoteAccount) error {
	expectHost, err := punyHostOf(uri)
	if err != nil {
		return newAPError("invalid Note: invalid object type undefined")
	}

	kind, ok := APType(object)
	if !ok {
		return newAPError("invalid Note: invalid object type undefined")
	}
	if !contains(ValidPost, kind) {
		return newAPError("invalid Note: invalid object type %s", kind)
	}

	if id, ok := object["id"].(string); ok && id != "" {
		idHost, err := punyHostOf(id)
		if err != nil {
			return newAPError("invalid Note: id has different host. expected: %s, actual: %v", expectHost, err)
		}
		if idHost != expectHost {
			return newAPError("invalid Note: id has different host. expected: %s, actual: %s", expectHost, idHost)
		}
	}

	if attributedTo, ok := object["attributedTo"]; ok && attributedTo != nil {
		actualHost, err := punyHostOf(mustOneAPID(attributedTo))
		if err != nil {
			return newAPError("invalid Note: attributedTo has different host. expected: %s, actual: %v", expectHost, err)
		}
		if actualHost != expectHost {
			return newAPError("invalid Note: attributedTo has different host. expected: %s, actual: %s", expectHost, actualHost)
		}
	}

	if moment, state := APMoment(object["published"]); state == APMomentUnreadable || (state == APMomentValid && !isSafeTime(moment)) {
		return newAPError("invalid Note: published timestamp is malformed")
	}

	if actor != nil {
		attribution := actor.URI
		if attributedTo, ok := object["attributedTo"]; ok && attributedTo != nil {
			attribution = mustOneAPID(attributedTo)
		}
		if attribution != actor.URI {
			return newAPError("invalid Note: attribution does not match the actor that send it. attribution: %s, actor: %s", attribution, actor.URI)
		}
	}

	return nil
}

// isSafeTime reports whether the moment is of a shape that the instance
// accepts.
//
// The upstream backend refuses the moment that lies before the year two
// thousand, because the identifiers of the instance of it hold the moment
// of the creation of a note in them, and the identifiers of the upstream
// backend start at the year two thousand.
//
// Source: packages/backend/src/misc/id/aid.ts
func isSafeTime(moment time.Time) bool {
	return moment.UnixMilli() > 946684800000
}

// FetchNote returns the note of the instance that the address names.
//
// The upstream backend reads it out of the database of the instance with the
// service `ApDbResolverService`.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *NoteService) FetchNote(ctx context.Context, object APObject) (*RemoteNote, error) {
	if s.Notes == nil {
		return nil, newAPError("fetchNote: the store of the notes is missing")
	}

	uri := ""
	if text, ok := object.(string); ok {
		uri = text
	} else if value, ok := object.(map[string]any); ok {
		uri, _ = value["id"].(string)
	}
	if uri == "" {
		return nil, nil
	}

	// The upstream backend reads the note out of the database of the
	// instance with the service `ApDbResolverService` (`getNoteFromApId`),
	// which looks the note of the instance up by the identifier of it: the
	// row of a note of the instance holds no address, so a question of an
	// address of the instance asks the table by the identifier.
	if s.isURILocal(uri) {
		if id, err := localNoteID(uri); err == nil {
			return s.Notes.FindNoteByID(ctx, id)
		}
		return nil, nil
	}

	return s.Notes.FindNoteByURI(ctx, uri)
}

// localNoteID reads the identifier of a note of the instance out of the
// address of it.
//
// The path of the address of a note of the instance is `/notes/<id>`, the way
// the upstream backend writes it (`parseUri` of the
// ApDbResolverService).
func localNoteID(uri string) (string, error) {
	parsed, err := url.Parse(uri)
	if err != nil {
		return "", err
	}
	parts := strings.Split(strings.TrimPrefix(parsed.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "notes" || parts[1] == "" {
		return "", newAPError("the address of a note of the instance is of no shape: %s", uri)
	}
	return parts[1], nil
}

// ReadNoteDocument reads the note of another instance out of the document of
// it.
//
// The upstream backend reads the markup of the note, the topic of it, the
// topics of it and the mentions of it out of the document of the note, and it
// writes the note into the database of the instance.
//
// The port takes the document that the resolver gave it, so that the rules of
// the note can be checked on their own.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *NoteService) ReadNoteDocument(_ context.Context, object IObject, uri string, actor *RemoteAccount) (*RemoteNote, error) {
	if err := s.ValidateNote(object, uri, actor); err != nil {
		return nil, err
	}

	noteID, _ := object["id"].(string)
	if noteID == "" {
		return nil, ErrRefusingToCreateNoteWithoutID
	}

	if !checkHTTPS(noteID) {
		return nil, newAPError("unexpected schema of note.id: %s", noteID)
	}

	url, _ := OneAPHrefNullable(object["url"])
	if url != "" && !checkHTTPS(url) {
		return nil, newAPError("unexpected schema of note url: %s", url)
	}

	// 投稿者をフェッチ
	attributedTo, ok := object["attributedTo"]
	if !ok || attributedTo == nil {
		return nil, newAPError("invalid note.attributedTo: %v", attributedTo)
	}

	mentionObjects := ExtractApMentionObjects(object["tag"])
	mentionRawCount := len(uniqueAP(hrefsOf(mentionObjects)))

	hashtags := ExtractApHashtags(object["tag"])

	// The upstream backend keeps the topic of the note when the note holds
	// one, and it clears it when the topic of the note is the empty text.
	var cw *string
	if summary, ok := object["summary"].(string); ok && summary != "" {
		cw = pointerOf(summary)
	}

	// テキストのパース
	var text *string
	if source, ok := object["source"].(map[string]any); ok {
		if mediaType, ok := source["mediaType"].(string); ok && mediaType == "text/x.misskeymarkdown" {
			if content, ok := source["content"].(string); ok {
				text = pointerOf(content)
			}
		}
	}
	if text == nil {
		if content, named := object["_misskey_content"]; named {
			contentText, ok := content.(string)
			if ok {
				text = pointerOf(contentText)
			} else if content != nil {
				return nil, newAPError("invalid Note: _misskey_content")
			}
			// The field that holds the nothing that is there names no text
			// of its own, and it ends the reading of the text: the content
			// of the HTML does not answer for the field that is there.
		} else if content, ok := object["content"].(string); ok {
			text = pointerOf(s.HTMLToMFM(content, object["tag"]))
		}
	}

	note := RemoteNote{
		URI:             noteID,
		Text:            text,
		CW:              cw,
		Tags:            hashtags,
		MentionRawCount: mentionRawCount,
		MentionHrefs:    hrefsOf(mentionObjects),
	}

	if url != "" {
		note.URL = pointerOf(url)
	}

	if name, ok := object["name"].(string); ok && name != "" {
		note.Name = pointerOf(name)
	}

	// The upstream backend writes the moment of the creation of the note
	// into the note as the class `Date` of the runtime of Node writes it, and
	// the class of it writes the moment in the zone of the Greenwich.
	if moment, state := APMoment(object["published"]); state == APMomentValid {
		note.Published = moment.Format("2006-01-02T15:04:05.000Z")
		note.CreatedAt = &moment
	}

	return &note, nil
}

// HTMLToMFM turns the HTML of the markup of a note into the markup of
// Misskey.
//
// The upstream backend turns it with the service `ApMfmService`.
//
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
func (s *NoteService) HTMLToMFM(html string, tags APObject) string {
	if s.MFM == nil {
		return html
	}
	return s.MFM.HTMLToMFM(html, tags)
}

// CreateNote writes the note of another instance into the database of the
// instance.
//
// The upstream backend resolves the document of the note, it checks the
// document of it, it reads the markup of it, it reads the files of it and the
// question of it, and it writes the note into the database of the instance.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *NoteService) CreateNote(ctx context.Context, value APObject, actor *RemoteAccount, resolver Resolver, history map[string]bool) (*RemoteNote, error) {
	if s.Resolver == nil {
		return nil, newAPError("createNote: the resolver is missing")
	}
	if resolver == nil {
		resolver = s.Resolver
	}
	if history == nil {
		history = map[string]bool{}
	}

	// The addresses that the chain of the resolution read are written into
	// the history of the chain, and an address that the history holds is
	// refused: a note that answers a note that answers it would be read for
	// good, because neither of the two is written into the database of the
	// instance before the chain ends.
	//
	// The upstream backend holds the history in the resolver that the chain
	// of the resolution shares
	// (packages/backend/src/core/activitypub/ApResolverService.ts), and the
	// port holds it in the value that the chain of the note carries, because
	// the resolver of the port serves every chain of the instance. The
	// resolvers of the other callers of the service read the documents their
	// own way, and the chain of the note asks the history of them only when
	// they carry one.
	object, err := resolveWithHistory(ctx, resolver, value, history)
	if err != nil {
		return nil, err
	}
	if object == nil {
		return nil, newAPError("createNote: the resolver returned nothing")
	}

	entryURI := ""
	if text, ok := value.(string); ok {
		entryURI = text
	} else if entry, ok := object["id"].(string); ok {
		entryURI = entry
	}

	note, err := s.ReadNoteDocument(ctx, object, entryURI, actor)
	if err != nil {
		return nil, err
	}

	uri := mustOneAPID(object["attributedTo"])

	// ローカルで投稿者を検索し、もし凍結されていたらスキップ
	if actor == nil && s.Persons != nil {
		actor, err = s.Persons.ResolvePerson(ctx, uri, resolver)
		if err != nil {
			return nil, err
		}
	}
	if actor != nil && actor.IsSuspended {
		return nil, newAPError("actor has been suspended")
	}

	var mentions []RemoteAccount
	if s.Mentions != nil {
		mentions, err = s.Mentions.ExtractApMentions(ctx, object["tag"], resolver)
		if err != nil {
			return nil, err
		}
	}

	var poll *RemotePoll
	if s.Questions != nil {
		poll, err = s.Questions.ExtractPollFromQuestion(ctx, object, resolver)
		if err != nil {
			if errors.Is(err, ErrUnreadableQuestionMoment) {
				return nil, err
			}
			poll = nil
		}
	}

	// 解決した投稿者が凍結されていたらスキップ
	if actor == nil && s.Persons != nil {
		actor, err = s.Persons.ResolvePerson(ctx, uri, resolver)
		if err != nil {
			return nil, err
		}
	}
	if actor == nil {
		return nil, newAPError("createNote: the author of the note is unknown")
	}
	if actor.IsSuspended {
		return nil, newAPError("actor has been suspended")
	}

	// The upstream backend checks the words that the instance forbids before
	// it writes the account of the author of the note into the database of
	// the instance, because the note of another instance holds the words of
	// the account of the author of it.
	if s.hasProhibitedWords(note, poll) {
		return nil, newAPError("Note contains prohibited words")
	}

	note.UserID = actor.ID
	note.HasPoll = poll != nil
	note.Poll = poll
	note.MentionedRemoteUsers = mentionedRemoteUsersOf(mentions)

	// The instance the author of the note lives on is written into the row
	// of the note, the way the upstream backend writes `user.host` into the
	// column `userHost` of it. The queries of the local timeline and of the
	// search of the instance filter the notes of the other instances out
	// with the column, so a note that holds no host there is read as a note
	// of the instance.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	if actor.Host != "" {
		note.UserHost = pointerOf(actor.Host)
	}

	audience := Audience{Visibility: "public"}
	if s.Audience != nil {
		audience, err = s.Audience.ParseAudience(ctx, actor, object["to"], object["cc"], resolver)
		if err != nil {
			return nil, err
		}
	}

	visibility := audience.Visibility
	visibleUsers := audience.VisibleUsers

	// Audience (to, cc) が指定されてなかった場合
	if visibility == "specified" && len(visibleUsers) == 0 {
		if _, ok := value.(string); ok {
			// こちらから匿名GET出来たものならばpublic
			visibility = "public"
		}
	}
	note.Visibility = visibility

	// The upstream backend writes the accounts of the audience of a note
	// that is only for the accounts that it names into the column
	// `visibleUserIds` of the note, and the client of the instance hides the
	// note from every other account.
	//
	// The accounts are the accounts of the instance itself, because the
	// audience of a note of another instance is resolved into the database
	// of the instance.
	//
	// A note whose audience is specified and whose accounts did not resolve
	// is written with the empty list of them, and it is hidden from every
	// account of the instance, which is the answer the upstream backend
	// gives as well: a note that nobody may read is not turned into a note
	// that everybody may read.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	if visibility == "specified" {
		note.VisibleUserIDs = make([]string, 0, len(visibleUsers))
		for _, user := range visibleUsers {
			note.VisibleUserIDs = append(note.VisibleUserIDs, user.ID)
		}
	}

	// 添付ファイル
	files, fileTypes := s.readAttachments(ctx, object, actor)
	note.AttachedFileTypes = fileTypes

	// The upstream backend reads the note that the note answers out of the
	// database of the instance, and it refuses the note when the note that
	// it answers is unknown.
	var reply *RemoteNote
	if inReplyTo, ok := object["inReplyTo"]; ok && inReplyTo != nil {
		reply, err = s.resolveNote(ctx, inReplyTo, resolver, history)
		if err != nil {
			return nil, err
		}
		if reply == nil {
			return nil, newAPError("inReplyTo not found")
		}
	}

	// 引用
	//
	// The upstream backend reads the addresses of the quote of the note out
	// of the field `_misskey_quote` of the document of it and out of the
	// field `quoteUrl` of it, and it removes the addresses that repeat from
	// them.
	//
	// The upstream backend refuses the note of the other instance when the
	// quote of it cannot be read because of an error that may pass, and it
	// keeps the note when the quote of it is not there at all.
	var quote *RemoteNote
	quoteURIs := uniqueAP(quoteURIsOf(object))
	if len(quoteURIs) > 0 {
		temporaryError := false

		for _, quoteURI := range quoteURIs {
			// The upstream backend refuses the address of the quote when it
			// is not the address of a page, because it fetches the quote
			// with the class `URL` of the runtime of Node.
			if !strings.HasPrefix(quoteURI, "http://") && !strings.HasPrefix(quoteURI, "https://") {
				continue
			}

			resolved, err := s.resolveNote(ctx, quoteURI, resolver, history)
			if err != nil {
				// The upstream backend treats the error that may not pass
				// as an error that may pass, and it keeps the note when the
				// quote of it is not there at all.
				if !isPermanentNoteError(err) {
					temporaryError = true
				}
				continue
			}
			if resolved == nil {
				continue
			}

			quote = resolved
			break
		}

		if quote == nil && temporaryError {
			return nil, newAPError("quote resolve failed")
		}
	}

	// The upstream backend votes for the choice of a question when the note
	// answers a question and it holds the name of the choice, and it does
	// not write the note of the vote into the database of the instance:
	// the vote of the account of another instance is a note only on the
	// instance that sent it, and the question of the instance of the port
	// holds the count of the vote instead.
	//
	// The upstream backend answers the vote whether it was carried out or
	// refused, because the note of the vote carries nothing else: an
	// expired question and a choice that the question does not hold are
	// votes that the instance of the port takes note of and keeps no note
	// of.
	//
	// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
	if reply != nil && reply.HasPoll && s.Votes != nil && note.Name != nil {
		poll, err := s.Polls.FindPollByNoteID(ctx, reply.ID)
		if err != nil {
			return nil, err
		}
		if poll != nil {
			index := -1
			for i, choice := range poll.Choices {
				if choice == *note.Name {
					index = i
					break
				}
			}

			// The upstream backend refuses the vote for the question that
			// has already ended, and it refuses the vote for the choice
			// that the question does not hold.
			expired := poll.ExpiresAt != nil && poll.ExpiresAt.Before(time.Now())
			if !expired && index >= 0 {
				if err := s.Votes.Vote(ctx, actor, poll, *note, index); err != nil {
					return nil, err
				}
			}
			return note, nil
		}
	}

	emojis := []Emoji{}
	if extractor, ok := s.Persons.(EmojiExtractor); ok {
		found, err := extractor.ExtractEmojis(ctx, object["tag"], actor.Host)
		if err == nil {
			emojis = found
		}
	}

	if reply != nil {
		note.ReplyID = pointerOf(reply.ID)
		// The account that wrote the note that the note answers, and the
		// instance the account lives on, are written into the row of the
		// note beside the identifier of the note, the way the upstream
		// backend writes the denormalized columns of the reply and of the
		// renote into it. The queries of the instance read them out of the
		// columns when they leave the notes of a muted account out.
		//
		// Source: packages/backend/src/core/NoteCreateService.ts
		note.ReplyUserID = pointerOf(reply.UserID)
		note.ReplyUserHost = reply.UserHost
	}
	if quote != nil {
		note.RenoteID = pointerOf(quote.ID)
		note.RenoteUserID = pointerOf(quote.UserID)
		note.RenoteUserHost = quote.UserHost
	}

	for _, mention := range mentions {
		note.Mentions = append(note.Mentions, mention.ID)
	}
	for _, emoji := range emojis {
		note.Emojis = append(note.Emojis, emoji.Name)
	}

	// The columns of the mentions and of the emojis of the note may not be
	// null, and the note of another instance that names neither holds the
	// empty lists, the way the upstream backend writes them.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	if note.Mentions == nil {
		note.Mentions = []string{}
	}
	if note.Emojis == nil {
		note.Emojis = []string{}
	}

	for _, file := range files {
		note.FileIDs = append(note.FileIDs, file.ID)
	}

	if s.Notes == nil {
		return nil, newAPError("createNote: the store of the notes is missing")
	}

	if err := s.Notes.InsertNote(ctx, *note); err != nil {
		// The upstream backend reads the note out of the database of the
		// instance again when the database of it refuses the note, because
		// the note may be there already, written by another request of the
		// instance at the same time.
		if !isDuplicateKeyError(err) {
			return nil, err
		}

		duplicate, err := s.FetchNote(ctx, value)
		if err != nil {
			return nil, err
		}
		if duplicate == nil {
			return nil, newAPError("The note creation failed with duplication error even when there is no duplication")
		}

		return duplicate, nil
	}

	return note, nil
}

// ReadNoteUpdate reads the fields that an edit of a note of another instance
// changes.
//
// The body, the content warning, the mentions, the topics, the emojis, the
// files and the question of the note are read out of the document of it. The
// relations of the note, the visibility of it and the account that wrote it
// stay as the instance holds them, because an edit of a note does not change
// them.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts (updateNote)
func (s *NoteService) ReadNoteUpdate(ctx context.Context, object IObject, uri string, actor *RemoteAccount, resolver Resolver) (*RemoteNote, error) {
	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return nil, newAPError("readNoteUpdate: the resolver is missing")
	}
	if actor == nil {
		return nil, newAPError("readNoteUpdate: the author of the note is unknown")
	}

	note, err := s.ReadNoteDocument(ctx, object, uri, actor)
	if err != nil {
		return nil, err
	}

	if s.Mentions != nil {
		mentions, err := s.Mentions.ExtractApMentions(ctx, object["tag"], resolver)
		if err != nil {
			return nil, err
		}
		for _, mention := range mentions {
			note.Mentions = append(note.Mentions, mention.ID)
		}
		note.MentionedRemoteUsers = mentionedRemoteUsersOf(mentions)
	}
	if note.Mentions == nil {
		note.Mentions = []string{}
	}
	if note.MentionedRemoteUsers == nil {
		note.MentionedRemoteUsers = []RemoteUser{}
	}

	var poll *RemotePoll
	if object["oneOf"] != nil || object["anyOf"] != nil {
		if s.Questions != nil {
			poll, err = s.Questions.ExtractPollFromQuestion(ctx, object, resolver)
			if err != nil {
				if errors.Is(err, ErrUnreadableQuestionMoment) {
					return nil, err
				}
				poll = nil
			}
		}
	}
	note.HasPoll = poll != nil
	note.Poll = poll

	if s.hasProhibitedWords(note, poll) {
		return nil, newAPError("Note contains prohibited words")
	}

	files, fileTypes := s.readAttachments(ctx, object, actor)
	for _, file := range files {
		note.FileIDs = append(note.FileIDs, file.ID)
	}
	note.AttachedFileTypes = fileTypes

	emojis := []Emoji{}
	if extractor, ok := s.Persons.(EmojiExtractor); ok {
		found, err := extractor.ExtractEmojis(ctx, object["tag"], actor.Host)
		if err == nil {
			emojis = found
		}
	}
	for _, emoji := range emojis {
		note.Emojis = append(note.Emojis, emoji.Name)
	}
	if note.Emojis == nil {
		note.Emojis = []string{}
	}

	return note, nil
}

// readAttachments reads the files of a document of a note of another instance.
//
// The files are written into the drive of the instance as links, because the
// port keeps no copy of the files of the other instances. The kinds of the
// files are read as well, including the kind of a file that the instance does
// not hold when the attachment of the document names one.
//
// Source: packages/backend/src/core/NoteCreateService.ts
func (s *NoteService) readAttachments(ctx context.Context, object IObject, actor *RemoteAccount) ([]*RemoteFile, []string) {
	files := []*RemoteFile{}
	fileTypes := []string{}

	for _, attach := range toArrayAP(object["attachment"]) {
		attachment, ok := attach.(map[string]any)
		if !ok {
			continue
		}

		if value, ok := attachment["sensitive"]; !ok || value == nil {
			if sensitive, ok := object["sensitive"].(bool); ok {
				attachment["sensitive"] = sensitive
			}
		}

		if s.Images == nil {
			continue
		}
		file, err := s.Images.ResolveImage(ctx, actor, attachment)
		if err != nil {
			continue
		}
		if file != nil {
			files = append(files, file)
			continue
		}

		// The upstream backend writes the kind of the contents of a file
		// that was not kept into the kinds of the note as well, because the
		// kind of the attachment of the document is known even when the
		// instance holds no copy of the file of it.
		//
		// Source: packages/backend/src/core/NoteCreateService.ts
		if mediaType, ok := attachment["mediaType"].(string); ok && mediaType != "" {
			fileTypes = append(fileTypes, mediaType)
		}
	}

	// The kinds of the contents of the files of the note are the kinds the
	// drive of the instance holds the files under, in the order of the files
	// of it.
	//
	// The upstream backend reads them out of the files that the drive holds,
	// which the instance of the port holds for the files it kept only.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	for _, file := range files {
		if file.Type != "" {
			fileTypes = append(fileTypes, file.Type)
		}
	}

	return files, fileTypes
}

// quoteURIsOf reads the addresses of the quote of a note out of the document
// of it.
//
// The upstream backend reads the addresses out of the field `_misskey_quote`
// of the document of the note and out of the field `quoteUrl` of it.
//
// The port reads the field `quote` of FEP-044f and the field `quoteUri` of
// Fedibird as well, because the software that follows the proposal writes the
// quote there and nowhere else: Mastodon, Sharkey and Iceshrimp.NET send a
// quote that carries none of the two fields the upstream backend reads.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
// Source: https://w3id.org/fep/044f
func quoteURIsOf(object IObject) []string {
	out := make([]string, 0, 4)

	if quote, ok := object["_misskey_quote"].(string); ok && quote != "" {
		out = append(out, quote)
	}
	if quote, ok := object["quoteUrl"].(string); ok && quote != "" {
		out = append(out, quote)
	}
	if quote, ok := quoteAddressOf(object["quote"]); ok {
		out = append(out, quote)
	}
	if quote, ok := object["quoteUri"].(string); ok && quote != "" {
		out = append(out, quote)
	}

	return out
}

// quoteAddressOf reads the address out of the value of the field `quote`.
//
// FEP-044f names the address of the quoted note, and the field holds that
// address as a word. Some of the software that follows the proposal writes
// the note itself into the field instead, and the address of a note is the
// field `id` of it, or the field `href` of it when the value is a link.
func quoteAddressOf(value any) (string, bool) {
	switch quote := value.(type) {
	case string:
		return quote, quote != ""
	case map[string]any:
		for _, name := range []string{"id", "href", "url"} {
			if address, ok := quote[name].(string); ok && address != "" {
				return address, true
			}
		}
	}

	return "", false
}

// isPermanentNoteError reports whether the error of the reading of a note is
// an error that may not pass.
//
// The upstream backend tells the two kinds of errors of the reading of a
// note apart, and it treats the error that may not pass as an error that
// may pass, so that the note of the other instance is not lost because of
// the quote of it.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func isPermanentNoteError(err error) bool {
	var status *StatusError
	if errors.As(err, &status) {
		return !status.IsRetryable()
	}
	return false
}

// hasProhibitedWords reports whether the note of another instance holds a
// word that the instance forbids.
//
// The upstream backend joins the topic of the note, the markup of it and the
// choices of the question of it into one text, and it looks the words that
// the instance forbids up in the text of it.
//
// Source: packages/backend/src/core/NoteCreateService.ts
func (s *NoteService) hasProhibitedWords(note *RemoteNote, poll *RemotePoll) bool {
	if len(s.ProhibitedWords) == 0 {
		return false
	}

	parts := make([]string, 0, 3)
	if note.CW != nil {
		parts = append(parts, *note.CW)
	}
	if note.Text != nil {
		parts = append(parts, *note.Text)
	}
	parts = append(parts, "\n")

	if poll != nil {
		parts = append(parts, poll.Choices...)
	}
	parts = append(parts, "\n")

	return keyword.Included(strings.Join(parts, ""), s.ProhibitedWords)
}

// ResolveNote returns the note of the instance that the address names.
//
// The upstream backend returns the note of the instance when the instance of
// the port holds it already, and it fetches the note from the instance of it
// and writes it into the database of the instance otherwise.
//
// The upstream backend refuses the note of the instance of the port.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *NoteService) ResolveNote(ctx context.Context, value APObject, resolver Resolver, history map[string]bool) (*RemoteNote, error) {
	uri := ""
	if text, ok := value.(string); ok {
		uri = text
	} else if object, ok := value.(map[string]any); ok {
		uri, _ = object["id"].(string)
	}
	if uri == "" {
		return nil, newAPError("resolveNote: the address of the note is unknown")
	}

	exist, err := s.FetchNote(ctx, uri)
	if err != nil {
		return nil, err
	}
	if exist != nil {
		return exist, nil
	}

	if s.isURILocal(uri) {
		return nil, ErrCannotResolveLocalNote
	}

	return s.CreateNote(ctx, uri, nil, resolver, history)
}

// resolveNote returns the note of the instance that the address names.
//
// It is the note of the note that the note of another instance answers, and
// the note of the note that it quotes.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *NoteService) resolveNote(ctx context.Context, value APObject, resolver Resolver, history map[string]bool) (*RemoteNote, error) {
	return s.ResolveNote(ctx, value, resolver, history)
}

// isURILocal reports whether the address lies on the instance of the port.
//
// The upstream backend tells the addresses of the instance apart by the name
// of the host of them.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *NoteService) isURILocal(uri string) bool {
	host, err := punyHostOf(uri)
	if err != nil {
		return false
	}
	return host == punyHostName(s.Host)
}

// ExtractEmojis reads the emojis of the document of an account or of a note,
// and it writes the ones of the instance the document comes from into the
// database of the instance.
//
// The rules are the ones of the upstream ApNoteService.extractEmojis: the
// emojis are read out of the tags that are of the kind `Emoji` and that hold
// the picture of the emoji, the name of an emoji is written without the marks
// that stand for it, and an emoji the instance knows already is written again
// when the document names an identifier where the row holds none, or when the
// picture of it moved, or when the document names a moment of change that is
// later than the one of the row.
//
// A tag of the kind `Emoji` that names no picture at all, and a tag the guard
// kept that names no name of its own, fail the reading of the whole list of
// the tags, the way the reading of the upstream backend fails on them before
// it holds anything by the database, so the note of such a document holds no
// emoji of it at all. The tags the guard passes over without failing hold no
// emoji of their own, and they leave the ones beside them alone.
//
// The name of the host of the document is written in the punycode, the way
// the upstream backend writes it with `toPuny`.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:385
func (s *NoteService) ExtractEmojis(ctx context.Context, tags APObject, host string) ([]Emoji, error) {
	emojis := []Emoji{}

	// The emojis are collected first, so that the store reads the ones the
	// instance knows out of the database in one read.
	type pending struct {
		tag   map[string]any
		emoji Emoji
	}
	pendingEmojis := []pending{}

	for _, item := range toArrayAP(tags) {
		object, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if !IsEmoji(object) {
			// The guard of the upstream backend reads the url of the picture
			// of the emoji whenever the tag is of the kind `Emoji` and names
			// no list for the picture, and the reading of the url of the
			// nothing that is there fails the reading of the whole list of
			// the tags. The tags that hold a list, or a picture without a
			// url the instance can weigh, hold no emoji of their own, and
			// they leave the ones beside them alone.
			if kind, _ := APType(object); kind == "Emoji" && object["icon"] == nil {
				return nil, newAPError("invalid Emoji: icon")
			}
			continue
		}

		// The upstream backend reads the name of every tag the guard kept
		// before it asks the database for the ones the instance knows, and
		// the reading of the name of the nothing that is there fails the
		// reading of the whole list of the tags.
		name, ok := object["name"].(string)
		if !ok {
			return nil, newAPError("invalid Emoji: name")
		}
		name = strings.ReplaceAll(name, ":", "")
		// The name of an emoji is kept in the form every emoji name of the
		// instance is kept in, and a document that names a name the instance
		// does not accept holds no emoji of it.
		normalized, err := emoji.CanonicalName(name)
		if err != nil {
			continue
		}
		name = normalized

		icon, ok := readIconValue(object["icon"])
		if !ok || icon.URL == nil {
			continue
		}

		emoji := Emoji{
			Name: name,
			URL:  *icon.URL,
		}
		if icon.MediaType != nil {
			emoji.MediaType = icon.MediaType
		}
		if moment, state := APMoment(object["updated"]); state == APMomentValid {
			emoji.Updated = moment.Format(time.RFC3339Nano)
		}
		if license, ok := object["_misskey_license"].(map[string]any); ok {
			if freeText, ok := license["freeText"].(string); ok {
				emoji.License = pointerOf(freeText)
			}
		}

		emojis = append(emojis, emoji)
		pendingEmojis = append(pendingEmojis, pending{tag: object, emoji: emoji})
	}

	if len(pendingEmojis) == 0 || s.Emojis == nil {
		return emojis, nil
	}

	// The name of the host of the document is written in the punycode, the
	// way the upstream backend writes it with `toPuny`.
	punyHost := punyHostName(host)

	names := make([]string, 0, len(pendingEmojis))
	for _, item := range pendingEmojis {
		names = append(names, item.emoji.Name)
	}

	existing, err := s.Emojis.FindEmojisByHostAndName(ctx, punyHost, names)
	if err != nil {
		return emojis, err
	}

	for _, item := range pendingEmojis {
		emoji := item.emoji
		document := RemoteEmoji{
			Name:        emoji.Name,
			OriginalURL: emoji.URL,
			PublicURL:   emoji.URL,
			Updated:     emoji.Updated,
			License:     emoji.License,
		}
		// The upstream backend writes the identifier of the document into
		// the row it writes, and the repository of it holds the columns
		// the writing names and leaves the ones it does not name alone,
		// so a document that names no identifier writes a row that holds
		// no identifier, and a document that names the nothing that is
		// there writes a row that holds nothing. A document that names an
		// identifier that is no text holds no identifier of its own, the
		// way the value of the url of the picture of it holds none (B29).
		if id, ok := item.tag["id"].(string); ok {
			document.URI = &id
			document.URINamed = true
		} else if _, present := item.tag["id"]; present && item.tag["id"] == nil {
			document.URINamed = true
		}

		row, known := existing[emoji.Name]
		if known {
			needsWrite := row.OriginalURL != document.OriginalURL
			if row.URI == nil && document.URI != nil {
				needsWrite = true
			}
			if moment, ok := ParseAPTime(document.Updated); ok && row.UpdatedAt != nil && moment.After(*row.UpdatedAt) {
				needsWrite = true
			}
			// The upstream backend also writes the emoji again when the row
			// holds no moment of change at all, because a row without one
			// was written before the documents named it.
			if known && row.UpdatedAt == nil {
				needsWrite = true
			}
			if !needsWrite {
				continue
			}
			document.ID = row.ID
			if err := s.Emojis.UpdateEmoji(ctx, punyHost, document); err != nil {
				return emojis, err
			}
			continue
		}

		if err := s.Emojis.InsertEmoji(ctx, punyHost, document); err != nil {
			return emojis, err
		}
	}

	return emojis, nil
}

// hrefsOf reads the addresses of the mentions of a note.
func hrefsOf(mentions []APMention) []string {
	out := make([]string, 0, len(mentions))
	for _, mention := range mentions {
		out = append(out, mention.Href)
	}
	return out
}

// mentionedRemoteUsersOf reads the accounts of the other instances that a
// note mentions.
//
// The upstream backend writes the accounts of the other instances that the
// note mentions into the field `mentionedRemoteUsers` of the note, and it
// writes the address of the account, the address of the page of it, the name
// of it and the name of the host of it.
//
// Source: packages/backend/src/core/NoteCreateService.ts
func mentionedRemoteUsersOf(mentions []RemoteAccount) []RemoteUser {
	out := make([]RemoteUser, 0, len(mentions))
	for _, mention := range mentions {
		if mention.Host == "" {
			continue
		}
		out = append(out, RemoteUser{
			Username: mention.Username,
			Host:     mention.Host,
			URI:      mention.URI,
		})
	}
	return out
}

// mustOneAPID returns the identifier of the first object of a field of a
// document of the federation.
//
// The upstream backend throws when the field holds no identifier, and the
// port returns the empty string instead, because the caller of it has already
// checked the field.
//
// Source: packages/backend/src/core/activitypub/type.ts
func mustOneAPID(value APObject) string {
	uri, err := OneAPID(value)
	if err != nil {
		return ""
	}
	return uri
}

// historyResolver is the resolver that reads the documents of one chain of
// the resolution against the history of it.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
type historyResolver interface {
	ResolveWithHistory(ctx context.Context, value APObject, history map[string]bool) (IObject, error)
}

// resolveWithHistory resolves a document of the chain against the history of
// it, with the resolver that carries the history of the chain.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func resolveWithHistory(ctx context.Context, resolver Resolver, value APObject, history map[string]bool) (IObject, error) {
	if chain, ok := resolver.(historyResolver); ok {
		return chain.ResolveWithHistory(ctx, value, history)
	}
	return resolver.Resolve(ctx, value)
}
