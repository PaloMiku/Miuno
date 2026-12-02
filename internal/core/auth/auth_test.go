/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package auth

import (
	"reflect"
	"testing"
)

func TestEffectivePermission(t *testing.T) {
	tests := []struct {
		name  string
		token []string
		app   []string
		want  []string
	}{
		{
			name:  "the token names the scopes it was granted",
			token: []string{"read"},
			app:   []string{"read", "write"},
			want:  []string{"read"},
		},
		{
			name:  "a token without scopes carries the permissions of the application",
			token: nil,
			app:   []string{"read", "write"},
			want:  []string{"read", "write"},
		},
		{
			name:  "an empty list is a token without scopes",
			token: []string{},
			app:   []string{"read"},
			want:  []string{"read"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := effectivePermission(test.token, test.app); !reflect.DeepEqual(got, test.want) {
				t.Errorf("effectivePermission(%v, %v) = %v, want %v", test.token, test.app, got, test.want)
			}
		})
	}
}
