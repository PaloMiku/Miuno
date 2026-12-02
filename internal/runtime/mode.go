/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package runtime holds the modes the instance runs in, the capabilities a
// mode carries, and the registry of the background components the instance
// started.
//
// Before this package existed, an instance that named no Redis for the job
// queues ran with a warning and the operator read "the instance is healthy"
// out of /healthz while the federation of it delivered nothing. The mode of
// the instance and the capabilities of the mode are now a part of the state
// the instance reports, and a mode that needs Redis refuses to start without
// it.
package runtime

import (
	"errors"
	"fmt"

	"github.com/PaloMiku/miuno/internal/config"
)

// Mode is the way the instance runs.
//
// The mode is read out of the setting `mode` of the configuration when the
// operator names one, and out of the configuration of the Redis when he does
// not: an instance that names a Redis for the job queues runs in full, and
// one that names none runs standalone, which is what such an instance has
// always done.
type Mode string

const (
	// ModeStandalone serves the instance out of one process. The
	// capabilities that need the queues of Redis are off, and the instance
	// says so in its logs and in its probes.
	ModeStandalone Mode = "standalone"

	// ModeFull serves the federation, the queues of jobs and the
	// capabilities that span the nodes. The instance refuses to start when
	// the Redis the mode needs is not there or does not answer.
	ModeFull Mode = "full"

	// ModeAuto is the value of the setting that lets the configuration
	// decide. It is a value of the setting, and never the answer of
	// Resolve.
	ModeAuto Mode = "auto"
)

// ErrRedisRequired is the failure of a full instance that names no Redis for
// the queues of the jobs. The message names the settings, so the operator
// reads from the failure what to write into the configuration file.
var ErrRedisRequired = errors.New("mode full needs a Redis for the queues: set redisForJobQueue or redis, or set mode: standalone to run without the federation delivery")

// Resolve reads the mode of the instance out of the configuration.
//
// A configuration that names no mode keeps the behaviour the port has always
// had: a Redis for the queues means full, no Redis means standalone, so an
// instance that is upgraded does not change its behaviour behind the back of
// its operator.
func Resolve(cfg *config.Config) (Mode, error) {
	switch cfg.Mode {
	case string(ModeFull):
		if cfg.JobQueueRedis().Host == "" {
			return "", ErrRedisRequired
		}
		return ModeFull, nil
	case string(ModeStandalone):
		return ModeStandalone, nil
	case "", string(ModeAuto):
		if cfg.JobQueueRedis().Host == "" {
			return ModeStandalone, nil
		}
		return ModeFull, nil
	default:
		return "", fmt.Errorf("the setting mode holds %q, and the modes are auto, standalone and full", cfg.Mode)
	}
}

// Capabilities is the matrix of what the instance can do in the mode it runs
// in. The instance logs it at the start up, and the probes of the instance
// read it, so "the process is up" and "the federation is on" stop being the
// same sentence.
type Capabilities struct {
	Mode Mode

	// QueueWorkers says whether the workers of the queues of the job run.
	QueueWorkers bool
	// FederationDelivery says whether the notes and the activities of the
	// instance leave it.
	FederationDelivery bool
	// ScheduledJobs says whether the jobs that wait for a moment of the day
	// are carried out.
	ScheduledJobs bool
	// StreamReplay says whether a client that comes back is told what it
	// missed while it was away.
	StreamReplay bool
	// SharedRateLimit says whether the counts of the limiter hold across
	// the processes of the instance.
	SharedRateLimit bool
	// SharedFeatured says whether the rankings live outside of the process.
	SharedFeatured bool
	// MultiNode says whether the events of the instance reach the other
	// nodes of it.
	MultiNode bool
}

// Of reads the capabilities of a mode out of the configuration.
//
// The capabilities of the stores, of the limiter and of the stream are the
// ones their constructors answer for: every one of them shares when the
// configuration names a Redis for the queues, so the matrix reads the same
// setting they read and cannot drift away from what the instance really
// holds.
func Of(cfg *config.Config, mode Mode) Capabilities {
	c := Capabilities{Mode: mode}

	if mode == ModeFull {
		c.QueueWorkers = true
		c.FederationDelivery = true
		c.ScheduledJobs = true
	}
	if cfg.JobQueueRedis().Host != "" {
		c.StreamReplay = true
		c.SharedRateLimit = true
		c.SharedFeatured = true
		c.MultiNode = true
	}

	return c
}

// LogValue writes the capabilities into a log line, so the start up of the
// instance carries the whole matrix in the order of the fields of it.
func (c Capabilities) LogValue() []any {
	return []any{
		"mode", c.Mode,
		"queueWorkers", c.QueueWorkers,
		"federationDelivery", c.FederationDelivery,
		"scheduledJobs", c.ScheduledJobs,
		"streamReplay", c.StreamReplay,
		"sharedRateLimit", c.SharedRateLimit,
		"sharedFeatured", c.SharedFeatured,
		"multiNode", c.MultiNode,
	}
}
