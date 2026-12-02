/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"errors"
	"math"
	"time"
)

// The reasons a question of another instance cannot be read.
//
// The upstream backend throws an error with the text of them, and the port
// throws the same error with the same text, so that a caller of the port and
// a caller of the upstream backend refuse the same documents.
var (
	// ErrInvalidQuestionType is returned when the document of a question of
	// another instance is of another kind.
	ErrInvalidQuestionType = errors.New("invalid type")

	// ErrInvalidQuestion is returned when the document of a question of
	// another instance holds no choices at all.
	ErrInvalidQuestion = errors.New("invalid question")

	// ErrUnreadableQuestionMoment is returned when the document of a
	// question of another instance holds a moment of the end of it that the
	// runtime of the upstream backend cannot read. The upstream backend
	// carries such a moment into the database of the instance as the class
	// `Date` that cannot be read, and the writing of the poll of the
	// question into the database fails, so the note of the question is not
	// written either.
	ErrUnreadableQuestionMoment = errors.New("the moment the question ends cannot be read")

	// ErrQuestionIsLocal is returned when the port is asked to read a
	// question of the instance of the port from another instance.
	ErrQuestionIsLocal = errors.New("uri points local")

	// ErrQuestionIsNotRegistered is returned when the instance of the port
	// holds no such question.
	ErrQuestionIsNotRegistered = errors.New("question is not registered")
)

// RemotePoll is a question of a note of another instance.
//
// The upstream backend reads the question of a note out of the document of
// the note, and it holds the choices of it and the counts of the votes of it.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
type RemotePoll struct {
	// NoteID is the identifier of the note of the question.
	NoteID string

	// UserID is the identifier of the account that wrote the question.
	UserID string

	// Choices are the choices of the question.
	Choices []string

	// Votes are the counts of the votes of the choices, in the order of
	// them.
	Votes []int

	// Multiple tells that the accounts may choose more than one of the
	// choices.
	Multiple bool

	// ExpiresAt is the moment of the end of the question, and it is nothing
	// when the question never ends.
	ExpiresAt *time.Time
}

// QuestionService reads the questions of the notes of the other instances.
//
// The upstream backend reads the questions with the service
// `ApQuestionService`, which resolves the document of the question and reads
// the choices of it and the counts of the votes of it out of it.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
type QuestionService struct {
	// Host is the name of the host of the instance of the port.
	//
	// The upstream backend holds the name of the host of the instance in
	// its settings, and it uses it to tell a note of the instance from a
	// note of another instance.
	Host string

	// Resolver reads the documents of the federation out of the instances
	// of the other networks.
	//
	// The upstream backend reads them with the service
	// `ApResolverService`.
	Resolver Resolver
}

// ExtractPollFromQuestion reads the question of a note out of the document of
// it.
//
// The upstream backend resolves the document of the question, and it refuses
// the document when it is of another kind, and when it holds no choices at
// all.
//
// The upstream backend reads the moment of the end of the question out of the
// field `endTime` of the document of it, and out of the field `closed` of it
// when the first one holds nothing.
//
// The upstream backend reads the count of the votes of a choice out of the
// field `replies` of the choice, and out of the field `_misskey_votes` of it
// when the first one holds nothing.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func (s *QuestionService) ExtractPollFromQuestion(ctx context.Context, source APObject, resolver Resolver) (*RemotePoll, error) {
	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return nil, newAPError("extractPollFromQuestion: the resolver is missing")
	}

	question, err := resolver.Resolve(ctx, source)
	if err != nil {
		return nil, err
	}
	if question == nil {
		return nil, ErrInvalidQuestionType
	}
	if !IsQuestion(question) {
		return nil, ErrInvalidQuestionType
	}

	// The upstream backend tells a question that holds one choice from a
	// question that holds many by the field of it that holds them, and it
	// refuses the question that holds neither of them.
	choices, hasOneOf := question["oneOf"]
	anyOf, hasAnyOf := question["anyOf"]

	multiple := !hasOneOf
	if multiple && !hasAnyOf {
		return nil, ErrInvalidQuestion
	}

	list := anyOf
	if !multiple {
		list = choices
	}

	var expiresAt *time.Time
	moment, state := APMoment(question["endTime"])
	if state == APMomentUnset {
		moment, state = APMoment(question["closed"])
	}
	switch state {
	case APMomentValid:
		expiresAt = &moment
	case APMomentUnreadable:
		return nil, ErrUnreadableQuestionMoment
	}

	names := []string{}
	counts := []int{}

	for _, item := range toArrayAP(list) {
		// The upstream backend reads the name of every entry of the list
		// before it tells the ones that hold none apart, and the reading of
		// the name of the nothing that is there fails it, so an entry that
		// holds the nothing that is there refuses the whole question.
		if item == nil {
			return nil, ErrInvalidQuestion
		}
		choice, ok := item.(map[string]any)
		if !ok {
			continue
		}

		name, ok := choice["name"].(string)
		if !ok {
			continue
		}
		names = append(names, name)

		count := pollChoiceVoteCount(choice)
		counts = append(counts, count)
	}

	return &RemotePoll{
		Choices:   names,
		Votes:     counts,
		Multiple:  multiple,
		ExpiresAt: expiresAt,
	}, nil
}

// extractPollOfDocument reads the question of a note out of the document of
// it.
//
// The upstream backend resolves the document of the question before it reads
// it, and the port takes the document that the resolver gave it, so that the
// rules of the question can be checked on their own.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func (s *QuestionService) extractPollOfDocument(question IObject) (*RemotePoll, error) { //nolint:unused // the test that called it went with the suite, and comes back with it
	if question == nil {
		return nil, ErrInvalidQuestionType
	}
	if !IsQuestion(question) {
		return nil, ErrInvalidQuestionType
	}

	// The upstream backend tells a question that holds one choice from a
	// question that holds many by the field of it that holds them, and it
	// refuses the question that holds neither of them.
	choices, hasOneOf := question["oneOf"]
	anyOf, hasAnyOf := question["anyOf"]

	multiple := !hasOneOf
	if multiple && !hasAnyOf {
		return nil, ErrInvalidQuestion
	}

	list := anyOf
	if !multiple {
		list = choices
	}

	var expiresAt *time.Time
	moment, state := APMoment(question["endTime"])
	if state == APMomentUnset {
		moment, state = APMoment(question["closed"])
	}
	if state == APMomentValid {
		expiresAt = &moment
	}
	// A moment the runtime cannot read fails the writing of the poll of the
	// question into the database of the upstream backend, and the poll keeps
	// the moment of the end of it that it held: the update of the poll
	// answers that nothing was changed.

	names := []string{}
	counts := []int{}

	for _, item := range toArrayAP(list) {
		// The upstream backend reads the name of every entry of the list
		// before it tells the ones that hold none apart, and the reading of
		// the name of the nothing that is there fails it, so an entry that
		// holds the nothing that is there refuses the whole question.
		if item == nil {
			return nil, ErrInvalidQuestion
		}
		choice, ok := item.(map[string]any)
		if !ok {
			continue
		}

		name, ok := choice["name"].(string)
		if !ok {
			continue
		}
		names = append(names, name)

		count := 0
		if replies, ok := choice["replies"].(map[string]any); ok {
			if total, ok := replies["totalItems"].(float64); ok {
				count = int(total)
			}
		} else if votes, ok := choice["_misskey_votes"].(float64); ok {
			count = int(votes)
		}
		counts = append(counts, count)
	}

	return &RemotePoll{
		Choices:   names,
		Votes:     counts,
		Multiple:  multiple,
		ExpiresAt: expiresAt,
	}, nil
}

// UpdateQuestion reads the counts of the votes of a question of another
// instance and writes them into the database of the instance.
//
// The upstream backend refuses the question of the instance of the port, and
// the question that the instance of the port does not hold yet, and the
// question that another account wrote.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func (s *QuestionService) UpdateQuestion(ctx context.Context, value APObject, actor *RemoteAccount, resolver Resolver, store PollStore) (bool, error) {
	if store == nil {
		return false, newAPError("updateQuestion: the store of the questions is missing")
	}
	if resolver == nil {
		resolver = s.Resolver
	}
	if resolver == nil {
		return false, newAPError("updateQuestion: the resolver is missing")
	}

	uri := ""
	if text, ok := value.(string); ok {
		uri = text
	} else if object, ok := value.(map[string]any); ok {
		uri, _ = object["id"].(string)
	}
	if uri == "" {
		return false, newAPError("uri is null")
	}

	// URIがこのサーバーを指しているならスキップ
	if s.isURILocal(uri) {
		return false, ErrQuestionIsLocal
	}

	note, err := store.FindNoteByURI(ctx, uri)
	if err != nil {
		return false, err
	}
	if note == nil {
		return false, ErrQuestionIsNotRegistered
	}

	poll, err := store.FindPollByNoteID(ctx, note.ID)
	if err != nil {
		return false, err
	}
	if poll == nil {
		return false, ErrQuestionIsNotRegistered
	}

	user, err := store.FindUserByID(ctx, poll.UserID)
	if err != nil {
		return false, err
	}
	if user == nil {
		return false, ErrQuestionIsNotRegistered
	}

	question, err := resolver.Resolve(ctx, value)
	if err != nil {
		return false, err
	}
	if question == nil || !IsQuestion(question) {
		return false, newAPError("object is not a Question")
	}

	// The upstream backend refuses the question that another account wrote,
	// because the counts of the votes of a question belong to the account
	// that wrote the question.
	attribution := user.URI
	if attributedTo, ok := question["attributedTo"]; ok && attributedTo != nil {
		attribution, _ = OneAPID(attributedTo)
	}
	if attribution != user.URI {
		return false, newAPError("Refusing to ingest update for poll by different user")
	}
	if actor != nil && attribution != actor.URI {
		return false, newAPError("Refusing to ingest update for poll by different user")
	}

	apChoices := question["oneOf"]
	if apChoices == nil {
		apChoices = question["anyOf"]
	}
	if apChoices == nil {
		return false, newAPError("invalid apChoices: %v", apChoices)
	}

	changed := false
	votes := make([]int, len(poll.Votes))
	copy(votes, poll.Votes)

	for i, choice := range poll.Choices {
		oldCount := 0
		if i < len(votes) {
			oldCount = votes[i]
		}

		newCount, ok := firstChoiceVoteCount(apChoices, choice)
		if !ok {
			return false, newAPError("invalid newCount: %v", newCount)
		}

		if oldCount != newCount {
			changed = true
			votes[i] = newCount
		}
	}

	if err := store.UpdatePollVotes(ctx, note.ID, votes); err != nil {
		return false, err
	}

	return changed, nil
}

// pollChoiceVoteCount reads the count of the votes that the document of a
// choice of a question holds.
//
// The upstream backend reads the count out of the field `replies` of the
// choice, and it falls back to the field `_misskey_votes` of it when the
// first field names no count.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func pollChoiceVoteCount(choice IObject) int {
	if replies, ok := choice["replies"].(map[string]any); ok {
		if total, ok := replies["totalItems"].(float64); ok {
			return int(total)
		}
	}
	if votes, ok := choice["_misskey_votes"].(float64); ok {
		return int(votes)
	}
	return 0
}

// firstChoiceVoteCount reads the count of the votes that the first choice
// with the given name holds.
//
// The upstream backend filters the choices of the question by the name and
// reads the first one of them, so a repeated name is read by the first choice
// that holds it.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func firstChoiceVoteCount(choices APObject, name string) (int, bool) {
	for _, item := range toArrayAP(choices) {
		choice, ok := item.(map[string]any)
		if !ok {
			continue
		}
		choiceName, ok := choice["name"].(string)
		if !ok || choiceName != name {
			continue
		}

		replies, _ := choice["replies"].(map[string]any)
		total, _ := replies["totalItems"].(float64)
		// The upstream backend reads the counts of the votes of a question
		// only when the count of a choice is a whole number that is not
		// under zero, and it refuses the question that holds a count of
		// another shape, because a count that is not a whole number names
		// no number of votes that anyone cast.
		if total < 0 || total != math.Trunc(total) {
			return int(total), false
		}
		return int(total), true
	}
	return 0, false
}

// isURILocal reports whether the address lies on the instance of the port.
//
// The upstream backend tells the addresses of the instance apart by the name
// of the host of them.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *QuestionService) isURILocal(uri string) bool {
	host, err := punyHostOf(uri)
	if err != nil {
		return false
	}
	return host == punyHostName(s.Host)
}
