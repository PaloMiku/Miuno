//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	dbsettings "github.com/PaloMiku/miuno/internal/dbtest/settings"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// emojiEndpointHarness holds the services and the caller of the tests of the
// administration of the custom emojis.
type emojiEndpointHarness struct {
	ctx     context.Context
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	user    *sqlc.User
	deps    *api.Deps
	emojis  *emoji.Service
	files   *drive.Service
}

// newEmojiEndpointHarness makes an instance with one account.
func newEmojiEndpointHarness(t *testing.T) *emojiEndpointHarness {
	t.Helper()

	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	dbsettings.DriveStorage(t, ctx, pool, t.TempDir())
	cfg := &config.Config{
		URL:                    "http://miuno.test",
		AllowedPrivateNetworks: []string{"127.0.0.1/32"},
	}

	id := mid.AID(time.Now())
	if _, err := pool.Exec(ctx,
		`INSERT INTO "user" (id, username, "usernameLower", "updatedAt") VALUES ($1, $2, $2, now())`,
		id, "emoji-admin"); err != nil {
		t.Fatalf("write the account: %v", err)
	}
	account, err := queries.UserOfID(ctx, id)
	if err != nil {
		t.Fatalf("read the account: %v", err)
	}

	files := drive.NewService(pool, queries, cfg, nil)
	emojis := emoji.NewService(pool, queries)

	return &emojiEndpointHarness{
		ctx:     ctx,
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		user:    &account,
		emojis:  emojis,
		files:   files,
		deps: &api.Deps{
			Pool:    pool,
			Queries: queries,
			Config:  cfg,
			Users:   user.NewService(pool, queries, cfg),
			Drives:  files,
			Emojis:  emojis,
		},
	}
}

// request makes a request of the administration.
func (h *emojiEndpointHarness) request(params api.Params, application bool, permissions ...string) *api.Request {
	return &api.Request{
		Params: params,
		User: &api.User{
			ID:            h.user.ID,
			IsApplication: application,
			Permissions:   permissions,
		},
		Deps: h.deps,
	}
}

// aLocalEmoji makes an emoji of this instance.
func (h *emojiEndpointHarness) aLocalEmoji(t *testing.T, name string, options ...func(*emoji.AddOptions)) *emoji.Detailed {
	t.Helper()

	opts := emoji.AddOptions{Name: name, PublicURL: "http://miuno.test/files/" + name, OriginalURL: "http://miuno.test/files/" + name}
	for _, option := range options {
		option(&opts)
	}
	created, err := h.emojis.Add(h.ctx, opts)
	if err != nil {
		t.Fatalf("add the emoji %s: %v", name, err)
	}
	return created
}

// aRemoteEmoji makes an emoji of another instance.
func (h *emojiEndpointHarness) aRemoteEmoji(t *testing.T, name, address string) *emoji.Detailed {
	t.Helper()

	host := "remote.example"
	created, err := h.emojis.Add(h.ctx, emoji.AddOptions{
		Name:        name,
		Host:        &host,
		PublicURL:   address,
		OriginalURL: address,
	})
	if err != nil {
		t.Fatalf("add the remote emoji %s: %v", name, err)
	}
	return created
}

// picture returns a small PNG picture.
func picture(t *testing.T) []byte {
	t.Helper()

	value := image.NewRGBA(image.Rect(0, 0, 2, 2))
	value.Set(0, 0, color.RGBA{R: 255, A: 255})
	value.Set(1, 0, color.RGBA{G: 255, A: 255})
	value.Set(0, 1, color.RGBA{B: 255, A: 255})
	value.Set(1, 1, color.RGBA{R: 255, G: 255, A: 255})

	var out bytes.Buffer
	if err := png.Encode(&out, value); err != nil {
		t.Fatalf("make the picture: %v", err)
	}
	return out.Bytes()
}

// aFileOfTheDrive writes a file as the instance itself.
func (h *emojiEndpointHarness) aFileOfTheDrive(t *testing.T, name string, content []byte) *sqlc.DriveFile {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write the file %s: %v", name, err)
	}
	file, err := h.files.CreateSystem(h.ctx, drive.SystemCreateOptions{Path: path, Name: name})
	if err != nil {
		t.Fatalf("add the file %s to the drive: %v", name, err)
	}
	return file
}

// apiCode returns the code of an API error.
func apiCode(err error) string {
	var apiErr *apierr.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code
	}
	return ""
}

// TestTheRoleRestrictionNeedsThePermissionOfTheRoles checks that an
// application that may change the emojis but may not read the roles may not
// change the restriction, and that a native token and an unchanged list pass.
func TestTheRoleRestrictionNeedsThePermissionOfTheRoles(t *testing.T) {
	h := newEmojiEndpointHarness(t)
	target := h.aLocalEmoji(t, "restricted", func(opts *emoji.AddOptions) {
		opts.RoleIDs = []string{"role-one"}
	})

	application := h.request(api.Params{
		"id": target.ID,
		"roleIdsThatCanBeUsedThisEmojiAsReaction": []any{"role-two"},
	}, true, "write:admin:emoji")

	if _, err := adminEmojiUpdate(h.ctx, application); apiCode(err) != "PERMISSION_DENIED" {
		t.Fatalf("the application changed the restriction with %v, want PERMISSION_DENIED", err)
	}
	after, err := h.emojis.FindLocalByID(h.ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if len(after.RoleIDs) != 1 || after.RoleIDs[0] != "role-one" {
		t.Fatalf("the refused change wrote the roles %v", after.RoleIDs)
	}

	unchanged := h.request(api.Params{
		"id": target.ID,
		"roleIdsThatCanBeUsedThisEmojiAsReaction": []any{"role-one"},
	}, true, "write:admin:emoji")
	if _, err := adminEmojiUpdate(h.ctx, unchanged); err != nil {
		t.Fatalf("the unchanged restriction was refused: %v", err)
	}

	absent := h.request(api.Params{"id": target.ID, "category": "named"}, true, "write:admin:emoji")
	if _, err := adminEmojiUpdate(h.ctx, absent); err != nil {
		t.Fatalf("a change without the restriction was refused: %v", err)
	}
	after, err = h.emojis.FindLocalByID(h.ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if len(after.RoleIDs) != 1 || after.RoleIDs[0] != "role-one" {
		t.Fatalf("a change without the restriction wrote the roles %v", after.RoleIDs)
	}

	native := h.request(api.Params{
		"id": target.ID,
		"roleIdsThatCanBeUsedThisEmojiAsReaction": []any{"role-two"},
	}, false)
	if _, err := adminEmojiUpdate(h.ctx, native); err != nil {
		t.Fatalf("the native token was refused: %v", err)
	}
	after, err = h.emojis.FindLocalByID(h.ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if len(after.RoleIDs) != 1 || after.RoleIDs[0] != "role-two" {
		t.Fatalf("the native token wrote the roles %v, want role-two", after.RoleIDs)
	}
}

// TestAddRefusesARoleRestrictionWithoutThePermissionOfTheRoles checks that an
// application that may not read the roles cannot make a restriction.
func TestAddRefusesARoleRestrictionWithoutThePermissionOfTheRoles(t *testing.T) {
	h := newEmojiEndpointHarness(t)
	file := h.aFileOfTheDrive(t, "emoji.png", picture(t))

	request := h.request(api.Params{
		"name":   "restricted",
		"fileId": file.ID,
		"roleIdsThatCanBeUsedThisEmojiAsReaction": []any{"role-one"},
	}, true, "write:admin:emoji")

	if _, err := adminEmojiAdd(h.ctx, request); apiCode(err) != "PERMISSION_DENIED" {
		t.Fatalf("the application made a restriction with %v, want PERMISSION_DENIED", err)
	}
	if found, err := h.emojis.FindDetailedByName(h.ctx, "restricted"); err != nil || found != nil {
		t.Fatalf("the refused add wrote the emoji: %v, %v", found, err)
	}

	allowed := h.request(api.Params{
		"name":   "restricted",
		"fileId": file.ID,
		"roleIdsThatCanBeUsedThisEmojiAsReaction": []any{},
	}, true, "write:admin:emoji")
	if _, err := adminEmojiAdd(h.ctx, allowed); err != nil {
		t.Fatalf("an add without a restriction was refused: %v", err)
	}
	if found, err := h.emojis.FindDetailedByName(h.ctx, "restricted"); err != nil || found == nil {
		t.Fatalf("the allowed add did not write the emoji: %v, %v", found, err)
	}
}

// TestTheV2ListRefusesAnUnknownSortKeyAndReadsTheLocalEmojis checks the
// endpoint of the v2 list: an unknown key is refused, an empty text keeps the
// emojis, and the local type leaves the remote ones out.
func TestTheV2ListRefusesAnUnknownSortKeyAndReadsTheLocalEmojis(t *testing.T) {
	h := newEmojiEndpointHarness(t)
	h.aLocalEmoji(t, "alpha")
	h.aRemoteEmoji(t, "beta", "http://remote.example/emoji/beta")

	request := h.request(api.Params{"sortKeys": []any{"+bogus"}}, false)
	if _, err := adminEmojiListV2(h.ctx, request); apiCode(err) != "INVALID_PARAM" {
		t.Fatalf("the unknown key failed with %v, want INVALID_PARAM", err)
	}

	request = h.request(api.Params{"sortKeys": []any{"-name"}}, false)
	answer, err := adminEmojiListV2(h.ctx, request)
	if err != nil {
		t.Fatalf("read the list: %v", err)
	}
	page := answer.(map[string]any)
	if page["allCount"] != 2 {
		t.Fatalf("the list holds %v emojis, want 2", page["allCount"])
	}

	empty := ""
	request = h.request(api.Params{
		"query": map[string]any{"name": empty, "hostType": "local"},
	}, false)
	answer, err = adminEmojiListV2(h.ctx, request)
	if err != nil {
		t.Fatalf("read the local list: %v", err)
	}
	page = answer.(map[string]any)
	if page["allCount"] != 1 {
		t.Fatalf("the local list holds %v emojis, want 1", page["allCount"])
	}
	emojis := page["emojis"].([]any)
	if len(emojis) != 1 {
		t.Fatalf("the local list holds %d emojis", len(emojis))
	}
	if host, ok := emojis[0].(map[string]any)["host"].(*string); ok && host != nil {
		t.Fatalf("the local list holds the emoji of %q", *host)
	}
}

// TestDeleteLeavesTheEmojiOfAnotherInstance checks that the delete endpoint
// refuses the emoji of another instance and that no row of it changes.
func TestDeleteLeavesTheEmojiOfAnotherInstance(t *testing.T) {
	h := newEmojiEndpointHarness(t)
	remote := h.aRemoteEmoji(t, "remote", "http://remote.example/emoji/remote")

	request := h.request(api.Params{"id": remote.ID}, false)
	if _, err := adminEmojiDelete(h.ctx, request); err == nil {
		t.Fatalf("the delete of the remote emoji succeeded")
	}

	after, err := h.emojis.FindByID(h.ctx, remote.ID)
	if err != nil {
		t.Fatalf("read the remote emoji: %v", err)
	}
	if after == nil {
		t.Fatalf("the delete of the remote emoji removed the row")
	}
}

// TestCopyBringsTheImageOfTheRemoteEmojiIntoTheDrive checks that a copy
// downloads the image, stores it in the drive of the instance, and points the
// new emoji at that copy rather than at the other instance.
func TestCopyBringsTheImageOfTheRemoteEmojiIntoTheDrive(t *testing.T) {
	h := newEmojiEndpointHarness(t)

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		hits.Add(1)
		writer.Header().Set("Content-Type", "image/png")
		writer.Write(picture(t))
	}))
	defer server.Close()

	remote := h.aRemoteEmoji(t, "copied", server.URL+"/copied.png")

	request := h.request(api.Params{"emojiId": remote.ID}, false)
	answer, err := adminEmojiCopy(h.ctx, request)
	if err != nil {
		t.Fatalf("copy the emoji: %v", err)
	}
	packed := answer.(map[string]any)
	if hits.Load() != 1 {
		t.Fatalf("the copy read the image %d times, want once", hits.Load())
	}

	address, _ := packed["url"].(string)
	if !strings.HasPrefix(address, h.cfg.URL+"/files/") {
		t.Fatalf("the copy points at %q, want a file of the drive", address)
	}

	copied, err := h.emojis.FindDetailedByName(h.ctx, "copied")
	if err != nil {
		t.Fatalf("read the copy: %v", err)
	}
	if copied == nil || copied.Host != nil || copied.PublicURL != address {
		t.Fatalf("the copy is %+v, want a local emoji at %s", copied, address)
	}

	var fileCount int
	if err := h.pool.QueryRow(h.ctx, `SELECT count(*) FROM drive_file WHERE "userId" IS NULL`).Scan(&fileCount); err != nil {
		t.Fatalf("count the files: %v", err)
	}
	if fileCount != 1 {
		t.Fatalf("the drive holds %d files of the instance, want the copy", fileCount)
	}

	key := strings.TrimPrefix(address, h.cfg.URL+"/files/")
	file, err := h.files.FindFileByAccessKey(h.ctx, key)
	if err != nil {
		t.Fatalf("read the file of the copy: %v", err)
	}
	if file == nil || file.AccessKey == nil {
		t.Fatalf("the copy has no file of the drive")
	}
	path, err := h.files.Storage().Path(*file.AccessKey)
	if err != nil {
		t.Fatalf("read the path of the file: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the content of the file is not in the storage: %v", err)
	}

	kept, err := h.emojis.FindByID(h.ctx, remote.ID)
	if err != nil {
		t.Fatalf("read the remote emoji: %v", err)
	}
	if kept == nil {
		t.Fatalf("the copy removed the remote emoji")
	}

	if _, err := adminEmojiCopy(h.ctx, request); apiCode(err) != "DUPLICATE_NAME" {
		t.Fatalf("the second copy failed with %v, want DUPLICATE_NAME", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("the refused copy read the image again")
	}
}

// TestCopyThrowsTheFileOfAFailedCopyAway checks that a file that is not an
// image is refused and that the copy leaves no file of the drive behind.
func TestCopyThrowsTheFileOfAFailedCopyAway(t *testing.T) {
	h := newEmojiEndpointHarness(t)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/plain")
		writer.Write([]byte("not an image"))
	}))
	defer server.Close()

	remote := h.aRemoteEmoji(t, "not-an-image", server.URL+"/not-an-image.txt")

	if _, err := adminEmojiCopy(h.ctx, h.request(api.Params{"emojiId": remote.ID}, false)); apiCode(err) != "UNSUPPORTED_FILE_TYPE" {
		t.Fatalf("the copy of a text file failed with %v, want UNSUPPORTED_FILE_TYPE", err)
	}

	var fileCount int
	if err := h.pool.QueryRow(h.ctx, `SELECT count(*) FROM drive_file`).Scan(&fileCount); err != nil {
		t.Fatalf("count the files: %v", err)
	}
	if fileCount != 0 {
		t.Fatalf("the failed copy left %d files in the drive", fileCount)
	}
	if found, err := h.emojis.FindDetailedByName(h.ctx, "not-an-image"); err != nil || found != nil {
		t.Fatalf("the failed copy wrote the emoji: %v, %v", found, err)
	}
}

// TestAModerationLogFailureDoesNotUndoACommittedEmojiWrite checks the promise
// the endpoints make to their callers: the write is committed before the
// moderator log is written, so a broken log must not turn a successful write
// into an error that a client would retry.
func TestAModerationLogFailureDoesNotUndoACommittedEmojiWrite(t *testing.T) {
	h := newEmojiEndpointHarness(t)

	if _, err := h.pool.Exec(h.ctx, `
		CREATE FUNCTION fail_moderation_log() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'the moderator log is unavailable';
		END
		$$`); err != nil {
		t.Fatalf("create the failing function: %v", err)
	}
	if _, err := h.pool.Exec(h.ctx, `
		CREATE TRIGGER fail_moderation_log BEFORE INSERT ON moderation_log
		FOR EACH ROW EXECUTE FUNCTION fail_moderation_log()`); err != nil {
		t.Fatalf("create the failing trigger: %v", err)
	}
	t.Cleanup(func() {
		_, _ = h.pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS fail_moderation_log ON moderation_log`)
		_, _ = h.pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS fail_moderation_log()`)
	})

	updated := h.aLocalEmoji(t, "audited-update")
	if _, err := adminEmojiUpdate(h.ctx, h.request(api.Params{
		"id":       updated.ID,
		"category": "after-the-failure",
	}, false)); err != nil {
		t.Fatalf("the update reported a log failure as a request failure: %v", err)
	}
	afterUpdate, err := h.emojis.FindLocalByID(h.ctx, updated.ID)
	if err != nil {
		t.Fatalf("read the updated emoji: %v", err)
	}
	if afterUpdate.Category == nil || *afterUpdate.Category != "after-the-failure" {
		t.Fatalf("the update was rolled back by the log failure: %v", afterUpdate.Category)
	}

	deleted := h.aLocalEmoji(t, "audited-delete")
	if _, err := adminEmojiDelete(h.ctx, h.request(api.Params{"id": deleted.ID}, false)); err != nil {
		t.Fatalf("the delete reported a log failure as a request failure: %v", err)
	}
	if found, err := h.emojis.FindByID(h.ctx, deleted.ID); err != nil || found != nil {
		t.Fatalf("the delete was rolled back by the log failure: %v, %v", found, err)
	}

	bulkOne := h.aLocalEmoji(t, "audited-bulk-one")
	bulkTwo := h.aLocalEmoji(t, "audited-bulk-two")
	if _, err := adminEmojiDeleteBulk(h.ctx, h.request(api.Params{
		"ids": []any{bulkOne.ID, bulkTwo.ID},
	}, false)); err != nil {
		t.Fatalf("the bulk delete reported a log failure as a request failure: %v", err)
	}
	for _, target := range []*emoji.Detailed{bulkOne, bulkTwo} {
		if found, err := h.emojis.FindByID(h.ctx, target.ID); err != nil || found != nil {
			t.Fatalf("the bulk delete was rolled back by the log failure: %v, %v", found, err)
		}
	}
}

// TestAnUpdateOfAStaleReadIsRefused checks that a caller that names the moment
// it read the emoji is refused when somebody else changed the emoji in the
// meantime, that the refused write lands nothing, and that the answer names the
// conflict.
func TestAnUpdateOfAStaleReadIsRefused(t *testing.T) {
	h := newEmojiEndpointHarness(t)
	target := h.aLocalEmoji(t, "contended")

	read := float64(target.UpdatedAt.UnixMilli())

	// Another administrator writes the emoji after the caller read it.
	if _, err := h.emojis.Update(h.ctx, target.ID, map[string]any{"category": "other"}); err != nil {
		t.Fatalf("write the emoji from another administrator: %v", err)
	}

	stale := h.request(api.Params{
		"id":                target.ID,
		"expectedUpdatedAt": read,
		"name":              "renamed",
	}, false)

	_, err := adminEmojiUpdate(h.ctx, stale)
	if apiCode(err) != "VERSION_CONFLICT" {
		t.Fatalf("the stale update answered %v, want VERSION_CONFLICT", err)
	}

	after, err := h.emojis.FindLocalByID(h.ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if after.Name != "contended" {
		t.Fatalf("the refused update changed the name to %q", after.Name)
	}
	if after.Category == nil || *after.Category != "other" {
		t.Fatalf("the refused update changed the category to %v", after.Category)
	}
}

// TestAnUpdateOfAMomentThatIsStillTheOneOfTheEmojiWrites checks that the check
// of the version lets a write of the caller that read the emoji last.
func TestAnUpdateOfAMomentThatIsStillTheOneOfTheEmojiWrites(t *testing.T) {
	h := newEmojiEndpointHarness(t)
	target := h.aLocalEmoji(t, "fresh")

	current := h.request(api.Params{
		"id":                target.ID,
		"expectedUpdatedAt": float64(target.UpdatedAt.UnixMilli()),
		"category":          "named",
	}, false)

	if _, err := adminEmojiUpdate(h.ctx, current); err != nil {
		t.Fatalf("the update of the moment of the read was refused: %v", err)
	}

	after, err := h.emojis.FindLocalByID(h.ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if after.Category == nil || *after.Category != "named" {
		t.Fatalf("the category is %v, want named", after.Category)
	}
}

// TestAnUpdateWithoutAMomentWritesTheWayUpstreamDoes checks that a caller that
// names no moment writes without a check, as the upstream backend does.
func TestAnUpdateWithoutAMomentWritesWithoutACheck(t *testing.T) {
	h := newEmojiEndpointHarness(t)
	target := h.aLocalEmoji(t, "plain")

	if _, err := h.emojis.Update(h.ctx, target.ID, map[string]any{"category": "other"}); err != nil {
		t.Fatalf("write the emoji from another administrator: %v", err)
	}

	unchecked := h.request(api.Params{
		"id":   target.ID,
		"name": "renamed",
	}, false)
	if _, err := adminEmojiUpdate(h.ctx, unchecked); err != nil {
		t.Fatalf("the update without a moment was refused: %v", err)
	}

	after, err := h.emojis.FindLocalByID(h.ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if after.Name != "renamed" {
		t.Fatalf("the name is %q, want renamed", after.Name)
	}
}

// TestAnUpdateOfAMomentThatIsNoNumberIsRefused checks that a moment that is no
// number is a client error rather than a silent write without a check.
func TestAnUpdateOfAMomentThatIsNoNumberIsRefused(t *testing.T) {
	h := newEmojiEndpointHarness(t)
	target := h.aLocalEmoji(t, "typed")

	request := h.request(api.Params{
		"id":                target.ID,
		"expectedUpdatedAt": "yesterday",
		"category":          "named",
	}, false)

	if _, err := adminEmojiUpdate(h.ctx, request); apiCode(err) != "INVALID_PARAM" {
		t.Fatalf("the update of a moment that is no number answered %v, want INVALID_PARAM", err)
	}
}
