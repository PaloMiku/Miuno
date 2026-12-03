/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"bytes"
	"context"
	// The hash of a file of the drive is the hash the upstream backend
	// writes into the column of it, so that an instance of the port and an
	// instance of the upstream backend agree on the identity of a file.
	// MD5 is the hash of that agreement, not one chosen for its strength.
	"crypto/md5" //nolint:gosec // the hash of the upstream backend
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"log/slog"
	"math"
	"os"
	"strings"
	"time"

	_ "image/gif"  // the decoder of the size of a GIF
	_ "image/jpeg" // the decoder of the size of a JPEG
	_ "image/png"  // the decoder of the size of a PNG

	_ "golang.org/x/image/webp" // the decoder of the size of a WebP

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/blurhash"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/filetype"
	"github.com/PaloMiku/miuno/internal/imagesize"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/storage"
	"github.com/PaloMiku/miuno/internal/videoproc"
)

// The reasons a file may not be added to the drive.
//
// The upstream backend raises them as identifiable errors, and every endpoint
// translates them into an error of its own. The port raises them the same way,
// so that the endpoints can tell them apart.
var (
	// ErrUnallowedFileType reports that the account may not upload a file of
	// that kind.
	ErrUnallowedFileType = errors.New("drive: unallowed file type")
	// ErrMaxFileSizeExceeded reports that the file is too big.
	ErrMaxFileSizeExceeded = errors.New("drive: the file is too big")
	// ErrNoFreeSpace reports that the drive of the account is full.
	ErrNoFreeSpace = errors.New("drive: no free space")
	// ErrInvalidFileName reports that the name of the file may not be used.
	ErrInvalidFileName = errors.New("drive: invalid file name")
	// ErrNoSuchFolder reports that the folder is not there.
	ErrNoSuchFolder = errors.New("drive: no such folder")
	// ErrHasChildFilesOrFolders reports that the folder is not empty.
	ErrHasChildFilesOrFolders = errors.New("drive: the folder has child files or folders")
	// ErrRecursiveNesting reports that the folders may not be nested in a
	// circle.
	ErrRecursiveNesting = errors.New("drive: the folders may not be nested in a circle")
	// ErrCannotUnmarkSensitive reports that the file may not lose the mark of
	// a sensitive file.
	ErrCannotUnmarkSensitive = errors.New("drive: the file may not lose the mark of a sensitive file")
	// ErrFileDigestCollision reports that a legacy MD5 match does not have the
	// same SHA-256 digest and therefore cannot be reused as the uploaded file.
	ErrFileDigestCollision = errors.New("drive: legacy file digest collision")
)

// PoliciesProvider reads the policies of an account.
//
// The drive domain needs the policies of the account that uploads a file, and
// it needs to know whether the account is a moderator. The user domain holds
// both, and the user domain needs the drive domain for the avatar and the
// banner of an account, so the drive domain asks for the policies instead of
// reading them itself.
type PoliciesProvider interface {
	// Policies returns the policies of the account.
	Policies(ctx context.Context, userID string) (map[string]any, error)
	// IsModerator reports whether the account holds the moderator privilege.
	IsModerator(ctx context.Context, userID string) (bool, error)
}

// Service keeps the drive of the instance.
type Service struct {
	pool       *db.Pool
	queries    *sqlc.Queries
	cfg        *config.Config
	policies   PoliciesProvider
	storage    *StorageRegistry
	imageSlots chan struct{}
}

const maxConcurrentImageProcessing = 2

// NewService returns a Service that works on the given pool and queries.
//
// The storage settings are not read here: they live in the settings of the
// instance and are resolved for each operation, so a change of them takes
// effect without rebuilding the service.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, policies PoliciesProvider) *Service {
	return NewServiceWithStorageRegistry(pool, queries, cfg, policies, NewStorageRegistry(DefaultStorageBackends()...))
}

// NewServiceWithStorageRegistry returns a Service using the supplied
// instance-owned backend registry. Register optional backend implementations
// here at the composition root.
func NewServiceWithStorageRegistry(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, policies PoliciesProvider, registry *StorageRegistry) *Service {
	if registry == nil {
		registry = NewStorageRegistry(DefaultStorageBackends()...)
	}
	service := &Service{
		pool:       pool,
		queries:    queries,
		cfg:        cfg,
		policies:   policies,
		storage:    registry,
		imageSlots: make(chan struct{}, maxConcurrentImageProcessing),
	}
	return service
}

func (s *Service) inTransaction(ctx context.Context, fn func(*sqlc.Queries) error) error {
	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(s.queries.WithTx(tx))
	})
}

func isMissing(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

// instanceURL is the base of the URLs of the local files when the settings
// name none of their own. It is the address of the instance, which is not a
// storage setting and stays in the local configuration.
func (s *Service) instanceURL() string {
	if s == nil || s.cfg == nil {
		return ""
	}
	return s.cfg.URL
}

// localStore returns the local store named by the current settings.
func (s *Service) localStore(ctx context.Context) (*storage.Local, error) {
	if s.pool == nil {
		return localStoreOf(&meta.Meta{DriveFolder: defaultDriveFolder}, s.instanceURL()), nil
	}
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	return localStoreOf(instance, s.instanceURL()), nil
}

// Storage returns the local store of the files of the drive. Callers that
// have a context should use localStore so a failure to read the settings is
// reported to the operation rather than hidden behind a fallback.
func (s *Service) Storage() *storage.Local {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	store, err := s.localStore(ctx)
	if err != nil {
		return localStoreOf(&meta.Meta{DriveFolder: defaultDriveFolder}, s.instanceURL())
	}
	return store
}

// ListOptions describes a request for a list of the drive.
type ListOptions struct {
	// Limit is the number of rows the list holds.
	Limit int
	// SinceID is the identifier of the newest row of the list.
	SinceID *string
	// UntilID is the identifier of the oldest row of the list.
	UntilID *string
	// SinceDate is the moment of the newest row of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest row of the list.
	UntilDate *time.Time
	// FolderID keeps only the rows of that folder.
	//
	// A nil value keeps the rows that are not in a folder. The list of every
	// file of the drive ignores the folder.
	FolderID *string
	// Type keeps only the rows of that kind of file.
	Type string
	// Sort orders the list. It holds the column and the direction.
	Sort string
	// EveryFolder ignores the folder of the list.
	EveryFolder bool
}

// CreateOptions describes a file that is added to the drive.
type CreateOptions struct {
	// User is the account the file belongs to.
	User *sqlc.User
	// Path is the path of the file that holds the contents.
	Path string
	// Name is the name of the file.
	//
	// An empty text means that the file has no name of its own, and that the
	// name is made of the kind of the contents.
	Name string
	// Comment is the comment of the file.
	Comment *string
	// FolderID is the folder the file belongs to.
	FolderID *string
	// Force adds the file even when the account already has a file with the
	// same contents.
	Force bool
	// Sensitive marks the file as sensitive.
	Sensitive bool
	// StoragePurpose selects the enabled storage instance configured for this purpose.
	// Empty uses the administrator's default storage instance.
	StoragePurpose string
	// StorageInstanceID pins a resumable upload to the instance selected when its
	// session was created. Ordinary callers leave it empty.
	StorageInstanceID string
	// Ext is the extension of the name of the file.
	//
	// An empty text means that the extension of the kind of the contents is
	// used. The upstream backend lets the caller name the extension of a file
	// as well, and it uses it for the name of the file alone.
	Ext string
	// Digests contains hashes computed while the caller streamed the complete
	// file into its temporary file. A nil value makes the drive compute them
	// while inspecting the file itself.
	Digests *ContentDigests
}

// ContentDigests are the content hashes of a complete file. The values use
// lowercase hexadecimal encoding; MD5 remains for API compatibility and
// SHA-256 is the collision-resistant identity used for reuse.
type ContentDigests struct {
	Size   int64
	MD5    string
	SHA256 string
}

// Create adds a file to the drive of an account.
//
// The rules are the ones of the upstream DriveService.addFile: a file that the
// account already has is not added twice, the kind and the size of the file
// must be allowed, and the drive of the account must have room for it.
func (s *Service) Create(ctx context.Context, opts CreateOptions) (*sqlc.DriveFile, error) {
	return s.create(ctx, opts, opts.Digests)
}

func (s *Service) create(ctx context.Context, opts CreateOptions, knownDigests *ContentDigests) (*sqlc.DriveFile, error) {
	if opts.User == nil {
		return nil, fmt.Errorf("drive: the file has no owner")
	}

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}

	info, err := s.readInfoWithDigests(ctx, opts.Path, opts.Name, opts.User, instance, knownDigests)
	if err != nil {
		return nil, err
	}
	defer info.releaseImageProcessing()

	// The name of the file is the name of the caller, or the kind of the
	// contents when the caller names the file not at all.
	//
	// The extension of the name is the one the caller names, or the one of the
	// kind of the contents.
	ext := info.ext
	if opts.Ext != "" {
		ext = opts.Ext
	}
	name := CorrectFilename(opts.Name, ext)

	// A file that the account already has is not added twice.
	if !opts.Force {
		matched, err := s.findByDigest(ctx, info.sha256, info.md5, opts.User.ID)
		if err != nil {
			return nil, err
		}
		if matched != nil {
			matches, err := s.fileMatchesDigests(ctx, matched, info)
			if err != nil {
				return nil, err
			}
			if !matches {
				return nil, ErrFileDigestCollision
			}
			if opts.Sensitive && !matched.IsSensitive {
				if err := s.setSensitive(ctx, matched.ID, true); err != nil {
					return nil, err
				}
				matched.IsSensitive = true
			}
			return matched, nil
		}
	}

	// A moderator is not held to the rules of the drive.
	moderator := false
	if s.policies != nil {
		moderator, err = s.policies.IsModerator(ctx, opts.User.ID)
		if err != nil {
			return nil, err
		}
	}

	if !moderator && s.policies != nil {
		policies, err := s.policies.Policies(ctx, opts.User.ID)
		if err != nil {
			return nil, err
		}

		if !allowedType(policies["uploadableFileTypes"], info.mime) {
			return nil, ErrUnallowedFileType
		}

		if maxFileSize(policies["maxFileSizeMb"]) < info.size {
			return nil, ErrMaxFileSizeExceeded
		}

		usage, err := s.Usage(ctx, opts.User.ID)
		if err != nil {
			return nil, err
		}

		if driveCapacity(policies["driveCapacityMb"]) < usage+info.size {
			return nil, ErrNoFreeSpace
		}
	}

	// The folder has to belong to the account.
	var folderID *string
	if opts.FolderID != nil {
		folder, err := s.FindFolder(ctx, *opts.FolderID, opts.User.ID)
		if err != nil {
			return nil, err
		}
		if folder == nil {
			return nil, ErrNoSuchFolder
		}
		folderID = &folder.ID
	}

	file, created, err := s.createStoredFile(ctx, opts, info, instance, name, folderID)
	if err != nil {
		return nil, err
	}

	if !created {
		if opts.Sensitive && !file.IsSensitive {
			if err := s.setSensitive(ctx, file.ID, true); err != nil {
				return nil, err
			}
			file.IsSensitive = true
		}
		return file, nil
	}

	// The charts of the instance count the file.
	if err := chart.DriveUpdated(ctx, s.pool, file, true); err != nil {
		slog.Warn("drive chart update failed", "file", file.ID, "error", err)
	}
	if err := chart.InstanceDrive(ctx, s.pool, file, true); err != nil {
		slog.Warn("instance drive chart update failed", "file", file.ID, "error", err)
	}

	publishFileCreated(file)

	return file, nil
}

// SystemCreateOptions describes a file that the instance itself adds to the
// drive.
type SystemCreateOptions struct {
	// Path is the path of the file that holds the contents.
	Path string
	// Name is the name of the file.
	//
	// An empty text means that the file has no name of its own, and that the
	// name is made of the kind of the contents.
	Name string
	// StoragePurpose selects an enabled storage instance for this operation.
	StoragePurpose string
	// Digests contains hashes computed while the caller streamed the file.
	Digests *ContentDigests
}

// CreateSystem adds a file to the drive of the instance.
//
// The upstream backend adds the files of the instance itself without an owner,
// for example the images of the custom emojis that an import brings in. Such a
// file holds no account, and no account may change it.
func (s *Service) CreateSystem(ctx context.Context, opts SystemCreateOptions) (*sqlc.DriveFile, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}

	info, err := s.readInfoWithDigests(ctx, opts.Path, opts.Name, nil, nil, opts.Digests)
	if err != nil {
		return nil, err
	}
	defer info.releaseImageProcessing()

	name := CorrectFilename(opts.Name, info.ext)

	file, _, err := s.createStoredFile(ctx, CreateOptions{Path: opts.Path, Name: opts.Name, StoragePurpose: opts.StoragePurpose}, info, instance, name, nil)
	return file, err
}

// insert writes a file to the database.
func insert(ctx context.Context, queries *sqlc.Queries, file *sqlc.DriveFile) error {
	if err := queries.DriveFileCreate(ctx, sqlc.DriveFileCreateParams{
		ID:                 file.ID,
		UserID:             file.UserID,
		MD5:                file.MD5,
		SHA256:             file.SHA256,
		Name:               file.Name,
		Type:               file.Type,
		Size:               file.Size,
		Comment:            file.Comment,
		Properties:         file.Properties,
		StoredInternal:     file.StoredInternal,
		URL:                file.URL,
		ThumbnailURL:       file.ThumbnailURL,
		WebpublicURL:       file.WebpublicURL,
		AccessKey:          file.AccessKey,
		ThumbnailAccessKey: file.ThumbnailAccessKey,
		WebpublicAccessKey: file.WebpublicAccessKey,
		FolderID:           file.FolderID,
		IsSensitive:        file.IsSensitive,
		IsLink:             file.IsLink,
		Blurhash:           file.Blurhash,
		WebpublicType:      file.WebpublicType,
		RequestHeaders:     file.RequestHeaders,
		RequestIP:          file.RequestIP,
		MaybeSensitive:     file.MaybeSensitive,
		MaybePorn:          file.MaybePorn,
		UserHost:           file.UserHost,
		URI:                file.URI,
		Src:                file.Src,
	}); err != nil {
		return fmt.Errorf("drive: write the file: %w", err)
	}
	return nil
}

// setSensitive marks a file as sensitive.
func (s *Service) setSensitive(ctx context.Context, id string, sensitive bool) error {
	if err := s.queries.DriveFileSensitiveSet(ctx, sqlc.DriveFileSensitiveSetParams{
		ID:          id,
		IsSensitive: sensitive,
	}); err != nil {
		return fmt.Errorf("drive: mark the file as sensitive: %w", err)
	}
	return nil
}

// FindFile returns the file with the given identifier.
//
// It returns nil when there is no such file.
func (s *Service) FindFile(ctx context.Context, id string) (*sqlc.DriveFile, error) {
	file, err := s.queries.DriveFileOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("drive: look up the file: %w", err)
	}
	return &file, nil
}

// FindFileByURL returns the file with the given address.
//
// The rules are the ones of the upstream drive/files/show endpoint, which
// looks at the address of the file, of its preview and of its thumbnail.
func (s *Service) FindFileByURL(ctx context.Context, url string) (*sqlc.DriveFile, error) {
	file, err := s.queries.DriveFileOfURL(ctx, url)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("drive: look up the file: %w", err)
	}
	return &file, nil
}

// FindFileByAccessKey returns the file with the given key.
//
// The rules are the ones of the upstream FileServerFileResolver, which looks
// at the key of the file, of its preview and of its thumbnail.
func (s *Service) FindFileByAccessKey(ctx context.Context, key string) (*sqlc.DriveFile, error) {
	file, err := s.queries.DriveFileOfAccessKey(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("drive: look up the file: %w", err)
	}
	return &file, nil
}

func (s *Service) findByDigest(ctx context.Context, sha256Digest, md5Digest, userID string) (*sqlc.DriveFile, error) {
	file, err := s.queries.DriveFileOfDigest(ctx, sqlc.DriveFileOfDigestParams{
		SHA256: sha256Digest, MD5: md5Digest, UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("drive: look up the file by digest: %w", err)
	}
	return &file, nil
}

// fileMatchesDigests confirms a legacy MD5 candidate using the bytes in its
// stored object. New files use the persisted SHA-256 value and need no read.
func (s *Service) fileMatchesDigests(ctx context.Context, file *sqlc.DriveFile, info *fileInfo) (bool, error) {
	if file == nil || info == nil || file.Size < 0 || int64(file.Size) != info.size || file.MD5 != info.md5 {
		return false, nil
	}
	if file.SHA256 != "" {
		return file.SHA256 == info.sha256, nil
	}

	location, err := s.queries.DriveStorageOfFile(ctx, file.ID)
	if err != nil && !isMissing(err) {
		return false, err
	}
	object := &FileObject{File: *file}
	if err == nil {
		object.location = &location
	}
	reader, _, err := s.OpenObject(ctx, object, deref(file.AccessKey))
	if err != nil {
		return false, fmt.Errorf("drive: verify legacy duplicate bytes: %w", err)
	}
	defer reader.Close()

	legacyMD5 := md5.New()
	strong := sha256.New()
	n, err := io.Copy(io.MultiWriter(legacyMD5, strong), io.LimitReader(reader, int64(file.Size)+1))
	if err != nil {
		return false, fmt.Errorf("drive: verify legacy duplicate bytes: %w", err)
	}
	if n != int64(file.Size) || hex.EncodeToString(legacyMD5.Sum(nil)) != file.MD5 {
		return false, ErrFileDigestCollision
	}
	return hex.EncodeToString(strong.Sum(nil)) == info.sha256, nil
}

// FindFilesByHash returns the files of the account whose contents hash to the
// given value.
//
// The answer is a list because the upstream drive/files/find-by-hash endpoint
// answers with one, and because an installation that holds no unique index of
// the hash may hold one account's bytes more than once (the index is left out of
// an installation that already held the duplicates, see migrations/0006). The
// schema of the port keeps one file per hash and owner wherever it could be
// made, so the list holds one element there.
func (s *Service) FindFilesByHash(ctx context.Context, hash, userID string) ([]*sqlc.DriveFile, error) {
	files, err := s.queries.DriveFilesOfHash(ctx, sqlc.DriveFilesOfHashParams{
		MD5:    hash,
		UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("drive: read the files: %w", err)
	}

	out := make([]*sqlc.DriveFile, 0, len(files))
	for i := range files {
		out = append(out, &files[i])
	}
	return out, nil
}

// FindFilesByName returns the files of the account with the given name.
//
// The rules are the ones of the upstream drive/files/find endpoint.
func (s *Service) FindFilesByName(ctx context.Context, name, userID string, folderID *string) ([]*sqlc.DriveFile, error) {
	files, err := s.queries.DriveFilesOfName(ctx, sqlc.DriveFilesOfNameParams{
		Name:     name,
		UserID:   userID,
		FolderID: folderID,
	})
	if err != nil {
		return nil, fmt.Errorf("drive: read the files: %w", err)
	}

	out := make([]*sqlc.DriveFile, 0, len(files))
	for i := range files {
		out = append(out, &files[i])
	}
	return out, nil
}

// ListFiles returns the files of the account.
//
// The rules are the ones of the upstream drive/files endpoint, and the
// pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) ListFiles(ctx context.Context, userID string, opts ListOptions) ([]*sqlc.DriveFile, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	kind, pattern := typeFilter(opts.Type)
	sort, ascending := s.sortName(opts.Sort, bounds.Ascending)

	files, err := s.queries.DriveFilesOfUser(ctx, sqlc.DriveFilesOfUserParams{
		UserID:      userID,
		EveryFolder: opts.EveryFolder,
		FolderID:    opts.FolderID,
		Type:        kind,
		TypeLike:    pattern,
		SinceID:     bounds.SinceID,
		UntilID:     bounds.UntilID,
		Sort:        sort,
		Ascending:   ascending,
		Limit:       int32(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("drive: read the files: %w", err)
	}

	out := make([]*sqlc.DriveFile, 0, len(files))
	for i := range files {
		out = append(out, &files[i])
	}
	return out, nil
}

// typeFilter renders the two arguments that keep the files of a kind.
//
// The rules are the ones of the upstream drive/files endpoint: a kind that
// ends with a star keeps every kind below it.
func typeFilter(kind string) (*string, *string) {
	if kind == "" {
		return nil, nil
	}

	if strings.HasSuffix(kind, "/*") {
		// The upstream backend replaces the first "/*" of the kind with a "/"
		// and adds a star at the end, so that every kind below it is kept.
		pattern := strings.Replace(kind, "/*", "/", 1) + "%"
		return nil, &pattern
	}

	return &kind, nil
}

// sortName names the order of a list of the drive.
//
// The rules are the ones of the upstream drive/files endpoint: the list is
// ordered by the moment of the creation of the files, and the caller may ask
// for another order, which is the name of the file or its size.
func (s *Service) sortName(sort string, ascending bool) (string, bool) {
	switch sort {
	case "+createdAt":
		return "createdAt", false
	case "-createdAt":
		return "createdAt", true
	case "+name":
		return "name", false
	case "-name":
		return "name", true
	case "+size":
		return "size", false
	case "-size":
		return "size", true
	default:
		return "id", ascending
	}
}

// UpdateOptions holds the values of a file that may change.
type UpdateOptions struct {
	// FolderID is the folder the file belongs to.
	//
	// A nil value with SetFolder false leaves the folder of the file alone.
	// A nil value with SetFolder true moves the file to the root of the
	// drive.
	FolderID *string
	// SetFolder tells that the folder of the file changes.
	SetFolder bool
	// Name is the name of the file.
	//
	// A nil value leaves the name of the file alone.
	Name *string
	// IsSensitive marks the file as sensitive.
	//
	// A nil value leaves the flag of the file alone.
	IsSensitive *bool
	// Comment is the comment of the file.
	//
	// A nil value leaves the comment of the file alone.
	Comment *string
	// ClearComment removes the comment of the file.
	ClearComment bool
}

// UpdateFile changes the properties of a file.
//
// The rules are the ones of the upstream DriveService.updateFile.
func (s *Service) UpdateFile(ctx context.Context, file *sqlc.DriveFile, opts UpdateOptions) error {
	if opts.Name != nil && !ValidateFileName(*opts.Name) {
		return ErrInvalidFileName
	}

	// The account may not take the mark of a sensitive file away, when its
	// policies mark every file of it as sensitive.
	if opts.IsSensitive != nil && *opts.IsSensitive != file.IsSensitive && !*opts.IsSensitive {
		always, err := s.alwaysMarkNsfw(ctx, file)
		if err != nil {
			return err
		}
		if always {
			return ErrCannotUnmarkSensitive
		}
	}

	if opts.SetFolder {
		if opts.FolderID != nil {
			folder, err := s.FindFolder(ctx, *opts.FolderID, deref(file.UserID))
			if err != nil {
				return err
			}
			if folder == nil {
				return ErrNoSuchFolder
			}
		}
	}

	if !opts.SetFolder && opts.Name == nil && opts.IsSensitive == nil && !opts.ClearComment && opts.Comment == nil {
		return nil
	}

	if err := s.queries.DriveFileUpdate(ctx, sqlc.DriveFileUpdateParams{
		SetFolder:    opts.SetFolder,
		FolderID:     opts.FolderID,
		Name:         opts.Name,
		IsSensitive:  opts.IsSensitive,
		ClearComment: opts.ClearComment,
		Comment:      opts.Comment,
		ID:           file.ID,
	}); err != nil {
		return fmt.Errorf("drive: update the file: %w", err)
	}

	// The file of the caller holds the new values, so that the event of the
	// change holds them as well.
	if opts.SetFolder {
		file.FolderID = opts.FolderID
	}
	if opts.Name != nil {
		file.Name = *opts.Name
	}
	if opts.IsSensitive != nil {
		file.IsSensitive = *opts.IsSensitive
	}
	if opts.ClearComment {
		file.Comment = nil
	}
	if opts.Comment != nil {
		comment := *opts.Comment
		file.Comment = &comment
	}

	publishFileUpdated(file)

	return nil
}

// alwaysMarkNsfw reports whether the policies of the owner of the file mark
// every file of it as sensitive.
func (s *Service) alwaysMarkNsfw(ctx context.Context, file *sqlc.DriveFile) (bool, error) {
	if s.policies == nil || file.UserID == nil {
		return false, nil
	}

	policies, err := s.policies.Policies(ctx, *file.UserID)
	if err != nil {
		return false, err
	}

	always, _ := policies["alwaysMarkNsfw"].(bool)
	return always, nil
}

// DeleteFile throws a file away.
//
// The rules are the ones of the upstream DriveService.deleteFile: the contents
// of the file leave the storage as well.
func (s *Service) DeleteFile(ctx context.Context, file *sqlc.DriveFile) error {
	removed, err := s.deleteFileRecord(ctx, file.ID)
	if err != nil || removed == nil {
		return err
	}
	if err := chart.DriveUpdated(ctx, s.pool, removed, false); err != nil {
		slog.Warn("drive chart update after delete failed", "file", file.ID, "error", err)
	}
	if err := chart.InstanceDrive(ctx, s.pool, removed, false); err != nil {
		slog.Warn("instance drive chart update after delete failed", "file", file.ID, "error", err)
	}
	publishFileDeleted(removed)
	return nil
}

// MoveFiles moves files into a folder.
//
// The rules are the ones of the upstream DriveService.moveFiles: only the files
// of the account move, and the folder has to belong to it.
func (s *Service) MoveFiles(ctx context.Context, fileIDs []string, folderID *string, userID string) error {
	if folderID != nil {
		folder, err := s.FindFolder(ctx, *folderID, userID)
		if err != nil {
			return err
		}
		if folder == nil {
			return ErrNoSuchFolder
		}
	}

	for _, id := range fileIDs {
		if err := s.queries.DriveFileFolderSet(ctx, sqlc.DriveFileFolderSetParams{
			ID:       id,
			UserID:   userID,
			FolderID: folderID,
		}); err != nil {
			return fmt.Errorf("drive: move the file: %w", err)
		}
	}
	return nil
}

// Usage returns the number of the bytes the drive of the account holds.
//
// The rules are the ones of the upstream DriveFileEntityService.calcDriveUsageOf.
func (s *Service) Usage(ctx context.Context, userID string) (int64, error) {
	usage, err := s.queries.DriveFileUsage(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("drive: read the usage of the drive: %w", err)
	}
	return usage, nil
}

// Capacity returns the number of the bytes the drive of the account holds.
//
// The rules are the ones of the upstream drive endpoint, which reads the
// capacity from the policies of the account.
func (s *Service) Capacity(ctx context.Context, userID string) (int64, error) {
	if s.policies == nil {
		return 0, nil
	}

	policies, err := s.policies.Policies(ctx, userID)
	if err != nil {
		return 0, err
	}

	return driveCapacity(policies["driveCapacityMb"]), nil
}

// Exists reports whether the account has a file with the given hash.
//
// The rules are the ones of the upstream drive/files/check-existence endpoint.
func (s *Service) Exists(ctx context.Context, hash, userID string) (bool, error) {
	exists, err := s.queries.DriveFileExists(ctx, sqlc.DriveFileExistsParams{
		MD5:    hash,
		UserID: userID,
	})
	if err != nil {
		return false, fmt.Errorf("drive: look up the file: %w", err)
	}
	return exists, nil
}

// FindFolder returns the folder of the account with the given identifier.
//
// It returns nil when there is no such folder.
func (s *Service) FindFolder(ctx context.Context, id, userID string) (*sqlc.DriveFolder, error) {
	folder, err := s.queries.DriveFolderOfIDAndUser(ctx, sqlc.DriveFolderOfIDAndUserParams{
		ID:     id,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("drive: look up the folder: %w", err)
	}
	return &folder, nil
}

// FindFolders returns the folders of the account with the given name.
//
// The rules are the ones of the upstream drive/folders/find endpoint.
func (s *Service) FindFolders(ctx context.Context, name, userID string, parentID *string) ([]*sqlc.DriveFolder, error) {
	folders, err := s.queries.DriveFoldersOfName(ctx, sqlc.DriveFoldersOfNameParams{
		Name:     name,
		UserID:   userID,
		ParentID: parentID,
	})
	if err != nil {
		return nil, fmt.Errorf("drive: read the folders: %w", err)
	}

	out := make([]*sqlc.DriveFolder, 0, len(folders))
	for i := range folders {
		out = append(out, &folders[i])
	}
	return out, nil
}

// ListFolders returns the folders of the account.
//
// The rules are the ones of the upstream drive/folders endpoint, and the
// pagination is the one of the upstream QueryService.makePaginationQuery.
func (s *Service) ListFolders(ctx context.Context, userID string, opts ListOptions) ([]*sqlc.DriveFolder, error) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	folders, err := s.queries.DriveFoldersOfUser(ctx, sqlc.DriveFoldersOfUserParams{
		UserID:      userID,
		EveryFolder: opts.EveryFolder,
		ParentID:    opts.FolderID,
		SinceID:     bounds.SinceID,
		UntilID:     bounds.UntilID,
		Ascending:   bounds.Ascending,
		Limit:       int32(opts.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("drive: read the folders: %w", err)
	}

	out := make([]*sqlc.DriveFolder, 0, len(folders))
	for i := range folders {
		out = append(out, &folders[i])
	}
	return out, nil
}

// CreateFolder adds a folder to the drive of an account.
//
// The rules are the ones of the upstream drive/folders/create endpoint.
func (s *Service) CreateFolder(ctx context.Context, userID, name string, parentID *string) (*sqlc.DriveFolder, error) {
	if parentID != nil {
		parent, err := s.FindFolder(ctx, *parentID, userID)
		if err != nil {
			return nil, err
		}
		if parent == nil {
			return nil, ErrNoSuchFolder
		}
		parentID = &parent.ID
	}

	folder := &sqlc.DriveFolder{
		ID:       mid.AID(time.Now()),
		Name:     name,
		UserID:   &userID,
		ParentID: parentID,
	}

	if err := s.queries.DriveFolderCreate(ctx, sqlc.DriveFolderCreateParams{
		ID:       folder.ID,
		Name:     folder.Name,
		UserID:   folder.UserID,
		ParentID: folder.ParentID,
	}); err != nil {
		return nil, fmt.Errorf("drive: write the folder: %w", err)
	}

	if packed, err := s.PackFolder(ctx, folder, false); err == nil {
		publishFolderCreated(folder, packed)
	}

	return folder, nil
}

// UpdateFolder changes the name and the parent of a folder.
//
// The rules are the ones of the upstream drive/folders/update endpoint: a
// folder may not hold itself, and the folders may not be nested in a circle.
func (s *Service) UpdateFolder(ctx context.Context, folder *sqlc.DriveFolder, name *string, parentID *string, setParent bool) error {
	if name != nil {
		folder.Name = *name
	}

	if setParent {
		if parentID != nil {
			if *parentID == folder.ID {
				return ErrRecursiveNesting
			}

			parent, err := s.FindFolder(ctx, *parentID, deref(folder.UserID))
			if err != nil {
				return err
			}
			if parent == nil {
				return ErrNoSuchFolder
			}

			circle, err := s.hasCircle(ctx, parent.ParentID, folder.ID)
			if err != nil {
				return err
			}
			if circle {
				return ErrRecursiveNesting
			}

			folder.ParentID = &parent.ID
		} else {
			folder.ParentID = nil
		}
	}

	if err := s.queries.DriveFolderUpdate(ctx, sqlc.DriveFolderUpdateParams{
		ID:       folder.ID,
		Name:     folder.Name,
		ParentID: folder.ParentID,
	}); err != nil {
		return fmt.Errorf("drive: update the folder: %w", err)
	}

	if packed, err := s.PackFolder(ctx, folder, false); err == nil {
		publishFolderUpdated(folder, packed)
	}

	return nil
}

// hasCircle reports whether the folder is one of the ancestors of the folder.
//
// The rules are the ones of the upstream drive/folders/update endpoint.
func (s *Service) hasCircle(ctx context.Context, folderID *string, target string) (bool, error) {
	if folderID == nil {
		return false, nil
	}

	parent, err := s.queries.DriveFolderParent(ctx, *folderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("drive: read the folders: %w", err)
	}

	if parent.ID == target {
		return true, nil
	}
	if parent.ParentID == nil {
		return false, nil
	}
	return s.hasCircle(ctx, parent.ParentID, target)
}

// DeleteFolder throws a folder away.
//
// The rules are the ones of the upstream drive/folders/delete endpoint: a
// folder that holds files or folders may not be thrown away.
func (s *Service) DeleteFolder(ctx context.Context, folder *sqlc.DriveFolder) error {
	folders, files, err := s.Counts(ctx, folder.ID)
	if err != nil {
		return err
	}
	if folders != 0 || files != 0 {
		return ErrHasChildFilesOrFolders
	}

	if err := s.queries.DriveFolderDelete(ctx, folder.ID); err != nil {
		return fmt.Errorf("drive: delete the folder: %w", err)
	}

	publishFolderDeleted(folder)

	return nil
}

// Counts returns the number of the folders and of the files a folder holds.
//
// The rules are the ones of the upstream DriveFolderEntityService.
func (s *Service) Counts(ctx context.Context, folderID string) (int, int, error) {
	folders, err := s.queries.DriveFolderChildCount(ctx, folderID)
	if err != nil {
		return 0, 0, fmt.Errorf("drive: count the folders: %w", err)
	}

	files, err := s.queries.DriveFileChildCount(ctx, folderID)
	if err != nil {
		return 0, 0, fmt.Errorf("drive: count the files: %w", err)
	}

	return int(folders), int(files), nil
}

// PackFolder renders a folder in the packed form that the API returns.
//
// The rules are the ones of the upstream DriveFolderEntityService: the counts
// and the parent of the folder are only in the detailed form.
func (s *Service) PackFolder(ctx context.Context, folder *sqlc.DriveFolder, detail bool) (map[string]any, error) {
	if folder == nil {
		return nil, fmt.Errorf("drive: cannot pack a missing folder")
	}

	createdAt, err := mid.ParseAID(folder.ID)
	if err != nil {
		return nil, fmt.Errorf("drive: read the creation time: %w", err)
	}

	out := map[string]any{
		"id":        folder.ID,
		"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"name":      folder.Name,
		"parentId":  folder.ParentID,
	}

	if !detail {
		return out, nil
	}

	folders, files, err := s.Counts(ctx, folder.ID)
	if err != nil {
		return nil, err
	}

	out["foldersCount"] = folders
	out["filesCount"] = files

	if folder.ParentID != nil {
		parent, err := s.FindFolderByID(ctx, *folder.ParentID)
		if err != nil {
			return nil, err
		}
		if parent != nil {
			packed, err := s.PackFolder(ctx, parent, true)
			if err != nil {
				return nil, err
			}
			out["parent"] = packed
		}
	}

	return out, nil
}

// FindFolderByID returns the folder with the given identifier.
//
// It returns nil when there is no such folder.
//
// The rules are the ones of the upstream drive/folders/show endpoint, which
// looks the folder up by its identifier alone.
func (s *Service) FindFolderByID(ctx context.Context, id string) (*sqlc.DriveFolder, error) {
	folder, err := s.queries.DriveFolderOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("drive: look up the folder: %w", err)
	}
	return &folder, nil
}

// ValidateFileName reports whether the name of a file may be used.
//
// The rules are the ones of the upstream DriveFileEntityService.validateFileName.
func ValidateFileName(name string) bool {
	return strings.TrimSpace(name) != "" &&
		len(name) <= 200 &&
		!strings.Contains(name, `\`) &&
		!strings.Contains(name, "/") &&
		!strings.Contains(name, "..")
}

// fileInfo holds what the port knows about the contents of a file.
type fileInfo struct {
	// md5 is the hash of the contents.
	md5 string
	// sha256 is the collision-resistant hash of the contents, in lowercase hex.
	sha256 string
	// mime is the kind of the contents.
	mime string
	// ext is the extension of the kind of the contents.
	ext string
	// size is the number of the bytes the contents hold.
	size int64
	// properties holds the size of an image.
	properties []byte
	// blurhash holds the hash of the picture of an image.
	blurhash *string
	// sensitive tells whether the service of the instance holds the picture of
	// the file sensitive.
	sensitive bool
	// porn tells whether the service of the instance holds the picture of the
	// file porn.
	porn bool
	// forced tells whether the file is marked as sensitive whatever the caller
	// says.
	forced           bool
	picture          image.Image
	releaseImageSlot func()
}

// readInfo reads what the port knows about the contents of a file.
//
// The rules are the ones of the upstream FileInfoService: the hash and the
// size of the contents are read, and the kind of the contents is looked at.
// The name of the file is the name the caller gives it, and the upstream
// FileInfoService looks at it when the kind of the contents is not known.
//
// The account is the account the file belongs to, and the instance holds the
// settings of the instance. The upstream FileInfoService asks the service of
// the instance about the pictures of the files of the accounts.
func (s *Service) readInfo(ctx context.Context, path string, name string, user *sqlc.User, instance *meta.Meta) (*fileInfo, error) {
	return s.readInfoWithDigests(ctx, path, name, user, instance, nil)
}

func (s *Service) readInfoWithDigests(ctx context.Context, path string, name string, user *sqlc.User, instance *meta.Meta, known *ContentDigests) (*fileInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("drive: open the file: %w", err)
	}
	defer file.Close()

	hash := md5.New()
	shaHash := sha256.New()
	size := int64(0)
	head := make([]byte, headSize)
	read := int64(0)
	if known != nil {
		info, err := file.Stat()
		if err != nil {
			return nil, fmt.Errorf("drive: inspect the file: %w", err)
		}
		size = info.Size()
		if size > math.MaxInt32 {
			return nil, ErrMaxFileSizeExceeded
		}
		n, err := io.ReadFull(file, head)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("drive: read the file header: %w", err)
		}
		read = int64(n)
	} else {
		buffer := make([]byte, 32*1024)
		for {
			n, err := file.Read(buffer)
			if n > 0 {
				hash.Write(buffer[:n])
				shaHash.Write(buffer[:n])
				size += int64(n)
				if read < int64(len(head)) {
					copied := copy(head[read:], buffer[:n])
					read += int64(copied)
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("drive: read the file: %w", err)
			}
		}
		if size > math.MaxInt32 {
			return nil, ErrMaxFileSizeExceeded
		}
	}

	// The kinds of the contents that hide in the middle of the file are
	// looked for in the file itself.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("drive: read the file: %w", err)
	}

	mime, ext := detectType(path, file, head[:read], size)

	// A file of a video container that holds no video track is an audio
	// file, and the upstream FileInfoService tells the two apart with
	// ffprobe. The port keeps the kind of the contents when it cannot ask,
	// because a file of a wrong kind is better than a file that is refused.
	if strings.HasPrefix(mime, "video/") || mime == "application/ogg" {
		if !videoproc.HasVideoTrack(ctx, path) {
			if mime == "video/mp4" {
				mime, ext = "audio/mp4", "m4a"
			} else {
				mime = "audio/" + strings.SplitN(mime, "/", 2)[1]
			}
		}
	}

	// The upstream FileInfoService looks at the name of the file when the
	// kind of the contents is not known, and it knows the documents of the
	// text by their name.
	if mime == octetStream && name != "" {
		switch extensionOfName(name) {
		case "txt":
			mime = "text/plain"
			ext = "txt"
		case "csv":
			mime = "text/csv"
			ext = "csv"
		case "json":
			mime = "application/json"
			ext = "json"
		}
	}

	// The upstream FileInfoService reads the size of the pictures, and a
	// picture whose size it cannot read is a file of a kind that nothing is
	// known of.
	width, height := 0, 0
	var orientation *int

	if isPictureKind(mime) {
		found, ok := imagesize.Of(mime, head[:read], file, size)
		switch {
		case !ok:
			// A picture whose size cannot be read is a file of a kind that
			// nothing is known of.
			mime = octetStream
		case found.Units == imagesize.UnitsPixel:
			width, height, orientation = found.Width, found.Height, found.Orientation

			// A picture that lies past the limit of the upstream backend is a
			// file of a kind that nothing is known of too.
			if width > maximumPictureSide || height > maximumPictureSide {
				mime = octetStream
			}
		}
	}

	properties, err := json.Marshal(pictureProperties(width, height, orientation))
	if err != nil {
		return nil, fmt.Errorf("drive: read the size of the picture: %w", err)
	}

	// The picture of the file is read once, and the hash of it and the guess of
	// the service of the instance about it are made out of it.
	picture, releaseImageProcessing, err := s.decodePictureForProcessing(ctx, path, mime)
	if err != nil {
		return nil, err
	}
	keepImageProcessing := false
	defer func() {
		if !keepImageProcessing && releaseImageProcessing != nil {
			releaseImageProcessing()
		}
	}()

	pictureHash, err := blurhashOf(picture)
	if err != nil {
		return nil, err
	}

	// The policies of the account that the file belongs to.
	var policies map[string]any
	if user != nil && s.policies != nil {
		policies, err = s.policies.Policies(ctx, user.ID)
		if err != nil {
			return nil, err
		}
	}

	sensitive, porn, forced, err := s.detectSensitive(ctx, path, mime, orientation, picture, user, instance, policies)
	if err != nil {
		return nil, err
	}

	md5Digest := hex.EncodeToString(hash.Sum(nil))
	sha256Digest := hex.EncodeToString(shaHash.Sum(nil))
	if known != nil {
		if known.Size != size || !validHexDigest(known.MD5, md5.Size) || !validHexDigest(known.SHA256, sha256.Size) {
			return nil, ErrUploadDigestMismatch
		}
		md5Digest, sha256Digest = known.MD5, known.SHA256
	}

	info := &fileInfo{
		md5:              md5Digest,
		sha256:           sha256Digest,
		mime:             mime,
		ext:              ext,
		size:             size,
		properties:       properties,
		blurhash:         pictureHash,
		sensitive:        sensitive,
		porn:             porn,
		forced:           forced,
		picture:          picture,
		releaseImageSlot: releaseImageProcessing,
	}
	keepImageProcessing = true
	return info, nil
}

func (s *Service) decodePictureForProcessing(ctx context.Context, path, mime string) (image.Image, func(), error) {
	if !strings.HasPrefix(mime, "image/") {
		return nil, nil, nil
	}
	release, ok := s.acquireImageProcessing(ctx)
	if !ok {
		return nil, nil, ctx.Err()
	}
	picture := decodePicture(path)
	if picture == nil {
		release()
		return nil, nil, nil
	}
	return picture, release, nil
}

func (s *Service) acquireImageProcessing(ctx context.Context) (func(), bool) {
	if s.imageSlots == nil {
		return func() {}, true
	}
	if err := ctx.Err(); err != nil {
		return nil, false
	}
	select {
	case s.imageSlots <- struct{}{}:
		return func() { <-s.imageSlots }, true
	case <-ctx.Done():
		return nil, false
	}
}

func (info *fileInfo) releaseImageProcessing() {
	if info == nil {
		return
	}
	info.picture = nil
	if info.releaseImageSlot != nil {
		info.releaseImageSlot()
		info.releaseImageSlot = nil
	}
}

// The number of the parts of the hash of a picture.
//
// The rules are the ones of the upstream backend, which counts five parts on
// each of the axes of the hash.
const blurhashParts = 5

// blurhashOf computes the hash of the picture of a file.
//
// The rules are the ones of the upstream FileInfoService, which computes the
// hash of the pictures of the drive with the library of the blurhash. The port
// computes it with a library of its own, which scales the picture the same way
// and counts the same parts.
//
// A file that holds no picture the port knows holds no hash. The upstream
// backend computes the hash of the pictures of the formats it knows and the
// port does not, which are the pictures of AVIF and the pictures of SVG.
func blurhashOf(picture image.Image) (*string, error) {
	if picture == nil {
		// A file that holds no picture holds no hash.
		return nil, nil
	}

	hash, err := blurhash.EncodeImage(picture, blurhashParts, blurhashParts)
	if err != nil {
		return nil, fmt.Errorf("drive: compute the hash of the picture: %w", err)
	}

	return &hash, nil
}

// decodePicture reads the picture of a file.
//
// It returns nothing when the file holds no picture the port knows.
func decodePicture(path string) image.Image {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err != nil || !withinImageProcessingLimit(config.Width, config.Height) {
		return nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil
	}

	picture, _, err := image.Decode(file)
	if err != nil {
		return nil
	}

	return picture
}

func withinImageProcessingLimit(width, height int) bool {
	return width > 0 && height > 0 && int64(width) <= maxImageProcessingPixels/int64(height)
}

// pictureProperties returns the properties of a file of a picture.
//
// The rules are the ones of the upstream DriveService, which writes the size of
// a picture into the properties of its file, and the way the picture is turned
// around when the picture tells of it.
//
// A file that holds no picture, or a picture of a size of no pixels, holds the
// empty properties.
func pictureProperties(width, height int, orientation *int) map[string]any {
	properties := map[string]any{}

	if width > 0 {
		properties["width"] = width
		properties["height"] = height
	}

	if orientation != nil {
		properties["orientation"] = *orientation
	}

	return properties
}

// isPictureKind reports whether the kind of the contents is one of the kinds
// whose size the upstream FileInfoService reads.
//
// The rules are the ones of the upstream FileInfoService, which reads the size
// of the pictures of the PNG, of the GIF, of the JPEG, of the WebP, of the AVIF,
// of the APNG, of the BMP, of the TIFF, of the SVG and of the photo of the photo
// shop.
//
// The icon of the Windows is no picture of them, and the upstream backend does
// not read its size.
func isPictureKind(kind string) bool {
	switch kind {
	case "image/png", "image/gif", "image/jpeg", "image/webp", "image/avif",
		"image/apng", "image/bmp", "image/tiff", "image/svg+xml",
		"image/vnd.adobe.photoshop":
		return true
	}

	return false
}

// detectType returns the kind of the contents and the extension of it.
//
// The rules are the ones of the upstream FileInfoService, which uses the
// library of the kinds of the files of Node, and which knows the pictures of
// the SVG apart from the other documents of the XML.
//
// The rules of the upstream FileInfoService that turn the movies that hold no
// picture into the sounds are not the rules of the port yet.
func detectType(path string, file *os.File, head []byte, size int64) (string, string) {
	// A file that holds nothing is a file of the kind that nothing is known
	// of.
	if size == 0 {
		return octetStream, ""
	}

	found, ok := filetype.Detect(head, file, size)
	if ok {
		// A document of the XML may be a picture of the SVG.
		if found.Mime == "application/xml" && isSVG(path, head, size) {
			return svgMime, svgExt
		}

		return fixMime(found.Mime), found.Ext
	}

	// A file of a kind that nothing is known of may be a picture of the SVG.
	if isSVG(path, head, size) {
		return svgMime, svgExt
	}

	return octetStream, ""
}

// fixMime returns the name of the kind of the contents of a file.
//
// The rules are the ones of the upstream FileInfoService, which names the
// kinds of the sounds of the flac and of the wave the way the web does.
func fixMime(mime string) string {
	switch mime {
	case "audio/x-flac":
		return "audio/flac"
	case "audio/vnd.wave":
		return "audio/wav"
	}

	return mime
}

// isSVG reports whether the contents of a file hold a picture of the SVG.
//
// The rules are the ones of the upstream FileInfoService, which reads the
// contents of the file only when the file is not too big, and which asks the
// library of the SVG of Node whether they hold a picture of the SVG.
//
// The size and the beginning of the file are known to the caller. A file past
// the limit is refused before it is read, and a file whose beginning cannot
// open an XML document is refused too, so an ordinary binary file is never
// read a second time.
func isSVG(path string, head []byte, size int64) bool {
	if size > maximumSVGSize || !couldBeSVG(head) {
		return false
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	if len(contents) > maximumSVGSize {
		return false
	}

	return filetype.IsSVG(contents)
}

// couldBeSVG reports whether the beginning of a file can open an XML document.
//
// A document of the XML starts with a byte order mark, white space, a comment,
// a declaration or the root element, and every one of them starts with '<'.
func couldBeSVG(head []byte) bool {
	head = bytes.TrimPrefix(head, []byte{0xEF, 0xBB, 0xBF})
	for _, b := range head {
		switch b {
		case ' ', '\t', '\r', '\n':
			continue
		case '<':
			return true
		default:
			return false
		}
	}
	return false
}

// The names of the kinds of the contents that the port names itself.
const (
	// octetStream is the kind of the contents that nothing is known of.
	octetStream = "application/octet-stream"
	// svgMime is the kind of the contents of a picture of the SVG.
	svgMime = "image/svg+xml"
	// svgExt is the extension of a file of a picture of the SVG.
	svgExt = "svg"
	// maximumSVGSize is the number of the bytes of a file of a picture of the
	// SVG that the port reads.
	maximumSVGSize = 1024 * 1024
	// headSize is the number of the bytes of the beginning of a file that the
	// port looks at to know the kind of the contents of it.
	headSize = 64 * 1024
	// maximumPictureSide is the number of the pixels of the side of a picture
	// that lies past the limit of the upstream backend.
	//
	// The rules are the ones of the upstream FileInfoService, which turns a
	// picture that lies past the limit into a file of a kind that nothing is
	// known of.
	maximumPictureSide = 16383
)

// extensionOfName returns the extension of a name of a file.
//
// The rules are the ones of the upstream FileInfoService, which takes the
// part of the name that lies behind the last dot of it.
func extensionOfName(name string) string {
	index := strings.LastIndex(name, ".")
	if index < 0 {
		return name
	}
	return name[index+1:]
}

// allowedType reports whether the account may upload a file of that kind.
//
// The rules are the ones of the upstream DriveService.addFile.
func allowedType(policies any, mime string) bool {
	list, ok := policies.([]any)
	if !ok {
		return true
	}

	for _, item := range list {
		text, ok := item.(string)
		if !ok {
			continue
		}
		if text == "*" || text == "*/*" {
			return true
		}
		if strings.HasSuffix(text, "/*") {
			if strings.HasPrefix(mime, strings.TrimSuffix(text, "*")) {
				return true
			}
			continue
		}
		if text == mime {
			return true
		}
	}

	return false
}

// maxFileSize returns the number of the bytes a file of an account may hold.
//
// The rules are the ones of the upstream DriveService.addFile.
func maxFileSize(policies any) int64 {
	switch value := policies.(type) {
	case float64:
		return int64(value) * 1024 * 1024
	case int:
		return int64(value) * 1024 * 1024
	case int64:
		return value * 1024 * 1024
	default:
		return 0
	}
}

// driveCapacity returns the number of the bytes the drive of an account holds.
//
// The rules are the ones of the upstream DriveService.addFile.
func driveCapacity(policies any) int64 {
	switch value := policies.(type) {
	case float64:
		return int64(value) * 1024 * 1024
	case int:
		return int64(value) * 1024 * 1024
	case int64:
		return value * 1024 * 1024
	default:
		return 0
	}
}

// deref returns the value of a pointer, or an empty string.
func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
