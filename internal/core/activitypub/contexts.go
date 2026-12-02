/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

// The names of the contexts of the documents of the federation.
//
// The upstream backend builds its documents with the context of
// ActivityStreams and the context of the security of it, and it adds the
// definitions of the extensions of Misskey and of Mastodon to them.
//
// The package `internal/core/jsonld` holds the same two names, and the port
// reads the documents of the federation with them. The port keeps the names
// here as well, because the renderer of this package writes the contexts
// into the documents that it builds, and the writer of a document needs the
// names of the contexts of it.
//
// Source: packages/backend/src/core/activitypub/misc/contexts.ts
var (
	// ActivityStreamsContext is the context of the objects of the
	// ActivityStreams.
	ActivityStreamsContext = "https://www.w3.org/ns/activitystreams"

	// SecurityContext is the context of the security of the objects of the
	// ActivityStreams, which holds the keys of the accounts.
	SecurityContext = "https://w3id.org/security/v1"
)

// ContextIRIs are the names of the contexts of the documents of the
// federation.
//
// The upstream backend writes them into every document that it builds, in
// this order.
//
// Source: packages/backend/src/core/activitypub/misc/contexts.ts
var ContextIRIs = []string{
	ActivityStreamsContext,
	SecurityContext,
}

// ExtensionContext is the context of the extensions of the documents of the
// federation.
//
// The upstream backend writes the definitions of the extensions of Misskey
// and of Mastodon inline into the document, because the instances of the
// other networks read the fields of them under the names of Misskey.
//
// The definitions are a map of the names of the fields to the terms of the
// vocabularies they stand for, and the port keeps them as they are, because
// the instances of the other networks read them.
//
// Source: packages/backend/src/core/activitypub/misc/contexts.ts
var ExtensionContext = map[string]any{
	// The key of an account, which the upstream backend writes with the
	// vocabulary of the security of it.
	"Key": "sec:Key",

	// The fields that the upstream backend adds to the documents of
	// ActivityStreams, which stand for themselves alone.
	"manuallyApprovesFollowers": "as:manuallyApprovesFollowers",
	"sensitive":                 "as:sensitive",
	"Hashtag":                   "as:Hashtag",
	"quoteUrl":                  "as:quoteUrl",

	// The quote post of FEP-044f, whose field the port writes beside the
	// fields of Misskey, and the field of Fedibird that the software of the
	// older quote posts reads.
	//
	// Source: https://w3id.org/fep/044f
	"quote":    map[string]any{"@id": "https://w3id.org/fep/044f#quote", "@type": "@id"},
	"quoteUri": "http://fedibird.com/ns#quoteUri",

	// The fields of Mastodon, which stand under the vocabulary of it.
	"toot":         "http://joinmastodon.org/ns#",
	"Emoji":        "toot:Emoji",
	"featured":     "toot:featured",
	"discoverable": "toot:discoverable",

	// The fields of the schema, which stand under the vocabulary of it.
	"schema":        "http://schema.org#",
	"PropertyValue": "schema:PropertyValue",
	"value":         "schema:value",

	// The fields of Misskey, which stand under the vocabulary of it.
	"misskey":                               "https://misskey-hub.net/ns#",
	"_misskey_content":                      "misskey:_misskey_content",
	"_misskey_quote":                        "misskey:_misskey_quote",
	"_misskey_reaction":                     "misskey:_misskey_reaction",
	"_misskey_votes":                        "misskey:_misskey_votes",
	"_misskey_summary":                      "misskey:_misskey_summary",
	"_misskey_followedMessage":              "misskey:_misskey_followedMessage",
	"_misskey_requireSigninToViewContents":  "misskey:_misskey_requireSigninToViewContents",
	"_misskey_makeNotesFollowersOnlyBefore": "misskey:_misskey_makeNotesFollowersOnlyBefore",
	"_misskey_makeNotesHiddenBefore":        "misskey:_misskey_makeNotesHiddenBefore",
	"_misskey_license":                      "misskey:_misskey_license",
	"freeText": map[string]any{
		"@id":   "misskey:freeText",
		"@type": "schema:text",
	},
	"isCat": "misskey:isCat",

	// The fields of the card of the addresses, which stand under the
	// vocabulary of it.
	"vcard": "http://www.w3.org/2006/vcard/ns#",
}

// Context returns the contexts of the documents that the port builds.
//
// The upstream backend writes the names of the two contexts of the federation
// and the definitions of the extensions of it into every document that it
// builds.
//
// Source: packages/backend/src/core/activitypub/misc/contexts.ts
func Context() []any {
	return []any{
		ActivityStreamsContext,
		SecurityContext,
		ExtensionContext,
	}
}
