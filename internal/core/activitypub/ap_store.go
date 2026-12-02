/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/pollqueue"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/search"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// queriesOf returns the compiled queries of a store.
//
// The composition root hands the queries to some of the stores and not to
// the others, so a store without them builds them from its pool.
func queriesOf(pool *db.Pool, queries *sqlc.Queries) *sqlc.Queries {
	if queries != nil {
		return queries
	}
	return sqlc.New(pool)
}

// SQLPersonStore reads and writes the accounts of the other instances out
// of the database of the instance.
//
// The upstream backend reads and writes the accounts of the other instances
// with the repositories of the users, the profiles and the keys of the
// instance, and the port reads and writes them with the queries of this file.
//
// The port reads the rows of the accounts of the other instances with the
// list of the columns of the package `model`, so that the columns of the
// rows of the accounts cannot drift between the packages of the port.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
type SQLPersonStore struct {
	// Pool is the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Now returns the moment of the port.
	//
	// The upstream backend writes the moment of the present into the column
	// `lastFetchedAt` of the account of another instance, and the port takes
	// the clock of it as an argument, so that the rows that the tests write
	// are the same every time they are written.
	Now func() time.Time
}

// now returns the moment of the port.
func (s *SQLPersonStore) now() time.Time {
	if s.Now == nil {
		return time.Now().UTC()
	}
	return s.Now().UTC()
}

// FindPersonByURI returns the account of the instance that the address names.
//
// The upstream backend looks the account up by the address of it.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *SQLPersonStore) FindPersonByURI(ctx context.Context, uri string) (*RemoteAccount, error) {
	user, err := queriesOf(s.Pool, s.Queries).FederationUserOfURIActive(ctx, &uri)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("activitypub: find the account of another instance: %w", err)
	}

	return accountOf(&user), nil
}

// FindPersonByID returns the account of the instance with the identifier.
//
// The upstream backend looks the account up by the identifier of it.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *SQLPersonStore) FindPersonByID(ctx context.Context, id string) (*RemoteAccount, error) {
	user, err := queriesOf(s.Pool, s.Queries).FederationUserOfIDActive(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("activitypub: find the account of another instance: %w", err)
	}

	return accountOf(&user), nil
}

// InsertPerson writes the account of another instance into the database of
// the instance.
//
// The upstream backend writes the account, the profile of it and the key of
// it in one transaction, and it writes the moment of the present into the
// column `lastFetchedAt` of the account.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *SQLPersonStore) InsertPerson(ctx context.Context, document PersonDocument) error {
	account := document.Account

	// The name of an account of another instance is written into the column
	// of the instance, and the column is shown to the accounts of the
	// instance. The characters that write the direction of the text are
	// stripped out of it here, so that the column holds none of them however
	// the account was read.
	account.Name = strippedName(account.Name)

	id := mid.AID(s.now())

	fields, err := json.Marshal(fieldsOf(document.Profile.Fields))
	if err != nil {
		return fmt.Errorf("activitypub: write the fields of the profile: %w", err)
	}

	err = db.Transaction(ctx, s.Pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)

		if err := q.FederationUserCreate(ctx, sqlc.FederationUserCreateParams{
			ID:                           id,
			Username:                     account.Username,
			UsernameLower:                account.UsernameLower,
			Name:                         account.Name,
			Host:                         account.Host,
			Inbox:                        account.Inbox,
			SharedInbox:                  account.SharedInbox,
			URI:                          account.URI,
			FollowersURI:                 account.FollowersURI,
			Featured:                     account.Featured,
			Tags:                         account.Tags,
			Emojis:                       account.Emojis,
			IsLocked:                     account.IsLocked,
			IsBot:                        account.IsBot,
			IsCat:                        account.IsCat,
			IsExplorable:                 account.IsExplorable,
			RequireSigninToViewContents:  account.RequireSigninToViewContents,
			MakeNotesFollowersOnlyBefore: account.MakeNotesFollowersOnlyBefore,
			MakeNotesHiddenBefore:        account.MakeNotesHiddenBefore,
			MovedToURI:                   account.MovedToURI,
			AlsoKnownAs:                  sqlc.JoinSimpleArray(account.AlsoKnownAs),
			AvatarURL:                    account.AvatarURL,
			BannerURL:                    account.BannerURL,
		}); err != nil {
			return fmt.Errorf("activitypub: insert the account of another instance: %w", err)
		}

		if err := q.FederationUserProfileCreate(ctx, sqlc.FederationUserProfileCreateParams{
			UserID:              id,
			Description:         document.Profile.Description,
			FollowedMessage:     document.Profile.FollowedMessage,
			URL:                 document.Profile.URL,
			Fields:              fields,
			FollowingVisibility: sqlc.UserProfileFollowingvisibilityEnum(document.Profile.FollowingVisibility),
			FollowersVisibility: sqlc.UserProfileFollowersvisibilityEnum(document.Profile.FollowersVisibility),
			Birthday:            document.Profile.Birthday,
			Location:            document.Profile.Location,
			UserHost:            &account.Host,
		}); err != nil {
			return fmt.Errorf("activitypub: insert the profile of the account of another instance: %w", err)
		}

		if document.Key != nil {
			if err := q.FederationUserPublicKeyCreate(ctx, sqlc.FederationUserPublicKeyCreateParams{
				UserID: id,
				KeyID:  document.Key.KeyID,
				KeyPem: document.Key.KeyPEM,
			}); err != nil {
				return fmt.Errorf("activitypub: insert the key of the account of another instance: %w", err)
			}
		}

		// Keep the instance visible and its user count consistent with the
		// account, including when several accounts are discovered together.
		if err := q.InstanceAddUser(ctx, sqlc.InstanceAddUserParams{
			ID:               mid.AID(s.now()),
			FirstRetrievedAt: sqlc.At(s.now()),
			Host:             account.Host,
		}); err != nil {
			return fmt.Errorf("activitypub: record the instance of the account: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	// The chart of the instance the account came from counts the account,
	// the way the upstream backend counts it beside the register of the
	// instance (ApPersonService.ts:451). The chart is written beside the
	// work of the store, and a chart that cannot be written leaves the
	// account in the database all the same.
	if err := chart.InstanceNewUser(ctx, s.Pool, account.Host); err != nil {
		slog.Default().Warn("activitypub: the chart of the instance was not written", "host", account.Host, "error", err)
	}

	return nil
}

// UpdatePerson writes the changes of the account of another instance into the
// database of the instance.
//
// The upstream backend writes the changes of the account, of the profile of it
// and of the key of it in one transaction.
//
// The moment before which the notes of the account are hidden or only for the
// accounts that follow it, and the telling that the contents of the account
// are only for the accounts that signed in, are read from the document of the
// account when the account arrives at the instance, and the reading of the
// changes of the account leaves them as they are: the upstream backend writes
// them only when the account is created, and it does not read them again when
// the account is read anew.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts
func (s *SQLPersonStore) UpdatePerson(ctx context.Context, document PersonDocument) error {
	account := document.Account

	// The name of an account of another instance is written into the column
	// of the instance, and the column is shown to the accounts of the
	// instance. The characters that write the direction of the text are
	// stripped out of it here, so that the column holds none of them however
	// the account was read.
	account.Name = strippedName(account.Name)

	fields, err := json.Marshal(fieldsOf(document.Profile.Fields))
	if err != nil {
		return fmt.Errorf("activitypub: write the fields of the profile: %w", err)
	}

	return db.Transaction(ctx, s.Pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)

		if err := q.FederationUserUpdate(ctx, sqlc.FederationUserUpdateParams{
			ID:           account.ID,
			Name:         account.Name,
			Inbox:        account.Inbox,
			SharedInbox:  account.SharedInbox,
			URI:          account.URI,
			FollowersURI: account.FollowersURI,
			Featured:     account.Featured,
			Tags:         account.Tags,
			Emojis:       account.Emojis,
			IsLocked:     account.IsLocked,
			IsBot:        account.IsBot,
			IsCat:        account.IsCat,
			IsExplorable: account.IsExplorable,
			MovedToURI:   account.MovedToURI,
			AlsoKnownAs:  sqlc.JoinSimpleArray(account.AlsoKnownAs),
			AvatarURL:    account.AvatarURL,
			BannerURL:    account.BannerURL,
		}); err != nil {
			return fmt.Errorf("activitypub: update the account of another instance: %w", err)
		}

		if err := q.FederationUserProfileUpdate(ctx, sqlc.FederationUserProfileUpdateParams{
			UserID:              account.ID,
			Description:         document.Profile.Description,
			FollowedMessage:     document.Profile.FollowedMessage,
			URL:                 document.Profile.URL,
			Fields:              fields,
			FollowingVisibility: sqlc.UserProfileFollowingvisibilityEnum(document.Profile.FollowingVisibility),
			FollowersVisibility: sqlc.UserProfileFollowersvisibilityEnum(document.Profile.FollowersVisibility),
			Birthday:            document.Profile.Birthday,
			Location:            document.Profile.Location,
		}); err != nil {
			return fmt.Errorf("activitypub: update the profile of the account of another instance: %w", err)
		}

		if document.Key != nil {
			if err := q.FederationUserPublicKeyUpdate(ctx, sqlc.FederationUserPublicKeyUpdateParams{
				UserID: account.ID,
				KeyID:  document.Key.KeyID,
				KeyPem: document.Key.KeyPEM,
			}); err != nil {
				return fmt.Errorf("activitypub: update the key of the account of another instance: %w", err)
			}
		}

		return nil
	})
}

// UpdatePersonFeatured writes the notes that the featured collection of an
// account of another instance holds into the database of the instance, and
// it takes the ones the account held there already out in the same change.
//
// The upstream backend writes the pins of the account in one transaction
// with the taking out of the ones the account held, and it makes the
// identifier of every pin under the moment of the one before it, so that
// the order of the collection of the account stays the order of the pins.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:703
func (s *SQLPersonStore) UpdatePersonFeatured(ctx context.Context, userID string, noteIDs []string) error {
	return db.Transaction(ctx, s.Pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)

		if err := q.UserPinsOfUserDelete(ctx, userID); err != nil {
			return fmt.Errorf("activitypub: take the pinned notes of the account %s out: %w", userID, err)
		}

		// The order of the pins of the account is the order of the notes in
		// the collection of them, and the readers of the pins of the account
		// read them by the identifier from the latest one back, so the
		// identifier of every pin is made under the moment of the one in
		// front of it.
		now := s.now()
		for i, noteID := range noteIDs {
			id := mid.AID(now.Add(time.Duration(-i) * time.Second))
			if err := q.UserPinCreate(ctx, sqlc.UserPinCreateParams{
				ID:     id,
				UserID: userID,
				NoteID: noteID,
			}); err != nil {
				return fmt.Errorf("activitypub: pin the note %s of the account %s: %w", noteID, userID, err)
			}
		}

		return nil
	})
}

// SQLPublicKeyStore reads the keys of the accounts of the other instances.
//
// The upstream backend reads them out of the table of the keys of the
// instance, and it looks them up by the name of the key and by the
// identifier of the account.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
type SQLPublicKeyStore struct {
	// Pool is the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries
}

// FindPublicKeyByUserID returns the key of the account of another instance
// with the identifier.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *SQLPublicKeyStore) FindPublicKeyByUserID(ctx context.Context, userID string) (*PersonPublicKey, error) {
	row, err := queriesOf(s.Pool, s.Queries).FederationUserPublicKeyOfUser(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("activitypub: read the key of the account: %w", err)
	}

	return &PersonPublicKey{KeyID: row.KeyID, KeyPEM: row.KeyPem}, nil
}

// FindPublicKeyByKeyID returns the key of the account of another instance
// that the name of the key names, and the identifier of the account that the
// key belongs to.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *SQLPublicKeyStore) FindPublicKeyByKeyID(ctx context.Context, keyID string) (*PersonPublicKey, string, error) {
	row, err := queriesOf(s.Pool, s.Queries).FederationUserPublicKeyOfKeyID(ctx, keyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", nil
		}
		return nil, "", fmt.Errorf("activitypub: read the key of the account: %w", err)
	}

	return &PersonPublicKey{KeyID: row.KeyID, KeyPEM: row.KeyPem}, row.UserID, nil
}

// SQLNoteStore reads and writes the notes of the other instances out of the
// database of the instance.
//
// The upstream backend reads and writes the notes of the other instances with
// the repositories of the notes of the instance, and the port reads and
// writes them with the queries of this file.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
type SQLNoteStore struct {
	// Pool is the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries

	// Config is the configuration of the instance.
	//
	// The notes of the other instances join the index of the search when the
	// scope of the instance is the whole instance, and the configuration is
	// what tells the store whether the instance has a server of the search.
	Config *config.Config

	// Queue holds the jobs of the instance, so that the store puts the
	// telling of the end of a question of another instance into the queue
	// of the notifications of the ended polls. A store that holds no queue
	// puts no telling into it.
	Queue queue.Backend

	// Now returns the moment of the port.
	//
	// The upstream backend writes the moment of the present into the
	// identifier of a note of another instance, and the port takes the clock
	// of it as an argument, so that the rows that the tests write are the
	// same every time they are written.
	Now func() time.Time
}

// now returns the moment of the port.
func (s *SQLNoteStore) now() time.Time {
	if s.Now == nil {
		return time.Now().UTC()
	}
	return s.Now().UTC()
}

// FindNoteByURI returns the note of the instance that the address names.
//
// The upstream backend looks the note up by the address of it.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *SQLNoteStore) FindNoteByURI(ctx context.Context, uri string) (*RemoteNote, error) {
	note, err := queriesOf(s.Pool, s.Queries).FederationNoteOfURI(ctx, &uri)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("activitypub: find the note of another instance: %w", err)
	}

	return noteOf(&note), nil
}

// FindNoteByID returns the note of the instance with the identifier.
//
// The upstream backend looks the note of the instance up by the identifier of
// it in the repository of the notes (`getNoteFromApId`), and the row of a
// note of the instance holds no address.
//
// Source: packages/backend/src/core/activitypub/ApDbResolverService.ts
func (s *SQLNoteStore) FindNoteByID(ctx context.Context, id string) (*RemoteNote, error) {
	note, err := queriesOf(s.Pool, s.Queries).NoteOfID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("activitypub: find the note of the instance: %w", err)
	}

	return noteOf(&note), nil
}

// InsertNote writes the note of another instance into the database of the
// instance.
//
// The upstream backend writes the note and the question of it in one
// transaction, and it writes the hosts of the author, of the author of the
// note that the note answers and of the author of the note that the note
// quotes into the row of the note, because the queries of the instance read
// the hosts out of the columns of them without joining the table of the
// accounts.
//
// Source: packages/backend/src/core/NoteCreateService.ts
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts
func (s *SQLNoteStore) InsertNote(ctx context.Context, note RemoteNote) error {
	// The upstream backend writes the moment of the creation of the note of
	// another instance into the identifier of the note, and the moment of the
	// document of the note is the moment of the creation of it.
	createdAt := s.now()
	if note.CreatedAt != nil {
		createdAt = *note.CreatedAt
	}

	id := mid.AID(createdAt)

	mentioned, err := json.Marshal(note.MentionedRemoteUsers)
	if err != nil {
		return fmt.Errorf("activitypub: write the mentioned accounts of the note: %w", err)
	}

	visibility := note.Visibility
	if visibility == "" {
		visibility = "public"
	}

	if err := db.Transaction(ctx, s.Pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)

		if err := q.NoteCreate(ctx, sqlc.NoteCreateParams{
			ID:                   id,
			ReplyID:              note.ReplyID,
			RenoteID:             note.RenoteID,
			Text:                 note.Text,
			CW:                   note.CW,
			UserID:               note.UserID,
			LocalOnly:            false,
			Visibility:           sqlc.NoteVisibilityEnum(visibility),
			FileIDs:              nonNil(note.FileIDs),
			AttachedFileTypes:    nonNil(note.AttachedFileTypes),
			VisibleUserIDs:       nonNil(note.VisibleUserIDs),
			Mentions:             note.Mentions,
			Emojis:               note.Emojis,
			Tags:                 note.Tags,
			HasPoll:              note.HasPoll,
			ReplyUserID:          note.ReplyUserID,
			RenoteUserID:         note.RenoteUserID,
			URI:                  &note.URI,
			URL:                  note.URL,
			UserHost:             note.UserHost,
			ReplyUserHost:        note.ReplyUserHost,
			RenoteUserHost:       note.RenoteUserHost,
			MentionedRemoteUsers: mentioned,
		}); err != nil {
			return fmt.Errorf("activitypub: insert the note of another instance: %w", err)
		}

		// The upstream backend writes the note of another instance through
		// the service of the notes of the instance, and that service counts
		// the reply in the note it answers. A note of another instance that
		// answers a note of the instance raises the count of the replies of
		// that note the same way.
		//
		// Source: packages/backend/src/core/NoteCreateService.ts
		if note.ReplyID != nil && *note.ReplyID != "" {
			if err := q.NoteRepliesCountIncrease(ctx, *note.ReplyID); err != nil {
				return fmt.Errorf("activitypub: raise the reply count of the note: %w", err)
			}
		}

		if note.Poll != nil {
			votes := make([]int32, len(note.Poll.Choices))
			for i, count := range note.Poll.Votes {
				if i < len(votes) {
					votes[i] = int32(count)
				}
			}

			if err := q.NotePollCreate(ctx, sqlc.NotePollCreateParams{
				NoteID:         id,
				ExpiresAt:      momentAt(note.Poll.ExpiresAt),
				Multiple:       note.Poll.Multiple,
				Choices:        note.Poll.Choices,
				Votes:          votes,
				NoteVisibility: sqlc.PollNotevisibilityEnum(visibility),
				UserID:         note.UserID,
				UserHost:       note.UserHost,
			}); err != nil {
				return fmt.Errorf("activitypub: insert the question of the note of another instance: %w", err)
			}
		}

		return nil
	}); err != nil {
		return err
	}

	// The note of another instance joins the index of the search when the
	// scope of the instance is the whole of the instance. The store writes
	// the note rather than the service of the notes of the instance, so the
	// write to the index happens here as well.
	search.IndexNote(s.Config, &sqlc.Note{
		ID:         id,
		Text:       note.Text,
		CW:         note.CW,
		UserID:     note.UserID,
		Visibility: sqlc.NoteVisibilityEnum(visibility),
		Tags:       note.Tags,
		UserHost:   note.UserHost,
	})

	// The upstream backend tells the accounts of the instance that the poll
	// of a note of another instance is over as well: an account of the
	// instance may vote for the poll, and the telling of the end of it
	// reaches the accounts that voted for it when the poll ends, whatever
	// instance the note came from. The telling waits in the queue of the
	// instance until the moment that the poll ends, and a moment that lies
	// in the past tells the accounts at once.
	//
	// Source: packages/backend/src/core/NoteCreateService.ts
	if note.Poll != nil && note.Poll.ExpiresAt != nil {
		if err := pollqueue.Enqueue(ctx, s.Queue, id, *note.Poll.ExpiresAt); err != nil {
			slog.Default().Warn("activitypub: put the telling of the end of the question into the queue", "error", err)
		}
	}

	return nil
}

// FindPollByNoteID returns the question of the note with the identifier, and
// nothing when the note holds no question.
//
// The upstream backend reads the question with the repository of the
// questions of the instance. This store reads it, because the store writes
// the question of a note when it writes the note, and the two reads belong
// together.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func (s *SQLNoteStore) FindPollByNoteID(ctx context.Context, noteID string) (*RemotePoll, error) {
	poll, err := queriesOf(s.Pool, s.Queries).PollOfNote(ctx, noteID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("activitypub: find the question of a note of another instance: %w", err)
	}

	out := &RemotePoll{
		NoteID:    poll.NoteID,
		Choices:   poll.Choices,
		Multiple:  poll.Multiple,
		ExpiresAt: momentOf(poll.ExpiresAt),
		UserID:    poll.UserID,
	}
	for _, count := range poll.Votes {
		out.Votes = append(out.Votes, int(count))
	}
	return out, nil
}

// FindUserByID returns the account of the instance with the identifier, and
// nothing when the instance holds no such account.
//
// The counts of the votes of a question belong to the account that wrote the
// question, and the update of a question refuses the counts that another
// account sent.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func (s *SQLNoteStore) FindUserByID(ctx context.Context, id string) (*RemoteAccount, error) {
	user, err := queriesOf(s.Pool, s.Queries).FederationUserOfIDActive(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("activitypub: find the account of another instance: %w", err)
	}

	return accountOf(&user), nil
}

// UpdatePollVotes writes the counts of the votes of a question into the
// database of the instance.
//
// The upstream backend writes the whole array of the counts, because the
// counts of a question of another instance are read out of the document of
// the question and not counted one vote at a time.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func (s *SQLNoteStore) UpdatePollVotes(ctx context.Context, noteID string, votes []int) error {
	counts := make([]int32, len(votes))
	for i, count := range votes {
		counts[i] = int32(count)
	}

	if err := queriesOf(s.Pool, s.Queries).FederationPollVotesSet(ctx, sqlc.FederationPollVotesSetParams{
		NoteID: noteID,
		Votes:  counts,
	}); err != nil {
		return fmt.Errorf("activitypub: write the counts of the votes of a question: %w", err)
	}
	return nil
}

// FindEmojisByHostAndName returns the emojis of one host of another instance
// that the instance holds under the names.
//
// The upstream backend reads them with the repository of the emojis of the
// instance before it decides which of the emojis of a document to write
// again.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:385
func (s *SQLNoteStore) FindEmojisByHostAndName(ctx context.Context, host string, names []string) (map[string]*RemoteEmoji, error) {
	rows, err := queriesOf(s.Pool, s.Queries).FederationEmojisOfHostAndNames(ctx, sqlc.FederationEmojisOfHostAndNamesParams{
		Host:  &host,
		Names: names,
	})
	if err != nil {
		return nil, fmt.Errorf("activitypub: read the emojis of another instance: %w", err)
	}

	out := map[string]*RemoteEmoji{}
	for i := range rows {
		row := &rows[i]
		out[row.Name] = &RemoteEmoji{
			ID:          row.ID,
			Name:        row.Name,
			URI:         row.URI,
			OriginalURL: row.OriginalURL,
			PublicURL:   row.PublicURL,
			UpdatedAt:   momentOf(row.UpdatedAt),
		}
	}
	return out, nil
}

// InsertEmoji writes the emoji of another instance into the database of the
// instance.
//
// The upstream backend writes the identifier of the moment of it into the
// identifier of the emoji, the name of the host of the document into the
// column of the host of it, and the license of the document, or nothing,
// into the column of the license of it. The column of the moment of the
// change holds the moment of the writing, the way the upstream backend
// writes `new Date()` into it, and not the moment the document names, so
// the emojis of the instance are weighed against the moment the instance
// held them by.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:422
func (s *SQLNoteStore) InsertEmoji(ctx context.Context, host string, emoji RemoteEmoji) error {
	// The moment of the writing is written into the column of the moment of
	// the change, the way the upstream backend writes `new Date()` into it.
	updatedAt := s.now()

	// The identifier of the emoji of another instance is written the way the
	// identifier of the note of another instance is: out of the moment of
	// the port.
	id := emoji.ID
	if id == "" {
		id = mid.AID(updatedAt)
	}

	if err := queriesOf(s.Pool, s.Queries).EmojiCreate(ctx, sqlc.EmojiCreateParams{
		ID:          id,
		UpdatedAt:   sqlc.At(updatedAt),
		Name:        emoji.Name,
		Aliases:     []string{},
		PublicURL:   emoji.PublicURL,
		OriginalURL: emoji.OriginalURL,
		License:     emoji.License,
		// The upstream backend writes no list of the roles into the row it
		// writes, and the column of the roles of the instance holds the
		// empty list by default, so the port writes the empty list itself.
		RoleIDs: []string{},
		Host:    &host,
		URI:     emoji.URI,
	}); err != nil {
		return fmt.Errorf("activitypub: write the emoji of another instance: %w", err)
	}
	return nil
}

// UpdateEmoji writes the changes of the emoji of another instance into the
// database of the instance.
//
// The upstream backend writes the picture of it, and the license of it into
// the row of the emoji, and it writes the identifier of the document into
// the row of it only when the document of the emoji names one: a document
// that names none lets the row hold the identifier it already holds, and a
// document that names the nothing that is there lets the row hold nothing.
// The upstream backend holds the columns the writing names and leaves the
// ones it does not name alone. It holds the row by the host and the name
// of the emoji. The column of the moment of the change holds the moment of
// the writing, the way the upstream backend writes `new Date()` into it,
// and not the moment the document names.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:405
func (s *SQLNoteStore) UpdateEmoji(ctx context.Context, host string, emoji RemoteEmoji) error {
	// The moment of the writing is written into the column of the moment of
	// the change, the way the upstream backend writes `new Date()` into it.
	updatedAt := s.now()

	if err := queriesOf(s.Pool, s.Queries).FederationEmojiUpdate(ctx, sqlc.FederationEmojiUpdateParams{
		Host:        &host,
		Name:        emoji.Name,
		GivenURI:    emoji.URINamed,
		URI:         emoji.URI,
		OriginalURL: emoji.OriginalURL,
		PublicURL:   emoji.PublicURL,
		UpdatedAt:   sqlc.At(updatedAt),
		License:     emoji.License,
	}); err != nil {
		return fmt.Errorf("activitypub: write the changes of the emoji of another instance: %w", err)
	}
	return nil
}

// strippedName removes the control characters and the characters that write
// the direction of the text out of the name of an account of another
// instance, and it answers with nothing when nothing is left of it.
//
// The name of an account of another instance is written into the column of
// the instance, and the column is shown to the accounts of the instance, so
// the name may not turn the text that follows it upside down.
func strippedName(name *string) *string {
	if name == nil {
		return nil
	}

	stripped := user.StripControlCharacters(*name)
	if stripped == "" {
		return nil
	}

	return &stripped
}

// accountOf reads the account of another instance out of a row of the table
// of the users of the instance.
func accountOf(user *sqlc.User) *RemoteAccount {
	account := &RemoteAccount{
		ID:                           user.ID,
		Username:                     user.Username,
		UsernameLower:                user.UsernameLower,
		Inbox:                        stringOf(user.Inbox),
		SharedInbox:                  user.SharedInbox,
		FollowersURI:                 user.FollowersURI,
		Featured:                     user.Featured,
		Name:                         user.Name,
		IsLocked:                     user.IsLocked,
		IsBot:                        user.IsBot,
		IsCat:                        user.IsCat,
		IsExplorable:                 pointerOf(user.IsExplorable),
		IsSuspended:                  user.IsSuspended,
		RequireSigninToViewContents:  user.RequireSigninToViewContents,
		MakeNotesFollowersOnlyBefore: user.MakeNotesFollowersOnlyBefore,
		MakeNotesHiddenBefore:        user.MakeNotesHiddenBefore,
		MovedToURI:                   user.MovedToURI,
		AvatarURL:                    user.AvatarURL,
		BannerURL:                    user.BannerURL,
		AlsoKnownAs:                  sqlc.SplitSimpleArray(user.AlsoKnownAs),
		Tags:                         user.Tags,
		Emojis:                       user.Emojis,
	}

	if user.Host != nil {
		account.Host = *user.Host
	}
	if user.URI != nil {
		account.URI = *user.URI
	}
	if sqlc.HasMoment(user.LastFetchedAt) {
		account.LastFetchedAt = pointerOf(sqlc.Moment(user.LastFetchedAt).UTC().Format(time.RFC3339))
	}

	return account
}

// noteOf reads the note of another instance out of a row of the table of the
// notes of the instance.
func noteOf(note *sqlc.Note) *RemoteNote {
	out := &RemoteNote{
		ID:         note.ID,
		UserID:     note.UserID,
		URI:        stringOf(note.URI),
		URL:        note.URL,
		Text:       note.Text,
		Name:       note.Name,
		CW:         note.CW,
		Visibility: string(note.Visibility),
		ReplyID:    note.ReplyID,
		RenoteID:   note.RenoteID,
		Tags:       note.Tags,
		Mentions:   note.Mentions,
		Emojis:     note.Emojis,
		FileIDs:    note.FileIDs,
		HasPoll:    note.HasPoll,

		ReplyUserID:    note.ReplyUserID,
		ReplyUserHost:  note.ReplyUserHost,
		RenoteUserID:   note.RenoteUserID,
		RenoteUserHost: note.RenoteUserHost,
	}

	out.VisibleUserIDs = note.VisibleUserIDs
	out.UserHost = note.UserHost

	if note.MentionedRemoteUsers != "" {
		var users []RemoteUser
		if err := json.Unmarshal([]byte(note.MentionedRemoteUsers), &users); err == nil {
			out.MentionedRemoteUsers = users
		}
	}

	return out
}

// fieldsOf reads the fields of the profile of an account out of the fields
// of the profile, the way the upstream backend writes them into the column
// `fields` of the table of the profiles of the instance.
func fieldsOf(fields []ProfileField) []map[string]string {
	out := make([]map[string]string, 0, len(fields))
	for _, field := range fields {
		out = append(out, map[string]string{
			"name":  field.Name,
			"value": field.Value,
		})
	}
	return out
}

// nonNil returns the list of the texts of it, or an empty list when the list
// of it is nothing.
//
// The columns of the lists of the notes of the instance may not be null, and
// the upstream backend writes the empty list into them.
//
// Source: packages/backend/src/core/NoteCreateService.ts
func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// stringOf reads the text of a column of the database of the instance.
func stringOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
