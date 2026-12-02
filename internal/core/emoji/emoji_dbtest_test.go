//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package emoji_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	dbsettings "github.com/PaloMiku/miuno/internal/dbtest/settings"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// emojiTestConfig describes the instance of a test: a drive of its own and an
// address, so that the files of the drive have an address.
func emojiTestConfig(t *testing.T, ctx context.Context, pool *db.Pool) *config.Config {
	t.Helper()
	dbsettings.DriveStorage(t, ctx, pool, t.TempDir())
	return &config.Config{URL: "http://miuno.test"}
}

// newEmojiService returns the services of the test.
func newEmojiService(t *testing.T) (context.Context, *db.Pool, *sqlc.Queries, *emoji.Service, *drive.Service) {
	t.Helper()

	ctx := context.Background()
	pool := dbtest.Pool(t)
	queries := sqlc.New(pool)
	cfg := emojiTestConfig(t, ctx, pool)

	return ctx, pool, queries, emoji.NewService(pool, queries), drive.NewService(pool, queries, cfg, nil)
}

// pngFile returns a small PNG picture.
func pngFile(t *testing.T) []byte {
	t.Helper()

	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	picture.Set(0, 0, color.RGBA{R: 255, A: 255})
	picture.Set(1, 0, color.RGBA{G: 255, A: 255})
	picture.Set(0, 1, color.RGBA{B: 255, A: 255})
	picture.Set(1, 1, color.RGBA{R: 255, B: 255, A: 255})

	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		t.Fatalf("make the picture: %v", err)
	}
	return out.Bytes()
}

// addSystemFile writes a file to the drive of the instance.
func addSystemFile(t *testing.T, ctx context.Context, files *drive.Service, name string, content []byte) *sqlc.DriveFile {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write the file %s: %v", name, err)
	}
	file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{Path: path, Name: name})
	if err != nil {
		t.Fatalf("add the file %s to the drive: %v", name, err)
	}
	return file
}

// emojiRecord describes an emoji of the meta of an archive.
type emojiRecord struct {
	FileName   string `json:"fileName"`
	Downloaded bool   `json:"downloaded"`
	Emoji      struct {
		Name        string   `json:"name"`
		Category    *string  `json:"category"`
		Aliases     []string `json:"aliases"`
		License     *string  `json:"license"`
		IsSensitive bool     `json:"isSensitive"`
		LocalOnly   bool     `json:"localOnly"`
	} `json:"emoji"`
}

// anArchive makes an archive of custom emojis.
func anArchive(t *testing.T, files map[string][]byte, records []emojiRecord) []byte {
	t.Helper()

	var out bytes.Buffer
	writer := zip.NewWriter(&out)

	meta, err := json.Marshal(map[string]any{"emojis": records})
	if err != nil {
		t.Fatalf("write the meta: %v", err)
	}
	if err := writeZipEntry(writer, "meta.json", meta); err != nil {
		t.Fatalf("write the meta: %v", err)
	}

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := writeZipEntry(writer, name, files[name]); err != nil {
			t.Fatalf("write the file %s: %v", name, err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close the archive: %v", err)
	}
	return out.Bytes()
}

// writeZipEntry writes one entry of an archive.
func writeZipEntry(writer *zip.Writer, name string, content []byte) error {
	entry, err := writer.Create(name)
	if err != nil {
		return err
	}
	_, err = entry.Write(content)
	return err
}

// oneRecord makes a record of the meta that names an image.
func oneRecord(name, fileName string) emojiRecord {
	record := emojiRecord{FileName: fileName, Downloaded: true}
	record.Emoji.Name = name
	record.Emoji.Aliases = []string{}
	return record
}

// aLocalEmoji makes an emoji of this instance.
func aLocalEmoji(t *testing.T, ctx context.Context, service *emoji.Service, name string, options ...func(*emoji.AddOptions)) *emoji.Detailed {
	t.Helper()

	opts := emoji.AddOptions{Name: name, PublicURL: "http://miuno.test/files/" + name, OriginalURL: "http://miuno.test/files/" + name}
	for _, option := range options {
		option(&opts)
	}
	created, err := service.Add(ctx, opts)
	if err != nil {
		t.Fatalf("add the emoji %s: %v", name, err)
	}
	return created
}

// aRemoteEmoji makes an emoji of another instance.
func aRemoteEmoji(t *testing.T, ctx context.Context, service *emoji.Service, name, host string, options ...func(*emoji.AddOptions)) *emoji.Detailed {
	t.Helper()

	hostValue := host
	opts := emoji.AddOptions{
		Name:        name,
		Host:        &hostValue,
		PublicURL:   "http://" + host + "/emoji/" + name,
		OriginalURL: "http://" + host + "/emoji/" + name,
	}
	for _, option := range options {
		option(&opts)
	}
	created, err := service.Add(ctx, opts)
	if err != nil {
		t.Fatalf("add the remote emoji %s@%s: %v", name, host, err)
	}
	return created
}

// TestLocalAndRemoteEmojisStayApart checks that the administration changes
// the emojis of this instance only, and that the name of another instance
// does not hide or free the name of this one.
func TestLocalAndRemoteEmojisStayApart(t *testing.T) {
	ctx, pool, _, service, _ := newEmojiService(t)

	local := aLocalEmoji(t, ctx, service, "shared")
	remote := aRemoteEmoji(t, ctx, service, "shared", "remote.example")

	found, err := service.FindDetailedByName(ctx, "shared")
	if err != nil {
		t.Fatalf("find the emoji by name: %v", err)
	}
	if found == nil || found.ID != local.ID {
		t.Fatalf("the name found the emoji %v, want the local one %s", found, local.ID)
	}

	duplicate, err := service.CheckDuplicate(ctx, "shared")
	if err != nil || !duplicate {
		t.Fatalf("the local name is not a duplicate: %v, %v", duplicate, err)
	}

	if err := service.Delete(ctx, remote.ID); !errors.Is(err, emoji.ErrNoSuchEmoji) {
		t.Fatalf("deleting the remote emoji failed with %v, want ErrNoSuchEmoji", err)
	}
	if _, err := service.Update(ctx, remote.ID, map[string]any{"category": "changed"}); !errors.Is(err, emoji.ErrNoSuchEmoji) {
		t.Fatalf("changing the remote emoji failed with %v, want ErrNoSuchEmoji", err)
	}

	for _, change := range []error{
		service.SetCategoryBulk(ctx, []string{remote.ID}, ptr("changed")),
		service.SetLicenseBulk(ctx, []string{remote.ID}, ptr("changed")),
		service.SetAliasesBulk(ctx, []string{remote.ID}, []string{"changed"}),
		service.DeleteBulk(ctx, []string{remote.ID}),
	} {
		if change != nil {
			t.Fatalf("a bulk change of the remote emoji failed: %v", change)
		}
	}

	after, err := service.FindByID(ctx, remote.ID)
	if err != nil {
		t.Fatalf("read the remote emoji: %v", err)
	}
	if after == nil {
		t.Fatalf("the remote emoji is gone")
	}
	if after.Category != nil || after.License != nil || len(after.Aliases) != 0 {
		t.Fatalf("the remote emoji changed: %+v", after)
	}

	if err := service.Delete(ctx, local.ID); err != nil {
		t.Fatalf("delete the local emoji: %v", err)
	}
	duplicate, err = service.CheckDuplicate(ctx, "shared")
	if err != nil || duplicate {
		t.Fatalf("the name is held by the remote emoji only: %v, %v", duplicate, err)
	}

	ids, err := service.FindByIDs(ctx, []string{remote.ID})
	if err != nil {
		t.Fatalf("read the emojis by identifier: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("the remote emoji is read as a local one: %+v", ids)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM emoji WHERE name = 'shared'`).Scan(&count); err != nil {
		t.Fatalf("count the emojis: %v", err)
	}
	if count != 1 {
		t.Fatalf("the name has %d rows, want the one of the remote emoji", count)
	}
}

// TestLocalNamesAreUnique checks that two local emojis cannot hold one name,
// that the check holds under concurrent writes, and that the emojis of other
// instances may hold the name as well.
func TestLocalNamesAreUnique(t *testing.T) {
	ctx, pool, _, service, _ := newEmojiService(t)

	aLocalEmoji(t, ctx, service, "taken")
	if _, err := service.Add(ctx, emoji.AddOptions{Name: "taken"}); !errors.Is(err, emoji.ErrDuplicateName) {
		t.Fatalf("the duplicate name failed with %v, want ErrDuplicateName", err)
	}

	aRemoteEmoji(t, ctx, service, "taken", "one.example")
	aRemoteEmoji(t, ctx, service, "taken", "two.example")

	const writers = 8
	var (
		wait      sync.WaitGroup
		results   = make(chan error, writers)
		start     = make(chan struct{})
		winners   int
		duplicate int
	)
	for i := 0; i < writers; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, err := service.Add(ctx, emoji.AddOptions{Name: "race"})
			results <- err
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	for err := range results {
		switch {
		case err == nil:
			winners++
		case errors.Is(err, emoji.ErrDuplicateName):
			duplicate++
		default:
			t.Fatalf("a concurrent write failed with %v", err)
		}
	}
	if winners != 1 || duplicate != writers-1 {
		t.Fatalf("the concurrent writes held %d winners and %d duplicates, want 1 and %d",
			winners, duplicate, writers-1)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM emoji WHERE name = 'race' AND host IS NULL`).Scan(&count); err != nil {
		t.Fatalf("count the emojis: %v", err)
	}
	if count != 1 {
		t.Fatalf("the name of the race has %d local rows, want 1", count)
	}
}

// TestUpdateKeepsThePropertiesTheCallerDoesNotName checks that an absent
// property keeps its value, that an empty list clears it, and that a name of
// another emoji is refused without changing the row.
func TestUpdateKeepsThePropertiesTheCallerDoesNotName(t *testing.T) {
	ctx, _, _, service, _ := newEmojiService(t)

	target := aLocalEmoji(t, ctx, service, "first", func(opts *emoji.AddOptions) {
		opts.Aliases = []string{"one"}
		opts.RoleIDs = []string{"role-one", "role-two"}
	})
	aLocalEmoji(t, ctx, service, "second")

	updated, err := service.Update(ctx, target.ID, map[string]any{"category": "changed"})
	if err != nil {
		t.Fatalf("change the category: %v", err)
	}
	if len(updated.RoleIDs) != 2 || len(updated.Aliases) != 1 {
		t.Fatalf("the change cleared a property the caller did not name: %+v", updated)
	}
	if updated.Category == nil || *updated.Category != "changed" {
		t.Fatalf("the category is %v, want changed", updated.Category)
	}

	updated, err = service.Update(ctx, target.ID, map[string]any{
		"roleIdsThatCanBeUsedThisEmojiAsReaction": []string{},
		"aliases": []string{},
	})
	if err != nil {
		t.Fatalf("clear the lists: %v", err)
	}
	if len(updated.RoleIDs) != 0 || len(updated.Aliases) != 0 {
		t.Fatalf("the lists are %v and %v, want empty", updated.RoleIDs, updated.Aliases)
	}

	if _, err := service.Update(ctx, target.ID, map[string]any{"name": "second"}); !errors.Is(err, emoji.ErrDuplicateName) {
		t.Fatalf("renaming to a taken name failed with %v, want ErrDuplicateName", err)
	}
	after, err := service.FindLocalByID(ctx, target.ID)
	if err != nil {
		t.Fatalf("read the emoji: %v", err)
	}
	if after.Name != "first" {
		t.Fatalf("the refused rename changed the name to %q", after.Name)
	}
}

// TestFetchAppliesTheFiltersOfTheList checks the filters of the v2 list: the
// host types, the text filters, the roles of the emojis and the keys of the
// order.
func TestFetchAppliesTheFiltersOfTheList(t *testing.T) {
	ctx, _, _, service, _ := newEmojiService(t)

	alpha := aLocalEmoji(t, ctx, service, "alpha", func(opts *emoji.AddOptions) {
		opts.Category = ptr("b")
		opts.RoleIDs = []string{"role-one"}
	})
	beta := aLocalEmoji(t, ctx, service, "beta", func(opts *emoji.AddOptions) {
		opts.Category = ptr("a")
		opts.RoleIDs = []string{"role-two"}
	})
	gamma := aRemoteEmoji(t, ctx, service, "gamma", "remote.example", func(opts *emoji.AddOptions) {
		opts.RoleIDs = []string{"role-one"}
	})

	all, err := service.Fetch(ctx, emoji.FetchOptions{Limit: 10})
	if err != nil {
		t.Fatalf("read the list: %v", err)
	}
	if all.AllCount != 3 || all.Count != 3 || all.AllPages != 1 || len(all.Emojis) != 3 {
		t.Fatalf("the list is %+v, want the three emojis", all)
	}

	empty := ""
	local, err := service.Fetch(ctx, emoji.FetchOptions{
		Limit: 10,
		Query: &emoji.FetchQuery{Name: &empty, HostType: "local"},
	})
	if err != nil {
		t.Fatalf("read the local list: %v", err)
	}
	if local.AllCount != 2 || len(local.Emojis) != 2 {
		t.Fatalf("the local list is %+v, want the two local emojis", local)
	}
	for _, found := range local.Emojis {
		if found.Host != nil {
			t.Fatalf("the local list holds the remote emoji %+v", found)
		}
	}

	remote, err := service.Fetch(ctx, emoji.FetchOptions{
		Limit: 10,
		Query: &emoji.FetchQuery{Name: &empty, HostType: "remote"},
	})
	if err != nil {
		t.Fatalf("read the remote list: %v", err)
	}
	if remote.AllCount != 1 || len(remote.Emojis) != 1 || remote.Emojis[0].ID != gamma.ID {
		t.Fatalf("the remote list is %+v, want the remote emoji", remote)
	}

	roles, err := service.Fetch(ctx, emoji.FetchOptions{
		Limit: 10,
		Query: &emoji.FetchQuery{HostType: "all", RoleIDs: []string{"role-one"}},
	})
	if err != nil {
		t.Fatalf("read the list of a role: %v", err)
	}
	if roles.AllCount != 2 || len(roles.Emojis) != 2 {
		t.Fatalf("the list of the role is %+v, want the local alpha and the remote gamma", roles)
	}
	for _, found := range roles.Emojis {
		if found.ID != alpha.ID && found.ID != gamma.ID {
			t.Fatalf("the list of the role holds the emoji %+v", found)
		}
	}

	query := "alp"
	named, err := service.Fetch(ctx, emoji.FetchOptions{Limit: 10, Query: &emoji.FetchQuery{Name: &query}})
	if err != nil {
		t.Fatalf("read the named list: %v", err)
	}
	if named.AllCount != 1 || named.Emojis[0].ID != alpha.ID {
		t.Fatalf("the named list is %+v, want alpha", named)
	}

	ascending, err := service.Fetch(ctx, emoji.FetchOptions{Limit: 10, SortKeys: []string{"+name"}})
	if err != nil {
		t.Fatalf("read the list by name: %v", err)
	}
	if len(ascending.Emojis) != 3 ||
		ascending.Emojis[0].ID != alpha.ID ||
		ascending.Emojis[1].ID != beta.ID ||
		ascending.Emojis[2].ID != gamma.ID {
		t.Fatalf("the list by name is %+v, want alpha, beta, gamma", ascending)
	}

	descending, err := service.Fetch(ctx, emoji.FetchOptions{Limit: 10, SortKeys: []string{"-name"}})
	if err != nil {
		t.Fatalf("read the list by the descending name: %v", err)
	}
	if descending.Emojis[0].ID != gamma.ID {
		t.Fatalf("the list by the descending name starts with %+v, want gamma", descending.Emojis[0])
	}

	page, err := service.Fetch(ctx, emoji.FetchOptions{Limit: 1, Page: 2, SortKeys: []string{"+name"}})
	if err != nil {
		t.Fatalf("read the page: %v", err)
	}
	if page.AllCount != 3 || page.AllPages != 3 || page.Count != 1 || len(page.Emojis) != 1 || page.Emojis[0].ID != beta.ID {
		t.Fatalf("the second page is %+v, want beta", page)
	}
}

// TestFetchKeepsTheOrderOfTiedSortKeysAcrossPages checks that a sort key
// that repeats does not reorder or repeat rows between pages. The emojis
// share a category, so only the id tiebreak can make the pages agree with the
// whole list.
func TestFetchKeepsTheOrderOfTiedSortKeysAcrossPages(t *testing.T) {
	ctx, _, _, service, _ := newEmojiService(t)

	for _, name := range []string{"tie-d", "tie-a", "tie-f", "tie-b", "tie-e", "tie-c"} {
		aLocalEmoji(t, ctx, service, name, func(opts *emoji.AddOptions) {
			opts.Category = ptr("tied")
		})
	}

	whole, err := service.Fetch(ctx, emoji.FetchOptions{Limit: 10, SortKeys: []string{"+category"}})
	if err != nil {
		t.Fatalf("read the whole list: %v", err)
	}
	if len(whole.Emojis) != 6 {
		t.Fatalf("the whole list is %+v, want the six emojis", whole)
	}

	var paged []string
	for page := 1; page <= 3; page++ {
		result, err := service.Fetch(ctx, emoji.FetchOptions{Limit: 2, Page: page, SortKeys: []string{"+category"}})
		if err != nil {
			t.Fatalf("read the page %d: %v", page, err)
		}
		if len(result.Emojis) != 2 {
			t.Fatalf("the page %d is %+v, want two emojis", page, result)
		}
		for _, found := range result.Emojis {
			paged = append(paged, found.ID)
		}
	}

	seen := make(map[string]bool, len(paged))
	for index, id := range paged {
		if seen[id] {
			t.Fatalf("the emoji %s appears on more than one page: %v", id, paged)
		}
		seen[id] = true
		if id != whole.Emojis[index].ID {
			t.Fatalf("the paged list is %v, want the order of the whole list %v", paged, whole.Emojis)
		}
	}
}

// TestImportReplacesTheLocalEmojiAndKeepsTheImages checks that an import
// replaces the local emoji of the name, keeps its image, and leaves the emoji
// of another instance with the name alone.
func TestImportReplacesTheLocalEmojiAndKeepsTheImages(t *testing.T) {
	ctx, pool, _, service, files := newEmojiService(t)

	old := addSystemFile(t, ctx, files, "old.png", pngFile(t))
	oldEmoji := aLocalEmoji(t, ctx, service, "imported", func(opts *emoji.AddOptions) {
		opts.PublicURL = old.URL
		opts.OriginalURL = old.URL
	})
	remote := aRemoteEmoji(t, ctx, service, "imported", "remote.example")

	totalFiles := func() int {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM drive_file`).Scan(&count); err != nil {
			t.Fatalf("count the files: %v", err)
		}
		return count
	}
	if got := totalFiles(); got != 1 {
		t.Fatalf("the drive holds %d files, want the one of the old emoji", got)
	}

	archive := anArchive(t, map[string][]byte{"new.png": pngFile(t)}, []emojiRecord{oneRecord("imported", "new.png")})
	result, err := service.Import(ctx, emoji.ImportOptions{Content: archive, Files: files})
	if err != nil {
		t.Fatalf("import the emojis: %v", err)
	}
	if result.Imported != 1 || result.Replaced != 1 || result.Failed != 0 || result.Skipped != 0 {
		t.Fatalf("the import is %+v, want one replacement", result)
	}

	after, err := service.FindLocalByID(ctx, oldEmoji.ID)
	if err != nil {
		t.Fatalf("read the old emoji: %v", err)
	}
	if after != nil {
		t.Fatalf("the old emoji stayed: %+v", after)
	}

	imported, err := service.FindDetailedByName(ctx, "imported")
	if err != nil {
		t.Fatalf("read the imported emoji: %v", err)
	}
	if imported == nil || imported.Host != nil || imported.PublicURL == old.URL {
		t.Fatalf("the imported emoji is %+v, want a local emoji with a file of its own", imported)
	}

	if got := totalFiles(); got != 2 {
		t.Fatalf("the drive holds %d files, want the old image and the new one", got)
	}

	kept, err := service.FindByID(ctx, remote.ID)
	if err != nil {
		t.Fatalf("read the remote emoji: %v", err)
	}
	if kept == nil {
		t.Fatalf("the remote emoji is gone")
	}
}

// TestImportRollsBackTheReplacementOfAFailedEmoji checks that a failed write
// leaves the old emoji and its image as they are and throws the new file
// away.
func TestImportRollsBackTheReplacementOfAFailedEmoji(t *testing.T) {
	ctx, pool, _, service, files := newEmojiService(t)

	old := addSystemFile(t, ctx, files, "old.png", pngFile(t))
	oldEmoji := aLocalEmoji(t, ctx, service, "boom", func(opts *emoji.AddOptions) {
		opts.PublicURL = old.URL
		opts.OriginalURL = old.URL
	})

	if _, err := pool.Exec(ctx, `
		CREATE OR REPLACE FUNCTION miuno_test_emoji_boom() RETURNS trigger AS $$
		BEGIN
			IF NEW.name = 'boom' THEN
				RAISE EXCEPTION 'the test refuses the emoji';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER miuno_test_emoji_boom
			BEFORE INSERT ON emoji
			FOR EACH ROW EXECUTE FUNCTION miuno_test_emoji_boom();
	`); err != nil {
		t.Fatalf("make the trigger: %v", err)
	}
	dropTrigger := func() {
		if _, err := pool.Exec(ctx, `DROP TRIGGER IF EXISTS miuno_test_emoji_boom ON emoji`); err != nil {
			t.Fatalf("drop the trigger: %v", err)
		}
		if _, err := pool.Exec(ctx, `DROP FUNCTION IF EXISTS miuno_test_emoji_boom()`); err != nil {
			t.Fatalf("drop the function: %v", err)
		}
	}
	defer dropTrigger()

	archive := anArchive(t, map[string][]byte{"new.png": pngFile(t)}, []emojiRecord{oneRecord("boom", "new.png")})
	result, err := service.Import(ctx, emoji.ImportOptions{Content: archive, Files: files})
	if err != nil {
		t.Fatalf("the import failed as a whole: %v", err)
	}
	if result.Imported != 0 || result.Replaced != 0 || result.Failed != 1 || len(result.Errors) != 1 {
		t.Fatalf("the import is %+v, want one failure", result)
	}

	after, err := service.FindLocalByID(ctx, oldEmoji.ID)
	if err != nil {
		t.Fatalf("read the old emoji: %v", err)
	}
	if after == nil || after.PublicURL != old.URL {
		t.Fatalf("the old emoji is %+v, want it unchanged", after)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM drive_file`).Scan(&count); err != nil {
		t.Fatalf("count the files: %v", err)
	}
	if count != 1 {
		t.Fatalf("the drive holds %d files, want the image of the old emoji only", count)
	}

	// The archive is good and the write is the only thing that failed: the
	// same archive brings the emoji in when the write is tried again.
	dropTrigger()
	result, err = service.Import(ctx, emoji.ImportOptions{Content: archive, Files: files})
	if err != nil {
		t.Fatalf("the retry failed as a whole: %v", err)
	}
	if result.Imported != 1 || result.Replaced != 1 || result.Failed != 0 {
		t.Fatalf("the retry is %+v, want one replacement", result)
	}
	after, err = service.FindLocalByID(ctx, oldEmoji.ID)
	if err != nil {
		t.Fatalf("read the old emoji after the retry: %v", err)
	}
	if after != nil {
		t.Fatalf("the retry kept the old emoji: %+v", after)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM drive_file`).Scan(&count); err != nil {
		t.Fatalf("count the files after the retry: %v", err)
	}
	if count != 2 {
		t.Fatalf("the drive holds %d files after the retry, want the old image and the new one", count)
	}
}

// TestImportKeepsTheGoodEntriesOfAPartlyBadArchive checks that an entry the
// import may not read is left out and the other entries still come in.
func TestImportKeepsTheGoodEntriesOfAPartlyBadArchive(t *testing.T) {
	ctx, _, _, service, files := newEmojiService(t)

	good := oneRecord("good", "good.png")
	badName := oneRecord("bad name!", "bad.png")
	traversal := oneRecord("evil", "../evil.png")
	missing := oneRecord("missing", "missing.png")

	archive := anArchive(t, map[string][]byte{
		"good.png":    pngFile(t),
		"bad.png":     pngFile(t),
		"../evil.png": pngFile(t),
	}, []emojiRecord{good, badName, traversal, missing})

	result, err := service.Import(ctx, emoji.ImportOptions{Content: archive, Files: files})
	if err != nil {
		t.Fatalf("import the emojis: %v", err)
	}
	if result.Imported != 1 || result.Failed != 0 || result.Skipped != 3 || len(result.Errors) != 3 {
		t.Fatalf("the import is %+v, want one import and three skips", result)
	}

	if found, err := service.FindDetailedByName(ctx, "good"); err != nil || found == nil {
		t.Fatalf("the good emoji did not come in: %v, %v", found, err)
	}
	if found, err := service.FindDetailedByName(ctx, "evil"); err != nil || found != nil {
		t.Fatalf("an entry that names a path out of the archive came in: %v, %v", found, err)
	}
	if found, err := service.FindDetailedByName(ctx, "missing"); err != nil || found != nil {
		t.Fatalf("an entry the archive does not hold came in: %v, %v", found, err)
	}
}

// TestImportRefusesAFileThatIsNoArchive checks that a broken archive fails as
// a whole before anything is written.
func TestImportRefusesAFileThatIsNoArchive(t *testing.T) {
	ctx, pool, _, service, files := newEmojiService(t)

	if _, err := service.Import(ctx, emoji.ImportOptions{Content: []byte("not a zip"), Files: files}); err == nil {
		t.Fatalf("a broken archive was accepted")
	}

	var empty bytes.Buffer
	writer := zip.NewWriter(&empty)
	if err := writer.Close(); err != nil {
		t.Fatalf("close the empty archive: %v", err)
	}
	if _, err := service.Import(ctx, emoji.ImportOptions{Content: empty.Bytes(), Files: files}); err == nil {
		t.Fatalf("an archive without a meta was accepted")
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM emoji`).Scan(&count); err != nil {
		t.Fatalf("count the emojis: %v", err)
	}
	if count != 0 {
		t.Fatalf("a broken archive wrote %d emojis", count)
	}
}

// ptr returns the address of a value.
func ptr[T any](value T) *T { return &value }
