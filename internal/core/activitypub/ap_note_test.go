/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// The addresses of the two notes of another instance that answer each other,
// and of the account that wrote them.
const (
	noteTestLoopHost     = "other.example"
	noteTestLoopActorURI = "https://" + noteTestLoopHost + "/users/actor"
	noteTestLoopNoteA    = "https://" + noteTestLoopHost + "/notes/a"
	noteTestLoopNoteB    = "https://" + noteTestLoopHost + "/notes/b"
)

// noteTestLoopStore answers that the instance holds no note at all.
type noteTestLoopStore struct {
	NoteStore
}

func (noteTestLoopStore) FindNoteByURI(context.Context, string) (*RemoteNote, error) {
	return nil, nil
}

func (noteTestLoopStore) FindNoteByID(context.Context, string) (*RemoteNote, error) {
	return nil, nil
}

func (noteTestLoopStore) InsertNote(context.Context, RemoteNote) error {
	return nil
}

// noteTestLoopPersons answers the lookup of the author of the notes of the
// loop.
type noteTestLoopPersons struct {
	PersonResolver
}

func (noteTestLoopPersons) ResolvePerson(context.Context, string, Resolver) (*RemoteAccount, error) {
	return &RemoteAccount{
		ID:   "account-1",
		URI:  noteTestLoopActorURI,
		Host: noteTestLoopHost,
	}, nil
}

// noteTestLoopResolver answers the documents of two notes of another
// instance that answer each other.
//
// The resolver of the chain reads the documents the way the service of the
// resolver of the port reads them: it refuses an address that the history
// of the chain holds, so that a chain of documents that answer each other
// ends.
type noteTestLoopResolver struct {
	documents map[string]IObject
}

func (r *noteTestLoopResolver) Resolve(ctx context.Context, value APObject) (IObject, error) {
	return r.ResolveWithHistory(ctx, value, map[string]bool{})
}

func (r *noteTestLoopResolver) ResolveWithHistory(_ context.Context, value APObject, history map[string]bool) (IObject, error) {
	address, ok := value.(string)
	if !ok {
		document, _ := value.(IObject)
		return document, nil
	}
	if history[address] {
		return nil, fmt.Errorf("%w: %s", ErrAlreadyResolved, address)
	}
	if len(history) > ResolverRecursionLimit {
		return nil, ErrRecursionLimit
	}
	history[address] = true
	document, found := r.documents[address]
	if !found {
		return nil, &StatusError{StatusCode: 404, Message: "not found"}
	}
	return document, nil
}

func (r *noteTestLoopResolver) ResolveCollection(ctx context.Context, value APObject) (ICollection, error) {
	document, err := r.Resolve(ctx, value)
	if err != nil {
		return nil, err
	}
	if !IsCollectionOrOrderedCollection(document) {
		return nil, newAPError("unrecognized collection type")
	}
	return document, nil
}

// TestNoteChainRefusesTwoNotesThatAnswerEachOther checks that the chain of
// the resolution of a note ends when the notes of the chain answer each
// other.
//
// Neither of the two notes of the loop is written into the database of the
// instance before the chain ends, so the addresses of the chain have to be
// held in the history of it: a chain without a history reads the two notes
// of the loop for good, and the instance that reads them never answers the
// activity that carries the first one.
//
// Source: packages/backend/src/core/activitypub/ApResolverService.ts
func TestNoteChainRefusesTwoNotesThatAnswerEachOther(t *testing.T) {
	documents := map[string]IObject{
		noteTestLoopNoteA: IObject{
			"id":           noteTestLoopNoteA,
			"type":         "Note",
			"attributedTo": noteTestLoopActorURI,
			"content":      "a",
			"inReplyTo":    noteTestLoopNoteB,
		},
		noteTestLoopNoteB: IObject{
			"id":           noteTestLoopNoteB,
			"type":         "Note",
			"attributedTo": noteTestLoopActorURI,
			"content":      "b",
			"inReplyTo":    noteTestLoopNoteA,
		},
	}

	service := &NoteService{
		Host:     "miuno.example",
		Notes:    noteTestLoopStore{},
		Persons:  noteTestLoopPersons{},
		Resolver: &noteTestLoopResolver{documents: documents},
	}

	done := make(chan struct{})
	var err error
	go func() {
		defer close(done)
		_, err = service.ResolveNote(context.Background(), noteTestLoopNoteA, service.Resolver, nil)
	}()

	select {
	case <-done:
	case <-timeoutOf(t):
		t.Fatal("the chain of the two notes that answer each other did not end")
	}

	if err == nil {
		t.Fatal("the chain of the two notes that answer each other ended without a reason")
	}
}

// timeoutOf tells the test how long a chain of the resolution may read.
func timeoutOf(t *testing.T) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		<-t.Context().Done()
		close(done)
	}()
	return done
}

// TestTheMomentTheNoteWasWrittenIsReadTheWayTheRuntimeNamesIt checks that
// the moment of the creation of a note is read out of the number of the
// milliseconds from the epoch the way the runtime of the upstream backend
// reads it, and that a field that names no moment the instance holds in the
// identifiers of it is refused.
//
// The upstream backend hands the value of the field to the class `Date` of
// the runtime of Node, and it refuses the note when the moment that comes
// out of it lies before the year two thousand, because the identifiers of
// the instance hold the moment of the creation of a note in them.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:100
func TestTheMomentTheNoteWasWrittenIsReadTheWayTheRuntimeNamesIt(t *testing.T) {
	moment := time.UnixMilli(1730000000000)
	written := "2024-10-27T00:00:00.000Z"
	writtenMoment, _ := ParseAPTime(written)

	read := func(fields IObject) (*RemoteNote, error) {
		document := IObject{
			"id":           noteTestLoopNoteA,
			"type":         "Note",
			"attributedTo": noteTestLoopActorURI,
		}
		for name, value := range fields {
			document[name] = value
		}
		return (&NoteService{}).ReadNoteDocument(t.Context(), document, noteTestLoopNoteA, nil)
	}

	for _, test := range []struct {
		name   string
		fields IObject
		want   *time.Time
		err    bool
	}{
		{"a text that names the moment names it", IObject{"published": written}, &writtenMoment, false},
		{"a number of milliseconds names the moment", IObject{"published": float64(1730000000000)}, &moment, false},
		{"a number that is too old is refused", IObject{"published": float64(625000000000)}, nil, true},
		{"a number that the runtime cannot read is refused", IObject{"published": float64(9e15)}, nil, true},
		{"an object that names no moment is refused", IObject{"published": IObject{}}, nil, true},
		{"a list that names no moment is refused", IObject{"published": []any{}}, nil, true},
		{"the truth that names the first millisecond is refused", IObject{"published": true}, nil, true},
		{"a field that is not there names no moment", IObject{}, nil, false},
		{"the empty text names no moment", IObject{"published": ""}, nil, false},
		{"the zero names no moment", IObject{"published": float64(0)}, nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			note, err := read(test.fields)
			if test.err {
				if err == nil {
					t.Fatal("the moment that cannot be held was not heard of")
				}
				return
			}
			if err != nil {
				t.Fatalf("read the note: %v", err)
			}
			if test.want == nil {
				if note.CreatedAt != nil {
					t.Errorf("the moment of the creation is %v, want none", note.CreatedAt)
				}
				return
			}
			if note.CreatedAt == nil || !note.CreatedAt.Equal(*test.want) {
				t.Errorf("the moment of the creation is %v, want %v", note.CreatedAt, test.want)
			}
		})
	}
}

// TestTheNoteOfAQuestionThatNamesNoEndTheInstanceCanReadIsRefused checks
// that the note of a question whose moment of the end cannot be read is not
// written into the instance.
//
// The upstream backend carries the moment that cannot be read into the
// writing of the poll of the question, and the writing of the poll fails,
// so the note of the question is not written either.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:196
func TestTheNoteOfAQuestionThatNamesNoEndTheInstanceCanReadIsRefused(t *testing.T) {
	documents := map[string]IObject{
		noteTestLoopNoteA: IObject{
			"id":           noteTestLoopNoteA,
			"type":         "Question",
			"attributedTo": noteTestLoopActorURI,
			"oneOf": []any{
				IObject{"name": "a", "replies": IObject{"totalItems": float64(1)}},
			},
			"endTime": "someday",
		},
	}

	service := &NoteService{
		Host:      "miuno.example",
		Notes:     noteTestLoopStore{},
		Persons:   noteTestLoopPersons{},
		Questions: &QuestionService{},
		Resolver:  &noteTestLoopResolver{documents: documents},
	}

	if _, err := service.ResolveNote(context.Background(), noteTestLoopNoteA, service.Resolver, nil); err == nil {
		t.Fatal("the note of the question that names no end was written")
	}
}

// noteTestLoopFiles records the files that the instance writes.
type noteTestLoopFiles struct {
	FileStore

	// files holds the tellings of the files that were written, in the order
	// of the attachments of the notes.
	files []RemoteFileOptions
}

func (s *noteTestLoopFiles) UploadFromURL(_ context.Context, _ *RemoteAccount, opts RemoteFileOptions) (*RemoteFile, error) {
	s.files = append(s.files, opts)
	return &RemoteFile{URL: opts.URL}, nil
}

// absentField tells the helpers of the test that the field of the document
// is not there at all.
var absentField = struct{}{}

// TestTheSensitivityOfTheNoteFillsTheAttachmentsThatNameNone checks that
// the attachments of a note that name no telling of the sensitivity of them
// take the telling of the note, and that the ones that name it keep it.
//
// The upstream backend writes the telling of the sensitivity of the note
// over the attachment that holds nothing for it, and over the one that
// holds nothing but the nothing that is there, and it leaves the one that
// holds a telling of its own alone.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:233
func TestTheSensitivityOfTheNoteFillsTheAttachmentsThatNameNone(t *testing.T) {
	picture := "https://" + noteTestLoopHost + "/pictures/a.png"
	attachment := func(sensitive any) IObject {
		document := IObject{"type": "Document", "url": picture}
		if sensitive != absentField {
			document["sensitive"] = sensitive
		}
		return document
	}
	read := func(noteSensitive any, attachments ...IObject) []RemoteFileOptions {
		document := IObject{
			"id":           noteTestLoopNoteA,
			"type":         "Note",
			"attributedTo": noteTestLoopActorURI,
			"attachment":   attachments,
		}
		if noteSensitive != absentField {
			document["sensitive"] = noteSensitive
		}
		files := &noteTestLoopFiles{}
		service := &NoteService{
			Host:    "miuno.example",
			Notes:   noteTestLoopStore{},
			Persons: noteTestLoopPersons{},
			Images:  &ImageService{Resolver: &noteTestLoopResolver{documents: map[string]IObject{}}, Files: files},
			Resolver: &noteTestLoopResolver{documents: map[string]IObject{
				noteTestLoopNoteA: document,
			}},
		}
		_, err := service.ResolveNote(context.Background(), noteTestLoopNoteA, service.Resolver, nil)
		if err != nil {
			t.Fatalf("read the note: %v", err)
		}
		if len(files.files) != len(attachments) {
			t.Fatalf("the instance holds %d files, want %d", len(files.files), len(attachments))
		}
		return files.files
	}

	files := read(true, attachment(absentField))
	if !files[0].Sensitive {
		t.Error("the attachment that names nothing lost the telling of the note")
	}
	files = read(true, attachment(nil))
	if !files[0].Sensitive {
		t.Error("the attachment that holds the nothing that is there lost the telling of the note")
	}
	files = read(true, attachment(false))
	if files[0].Sensitive {
		t.Error("the attachment that names its own telling lost it")
	}
	files = read(absentField, attachment(nil))
	if files[0].Sensitive {
		t.Error("the attachment took a telling from a note that names none")
	}
}

// emojiTestStore answers that the instance knows no emoji yet, and it
// records the emojis that the instance writes.
type emojiTestStore struct {
	EmojiStore

	// known holds the emojis the instance holds already, by the name of
	// each of them.
	known map[string]*RemoteEmoji

	// written holds the tellings of the emojis that were written, in the
	// order of the tags of the document.
	written []RemoteEmoji

	// changed holds the tellings of the emojis whose rows were changed, in
	// the order of the changes.
	changed []RemoteEmoji
}

func (s *emojiTestStore) FindEmojisByHostAndName(context.Context, string, []string) (map[string]*RemoteEmoji, error) {
	out := map[string]*RemoteEmoji{}
	for name, emoji := range s.known {
		out[name] = emoji
	}
	return out, nil
}

func (s *emojiTestStore) InsertEmoji(_ context.Context, _ string, emoji RemoteEmoji) error {
	s.written = append(s.written, emoji)
	return nil
}

func (s *emojiTestStore) UpdateEmoji(_ context.Context, _ string, emoji RemoteEmoji) error {
	s.changed = append(s.changed, emoji)
	return nil
}

// TestTheEmojiReadsTheMomentOfChangeTheWayTheRuntimeNamesIt checks that
// the emoji reads the moment of its last change out of a number of the
// milliseconds from the epoch as well as out of a text that names one,
// and that it reads no moment out of a field that names none the instance
// can hold.
//
// The upstream backend hands the moment to the class Date of the runtime
// of Node to weigh it against the moment the row of the emoji holds, so a
// number names a moment as well as a text does.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:403
func TestTheEmojiReadsTheMomentOfChangeTheWayTheRuntimeNamesIt(t *testing.T) {
	emojiTag := func(updated any) IObject {
		tag := IObject{
			"type": "Emoji",
			"name": ":shipit:",
			"icon": IObject{
				"type":      "Image",
				"mediaType": "image/png",
				"url":       "https://" + noteTestLoopHost + "/files/shipit.png",
			},
		}
		if updated != absentField {
			tag["updated"] = updated
		}
		return tag
	}
	read := func(updated any) *RemoteEmoji {
		files := &emojiTestStore{}
		service := &NoteService{
			Host:   "miuno.example",
			Emojis: files,
		}
		if _, err := service.ExtractEmojis(context.Background(), []any{emojiTag(updated)}, noteTestLoopHost); err != nil {
			t.Fatalf("read the emojis: %v", err)
		}
		if len(files.written) != 1 {
			t.Fatalf("the instance holds %d emojis, want 1", len(files.written))
		}
		return &files.written[0]
	}

	files := read(float64(1700000000000))
	moment, ok := ParseAPTime(files.Updated)
	if !ok || !moment.Equal(time.UnixMilli(1700000000000)) {
		t.Errorf("the emoji of the number of the milliseconds holds %q", files.Updated)
	}
	files = read("2024-01-02T03:04:05Z")
	moment, ok = ParseAPTime(files.Updated)
	if !ok || !moment.Equal(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("the emoji of the text holds %q", files.Updated)
	}
	if files := read("not a moment"); files.Updated != "" {
		t.Errorf("the emoji of the field the instance cannot read holds %q", files.Updated)
	}
	if files := read(absentField); files.Updated != "" {
		t.Errorf("the emoji of the field that is not there holds %q", files.Updated)
	}
}

// TestTheEmojiWritesTheIdentifierTheWayTheDocumentNamesIt checks that the
// identifier of the emoji travels the way the document of the emoji names
// it.
//
// The upstream backend writes the identifier of the document into the row
// it writes, and the repository of it holds the columns the writing names
// and leaves the ones it does not name alone: a document that names no
// identifier writes a row that holds none, and a document that names the
// nothing that is there writes a row that holds nothing, and a change of
// an emoji whose document names no identifier leaves the identifier the
// row already holds alone.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:405
func TestTheEmojiWritesTheIdentifierTheWayTheDocumentNamesIt(t *testing.T) {
	emojiTag := func(id any) IObject {
		tag := IObject{
			"type": "Emoji",
			"name": ":shipit:",
			"icon": IObject{
				"type": "Image",
				"url":  "https://" + noteTestLoopHost + "/files/shipit.png",
			},
		}
		if id != absentField {
			tag["id"] = id
		}
		return tag
	}

	knownEmoji := func(uri *string) *RemoteEmoji {
		return &RemoteEmoji{
			Name:        "shipit",
			URI:         uri,
			OriginalURL: "https://" + noteTestLoopHost + "/files/old.png",
			PublicURL:   "https://" + noteTestLoopHost + "/files/old.png",
			UpdatedAt:   pointerOf(time.Now()),
		}
	}

	extract := func(id any, known map[string]*RemoteEmoji) (written []RemoteEmoji, changed []RemoteEmoji) {
		store := &emojiTestStore{known: known}
		service := &NoteService{
			Host:   "miuno.example",
			Emojis: store,
		}
		if _, err := service.ExtractEmojis(context.Background(), []any{emojiTag(id)}, noteTestLoopHost); err != nil {
			t.Fatalf("read the emojis: %v", err)
		}
		return store.written, store.changed
	}

	written, _ := extract(absentField, nil)
	if len(written) != 1 || written[0].URI != nil || written[0].URINamed {
		t.Errorf("the emoji the document names no identifier for holds uri %v named %v, want none unnamed", written[0].URI, written[0].URINamed)
	}

	written, _ = extract(nil, nil)
	if len(written) != 1 || written[0].URI != nil || !written[0].URINamed {
		t.Errorf("the emoji the document names the nothing for holds uri %v named %v, want none named", written[0].URI, written[0].URINamed)
	}

	written, _ = extract("", nil)
	if len(written) != 1 || written[0].URI == nil || *written[0].URI != "" || !written[0].URINamed {
		t.Errorf("the emoji the document names the empty identifier for holds uri %v named %v, want empty named", written[0].URI, written[0].URINamed)
	}

	written, _ = extract("https://"+noteTestLoopHost+"/emojis/shipit", nil)
	if len(written) != 1 || written[0].URI == nil || *written[0].URI != "https://"+noteTestLoopHost+"/emojis/shipit" || !written[0].URINamed {
		t.Errorf("the emoji the document names an identifier for holds uri %v named %v, want the identifier named", written[0].URI, written[0].URINamed)
	}

	// The change of an emoji whose document names no identifier leaves the
	// identifier the row holds alone, the way the repository of the
	// upstream backend leaves the columns the writing does not name alone.
	row := knownEmoji(pointerOf("https://" + noteTestLoopHost + "/emojis/old"))
	_, changed := extract(absentField, map[string]*RemoteEmoji{"shipit": row})
	if len(changed) != 1 || changed[0].URINamed || changed[0].URI != nil {
		t.Errorf("the change of the emoji the document names no identifier for holds uri %v named %v, want none unnamed", changed[0].URI, changed[0].URINamed)
	}

	// The change of an emoji whose document names the nothing that is
	// there lets the row hold nothing.
	_, changed = extract(nil, map[string]*RemoteEmoji{"shipit": row})
	if len(changed) != 1 || !changed[0].URINamed || changed[0].URI != nil {
		t.Errorf("the change of the emoji the document names the nothing for holds uri %v named %v, want none named", changed[0].URI, changed[0].URINamed)
	}

	// The change of an emoji whose document names an identifier writes it.
	_, changed = extract("https://"+noteTestLoopHost+"/emojis/new", map[string]*RemoteEmoji{"shipit": row})
	if len(changed) != 1 || !changed[0].URINamed || changed[0].URI == nil || *changed[0].URI != "https://"+noteTestLoopHost+"/emojis/new" {
		t.Errorf("the change of the emoji the document names an identifier for holds uri %v named %v, want the identifier named", changed[0].URI, changed[0].URINamed)
	}

	// The change of an emoji whose document names nothing at all, beside
	// the empty identifier, leaves the row alone the same way.
	_, changed = extract(absentField, map[string]*RemoteEmoji{"shipit": knownEmoji(nil)})
	if len(changed) != 1 || changed[0].URINamed || changed[0].URI != nil {
		t.Errorf("the change of the emoji of the row that holds nothing holds uri %v named %v, want none unnamed", changed[0].URI, changed[0].URINamed)
	}
}

// TestTheTagsOfTheEmojisAreReadTheWayTheGuardNamesThem checks the ways the
// reading of the emojis tells the tags of the document apart.
//
// The upstream guard keeps the tags of the kind `Emoji` that hold a picture
// beside them that is no list and that holds a url, and it passes the ones
// of a list, of a picture without a url, and of no picture of the kinds the
// language can name besides the nothing over without an emoji of their own.
// A tag of the kind `Emoji` that holds the nothing where the picture belongs
// fails the reading of the url, and a tag the guard kept that names no name
// fails the reading of the name, and either failure ends the reading of the
// emojis of the whole document before the instance holds anything by the
// database, so the note of it holds no emoji of it at all.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:385
func TestTheTagsOfTheEmojisAreReadTheWayTheGuardNamesThem(t *testing.T) {
	validTag := func() IObject {
		return IObject{
			"type": "Emoji",
			"name": ":shipit:",
			"icon": IObject{
				"type":      "Image",
				"mediaType": "image/png",
				"url":       "https://" + noteTestLoopHost + "/files/shipit.png",
			},
		}
	}
	tagWith := func(field string, value any) IObject {
		tag := validTag()
		tag[field] = value
		return tag
	}
	tagWithout := func(field string) IObject {
		tag := validTag()
		delete(tag, field)
		return tag
	}

	read := func(tags ...any) ([]RemoteEmoji, error) {
		files := &emojiTestStore{}
		service := &NoteService{
			Host:   "miuno.example",
			Emojis: files,
		}
		_, err := service.ExtractEmojis(context.Background(), tags, noteTestLoopHost)
		return files.written, err
	}

	if written, err := read(validTag()); err != nil || len(written) != 1 {
		t.Errorf("the emoji of the tag that holds everything was %d written with the failure %v, want 1 and none", len(written), err)
	}
	for _, test := range []struct {
		name string
		tag  IObject
	}{
		{"the picture of a list holds no emoji", tagWith("icon", []any{validTag()["icon"]})},
		{"the empty list holds no emoji", tagWith("icon", []any{})},
		{"the picture of a text holds no emoji", tagWith("icon", "https://"+noteTestLoopHost+"/files/shipit.png")},
		{"the picture of a number holds no emoji", tagWith("icon", float64(7))},
		{"the picture of the truth holds no emoji", tagWith("icon", true)},
		{"the picture that holds no url holds no emoji", tagWith("icon", IObject{"type": "Image"})},
		{"the picture whose url holds the nothing holds no emoji", tagWith("icon", IObject{"type": "Image", "url": nil})},
		{"the picture whose url is no text holds no emoji", tagWith("icon", IObject{"type": "Image", "url": float64(42)})},
	} {
		t.Run(test.name, func(t *testing.T) {
			written, err := read(test.tag)
			if err != nil {
				t.Fatalf("the tag that holds no emoji of its own failed the reading: %v", err)
			}
			if len(written) != 0 {
				t.Errorf("the instance holds %d emojis, want none", len(written))
			}
		})
	}
	for _, test := range []struct {
		name string
		tags []any
	}{
		{"the tag that holds the nothing for the picture fails the reading", []any{tagWith("icon", nil)}},
		{"the tag whose picture is not there fails the reading", []any{tagWithout("icon")}},
		{"the tag that names no name fails the reading", []any{tagWithout("name")}},
		{"the tag whose name is the nothing fails the reading", []any{tagWith("name", nil)}},
		{"the tag whose name is no text fails the reading", []any{tagWith("name", float64(42))}},
		{"a tag that fails the reading keeps the ones beside it unwritten", []any{validTag(), tagWith("icon", nil)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			written, err := read(test.tags...)
			if err == nil {
				t.Fatal("the tag that fails the reading was not heard of")
			}
			if len(written) != 0 {
				t.Errorf("the instance holds %d emojis of a reading that failed, want none", len(written))
			}
		})
	}
	written, err := read(validTag(), tagWith("icon", []any{}))
	if err != nil {
		t.Fatalf("the tag of the list failed the reading of the ones beside it: %v", err)
	}
	if len(written) != 1 {
		t.Errorf("the instance holds %d emojis, want the one of the tag that holds everything", len(written))
	}
}

// TestTheTextOfTheNoteIsReadTheWayTheFieldsNameIt checks the ways the
// reading of the text of a note tells the fields of the document apart.
//
// The upstream backend reads the source of the markup first, then the field
// that Misskey names, and the content of the HTML last; a field that Misskey
// names but that holds the nothing that is there names no text of its own
// and ends the reading of the text, so the content of the HTML does not
// answer for it; and a field that holds something that is no text is
// refused.
//
// Source: packages/backend/src/core/activitypub/models/ApNoteService.ts:189
func TestTheTextOfTheNoteIsReadTheWayTheFieldsNameIt(t *testing.T) {
	read := func(fields IObject) (*string, error) {
		document := IObject{
			"id":           noteTestLoopNoteA,
			"type":         "Note",
			"attributedTo": noteTestLoopActorURI,
		}
		for name, value := range fields {
			document[name] = value
		}
		note, err := (&NoteService{}).ReadNoteDocument(t.Context(), document, noteTestLoopNoteA, nil)
		if err != nil {
			return nil, err
		}
		return note.Text, nil
	}

	for _, test := range []struct {
		name   string
		fields IObject
		want   *string
		err    bool
	}{
		{
			"the field that Misskey names the text names it",
			IObject{"_misskey_content": "mfm source"},
			pointerOf("mfm source"), false,
		},
		{
			"the field that Misskey names before the content of the HTML wins",
			IObject{"_misskey_content": "mfm source", "content": "html"},
			pointerOf("mfm source"), false,
		},
		{
			"the source of the markup wins over the field that Misskey names",
			IObject{
				"source":           IObject{"mediaType": "text/x.misskeymarkdown", "content": "mfm"},
				"_misskey_content": "other",
			},
			pointerOf("mfm"), false,
		},
		{
			"the source that names no text lets the field that Misskey names answer",
			IObject{
				"source":           IObject{"mediaType": "text/x.misskeymarkdown", "content": float64(7)},
				"_misskey_content": "mfm source",
			},
			pointerOf("mfm source"), false,
		},
		{
			"the nothing that is there names no text and no content of the HTML",
			IObject{"_misskey_content": nil, "content": "html"},
			nil, false,
		},
		{
			"the content of the HTML answers for the field that is not there",
			IObject{"content": "html"},
			pointerOf("html"), false,
		},
		{
			"a field that holds something that is no text is refused",
			IObject{"_misskey_content": float64(42)},
			nil, true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			text, err := read(test.fields)
			if test.err {
				if err == nil {
					t.Fatal("the field that holds no text was not heard of")
				}
				return
			}
			if err != nil {
				t.Fatalf("read the note: %v", err)
			}
			if test.want == nil {
				if text != nil {
					t.Errorf("the text of the note is %q, want none", *text)
				}
				return
			}
			if text == nil || *text != *test.want {
				t.Errorf("the text of the note is %v, want %q", text, *test.want)
			}
		})
	}
}
