/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/queue"
)

// The names of the jobs of the exports and of the imports in the queue of the
// database.
//
// The names are the ones the upstream QueueService puts into the queue, so
// that the queue of the two of them may be read by the same tools.
const (
	// JobExportFollowing exports the accounts the account follows.
	JobExportFollowing = "exportFollowing"
	// JobExportBlocking exports the accounts the account blocks.
	JobExportBlocking = "exportBlocking"
	// JobExportMuting exports the accounts the account mutes.
	JobExportMuting = "exportMuting"
	// JobExportNotes exports the notes of the account.
	JobExportNotes = "exportNotes"
	// JobExportFavorites exports the favorites of the account.
	JobExportFavorites = "exportFavorites"
	// JobExportUserLists exports the lists of accounts of the account.
	JobExportUserLists = "exportUserLists"
	// JobExportClips exports the clips of the account.
	JobExportClips = "exportClips"
	// JobExportAntennas exports the antennas of the account.
	JobExportAntennas = "exportAntennas"

	// JobImportFollowing imports the accounts the account follows.
	JobImportFollowing = "importFollowing"
	// JobImportBlocking imports the accounts the account blocks.
	JobImportBlocking = "importBlocking"
	// JobImportMuting imports the accounts the account mutes.
	JobImportMuting = "importMuting"
	// JobImportUserLists imports the lists of accounts of the account.
	JobImportUserLists = "importUserLists"
	// JobImportAntennas imports the antennas of the account.
	JobImportAntennas = "importAntennas"
)

// queueDB is the name of the queue of the database.
const queueDB = "db"

// thinUser is the account a job names.
type thinUser struct {
	ID string `json:"id"`
}

// userJobData is the work of the jobs that only name their account.
type userJobData struct {
	User thinUser `json:"user"`
}

// exportFollowingJobData is the work of the export of the accounts the
// account follows.
type exportFollowingJobData struct {
	User            thinUser `json:"user"`
	ExcludeMuting   bool     `json:"excludeMuting"`
	ExcludeInactive bool     `json:"excludeInactive"`
}

// importJobData is the work of the imports that read a file of the drive.
type importJobData struct {
	User        thinUser `json:"user"`
	FileID      string   `json:"fileId"`
	WithReplies *bool    `json:"withReplies,omitempty"`
}

// importAntennasJobData is the work of the import of the antennas.
type importAntennasJobData struct {
	User    thinUser        `json:"user"`
	Antenna json.RawMessage `json:"antenna"`
}

// IsJobName reports whether the name is the name of a job the backup service
// carries out.
func IsJobName(name string) bool {
	switch name {
	case JobExportFollowing, JobExportBlocking, JobExportMuting, JobExportNotes,
		JobExportFavorites, JobExportUserLists, JobExportClips, JobExportAntennas,
		JobImportFollowing, JobImportBlocking, JobImportMuting, JobImportUserLists,
		JobImportAntennas:
		return true
	}
	return false
}

// exportJobName returns the name of the job of an export of the kind of data.
func exportJobName(entity string) (string, bool) {
	switch entity {
	case EntityFollowing:
		return JobExportFollowing, true
	case EntityBlocking:
		return JobExportBlocking, true
	case EntityMuting:
		return JobExportMuting, true
	case EntityNote:
		return JobExportNotes, true
	case EntityFavorite:
		return JobExportFavorites, true
	case EntityUserList:
		return JobExportUserLists, true
	case EntityClip:
		return JobExportClips, true
	case EntityAntenna:
		return JobExportAntennas, true
	}
	return "", false
}

// importJobName returns the name of the job of an import of the kind of data.
func importJobName(entity string) (string, bool) {
	switch entity {
	case ImportFollowing:
		return JobImportFollowing, true
	case ImportBlocking:
		return JobImportBlocking, true
	case ImportMuting:
		return JobImportMuting, true
	case ImportUserList:
		return JobImportUserLists, true
	case ImportAntenna:
		return JobImportAntennas, true
	}
	return "", false
}

// enqueueExport puts the export of an account into the queue of the database.
func (s *Service) enqueueExport(ctx context.Context, opts ExportOptions) error {
	name, ok := exportJobName(opts.Entity)
	if !ok {
		return fmt.Errorf("backup: unknown kind of export %q", opts.Entity)
	}

	var data any = userJobData{User: thinUser{ID: opts.User.ID}}
	if opts.Entity == EntityFollowing {
		data = exportFollowingJobData{
			User:            thinUser{ID: opts.User.ID},
			ExcludeMuting:   opts.ExcludeMuting,
			ExcludeInactive: opts.ExcludeInactive,
		}
	}

	if _, err := s.queue.Add(ctx, queueDB, name, data, queue.Options{}); err != nil {
		return fmt.Errorf("backup: put the export into the queue: %w", err)
	}
	return nil
}

// enqueueImport puts the import of an account into the queue of the database.
func (s *Service) enqueueImport(ctx context.Context, opts ImportOptions) error {
	name, ok := importJobName(opts.Entity)
	if !ok {
		return fmt.Errorf("backup: unknown kind of import %q", opts.Entity)
	}

	var data any
	if opts.Entity == ImportAntenna {
		// The endpoint checks that the antennas of the file fit in the
		// antennas the role of the account allows, and the worker receives the
		// antennas themselves, the way the upstream backend hands them over.
		var items []antennaImport
		if err := json.Unmarshal(opts.Content, &items); err != nil {
			return fmt.Errorf("backup: read the antennas of the file: %w", err)
		}
		count, err := s.antennas().Count(ctx, opts.User.ID)
		if err != nil {
			return err
		}
		if count+int64(len(items)) >= int64(opts.AntennaLimit) {
			return ErrTooManyAntennas
		}
		data = importAntennasJobData{
			User:    thinUser{ID: opts.User.ID},
			Antenna: json.RawMessage(bytes.TrimSpace(opts.Content)),
		}
	} else {
		if opts.FileID == "" {
			return errors.New("backup: the import names no file")
		}
		job := importJobData{
			User:   thinUser{ID: opts.User.ID},
			FileID: opts.FileID,
		}
		if opts.Entity == ImportFollowing {
			job.WithReplies = opts.WithReplies
		}
		data = job
	}

	if _, err := s.queue.Add(ctx, queueDB, name, data, queue.Options{}); err != nil {
		return fmt.Errorf("backup: put the import into the queue: %w", err)
	}
	return nil
}

// HandleJob carries out one job of the exports or of the imports.
//
// The rules are the ones of the upstream processors of the queue of the
// database: the account of the job is read again, the file of an import is
// read out of the drive, and the work is done the way the export or the
// import of the instance does it.
func (s *Service) HandleJob(ctx context.Context, job *queue.Job) (string, error) {
	if job == nil {
		return "", errors.New("backup: the job is missing")
	}

	switch job.Name {
	case JobExportFollowing:
		return s.handleExport(ctx, job, EntityFollowing, true)
	case JobExportBlocking:
		return s.handleExport(ctx, job, EntityBlocking, false)
	case JobExportMuting:
		return s.handleExport(ctx, job, EntityMuting, false)
	case JobExportNotes:
		return s.handleExport(ctx, job, EntityNote, false)
	case JobExportFavorites:
		return s.handleExport(ctx, job, EntityFavorite, false)
	case JobExportUserLists:
		return s.handleExport(ctx, job, EntityUserList, false)
	case JobExportClips:
		return s.handleExport(ctx, job, EntityClip, false)
	case JobExportAntennas:
		return s.handleExport(ctx, job, EntityAntenna, false)
	case JobImportFollowing:
		return s.handleImport(ctx, job, ImportFollowing)
	case JobImportBlocking:
		return s.handleImport(ctx, job, ImportBlocking)
	case JobImportMuting:
		return s.handleImport(ctx, job, ImportMuting)
	case JobImportUserLists:
		return s.handleImport(ctx, job, ImportUserList)
	case JobImportAntennas:
		return s.handleImport(ctx, job, ImportAntenna)
	}

	return "", fmt.Errorf("backup: the job %q is not one of the jobs of the backup", job.Name)
}

// handleExport carries out the export of one kind of data.
func (s *Service) handleExport(ctx context.Context, job *queue.Job, entity string, following bool) (string, error) {
	var data exportFollowingJobData
	if following {
		if err := json.Unmarshal(job.Data, &data); err != nil {
			return "", fmt.Errorf("backup: read the work of the job: %w", err)
		}
	} else {
		var plain userJobData
		if err := json.Unmarshal(job.Data, &plain); err != nil {
			return "", fmt.Errorf("backup: read the work of the job: %w", err)
		}
		data.User = plain.User
	}
	if data.User.ID == "" {
		return "", errors.New("backup: the job names no account")
	}

	account, err := s.users().FindByID(ctx, data.User.ID)
	if err != nil {
		return "", fmt.Errorf("backup: read the account of the job: %w", err)
	}
	if account == nil {
		return "the account is already gone", nil
	}

	if _, err := s.ExportNow(ctx, ExportOptions{
		User:            account,
		Entity:          entity,
		ExcludeMuting:   data.ExcludeMuting,
		ExcludeInactive: data.ExcludeInactive,
	}); err != nil {
		return "", fmt.Errorf("backup: export the data of the account: %w", err)
	}
	return "the export is written", nil
}

// handleImport carries out the import of one kind of data.
func (s *Service) handleImport(ctx context.Context, job *queue.Job, entity string) (string, error) {
	var opts ImportOptions
	switch entity {
	case ImportAntenna:
		var data importAntennasJobData
		if err := json.Unmarshal(job.Data, &data); err != nil {
			return "", fmt.Errorf("backup: read the work of the job: %w", err)
		}
		if data.User.ID == "" {
			return "", errors.New("backup: the job names no account")
		}
		opts = ImportOptions{Entity: entity, Content: data.Antenna}
		if len(opts.Content) == 0 {
			return "", errors.New("backup: the job holds no antenna")
		}
		account, err := s.users().FindByID(ctx, data.User.ID)
		if err != nil {
			return "", fmt.Errorf("backup: read the account of the job: %w", err)
		}
		if account == nil {
			return "the account is already gone", nil
		}
		opts.User = account

	default:
		var data importJobData
		if err := json.Unmarshal(job.Data, &data); err != nil {
			return "", fmt.Errorf("backup: read the work of the job: %w", err)
		}
		if data.User.ID == "" {
			return "", errors.New("backup: the job names no account")
		}
		if data.FileID == "" {
			return "", errors.New("backup: the job names no file")
		}
		account, err := s.users().FindByID(ctx, data.User.ID)
		if err != nil {
			return "", fmt.Errorf("backup: read the account of the job: %w", err)
		}
		if account == nil {
			return "the account is already gone", nil
		}

		file, err := s.drive().FindFile(ctx, data.FileID)
		if err != nil {
			return "", fmt.Errorf("backup: read the file of the job: %w", err)
		}
		if file == nil || file.UserID == nil || *file.UserID != account.ID {
			return "the file of the job is gone", nil
		}
		if file.Size == 0 {
			return "the file of the job is empty", nil
		}
		content, err := s.drive().ReadOriginal(ctx, file, int64(file.Size))
		if err != nil {
			return "", fmt.Errorf("backup: read the contents of the file: %w", err)
		}

		opts = ImportOptions{
			User:        account,
			Entity:      entity,
			FileID:      data.FileID,
			Content:     content,
			WithReplies: data.WithReplies,
		}
	}

	policies, err := s.users().Policies(ctx, opts.User.ID)
	if err != nil {
		return "", fmt.Errorf("backup: read the policies of the account: %w", err)
	}
	opts.ListLimit = int(policyNumber(policies, "userListLimit"))
	opts.MemberLimit = int(policyNumber(policies, "userEachUserListsLimit"))
	opts.AntennaLimit = int(policyNumber(policies, "antennaLimit"))

	if err := s.ImportNow(ctx, opts); err != nil {
		return "", fmt.Errorf("backup: import the data of the account: %w", err)
	}
	return "the import is done", nil
}

// policyNumber reads a number out of the policies of an account.
func policyNumber(policies map[string]any, name string) float64 {
	switch value := policies[name].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int32:
		return float64(value)
	case int64:
		return float64(value)
	default:
		return 0
	}
}
