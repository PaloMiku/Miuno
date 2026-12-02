/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
)

func TestDraftOptionsAcceptNullableComposerFields(t *testing.T) {
	for _, create := range []bool{true, false} {
		t.Run(map[bool]string{true: "create", false: "update"}[create], func(t *testing.T) {
			opts, err := readDraftOptions(&api.Request{Params: api.Params{
				"text": "hello", "cw": nil, "hashtag": nil, "visibility": "public",
				"localOnly": false, "reactionAcceptance": nil, "replyId": nil,
				"renoteId": nil, "channelId": nil, "fileIds": []any{},
				"visibleUserIds": []any{}, "poll": nil, "scheduledAt": nil,
				"isActuallyScheduled": false,
			}}, create)
			if err != nil {
				t.Fatalf("normal composer request was rejected: %v", err)
			}
			if !opts.CW.Given || opts.CW.Value != nil || !opts.Hashtag.Given || opts.Hashtag.Value != nil {
				t.Fatalf("nullable fields were not cleared: %+v", opts)
			}
		})
	}
}

func TestDraftOptionsRejectEmptyContentWarning(t *testing.T) {
	if _, err := readDraftOptions(&api.Request{Params: api.Params{"cw": ""}}, true); err == nil {
		t.Fatal("empty content warning must be rejected")
	}
}
