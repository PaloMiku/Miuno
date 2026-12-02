/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"strings"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// ParseAcct reads the name of an account out of the address of it.
//
// The rules are the ones of the upstream Acct.parse: the address names the
// account, and it may name the instance of the account as well.
//
// The upstream backend splits the address at the at sign and keeps only the
// first two parts of it, so that the rest of the address is left out.
//
// The instance of the account is nothing when the address names no instance at
// all, and it is empty when the address ends with an at sign. The two are not
// the same, because the upstream backend looks for an account of this instance
// up when the address names no instance, and looks for an account of another
// instance up when it names one.
func ParseAcct(acct string) (username string, host *string) {
	acct = strings.TrimPrefix(acct, "@")

	parts := strings.Split(acct, "@")
	username = parts[0]
	if len(parts) > 1 {
		name := parts[1]
		host = &name
	}

	return username, host
}

// FindByAcct returns the account of this instance that the address names.
//
// It returns nil when there is no such account.
//
// The upstream backend resolves the account of another instance with the
// service `RemoteUserResolveService`, and the port does the same with the
// service of the package `remoteuser`.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) FindByAcct(ctx context.Context, acct string) (*sqlc.User, error) {
	username, host := ParseAcct(acct)
	if host != nil && *host != "" && !s.isLocalHost(*host) {
		return nil, nil
	}

	return s.FindByUsername(ctx, username)
}
