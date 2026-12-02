//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/PaloMiku/miuno/internal/mid"
)

// TestTheFileOfAnotherInstanceLinksEvenWhenACopyWasAsked checks that the store
// never writes a row that is neither stored nor a link.
//
// The port reads no byte of a file of another instance, so a row that asks for
// a copy would answer no contents from both /files and /proxy. The store links
// the file instead, whatever the caller asked for.
func TestTheFileOfAnotherInstanceLinksEvenWhenACopyWasAsked(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store := &fileStore{pool: pool}

	row := anAccount(t, ctx, pool, "remote-cache-owner", "remote.example")
	actor := &activitypub.RemoteAccount{
		ID:       row.ID,
		Username: row.Username,
		Host:     *row.Host,
		URI:      *row.URI,
	}
	address := fmt.Sprintf("https://remote.example/images/%d", time.Now().UnixNano())

	file, err := store.UploadFromURL(ctx, actor, activitypub.RemoteFileOptions{
		URL:    address,
		URI:    address,
		IsLink: false,
	})
	if err != nil {
		t.Fatalf("write the file of the picture: %v", err)
	}
	if !file.IsLink {
		t.Fatal("the file of the picture is neither stored nor a link")
	}

	stored, err := store.FindFileByID(ctx, file.ID)
	if err != nil {
		t.Fatalf("read the file of the picture: %v", err)
	}
	if stored == nil || !stored.IsLink {
		t.Fatal("the row of the picture is neither stored nor a link")
	}
}

// TestTheFileOfAnotherInstanceAnswersTheRowTheIndexHeld checks that two
// activities that carry one picture at the same moment do not write two rows
// for the owner of the picture.
//
// The first upload wins the race. The second writer misses the row in the
// lookup, the unique index of the address and the owner refuses its row, and
// the store reads the row of the first upload again.
func TestTheFileOfAnotherInstanceAnswersTheRowTheIndexHeld(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	store := &fileStore{pool: pool}

	row := anAccount(t, ctx, pool, "remote-file-owner", "remote.example")
	userID := row.ID
	actor := &activitypub.RemoteAccount{
		ID:       row.ID,
		Username: row.Username,
		Host:     *row.Host,
		URI:      *row.URI,
	}
	address := "https://remote.example/images/one"
	first, err := store.UploadFromURL(ctx, actor, activitypub.RemoteFileOptions{
		URL:    address,
		URI:    address,
		IsLink: true,
	})
	if err != nil {
		t.Fatalf("write the first file of the picture: %v", err)
	}
	otherAddress := "https://remote.example/images/two"
	other, err := store.UploadFromURL(ctx, actor, activitypub.RemoteFileOptions{
		URL:    otherAddress,
		URI:    otherAddress,
		IsLink: true,
	})
	if err != nil {
		t.Fatalf("write the second file of the account: %v", err)
	}
	if other.ID == first.ID {
		t.Error("the second picture answered the row of the first picture")
	}

	accessKey, err := drive.NewKey()
	if err != nil {
		t.Fatalf("make the key of the second file: %v", err)
	}
	thumbnailKey, err := drive.NewKey()
	if err != nil {
		t.Fatalf("make the key of the second picture: %v", err)
	}
	webpublicKey, err := drive.NewKey()
	if err != nil {
		t.Fatalf("make the key of the second public picture: %v", err)
	}
	duplicate := &sqlc.DriveFile{
		ID:                 mid.AID(time.Now().Add(-time.Second)),
		UserID:             &userID,
		UserHost:           &actor.Host,
		Name:               "one",
		Type:               "image/png",
		URL:                address,
		AccessKey:          &accessKey,
		ThumbnailAccessKey: &thumbnailKey,
		WebpublicAccessKey: &webpublicKey,
		IsLink:             true,
		URI:                &address,
		Src:                &address,
	}
	found, err := store.insertLinkFile(ctx, duplicate)
	if err != nil {
		t.Fatalf("read the file the index held: %v", err)
	}
	if found == nil {
		t.Fatal("the second insert answered no file")
	}
	if found.ID != first.ID {
		t.Errorf("the second insert answered %s, want the first file %s", found.ID, first.ID)
	}
}
