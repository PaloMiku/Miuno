/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"crypto/md5" //nolint:gosec // The compatibility digest is kept beside SHA-256.
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

var (
	ErrUploadSessionNotFound = errors.New("drive: upload session not found")
	ErrUploadSessionBusy     = errors.New("drive: upload session is being completed")
	ErrUploadSessionFull     = errors.New("drive: resumable upload capacity is full")
	ErrUploadSessionParts    = errors.New("drive: upload session has missing or invalid parts")
	ErrUploadPartConflict    = errors.New("drive: upload part differs from the saved part")
	ErrUploadPartBusy        = errors.New("drive: upload part is already being written")
	ErrUploadPartCorrupt     = errors.New("drive: saved upload part is missing or corrupt")
	ErrUploadDigestMismatch  = errors.New("drive: uploaded content digest does not match")
)

const (
	UploadPartSizeBytes      int64 = 8 << 20
	uploadPartSizeBytes            = UploadPartSizeBytes
	uploadSessionTTL               = 24 * time.Hour
	uploadPartStaleAfter           = 5 * time.Minute
	uploadCompleteLease            = 2 * time.Minute
	maxUploadSessionsPerUser       = 4
	maxUploadBytesPerUser    int64 = 2 << 30
	maxUploadSessionsGlobal        = 32
	maxUploadBytesGlobal     int64 = 4 << 30
)

type StartUploadSessionOptions struct {
	UserID         string
	Size           int64
	Name           string
	StoragePurpose string
	SHA256         string
	FolderID       *string
	Comment        *string
	Sensitive      bool
}

type UploadSessionPart struct {
	Number int32  `json:"number"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type UploadSessionStatus struct {
	ID        string              `json:"uploadId"`
	State     string              `json:"state"`
	Size      int64               `json:"size"`
	PartSize  int64               `json:"partSize"`
	Total     int32               `json:"totalParts"`
	Parts     []UploadSessionPart `json:"parts"`
	FileID    *string             `json:"fileId,omitempty"`
	ExpiresAt time.Time           `json:"expiresAt"`
}

func uploadPartCount(totalSize int64) int32 {
	if totalSize < 0 || totalSize > math.MaxInt32 {
		return 0
	}
	if totalSize == 0 {
		return 1
	}
	return int32((totalSize-1)/uploadPartSizeBytes + 1)
}

func uploadPartSize(totalSize int64, partNumber int32) (int64, bool) {
	count := uploadPartCount(totalSize)
	if count == 0 || partNumber < 0 || partNumber >= count {
		return 0, false
	}
	if totalSize == 0 {
		return 0, true
	}
	start := int64(partNumber) * uploadPartSizeBytes
	return min(uploadPartSizeBytes, totalSize-start), true
}

func validHexDigest(value string, byteLength int) bool {
	if len(value) != byteLength*2 || strings.ToLower(value) != value {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == byteLength
}

func newUploadID() (string, error) {
	value, err := newUUID()
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(value, "-", ""), nil
}

func uploadSessionRoot(instance *meta.Meta) (string, error) {
	folder := defaultDriveFolder
	if instance != nil && instance.DriveFolder != "" {
		folder = instance.DriveFolder
	}
	absolute, err := filepath.Abs(folder)
	if err != nil {
		return "", fmt.Errorf("drive: resolve upload staging directory: %w", err)
	}
	root := filepath.Join(absolute, ".miuno-upload-sessions")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("drive: create upload staging directory: %w", err)
	}
	info, err := os.Lstat(root)
	if err != nil {
		return "", fmt.Errorf("drive: inspect upload staging directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("drive: upload staging path is not a directory")
	}
	return root, nil
}

func uploadSessionDirectory(session sqlc.DriveUploadSession) (string, error) {
	if !validHexDigest(session.ID, 16) || !filepath.IsAbs(session.Directory) ||
		filepath.Clean(session.Directory) != session.Directory || filepath.Base(session.Directory) != ".miuno-upload-sessions" {
		return "", ErrUploadSessionNotFound
	}
	return filepath.Join(session.Directory, session.ID), nil
}

func uploadPartFilePath(session sqlc.DriveUploadSession, partNumber int32, token string) (string, error) {
	directory, err := uploadSessionDirectory(session)
	if err != nil {
		return "", err
	}
	if len(token) != 36 || strings.ReplaceAll(token, "-", "") == token || !validHexDigest(strings.ReplaceAll(token, "-", ""), 16) {
		return "", ErrUploadPartCorrupt
	}
	return filepath.Join(directory, fmt.Sprintf("part-%06d-%s.bin", partNumber, token)), nil
}

func uploadSessionActive(session sqlc.DriveUploadSession) bool {
	return session.ExpiresAt.Valid && time.Now().Before(session.ExpiresAt.Time)
}

func uploadSessionStatus(session sqlc.DriveUploadSession, parts []sqlc.DriveUploadPart) UploadSessionStatus {
	status := UploadSessionStatus{
		ID: session.ID, State: session.State, Size: session.ExpectedSize,
		PartSize: int64(session.PartSize), Total: session.TotalParts,
		Parts:     make([]UploadSessionPart, 0, len(parts)),
		ExpiresAt: session.ExpiresAt.Time,
		FileID:    session.FileID,
	}
	for _, part := range parts {
		status.Parts = append(status.Parts, UploadSessionPart{
			Number: part.PartNumber, Size: part.Size, SHA256: part.SHA256,
		})
	}
	return status
}

func (s *Service) StartUploadSession(ctx context.Context, opts StartUploadSessionOptions) (UploadSessionStatus, error) {
	if opts.UserID == "" || opts.Size < 0 || opts.Size > math.MaxInt32 || uploadPartCount(opts.Size) == 0 ||
		len(opts.Name) > 200 || len(opts.StoragePurpose) > 200 || (opts.Comment != nil && len(*opts.Comment) > 512) ||
		(opts.SHA256 != "" && !validHexDigest(opts.SHA256, sha256.Size)) {
		return UploadSessionStatus{}, ErrMaxFileSizeExceeded
	}
	if s.cfg != nil && s.cfg.MaxFileSize > 0 && opts.Size > s.cfg.MaxFileSize {
		return UploadSessionStatus{}, ErrMaxFileSizeExceeded
	}
	if opts.FolderID != nil {
		folder, err := s.FindFolder(ctx, *opts.FolderID, opts.UserID)
		if err != nil {
			return UploadSessionStatus{}, err
		}
		if folder == nil {
			return UploadSessionStatus{}, ErrNoSuchFolder
		}
	}

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return UploadSessionStatus{}, err
	}
	_, selectedStore, err := s.storageForPurpose(instance, opts.StoragePurpose)
	if err != nil {
		return UploadSessionStatus{}, err
	}
	storageInstanceID, storageInstanceKind := "", ""
	var storageInstanceConfig json.RawMessage
	if strings.HasPrefix(selectedStore.ID(), "store_") {
		configuredStore, ok := selectedStore.(interface{ InstanceConfig() json.RawMessage })
		if !ok {
			return UploadSessionStatus{}, ErrStorageInstanceChanged
		}
		storageInstanceID, storageInstanceKind = selectedStore.ID(), selectedStore.Kind()
		storageInstanceConfig = configuredStore.InstanceConfig()
	}
	root, err := uploadSessionRoot(instance)
	if err != nil {
		return UploadSessionStatus{}, err
	}

	moderator := false
	enforceCapacity := false
	var usage, capacity int64
	if s.policies != nil {
		moderator, err = s.policies.IsModerator(ctx, opts.UserID)
		if err != nil {
			return UploadSessionStatus{}, err
		}
		if !moderator {
			enforceCapacity = true
			policies, err := s.policies.Policies(ctx, opts.UserID)
			if err != nil {
				return UploadSessionStatus{}, err
			}
			if maxFileSize(policies["maxFileSizeMb"]) < opts.Size {
				return UploadSessionStatus{}, ErrMaxFileSizeExceeded
			}
			usage, err = s.Usage(ctx, opts.UserID)
			if err != nil {
				return UploadSessionStatus{}, err
			}
			capacity = driveCapacity(policies["driveCapacityMb"])
		}
	}

	var id, directory string
	var createdDir string
	for range 4 {
		id, err = newUploadID()
		if err != nil {
			return UploadSessionStatus{}, err
		}
		directory = filepath.Join(root, id)
		if err = os.Mkdir(directory, 0o700); err == nil {
			createdDir = directory
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return UploadSessionStatus{}, fmt.Errorf("drive: create upload session directory: %w", err)
		}
	}
	if createdDir == "" {
		return UploadSessionStatus{}, errors.New("drive: could not allocate upload session directory")
	}
	defer func() {
		if createdDir != "" {
			_ = os.RemoveAll(createdDir)
		}
	}()

	err = s.inTransaction(ctx, func(q *sqlc.Queries) error {
		if storageInstanceID != "" {
			if err := validateStorageInstanceForUpload(ctx, q, storageInstanceID, storageInstanceKind, storageInstanceConfig); err != nil {
				return err
			}
		}
		if err := q.DriveUploadSessionGlobalLock(ctx); err != nil {
			return err
		}
		if err := q.DriveUploadSessionUserLock(ctx, opts.UserID); err != nil {
			return err
		}
		global, err := q.DriveUploadSessionGlobalCapacity(ctx)
		if err != nil {
			return err
		}
		user, err := q.DriveUploadSessionCapacity(ctx, opts.UserID)
		if err != nil {
			return err
		}
		if global.Sessions >= maxUploadSessionsGlobal || global.Bytes+opts.Size > maxUploadBytesGlobal ||
			user.Sessions >= maxUploadSessionsPerUser || user.Bytes+opts.Size > maxUploadBytesPerUser ||
			(enforceCapacity && usage+user.Bytes+opts.Size > capacity) {
			return ErrUploadSessionFull
		}
		return q.DriveUploadSessionCreate(ctx, sqlc.DriveUploadSessionCreateParams{
			ID: id, UserID: opts.UserID, Directory: root, Name: opts.Name, StoragePurpose: opts.StoragePurpose,
			StorageInstanceID: storageInstanceID,
			ExpectedSize:      opts.Size, PartSize: int32(uploadPartSizeBytes), TotalParts: uploadPartCount(opts.Size),
			ExpectedSHA256: opts.SHA256, FolderID: opts.FolderID, Comment: opts.Comment, IsSensitive: opts.Sensitive,
		})
	})
	if err != nil {
		return UploadSessionStatus{}, err
	}
	createdDir = ""
	return UploadSessionStatus{
		ID: id, State: "uploading", Size: opts.Size, PartSize: uploadPartSizeBytes,
		Total: uploadPartCount(opts.Size), Parts: []UploadSessionPart{},
		ExpiresAt: time.Now().Add(uploadSessionTTL),
	}, nil
}

func (s *Service) UploadSessionStatus(ctx context.Context, userID, id string) (UploadSessionStatus, error) {
	session, err := s.queries.DriveUploadSessionOfUser(ctx, sqlc.DriveUploadSessionOfUserParams{ID: id, UserID: userID})
	if isMissing(err) || (err == nil && (!uploadSessionActive(session) || session.State == "canceled" || session.State == "expired")) {
		return UploadSessionStatus{}, ErrUploadSessionNotFound
	}
	if err != nil {
		return UploadSessionStatus{}, err
	}
	parts, err := s.queries.DriveUploadPartsOfSession(ctx, id)
	if err != nil {
		return UploadSessionStatus{}, err
	}
	return uploadSessionStatus(session, parts), nil
}

func (s *Service) AddUploadSessionPart(ctx context.Context, userID, id string, partNumber int32, sourcePath string) (UploadSessionPart, error) {
	session, err := s.queries.DriveUploadSessionOfUser(ctx, sqlc.DriveUploadSessionOfUserParams{ID: id, UserID: userID})
	if isMissing(err) {
		return UploadSessionPart{}, ErrUploadSessionNotFound
	}
	if err != nil {
		return UploadSessionPart{}, err
	}
	if !uploadSessionActive(session) {
		return UploadSessionPart{}, ErrUploadSessionNotFound
	}
	if session.State != "uploading" {
		return UploadSessionPart{}, ErrUploadSessionBusy
	}
	expectedSize, ok := uploadPartSize(session.ExpectedSize, partNumber)
	if !ok {
		return UploadSessionPart{}, ErrUploadSessionParts
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return UploadSessionPart{}, fmt.Errorf("drive: open upload part: %w", err)
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return UploadSessionPart{}, fmt.Errorf("drive: inspect upload part: %w", err)
	}
	if info.Size() != expectedSize {
		return UploadSessionPart{}, ErrUploadSessionParts
	}

	directory, err := uploadSessionDirectory(session)
	if err != nil {
		return UploadSessionPart{}, err
	}
	if err := os.Mkdir(directory, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return UploadSessionPart{}, fmt.Errorf("drive: create upload session directory: %w", err)
	}
	directoryInfo, err := os.Lstat(directory)
	if err != nil || !directoryInfo.IsDir() || directoryInfo.Mode()&os.ModeSymlink != 0 {
		return UploadSessionPart{}, errors.Join(ErrUploadSessionNotFound, err)
	}
	temporary, err := os.CreateTemp(directory, fmt.Sprintf(".part-%06d-*", partNumber))
	if err != nil {
		return UploadSessionPart{}, fmt.Errorf("drive: create temporary upload part: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	digest := sha256.New()
	n, copyErr := io.CopyN(io.MultiWriter(temporary, digest), uploadContextReader{ctx: ctx, reader: source}, expectedSize)
	if copyErr == nil && n != expectedSize {
		copyErr = io.ErrUnexpectedEOF
	}
	if copyErr == nil {
		copyErr = temporary.Sync()
	}
	closeErr := temporary.Close()
	if copyErr != nil || closeErr != nil {
		return UploadSessionPart{}, fmt.Errorf("drive: save upload part: %w", errors.Join(copyErr, closeErr))
	}
	partSHA256 := hex.EncodeToString(digest.Sum(nil))
	newToken, err := newUUID()
	if err != nil {
		return UploadSessionPart{}, err
	}
	var claimed bool
	var duplicateToken string
	err = s.inTransaction(ctx, func(q *sqlc.Queries) error {
		current, err := q.DriveUploadSessionOfUser(ctx, sqlc.DriveUploadSessionOfUserParams{ID: id, UserID: userID})
		if isMissing(err) || err == nil && (!uploadSessionActive(current) || current.State != "uploading") {
			return ErrUploadSessionNotFound
		}
		if err != nil {
			return err
		}
		part, lookupErr := q.DriveUploadPartOfSession(ctx, sqlc.DriveUploadPartOfSessionParams{SessionID: id, PartNumber: partNumber})
		if isMissing(lookupErr) {
			rows, err := q.DriveUploadPartClaim(ctx, sqlc.DriveUploadPartClaimParams{
				SessionID: id, UserID: userID, PartNumber: partNumber, Size: expectedSize,
				SHA256: partSHA256, Token: newToken,
			})
			if err != nil {
				return err
			}
			if rows == 1 {
				claimed = true
				return nil
			}
			part, lookupErr = q.DriveUploadPartOfSession(ctx, sqlc.DriveUploadPartOfSessionParams{SessionID: id, PartNumber: partNumber})
		} else if lookupErr != nil {
			return lookupErr
		}
		if lookupErr != nil {
			return lookupErr
		}
		if part.Size != expectedSize || part.SHA256 != partSHA256 {
			return ErrUploadPartConflict
		}
		if part.State == "ready" {
			duplicateToken = part.Token
			return nil
		}
		if part.State != "writing" {
			return ErrUploadPartBusy
		}
		rows, err := q.DriveUploadPartTakeStaleClaim(ctx, sqlc.DriveUploadPartTakeStaleClaimParams{
			Size: expectedSize, SHA256: partSHA256, Token: newToken, SessionID: id,
			PartNumber: partNumber, UserID: userID,
		})
		if err != nil {
			return err
		}
		if rows != 1 {
			return ErrUploadPartBusy
		}
		claimed = true
		return nil
	})
	if err != nil {
		return UploadSessionPart{}, err
	}
	if !claimed {
		valid, err := verifyUploadPart(ctx, session, partNumber, duplicateToken, expectedSize, partSHA256)
		if err != nil {
			return UploadSessionPart{}, err
		}
		if valid {
			_ = s.queries.DriveUploadSessionTouch(ctx, sqlc.DriveUploadSessionTouchParams{ID: id, UserID: userID})
			return UploadSessionPart{Number: partNumber, Size: expectedSize, SHA256: partSHA256}, nil
		}
		rows, err := s.queries.DriveUploadPartRepair(ctx, sqlc.DriveUploadPartRepairParams{
			SessionID: id, PartNumber: partNumber, OldToken: duplicateToken, NewToken: newToken, UserID: userID,
		})
		if err != nil {
			return UploadSessionPart{}, err
		}
		if rows != 1 {
			return UploadSessionPart{}, ErrUploadPartBusy
		}
		claimed = true
	}

	finalPath, err := uploadPartFilePath(session, partNumber, newToken)
	if err != nil {
		_ = s.releaseUploadPartClaim(context.WithoutCancel(ctx), id, partNumber, newToken)
		return UploadSessionPart{}, err
	}
	if err := os.Rename(temporaryPath, finalPath); err != nil {
		_ = s.releaseUploadPartClaim(context.WithoutCancel(ctx), id, partNumber, newToken)
		return UploadSessionPart{}, fmt.Errorf("drive: publish upload part: %w", err)
	}
	err = s.inTransaction(ctx, func(q *sqlc.Queries) error {
		rows, err := q.DriveUploadPartSetReady(ctx, sqlc.DriveUploadPartSetReadyParams{
			SessionID: id, PartNumber: partNumber, Token: newToken,
		})
		if err != nil {
			return err
		}
		if rows != 1 {
			return ErrUploadPartBusy
		}
		return q.DriveUploadSessionTouch(ctx, sqlc.DriveUploadSessionTouchParams{ID: id, UserID: userID})
	})
	if err != nil {
		_ = os.Remove(finalPath)
		_ = s.releaseUploadPartClaim(context.WithoutCancel(ctx), id, partNumber, newToken)
		return UploadSessionPart{}, err
	}
	return UploadSessionPart{Number: partNumber, Size: expectedSize, SHA256: partSHA256}, nil
}

func verifyUploadPart(ctx context.Context, session sqlc.DriveUploadSession, partNumber int32, token string, size int64, wantSHA256 string) (bool, error) {
	path, err := uploadPartFilePath(session, partNumber, token)
	if err != nil {
		return false, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if info.Size() != size {
		return false, nil
	}
	hash := sha256.New()
	n, err := io.Copy(hash, uploadContextReader{ctx: ctx, reader: file})
	if err != nil {
		return false, err
	}
	return n == size && hex.EncodeToString(hash.Sum(nil)) == wantSHA256, nil
}

func (s *Service) releaseUploadPartClaim(ctx context.Context, sessionID string, partNumber int32, token string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return s.queries.DriveUploadPartReleaseClaim(ctx, sqlc.DriveUploadPartReleaseClaimParams{
		SessionID: sessionID, PartNumber: partNumber, Token: token,
	})
}

func (s *Service) CompleteUploadSession(ctx context.Context, userID, id string) (*sqlc.DriveFile, error) {
	session, err := s.queries.DriveUploadSessionOfUser(ctx, sqlc.DriveUploadSessionOfUserParams{ID: id, UserID: userID})
	if isMissing(err) || err == nil && !uploadSessionActive(session) {
		return nil, ErrUploadSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	if session.State == "completed" {
		if session.FileID == nil {
			return nil, ErrUploadSessionNotFound
		}
		file, err := s.queries.DriveFileOfID(ctx, *session.FileID)
		if isMissing(err) {
			return nil, ErrUploadSessionNotFound
		}
		return &file, err
	}
	parts, err := s.queries.DriveUploadPartsOfSession(ctx, id)
	if err != nil {
		return nil, err
	}
	if !validUploadPartRows(session, parts) {
		return nil, ErrUploadSessionParts
	}
	token, err := newUUID()
	if err != nil {
		return nil, err
	}
	var claimed int64
	err = s.inTransaction(ctx, func(q *sqlc.Queries) error {
		var err error
		claimed, err = q.DriveUploadSessionClaimComplete(ctx, sqlc.DriveUploadSessionClaimCompleteParams{
			ID: id, UserID: userID, Token: stringPointer(token),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	if claimed != 1 {
		latest, loadErr := s.queries.DriveUploadSessionOfUser(ctx, sqlc.DriveUploadSessionOfUserParams{ID: id, UserID: userID})
		if loadErr != nil {
			return nil, ErrUploadSessionNotFound
		}
		if latest.State == "completed" && latest.FileID != nil {
			file, err := s.queries.DriveFileOfID(ctx, *latest.FileID)
			return &file, err
		}
		return nil, ErrUploadSessionBusy
	}

	workCtx, stopHeartbeat := context.WithCancel(ctx)
	heartbeatDone := make(chan struct{})
	go s.heartbeatUploadCompletion(workCtx, userID, id, token, stopHeartbeat, heartbeatDone)
	defer func() {
		stopHeartbeat()
		<-heartbeatDone
	}()

	assembledPath, digests, err := assembleUploadSession(workCtx, session, parts)
	if err != nil {
		_ = s.releaseUploadCompletion(context.WithoutCancel(ctx), userID, id, token)
		return nil, err
	}
	defer os.Remove(assembledPath)
	user, err := s.queries.UserOfID(workCtx, userID)
	if err != nil {
		_ = s.releaseUploadCompletion(context.WithoutCancel(ctx), userID, id, token)
		return nil, err
	}
	file, err := s.create(workCtx, CreateOptions{
		User: &user, Path: assembledPath, Name: session.Name, StoragePurpose: session.StoragePurpose,
		StorageInstanceID: session.StorageInstanceID, Comment: session.Comment,
		FolderID: session.FolderID, Sensitive: session.IsSensitive,
	}, &digests)
	if err != nil {
		_ = s.releaseUploadCompletion(context.WithoutCancel(ctx), userID, id, token)
		return nil, err
	}

	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	err = s.inTransaction(finishCtx, func(q *sqlc.Queries) error {
		fileID := file.ID
		rows, err := q.DriveUploadSessionFinish(finishCtx, sqlc.DriveUploadSessionFinishParams{
			ID: id, UserID: userID, Token: stringPointer(token), FileID: &fileID,
		})
		if err != nil || rows != 1 {
			return errors.Join(err, ErrUploadSessionBusy)
		}
		return q.DriveUploadSessionDeleteParts(finishCtx, id)
	})
	cancel()
	if err != nil {
		return file, nil
	}
	if directory, dirErr := uploadSessionDirectory(session); dirErr == nil {
		_ = os.RemoveAll(directory)
	}
	return file, nil
}

func (s *Service) heartbeatUploadCompletion(ctx context.Context, userID, id, token string, cancel context.CancelFunc, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(uploadCompleteLease / 4)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			heartbeatCtx, stop := context.WithTimeout(ctx, 3*time.Second)
			rows, err := s.queries.DriveUploadSessionHeartbeat(heartbeatCtx, sqlc.DriveUploadSessionHeartbeatParams{
				ID: id, UserID: userID, Token: stringPointer(token),
			})
			stop()
			if err != nil || rows != 1 {
				cancel()
				return
			}
		}
	}
}

func (s *Service) releaseUploadCompletion(ctx context.Context, userID, id, token string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return s.queries.DriveUploadSessionReleaseComplete(ctx, sqlc.DriveUploadSessionReleaseCompleteParams{
		ID: id, UserID: userID, Token: stringPointer(token),
	})
}

func validUploadPartRows(session sqlc.DriveUploadSession, parts []sqlc.DriveUploadPart) bool {
	if len(parts) != int(session.TotalParts) {
		return false
	}
	for index, part := range parts {
		wantSize, ok := uploadPartSize(session.ExpectedSize, int32(index))
		if !ok || part.PartNumber != int32(index) || part.Size != wantSize || part.State != "ready" || !validHexDigest(part.SHA256, sha256.Size) {
			return false
		}
	}
	return true
}

func assembleUploadSession(ctx context.Context, session sqlc.DriveUploadSession, parts []sqlc.DriveUploadPart) (string, ContentDigests, error) {
	if !validUploadPartRows(session, parts) {
		return "", ContentDigests{}, ErrUploadSessionParts
	}
	directory, err := uploadSessionDirectory(session)
	if err != nil {
		return "", ContentDigests{}, err
	}
	file, err := os.CreateTemp(directory, ".complete-*")
	if err != nil {
		return "", ContentDigests{}, fmt.Errorf("drive: create assembled upload: %w", err)
	}
	path := file.Name()
	cleanup := func(err error) (string, ContentDigests, error) {
		_ = file.Close()
		_ = os.Remove(path)
		return "", ContentDigests{}, err
	}
	legacyHash := md5.New()
	strongHash := sha256.New()
	var size int64
	for _, part := range parts {
		partPath, err := uploadPartFilePath(session, part.PartNumber, part.Token)
		if err != nil {
			return cleanup(err)
		}
		input, err := os.Open(partPath)
		if err != nil {
			return cleanup(fmt.Errorf("%w: %v", ErrUploadPartCorrupt, err))
		}
		info, statErr := input.Stat()
		partHash := sha256.New()
		if statErr == nil && info.Size() == part.Size {
			written, copyErr := io.CopyN(io.MultiWriter(file, legacyHash, strongHash, partHash), uploadContextReader{ctx: ctx, reader: input}, part.Size)
			if copyErr != nil || written != part.Size {
				statErr = errors.Join(copyErr, io.ErrUnexpectedEOF)
			}
		} else if statErr == nil {
			statErr = ErrUploadPartCorrupt
		}
		closeErr := input.Close()
		if statErr != nil || closeErr != nil {
			return cleanup(fmt.Errorf("%w: %v", ErrUploadPartCorrupt, errors.Join(statErr, closeErr)))
		}
		if hex.EncodeToString(partHash.Sum(nil)) != part.SHA256 {
			return cleanup(ErrUploadPartCorrupt)
		}
		size += part.Size
	}
	if size != session.ExpectedSize {
		return cleanup(ErrUploadSessionParts)
	}
	if err := file.Sync(); err != nil {
		return cleanup(fmt.Errorf("drive: sync assembled upload: %w", err))
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", ContentDigests{}, fmt.Errorf("drive: close assembled upload: %w", err)
	}
	digests := ContentDigests{
		Size: size, MD5: hex.EncodeToString(legacyHash.Sum(nil)),
		SHA256: hex.EncodeToString(strongHash.Sum(nil)),
	}
	if session.ExpectedSHA256 != "" && digests.SHA256 != session.ExpectedSHA256 {
		_ = os.Remove(path)
		return "", ContentDigests{}, ErrUploadDigestMismatch
	}
	return path, digests, nil
}

func (s *Service) CancelUploadSession(ctx context.Context, userID, id string) error {
	var removed sqlc.DriveUploadSessionCancelRow
	err := s.inTransaction(ctx, func(q *sqlc.Queries) error {
		var err error
		removed, err = q.DriveUploadSessionCancel(ctx, sqlc.DriveUploadSessionCancelParams{ID: id, UserID: userID})
		if isMissing(err) {
			return ErrUploadSessionNotFound
		}
		return err
	})
	if err != nil {
		if errors.Is(err, ErrUploadSessionNotFound) {
			return ErrUploadSessionNotFound
		}
		return err
	}
	directory, err := uploadSessionDirectory(sqlc.DriveUploadSession{ID: removed.ID, Directory: removed.Directory})
	if err != nil {
		return fmt.Errorf("drive: resolve canceled upload data: %w", err)
	}
	if err := os.RemoveAll(directory); err != nil {
		return fmt.Errorf("drive: remove canceled upload data: %w", err)
	}
	rows, err := s.queries.DriveUploadSessionDeleteExpired(ctx, removed.ID)
	if err != nil {
		return fmt.Errorf("drive: delete canceled upload session: %w", err)
	}
	if rows != 1 {
		return ErrUploadSessionNotFound
	}
	return nil
}

func (s *Service) CleanupExpiredUploadSessions(ctx context.Context) error {
	for {
		rows, err := s.queries.DriveUploadSessionExpirePage(ctx, 100)
		if err != nil {
			return err
		}
		for _, row := range rows {
			directory, err := uploadSessionDirectory(sqlc.DriveUploadSession{ID: row.ID, Directory: row.Directory})
			if err != nil {
				return fmt.Errorf("drive: resolve expired upload data: %w", err)
			}
			if err := os.RemoveAll(directory); err != nil {
				return fmt.Errorf("drive: remove expired upload data: %w", err)
			}
			if _, err := s.queries.DriveUploadSessionDeleteExpired(ctx, row.ID); err != nil {
				return fmt.Errorf("drive: delete expired upload session: %w", err)
			}
		}
		if len(rows) < 100 {
			return nil
		}
	}
}

type uploadContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r uploadContextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}

func stringPointer(value string) *string { return &value }
