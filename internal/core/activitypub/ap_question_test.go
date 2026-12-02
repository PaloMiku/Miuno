/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The address of the question of another instance and of the account that
// wrote it.
const (
	questionTestHost     = "question.example"
	questionTestActorURI = "https://" + questionTestHost + "/users/actor"
	questionTestNoteURI  = "https://" + questionTestHost + "/notes/question"
)

// questionTestStore answers the question and holds the counts that the
// update wrote.
type questionTestStore struct {
	PollStore

	poll  *RemotePoll
	votes []int
}

// questionTestResolver answers the document that the test carries with it.
type questionTestResolver struct {
	document IObject
}

func (r *questionTestResolver) Resolve(context.Context, APObject) (IObject, error) {
	return r.document, nil
}

func (r *questionTestResolver) ResolveCollection(context.Context, APObject) (ICollection, error) {
	return nil, newAPError("the question test reads no collection")
}

func (s *questionTestStore) FindNoteByURI(context.Context, string) (*RemoteNote, error) {
	return &RemoteNote{ID: "note-1", URI: questionTestNoteURI}, nil
}

func (s *questionTestStore) FindPollByNoteID(context.Context, string) (*RemotePoll, error) {
	return s.poll, nil
}

func (s *questionTestStore) FindUserByID(context.Context, string) (*RemoteAccount, error) {
	return &RemoteAccount{ID: "account-1", URI: questionTestActorURI, Host: questionTestHost}, nil
}

func (s *questionTestStore) UpdatePollVotes(_ context.Context, _ string, votes []int) error {
	s.votes = votes
	return nil
}

// TestTheVotesOfAQuestionFallBackToTheVotesTheSourceNames checks that the
// count of a choice falls back to the Misskey count when the answer of the
// choice holds no count.
//
// The upstream backend reads `replies.totalItems` only when it is there, and
// otherwise it reads `_misskey_votes`: an empty `replies` object is not a
// count of zero.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func TestTheVotesOfAQuestionFallBackToTheVotesTheSourceNames(t *testing.T) {
	question := IObject{
		"id":   questionTestNoteURI,
		"type": "Question",
		"oneOf": []any{
			IObject{"name": "a", "replies": IObject{"totalItems": float64(7)}},
			IObject{"name": "b", "replies": IObject{}, "_misskey_votes": float64(3)},
			IObject{"name": "c", "_misskey_votes": float64(5)},
		},
	}

	poll, err := (&QuestionService{}).ExtractPollFromQuestion(
		context.Background(), question, &questionTestResolver{document: question},
	)
	if err != nil {
		t.Fatalf("read the question: %v", err)
	}

	want := []int{7, 3, 5}
	for i, count := range want {
		if poll.Votes[i] != count {
			t.Errorf("the vote of the choice %d is %d, want %d", i, poll.Votes[i], count)
		}
	}
}

// TestTheEntryOfAQuestionThatHoldsNothingRefusesTheQuestion checks that an
// entry of the choices of a question that holds the nothing that is there
// refuses the whole question, and that an entry that is no question of a
// choice at all is passed over.
//
// The upstream backend reads the name of every entry of the list before it
// tells the ones that hold none apart, and the reading of the name of the
// nothing that is there fails it, so the question holds no poll at all; and
// an entry that is no question of a choice holds no name, so it is passed
// over without a telling of its count.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts:53
func TestTheEntryOfAQuestionThatHoldsNothingRefusesTheQuestion(t *testing.T) {
	question := func(field string, entries ...any) IObject {
		return IObject{
			"id":   questionTestNoteURI,
			"type": "Question",
			field:  entries,
		}
	}
	read := func(document IObject) (*RemotePoll, error) {
		return (&QuestionService{}).ExtractPollFromQuestion(
			context.Background(), document, &questionTestResolver{document: document},
		)
	}

	if _, err := read(question("oneOf",
		IObject{"name": "a"},
		nil,
		IObject{"name": "b"},
	)); !errors.Is(err, ErrInvalidQuestion) {
		t.Errorf("the question with the entry that holds nothing was read: %v", err)
	}
	if _, err := read(question("anyOf",
		nil,
		IObject{"name": "a"},
	)); !errors.Is(err, ErrInvalidQuestion) {
		t.Errorf("the question of many with the entry that holds nothing was read: %v", err)
	}
	poll, err := read(question("oneOf", "not a choice", IObject{"name": "a"}))
	if err != nil {
		t.Fatalf("read the question with the entry that is no choice: %v", err)
	}
	if len(poll.Choices) != 1 || poll.Choices[0] != "a" || len(poll.Votes) != 1 || poll.Votes[0] != 0 {
		t.Errorf("the question holds the choices %v and the votes %v, want [a] and [0]", poll.Choices, poll.Votes)
	}
}

// TestTheUpdateOfAQuestionReadsTheFirstChoiceWithTheName checks that a
// repeated name is matched by the first choice that holds it.
//
// The upstream backend filters the choices by the name and reads the first
// one of them, so a repeated name cannot make the count of the second choice
// win.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts
func TestTheUpdateOfAQuestionReadsTheFirstChoiceWithTheName(t *testing.T) {
	question := IObject{
		"id":           questionTestNoteURI,
		"type":         "Question",
		"attributedTo": questionTestActorURI,
		"oneOf": []any{
			IObject{"name": "yes", "replies": IObject{"totalItems": float64(4)}},
			IObject{"name": "yes", "replies": IObject{"totalItems": float64(9)}},
			IObject{"name": "no", "replies": IObject{"totalItems": float64(5)}},
		},
	}

	store := &questionTestStore{poll: &RemotePoll{
		NoteID:  "note-1",
		UserID:  "account-1",
		Choices: []string{"yes", "yes", "no"},
		Votes:   []int{1, 2, 3},
	}}

	changed, err := (&QuestionService{Host: "miuno.example"}).UpdateQuestion(
		context.Background(), question, nil, &questionTestResolver{document: question}, store,
	)
	if err != nil {
		t.Fatalf("update the question: %v", err)
	}
	if !changed {
		t.Error("the question did not report that its counts changed")
	}
	if len(store.votes) != 3 || store.votes[0] != 4 || store.votes[1] != 4 || store.votes[2] != 5 {
		t.Errorf("the question holds the votes %v, want [4 4 5]", store.votes)
	}
}

// TestTheMomentTheQuestionEndsIsReadTheWayTheRuntimeNamesIt checks that the
// moment of the end of a question is read out of the number of the
// milliseconds from the epoch the way the runtime of the upstream backend
// reads it, and that a field that names no moment at all is not read as one.
//
// The upstream backend hands the value of the field to the class `Date` of
// the runtime of Node, and the class of it reads a number of the
// milliseconds as the moment of it, and it reads a value that names no
// moment as the moment that cannot be read, which fails the writing of the
// poll of the question into the database of the instance, so the note of the
// question is not written either.
//
// Source: packages/backend/src/core/activitypub/models/ApQuestionService.ts:56
func TestTheMomentTheQuestionEndsIsReadTheWayTheRuntimeNamesIt(t *testing.T) {
	moment := time.UnixMilli(1730000000000)
	closed := "2025-01-01T00:00:00.000Z"
	closedMoment, _ := ParseAPTime(closed)
	epochPlusOne := time.UnixMilli(1)

	question := func(fields IObject) IObject {
		document := IObject{
			"id":   questionTestNoteURI,
			"type": "Question",
			"oneOf": []any{
				IObject{"name": "a", "replies": IObject{"totalItems": float64(1)}},
			},
		}
		for name, value := range fields {
			document[name] = value
		}
		return document
	}
	read := func(fields IObject) (*RemotePoll, error) {
		return (&QuestionService{}).ExtractPollFromQuestion(
			context.Background(), question(fields), &questionTestResolver{document: question(fields)},
		)
	}

	for _, test := range []struct {
		name   string
		fields IObject
		want   *time.Time
		err    bool
	}{
		{"a number of milliseconds names the moment", IObject{"endTime": float64(1730000000000)}, &moment, false},
		{"a number that is not there lets the next field answer", IObject{"endTime": float64(0), "closed": closed}, &closedMoment, false},
		{"a moment of the taking away that names no moment is refused", IObject{"endTime": "someday"}, nil, true},
		{"the field that cannot be read is not replaced by the next one", IObject{"endTime": "someday", "closed": closed}, nil, true},
		{"a number in the field of the taking away names the moment", IObject{"closed": float64(1730000000000)}, &moment, false},
		{"the truth of the runtime names the millisecond that follows the epoch", IObject{"closed": true}, &epochPlusOne, false},
		{"fields that name nothing leave the moment empty", IObject{}, nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			poll, err := read(test.fields)
			if test.err {
				if err == nil {
					t.Fatal("the moment that cannot be read was not heard of")
				}
				return
			}
			if err != nil {
				t.Fatalf("read the question: %v", err)
			}
			if test.want == nil {
				if poll.ExpiresAt != nil {
					t.Errorf("the moment of the end is %v, want none", poll.ExpiresAt)
				}
				return
			}
			if poll.ExpiresAt == nil || !poll.ExpiresAt.Equal(*test.want) {
				t.Errorf("the moment of the end is %v, want %v", poll.ExpiresAt, test.want)
			}
		})
	}
}
