/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"errors"
	"fmt"
)

// ErrCannotDetermineID reports that an object of the federation holds no
// identifier that can be read.
//
// The upstream backend throws an error with the text `cannot determine id`
// when it cannot tell the identifier of an object, and the port throws the
// same error with the same text, so that a caller of the port and a caller
// of the upstream backend refuse the same documents.
//
// Source: packages/backend/src/core/activitypub/type.ts
var ErrCannotDetermineID = errors.New("cannot determine id")

// Object is a document of the federation.
//
// The upstream backend writes the documents of the federation as plain
// objects of the language of the scripts, because the shape of a field of
// ActivityStreams is either a string or an object or a list of them, and the
// upstream backend reads them all the same way. The port does the same, and
// the accessors of this file read them.
//
// The package `internal/core/jsonld` holds the accessors of the documents
// that the port reads out of the answers of the other instances. Those
// accessors and the ones of this file do not agree on the fields they cannot
// read, and the port keeps the two sets apart on purpose:
//
//   - the accessors of the package `internal/core/jsonld` read the kind of
//     an object as the empty string when the object holds none, because a
//     document without a kind is not fatal for the reader of the documents;
//   - the accessors of this file read the kind of an object as nothing at
//     all, because the upstream backend tells the two apart, and a caller
//     that asks for the kind of an object wants to know whether the document
//     holds one.
//
// The two sets answer the same question for the documents that hold what
// they ask for, so a caller that reads a document of the federation may use
// either of them.
//
// Source: packages/backend/src/core/activitypub/type.ts
type Object = map[string]any

// IObject is a document of the federation.
//
// The upstream backend declares the fields of it as an interface, because the
// kind of a document is the only field of it that is not optional. The port
// declares it as a map of the names of the fields, because the port reads
// the fields that it does not know as well, and it does not want to lose
// them when it reads a document and writes it out again.
//
// Source: packages/backend/src/core/activitypub/type.ts
type IObject = Object

// IActivity is an activity of the federation.
//
// The upstream backend declares the fields of it as an interface. The port
// reads the fields of it through the accessors of this file, because the
// fields are of the shapes of ActivityStreams.
//
// Source: packages/backend/src/core/activitypub/type.ts
type IActivity = Object

// ICollection is a collection of the federation.
//
// The upstream backend declares the fields of it as an interface. The port
// reads the fields of it through the accessors of this file.
//
// Source: packages/backend/src/core/activitypub/type.ts
type ICollection = Object

// IOrderedCollection is an ordered collection of the federation.
//
// The upstream backend declares the fields of it as an interface. The port
// reads the fields of it through the accessors of this file.
//
// Source: packages/backend/src/core/activitypub/type.ts
type IOrderedCollection = Object

// APObject is the value of a field of a document of the federation that
// holds an object of ActivityStreams.
//
// The field is either the identifier of the object or the object itself, or
// a list of them.
//
// Source: packages/backend/src/core/activitypub/type.ts
type APObject = any

// APID returns the identifier of an object of the federation.
//
// The identifier of an object is either the identifier itself or the field
// `id` of it, and the upstream backend throws an error when the object holds
// neither, because an object without an identifier cannot be told apart from
// any other object.
//
// The port returns the error instead of the empty string, so that a caller
// cannot mistake the object without an identifier for one that has the empty
// identifier.
//
// Source: packages/backend/src/core/activitypub/type.ts
func APID(value APObject) (string, error) {
	switch typed := value.(type) {
	case string:
		return typed, nil
	case map[string]any:
		if id, ok := typed["id"].(string); ok {
			return id, nil
		}
	}
	return "", ErrCannotDetermineID
}

// APIDs returns the identifiers of the objects of a field of a document.
//
// The field is either one object or a list of them, and the upstream backend
// reads both the same way. A field that holds nothing at all has no objects
// in it, and the upstream backend returns an empty list for it.
//
// The upstream backend throws an error when one of the objects holds no
// identifier, and the port throws the same error, because a list of the
// identifiers of the objects is of no use when one of the objects cannot be
// told.
//
// Source: packages/backend/src/core/activitypub/type.ts
func APIDs(value APObject) ([]string, error) {
	if value == nil {
		return []string{}, nil
	}

	array := toArrayAP(value)

	out := make([]string, 0, len(array))
	for _, item := range array {
		id, err := APID(item)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// OneAPID returns the identifier of the first object of a field of a
// document.
//
// The field is either one object or a list of them, and the upstream backend
// reads the first one of the list.
//
// Source: packages/backend/src/core/activitypub/type.ts
func OneAPID(value APObject) (string, error) {
	var first APObject

	if array, ok := value.([]any); ok {
		if len(array) == 0 {
			return "", ErrCannotDetermineID
		}
		first = array[0]
	} else {
		first = value
	}

	return APID(first)
}

// APType returns the kind of a document of the federation.
//
// The kind of a document is either one name or a list of names, and the
// upstream backend reads the first name of the list.
//
// The upstream backend returns nothing instead of an error when the kind
// cannot be told, on purpose, so that a document without a kind is not fatal
// for the reader of it:
//
//	https://github.com/misskey-dev/misskey/issues/14239
//
// The port returns the empty string and the flag `ok` instead of the nothing
// of the language of the upstream backend, because the empty string is a kind
// that a document may hold, and a caller that asks for the kind of a
// document wants to know whether the document holds one.
//
// Source: packages/backend/src/core/activitypub/type.ts
func APType(value IObject) (string, bool) {
	switch typed := value["type"].(type) {
	case string:
		return typed, true
	case []any:
		if len(typed) > 0 {
			if name, ok := typed[0].(string); ok {
				return name, true
			}
		}
	}
	return "", false
}

// APHrefNullable returns the address of an object of the federation, when it
// holds one.
//
// The address of an object is either the address itself or the field `href`
// of it, and the upstream backend returns nothing when the object holds
// neither.
//
// The port returns the empty string and the flag `ok` instead of the nothing
// of the language of the upstream backend, because the empty address is an
// address that a document may hold.
//
// Source: packages/backend/src/core/activitypub/type.ts
func APHrefNullable(value APObject) (string, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case map[string]any:
		if href, ok := typed["href"].(string); ok {
			return href, true
		}
	}
	return "", false
}

// OneAPHrefNullable returns the address of the first object of a field of a
// document.
//
// The field is either one object or a list of them, and the upstream backend
// reads the first one of the list.
//
// Source: packages/backend/src/core/activitypub/type.ts
func OneAPHrefNullable(value APObject) (string, bool) {
	var first APObject

	if array, ok := value.([]any); ok {
		if len(array) == 0 {
			return "", false
		}
		first = array[0]
	} else {
		first = value
	}

	return APHrefNullable(first)
}

// ValidPost holds the kinds of the objects that the upstream backend accepts
// as the notes of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
var ValidPost = []string{
	"Note",
	"Question",
	"Article",
	"Audio",
	"Document",
	"Image",
	"Page",
	"Video",
	"Event",
}

// ValidActor holds the kinds of the objects that the upstream backend accepts
// as the accounts of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
var ValidActor = []string{
	"Person",
	"Service",
	"Group",
	"Organization",
	"Application",
}

// ValidDocumentTypes holds the kinds of the objects that the upstream backend
// accepts as the documents of the files of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
var ValidDocumentTypes = []string{
	"Audio",
	"Document",
	"Image",
	"Page",
	"Video",
}

// ValidLikeTypes holds the kinds of the activities that the upstream backend
// accepts as the liking of a note.
//
// Source: packages/backend/src/core/activitypub/type.ts
var ValidLikeTypes = []string{
	"Like",
	"EmojiReaction",
	"EmojiReact",
}

// IsPost reports whether a document is a note of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsPost(object IObject) bool {
	kind, ok := APType(object)
	return ok && contains(ValidPost, kind)
}

// IsActor reports whether a document is an account of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsActor(object IObject) bool {
	kind, ok := APType(object)
	return ok && contains(ValidActor, kind)
}

// IsDocument reports whether a document is a file of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsDocument(object IObject) bool {
	kind, ok := APType(object)
	return ok && contains(ValidDocumentTypes, kind)
}

// IsQuestion reports whether a document is a question of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsQuestion(object IObject) bool {
	kind, ok := APType(object)
	return ok && (kind == "Note" || kind == "Question")
}

// IsTombstone reports whether a document is the tombstone of a note of the
// instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsTombstone(object IObject) bool {
	kind, ok := APType(object)
	return ok && kind == "Tombstone"
}

// IsCollection reports whether a document is a collection of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsCollection(object IObject) bool {
	kind, ok := APType(object)
	return ok && kind == "Collection"
}

// IsOrderedCollection reports whether a document is an ordered collection of
// the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsOrderedCollection(object IObject) bool {
	kind, ok := APType(object)
	return ok && kind == "OrderedCollection"
}

// IsCollectionOrOrderedCollection reports whether a document is a collection
// of the instance, in either of the two kinds of it.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsCollectionOrOrderedCollection(object IObject) bool {
	return IsCollection(object) || IsOrderedCollection(object)
}

// IsPropertyValue reports whether a document is a field of the profile of an
// account of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsPropertyValue(object IObject) bool {
	kind, ok := APType(object)
	if !ok || kind != "PropertyValue" {
		return false
	}
	if _, ok := object["name"].(string); !ok {
		return false
	}
	value, found := object["value"]
	if !found {
		return false
	}
	_, ok = value.(string)
	return ok
}

// IsMention reports whether a document is a mention of an account of the
// instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsMention(object IObject) bool {
	kind, ok := APType(object)
	if !ok || kind != "Mention" {
		return false
	}
	_, ok = object["href"].(string)
	return ok
}

// IsHashtag reports whether a document is a topic of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsHashtag(object IObject) bool {
	kind, ok := APType(object)
	if !ok || kind != "Hashtag" {
		return false
	}
	_, ok = object["name"].(string)
	return ok
}

// IsEmoji reports whether a document is an emoji of the instance.
//
// The upstream backend refuses a document of an emoji that holds a list of
// the images of it, because the instances of the other networks read only one
// image of an emoji.
//
// The upstream backend throws when the document holds no image of the emoji
// at all, because it reads the field of the image out of the document
// without checking it. The port refuses the document instead, because the
// port reads the documents of the instances of the other networks and it must
// not fall over on a document that holds nothing.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsEmoji(object IObject) bool {
	kind, ok := APType(object)
	if !ok || kind != "Emoji" {
		return false
	}
	if _, ok := object["icon"].([]any); ok {
		return false
	}
	icon, ok := object["icon"].(map[string]any)
	if !ok {
		return false
	}
	return icon["url"] != nil
}

// IsLike reports whether a document is a liking of a note of the instance.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsLike(object IObject) bool {
	kind, ok := APType(object)
	return ok && contains(ValidLikeTypes, kind)
}

// IsActivityOfKind reports whether a document is an activity of the given
// kind.
//
// The upstream backend writes one helper for every kind of activity, and
// they all read the kind of the document the same way.
//
// Source: packages/backend/src/core/activitypub/type.ts
func IsActivityOfKind(object IObject, kind string) bool {
	found, ok := APType(object)
	return ok && found == kind
}

// contains reports whether a list of names holds a name.
//
// Source: packages/backend/src/core/activitypub/type.ts
func contains(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}

// APError reports that a document of the federation is not the one that the
// caller asked for.
type APError struct {
	Message string
}

func (e *APError) Error() string {
	return "activitypub: " + e.Message
}

// newAPError makes an error of the federation with the text of it.
func newAPError(format string, args ...any) error {
	return &APError{Message: fmt.Sprintf(format, args...)}
}
