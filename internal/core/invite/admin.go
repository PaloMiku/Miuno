/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package invite

import (
	"context"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// AdminListOptions describes a request for a list of the invitation codes of
// the instance.
type AdminListOptions struct {
	// Type tells which codes the list holds.
	//
	// It holds "unused", "used", "expired" or "all".
	Type string
	// Sort tells how the list is ordered.
	//
	// It holds "+createdAt", "-createdAt", "+usedAt" or "-usedAt".
	Sort string
	// Limit is the number of codes the list holds.
	Limit int
	// Offset is the number of codes the list leaves out.
	Offset int
}

// AdminList returns the invitation codes of the instance.
//
// The rules are the ones of the upstream admin/invite/list endpoint.
//
// The names of the order of the upstream backend are the other way around:
// "+createdAt" puts the newest code first and "-createdAt" puts the oldest one
// first. The port keeps the names of the upstream backend.
func (s *Service) AdminList(ctx context.Context, opts AdminListOptions) ([]sqlc.RegistrationTicket, error) {
	// The type narrows the list down, and the order of it is a variant of
	// its own, because the compiler of the queries holds no order that
	// changes at runtime. The names of the order of the upstream backend are
	// the other way around: "+createdAt" puts the newest code first.
	switch opts.Sort {
	case "+usedAt", "-usedAt":
		byUse := opts.Sort == "+usedAt"
		switch opts.Type {
		case "used":
			if byUse {
				return s.queries.InviteAdminListUsedByUse(ctx, sqlc.InviteAdminListUsedByUseParams{
					Limit:  int32(opts.Limit),
					Offset: int32(opts.Offset),
				})
			}
			return s.queries.InviteAdminListUsedByUseAsc(ctx, sqlc.InviteAdminListUsedByUseAscParams{
				Limit:  int32(opts.Limit),
				Offset: int32(opts.Offset),
			})
		case "expired":
			if byUse {
				return s.queries.InviteAdminListExpiredByUse(ctx, sqlc.InviteAdminListExpiredByUseParams{
					Limit:  int32(opts.Limit),
					Offset: int32(opts.Offset),
				})
			}
			return s.queries.InviteAdminListExpiredByUseAsc(ctx, sqlc.InviteAdminListExpiredByUseAscParams{
				Limit:  int32(opts.Limit),
				Offset: int32(opts.Offset),
			})
		default:
			if byUse {
				return s.queries.InviteAdminListAllByUse(ctx, sqlc.InviteAdminListAllByUseParams{
					Limit:  int32(opts.Limit),
					Offset: int32(opts.Offset),
				})
			}
			return s.queries.InviteAdminListAllByUseAsc(ctx, sqlc.InviteAdminListAllByUseAscParams{
				Limit:  int32(opts.Limit),
				Offset: int32(opts.Offset),
			})
		}
	default:
		switch opts.Type {
		case "used":
			return s.queries.InviteAdminListUsed(ctx, sqlc.InviteAdminListUsedParams{
				Limit:  int32(opts.Limit),
				Offset: int32(opts.Offset),
			})
		case "expired":
			return s.queries.InviteAdminListExpired(ctx, sqlc.InviteAdminListExpiredParams{
				Limit:  int32(opts.Limit),
				Offset: int32(opts.Offset),
			})
		case "all":
			return s.queries.InviteAdminListAll(ctx, sqlc.InviteAdminListAllParams{
				Limit:  int32(opts.Limit),
				Offset: int32(opts.Offset),
			})
		default:
			return s.queries.InviteAdminList(ctx, sqlc.InviteAdminListParams{
				Limit:  int32(opts.Limit),
				Offset: int32(opts.Offset),
			})
		}
	}
}
