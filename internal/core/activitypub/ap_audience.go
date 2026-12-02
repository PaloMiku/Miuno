/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
)

// The visibilities of a note of another instance.
//
// The upstream backend holds the visibility of a note as one of these four
// words, and it reads it out of the fields `to` and `cc` of the document of
// the note.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
const (
	// VisibilityPublic is the visibility of a note that everybody may read.
	VisibilityPublic = "public"

	// VisibilityHome is the visibility of a note that the accounts of the
	// instance and the accounts of the other networks may read.
	VisibilityHome = "home"

	// VisibilityFollowers is the visibility of a note that only the accounts
	// that follow the author of it may read.
	VisibilityFollowers = "followers"

	// VisibilitySpecified is the visibility of a note that only the accounts
	// that it names may read.
	VisibilitySpecified = "specified"
)

// The names that stand for the public collection of ActivityStreams.
//
// The upstream backend accepts three names for it, because the instances of
// the other networks write it in three ways.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
var publicCollectionNames = []string{
	"https://www.w3.org/ns/activitystreams#Public",
	"as:Public",
	"Public",
}

// AudienceService computes the audience of a note of another instance.
//
// The upstream backend computes it with the service `ApAudienceService`,
// which reads the fields `to` and `cc` of the document of the note and tells
// the visibility of the note out of them.
//
// The port declares the parts of the upstream backend that the service of it
// needs as interfaces, because the upstream backend reaches into the database
// of the instance in a way that the port does not.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
type AudienceService struct {
	// Persons reads the accounts of the other instances.
	//
	// The upstream backend reads them with the service `ApPersonService`.
	Persons PersonResolver
}

// ParseAudience returns the visibility of a note of another instance and the
// accounts that may read it.
//
// The upstream backend tells the visibility of the note out of the fields
// `to` and `cc` of the document of it, in this order:
//
//   - the note is public when the field `to` names the public collection;
//   - the note is for the accounts of the instance and of the other networks
//     when the field `cc` names the public collection;
//   - the note is for the accounts that follow the author of it when either
//     of the fields names the collection of the followers of the author;
//   - the note is for the accounts that it names otherwise.
//
// The accounts that the note names are the accounts that the fields `to` and
// `cc` name, and the upstream backend reads them out of the other instances,
// and it leaves out the ones it cannot read.
//
// The port answers with the same visibility and the same accounts, and it
// leaves out the accounts it cannot read as well, so that a note of an
// account that lies on a host that is not allowed never names an account.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
func (s *AudienceService) ParseAudience(ctx context.Context, actor *RemoteAccount, to APObject, cc APObject, resolver Resolver) (Audience, error) {
	toGroups, err := s.groupAudience(to, actor)
	if err != nil {
		return Audience{}, err
	}
	ccGroups, err := s.groupAudience(cc, actor)
	if err != nil {
		return Audience{}, err
	}

	others := uniqueStrings(append(append([]string{}, toGroups.other...), ccGroups.other...))

	mentioned := []RemoteAccount{}
	if s.Persons != nil {
		for _, id := range others {
			account, err := s.Persons.ResolvePerson(ctx, id, resolver)
			if err != nil || account == nil {
				continue
			}
			mentioned = append(mentioned, *account)
		}
	}

	if len(toGroups.public) > 0 {
		return Audience{Visibility: VisibilityPublic, MentionedUsers: mentioned}, nil
	}

	if len(ccGroups.public) > 0 {
		return Audience{Visibility: VisibilityHome, MentionedUsers: mentioned}, nil
	}

	if len(toGroups.followers) > 0 || len(ccGroups.followers) > 0 {
		return Audience{Visibility: VisibilityFollowers, MentionedUsers: mentioned}, nil
	}

	return Audience{
		Visibility:     VisibilitySpecified,
		MentionedUsers: mentioned,
		VisibleUsers:   mentioned,
	}, nil
}

// groupedAudience holds the addresses of an audience, sorted by the group of
// them.
//
// The upstream backend holds the groups in the type `GroupedAudience`, and
// it puts every address into exactly one of the three groups of it.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
type groupedAudience struct {
	// public holds the addresses that name the public collection.
	public []string

	// followers holds the addresses that name the collection of the
	// followers of the author.
	followers []string

	// other holds the addresses that name an account.
	other []string
}

// groupAudience sorts the addresses of an audience into the groups of them.
//
// The upstream backend puts an address into the group of the public
// collection when it names it, and it puts an address into the group of the
// followers of the author when it names the collection of them, and it puts
// every other address into the third group.
//
// The upstream backend removes the addresses that repeat from the third
// group, and it leaves the first two groups as they are.
//
// The upstream backend throws the error `cannot determine id` when one of the
// addresses holds no identifier, and the port throws the same error, because
// the audience of a note that names an object without an identifier cannot
// be told.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
func (s *AudienceService) groupAudience(value APObject, actor *RemoteAccount) (groupedAudience, error) {
	groups := groupedAudience{}

	ids, err := APIDs(value)
	if err != nil {
		return groups, err
	}

	for _, id := range ids {
		switch {
		case isPublicCollection(id):
			groups.public = append(groups.public, id)
		case s.isFollowersCollection(id, actor):
			groups.followers = append(groups.followers, id)
		default:
			groups.other = append(groups.other, id)
		}
	}

	groups.other = uniqueStrings(groups.other)

	return groups, nil
}

// isPublicCollection reports whether an address names the public collection
// of ActivityStreams.
//
// The upstream backend accepts three names for it, because the instances of
// the other networks write it in three ways.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
func isPublicCollection(id string) bool {
	for _, name := range publicCollectionNames {
		if id == name {
			return true
		}
	}
	return false
}

// isFollowersCollection reports whether an address names the collection of
// the followers of the author of a note.
//
// The upstream backend compares the address with the address of the
// collection of the followers of the author, and it falls back to the
// address that the author would have, when the author holds none.
//
// Source: packages/backend/src/core/activitypub/ApAudienceService.ts
func (s *AudienceService) isFollowersCollection(id string, actor *RemoteAccount) bool {
	if actor == nil {
		return false
	}

	if actor.FollowersURI != nil && *actor.FollowersURI != "" {
		return id == *actor.FollowersURI
	}

	return id == actor.URI+"/followers"
}

// uniqueStrings removes the addresses that repeat from a list of them.
//
// The upstream backend removes the addresses that repeat with the function
// `unique` of the library of the arrays of it, and it keeps the first of
// every group of the addresses that repeat.
//
// Source: packages/backend/src/misc/prelude/array.ts
func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
