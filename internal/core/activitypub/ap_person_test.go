/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"fmt"
	"math"
	"testing"
)

// The address of the account of another instance whose featured notes the
// tests read, and of the collection of them.
const (
	featuredTestHost       = "featured.example"
	featuredTestActorURI   = "https://" + featuredTestHost + "/users/actor"
	featuredTestCollection = "https://" + featuredTestHost + "/users/actor/collections/featured"
)

// featuredTestStore answers the account that the tests read and holds the
// notes that the reading pinned.
type featuredTestStore struct {
	AccountStore

	account   *RemoteAccount
	pinnedIDs []string
}

func (s *featuredTestStore) FindPersonByID(context.Context, string) (*RemoteAccount, error) {
	return s.account, nil
}

func (s *featuredTestStore) UpdatePersonFeatured(_ context.Context, userID string, noteIDs []string) error {
	if s.account == nil || s.account.ID != userID {
		return fmt.Errorf("the pins of the wrong account: %s", userID)
	}
	s.pinnedIDs = noteIDs
	return nil
}

// featuredTestNotes answers the notes of the collection of the featured
// notes of the account.
type featuredTestNotes struct {
	NoteResolver

	failures map[string]bool
	resolved []string
}

func (n *featuredTestNotes) ResolveNote(_ context.Context, value APObject, _ Resolver) (*RemoteNote, error) {
	uri, _ := APID(value)
	if n.failures[uri] {
		return nil, fmt.Errorf("the note %s cannot be read", uri)
	}
	n.resolved = append(n.resolved, uri)
	return &RemoteNote{ID: uri, URI: uri}, nil
}

// featuredTestResolver answers the documents of the account and of the
// collection of the featured notes of it.
type featuredTestResolver struct {
	documents map[string]IObject
}

func (r *featuredTestResolver) Resolve(_ context.Context, value APObject) (IObject, error) {
	if document, ok := value.(map[string]any); ok {
		return document, nil
	}
	address, ok := value.(string)
	if !ok {
		return nil, ErrCannotDetermineID
	}
	document, found := r.documents[address]
	if !found {
		return nil, &StatusError{StatusCode: 404, Message: "not found"}
	}
	return document, nil
}

func (r *featuredTestResolver) ResolveCollection(ctx context.Context, value APObject) (ICollection, error) {
	document, err := r.Resolve(ctx, value)
	if err != nil {
		return nil, err
	}
	if !IsCollectionOrOrderedCollection(document) {
		return nil, newAPError("unrecognized collection type")
	}
	return document, nil
}

// featuredTestDocuments answers with the collection that holds the items
// the test names, and with the document of every note of the items.
func featuredTestDocuments(items []any) map[string]IObject {
	documents := map[string]IObject{
		featuredTestCollection: {
			"id":           featuredTestCollection,
			"type":         "OrderedCollection",
			"orderedItems": items,
		},
	}
	for _, item := range items {
		if uri, ok := item.(string); ok {
			documents[uri] = IObject{
				"id":   uri,
				"type": "Note",
			}
		}
	}
	return documents
}

// TestTheFeaturedNotesOfAnAccountArePinnedInTheOrderOfTheCollection checks
// that the first notes of the kind `Note` of the featured collection of an
// account are pinned under the account, and that the order of the
// collection is the order of the pins.
//
// The upstream backend holds the first five notes of the collection of the
// account as the pinned notes of it, and the items of the collection that
// are of another kind stand between the notes without counting into the
// five.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:703
func TestTheFeaturedNotesOfAnAccountArePinnedInTheOrderOfTheCollection(t *testing.T) {
	featured := featuredTestCollection
	items := make([]any, 0, 12)
	for i := 0; i < FeaturedNotesLimit; i++ {
		items = append(items, fmt.Sprintf("https://%s/notes/%d", featuredTestHost, i))
	}
	// The items that are of another kind are not read as notes, and they do
	// not count into the five that the instance holds.
	items = append(items, featuredTestCollection+"#activity", "https://"+featuredTestHost+"/notes/5")

	store := &featuredTestStore{account: &RemoteAccount{
		ID:       "account-1",
		URI:      featuredTestActorURI,
		Host:     featuredTestHost,
		Featured: &featured,
	}}
	notes := &featuredTestNotes{}
	service := &PersonService{
		Host:     "miuno.example",
		Accounts: store,
		Notes:    notes,
		Resolver: &featuredTestResolver{documents: featuredTestDocuments(items)},
	}

	if err := service.UpdateFeatured(context.Background(), store.account.ID, nil); err != nil {
		t.Fatalf("read the featured notes of the account: %v", err)
	}

	if len(store.pinnedIDs) != FeaturedNotesLimit {
		t.Fatalf("the account holds %d pinned notes, want %d", len(store.pinnedIDs), FeaturedNotesLimit)
	}
	for i, id := range store.pinnedIDs {
		want := fmt.Sprintf("https://%s/notes/%d", featuredTestHost, i)
		if id != want {
			t.Errorf("the pin %d holds the note %s, want %s", i, id, want)
		}
	}
}

// TestTheFeaturedNotesOfAnAccountThatCannotBeReadLeaveTheAccountAlone
// checks that the failure of the reading of the collection or of a note of
// it is a failure of the reading alone, and that the pins of the account
// hold as they were.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:475
func TestTheFeaturedNotesOfAnAccountThatCannotBeReadLeaveTheAccountAlone(t *testing.T) {
	featured := featuredTestCollection
	items := []any{
		"https://" + featuredTestHost + "/notes/0",
		"https://" + featuredTestHost + "/notes/1",
	}

	documents := featuredTestDocuments(items)
	store := &featuredTestStore{account: &RemoteAccount{
		ID:       "account-1",
		URI:      featuredTestActorURI,
		Host:     featuredTestHost,
		Featured: &featured,
	}}
	notes := &featuredTestNotes{failures: map[string]bool{
		"https://" + featuredTestHost + "/notes/1": true,
	}}
	service := &PersonService{
		Host:     "miuno.example",
		Accounts: store,
		Notes:    notes,
		Resolver: &featuredTestResolver{documents: documents},
	}

	if err := service.UpdateFeatured(context.Background(), store.account.ID, nil); err == nil {
		t.Fatal("the note that cannot be read was not heard of")
	}
	if store.pinnedIDs != nil {
		t.Errorf("the pins of the account were written: %v", store.pinnedIDs)
	}
}

// TestTheAccountOfTheInstanceAndTheAccountWithoutFeaturedNotesAreLeftAlone
// checks that the featured notes of the account of the instance and of the
// account without the address of a collection are not read, because the
// collection of the account of the instance is served by the instance
// itself, and the account without an address holds no collection.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:706
func TestTheAccountOfTheInstanceAndTheAccountWithoutFeaturedNotesAreLeftAlone(t *testing.T) {
	featured := featuredTestCollection
	for _, account := range []*RemoteAccount{
		{ID: "local", Host: "", Featured: &featured},
		{ID: "remote", Host: featuredTestHost, Featured: nil},
		{ID: "remote", Host: featuredTestHost},
	} {
		store := &featuredTestStore{account: account}
		service := &PersonService{Host: "miuno.example", Accounts: store, Notes: &featuredTestNotes{}}

		if err := service.UpdateFeatured(context.Background(), account.ID, nil); err != nil {
			t.Fatalf("read the featured notes of the account %s: %v", account.ID, err)
		}
		if store.pinnedIDs != nil {
			t.Errorf("the pins of the account %s were written: %v", account.ID, store.pinnedIDs)
		}
	}
}

// TestTheCollectionsOfAnActorMustHaveAnAddress checks that a collection
// field that names nothing is not treated as a field that is not there.
//
// The upstream backend reads an empty identifier as a wrong collection, so
// an account cannot pass validation with a field that only looks like a
// collection.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:110
func TestTheCollectionsOfAnActorMustHaveAnAddress(t *testing.T) {
	for _, collection := range []string{"outbox", "followers", "following"} {
		actor := IObject{
			"id":                featuredTestActorURI,
			"type":              "Person",
			"inbox":             "https://" + featuredTestHost + "/users/actor/inbox",
			"preferredUsername": "actor",
			collection:          "",
		}

		service := &PersonService{}
		if _, err := service.ValidateActor(actor, featuredTestActorURI); err == nil {
			t.Errorf("the %s of the actor held no address, but validation passed", collection)
		}
	}
}

// TestTheKindOfTheFeaturedCollectionChoosesItsItems checks that a
// `Collection` is read from `items` and an `OrderedCollection` from
// `orderedItems`, even when a document carries both fields.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:717
func TestTheKindOfTheFeaturedCollectionChoosesItsItems(t *testing.T) {
	featured := featuredTestCollection
	noteURI := "https://" + featuredTestHost + "/notes/from-items"
	otherURI := "https://" + featuredTestHost + "/notes/from-ordered-items"
	documents := map[string]IObject{
		featuredTestCollection: {
			"id":           featuredTestCollection,
			"type":         "Collection",
			"items":        []any{noteURI},
			"orderedItems": []any{otherURI},
		},
		noteURI:  {"id": noteURI, "type": "Note"},
		otherURI: {"id": otherURI, "type": "Note"},
	}
	store := &featuredTestStore{account: &RemoteAccount{
		ID:       "account-1",
		URI:      featuredTestActorURI,
		Host:     featuredTestHost,
		Featured: &featured,
	}}
	notes := &featuredTestNotes{}
	service := &PersonService{
		Host:     "miuno.example",
		Accounts: store,
		Notes:    notes,
		Resolver: &featuredTestResolver{documents: documents},
	}

	if err := service.UpdateFeatured(context.Background(), store.account.ID, nil); err != nil {
		t.Fatalf("read the featured notes: %v", err)
	}
	if len(store.pinnedIDs) != 1 || store.pinnedIDs[0] != noteURI {
		t.Errorf("the account pins %v, want [%s]", store.pinnedIDs, noteURI)
	}
}

// TestTheFirstPictureOfAListThatNamesAnAddressIsTaken checks that the first
// entry of a list of pictures that carries an address is the picture of the
// account, and that the reading does not go on to the next entry when the
// address of the first one cannot be read as a picture.
//
// The upstream backend picks the first entry of the list that holds a truthy
// address, and hands that entry alone to the reading of the picture.
//
// The field that holds no picture, or a picture without an address, answers
// that the account takes the picture it held away, and the field that names
// a picture the instance cannot read answers nothing.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:258
func TestTheFirstPictureOfAListThatNamesAnAddressIsTaken(t *testing.T) {
	first := "https://" + featuredTestHost + "/pictures/first"
	second := "https://" + featuredTestHost + "/pictures/second"

	for _, test := range []struct {
		name  string
		value APObject
		want  *string
		read  bool
	}{
		{"the first entry of the list wins", []any{
			map[string]any{"url": first},
			map[string]any{"url": second},
		}, &first, true},
		{"the entry without an address is passed over", []any{
			map[string]any{},
			map[string]any{"url": second},
		}, &second, true},
		{"a list entry that is not a picture is passed over", []any{
			"a text", nil,
			map[string]any{"url": second},
		}, &second, true},
		{"a picture that stands alone is taken", map[string]any{"url": first}, &first, true},
		{"the address that is not safe is refused", []any{
			map[string]any{"url": "ftp://" + featuredTestHost + "/pictures/first"},
			map[string]any{"url": second},
		}, nil, false},
		{"the empty address is passed over", []any{
			map[string]any{"url": ""},
			map[string]any{"url": second},
		}, &second, true},
		{"a picture without an address takes the picture away", map[string]any{}, nil, true},
		{"an address that is not there takes the picture away", map[string]any{"url": nil}, nil, true},
		{"an empty list takes the picture away", []any{}, nil, true},
		{"an address that is not a text names nothing", map[string]any{"url": float64(5)}, nil, false},
		{"a value that is not a picture names nothing", "a text", nil, false},
		{"nothing takes the picture away", nil, nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			held, read := personImage(test.value)
			if test.want == nil {
				if held != nil {
					t.Errorf("the picture of the account is %v, want none", *held)
				}
				if read != test.read {
					t.Errorf("the field of the picture answered %v, want %v", read, test.read)
				}
				return
			}
			if held == nil || *held != *test.want {
				t.Errorf("the picture of the account is %v, want %s", held, *test.want)
			}
			if !read {
				t.Error("the field of the picture answered nothing for a picture it read")
			}
		})
	}
}

// TestTheDayOfBirthIsReadFromTheHeadOfTheField checks that the day of the
// birth of an account is read from the beginning of the field alone, and
// that a date that follows other text names no birthday.
//
// The upstream backend anchors the pattern of the date at the beginning of
// the field, so the field may carry a date that is followed by more text.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:343
func TestTheDayOfBirthIsReadFromTheHeadOfTheField(t *testing.T) {
	day := "2000-01-01"
	for _, test := range []struct {
		name  string
		value string
		want  *string
	}{
		{"the day stands alone", day, &day},
		{"the day is followed by text", day + " in the spring", &day},
		{"the day follows text", "born on " + day, nil},
		{"the day is too short", "2000-01-0", nil},
		{"the day holds letters", "200X-01-01", nil},
		{"the field is empty", "", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			person := IObject{"vcard:bday": test.value}
			held := personBirthday(person)
			if test.want == nil {
				if held != nil {
					t.Errorf("the day of the birth is %v, want none", *held)
				}
				return
			}
			if held == nil || *held != *test.want {
				t.Errorf("the day of the birth is %v, want %s", held, *test.want)
			}
		})
	}
}

// TestTheMomentsBeforeWhichTheNotesAreHiddenAreReadAsNumbers checks that
// the moments the document of an account names for the visibility of its
// notes are read when they name a number, and that a value that names no
// number is not turned into one.
//
// The upstream backend hands the value of the document to the database of
// the instance, which reads a number and a text that names a number alike
// and refuses the rest, so a value that names no number stops the reading
// of the whole account. The port refuses the field alone, so the account
// is read without it.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:393
func TestTheMomentsBeforeWhichTheNotesAreHiddenAreReadAsNumbers(t *testing.T) {
	for _, test := range []struct {
		name  string
		value APObject
		want  *int32
	}{
		{"a number is taken", float64(3600), pointerOf[int32](3600)},
		{"a negative number is taken", float64(-3600), pointerOf[int32](-3600)},
		{"the smallest moment is taken", float64(math.MinInt32), pointerOf[int32](math.MinInt32)},
		{"the greatest moment is taken", float64(math.MaxInt32), pointerOf[int32](math.MaxInt32)},
		{"a number that is not whole is refused", float64(5.7), nil},
		{"a number that is too great is refused", float64(1e20), nil},
		{"a number that is too small is refused", float64(-1e20), nil},
		{"a text that names a number is taken", "3600", pointerOf[int32](3600)},
		{"a text with spaces around the number is taken", " 3600 ", pointerOf[int32](3600)},
		{"a text that names no number is refused", "someday", nil},
		{"a text that names a fraction is refused", "5.7", nil},
		{"a truth is refused", true, nil},
		{"nothing is refused", nil, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			held := personInt32(test.value)
			if test.want == nil {
				if held != nil {
					t.Errorf("the moment is %v, want none", *held)
				}
				return
			}
			if held == nil || *held != *test.want {
				t.Errorf("the moment is %v, want %d", held, *test.want)
			}
		})
	}
}

// TestTheOtherAddressesOfAnAccountKeepTheOnesThatNameAddresses checks that
// the list of the other addresses of an account keeps the entries that name
// an address, and that the entries that name nothing else are dropped.
//
// The upstream backend hands every entry of the list to the database of the
// instance, which reads the entries that name no address as their telling,
// so a list that holds a number holds the text of the number. The port
// keeps the entries that name an address alone.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:379
func TestTheOtherAddressesOfAnAccountKeepTheOnesThatNameAddresses(t *testing.T) {
	address := "https://" + featuredTestHost + "/users/other"
	person := IObject{
		"alsoKnownAs": []any{
			float64(5), nil, map[string]any{"id": "an object"}, address,
		},
	}
	held := personAlsoKnownAs(person)
	if len(held) != 1 || held[0] != address {
		t.Errorf("the other addresses are %v, want [%s]", held, address)
	}

	single := personAlsoKnownAs(IObject{"alsoKnownAs": address})
	if len(single) != 1 || single[0] != address {
		t.Errorf("the other addresses of one are %v, want [%s]", single, address)
	}

	if number := personAlsoKnownAs(IObject{"alsoKnownAs": float64(5)}); len(number) != 0 {
		t.Errorf("the other addresses of a number are %v, want none", number)
	}

	if empty := personAlsoKnownAs(IObject{}); len(empty) != 0 {
		t.Errorf("the other addresses of nothing are %v, want none", empty)
	}
}

// TestThePlaceOfAnAccountIsReadWhenItNamesAPlace checks that the place of
// an account is read when the field of the document of it names a place,
// and that the fields that name no place are dropped.
//
// The upstream backend hands the value of the field to the database of the
// instance, which reads the values that are not texts as their telling, so
// a place that is a number is held as the text of the number. The port
// holds the fields that name a place alone.
//
// Source: packages/backend/src/core/activitypub/models/ApPersonService.ts:415
func TestThePlaceOfAnAccountIsReadWhenItNamesAPlace(t *testing.T) {
	place := "the north shore"
	if held := personLocation(IObject{"vcard:Address": place}); held == nil || *held != place {
		t.Errorf("the place is %v, want %s", held, place)
	}
	if held := personLocation(IObject{"vcard:Address": float64(5)}); held != nil {
		t.Errorf("the place of a number is %v, want none", *held)
	}
	if held := personLocation(IObject{"vcard:Address": map[string]any{"name": place}}); held != nil {
		t.Errorf("the place of an object is %v, want none", *held)
	}
	if held := personLocation(IObject{}); held != nil {
		t.Errorf("the place of nothing is %v, want none", *held)
	}
}
