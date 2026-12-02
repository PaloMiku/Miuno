/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"reflect"
	"strings"
)

// ExtractApHashtags reads the topics of a note out of the tags of it.
//
// The upstream backend reads the topics of a note out of the field `tag` of
// the document of it, and it keeps only the tags that are of the kind
// `Hashtag` and that hold a name.
//
// The upstream backend cuts the mark that stands for a topic off the name of
// the tag, so that the tag `#Misskey` gives the topic `Misskey`. The tag
// that holds no mark gives no topic at all.
//
// Source: packages/backend/src/core/activitypub/models/tag.ts
func ExtractApHashtags(tags APObject) []string {
	objects := ExtractApHashtagObjects(tags)
	if len(objects) == 0 {
		return []string{}
	}

	out := make([]string, 0, len(objects))
	for _, object := range objects {
		name, ok := object["name"].(string)
		if !ok {
			continue
		}

		// The upstream backend takes the text behind the first mark of the
		// name of the tag with the telling `^#(.+)`, and the telling of the
		// language of the runtime reads no line terminator, so the text ends
		// before the first one of them, and a name that holds nothing behind
		// the mark gives no topic at all.
		if len(name) < 2 || name[0] != '#' {
			continue
		}
		name = name[1:]
		if end := strings.IndexAny(name, "\n\r\u2028\u2029"); end >= 0 {
			name = name[:end]
		}
		if name == "" {
			continue
		}
		out = append(out, name)
	}

	return out
}

// ExtractApHashtagObjects reads the tags of the topics of a note out of the
// tags of it.
//
// The upstream backend reads the tags of a note out of the field `tag` of the
// document of it, and it keeps only the tags that are of the kind `Hashtag`
// and that hold a name.
//
// Source: packages/backend/src/core/activitypub/models/tag.ts
func ExtractApHashtagObjects(tags APObject) []IObject {
	if tags == nil {
		return []IObject{}
	}

	out := make([]IObject, 0)
	for _, item := range toArrayAP(tags) {
		object, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if !IsHashtag(object) {
			continue
		}
		out = append(out, object)
	}

	return out
}

// toArrayAP reads a field of a document of the federation as a list of the
// values of it.
//
// The upstream backend reads a field of a document of the federation either
// as one value or as a list of them, and it reads both the same way.
//
// The language of the port has more than one kind of list, and the documents
// of the federation pass through the code of the port as well as the wire, so
// a field may hold the list of the texts of the language rather than the list
// of the values of a document that the reader of a JSON builds. The upstream
// backend has one kind of list and cannot tell them apart, so every list is
// read as a list of the values of a document here.
//
// Source: packages/backend/src/misc/prelude/array.ts
func toArrayAP(value APObject) []any {
	switch typed := value.(type) {
	case nil:
		return []any{}
	case []any:
		return typed
	}

	if list := reflect.ValueOf(value); list.Kind() == reflect.Slice || list.Kind() == reflect.Array {
		out := make([]any, 0, list.Len())
		for index := 0; index < list.Len(); index++ {
			out = append(out, list.Index(index).Interface())
		}
		return out
	}

	return []any{value}
}

// uniqueAP removes the values that repeat from a list of them.
//
// The upstream backend removes the values that repeat from a list of them
// with the set of the runtime of Node, and it keeps the order of the first
// appearance of them.
//
// Source: packages/backend/src/misc/prelude/array.ts
func uniqueAP(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
