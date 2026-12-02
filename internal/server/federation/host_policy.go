/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/meta"
)

// federationAllowsHost reports whether the instance may read the documents of
// the instance with the given host.
//
// The reader of the documents of the federation asks this before it fetches a
// document of another instance, and the upstream backend answers it with
// `UtilityService.isFederationAllowedHost`. Without the answer the instance
// reads the documents of an instance that it blocked, because the address of a
// document is written by the instance that sends it.
//
// The instance always federates with itself, and the settings of the instance
// do not name it.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *Service) federationAllowsHost(host string) bool {
	if host == "" {
		return false
	}

	host = federatedinstance.ToPuny(host)
	if host == federatedinstance.ToPuny(hostOf(s.cfg)) {
		return true
	}

	pool := s.database()
	if pool == nil {
		// The instance that holds no database reads no document of another
		// instance either, and an answer that lets the read through would
		// turn a broken instance into one that reads everything.
		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	settings, err := meta.Load(ctx, pool)
	if err != nil {
		s.logger.Error("read the settings of the instance", "error", err)
		return false
	}

	return settings.AllowsHost(host)
}
