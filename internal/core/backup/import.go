/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/antenna"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/core/muting"
	"github.com/PaloMiku/miuno/internal/core/userlist"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// ImportOptions describes an import of the data of an account.
type ImportOptions struct {
	// User is the account the data belongs to.
	User *sqlc.User
	// Entity names the kind of the data to import.
	Entity string
	// FileID names the drive file to import.
	FileID string
	// Content holds the contents of the file.
	Content []byte
	// WithReplies tells whether the replies of the accounts are wanted.
	//
	// It is the setting of the endpoint, and it is the setting of the
	// accounts that the file does not name itself.
	WithReplies *bool
	// ListLimit is the number of lists the account may own.
	//
	// It is read from the role of the caller by the endpoint, because the
	// service has no role of its own. It is used by the import of the lists
	// alone; every other import leaves it out.
	ListLimit int
	// MemberLimit is the number of accounts a list may hold.
	//
	// It is used by the import of the lists alone, for the reason of
	// ListLimit: the members of a list are counted against the role of the
	// owner, and the role is read by the endpoint.
	MemberLimit int
	// AntennaLimit is the number of antennas the account may own.
	//
	// It is used by the import of the antennas alone, for the reason of
	// ListLimit.
	AntennaLimit int
}

// Import reads the data of an account out of a file.
//
// The rules are the ones of the upstream import endpoints: the import is put
// into the queue of the database and the worker reads the file, and an
// instance that runs no queue makes the import at once.
func (s *Service) Import(ctx context.Context, opts ImportOptions) error {
	if opts.User == nil {
		return errors.New("backup: the import has no owner")
	}
	if s.queue != nil {
		return s.enqueueImport(ctx, opts)
	}
	return s.ImportNow(ctx, opts)
}

// ImportNow reads the data of an account out of a file.
//
// The rules are the ones of the upstream import processors: every line of the
// file names an account, and the accounts of the other instances are left out.
func (s *Service) ImportNow(ctx context.Context, opts ImportOptions) error {
	switch opts.Entity {
	case ImportFollowing:
		return s.importFollowing(ctx, opts)
	case ImportBlocking:
		return s.importBlocking(ctx, opts)
	case ImportMuting:
		return s.importMuting(ctx, opts)
	case ImportUserList:
		return s.importUserLists(ctx, opts)
	case ImportAntenna:
		return s.importAntennas(ctx, opts)
	default:
		return fmt.Errorf("backup: unknown kind of import %q", opts.Entity)
	}
}

// importFollowing reads the accounts the account follows out of a file.
//
// The rules are the ones of the upstream ImportFollowingProcessorService: every
// line names an account and may tell whether the replies of it are wanted.
func (s *Service) importFollowing(ctx context.Context, opts ImportOptions) error {
	service := following.NewService(s.pool, s.queries, s.cfg)

	for _, line := range lines(opts.Content) {
		parts := strings.Split(line, ",")

		target, ok, err := s.target(ctx, opts.User, parts[0])
		if err != nil {
			return err
		}
		if !ok {
			continue
		}

		// The setting of the line wins over the setting of the endpoint.
		//
		// The upstream backend reads the settings from the third column on, so
		// the file that its own export writes is not read back. The port reads
		// them from the second column on, so that the file of an export may be
		// imported again.
		withReplies := opts.WithReplies
		if value, ok := pairOf(parts[1:], "withReplies"); ok {
			setting := value == "true"
			withReplies = &setting
		}

		exists, err := service.Exists(ctx, opts.User.ID, target.ID)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		if _, err := service.Follow(ctx, opts.User, target, following.FollowOptions{
			WithReplies: withReplies,
			Silent:      true,
		}); err != nil {
			// The upstream backend tells the error of a line in the log and
			// goes on with the next line.
			continue
		}
	}

	return nil
}

// importBlocking reads the accounts the account blocks out of a file.
//
// The rules are the ones of the upstream ImportBlockingProcessorService: every
// line names an account.
func (s *Service) importBlocking(ctx context.Context, opts ImportOptions) error {
	service := blocking.NewService(s.pool, s.queries, s.cfg)

	for _, line := range lines(opts.Content) {
		parts := strings.Split(line, ",")

		target, ok, err := s.target(ctx, opts.User, parts[0])
		if err != nil {
			return err
		}
		if !ok {
			continue
		}

		exists, err := service.Exists(ctx, opts.User.ID, target.ID)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		if err := service.Block(ctx, opts.User, target); err != nil {
			// The upstream backend tells the error of a line in the log and
			// goes on with the next line.
			continue
		}
	}

	return nil
}

// importMuting reads the accounts the account mutes out of a file.
//
// The rules are the ones of the upstream ImportMutingProcessorService: every
// line names an account.
func (s *Service) importMuting(ctx context.Context, opts ImportOptions) error {
	service := muting.NewService(s.pool, s.queries, s.cfg)

	for _, line := range lines(opts.Content) {
		parts := strings.Split(line, ",")

		target, ok, err := s.target(ctx, opts.User, parts[0])
		if err != nil {
			return err
		}
		if !ok {
			continue
		}

		exists, err := service.Exists(ctx, opts.User.ID, target.ID)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		if err := service.Mute(ctx, opts.User, target, nil); err != nil {
			// The upstream backend tells the error of a line in the log and
			// goes on with the next line.
			continue
		}
	}

	return nil
}

// importUserLists reads the lists of accounts of the account out of a file.
//
// The rules are the ones of the upstream ImportUserListsProcessorService: a
// line holds the name of the list, the account and the settings of the
// membership as key=value pairs. A list that is there is added to rather than
// made again, and a line that fails is told in the log and skipped, so that
// one account that cannot be resolved does not stop the file.
func (s *Service) importUserLists(ctx context.Context, opts ImportOptions) error {
	service := userlist.NewService(s.pool, s.queries, s.cfg)

	for _, line := range lines(opts.Content) {
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			continue
		}

		name := strings.TrimSpace(parts[0])
		if name == "" {
			continue
		}

		target, ok, err := s.target(ctx, opts.User, strings.TrimSpace(parts[1]))
		if err != nil {
			return err
		}
		if !ok {
			continue
		}

		withReplies := false
		if value, ok := pairOf(parts[2:], "withReplies"); ok {
			withReplies = value == "true"
		}

		list, err := service.Ensure(ctx, opts.User, name)
		if err != nil {
			return err
		}

		if err := service.Push(ctx, opts.User, list, target, withReplies, opts.MemberLimit); err != nil {
			// The upstream backend tells the error of a line in the log and
			// goes on with the next line.
			continue
		}
	}

	return nil
}

// target returns the account that the line of an import names.
//
// It reports false when the line names no account.
//
// The upstream backend looks the account of this instance up in the database
// of the instance, and it resolves the account of another instance with the
// service `RemoteUserResolveService` when the instance does not know it yet.
//
// Source: packages/backend/src/queue/processors/ImportBlockingProcessorService.ts
func (s *Service) target(ctx context.Context, owner *sqlc.User, acct string) (*sqlc.User, bool, error) {
	username, host := parseAcct(acct)
	if host == "" {
		// The upstream backend leaves the lines that name no account of
		// another instance out.
		return nil, false, nil
	}

	var target *sqlc.User
	if s.isLocalHost(host) {
		found, err := s.localAccount(ctx, username)
		if err != nil {
			return nil, false, err
		}
		target = found
	} else {
		if s.Resolver == nil {
			// The port resolves no account of another instance when it has
			// no resolver for them.
			return nil, false, nil
		}
		found, err := s.Resolver.Resolve(ctx, username, &host)
		if err != nil {
			// The upstream backend tells the failure of a line in the log
			// and goes on with the next line.
			return nil, false, nil
		}
		target = found
	}

	if target == nil {
		return nil, false, nil
	}
	if target.ID == owner.ID {
		// The upstream backend skips the caller itself.
		return nil, false, nil
	}

	return target, true, nil
}

// lines splits the contents of a file into its lines.
//
// The rules are the ones of the upstream import processors: the contents are
// trimmed and split at the line feeds.
func lines(content []byte) []string {
	text := strings.TrimSpace(string(content))
	if text == "" {
		return nil
	}

	out := strings.Split(text, "\n")
	for i, line := range out {
		out[i] = strings.TrimSuffix(line, "\r")
	}

	return out
}

// pairOf reads the value of a setting out of the columns of a line.
//
// The rules are the ones of the upstream import processors: every column that
// holds a `key=value` pair names a setting.
func pairOf(parts []string, key string) (string, bool) {
	for _, part := range parts {
		name, value, found := strings.Cut(part, "=")
		if !found {
			continue
		}
		if strings.TrimSpace(name) == key {
			return strings.TrimSpace(value), true
		}
	}

	return "", false
}

// antennaImport is one antenna of an import file.
//
// The fields are the ones the upstream exportedAntennaSchema names, and the
// two fields the export writes that an antenna of the port does not keep (the
// identifier of the list and the moment of the use of it) are left out, the way
// the upstream processor leaves them out of the schema.
type antennaImport struct {
	Name                           string     `json:"name"`
	Src                            string     `json:"src"`
	UserListAccts                  []string   `json:"userListAccts"`
	Keywords                       [][]string `json:"keywords"`
	ExcludeKeywords                [][]string `json:"excludeKeywords"`
	Users                          []string   `json:"users"`
	CaseSensitive                  bool       `json:"caseSensitive"`
	LocalOnly                      bool       `json:"localOnly"`
	ExcludeBots                    bool       `json:"excludeBots"`
	WithReplies                    bool       `json:"withReplies"`
	WithFile                       bool       `json:"withFile"`
	ExcludeNotesInSensitiveChannel bool       `json:"excludeNotesInSensitiveChannel"`
}

// importAntennas reads the antennas of the account out of a file.
//
// The rules are the ones of the upstream ImportAntennasProcessorService: an
// antenna of the file without a keyword is left out, an antenna that does not
// hold the fields of the schema is left out, and an antenna of a list of
// accounts watches the accounts of the list rather than the list itself,
// because the list of another instance is not there to watch. The antennas of
// the file have to fit in the antennas the role allows, which the endpoint
// counts before it hands the file over.
func (s *Service) importAntennas(ctx context.Context, opts ImportOptions) error {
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

	for i := range items {
		item := &items[i]
		if len(item.Keywords) == 0 || emptyGroup(item.Keywords[0]) {
			continue
		}
		if !item.valid() {
			continue
		}

		src := item.Src
		users := item.Users
		if src == antenna.SrcList && item.UserListAccts != nil {
			src = antenna.SrcUsers
			users = item.UserListAccts
		}

		_, err := s.antennas().Create(ctx, opts.User, antenna.Params{
			Name:                           item.Name,
			Src:                            src,
			Keywords:                       item.Keywords,
			ExcludeKeywords:                item.ExcludeKeywords,
			Users:                          withoutEmpty(users),
			CaseSensitive:                  item.CaseSensitive,
			LocalOnly:                      item.LocalOnly,
			ExcludeBots:                    item.ExcludeBots,
			WithReplies:                    item.WithReplies,
			WithFile:                       item.WithFile,
			ExcludeNotesInSensitiveChannel: item.ExcludeNotesInSensitiveChannel,
		}, opts.AntennaLimit)
		if errors.Is(err, antenna.ErrEmptyKeyword) {
			continue
		}
		if err != nil {
			return err
		}
	}

	return nil
}

// valid tells whether the antenna of a file holds the fields the schema names.
func (a *antennaImport) valid() bool {
	if a.Name == "" || len([]rune(a.Name)) > 100 {
		return false
	}
	switch a.Src {
	case antenna.SrcHome, antenna.SrcAll, antenna.SrcUsers, antenna.SrcList, antenna.SrcUsersBlacklist:
	default:
		return false
	}
	return a.Keywords != nil && a.ExcludeKeywords != nil && a.Users != nil
}

// emptyGroup tells whether a group of words holds no word.
func emptyGroup(group []string) bool {
	for _, word := range group {
		if word != "" {
			return false
		}
	}
	return true
}

// withoutEmpty leaves the empty names out of a list.
func withoutEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}
