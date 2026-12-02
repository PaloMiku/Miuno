/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"context"
	"log/slog"
)

// Logger writes the notices of the federation.
//
// The upstream backend writes the notices of the federation with the service
// `ApLoggerService`, which takes a sub logger of the logger of the process
// under the name `ap`, and the services of the federation write their
// notices through it.
//
// The port takes the logger of the process and writes the notices of the
// federation through it, and the name of the sub logger of it is the name of
// the group of the notices, so that an operator may tell the notices of the
// federation from the notices of the other parts of the instance.
//
// Source: packages/backend/src/core/activitypub/ApLoggerService.ts
type Logger struct {
	// logger writes the notices of the federation.
	logger *slog.Logger
}

// NewLogger returns a logger that writes the notices of the federation.
//
// The logger of the process is taken when one is given, and the logger of the
// standard library of the language is taken otherwise, so that the notices of
// the federation are written even when the instance holds no logger.
//
// Source: packages/backend/src/core/activitypub/ApLoggerService.ts
func NewLogger(logger *slog.Logger) *Logger {
	if logger == nil {
		logger = slog.Default()
	}
	return &Logger{logger: logger}
}

// Debug writes a notice of the federation that the operator reads only when
// the instance tells every notice.
//
// The upstream backend writes the notices of the federation with the sub
// logger of it, and it writes the notices that are of no interest to the
// operator with the level of the debug.
//
// Source: packages/backend/src/core/activitypub/ApLoggerService.ts
func (l *Logger) Debug(message string, args ...any) {
	l.log(slog.LevelDebug, message, args...)
}

// Info writes a notice of the federation that tells what the instance did.
//
// Source: packages/backend/src/core/activitypub/ApLoggerService.ts
func (l *Logger) Info(message string, args ...any) {
	l.log(slog.LevelInfo, message, args...)
}

// Warn writes a notice of the federation that tells that the instance did
// something that it did not mean to do.
//
// Source: packages/backend/src/core/activitypub/ApLoggerService.ts
func (l *Logger) Warn(message string, args ...any) {
	l.log(slog.LevelWarn, message, args...)
}

// Error writes a notice of the federation that tells that the instance could
// not do something.
//
// Source: packages/backend/src/core/activitypub/ApLoggerService.ts
func (l *Logger) Error(message string, args ...any) {
	l.log(slog.LevelError, message, args...)
}

// log writes a notice of the federation.
//
// The group of the notices of the federation is the name `ap`, so that an
// operator may tell the notices of it from the notices of the other parts of
// the instance.
//
// Source: packages/backend/src/core/activitypub/ApLoggerService.ts
func (l *Logger) log(level slog.Level, message string, args ...any) {
	if l == nil || l.logger == nil {
		return
	}
	l.logger.Log(context.Background(), level, "ap: "+message, args...)
}
