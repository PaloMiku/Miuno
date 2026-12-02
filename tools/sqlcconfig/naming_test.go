/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// TestGoNameReproducesTreeNames checks that the rule of the naming reproduces every
// name the tree had before the compiler took the rows.
//
// The file is the record of the names in use on 2026-11-05, and the only one left
// after the model package retires. A column the rule names differently is a column
// whose callers would all break.
func TestGoNameReproducesTreeNames(t *testing.T) {
	file, err := os.Open("testdata/fields.tsv")
	if err != nil {
		t.Fatalf("open the names of the tree: %v", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	count := 0
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			t.Fatalf("the line %q is not a column and a name", line)
		}
		column, want := parts[0], parts[1]
		if got := GoName(column); got != want {
			t.Errorf("the column %q is named %q by the rule and %q by the tree", column, got, want)
		}
		count++
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read the names of the tree: %v", err)
	}
	if count == 0 {
		t.Fatal("the file of the names of the tree is empty")
	}
	t.Logf("%d names of the tree are reproduced", count)
}

// TestGoNameKeepsInitialisms covers the parts of the rule that the names of the tree
// do not cover.
func TestGoNameKeepsInitialisms(t *testing.T) {
	cases := map[string]string{
		"id":             "ID",
		"avatarId":       "AvatarID",
		"avatarUrl":      "AvatarURL",
		"movedToUri":     "MovedToURI",
		"fileIds":        "FileIDs",
		"crc32":          "CRC32",
		"cw":             "CW",
		"followersCount": "FollowersCount",
		"updatedAt":      "UpdatedAt",
	}
	for column, want := range cases {
		if got := GoName(column); got != want {
			t.Errorf("the column %q is named %q, want %q", column, got, want)
		}
	}
}

// TestGoNameKeepsExceptions checks the two columns the rule cannot see.
func TestGoNameKeepsExceptions(t *testing.T) {
	cases := map[string]string{
		"roleIdsThatCanBeUsedThisEmojiAsReaction": "RoleIDs",
		"publickey": "PublicKey",
	}
	for column, want := range cases {
		if got := GoName(column); got != want {
			t.Errorf("the column %q is named %q, want %q", column, got, want)
		}
	}
}
