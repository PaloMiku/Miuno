/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package updater

import (
	"context"
	"errors"
	"strings"

	updaterproto "github.com/PaloMiku/miuno/internal/updater"
)

// CheckUpdates asks the local updater to verify the latest release manifest
// of the configured channel from its HTTPS release source. It never downloads
// a package or changes the installed release.
func (s *Service) CheckUpdates(ctx context.Context) (updaterproto.CheckResult, error) {
	if s == nil || s.cfg == nil || !s.cfg.Updater.Enabled {
		return updaterproto.CheckResult{}, &Error{Code: CodeNotConfigured, Message: "local updater service is not configured"}
	}
	channel := strings.TrimSpace(s.cfg.Updater.Channel)
	if !updaterproto.ValidChannel(channel) {
		return updaterproto.CheckResult{}, &Error{Code: CodeNotConfigured, Message: "local updater channel is invalid"}
	}
	result, err := updaterproto.NewClient(s.cfg.Updater.Socket).Check(ctx, channel)
	if err != nil {
		var responseError *updaterproto.ResponseError
		if errors.As(err, &responseError) {
			code := responseError.Code
			if code == updaterproto.ErrorUnsupportedAction || code == updaterproto.ErrorIncompatibleProtocol {
				code = CodeUpdaterIncompatible
			}
			return updaterproto.CheckResult{}, &Error{Code: code, Message: responseError.Message, Err: err}
		}
		return updaterproto.CheckResult{}, updaterProbeError(err)
	}
	return result, nil
}
