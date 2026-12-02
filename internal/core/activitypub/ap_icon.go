/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

// Icon is the picture of an account or of an emoji.
//
// The upstream backend declares the shape of it as the type `IIcon`, and it
// reads the picture of an account out of the field `icon` of the document of
// it.
//
// The port holds the fields of it in a struct instead of in a map, because
// the fields of it are all of the same kind, and because the port reads them
// one by one.
//
// Source: packages/backend/src/core/activitypub/models/icon.ts
type Icon struct {
	// Type is the kind of the picture, such as `Image`.
	Type string

	// MediaType is the kind of the contents of the picture, such as
	// `image/png`, and it is nothing when the picture holds none.
	MediaType *string

	// URL is the address of the picture, and it is nothing when the picture
	// holds none.
	URL *string
}

// ReadIcon reads the picture of an account out of a document of the
// federation.
//
// It returns nothing when the document holds no picture.
//
// The picture of an account is either one picture or a list of them, and the
// upstream backend reads the first one of the list.
//
// Source: packages/backend/src/core/activitypub/models/icon.ts
func ReadIcon(object IObject) (Icon, bool) {
	return readIconValue(object["icon"])
}

// readIconValue reads a picture out of the value of a field of a document of
// the federation.
//
// The picture is either one picture or a list of them, and the upstream
// backend reads the first one of the list.
//
// Source: packages/backend/src/core/activitypub/models/icon.ts
func readIconValue(value APObject) (Icon, bool) {
	switch typed := value.(type) {
	case map[string]any:
		return iconOf(typed)
	case []any:
		if len(typed) == 0 {
			return Icon{}, false
		}
		object, ok := typed[0].(map[string]any)
		if !ok {
			return Icon{}, false
		}
		return iconOf(object)
	}
	return Icon{}, false
}

// iconOf reads a picture out of the object of a document of the federation.
func iconOf(object map[string]any) (Icon, bool) {
	kind, _ := object["type"].(string)

	icon := Icon{Type: kind}

	if mediaType, ok := object["mediaType"].(string); ok {
		icon.MediaType = &mediaType
	}
	if url, ok := object["url"].(string); ok {
		icon.URL = &url
	}

	return icon, true
}
