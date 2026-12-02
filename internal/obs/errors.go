/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package obs

import (
	"strings"
)

// joinErrors collects the failures of each of the calls into one failure.
//
// The failure is one string in the log of the instance, and the string holds the
// failures one per line, because the shutdown of the instance reports what did
// not stop in one line per field rather than in one line per call.
func joinErrors(each func(yield func(err error))) error {
	var failed []string

	each(func(err error) {
		if err != nil {
			failed = append(failed, err.Error())
		}
	})

	if len(failed) == 0 {
		return nil
	}

	return errorString(strings.Join(failed, "\n"))
}

// errorString is a failure that the instance only reads as a message.
type errorString string

// Error answers with the message.
//
// Source: errors.New
func (e errorString) Error() string { return string(e) }
