/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
)

func TestMetadataWithNoIconIsNotFresh(t *testing.T) {
	now := time.Now()
	empty := ""
	instance := &federatedinstance.Instance{InfoUpdatedAt: &now}
	for _, test := range []struct {
		name     string
		instance *federatedinstance.Instance
	}{
		{name: "no icon", instance: instance},
		{name: "empty icon URLs", instance: &federatedinstance.Instance{InfoUpdatedAt: &now, IconURL: &empty, FaviconURL: &empty}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if metadataIsFresh(test.instance, now) {
				t.Fatal("metadata with no usable icon was treated as fresh")
			}
		})
	}
}

func TestMetadataAttemptForMissingIconIsThrottled(t *testing.T) {
	reader := &SQLInstanceMetadata{}
	if !reader.metadataBegun("empty.example", true) {
		t.Fatal("the first metadata attempt was refused")
	}
	reader.metadataDone("empty.example")
	if reader.metadataBegun("empty.example", true) {
		t.Fatal("a second metadata attempt for an iconless instance was not throttled")
	}
}

// TestHexColorOfReadsTheColorsTheThemesName checks the colors that the
// reader of the metadata of an instance can read: the ones of the six and
// the three digits of the hexadecimal and the ones of the three numbers of
// the light. A color that the reader cannot read is a color that the row of
// the instance holds nothing of, as the color of a word of the language is,
// which only the package tinycolor of the upstream backend reads.
func TestHexColorOfReadsTheColorsTheThemesName(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"#00aa55", "#00aa55"},
		{"#00AA55", "#00aa55"},
		{"  #00AA55  ", "#00aa55"},
		{"#0a5", "#00aa55"},
		{"rgb(0, 170, 85)", "#00aa55"},
		{"rgb(1,2,3)", "#010203"},
		{"", ""},
		{"red", ""},
		{"#0a", ""},
		{"#00a55", ""},
		{"#00ga55", ""},
		{"rgb(300, 1, 1)", ""},
		{"rgb(0, 170)", ""},
	}
	for _, testCase := range cases {
		if got := hexColorOf(testCase.raw); got != testCase.want {
			t.Errorf("hexColorOf(%q) = %q, want %q", testCase.raw, got, testCase.want)
		}
	}
}

// TestMetadataHoldsOneReadingOfAnInstanceAtATime checks the marks that hold
// the readings of the metadata of the instances apart: the first reading of
// an instance may begin, the ones that follow it while it goes on may not,
// and a reading whose work ended is forgotten, so that the metadata of the
// instance is read again when the next job of the federation asks for it.
func TestMetadataHoldsOneReadingOfAnInstanceAtATime(t *testing.T) {
	reader := &SQLInstanceMetadata{}

	if !reader.metadataBegun("test.instance", false) {
		t.Fatal("the first reading of an instance was refused")
	}
	if reader.metadataBegun("test.instance", false) {
		t.Fatal("a second reading of an instance went on beside the first")
	}
	if !reader.metadataBegun("other.instance", false) {
		t.Fatal("the reading of another instance was held by the first one")
	}

	reader.metadataDone("test.instance")
	if !reader.metadataBegun("test.instance", false) {
		t.Fatal("a reading whose work ended was not forgotten")
	}

	reader.metadataDone("Test.Instance")
	if !reader.metadataBegun("test.instance", false) {
		t.Fatal("the marks of the readings hold the case of the name of the host, which the rows of the instances do not")
	}
}
