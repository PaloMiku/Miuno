//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// anEmojiArchive makes an archive with one emoji the archive holds the image
// of and one it does not.
func anEmojiArchive(t *testing.T) []byte {
	t.Helper()

	var out bytes.Buffer
	writer := zip.NewWriter(&out)

	records := []map[string]any{
		{
			"fileName":   "present.png",
			"downloaded": true,
			"emoji": map[string]any{
				"name":    "present",
				"aliases": []string{},
			},
		},
		{
			"fileName":   "missing.png",
			"downloaded": true,
			"emoji": map[string]any{
				"name":    "missing",
				"aliases": []string{},
			},
		},
	}
	meta, err := json.Marshal(map[string]any{"emojis": records})
	if err != nil {
		t.Fatalf("write the meta: %v", err)
	}
	entry, err := writer.Create("meta.json")
	if err != nil {
		t.Fatalf("write the meta: %v", err)
	}
	if _, err := entry.Write(meta); err != nil {
		t.Fatalf("write the meta: %v", err)
	}

	entry, err = writer.Create("present.png")
	if err != nil {
		t.Fatalf("write the image: %v", err)
	}
	if _, err := entry.Write(picture(t)); err != nil {
		t.Fatalf("write the image: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close the archive: %v", err)
	}
	return out.Bytes()
}

// TestTheImportResultEndpointTellsWhatTheImportDid checks that the endpoint of
// the port answers the counts of the import rather than the empty answer of the
// compatible endpoint.
func TestTheImportResultEndpointTellsWhatTheImportDid(t *testing.T) {
	h := newEmojiEndpointHarness(t)

	meta.Forget()
	t.Cleanup(meta.Forget)
	if _, err := h.pool.Exec(h.ctx,
		`INSERT INTO "meta" (id, "rootUserId") VALUES ('x', $1)
		 ON CONFLICT (id) DO UPDATE SET "rootUserId" = EXCLUDED."rootUserId"`, h.user.ID); err != nil {
		t.Fatalf("make the account the root of the instance: %v", err)
	}

	archive := h.aFileOfTheDrive(t, "emojis.zip", anEmojiArchive(t))

	answer, err := miunoEmojiImportZip(h.ctx, h.request(api.Params{"fileId": archive.ID}, false))
	if err != nil {
		t.Fatalf("import the archive: %v", err)
	}

	result, ok := answer.(map[string]any)
	if !ok {
		t.Fatalf("the answer is %T, want an object", answer)
	}
	if result["imported"] != 1 || result["skipped"] != 1 || result["failed"] != 0 || result["total"] != 2 {
		t.Fatalf("the answer is %v, want imported 1, skipped 1, failed 0, total 2", result)
	}
	errorsOfImport, ok := result["errors"].([]any)
	if !ok || len(errorsOfImport) != 1 {
		t.Fatalf("the answer names %v errors, want the one entry the archive misses", result["errors"])
	}
	failure, ok := errorsOfImport[0].(map[string]any)
	if !ok || failure["fileName"] != "missing.png" || failure["name"] != "missing" {
		t.Fatalf("the failure is %v, want the entry missing.png", errorsOfImport[0])
	}

	found, err := h.emojis.FindDetailedByName(h.ctx, "present")
	if err != nil || found == nil {
		t.Fatalf("the imported emoji is %v, %v, want it in the instance", found, err)
	}
}

// TestTheImportResultEndpointNeedsAnArchive checks that a file that is not
// there is refused rather than answered as an empty import.
func TestTheImportResultEndpointNeedsAnArchive(t *testing.T) {
	h := newEmojiEndpointHarness(t)

	meta.Forget()
	t.Cleanup(meta.Forget)
	if _, err := h.pool.Exec(h.ctx,
		`INSERT INTO "meta" (id, "rootUserId") VALUES ('x', $1)
		 ON CONFLICT (id) DO UPDATE SET "rootUserId" = EXCLUDED."rootUserId"`, h.user.ID); err != nil {
		t.Fatalf("make the account the root of the instance: %v", err)
	}

	_, err := miunoEmojiImportZip(h.ctx, h.request(api.Params{"fileId": "000000000000000000000000"}, false))
	if code := apiCode(err); code != "INVALID_PARAM" {
		t.Fatalf("the import answered %v, want INVALID_PARAM", err)
	}
}
