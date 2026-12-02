/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji

import (
	"reflect"
	"testing"
)

// TestFilterOfReadsAnEmptyTextAsNoFilter checks that a text filter that holds
// no word keeps every emoji, the way the upstream multipleWordsToQuery does,
// rather than matching none of them.
func TestFilterOfReadsAnEmptyTextAsNoFilter(t *testing.T) {
	empty := ""
	query := &FetchQuery{
		Name:        &empty,
		URI:         &empty,
		PublicURL:   &empty,
		Type:        &empty,
		Aliases:     &empty,
		Category:    &empty,
		License:     &empty,
		Host:        &empty,
		HostType:    "remote",
		RoleIDs:     []string{},
		UpdatedAtTo: nil,
	}

	filter, err := filterOf(FetchOptions{Query: query})
	if err != nil {
		t.Fatalf("read the filters: %v", err)
	}

	if filter.names != nil || filter.uris != nil || filter.publicURLs != nil ||
		filter.types != nil || filter.aliases != nil || filter.categories != nil ||
		filter.licenses != nil || filter.hosts != nil {
		t.Fatalf("the empty texts became filters: %+v", filter)
	}
	if !filter.hostRemote || filter.hostLocal {
		t.Fatalf("hostType remote = (local %v, remote %v), want (false, true)", filter.hostLocal, filter.hostRemote)
	}
}

// TestFilterOfReadsTheWordsOfAText checks that a text filter keeps the words
// of the text, escaped the way the upstream sqlLikeEscape escapes them.
func TestFilterOfReadsTheWordsOfAText(t *testing.T) {
	text := "one 50%_two"
	query := &FetchQuery{Name: &text}

	filter, err := filterOf(FetchOptions{Query: query})
	if err != nil {
		t.Fatalf("read the filters: %v", err)
	}

	want := []string{"%one%", `%50\%\_two%`}
	if !reflect.DeepEqual(filter.names, want) {
		t.Fatalf("names = %#v, want %#v", filter.names, want)
	}
}

// TestSortKeysOfReadsEveryKeyOfTheList checks the keys of the upstream
// fetchEmojisSortKeys, including the keys of the columns the port reads with
// a sign in front of the column.
func TestSortKeysOfReadsEveryKeyOfTheList(t *testing.T) {
	keys := []string{
		"+id", "-updatedAt", "+name", "-host", "+uri", "-publicUrl", "+type",
		"-aliases", "+category", "-license", "+isSensitive", "-localOnly",
		"+roleIdsThatCanBeUsedThisEmojiAsReaction",
	}

	one, two, three := sortKeysOf(keys)
	if one != "+id" || two != "-updatedAt" || three != "+name" {
		t.Fatalf("sort keys = (%q, %q, %q), want the first three keys", one, two, three)
	}

	for _, key := range keys {
		normalized, ok := normalizeSortKey(key)
		if !ok || normalized != key {
			t.Fatalf("the key %q is read as (%q, %v)", key, normalized, ok)
		}
	}
}

// TestSortKeysOfLeavesAnUnknownKeyOut checks that a key the list cannot be
// ordered by is left out, and that a list without a key is ordered by the
// newest identifier.
func TestSortKeysOfLeavesAnUnknownKeyOut(t *testing.T) {
	one, two, three := sortKeysOf([]string{"+bogus", "-name"})
	if one != "-name" || two != "" || three != "" {
		t.Fatalf("sort keys = (%q, %q, %q), want (-name, , )", one, two, three)
	}

	one, two, three = sortKeysOf([]string{"+bogus"})
	if one != "-id" || two != "" || three != "" {
		t.Fatalf("sort keys = (%q, %q, %q), want (-id, , )", one, two, three)
	}
}
