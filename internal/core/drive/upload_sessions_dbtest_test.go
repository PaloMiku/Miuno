//go:build dbtest

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/jackc/pgx/v5"
)

func TestResumableUploadRestartsCompletesAndCleansUp(t *testing.T) {
	ctx := context.Background()
	ctx, pool, q, files, cfg, folder := aStorageInstance(t, true, 3600)
	owner := anAccount(t, ctx, pool, "resumable_owner")
	other := anAccount(t, ctx, pool, "resumable_other")

	contents := bytes.Repeat([]byte("r"), int(drive.UploadPartSizeBytes)+7)
	wantSHA := sha256.Sum256(contents)
	status, err := files.StartUploadSession(ctx, drive.StartUploadSessionOptions{
		UserID: owner.ID, Size: int64(len(contents)), Name: "resumable.txt",
		SHA256: hex.EncodeToString(wantSHA[:]),
	})
	if err != nil {
		t.Fatalf("start the resumable upload: %v", err)
	}
	partDir := filepath.Join(t.TempDir(), "parts")
	if err := os.Mkdir(partDir, 0o700); err != nil {
		t.Fatal(err)
	}
	partPaths := []string{filepath.Join(partDir, "part-0"), filepath.Join(partDir, "part-1")}
	if err := os.WriteFile(partPaths[0], contents[:drive.UploadPartSizeBytes], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPaths[1], contents[drive.UploadPartSizeBytes:], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.UploadSessionStatus(ctx, other.ID, status.ID); !errors.Is(err, drive.ErrUploadSessionNotFound) {
		t.Fatalf("another account saw the session: %v", err)
	}
	if _, err := files.AddUploadSessionPart(ctx, owner.ID, status.ID, 0, partPaths[0]); err != nil {
		t.Fatalf("save the first part: %v", err)
	}
	if _, err := files.AddUploadSessionPart(ctx, owner.ID, status.ID, 0, partPaths[0]); err != nil {
		t.Fatalf("retry the first part: %v", err)
	}

	// A new service instance sees the persisted session and its completed part.
	restarted := drive.NewService(pool, q, cfg, nil)
	progress, err := restarted.UploadSessionStatus(ctx, owner.ID, status.ID)
	if err != nil || len(progress.Parts) != 1 || progress.Parts[0].Number != 0 {
		t.Fatalf("resumed progress = %+v, %v", progress, err)
	}
	if _, err := restarted.AddUploadSessionPart(ctx, owner.ID, status.ID, 1, partPaths[1]); err != nil {
		t.Fatalf("save the last part after restart: %v", err)
	}
	file, err := restarted.CompleteUploadSession(ctx, owner.ID, status.ID)
	if err != nil {
		t.Fatalf("complete the upload: %v", err)
	}
	if file.SHA256 != hex.EncodeToString(wantSHA[:]) || int64(file.Size) != int64(len(contents)) {
		t.Fatalf("stored identity = %s/%d, want %x/%d", file.SHA256, file.Size, wantSHA, len(contents))
	}
	read, err := restarted.ReadOriginal(ctx, file, int64(len(contents)))
	if err != nil || !bytes.Equal(read, contents) {
		t.Fatalf("stored object differs after completion: size=%d error=%v", len(read), err)
	}
	again, err := restarted.CompleteUploadSession(ctx, owner.ID, status.ID)
	if err != nil || again.ID != file.ID {
		t.Fatalf("idempotent completion = %v, %v", again, err)
	}
	if _, err := os.Stat(filepath.Join(folder, ".miuno-upload-sessions", status.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("completed session data remains: %v", err)
	}

	canceled, err := restarted.StartUploadSession(ctx, drive.StartUploadSessionOptions{UserID: owner.ID, Size: 0, Name: "cancel.txt"})
	if err != nil {
		t.Fatalf("start cancelable session: %v", err)
	}
	if err := restarted.CancelUploadSession(ctx, owner.ID, canceled.ID); err != nil {
		t.Fatalf("cancel session: %v", err)
	}
	if _, err := q.DriveUploadSessionOfUser(ctx, sqlc.DriveUploadSessionOfUserParams{ID: canceled.ID, UserID: owner.ID}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("canceled session remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(folder, ".miuno-upload-sessions", canceled.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled session data remains: %v", err)
	}

	expired, err := restarted.StartUploadSession(ctx, drive.StartUploadSessionOptions{UserID: owner.ID, Size: 0, Name: "expired.txt"})
	if err != nil {
		t.Fatalf("start expiring session: %v", err)
	}
	staleFile := filepath.Join(folder, ".miuno-upload-sessions", expired.ID, "stale.part")
	if err := os.WriteFile(staleFile, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE drive_upload_session SET expires_at = now() - interval '1 second' WHERE id = $1`, expired.ID); err != nil {
		t.Fatal(err)
	}
	if err := restarted.CleanupExpiredUploadSessions(ctx); err != nil {
		t.Fatalf("clean expired session after restart: %v", err)
	}
	if _, err := os.Stat(filepath.Join(folder, ".miuno-upload-sessions", expired.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired session data remains: %v", err)
	}
	if _, err := q.DriveUploadSessionOfUser(ctx, sqlc.DriveUploadSessionOfUserParams{ID: expired.ID, UserID: owner.ID}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expired session remains: %v", err)
	}
}

func TestResumableUploadHonorsInstanceFileSizeLimit(t *testing.T) {
	ctx, pool, _, files, cfg, _ := aStorageInstance(t, true, 3600)
	owner := anAccount(t, ctx, pool, "resumable_size_limit_owner")
	cfg.MaxFileSize = 8

	status, err := files.StartUploadSession(ctx, drive.StartUploadSessionOptions{
		UserID: owner.ID, Size: cfg.MaxFileSize + 1, Name: "too-large.txt",
	})
	if err == nil {
		if cancelErr := files.CancelUploadSession(ctx, owner.ID, status.ID); cancelErr != nil {
			t.Fatalf("cancel over-limit session accepted before failure: %v", cancelErr)
		}
	}
	if !errors.Is(err, drive.ErrMaxFileSizeExceeded) {
		t.Fatalf("over-limit resumable upload error = %v, want %v", err, drive.ErrMaxFileSizeExceeded)
	}
}

func TestStoragePurposeRoutesRegularAndResumableUploads(t *testing.T) {
	ctx, pool, q, files, _, _ := aStorageInstance(t, true, 3600)
	owner := anAccount(t, ctx, pool, "storage_purpose_owner")

	imageFolder := filepath.Join(t.TempDir(), "images")
	videoFolder := filepath.Join(t.TempDir(), "videos")
	imageConfig, err := json.Marshal(map[string]string{"driveFolder": imageFolder})
	if err != nil {
		t.Fatal(err)
	}
	videoConfig, err := json.Marshal(map[string]string{"driveFolder": videoFolder})
	if err != nil {
		t.Fatal(err)
	}
	images, err := files.CreateStorageInstance(ctx, "Images", "local", "images", imageConfig)
	if err != nil {
		t.Fatalf("create image storage: %v", err)
	}
	videos, err := files.CreateStorageInstance(ctx, "Videos", "local", "videos", videoConfig)
	if err != nil {
		t.Fatalf("create video storage: %v", err)
	}
	if err := files.SetDefaultStorageInstance(ctx, images.ID); err != nil {
		t.Fatalf("select default storage: %v", err)
	}

	regularPath := filepath.Join(t.TempDir(), "regular.txt")
	if err := os.WriteFile(regularPath, []byte("purpose routed regular file"), 0o600); err != nil {
		t.Fatal(err)
	}
	regular, err := files.Create(ctx, drive.CreateOptions{
		User: owner, Path: regularPath, Name: "regular.txt", StoragePurpose: "images",
	})
	if err != nil {
		t.Fatalf("create purpose-routed file: %v", err)
	}
	regularLocation, err := q.DriveStorageOfFile(ctx, regular.ID)
	if err != nil || regularLocation.BackendID == nil || *regularLocation.BackendID != images.ID {
		t.Fatalf("regular file location = %+v, %v", regularLocation, err)
	}

	contents := []byte("purpose routed resumable file")
	wantSHA := sha256.Sum256(contents)
	session, err := files.StartUploadSession(ctx, drive.StartUploadSessionOptions{
		UserID: owner.ID, Size: int64(len(contents)), Name: "resumable.txt",
		StoragePurpose: "videos", SHA256: hex.EncodeToString(wantSHA[:]),
	})
	if err != nil {
		t.Fatalf("start purpose-routed session: %v", err)
	}
	savedSession, err := q.DriveUploadSessionOfUser(ctx, sqlc.DriveUploadSessionOfUserParams{ID: session.ID, UserID: owner.ID})
	if err != nil || savedSession.StorageInstanceID != videos.ID {
		t.Fatalf("session storage instance = %q, %v; want %q", savedSession.StorageInstanceID, err, videos.ID)
	}
	if err := files.DeleteStorageInstance(ctx, videos.ID); !errors.Is(err, drive.ErrStorageInstanceInUse) {
		t.Fatalf("deleted an instance pinned by an upload: %v", err)
	}
	changedConfig, err := json.Marshal(map[string]string{"driveFolder": filepath.Join(t.TempDir(), "replacement-videos")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.UpdateStorageInstance(ctx, videos.ID, "Videos", "videos", true, changedConfig); !errors.Is(err, drive.ErrStorageInstanceInUse) {
		t.Fatalf("changed config of an instance pinned by an upload: %v", err)
	}
	if _, err := files.UpdateStorageInstance(ctx, videos.ID, "Videos", "archive", true, videoConfig); err != nil {
		t.Fatalf("rename the purpose of a pinned instance: %v", err)
	}
	if _, err := files.UpdateStorageInstance(ctx, videos.ID, "Videos", "archive", false, videoConfig); err != nil {
		t.Fatalf("disable a pinned instance for new uploads: %v", err)
	}
	partPath := filepath.Join(t.TempDir(), "part")
	if err := os.WriteFile(partPath, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.AddUploadSessionPart(ctx, owner.ID, session.ID, 0, partPath); err != nil {
		t.Fatalf("write purpose-routed part: %v", err)
	}
	file, err := files.CompleteUploadSession(ctx, owner.ID, session.ID)
	if err != nil {
		t.Fatalf("complete purpose-routed session: %v", err)
	}
	videoLocation, err := q.DriveStorageOfFile(ctx, file.ID)
	if err != nil || videoLocation.BackendID == nil || *videoLocation.BackendID != videos.ID {
		t.Fatalf("resumable file location = %+v, %v", videoLocation, err)
	}
	if _, err := files.StartUploadSession(ctx, drive.StartUploadSessionOptions{
		UserID: owner.ID, Size: 0, StoragePurpose: "archive",
	}); !errors.Is(err, drive.ErrStoragePurposeNotFound) {
		t.Fatalf("a disabled instance accepted a new upload: %v", err)
	}
	read, err := files.ReadOriginal(ctx, file, int64(len(contents)))
	if err != nil || string(read) != string(contents) {
		t.Fatalf("routed resumable bytes = %q, %v", read, err)
	}
}

func TestDriveStorageAcceptsEveryBuiltInProviderKind(t *testing.T) {
	ctx, _, q, _, _, _ := aStorageInstance(t, true, 3600)
	backendID, backendKind := "store_webdav", "webdav"
	err := q.DriveStorageReserve(ctx, sqlc.DriveStorageReserveParams{
		FileID: "webdav-storage-kind", BackendID: &backendID, BackendKind: &backendKind,
		ObjectKeys: []string{"object-key"}, PublicURLs: []string{"https://dav.example/object-key"},
	})
	if err != nil {
		t.Fatalf("persist WebDAV location: %v", err)
	}
}
