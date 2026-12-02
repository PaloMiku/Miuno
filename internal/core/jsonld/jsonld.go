/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package jsonld reads the documents of the federation.
//
// The upstream backend reads the documents of the federation with the library
// `jsonld` 9.0.0, which expands the `@context` of a document and compacts it
// again. The port does not expand the contexts of the documents, because the
// federation only ever uses the fixed context of ActivityStreams and a
// handful of extensions of it, and the documents of the other instances hold
// the fields of ActivityStreams under their plain names.
//
// The package holds the accessors of the fields of the documents, the rules
// that tell a document of the federation from any other document, and the
// rules that forbid the directives of a document. Those rules are the ones
// the upstream backend applies.
//
// Source: packages/backend/src/core/activitypub/type.ts
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
package jsonld

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ActivityPubContexts is the contexts that a document of the federation carries.
//
// The upstream backend builds its documents with the context of
// ActivityStreams and the context of the security of it, and it adds the
// extensions of Misskey and of Mastodon to them.
//
// Source: packages/backend/src/core/activitypub/misc/contexts.ts
var ActivityPubContexts = []string{
	"https://www.w3.org/ns/activitystreams",
	"https://w3id.org/security/v1",
}

// ForbiddenDirectives are the directives of a document that the upstream
// backend refuses.
//
// A document that carries one of them can ask for a part of the graph that
// the backend did not mean to sign, so the backend refuses the document
// instead of reading it.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
var ForbiddenDirectives = []string{
	"@included",
	"@graph",
	"@reverse",
}

// ErrForbiddenDirective reports that a document carries a directive that the
// upstream backend refuses.
type ErrForbiddenDirective struct {
	Directive string
}

func (e *ErrForbiddenDirective) Error() string {
	return "jsonld: the directive " + e.Directive + " is forbidden by Misskey in ActivityPub documents"
}

// ErrNoID reports that a document carries no identifier.
//
// The upstream backend throws the same error when it cannot tell the
// identifier of an object.
//
// Source: packages/backend/src/core/activitypub/type.ts
var ErrNoID = errors.New("jsonld: cannot determine id")

// Object is a document of the federation.
//
// The fields of the document are read through the accessors of the package,
// because the shape of a field of ActivityStreams is either a string or an
// object or a list of them, and the upstream backend reads them the same way.
type Object map[string]any

// Document is the raw form of a document, before it is read.
type Document struct {
	Raw json.RawMessage
}

// Parse reads a document of the federation.
//
// A document that is not an object of the JSON is refused, because the
// federation only carries objects.
func Parse(raw []byte) (Object, error) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("jsonld: read the document: %w", err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("jsonld: the document is not an object")
	}
	return Object(object), nil
}

// Context returns the contexts of a document.
//
// A context of a document is either a name of a context or an object that
// holds the definitions of it, and the port reads both, because the upstream
// backend writes the definitions of the extensions of it inline.
func (o Object) Context() []string {
	switch value := o["@context"].(type) {
	case string:
		return []string{value}
	case []any:
		var out []string
		for _, item := range value {
			if name, ok := item.(string); ok {
				out = append(out, name)
			}
		}
		return out
	case map[string]any:
		return []string{}
	default:
		return nil
	}
}

// IsActivityPub reports whether a document carries a context of the
// federation.
//
// The upstream backend accepts a document when it carries the context of
// ActivityStreams, and the port accepts a document that carries it among its
// contexts, because the context of the security of it comes with it.
func (o Object) IsActivityPub() bool {
	for _, context := range o.Context() {
		for _, known := range ActivityPubContexts {
			if context == known {
				return true
			}
		}
	}
	return false
}

// ID returns the identifier of an object.
//
// The upstream backend throws an error when the object carries none, and the
// port returns the error instead of the empty string, so that a caller cannot
// mistake a missing identifier for one.
//
// Source: packages/backend/src/core/activitypub/type.ts
func (o Object) ID() (string, error) {
	if o == nil {
		return "", ErrNoID
	}
	if id, ok := o["id"].(string); ok {
		return id, nil
	}
	return "", ErrNoID
}

// Type returns the kind of an object.
//
// The kind of an object is either one name or a list of names, and the
// upstream backend reads the first name of the list.
//
// The upstream backend returns nothing instead of an error when the kind
// cannot be told, so that a document without a kind is not fatal.
//
// Source: packages/backend/src/core/activitypub/type.ts
func (o Object) Type() string {
	switch value := o["type"].(type) {
	case string:
		return value
	case []any:
		if len(value) > 0 {
			if name, ok := value[0].(string); ok {
				return name
			}
		}
	}
	return ""
}

// Href returns the address of an object, when it holds one.
//
// Source: packages/backend/src/core/activitypub/type.ts
func (o Object) Href() string {
	if o == nil {
		return ""
	}
	if href, ok := o["href"].(string); ok {
		return href
	}
	return ""
}

// String returns the field of an object, when it holds a string.
func (o Object) String(name string) string {
	if o == nil {
		return ""
	}
	if value, ok := o[name].(string); ok {
		return value
	}
	return ""
}

// Bool returns the field of an object, when it holds a boolean.
func (o Object) Bool(name string) bool {
	if o == nil {
		return false
	}
	value, _ := o[name].(bool)
	return value
}

// Number returns the field of an object, when it holds a number.
func (o Object) Number(name string) float64 {
	if o == nil {
		return 0
	}
	switch value := o[name].(type) {
	case float64:
		return value
	case int:
		return float64(value)
	case int64:
		return float64(value)
	}
	return 0
}

// Objects returns the field of an object as a list of documents.
//
// The field is either one document or a list of them, and the upstream
// backend reads both the same way.
//
// Source: packages/backend/src/core/activitypub/type.ts
func (o Object) Objects(name string) []Object {
	if o == nil {
		return nil
	}
	switch value := o[name].(type) {
	case map[string]any:
		return []Object{Object(value)}
	case []any:
		var out []Object
		for _, item := range value {
			if object, ok := item.(map[string]any); ok {
				out = append(out, Object(object))
			}
		}
		return out
	}
	return nil
}

// Object returns the field of an object as a document.
//
// The field is either one document or a list of them, and the upstream
// backend reads the first document of the list.
//
// Source: packages/backend/src/core/activitypub/type.ts
func (o Object) Object(name string) (Object, bool) {
	objects := o.Objects(name)
	if len(objects) == 0 {
		return nil, false
	}
	return objects[0], true
}

// Reference returns the identifier of the field of an object.
//
// The field is either the identifier itself or a document that holds it, and
// the upstream backend reads both the same way.
//
// Source: packages/backend/src/core/activitypub/type.ts
func (o Object) Reference(name string) (string, error) {
	if o == nil {
		return "", ErrNoID
	}
	switch value := o[name].(type) {
	case string:
		return value, nil
	case map[string]any:
		return Object(value).ID()
	case []any:
		if len(value) == 0 {
			return "", ErrNoID
		}
		first := value[0]
		switch item := first.(type) {
		case string:
			return item, nil
		case map[string]any:
			return Object(item).ID()
		}
	}
	return "", ErrNoID
}

// References returns the identifiers of the field of an object.
//
// The field is either the identifier itself or a list of documents, and the
// upstream backend reads both the same way.
//
// Source: packages/backend/src/core/activitypub/type.ts
func (o Object) References(name string) []string {
	if o == nil {
		return nil
	}
	switch value := o[name].(type) {
	case string:
		return []string{value}
	case map[string]any:
		id, err := Object(value).ID()
		if err != nil {
			return nil
		}
		return []string{id}
	case []any:
		var out []string
		for _, item := range value {
			switch entry := item.(type) {
			case string:
				out = append(out, entry)
			case map[string]any:
				if id, err := Object(entry).ID(); err == nil {
					out = append(out, id)
				}
			}
		}
		return out
	}
	return nil
}

// CheckForbiddenDirectives refuses a document that carries a directive the
// upstream backend refuses.
//
// The upstream backend walks the whole document, and it refuses the first
// directive it finds.
//
// Source: packages/backend/src/core/activitypub/JsonLdService.ts
func CheckForbiddenDirectives(value any) error {
	switch typed := value.(type) {
	case map[string]any:
		for _, directive := range ForbiddenDirectives {
			if _, found := typed[directive]; found {
				return &ErrForbiddenDirective{Directive: directive}
			}
		}
		for _, item := range typed {
			if err := CheckForbiddenDirectives(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range typed {
			if err := CheckForbiddenDirectives(item); err != nil {
				return err
			}
		}
	}
	return nil
}

// Activity is an activity of the federation.
//
// The fields of it are the ones the upstream backend reads out of the
// activities it receives.
//
// Source: packages/backend/src/core/activitypub/type.ts
type Activity struct {
	Object
}

// Actor returns the actor of an activity.
//
// The actor is either the identifier of the account or the account itself,
// and the upstream backend reads both the same way.
func (a Activity) Actor() (string, error) {
	return a.Reference("actor")
}

// Target returns the target of an activity.
func (a Activity) Target() (string, error) {
	return a.Reference("target")
}

// ObjectID returns the identifier of the object of an activity.
//
// The object of an activity is either the identifier of it or the object
// itself, and the upstream backend reads both the same way.
func (a Activity) ObjectID() (string, error) {
	return a.Reference("object")
}

// Signature is the signature of a document of the federation.
//
// The upstream backend reads the signature of a document when the signature
// of the request does not hold, and it accepts only the signature of the
// kind `RsaSignature2017`.
//
// Source: packages/backend/src/core/activitypub/type.ts
type Signature struct {
	Type           string
	Creator        string
	Domain         string
	Nonce          string
	Created        string
	SignatureValue string
}

// SignatureOf reads the signature of a document.
func (o Object) SignatureOf() (Signature, bool) {
	raw, ok := o["signature"].(map[string]any)
	if !ok {
		return Signature{}, false
	}
	signature := Signature{
		Type:           Object(raw).String("type"),
		Creator:        Object(raw).String("creator"),
		Domain:         Object(raw).String("domain"),
		Nonce:          Object(raw).String("nonce"),
		Created:        Object(raw).String("created"),
		SignatureValue: Object(raw).String("signatureValue"),
	}
	return signature, true
}

// IsActivityPubObject reports whether a document is an object of the
// federation.
func IsActivityPubObject(value any) bool {
	object, ok := value.(map[string]any)
	if !ok {
		return false
	}
	return Object(object).IsActivityPub()
}

// ContextNames returns the names of the contexts of a document, joined the
// way a log prints them.
func ContextNames(value any) string {
	object, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	return strings.Join(Object(object).Context(), ", ")
}
