/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"strings"
	"testing"
)

// TestMapOfRenamesHoldsEveryNameOnce checks that the map of the renames holds every
// name once.
//
// A parameter may carry the name of a column and the map is one map, so a name that
// is in it twice is a map the compiler of the queries refuses to read.
func TestMapOfRenamesHoldsEveryNameOnce(t *testing.T) {
	columns := []string{"threadIds", "url", "publicKey", "id"}
	parameters := []string{"thread_ids", "url", "user_id", "role_ids"}

	out := configuration(columns, parameters)

	seen := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `"`) {
			continue
		}
		at := strings.Index(line, `":`)
		if at < 0 {
			continue
		}
		key := line[1:at]
		seen[key]++
	}

	for key, count := range seen {
		if count > 1 {
			t.Errorf("the map of the renames holds the name %q %d times", key, count)
		}
	}

	// The parameter that has the name of a column is renamed by the entry
	// of the column, and the name of the parameter is the same one.
	if _, ok := seen["url"]; !ok {
		t.Error("the map of the renames holds no name for the column and the parameter named url")
	}
	if _, ok := seen["role_ids"]; !ok {
		t.Error("the map of the renames holds no name for the parameter named role_ids")
	}
}
