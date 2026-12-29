/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package app is the composition root of the instance: the one place that
// builds the services the instance shares, and the one place that tells the
// domains about each other.
//
// The handlers built their own services at every call, and the domains
// learned about the deliverer and the packers of each other through
// package level state that the start up filled in a working order. The
// services are built once here, and the wiring of the domains is carried
// out here, so the object graph of the instance is a page of code and the
// order of it is the order of this file.
package app

import (
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/PaloMiku/miuno/internal/captcha"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/abuse"
	"github.com/PaloMiku/miuno/internal/core/accountmove"
	"github.com/PaloMiku/miuno/internal/core/achievement"
	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/announcement"
	"github.com/PaloMiku/miuno/internal/core/antenna"
	"github.com/PaloMiku/miuno/internal/core/apps"
	"github.com/PaloMiku/miuno/internal/core/arcade"
	"github.com/PaloMiku/miuno/internal/core/backup"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/bubblegame"
	"github.com/PaloMiku/miuno/internal/core/channel"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/chat"
	"github.com/PaloMiku/miuno/internal/core/clip"
	"github.com/PaloMiku/miuno/internal/core/deleteaccount"
	"github.com/PaloMiku/miuno/internal/core/draft"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/export"
	"github.com/PaloMiku/miuno/internal/core/fanout"
	"github.com/PaloMiku/miuno/internal/core/favorite"
	"github.com/PaloMiku/miuno/internal/core/featured"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/flash"
	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/core/gallery"
	"github.com/PaloMiku/miuno/internal/core/hashtag"
	"github.com/PaloMiku/miuno/internal/core/instance"
	"github.com/PaloMiku/miuno/internal/core/invite"
	"github.com/PaloMiku/miuno/internal/core/mail"
	"github.com/PaloMiku/miuno/internal/core/market"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/muting"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/novel"
	"github.com/PaloMiku/miuno/internal/core/oauth"
	"github.com/PaloMiku/miuno/internal/core/page"
	"github.com/PaloMiku/miuno/internal/core/perfcache"
	"github.com/PaloMiku/miuno/internal/core/perfconfig"
	"github.com/PaloMiku/miuno/internal/core/poll"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/core/reaction"
	"github.com/PaloMiku/miuno/internal/core/registry"
	"github.com/PaloMiku/miuno/internal/core/reversi"
	"github.com/PaloMiku/miuno/internal/core/role"
	"github.com/PaloMiku/miuno/internal/core/search"
	"github.com/PaloMiku/miuno/internal/core/sw"
	"github.com/PaloMiku/miuno/internal/core/systemaccount"
	"github.com/PaloMiku/miuno/internal/core/systemwebhook"
	"github.com/PaloMiku/miuno/internal/core/threadmuting"
	"github.com/PaloMiku/miuno/internal/core/timeline"
	"github.com/PaloMiku/miuno/internal/core/updater"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/userlist"
	"github.com/PaloMiku/miuno/internal/core/userreaction"
	"github.com/PaloMiku/miuno/internal/core/users"
	"github.com/PaloMiku/miuno/internal/core/userstatus"
	"github.com/PaloMiku/miuno/internal/core/webauthn"
	"github.com/PaloMiku/miuno/internal/core/webhook"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/federation"
	"github.com/PaloMiku/miuno/internal/stream"
)

// App holds the services the instance shares.
//
// The services are built once at the start up, and the endpoints read them
// out of the dependencies of the API, which are the same objects. The fields
// that the rest of the start up reads are named here; the table of the
// dependencies of the endpoints is the one of Deps, so that a service is added
// in one page and not in every handler.
type App struct {
	Config *config.Config
	Pool   *db.Pool
	Logger *slog.Logger

	// Notes packs and carries the notes of the instance.
	Notes *note.Service
	// Users packs the accounts of the instance.
	Users *user.Service
	// Following reads and writes the relations of following.
	Following *following.Service
	// Accounts answers the lists over many accounts, where Users answers the
	// record of one. They are two packages with two services.
	Accounts *users.Service
	// Emojis reads the custom emoji of the instance.
	Emojis *emoji.Service
	// Timelines holds the timelines of the roles.
	//
	// The store of the process is the one of an instance of one node, and
	// the store of the Redis is the one of an instance whose nodes share
	// their timelines.
	Timelines fanout.TimelineStore
	// Roles reads the roles of the instance.
	Roles *role.Service
	// PerfConfig keeps the applied performance settings of this node.
	PerfConfig *perfconfig.Manager
	// Cache holds the rebuildable read caches of this node.
	Cache *perfcache.Manager
	// deps holds the services of the endpoints, in the shape the handlers
	// read them. The queue, the limiter and the registry of the instance are
	// chosen by the start up after the services are built, so they are left
	// to Deps rather than kept here.
	deps *api.Deps
}

// Build constructs the services of the instance.
//
// The store of the timelines is chosen by the caller before the services are
// built, because a store handed to a service after it is built reaches the
// service that is told and no other: the notes would be written to the store
// of the process while role timelines use Redis.
//
// A nil store means the store of the process, which is the one of an instance
// of one node.
//
// storagePlugins are additional compiled-in storage backends. Their selectors
// should use a priority above the built-in adapters when they intentionally
// overlap their settings.
func Build(
	cfg *config.Config,
	pool *db.Pool,
	logger *slog.Logger,
	timelines fanout.TimelineStore,
	federation *federation.Service,
	queueBackend queue.Backend,
	storagePlugins ...drive.StorageBackend,
) *App {
	if logger == nil {
		logger = slog.Default()
	}
	if timelines == nil {
		timelines = fanout.Default
	}

	// The queries of the compiler are built once, and every domain that
	// asks the database reads them out of this one: a domain that built
	// its own would hold another object than the one beside it.
	queries := sqlc.New(pool)
	perfConfig := perfconfig.NewManager(pool, queries, logger)

	var cacheRedis redis.UniversalClient
	redisOptions := cfg.TimelinesRedis()
	if redisOptions.Host != "" {
		cacheRedis = redis.NewClient(&redis.Options{
			Addr:     redisOptions.Addr(),
			Password: redisOptions.Password,
			DB:       redisOptions.DB,
		})
	}
	perfCache := perfcache.New(perfcache.Options{
		Prefix:      "miuno",
		RedisPrefix: cfg.TimelinesRedisPrefix(),
		Redis:       cacheRedis,
		TTL:         15 * time.Second,
		Jitter:      perfcache.DefaultJitter,
		Logger:      logger,
	})
	meta.ConfigureCache(perfCache)

	// The charts of the instance are counted in the memory of the process
	// and written down with the flush, the way the upstream backend counts
	// them: a note that is written does not hold the caller by the six
	// transactions of its charts.
	chart.StartBuffering(pool)

	// The deliverers are the federation of the instance, and an instance that
	// carries no worker of the queues delivers nothing: the interface is nil
	// then, so that a service built for a standalone instance cannot deliver
	// by accident.
	var (
		noteDeliverer        note.Deliverer
		followingDeliverer   following.Deliverer
		blockingDeliverer    blocking.Deliverer
		reactionDeliverer    reaction.Deliverer
		abuseDeliverer       abuse.Deliverer
		accountmoveDeliverer accountmove.Deliverer
		userDeliverer        user.Deliverer
		pollDeliverer        poll.Deliverer
	)
	if queueBackend != nil && federation != nil {
		noteDeliverer = federation
		followingDeliverer = federation
		blockingDeliverer = federation
		reactionDeliverer = federation
		abuseDeliverer = federation
		accountmoveDeliverer = federation
		userDeliverer = federation
		pollDeliverer = federation
	}
	backends := append(drive.DefaultStorageBackends(), storagePlugins...)
	driveRegistry := drive.NewStorageRegistry(backends...)

	roles := role.NewService(pool, queries, cfg).WithTimelines(timelines)
	featuredService := featured.NewService(pool, queries, cfg)
	notificationService := notification.NewService(pool, queries, cfg)
	webhookService := webhook.NewService(pool, queries, cfg, webhook.WithQueue(queueBackend))
	captchas := captcha.NewService(captcha.BuiltinOptions{
		ChallengeCount:      cfg.Captcha.ChallengeCount,
		ChallengeSize:       cfg.Captcha.ChallengeSize,
		ChallengeDifficulty: cfg.Captcha.ChallengeDifficulty,
		ChallengeTTL:        time.Duration(cfg.Captcha.ChallengeTTLSeconds) * time.Second,
		TokenTTL:            time.Duration(cfg.Captcha.TokenTTLSeconds) * time.Second,
		MaxPending:          cfg.Captcha.MaxPending,
	})
	pages := page.NewService(pool, queries)
	var chatService *chat.Service
	userService := user.NewService(pool, queries, cfg,
		user.WithDeliverer(userDeliverer),
		user.WithCaptchas(captchas),
		user.WithPagePacker(pages),
		user.WithChatUnread(func(userID string) bool {
			return chatService != nil && chatService.HasUnreadMessages(userID)
		}),
	)
	notes := note.NewService(pool, queries, cfg,
		note.WithStorageRegistry(driveRegistry),
		note.WithRoles(roles),
		note.WithDeliverer(noteDeliverer),
		note.WithQueue(queueBackend),
		note.WithFeatured(featuredService),
		note.WithNotifications(notificationService),
		note.WithWebhooks(webhookService),
	).WithCache(perfCache, func() perfconfig.Settings { return perfConfig.Current() })
	accounts := users.NewService(pool, queries, cfg)
	followingService := following.NewService(pool, queries, cfg,
		following.WithDeliverer(followingDeliverer),
		following.WithQueue(queueBackend),
	)
	emojis := emoji.NewService(pool, queries)
	blockingService := blocking.NewService(pool, queries, cfg, blocking.WithDeliverer(blockingDeliverer), blocking.WithQueue(queueBackend))
	driveService := drive.NewServiceWithStorageRegistry(pool, queries, cfg, userService, driveRegistry)
	swService := sw.NewService(pool, queries, cfg)
	chatService = chat.NewService(queries, cfg, userService, followingService, blockingService, driveService, emojis, notificationService, swService)
	notification.SetChatInvitationPacker(pool, chatService)
	app := &App{
		Config: cfg,
		Pool:   pool,
		Logger: logger,

		Notes:     notes,
		Users:     userService,
		Following: followingService,
		Accounts:  accounts,
		Emojis:    emojis,

		Timelines:  timelines,
		Roles:      roles,
		PerfConfig: perfConfig,
		Cache:      perfCache,
	}

	// The services of the endpoints are the ones built here, so that a
	// handler that asks for a service and a domain that asks for the same one
	// reach one object. A service built by a handler is a different object
	// every time, and the state it keeps is the state of that call.
	app.deps = &api.Deps{
		Pool:       pool,
		Queries:    queries,
		Config:     cfg,
		Logger:     logger,
		PerfConfig: perfConfig,
		Cache:      perfCache,
		Captchas:   captchas,

		Abuses:             abuse.NewService(pool, queries, cfg, abuse.WithDeliverer(abuseDeliverer), abuse.WithQueue(queueBackend)),
		AccountMoves:       accountmove.NewService(pool, queries, cfg, accountmove.WithDeliverer(accountmoveDeliverer), accountmove.WithQueue(queueBackend)),
		Achievements:       achievement.NewService(pool, queries, cfg),
		Announcements:      announcement.NewService(pool, queries, cfg),
		Antennas:           antenna.NewService(pool, queries, cfg),
		Apps:               apps.NewService(pool, queries, cfg),
		Backups:            backup.NewService(pool, queries, cfg, driveRegistry).WithQueue(queueBackend),
		Blockings:          blockingService,
		Arcade:             arcade.NewService(queries),
		BubbleGames:        bubblegame.NewService(queries),
		Channels:           channel.NewService(pool, queries, cfg, notes, driveRegistry).WithCache(perfCache, func() perfconfig.Settings { return perfConfig.Current() }),
		Chat:               chatService,
		Clips:              clip.NewService(pool, queries, cfg),
		DeleteAccounts:     deleteaccount.NewService(pool, queries, cfg, driveRegistry),
		Drafts:             draft.NewService(pool, queries, cfg, notes, draft.WithQueue(queueBackend), draft.WithStorageRegistry(driveRegistry), draft.WithNotifications(notificationService)),
		Drives:             driveService,
		Emojis:             emojis,
		Exports:            export.NewService(pool, queries, cfg, driveRegistry),
		Favorites:          favorite.NewService(pool, queries, cfg),
		Flashes:            flash.NewService(queries),
		Featured:           featuredService,
		FederatedInstances: federatedinstance.NewService(pool, queries).WithMetadata(cfg),
		Following:          followingService,
		Novels:             novel.NewService(pool, queries, notificationService),
		Galleries:          gallery.NewService(pool, queries, featuredService),
		Hashtags:           hashtag.NewService(pool, queries, cfg),
		Instances:          instance.NewService(pool, queries, cfg),
		Invites:            invite.NewService(pool, queries, cfg),
		Mails:              mail.NewService(pool, queries, cfg),
		MarketItems:        market.NewService(pool, queries, cfg),
		Meta:               meta.NewService(pool, queries, cfg),
		Mutings:            muting.NewService(pool, queries, cfg),
		Notes:              notes,
		Notifications:      notificationService,
		OAuth:              oauth.NewService(pool, queries, cfg),
		Pages:              pages,
		Polls:              poll.NewService(pool, queries, cfg, notes, poll.WithDeliverer(pollDeliverer)),
		Reactions: reaction.NewService(pool, queries, cfg,
			reaction.WithDeliverer(reactionDeliverer),
			reaction.WithReactionBufferingEnabled(func() bool {
				return perfConfig.Current().EnableReactionsBuffering
			}),
		),
		RegistrySettings: registry.NewService(pool, queries),
		Reversi:          reversi.NewService(queries, userService),
		Roles:            roles,
		Searches:         search.NewService(pool, queries, cfg),
		ServiceWorkers:   swService,
		SystemAccounts:   systemaccount.NewService(pool, queries, cfg),
		SystemWebhooks:   systemwebhook.NewService(pool, queries, cfg, systemwebhook.WithQueue(queueBackend)),
		ThreadMutings:    threadmuting.NewService(queries, cfg),
		Timelines:        timeline.NewService(pool, queries, cfg).WithCache(perfCache, func() perfconfig.Settings { return perfConfig.Current() }),
		UserLists:        userlist.NewService(pool, queries, cfg),
		UserReactions:    userreaction.NewService(pool, queries, cfg),
		UserStatuses:     userstatus.NewService(queries),
		Users:            userService,
		Accounts:         accounts,
		WebAuthns:        webauthn.NewService(pool, queries, cfg),
		Webhooks:         webhookService,
		Updater:          updater.NewService(pool, queries, cfg, logger),
	}

	return app
}

// Deps answers the dependencies of the endpoints.
//
// The queue and the limiter of the instance are chosen by the start up after
// the services are built, so they are handed in here rather than kept in the
// graph. The answer is a copy, so that the start up may fill the fields it
// owns without changing the App, and the registry of the endpoints is filled
// by the server when the endpoints are registered.
func (a *App) Deps(queue queue.Backend, limiter *ratelimit.Limiter) *api.Deps {
	if a == nil || a.deps == nil {
		return nil
	}
	deps := *a.deps
	deps.Queue = queue
	deps.Limiter = limiter
	return &deps
}

// Wire tells the domains about each other.
//
// The packers of the notifications and of the accounts are handed over
// always, because a notification of an instance that delivers nothing still
// points at a note it has to pack. The deliverers and the queues of the
// domains are handed over only when the instance carries the workers, which
// is what a queue backend answers for.
//
// The calls go through the package level state of the domains for now, and
// the batches of the plan replace them with the fields of the App one domain
// at a time. This file is the only place that makes them, so the order of the
// wiring is read here and nowhere else.
func (a *App) Wire() {
	// The notifications of the instance pack the notes they point at.
	notification.SetNotePacker(a.Pool, a.Notes)

	// The scheduled note failure notifications pack the drafts they point at.
	notification.SetNoteDraftPacker(a.Pool, a.deps.Drafts)

	// The accounts pack the notes they pin.
	user.SetNotePacker(a.Pool, a.Notes)

	// The store of the rankings of the instance lives in the Redis of the
	// instance when it names one, so that a restart leaves the rankings in
	// place and two nodes of the instance score the same ranking. An
	// instance that names no Redis keeps them in the process.
	featured.SetDefaultStore(featured.NewRedisStoreOfConfig(a.Config))

	// The charts of the hashtags live in the Redis of the instance for the
	// same reason: the upstream backend keeps them in HyperLogLogs that
	// live for three days, and the charts of the process would leave the
	// count of every restart behind.
	hashtag.SetChartRedis(stream.NewRedisClient(a.Config))

	// The charts of the federation count in the database of the instance,
	// and an instance that names the plain HTTP for the federation reads and
	// writes the documents of the other instances over it.
	activitypub.SetChartPool(a.Pool)
	activitypub.SetAllowInsecureFederation(a.Config.FederationAllowHTTP)
}

// LimiterOf answers the limiter the instance counts the calls of its
// endpoints with: the limiter of the Redis when the configuration names one,
// and the limiter of the process when it does not.
//
// It is here because the choice was written at the start up and a second
// reader of the same configuration would make a second choice.
func LimiterOf(cfg *config.Config) *ratelimit.Limiter {
	if limiter := ratelimit.NewRedisLimiterOfConfig(cfg); limiter != nil {
		return limiter
	}
	return ratelimit.NewLimiter()
}
