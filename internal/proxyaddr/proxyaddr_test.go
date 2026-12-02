/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxyaddr

import "testing"

func TestTrustsEveryProxy(t *testing.T) {
	cases := []struct {
		name    string
		setting any
		want    bool
	}{
		{name: "the boolean", setting: true, want: true},
		{name: "the word", setting: "true", want: true},
		{name: "the list of the word", setting: []any{"true"}, want: true},
		{name: "a list of the networks", setting: []any{"10.0.0.0/8"}, want: false},
		{name: "the boolean of no proxy", setting: false, want: false},
		{name: "the setting that names no proxy", setting: nil, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			trust, err := Parse(tc.setting)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got := trust.TrustsEveryProxy(); got != tc.want {
				t.Errorf("TrustsEveryProxy() = %v, want %v", got, tc.want)
			}
		})
	}
}
