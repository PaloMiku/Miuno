/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Command miuno runs the backend of the instance.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/PaloMiku/miuno/cmd/miuno/cli"
	"github.com/PaloMiku/miuno/internal/app"
	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/core/fanout"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/queue/redis"
	"github.com/PaloMiku/miuno/internal/core/reactionbuffering"
	"github.com/PaloMiku/miuno/internal/core/search"
	"github.com/PaloMiku/miuno/internal/core/systemqueue"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/metrics"
	"github.com/PaloMiku/miuno/internal/obs"
	"github.com/PaloMiku/miuno/internal/runtime"
	"github.com/PaloMiku/miuno/internal/server"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
	"github.com/PaloMiku/miuno/internal/server/federation"
	"github.com/PaloMiku/miuno/internal/server/streaming"
	"github.com/PaloMiku/miuno/internal/stream"
	goredis "github.com/redis/go-redis/v9"
)

func main() {
	name, args := splitCommand(os.Args[1:])

	flags := flag.NewFlagSet("miuno", flag.ContinueOnError)
	configPath := flags.String("config", "", "path of the configuration file")
	migrate := flags.Bool("migrate", true, "apply the pending database migrations on start up")
	migrateOnly := flags.Bool("migrate-only", false, "apply the database migrations and exit")
	checkMigrations := flags.Bool("check-migrations", false, "check the database migration history can be upgraded by this build and exit")
	showVersion := flags.Bool("version", false, "print the version and exit")
	showBuildInfo := flags.Bool("build-info", false, "print the build version and source commit as JSON")
	// The arguments that are left hold the flags of the command as well, and
	// the flags of the process are read out of them: a command that is told
	// which database to read would otherwise stop the process with a flag
	// that the process does not know.
	if name != "" {
		argsForProcess := processArgs(args)
		if err := flags.Parse(argsForProcess); err != nil {
			os.Exit(2)
		}
	} else {
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return
			}
			os.Exit(2)
		}
		if flags.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "miuno: unexpected server arguments")
			os.Exit(2)
		}
	}

	if *showVersion {
		fmt.Fprintln(os.Stdout, appinfo.Version)
		return
	}
	if *showBuildInfo {
		if err := json.NewEncoder(os.Stdout).Encode(appinfo.CurrentBuild()); err != nil {
			fmt.Fprintf(os.Stderr, "miuno: print build information: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if *checkMigrations {
		if err := checkDatabaseMigrations(*configPath); err != nil {
			fmt.Fprintf(os.Stderr, "miuno: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stdout, "miuno: database migration history is compatible")
		return
	}

	// The upstream backend reads the name of the command out of the arguments
	// of the process, and it runs the server when the arguments name none.
	//
	// The port does the same, so that `miuno reset-captcha` and `miuno check`
	// are run the way the upstream backend runs them.
	//
	// Source: packages/backend/src/boot/cli.ts
	if name != "" {
		// The version is named by the build and by nothing of the instance, so
		// it is answered before the configuration is read: a checkout that
		// holds no configuration still tells its version.
		if name == "version" {
			fmt.Fprintln(os.Stdout, appinfo.Version)
			return
		}

		if err := runCommand(name, *configPath, args); err != nil {
			fmt.Fprintf(os.Stderr, "miuno: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := run(*configPath, *migrate, *migrateOnly); err != nil {
		fmt.Fprintf(os.Stderr, "miuno: %v\n", err)
		os.Exit(1)
	}
}

// The flags of the instance that take a value.
//
// The arguments of the process are read by hand, because the name of the
// command may stand between the flags of the process, and the package of the
// flags of Go stops at the first argument that is not a flag.
//
// The flag `migrate-only` carries no value, so it is not here. The flag
// `migrate` carries one, but it may carry it with an equals sign, the way
// the package of the flags of Go accepts it.
var valueFlags = map[string]bool{
	"-config":   true,
	"--config":  true,
	"-migrate":  true,
	"--migrate": true,
}

// splitCommand reads the name of the command out of the arguments of the
// process and answers with the name and with the arguments that are left.
//
// The upstream backend reads the name of the command out of the second
// argument of the process, and it runs the server when the arguments name
// none.
//
// Source: packages/backend/src/boot/cli.ts
func splitCommand(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]

		// The arguments after the separator of the end of the flags are the
		// arguments of the command and never the name of it.
		if arg == "--" {
			if i+1 < len(args) {
				return args[i+1], args[:i]
			}
			return "", args[:i]
		}

		if len(arg) > 0 && arg[0] == '-' {
			// A flag that carries its value with an equals sign holds it
			// already, and a flag that takes a value holds it in the
			// argument that follows it.
			if strings.ContainsRune(arg, '=') {
				continue
			}
			if !valueFlags[arg] {
				continue
			}
			i++
			continue
		}

		rest := make([]string, 0, len(args)-1)
		rest = append(rest, args[:i]...)
		rest = append(rest, args[i+1:]...)

		return arg, rest
	}

	return "", args
}

// runCommand carries the command of the given name out.
//
// The commands of the instance run against the database and the Redis of the
// instance, and they read the configuration of the instance the way the
// server reads it.
func runCommand(name, configPath string, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, found, err := loadConfig(configPath)
	if err != nil {
		return err
	}

	// The path of the configuration file is the one the operator named, or the
	// one the file was found at, so that the command that writes the
	// configuration writes it where the instance reads it from.
	if configPath == "" {
		configPath = found
	}

	return cli.Run(ctx, name, os.Stdout, &cli.Environment{
		Config:     cfg,
		ConfigPath: configPath,
		Args:       commandArgs(args),
	})
}

// commandArgs drops the flags of the process from the arguments of a command.
//
// The name of the command may stand between the flags of the process, so the
// arguments that are left hold them: a command that reads its own flags would
// read `-config` and stop. The flags of the process are the ones of the
// instance, and the command that reads a database of another program has no
// use for them.
func commandArgs(args []string) []string {
	out := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if arg == "--" {
			out = append(out, args[i+1:]...)
			break
		}

		if strings.ContainsRune(arg, '=') && strings.HasPrefix(arg, "-") {
			name := arg[:strings.IndexRune(arg, '=')]
			if valueFlags[name] || name == "-migrate-only" || name == "--migrate-only" || name == "-check-migrations" || name == "--check-migrations" {
				continue
			}
		}

		if valueFlags[arg] {
			i++
			continue
		}

		if arg == "-migrate-only" || arg == "--migrate-only" || arg == "-check-migrations" || arg == "--check-migrations" {
			continue
		}

		out = append(out, arg)
	}

	return out
}

// loadConfig reads the configuration file of the instance.
//
// It answers with the configuration, with the path the file was found at and
// with the failure.
//
// The configuration of the commands of the instance is optional, because the
// commands that need no configuration of the instance still run when the
// instance holds no configuration file yet.
func loadConfig(configPath string) (*config.Config, string, error) {
	if configPath == "" {
		found, err := config.Find(".")
		if err != nil {
			return &config.Config{}, "", nil
		}
		configPath = found
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, configPath, err
	}

	return cfg, configPath, nil
}

// checkDatabaseMigrations checks the migration history of the configured
// database without writing to it, for a deploy that wants to fail before it
// stops the running instance.
func checkDatabaseMigrations(configPath string) error {
	cfg, found, err := loadConfig(configPath)
	if err != nil {
		return err
	}
	if found == "" {
		return fmt.Errorf("no configuration file found, create %s", config.DefaultPath)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, db.Options{
		DSN:      cfg.PostgresDSN(),
		MaxConns: cfg.DBMaxConns(),
		MinConns: cfg.DBMinConns(),
	})
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.NewMigrator(pool).CheckCompatibility(ctx)
}

func run(configPath string, migrate, migrateOnly bool) error {
	if configPath == "" {
		found, err := config.Find(".")
		if err != nil {
			return fmt.Errorf("no configuration file found, create %s: %w", config.DefaultPath, err)
		}
		configPath = found
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.SlogLevel()}))

	// The mode of the instance is read before anything of the instance is
	// built, so an instance whose mode cannot hold refuses to start rather
	// than start and deliver nothing: a mode of full needs the Redis of the
	// queues, and the error of the resolution names the settings that give
	// it one.
	mode, err := runtime.Resolve(cfg)
	if err != nil {
		return err
	}
	capabilities := runtime.Of(cfg, mode)
	logger.Info("the mode of the instance", capabilities.LogValue()...)

	// The registry of the background components of the instance holds the
	// workers, the scheduler and the reader of the events of the other
	// nodes, so a component that left in the night is a state the readiness
	// of the instance answers with, and a line in the log at the moment it
	// happened.
	lifecycle := runtime.NewLifecycle()

	// The runtime of Go reads the limits of the machine, and a container is not
	// a machine: it reads the cores of the host and none of the memory of it.
	// The limits of the container are read before anything of the instance is
	// built, so that the pool of the database is sized after the number of the
	// processors that the instance may use (docs/plan, stage A6, and
	// `internal/obs`, `SetContainerLimits`).
	limits, err := obs.SetContainerLimits()
	if err != nil {
		// A cgroup that cannot be read is not a failure of the instance: the
		// instance starts with the limits of the machine, which is what it
		// ran with before this call existed.
		logger.Warn("read the limits of the container", "error", err)
	}
	logger.Info("the limits of the runtime",
		"procs", limits.Procs,
		"procs_from", limits.ProcsFrom,
		"memory_limit", limits.Memory,
		"memory_from", limits.MemoryFrom)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, db.Options{
		DSN:      cfg.PostgresDSN(),
		MaxConns: cfg.DBMaxConns(),
		MinConns: cfg.DBMinConns(),
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	if migrate {
		logger.Info("applying the database migrations")
		if err := db.NewMigrator(pool).Up(ctx); err != nil {
			return err
		}
	}

	// The accounts that were made while the port had no federation hold no
	// key pair, and such an account cannot sign the requests of the
	// federation. The repair gives a key pair to every one of them.
	//
	// The upstream backend never needs it, because it creates the key pair
	// of an account when the account is made.
	if repaired, err := user.NewService(pool, sqlc.New(pool), cfg).EnsureKeypairs(ctx); err != nil {
		logger.Error("give the key pairs to the accounts that hold none", "error", err)
	} else if repaired > 0 {
		logger.Info("gave the key pairs to the accounts that held none", "count", repaired)
	}

	if migrateOnly {
		logger.Info("the database is up to date")
		return nil
	}

	// The queues of the instance keep their jobs in the Redis of the setting
	// `redisForJobQueue`, and the workers of them carry the jobs out.
	//
	// The upstream backend starts the workers of all the queues of it when
	// the backend starts, and the port starts the workers of the queues of
	// the federation with it.
	queueBackend := queueBackendOf(cfg)
	if mode == runtime.ModeStandalone {
		// A mode of standalone carries the capabilities of one process: the
		// workers of the queues and the delivery of the federation are off
		// even when the configuration names a Redis, which is the downgrade
		// the operator asked for with the setting of the mode.
		queueBackend = nil
	}
	if mode == runtime.ModeFull {
		// The mode of full promised the federation delivery at the start up,
		// and a Redis that does not answer would leave the notes of the
		// instance in a queue nothing carries out. The instance asks the
		// Redis once, and an instance that cannot reach it stops here, with
		// the settings of it in the error.
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		pinger, ok := queueBackend.(interface{ Ping(context.Context) error })
		if !ok {
			cancel()
			return fmt.Errorf("the mode full needs a Redis for the queues that answers, and the backend of the queues holds no connection to ask")
		}
		if err := pinger.Ping(pingCtx); err != nil {
			cancel()
			return fmt.Errorf("the Redis of the queues at %s does not answer: %w", cfg.JobQueueRedis().Addr(), err)
		}
		cancel()
	}

	// The changes of the reactions of a note use the durable outbox while
	// the setting of the buffering is on, and a standalone instance writes
	// every change down as it comes.
	// The observations of the instance - the measures, the profile and the
	// variables of the process - are served on addresses of their own, which
	// are off unless the configuration names them (docs/plan, stages A1 and
	// A3, and the decision 4 of the section 7 of the plan).
	//
	// They are started before the server of the API, so that an instance that
	// cannot bind the address of its measures fails at the start up rather
	// than after it claimed to run.
	measures, err := metrics.NewServer(cfg.MetricsAddr(), logger)
	if err != nil {
		return err
	}

	profile, err := obs.NewProfileOf(ctx, cfg)
	if err != nil {
		return err
	}

	// The measures of the runtime are registered once, and the measures of the
	// pool and of the queues are registered for the connections that the
	// instance holds: a server that names no queues registers no measure of
	// them.
	metrics.Init(func() float64 { return float64(stream.Default.Subscribers()) })
	metrics.ObservePool(pool)
	if queueBackend != nil {
		metrics.ObserveQueues(queueBackend.Counts)
	}

	if err := measures.Start(ctx); err != nil {
		return err
	}
	if err := profile.Start(); err != nil {
		_ = measures.Stop()
		return err
	}
	if addr, varsAddr := profile.Addrs(); addr != "" || varsAddr != "" {
		logger.Info("serving the profile", "addr", addr, "vars_addr", varsAddr)
	}
	defer func() {
		if err := profile.Stop(); err != nil {
			logger.Error("the profile of the instance did not stop", "error", err)
		}
		if err := measures.Stop(); err != nil {
			logger.Error("the server of the measures did not stop", "error", err)
		}
	}()

	srv := server.New(cfg)
	srv.SetLogger(logger)

	// A proxy setting that believes every proxy reads the header of every
	// request as the work of one, so a client that is not behind a proxy names
	// its own address in it. The limits of the instance and the history of the
	// addresses of the accounts are counted by that address, so the operator
	// has to know that the two of them can be forged.
	if srv.TrustsEveryProxy() {
		logger.Warn("trustProxy believes every proxy, so a client may name its own address in X-Forwarded-For: the limits of the instance and the addresses it records can be forged")
	}

	// The store of the timelines of the instance is chosen before the services
	// are built, so that every service that reads or writes a timeline holds
	// the same store. A store handed to a service after it is built is a store
	// that the services built elsewhere never see.
	//
	// The timelines live in the Redis when the instance runs in full, so that
	// the nodes of it share them: a note that one node writes is on the
	// timeline of the other nodes. A standalone instance keeps them in the
	// process.
	timelines := fanout.Default
	if mode == runtime.ModeFull {
		options := cfg.TimelinesRedis()
		if options.Host != "" {
			timelineRedis := goredis.NewClient(&goredis.Options{
				Addr:     options.Addr(),
				Password: options.Password,
				DB:       options.DB,
			})
			defer func() {
				if err := timelineRedis.Close(); err != nil {
					logger.Warn("the connection to the Redis of the timelines did not close", "error", err)
				}
			}()
			timelines = fanout.NewRedisStore(timelineRedis, cfg.TimelinesRedisPrefix()).WithLogger(logger)
			logger.Info("the timelines of the instance live in the Redis for the timelines")
		}
	}

	// The composition root builds the services of the instance once, and the
	// wiring of the domains reads out of it. The federation of the instance
	// is built by the server, so the server is built first and the App is
	// handed the service of it before the wiring.
	application := app.Build(cfg, pool, logger, timelines, srv.Federation(), queueBackend)
	if application.Cache != nil {
		defer func() {
			if err := application.Cache.Close(); err != nil {
				logger.Warn("the connection to the Redis of the performance cache did not close", "error", err)
			}
		}()
	}
	if err := application.PerfConfig.Refresh(ctx); err != nil {
		logger.Warn("the performance settings of the instance were not read at the start up", "error", err)
	}
	perfQueries := sqlc.New(pool)
	metrics.ObservePerformance(func(readCtx context.Context) metrics.PerformanceReport {
		report := metrics.PerformanceReport{}
		if application.Cache != nil {
			stats := application.Cache.Stats()
			report.Cache = metrics.CacheState{
				HitsL1:       stats.HitsL1,
				HitsL2:       stats.HitsL2,
				Misses:       stats.Misses,
				Loads:        stats.Loads,
				Errors:       stats.Errors,
				RedisErrors:  stats.RedisErrors,
				Bypassed:     stats.Bypassed,
				Merged:       stats.Merged,
				Entries:      stats.Entries,
				Bytes:        stats.Bytes,
				RedisOpen:    stats.RedisOpen,
				RedisEnabled: stats.RedisEnabled,
			}
		}
		report.ConfigVersion.AppliedVersion = application.PerfConfig.Current().Version

		outbox, err := perfQueries.ReactionOutboxStatus(readCtx)
		if err != nil {
			return report
		}
		report.Outbox.Pending = outbox.PendingCount
		report.Outbox.Failed = outbox.FailedCount
		if sqlc.HasMoment(outbox.OldestPendingAt) {
			report.Outbox.OldestPendingAt = sqlc.Moment(outbox.OldestPendingAt)
		}
		if sqlc.HasMoment(outbox.LastAppliedAt) {
			report.Outbox.LastAppliedAt = sqlc.Moment(outbox.LastAppliedAt)
		}
		desired, err := perfQueries.MetaConfigVersion(readCtx)
		if err != nil {
			return report
		}
		report.DatabaseOK = true
		report.ConfigVersion.DesiredVersion = desired
		return report
	})

	// The search of the notes reads an index of pgroonga when the database
	// of the instance holds it, and reads the whole table when it does not.
	// The index is made by hand (the CLI of the search makes it), so an
	// instance that was never told about it would serve its searches from
	// the table without anything saying so: the start up reads the state of
	// the index and says what it found.
	if status, err := search.Inspect(ctx, pool); err != nil {
		logger.Warn("the state of the index of the search could not be read", "error", err)
	} else if !status.Ready() {
		logger.Warn("the search of the notes reads the whole table of the notes; " +
			"make the index with `miuno search install` so the searches read an index")
	}

	// The limiter of the endpoints counts in the Redis of the instance when
	// it names one, so that the limit of an actor is the limit of the
	// instance and not the limit of the process that happens to serve him.
	// An instance that names no Redis keeps the counts in the process.
	limiter := app.LimiterOf(cfg)

	// The services of the composition root are handed in here rather than
	// built by every handler, so that the handlers of the package share one
	// object per service. A service built per call is a different object
	// every time, and the state it keeps is the state of that call rather
	// than the state of the instance.
	//
	// The queue and the limiter are chosen here, after the services are
	// built, so the App is asked for the table of the dependencies and the
	// start up fills the two fields it owns.
	deps := application.Deps(queueBackend, limiter)
	srv.SetDeps(deps)
	authenticator := auth.New(deps.Queries)
	srv.SetAuthenticator(authenticator)
	srv.Use(
		server.RecoverMiddleware(logger),
		server.RequestIDMiddleware(),
		server.LoggingMiddleware(logger),
		server.CORSMiddleware([]string{"*"}),
		srv.AuthenticateMiddleware(authenticator),
	)
	// The routes of their own protocol are served before the middlewares of
	// the API, so they are given the part of the chain that does not read the
	// request as an endpoint: a stream names its token in the query string as
	// well as in the header, and it authenticates itself.
	srv.UseRaw(
		server.RecoverMiddleware(logger),
		server.RequestIDMiddleware(),
		server.LoggingMiddleware(logger),
		server.CORSMiddleware([]string{"*"}),
	)

	// The wiring of the domains: the packers always, the deliverers and the
	// queues of the jobs when the instance carries the workers. The calls
	// live in the composition root and in no other file, so the order of
	// them is read in one place.
	application.Wire()

	endpoints.Register(api.Default)
	srv.RegisterAll(api.Default)

	// The MCP endpoint speaks its own protocol and authenticates its own
	// bearer token, so it is served outside the API middlewares.
	srv.Handle("/mcp", srv.MCPHandler())

	// The stream answers with its own protocol, so it is served outside of
	// the middlewares of the API.
	//
	// The hub of the stream keeps its events in the Redis of the instance
	// when the instance names one, so that the nodes of the instance share
	// the events and a client that comes back may be told what it missed
	// while it was away. An instance that names no Redis keeps the events
	// in the process, which is the hub that this port has always used.
	hub := stream.Default
	if queueBackend != nil {
		hub = stream.NewRedisHub(stream.NewRedisClient(cfg), hub)
	}
	streamSrv := streaming.NewServer(cfg, pool, hub, logger, application.Deps(queueBackend, limiter), srv.ClientAddress)
	srv.Handle("/streaming", streamSrv.Handler())

	// The measures of the instance are published to the stream.
	streamSrv.Start(ctx)

	// The workers of the queues of the instance carry the deliveries of the
	// federation out and the activities that the instance receives. They
	// are made only in the mode of full: an instance of standalone carries
	// no worker, whatever the configuration of the Redis says.
	var workers *federation.Workers
	if mode == runtime.ModeFull {
		workers = srv.Federation().NewWorkers(federation.WorkerOptions{
			Config:  cfg,
			Backend: queueBackend,
			Logger:  logger,
		})

	}

	// The contexts of the background components are children of the context
	// of the instance, so the stop of the instance walks them in the order
	// the shutdown needs, and a component that holds a job carries it to the
	// end before the one that follows it stops.
	schedulerCtx, schedulerCancel := context.WithCancel(ctx)
	workersCtx, workersCancel := context.WithCancel(ctx)
	streamCtx, streamCancel := context.WithCancel(ctx)
	perfCtx, perfCancel := context.WithCancel(ctx)
	outboxCtx, outboxCancel := context.WithCancel(ctx)

	// The components the readiness of the instance reads, in the state the
	// registry of them holds.
	var components []string
	storageDone := lifecycle.Go("drive-storage-recovery", workersCtx, logger, func(ctx context.Context) error {
		return deps.Drives.RunStorageRecovery(ctx, logger)
	})
	components = append(components, "drive-storage-recovery")
	perfConfigDone := lifecycle.Go("perf-config-sync", perfCtx, logger, func(ctx context.Context) error {
		return application.PerfConfig.Run(ctx)
	})
	components = append(components, "perf-config-sync")
	outboxDone := lifecycle.Go("reaction-outbox", outboxCtx, logger, func(ctx context.Context) error {
		return reactionbuffering.RunWorker(ctx, pool, logger)
	})
	components = append(components, "reaction-outbox")

	// The reading of the events of the other nodes of the instance lasts as
	// long as the instance does, and it reads in the background: the
	// instance must not wait for the Redis to answer before it serves its
	// first request.
	streamRemoteDone := lifecycle.Go("stream-remote", streamCtx, logger, func(ctx context.Context) error {
		return hub.ListenRemote(ctx)
	})
	components = append(components, "stream-remote")

	// The channels that close when the components of the queues left, for
	// the order of the shutdown.
	var schedulerDone, workersDone, draftScheduleDone <-chan struct{}

	if queueBackend == nil {
		// An instance that runs no queue of the jobs publishes its scheduled
		// drafts out of the database, so that a scheduled note is still sent
		// at the moment it names.
		draftScheduleDone = lifecycle.Go("draft-scheduled-notes", workersCtx, logger, func(ctx context.Context) error {
			return deps.Drafts.RunDueWorker(ctx, logger)
		})
		components = append(components, "draft-scheduled-notes")
	}

	if mode == runtime.ModeFull {
		// The jobs of the system wait in the queue of the system at the
		// moments of the day that the upstream backend names them at.
		schedulerDone = lifecycle.Go("system-scheduler", schedulerCtx, logger, func(ctx context.Context) error {
			return systemqueue.NewScheduler(queueBackend).Run(ctx)
		})
		workersDone = lifecycle.Go("queue-workers", workersCtx, logger, workers.Run)
		components = append(components, "system-scheduler", "queue-workers")

		// The reach of the Redis of the queues is watched, so a Redis that
		// stops answering in the night is a line in the log at the moment it
		// happened and a measure the operator reads, and the silence of a
		// client that talks to nothing is a silence no more.
		monitor := runtime.NewMonitor("redis-queues", func(ctx context.Context) error {
			return queueBackend.(interface{ Ping(context.Context) error }).Ping(ctx)
		}, 15*time.Second, 3*time.Second, logger)
		lifecycle.Go("redis-monitor", ctx, logger, func(ctx context.Context) error {
			monitor.Run(ctx)
			return nil
		})
		metrics.DeclareGaugeFunc("miuno_redis_flips", "How often the dependency the instance needs changed its answer.", monitor.Flips)
	}

	// The state of the background components is a measure of the instance:
	// a component that failed is a measure that moved, and an operator who
	// reads only the measures still reads that the instance lost one.
	metrics.DeclareGaugeFunc("miuno_background_component_failed", "The background components of the instance that left with a failure.", lifecycle.FailedCount)

	// The probes of the instance read the state of the run of it: the mode,
	// the components, and the sentence that tells the operator of a limited
	// mode what the instance does not carry.
	srv.SetRuntimeProbe(&server.RuntimeProbe{
		Mode:               string(mode),
		QueueRedisRequired: mode == runtime.ModeFull,
		NotReady:           func() []string { return lifecycle.NotReady(components...) },
		Restricted:         restrictedOf(mode),
	})

	if mode == runtime.ModeStandalone {
		// An instance that names no Redis runs no worker, so nothing signs
		// and sends the deliveries of the federation, and the outbox of it
		// would grow without being carried out. The port serves the notes
		// all the same, but the operator has to read from the start that the
		// deliveries of the instance do not leave it, and the probes of the
		// instance say the same in the body of them.
		logger.Warn("出站未启用: the instance runs standalone, so it delivers nothing to the other instances and runs no worker of the queues")
	}

	logger.Info("starting miuno", "config", configPath, "version", appinfo.Version, "mode", string(mode))
	err = srv.ListenAndServe(ctx)

	// The order of the stop of the instance is fixed: the server above
	// stopped taking the traffic, the scheduler goes first, the workers
	// carry the jobs they hold to the end, the reader of the events of the
	// other nodes goes after them, and the Redis of the queues closes last
	// of the four. The pool of the database closes in the defer, after all
	// of them.
	schedulerCancel()
	workersCancel()
	perfCancel()
	outboxCancel()
	awaitComponent(logger, "drive-storage-recovery", storageDone, 10*time.Second)
	awaitComponent(logger, "system-scheduler", schedulerDone, 10*time.Second)
	awaitComponent(logger, "draft-scheduled-notes", draftScheduleDone, 10*time.Second)
	awaitComponent(logger, "perf-config-sync", perfConfigDone, 10*time.Second)
	awaitComponent(logger, "reaction-outbox", outboxDone, 15*time.Second)

	if queueBackend != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if err := workers.Stop(stopCtx); err != nil {
			logger.Error("the workers of the queues did not stop", "error", err)
		}
		cancel()
		awaitComponent(logger, "queue-workers", workersDone, 15*time.Second)

		if err := queueBackend.Close(); err != nil {
			logger.Error("the connection to the Redis of the queues did not close", "error", err)
		}
	}

	streamCancel()
	awaitComponent(logger, "stream-remote", streamRemoteDone, 10*time.Second)

	return err
}

// awaitComponent waits until the component left, and says so in the log when
// it held out longer than the shutdown waited for it.
func awaitComponent(logger *slog.Logger, name string, done <-chan struct{}, within time.Duration) {
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(within):
		logger.Error("the background component did not leave in the time the shutdown waited for it", "component", name)
	}
}

// restrictedOf answers the sentence the liveness of an instance of a limited
// mode reads beside its OK, and nothing for a mode that carries everything.
func restrictedOf(mode runtime.Mode) string {
	if mode == runtime.ModeStandalone {
		return "standalone: the instance delivers nothing to the other instances"
	}
	return ""
}

// queueBackendOf returns the storage of the jobs of the queues of the
// instance.
//
// The rules are the ones of the upstream QueueService: the queues of the
// instance keep their jobs in the Redis of the setting `redisForJobQueue`, and
// they fall back to the Redis of the setting `redis` when the configuration
// names none.
//
// It answers with nothing when the instance names no Redis, and the instance
// runs no worker of the queues then.
//
// Source: packages/backend/src/core/QueueService.ts
func queueBackendOf(cfg *config.Config) queue.Backend {
	if cfg == nil {
		return nil
	}
	if cfg.JobQueueRedis().Host == "" {
		return nil
	}
	return redis.NewFromConfig(cfg)
}

// processArgs keeps the flags of the process and drops the rest.
//
// The arguments of a command may hold flags of its own, and the package of
// the flags of Go stops at the first one it does not know. The flags of the
// process are read out of the arguments first, so that a command that names a
// database does not stop the process before the command runs.
func processArgs(args []string) []string {
	out := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if valueFlags[arg] {
			out = append(out, arg)
			if i+1 < len(args) {
				i++
				out = append(out, args[i])
			}
			continue
		}

		if strings.ContainsRune(arg, '=') && strings.HasPrefix(arg, "-") {
			name := arg[:strings.IndexRune(arg, '=')]
			if valueFlags[name] {
				out = append(out, arg)
			}
			continue
		}

		switch arg {
		case "-migrate", "--migrate", "-migrate-only", "--migrate-only", "-check-migrations", "--check-migrations", "-version", "--version":
			out = append(out, arg)
		}
	}

	return out
}
