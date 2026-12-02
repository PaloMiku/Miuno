/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

// Identifier is the identifier of an account of another instance.
//
// The upstream backend declares the shape of it as the type `IIdentifier`,
// and it reads the identifier of an account out of the field `identifier` of
// the document of it.
//
// The port holds the fields of it in a struct instead of in a map, because
// the fields of it are all of the same kind, and because the port reads them
// one by one.
//
// Source: packages/backend/src/core/activitypub/models/identifier.ts
type Identifier struct {
	// Type is the kind of the identifier, such as `PropertyValue`.
	Type string

	// Name is the name of the identifier.
	Name string

	// Value is the value of the identifier.
	Value string
}

// ReadIdentifier reads the identifier of an account out of a document of the
// federation.
//
// It returns nothing when the document holds no identifier, or when the
// identifier holds no name or no value.
//
// Source: packages/backend/src/core/activitypub/models/identifier.ts
func ReadIdentifier(object IObject) (Identifier, bool) {
	identifier, ok := object["identifier"].(map[string]any)
	if !ok {
		return Identifier{}, false
	}

	kind, _ := identifier["type"].(string)
	name, ok := identifier["name"].(string)
	if !ok {
		return Identifier{}, false
	}
	value, ok := identifier["value"].(string)
	if !ok {
		return Identifier{}, false
	}

	return Identifier{Type: kind, Name: name, Value: value}, true
}
