/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"errors"
	"reflect"
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// TestReadAdminEmojiSortKeysAcceptsTheKeysOfTheList checks that every key of
// the upstream fetchEmojisSortKeys reaches the list, and that a key the list
// cannot be ordered by is refused with the error of an invalid parameter.
func TestReadAdminEmojiSortKeysAcceptsTheKeysOfTheList(t *testing.T) {
	keys := []string{
		"+id", "-id", "+updatedAt", "-updatedAt", "+name", "-name",
		"+host", "-host", "+uri", "-uri", "+publicUrl", "-publicUrl",
		"+type", "-type", "+aliases", "-aliases", "+category", "-category",
		"+license", "-license", "+isSensitive", "-isSensitive",
		"+localOnly", "-localOnly",
		"+roleIdsThatCanBeUsedThisEmojiAsReaction",
		"-roleIdsThatCanBeUsedThisEmojiAsReaction",
	}

	values := make([]any, len(keys))
	for i, key := range keys {
		values[i] = key
	}

	got, err := readAdminEmojiSortKeys(&api.Request{Params: api.Params{"sortKeys": values}})
	if err != nil {
		t.Fatalf("read the sort keys: %v", err)
	}
	if !reflect.DeepEqual(got, keys) {
		t.Fatalf("sort keys = %#v, want %#v", got, keys)
	}

	_, err = readAdminEmojiSortKeys(&api.Request{Params: api.Params{
		"sortKeys": []any{"+bogus"},
	}})
	if err == nil {
		t.Fatalf("the invalid key was accepted")
	}
	var apiErr *apierr.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "INVALID_PARAM" {
		t.Fatalf("the invalid key failed with %v, want INVALID_PARAM", err)
	}
}

// TestReadEmojiUpdateParamsClearsAListWithNull checks that a list the caller
// clears is read as the empty list, and that a property the caller does not
// name stays out of the change.
func TestReadEmojiUpdateParamsClearsAListWithNull(t *testing.T) {
	params, err := readEmojiUpdateParams(&api.Request{Params: api.Params{
		"id":          "an-id",
		"aliases":     nil,
		"isSensitive": true,
	}})
	if err != nil {
		t.Fatalf("read the change: %v", err)
	}

	if aliases, ok := params["aliases"].([]string); !ok || aliases == nil || len(aliases) != 0 {
		t.Fatalf("aliases = %#v, want an empty list", params["aliases"])
	}
	if _, ok := params["roleIdsThatCanBeUsedThisEmojiAsReaction"]; ok {
		t.Fatalf("a property the caller did not name reached the change")
	}
	if sensitive, ok := params["isSensitive"].(bool); !ok || !sensitive {
		t.Fatalf("isSensitive = %#v, want true", params["isSensitive"])
	}
}
