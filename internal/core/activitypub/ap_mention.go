/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import "context"

// APMention is an account of another instance that a note mentions.
//
// The upstream backend reads the mentions of a note out of the field `tag` of
// the document of it, and it keeps only the tags that are of the kind
// `Mention` and that hold an address.
//
// The port names it differently from the mention of the renderer, because
// the mention of the renderer holds the account of the mention in the
// database of the instance, and this one holds the address of the account in
// the document of the note.
//
// Source: packages/backend/src/core/activitypub/models/ApMentionService.ts
type APMention struct {
	// Href is the address of the account of the mention.
	Href string

	// Name is the name of the account of the mention, such as
	// `@alice@example.com`.
	Name string
}

// PersonResolver resolves the account of a mention.
//
// The upstream backend resolves the account of a mention with the service
// `ApPersonService`, which reads the account out of the database of the
// instance and fetches it from the instance of it when the instance holds no
// such account.
//
// The port declares the resolver as an interface, because the service of the
// upstream backend and the service of the port reach into the database of the
// instance in different ways, and because the upstream backend holds a
// circular reference between the two of them.
//
// Source: packages/backend/src/core/activitypub/models/ApMentionService.ts
type PersonResolver interface {
	// ResolvePerson returns the account of the instance that the address
	// names.
	ResolvePerson(ctx context.Context, uri string, resolver Resolver) (*RemoteAccount, error)
}

// ExtractApMentionObjects reads the mentions of a note out of the tags of it.
//
// The upstream backend reads the mentions of a note out of the field `tag` of
// the document of it, and it keeps only the tags that are of the kind
// `Mention` and that hold an address.
//
// Source: packages/backend/src/core/activitypub/models/ApMentionService.ts
func ExtractApMentionObjects(tags APObject) []APMention {
	if tags == nil {
		return []APMention{}
	}

	out := make([]APMention, 0)
	for _, item := range toArrayAP(tags) {
		object, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if !IsMention(object) {
			continue
		}

		href, _ := object["href"].(string)
		name, _ := object["name"].(string)

		out = append(out, APMention{Href: href, Name: name})
	}

	return out
}

// MentionService reads the accounts that a note mentions.
//
// The upstream backend reads the accounts of the mentions of a note with the
// service `ApMentionService`, and it resolves every mention of the note into
// an account of the instance.
//
// The port asks the caller for the resolution of the mentions, because the
// service of the upstream backend and the service of the port reach into the
// database of the instance in different ways.
//
// Source: packages/backend/src/core/activitypub/models/ApMentionService.ts
type MentionService struct {
	// Persons resolves the account of a mention.
	//
	// The upstream backend resolves the account of a mention with the
	// service `ApPersonService`, and it reads the account out of the
	// database of the instance when the instance holds it already.
	Persons PersonResolver
}

// ExtractApMentions reads the accounts that a note mentions.
//
// The upstream backend reads the addresses of the mentions of the note, and it
// removes the addresses that repeat from them, and it resolves every address
// of them into an account of the instance.
//
// The upstream backend refuses the note that mentions an account that cannot
// be resolved, and it keeps the other accounts of the note.
//
// Source: packages/backend/src/core/activitypub/models/ApMentionService.ts
func (s *MentionService) ExtractApMentions(ctx context.Context, tags APObject, resolver Resolver) ([]RemoteAccount, error) {
	mentions := ExtractApMentionObjects(tags)
	if len(mentions) == 0 {
		return []RemoteAccount{}, nil
	}

	hrefs := make([]string, 0, len(mentions))
	for _, mention := range mentions {
		hrefs = append(hrefs, mention.Href)
	}
	hrefs = uniqueAP(hrefs)

	out := make([]RemoteAccount, 0, len(hrefs))
	for _, href := range hrefs {
		account, err := s.resolve(ctx, href, resolver)
		if err != nil {
			// The upstream backend keeps the accounts that it can resolve
			// when one of the mentions of the note cannot be resolved.
			continue
		}
		if account == nil {
			continue
		}
		out = append(out, *account)
	}

	return out, nil
}

// resolve resolves the account of a mention.
//
// The upstream backend resolves the account of a mention with the service
// `ApPersonService`, and it refuses the account that the service cannot
// resolve.
func (s *MentionService) resolve(ctx context.Context, href string, resolver Resolver) (*RemoteAccount, error) {
	if s == nil || s.Persons == nil {
		return nil, newAPError("extractApMentions: the resolver of the accounts is missing")
	}
	return s.Persons.ResolvePerson(ctx, href, resolver)
}
