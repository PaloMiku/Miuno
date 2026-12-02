/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/throttle"
)

// ipWindow is how often the address of one account is written.
//
// The row of the address is unique on the pair of an account and an address,
// and the insert of a pair that is already there writes nothing: the date the
// row carries is the moment the address was seen the first time. So a second
// write of the same pair within a window says nothing, and a caller that
// sends a page of calls would ask the database the same question once per
// call. An address the account did not call from before is a pair of its own
// and is written at once.
//
// The window holds eight thousand pairs at once, which is the memory of a few
// hundred kilobytes.
var ipWindow = throttle.New(time.Minute, 1<<13)

// IP is an address that an account called the instance from.
type IP struct {
	// IP is the address.
	IP string
	// CreatedAt is the moment of the call.
	CreatedAt time.Time
}

// RecordIP writes the address of a caller into the history of the addresses of
// an account.
//
// The rules are the ones of the upstream ApiCallService.logIp: the address is
// only written when the instance logs the addresses of its accounts, and an
// address that is already there is not written twice.
func (s *Service) RecordIP(ctx context.Context, userID, address string) error {
	if userID == "" || address == "" {
		return nil
	}

	enabled, err := s.ipLoggingEnabled(ctx)
	if err != nil {
		return err
	}
	if !enabled {
		return nil
	}

	if !ipWindow.Allow(userID + "\x00" + address) {
		return nil
	}

	if err := s.queries.UserIPRecord(ctx, sqlc.UserIPRecordParams{
		UserID: userID,
		IP:     address,
	}); err != nil {
		return fmt.Errorf("user: record the address of the caller: %w", err)
	}
	return nil
}

// ipLoggingEnabled tells whether the instance keeps the addresses of its
// accounts.
//
// The rules are the ones of the upstream ApiCallService.logIp.
//
// The switch is read with the settings of the instance rather than with a
// query of its own, because the question is asked on every call of an
// account: the process holds the settings for a moment (meta.Load), and a
// setting that takes that moment to reach the process is the way every other
// setting of the instance reaches it. The row is created by the read when the
// instance has none, which is what the other readers of the settings do.
func (s *Service) ipLoggingEnabled(ctx context.Context) (bool, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return false, fmt.Errorf("user: read the setting of the addresses: %w", err)
	}
	return instance.EnableIPLogging, nil
}

// IPs returns the addresses that an account called the instance from.
//
// The rules are the ones of the upstream admin/get-user-ips endpoint: the list
// holds the newest addresses of the account.
func (s *Service) IPs(ctx context.Context, userID string, limit int) ([]IP, error) {
	rows, err := s.queries.UserIPs(ctx, sqlc.UserIPsParams{
		UserID: userID,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("user: read the addresses of the caller: %w", err)
	}

	out := make([]IP, 0, len(rows))
	for _, row := range rows {
		out = append(out, IP{IP: row.IP, CreatedAt: sqlc.Moment(row.CreatedAt)})
	}
	return out, nil
}
