/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package systemqueue

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/announcement"
	"github.com/PaloMiku/miuno/internal/core/mail"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/reactionbuffering"
	"github.com/PaloMiku/miuno/internal/core/systemwebhook"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// BakeBufferedReactions writes the reactions that waited in the buffer down.
//
// The upstream backend buffers the reactions of a note in the Redis and writes
// them to the table a day at a time. The job does nothing while the setting of
// the buffering is off, and it writes every change of the buffer down while the
// setting is on.
//
// Source: packages/backend/src/queue/processors/BakeBufferedReactionsProcessorService.ts
func BakeBufferedReactions(ctx context.Context, pool *db.Pool, queries *sqlc.Queries) (Result, error) {
	enabled, err := queries.SystemReactionsBuffering(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: read the setting of the buffering of the reactions: %w", err)
	}

	if !enabled {
		return Result{Note: "the buffering of the reactions is off"}, nil
	}

	if !reactionbuffering.Configured() {
		return Result{Note: "the instance names no Redis, so no reaction waits in a buffer"}, nil
	}

	rows, err := reactionbuffering.Bake(ctx, queries)
	if err != nil {
		return Result{}, err
	}

	result := Result{Rows: rows}
	if rows == 0 {
		result.Note = "no reaction waited in the buffer"
	}
	return result, nil
}

// The thresholds of the inactivity of the moderators.
//
// The values are the ones of the upstream
// CheckModeratorsActivityProcessorService.
const (
	// moderatorInactivityLimitDays is the number of the days without a
	// moderator that turn the registration to invitation only.
	moderatorInactivityLimitDays = 7
	// moderatorInactivityWarningRemainingDays is the number of the days that
	// are left when the moderators are warned.
	moderatorInactivityWarningRemainingDays = 2
	// moderatorInactivityWarningNotifyIntervalHours is the number of the
	// hours between two warnings of the moderators.
	moderatorInactivityWarningNotifyIntervalHours = 6
)

// moderator is the part of an account that the check of the activity reads.
type moderator struct {
	// ID is the identifier of the account.
	ID string
	// LastActiveDate is the moment the account was last active at.
	LastActiveDate *time.Time
	// Email is the address of the account.
	Email *string
	// EmailVerified tells whether the address of the account was verified.
	EmailVerified bool
}

// moderatorActivity is the answer of the check of the activity of the
// moderators.
type moderatorActivity struct {
	// Inactive reports whether every moderator is inactive.
	Inactive bool
	// Remaining is the time until the moderators are inactive.
	Remaining time.Duration
	// RemainingDays is Remaining in days, rounded down.
	RemainingDays int
	// RemainingHours is Remaining in hours, rounded down.
	RemainingHours int
}

// CheckModeratorsActivity turns the registration to invitation only when no
// moderator has been active for a week, and warns the moderators when two days
// are left.
//
// Source: packages/backend/src/queue/processors/CheckModeratorsActivityProcessorService.ts
func CheckModeratorsActivity(ctx context.Context, pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) (Result, error) {
	settings, err := meta.Load(ctx, pool)
	if err != nil {
		return Result{}, fmt.Errorf("systemqueue: read the settings of the instance: %w", err)
	}
	if settings.DisableRegistration {
		return Result{Note: "the registration is invitation only already"}, nil
	}

	moderators, err := moderatorsOf(ctx, pool, settings.RootUserID)
	if err != nil {
		return Result{}, err
	}

	evaluation := evaluateModeratorsActivity(moderators, time.Now())

	if evaluation.Inactive {
		if err := meta.UpdateAdmin(ctx, queries, map[string]any{"disableRegistration": true}); err != nil {
			return Result{}, fmt.Errorf("systemqueue: turn the registration to invitation only: %w", err)
		}

		notified, err := notifyInvitationOnly(ctx, pool, queries, cfg, moderators)
		if err != nil {
			return Result{Rows: int64(notified), Notified: notified}, err
		}

		return Result{
			Rows:     int64(notified),
			Notified: notified,
			Note:     "no moderator was active within the week, the registration is invitation only",
		}, nil
	}

	if evaluation.RemainingDays <= moderatorInactivityWarningRemainingDays &&
		evaluation.RemainingHours%moderatorInactivityWarningNotifyIntervalHours == 0 {
		notified, err := notifyInactiveModerators(ctx, pool, queries, cfg, moderators, evaluation)
		if err != nil {
			return Result{Notified: notified}, err
		}
		return Result{
			Notified: notified,
			Note:     "the moderators were warned that the registration turns to invitation only",
		}, nil
	}

	return Result{Note: "every moderator was active within the week"}, nil
}

// moderatorsOf reads the moderators and the administrators of the instance,
// the account that was there first when it holds no role, with the moment each
// of them was last active at and the address of each of them.
//
// The rules are the ones of the upstream RoleService.getModerators with
// includeAdmins, includeRoot and excludeExpire.
func moderatorsOf(ctx context.Context, pool *db.Pool, rootUserID *string) ([]moderator, error) {
	rows, err := sqlc.New(pool).SystemModerators(ctx, rootUserID)
	if err != nil {
		return nil, fmt.Errorf("systemqueue: read the moderators: %w", err)
	}
	out := []moderator{}
	for _, row := range rows {
		m := moderator{ID: row.ID, Email: row.Email, EmailVerified: row.EmailVerified}
		if row.LastActiveDate.Valid {
			at := row.LastActiveDate.Time
			m.LastActiveDate = &at
		}
		out = append(out, m)
	}

	return out, nil
}

// evaluateModeratorsActivity tells whether every moderator is inactive, and
// how much time is left until they are.
//
// An account without a moment of activity is left out of the check, the way
// the upstream backend leaves it out. When no moderator has a moment of
// activity, every one of them is inactive, which is what the upstream backend
// answers as well.
func evaluateModeratorsActivity(moderators []moderator, now time.Time) moderatorActivity {
	threshold := now.Add(-moderatorInactivityLimitDays * 24 * time.Hour)

	var newest time.Time
	known := 0
	inactive := 0
	for _, m := range moderators {
		if m.LastActiveDate == nil {
			continue
		}
		known++
		if m.LastActiveDate.After(newest) {
			newest = *m.LastActiveDate
		}
		if m.LastActiveDate.Before(threshold) {
			inactive++
		}
	}

	if known == 0 {
		return moderatorActivity{Inactive: true}
	}

	remaining := newest.Sub(threshold)
	return moderatorActivity{
		Inactive:       inactive == known,
		Remaining:      remaining,
		RemainingDays:  int(remaining / (24 * time.Hour)),
		RemainingHours: int(remaining / time.Hour),
	}
}

// moderatorMail is a mail about the activity of the moderators.
type moderatorMail struct {
	// Subject is the subject of the mail.
	Subject string
	// HTML is the body of the mail in the markup of a page.
	HTML string
	// Text is the body of the mail in plain text.
	Text string
}

// moderatorInactivityMail is the mail that warns the moderators that the
// registration turns to invitation only.
//
// The wording is the one of the upstream
// CheckModeratorsActivityProcessorService.
func moderatorInactivityMail(remainingDays, remainingHours int) moderatorMail {
	timeVariant := fmt.Sprintf("%d days", remainingDays)
	timeVariantJa := fmt.Sprintf("%d 日間", remainingDays)
	if remainingDays == 0 {
		timeVariant = fmt.Sprintf("%d hours", remainingHours)
		timeVariantJa = fmt.Sprintf("%d 時間", remainingHours)
	}

	message := []string{
		"To Moderators,",
		"",
		fmt.Sprintf("A moderator has been inactive for a period of time. If there are %s of inactivity left, it will switch to invitation only.", timeVariant),
		"If you do not wish to move to invitation only, you must log into Misskey and update your last active date and time.",
		"",
		"---------------",
		"",
		"To モデレーター各位",
		"",
		fmt.Sprintf("モデレーターが一定期間活動していないようです。あと%s活動していない状態が続くと招待制に切り替わります。", timeVariantJa),
		"招待制に切り替わることを望まない場合は、Misskeyにログインして最終アクティブ日時を更新してください。",
		"",
	}

	return moderatorMail{
		Subject: "Moderator Inactivity Warning / モデレーター不在の通知",
		HTML:    strings.Join(message, "<br>"),
		Text:    strings.Join(message, "\n"),
	}
}

// invitationOnlyMail is the mail that tells the moderators that the
// registration turned to invitation only.
//
// The wording is the one of the upstream
// CheckModeratorsActivityProcessorService.
func invitationOnlyMail() moderatorMail {
	message := []string{
		"To Moderators,",
		"",
		fmt.Sprintf("Changed to invitation only because no moderator activity was detected for %d days.", moderatorInactivityLimitDays),
		"To cancel the invitation only, you need to access the control panel.",
		"",
		"---------------",
		"",
		"To モデレーター各位",
		"",
		fmt.Sprintf("モデレーターの活動が%d日間検出されなかったため、招待制に変更されました。", moderatorInactivityLimitDays),
		"招待制を解除するには、コントロールパネルにアクセスする必要があります。",
		"",
	}

	return moderatorMail{
		Subject: "Change to Invitation-Only / 招待制に変更されました",
		HTML:    strings.Join(message, "<br>"),
		Text:    strings.Join(message, "\n"),
	}
}

// notifyInvitationOnly tells every moderator that the registration turned to
// invitation only, and sends the event of the change to the webhooks of the
// system.
//
// It answers with the number of the announcements that it made, which is the
// number of the moderators that it reached.
func notifyInvitationOnly(ctx context.Context, pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, moderators []moderator) (int, error) {
	announcements := announcement.NewService(pool, queries, cfg)
	mailer := mail.NewService(pool, queries, cfg)
	webhooks := systemwebhook.NewService(pool, queries, cfg)

	letter := invitationOnlyMail()
	notified := 0

	for i := range moderators {
		userID := moderators[i].ID
		if _, err := announcements.Create(ctx, announcement.CreateOptions{
			Title:                  letter.Subject,
			Text:                   letter.Text,
			Icon:                   "info",
			Display:                "normal",
			ForExistingUsers:       true,
			NeedConfirmationToRead: true,
			UserID:                 &userID,
		}); err != nil {
			return notified, fmt.Errorf("systemqueue: tell the moderator %s about the invitation only registration: %w", userID, err)
		}
		notified++

		if err := sendModeratorMail(ctx, mailer, moderators[i], letter); err != nil {
			return notified, err
		}
	}

	if err := webhooks.Notify(ctx, "inactiveModeratorsInvitationOnlyChanged", map[string]any{}, systemwebhook.DeliverOptions{}); err != nil {
		return notified, fmt.Errorf("systemqueue: tell the webhooks about the invitation only registration: %w", err)
	}

	return notified, nil
}

// notifyInactiveModerators warns the moderators that the registration is about
// to turn to invitation only, and sends the event of the warning to the
// webhooks of the system.
//
// It answers with the number of the moderators that it sent a mail to.
func notifyInactiveModerators(ctx context.Context, pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, moderators []moderator, evaluation moderatorActivity) (int, error) {
	settings, err := meta.Load(ctx, pool)
	if err != nil {
		return 0, fmt.Errorf("systemqueue: read the settings of the instance: %w", err)
	}

	mailer := mail.NewService(pool, queries, cfg)
	webhooks := systemwebhook.NewService(pool, queries, cfg)

	letter := moderatorInactivityMail(evaluation.RemainingDays, evaluation.RemainingHours)
	notified := 0
	if settings.EnableEmail {
		for i := range moderators {
			if moderators[i].Email == nil || *moderators[i].Email == "" || !moderators[i].EmailVerified {
				continue
			}
			if err := sendModeratorMail(ctx, mailer, moderators[i], letter); err != nil {
				return notified, err
			}
			notified++
		}
	}

	content := map[string]any{
		"remainingTime": map[string]any{
			"time":    evaluation.Remaining.Milliseconds(),
			"asHours": evaluation.RemainingHours,
			"asDays":  evaluation.RemainingDays,
		},
	}
	if err := webhooks.Notify(ctx, "inactiveModeratorsWarning", content, systemwebhook.DeliverOptions{}); err != nil {
		return notified, fmt.Errorf("systemqueue: warn the webhooks about the inactivity of the moderators: %w", err)
	}

	return notified, nil
}

// sendModeratorMail sends the mail to the moderator when the address of the
// account was verified.
//
// The rules are the ones of the upstream
// CheckModeratorsActivityProcessorService: an account without an address, or
// with an address that nobody verified, gets no mail.
func sendModeratorMail(ctx context.Context, mailer *mail.Service, m moderator, letter moderatorMail) error {
	if m.Email == nil || *m.Email == "" || !m.EmailVerified {
		return nil
	}
	if err := mailer.Send(ctx, *m.Email, letter.Subject, letter.HTML, letter.Text); err != nil {
		return fmt.Errorf("systemqueue: send the mail to the moderator %s: %w", m.ID, err)
	}
	return nil
}
