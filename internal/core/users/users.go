/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package users holds the rules of the endpoints of the accounts of the
// instance.
//
// The rules come from the upstream endpoints of the users that are left
// (packages/backend/src/server/api/endpoints/users), from the upstream
// QueryService and from the upstream AbuseReportService.
package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"

	"github.com/jackc/pgx/v5"
)

// The errors of the domain of the users.
var (
	// ErrNoSuchUser is returned when there is no such user.
	ErrNoSuchUser = errors.New("users: no such user")
	// ErrCannotReportYourself is returned when the caller reports the
	// account of the caller.
	ErrCannotReportYourself = errors.New("users: cannot report yourself")
	// ErrCannotReportAdmin is returned when the caller reports an account
	// that holds the administrator role.
	ErrCannotReportAdmin = errors.New("users: cannot report the admin")
)

// Service holds the rules of the endpoints of the accounts of the instance.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	users   *user.Service
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		users:   user.NewService(pool, queries, cfg),
	}
}

// Achievements returns the achievements of an account.
//
// The rules are the ones of the upstream users/achievements endpoint: the list
// is the one the profile of the account holds.
//
// The upstream implementation looks the profile up with a method that throws
// when there is none, which its framework answers with an internal error.
func (s *Service) Achievements(ctx context.Context, userID string) ([]any, error) {
	raw, err := s.queries.UserProfileAchievements(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("users: read the achievements: %w", err)
	}

	out := []any{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("users: read the achievements: %w", err)
	}
	return out, nil
}

// Recommendation returns the accounts the caller may be interested in.
//
// The rules are the ones of the upstream users/recommendation endpoint: the
// list holds the local accounts that are not locked, that are explorable, that
// were active in the last seven days, that the caller does not follow yet and
// that the caller neither muted nor blocked, and the accounts that blocked the
// caller are left out as well.
//
// The upstream implementation adds the conditions of the notes to the list of
// the accounts, which its database rejects, so the port leaves the accounts
// that blocked the caller out and nothing else.
func (s *Service) Recommendation(ctx context.Context, me *sqlc.User, limit, offset int) ([]*sqlc.User, error) {
	rows, err := s.queries.UserRecommendation(ctx, sqlc.UserRecommendationParams{
		MeID:   me.ID,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("users: read the recommended accounts: %w", err)
	}

	out := make([]*sqlc.User, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// BirthdayRange holds a range of the days of the year.
//
// The rules are the ones of the upstream users/get-following-users-by-birthday
// endpoint.
type BirthdayRange struct {
	// Begin is the first day of the range.
	Begin *Birthday
	// End is the last day of the range.
	End *Birthday
}

// Birthday holds a day of the year.
type Birthday struct {
	// Month is the number of the month of the day.
	Month int
	// Day is the number of the day of the month.
	Day int
}

// BirthdayUser is an account of the list of the birthdays.
type BirthdayUser struct {
	// ID is the identifier of the account.
	ID string
	// Birthday is the day the account was born on, as the year it comes
	// next.
	Birthday string
	// User is the account.
	User *sqlc.User
}

// FollowingByBirthday returns the accounts the caller follows whose birthday
// falls in the given range.
//
// The rules are the ones of the upstream users/get-following-users-by-birthday
// endpoint: the day of the year is the number the month and the day make
// together, so that a range that starts after it ends wraps around the end of
// the year.
func (s *Service) FollowingByBirthday(ctx context.Context, me *sqlc.User, rng BirthdayRange, limit, offset int) ([]BirthdayUser, error) {
	begin := rng.Begin.Month*100 + rng.Begin.Day
	end := begin
	wraps := false

	if rng.Begin != nil && rng.End != nil {
		end = rng.End.Month*100 + rng.End.Day

		// The range of the last day of the year to the first day of the
		// year wraps around the end of the year.
		wraps = begin > end
	}

	type entry struct {
		id   string
		date int
	}

	entries := []entry{}

	// The two shapes of the range are two queries the compiler holds.
	if wraps {
		rows, err := s.queries.UserFollowingByBirthdayWrap(ctx, sqlc.UserFollowingByBirthdayWrapParams{
			MeID:   me.ID,
			Begin:  int16(begin),
			End:    int16(end),
			Limit:  int32(limit),
			Offset: int32(offset),
		})
		if err != nil {
			return nil, fmt.Errorf("users: read the birthdays: %w", err)
		}
		for _, r := range rows {
			entries = append(entries, entry{id: r.UserID, date: int(r.BirthdayDate)})
		}
	} else {
		rows, err := s.queries.UserFollowingByBirthday(ctx, sqlc.UserFollowingByBirthdayParams{
			MeID:   me.ID,
			Begin:  int16(begin),
			End:    int16(end),
			Limit:  int32(limit),
			Offset: int32(offset),
		})
		if err != nil {
			return nil, fmt.Errorf("users: read the birthdays: %w", err)
		}
		for _, r := range rows {
			entries = append(entries, entry{id: r.UserID, date: int(r.BirthdayDate)})
		}
	}

	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.id)
	}
	accounts, err := s.users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := map[string]*sqlc.User{}
	for _, account := range accounts {
		byID[account.ID] = account
	}

	out := []BirthdayUser{}
	for _, e := range entries {
		account, ok := byID[e.id]
		if !ok {
			// The upstream implementation leaves the accounts it cannot pack
			// out of the list.
			continue
		}
		out = append(out, BirthdayUser{
			ID:       e.id,
			Birthday: nextBirthday(e.date),
			User:     account,
		})
	}
	return out, nil
}

// nextBirthday returns the day of the year as the year it comes next.
//
// The rules are the ones of the upstream users/get-following-users-by-birthday
// endpoint: the day of the year is the number the month and the day make
// together, and the year is the one of today, unless the day has passed
// already.
func nextBirthday(date int) string {
	month := date / 100
	day := date % 100

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	moment := time.Date(now.Year(), time.Month(month), day, 0, 0, 0, 0, now.Location())
	if moment.Before(today) {
		moment = time.Date(now.Year()+1, time.Month(month), day, 0, 0, 0, 0, now.Location())
	}

	return fmt.Sprintf("%04d-%02d-%02d", moment.Year(), int(moment.Month()), moment.Day())
}

// ReplyTarget is an account of the list of the accounts an account replies to.
type ReplyTarget struct {
	// User is the account.
	User *sqlc.User
	// Weight tells how often the account was replied to, against the
	// account that was replied to the most.
	Weight float64
}

// FrequentlyRepliedUsers returns the accounts an account replies to the most.
//
// The rules are the ones of the upstream users/get-frequently-replied-users
// endpoint: the list holds the authors of the notes the account replied to in
// its thousand latest notes, and the weight of an account tells how often it
// was replied to, against the account that was replied to the most.
func (s *Service) FrequentlyRepliedUsers(ctx context.Context, target *sqlc.User, me *sqlc.User, limit int) ([]ReplyTarget, error) {
	notes, err := s.recentReplies(ctx, target, me)
	if err != nil {
		return nil, err
	}
	if len(notes) == 0 {
		return []ReplyTarget{}, nil
	}

	replyIDs := make([]string, 0, len(notes))
	for _, note := range notes {
		if note.ReplyID != nil {
			replyIDs = append(replyIDs, *note.ReplyID)
		}
	}
	if len(replyIDs) == 0 {
		return []ReplyTarget{}, nil
	}

	targets, err := s.replyTargets(ctx, replyIDs, me)
	if err != nil {
		return nil, err
	}

	counts := map[string]int{}
	peak := 0
	for _, id := range targets {
		counts[id]++
		if counts[id] > peak {
			peak = counts[id]
		}
	}

	ordered := make([]string, 0, len(counts))
	for id := range counts {
		ordered = append(ordered, id)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if counts[ordered[i]] != counts[ordered[j]] {
			return counts[ordered[i]] > counts[ordered[j]]
		}
		return ordered[i] < ordered[j]
	})
	if len(ordered) > limit {
		ordered = ordered[:limit]
	}

	accounts, err := s.users.FindByIDs(ctx, ordered)
	if err != nil {
		return nil, err
	}
	byID := map[string]*sqlc.User{}
	for _, account := range accounts {
		byID[account.ID] = account
	}

	out := []ReplyTarget{}
	for _, id := range ordered {
		account, ok := byID[id]
		if !ok {
			continue
		}
		out = append(out, ReplyTarget{
			User:   account,
			Weight: float64(counts[id]) / float64(peak),
		})
	}
	return out, nil
}

// recentReplies returns the latest replies of an account.
//
// The rules are the ones of the upstream users/get-frequently-replied-users
// endpoint: the list holds a thousand notes at most, and the notes the caller
// may not see are left out, unless the caller is the author of the notes.
func (s *Service) recentReplies(ctx context.Context, target *sqlc.User, me *sqlc.User) ([]*sqlc.Note, error) {
	meID, ugcNone, err := s.visibilityOf(ctx, me)
	if err != nil {
		return nil, err
	}

	rows, err := s.queries.UserRecentReplies(ctx, sqlc.UserRecentRepliesParams{
		UserID:  target.ID,
		MeID:    meID,
		UgcNone: ugcNone,
	})
	if err != nil {
		return nil, fmt.Errorf("users: read the replies: %w", err)
	}

	out := make([]*sqlc.Note, 0, len(rows))
	for _, row := range rows {
		out = append(out, &sqlc.Note{ID: row.ID, ReplyID: row.ReplyID})
	}
	return out, nil
}

// visibilityOf lays the caller out for the queries that fold the visibility
// of the notes into themselves.
//
// A visitor is named by an empty identifier, and the instance decides whether
// a visitor sees anything at all; the answer of the instance is read here
// rather than for every note.
func (s *Service) visibilityOf(ctx context.Context, me *sqlc.User) (*string, bool, error) {
	if me != nil {
		return &me.ID, false, nil
	}
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, false, err
	}
	return nil, instance.UGCVisibilityForVisitor == "none", nil
}

// replyTargets returns the notes the given notes are replies to.
//
// The rules are the ones of the upstream users/get-frequently-replied-users
// endpoint: the notes the caller may not see are left out.
func (s *Service) replyTargets(ctx context.Context, ids []string, me *sqlc.User) ([]string, error) {
	meID, ugcNone, err := s.visibilityOf(ctx, me)
	if err != nil {
		return nil, err
	}

	out, err := s.queries.UserReplyTargets(ctx, sqlc.UserReplyTargetsParams{
		IDs:     ids,
		MeID:    meID,
		UgcNone: ugcNone,
	})
	if err != nil {
		return nil, fmt.Errorf("users: read the replies: %w", err)
	}
	return out, nil
}

// ReportAbuse records a report of an account.
//
// The rules are the ones of the upstream users/report-abuse endpoint: an
// account may not report itself, and it may not report an account that holds
// the administrator role.
//
// It returns the report that was written, so that the caller may tell the
// webhooks of the system about it.
func (s *Service) ReportAbuse(ctx context.Context, me *sqlc.User, target *sqlc.User, comment string) (*sqlc.AbuseUserReport, error) {
	if err := s.reportable(ctx, me, target); err != nil {
		return nil, err
	}

	id := mid.AID(time.Now())

	// The upstream backend writes the instance of the reported account and
	// the instance of the account that made the report into the row, so
	// that the administration may tell the reports of the accounts of the
	// other instances apart from the reports of the accounts of this one.
	//
	// Source: packages/backend/src/core/AbuseReportService.ts
	if err := s.queries.AbuseReportCreate(ctx, sqlc.AbuseReportCreateParams{
		ID:             id,
		TargetUserID:   target.ID,
		TargetUserHost: target.Host,
		ReporterID:     me.ID,
		ReporterHost:   me.Host,
		Comment:        comment,
	}); err != nil {
		return nil, fmt.Errorf("users: write the report: %w", err)
	}

	return &sqlc.AbuseUserReport{
		ID:             id,
		TargetUserID:   target.ID,
		TargetUserHost: target.Host,
		ReporterID:     me.ID,
		ReporterHost:   me.Host,
		Comment:        comment,
	}, nil
}

// ReportAbuseOnTx records a report of an account on the transaction the
// caller holds.
//
// The layer of the network keeps the fields of its own report beside the
// report of the instance, and a report that is there while its fields are not
// is a report the administration reads half of: the two rows are written on
// one transaction, and the caller of the layer opens it.
func (s *Service) ReportAbuseOnTx(ctx context.Context, tx pgx.Tx, me *sqlc.User, target *sqlc.User, comment string) (*sqlc.AbuseUserReport, error) {
	if err := s.reportable(ctx, me, target); err != nil {
		return nil, err
	}

	id := mid.AID(time.Now())

	if err := s.queries.WithTx(tx).AbuseReportCreate(ctx, sqlc.AbuseReportCreateParams{
		ID:             id,
		TargetUserID:   target.ID,
		TargetUserHost: target.Host,
		ReporterID:     me.ID,
		ReporterHost:   me.Host,
		Comment:        comment,
	}); err != nil {
		return nil, fmt.Errorf("users: write the report: %w", err)
	}

	return &sqlc.AbuseUserReport{
		ID:             id,
		TargetUserID:   target.ID,
		TargetUserHost: target.Host,
		ReporterID:     me.ID,
		ReporterHost:   me.Host,
		Comment:        comment,
	}, nil
}

// reportable tells whether the account that made the report may report the
// account it names.
func (s *Service) reportable(ctx context.Context, me *sqlc.User, target *sqlc.User) error {
	if target.ID == me.ID {
		return ErrCannotReportYourself
	}

	administrator, err := s.users.IsAdministrator(ctx, target.ID)
	if err != nil {
		return err
	}
	if administrator {
		return ErrCannotReportAdmin
	}
	return nil
}
