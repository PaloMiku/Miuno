/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"net/url"
	"strings"
)

// URIParseResult is the answer of the reader of the addresses of the
// instance.
//
// The upstream backend holds it as the type `UriParseResult`, and it tells
// the addresses that the instance of the port wrote from the addresses of the
// other instances.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
type URIParseResult struct {
	// Local tells that the address was written by the instance of the port.
	Local bool

	// ID is the identifier of the row of the address in the database of the
	// instance, and it holds nothing when the address was not written by the
	// instance of the port.
	ID string

	// Type is the hint of the kind of the row of the address, such as
	// `notes` or `users`, and it holds nothing when the address was not
	// written by the instance of the port.
	Type string

	// Rest is the text that follows the identifier of the row of the
	// address, and it holds nothing when there is none.
	Rest *string

	// URI is the address of the row in the database of the instance, and it
	// holds nothing when the address was written by the instance of the port.
	URI string
}

// DBResolverService reads the documents of the federation out of the
// database of the instance of the port.
//
// The upstream backend reads them with the service `ApDbResolverService`,
// which looks the address of a document up in the tables of the instance
// before the network is used, so that the instance does not ask the other
// instances for the documents that it holds already.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
type DBResolverService struct {
	// Host is the name of the host of the instance of the port.
	Host string

	// InstanceURL is the address of the instance of the port.
	InstanceURL string

	// Accounts reads and writes the accounts of the other instances.
	Accounts AccountStore

	// Keys reads the keys of the accounts of the other instances.
	Keys PublicKeyStore

	// Notes reads and writes the notes of the other instances.
	Notes NoteStore

	// Persons reads the accounts of the other instances out of the
	// documents of them.
	Persons PersonResolver

	// Renderer builds the documents of the federation out of the rows of the
	// database of the instance.
	Renderer *Renderer

	// LocalNotes builds the document of a note of the instance.
	//
	// The upstream backend reads the note of the instance and the files, the
	// mentions and the question of it inside `resolveLocal`, because the
	// renderer of it reaches into the tables of the instance from six
	// directions. The port keeps the queries of the tables in the service of
	// the federation, so the reader of the documents asks it for the note and
	// the reader holds the rules of the address alone.
	//
	// Source: packages/backend/src/core/activitypub/ApResolverService.ts
	LocalNotes LocalNoteRenderer
}

// LocalNoteRenderer builds the document of a note of the instance.
//
// The upstream backend builds it with the method `renderNote` of the service
// `ApRendererService`, which reads the files, the mentions, the question and
// the answer of the note out of the tables of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type LocalNoteRenderer interface {
	// RenderLocalNote returns the document of the note with the identifier,
	// and nothing when the instance holds no such note.
	//
	// dive tells whether the note that the note answers is written into the
	// document of it whole. The upstream backend asks for the whole document
	// when one of its own notes is read by the address of it, so that the
	// other instances do not have to ask for the note that it answers, and it
	// writes the address of that note when the note is delivered to them.
	//
	// Source: packages/backend/src/core/activitypub/ApResolverService.ts
	RenderLocalNote(ctx context.Context, noteID string, dive bool) (IObject, error)
}

// ParseURI tells an address that the instance of the port wrote from an
// address of another instance.
//
// The upstream backend reads the address out of the document with the helper
// `getApId`, and it compares the host of it with the host of the instance of
// the port, in the punycode on both sides.
//
// The upstream backend splits the path of the address into the kind of the
// row and the identifier of it, and it keeps the text that follows the
// identifier of the row.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *DBResolverService) ParseURI(value APObject) (URIParseResult, error) {
	address, err := APID(value)
	if err != nil {
		return URIParseResult{}, err
	}

	parsed, err := url.Parse(address)
	if err != nil {
		return URIParseResult{}, err
	}

	if punyHostName(parsed.Host) != punyHostName(s.Host) {
		return URIParseResult{Local: false, URI: parsed.String()}, nil
	}

	parts := strings.Split(strings.TrimPrefix(parsed.Path, "/"), "/")
	if len(parts) == 1 && parts[0] == "" {
		parts = nil
	}

	kind := ""
	id := ""
	if len(parts) > 0 {
		kind = parts[0]
	}
	if len(parts) > 1 {
		id = parts[1]
	}

	var rest *string
	if len(parts) > 2 {
		text := strings.Join(parts[2:], "/")
		rest = &text
	}

	return URIParseResult{Local: true, Type: kind, ID: id, Rest: rest}, nil
}

// GetNoteFromAPID returns the note of the instance that the address names.
//
// The upstream backend looks the note of the instance up by the identifier of
// it, and it looks the note of another instance up by the address of it.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *DBResolverService) GetNoteFromAPID(ctx context.Context, value APObject) (*RemoteNote, error) {
	parsed, err := s.ParseURI(value)
	if err != nil {
		return nil, err
	}

	if s.Notes == nil {
		return nil, newAPError("the store of the notes is missing")
	}

	if parsed.Local {
		if parsed.Type != "notes" {
			return nil, nil
		}
		return s.findNoteByID(ctx, parsed.ID)
	}

	return s.Notes.FindNoteByURI(ctx, parsed.URI)
}

// GetUserFromAPID returns the account of the instance that the address names.
//
// The upstream backend looks the account of the instance up by the identifier
// of it, and it looks the account of another instance up by the address of
// it.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *DBResolverService) GetUserFromAPID(ctx context.Context, value APObject) (*RemoteAccount, error) {
	parsed, err := s.ParseURI(value)
	if err != nil {
		return nil, err
	}

	if s.Accounts == nil {
		return nil, newAPError("the store of the accounts is missing")
	}

	if parsed.Local {
		if parsed.Type != "users" {
			return nil, nil
		}
		return s.Accounts.FindPersonByID(ctx, parsed.ID)
	}

	return s.Accounts.FindPersonByURI(ctx, parsed.URI)
}

// GetAuthUserFromAPID returns the account of another instance that the
// address names, and the key of it.
//
// The upstream backend resolves the account of the address first, because the
// key of an account is written into the table of the keys of the instance
// under the identifier of the account.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *DBResolverService) GetAuthUserFromAPID(ctx context.Context, uri string) (*RemoteAccount, *PersonPublicKey, error) {
	if s.Persons == nil {
		return nil, nil, newAPError("the reader of the accounts of the other instances is missing")
	}

	account, err := s.Persons.ResolvePerson(ctx, uri, nil)
	if err != nil {
		return nil, nil, err
	}
	if account == nil {
		return nil, nil, nil
	}

	key, err := s.findKeyByUserID(ctx, account.ID)
	if err != nil {
		return nil, nil, err
	}

	return account, key, nil
}

// ResolveLocal returns the document of the federation that the address names,
// when the address lies on the instance of the port.
//
// The upstream backend reads the document of a note of the instance out of
// the table of the notes of it, and it writes the document of a note of the
// instance into the answer of the instance, the way the upstream
// `ActivityPubServerService` writes it.
//
// The port reads the documents of the notes and of the accounts out of the
// rows of the database of the instance, and it builds them with the renderer
// of this package.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func (s *DBResolverService) ResolveLocal(ctx context.Context, url string) (IObject, error) {
	parsed, err := s.ParseURI(url)
	if err != nil {
		return nil, err
	}
	if !parsed.Local {
		return nil, newAPError("resolveLocal: not local")
	}
	if s.Renderer == nil {
		return nil, newAPError("resolveLocal: the renderer is missing")
	}

	switch parsed.Type {
	case "notes":
		if s.LocalNotes == nil {
			return nil, newAPError("resolveLocal: the reader of the notes of the instance is missing")
		}

		// The upstream backend reads the note of the instance with all of its
		// parts: a document that is written without the files, the mentions,
		// the quote and the question of the note tells the other instances
		// that the note holds nothing but its text, and the answer to it is a
		// note whose files and question are lost.
		document, err := s.LocalNotes.RenderLocalNote(ctx, parsed.ID, true)
		if err != nil {
			return nil, err
		}
		if document == nil {
			return nil, newAPError("resolveLocal: the note %s does not exist", parsed.ID)
		}
		return document, nil
	case "users":
		account, err := s.Accounts.FindPersonByID(ctx, parsed.ID)
		if err != nil {
			return nil, err
		}
		if account == nil {
			return nil, newAPError("resolveLocal: the account %s does not exist", parsed.ID)
		}
		return s.Renderer.RenderPerson(&LocalUser{
			ID:                           account.ID,
			Username:                     account.Username,
			Name:                         account.Name,
			PublicKeyPEM:                 "",
			Tags:                         account.Tags,
			IsLocked:                     account.IsLocked,
			IsBot:                        account.IsBot,
			IsCat:                        account.IsCat,
			AlsoKnownAs:                  account.AlsoKnownAs,
			MovedToURI:                   account.MovedToURI,
			MakeNotesFollowersOnlyBefore: nil,
			MakeNotesHiddenBefore:        nil,
		})
	default:
		return nil, newAPError("resolveLocal: type %s unhandled", parsed.Type)
	}
}

// findNoteByID returns the note of the instance with the identifier.
//
// The upstream backend looks the note of the instance up by the identifier of
// it in the repository of the notes (`getNoteFromApId`), and the row of a
// note of the instance holds no address, so the store is asked for the
// identifier and not for an address.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *DBResolverService) findNoteByID(ctx context.Context, id string) (*RemoteNote, error) {
	if s.Notes == nil {
		return nil, newAPError("the store of the notes is missing")
	}
	return s.Notes.FindNoteByID(ctx, id)
}

// PublicKeyStore reads the keys of the accounts of the other instances.
//
// The upstream backend reads them out of the table of the keys of the
// instance, and it looks them up by the name of the key and by the
// identifier of the account.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
type PublicKeyStore interface {
	// FindPublicKeyByUserID returns the key of the account of another
	// instance with the identifier, and nothing when the instance holds no
	// such key.
	FindPublicKeyByUserID(ctx context.Context, userID string) (*PersonPublicKey, error)

	// FindPublicKeyByKeyID returns the key of the account of another
	// instance that the name of the key names, and the identifier of the
	// account that the key belongs to, and nothing when the instance holds
	// no such key.
	FindPublicKeyByKeyID(ctx context.Context, keyID string) (*PersonPublicKey, string, error)
}

// GetAuthUserFromKeyID returns the account of another instance that the name
// of the key names, and the key of it.
//
// The upstream backend looks the key up by the name of it, and it looks the
// account of it up by the identifier of the account that the key belongs to.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *DBResolverService) GetAuthUserFromKeyID(ctx context.Context, keyID string) (*RemoteAccount, *PersonPublicKey, error) {
	if s.Keys == nil {
		return nil, nil, newAPError("the store of the keys is missing")
	}

	key, ownerID, err := s.Keys.FindPublicKeyByKeyID(ctx, keyID)
	if err != nil {
		return nil, nil, err
	}
	if key == nil {
		return nil, nil, nil
	}

	if s.Accounts == nil {
		return nil, nil, newAPError("the store of the accounts is missing")
	}

	account, err := s.Accounts.FindPersonByID(ctx, ownerID)
	if err != nil {
		return nil, nil, err
	}
	if account == nil {
		return nil, nil, nil
	}

	return account, key, nil
}

// findKeyByUserID returns the key of the account of another instance.
//
// The upstream backend reads the key out of the table of the keys of the
// instance, under the identifier of the account.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *DBResolverService) findKeyByUserID(ctx context.Context, userID string) (*PersonPublicKey, error) {
	if s.Keys == nil {
		return nil, newAPError("the store of the keys is missing")
	}

	return s.Keys.FindPublicKeyByUserID(ctx, userID)
}
