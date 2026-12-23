/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api

import (
	"log/slog"

	"github.com/PaloMiku/miuno/internal/captcha"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/abuse"
	"github.com/PaloMiku/miuno/internal/core/accountmove"
	"github.com/PaloMiku/miuno/internal/core/achievement"
	"github.com/PaloMiku/miuno/internal/core/announcement"
	"github.com/PaloMiku/miuno/internal/core/antenna"
	"github.com/PaloMiku/miuno/internal/core/apps"
	"github.com/PaloMiku/miuno/internal/core/arcade"
	"github.com/PaloMiku/miuno/internal/core/backup"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/bubblegame"
	"github.com/PaloMiku/miuno/internal/core/channel"
	"github.com/PaloMiku/miuno/internal/core/chat"
	"github.com/PaloMiku/miuno/internal/core/clip"
	"github.com/PaloMiku/miuno/internal/core/deleteaccount"
	"github.com/PaloMiku/miuno/internal/core/draft"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/export"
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
)

// Deps holds the services of the backend that an endpoint may use.
//
// Every service is built by the composition root and handed over here, so a
// nil service field is a service the instance was not built with rather than
// one the handler builds itself. A handler that builds a service is a second
// object, and the state it keeps is the state of that call.
type Deps struct {
	// Pool is the database connection pool.
	Pool *db.Pool
	// Queries are the queries of the compiler of the queries.
	//
	// The queries are built once by the composition root and handed over
	// here, so that a handler and a domain that ask for the same query
	// reach one object.
	Queries *sqlc.Queries
	// Config is the configuration of the instance.
	Config *config.Config
	// Registry holds the endpoints the backend serves.
	//
	// The endpoint that lists the endpoints of the instance needs it.
	Registry *Registry
	// Logger writes the notices of the backend.
	//
	// A nil value means the logger of the process.
	Logger *slog.Logger
	// PerfConfig keeps the applied performance settings of this node.
	PerfConfig *perfconfig.Manager
	// Cache holds the rebuildable read caches of this node.
	Cache *perfcache.Manager
	// Queue holds the jobs of the queues of the instance.
	//
	// The upstream backend keeps the jobs of the queues in the Redis of the
	// setting `redisForJobQueue`, and the endpoints of the queues of it
	// read them out of it.
	//
	Queue queue.Backend
	// Captchas asks the providers of the captcha of the instance.
	//
	// The composition root builds one service for the sign up, the sign in and
	// the administration, so that the built-in Cap challenge tokens issued by
	// the instance are consumed by the same service.
	Captchas *captcha.Service
	// Limiter counts the hits of the actors that are limited.
	//
	// The upstream backend keeps the counters of the limits in Redis, so that
	// the limits hold across the instances of the instance. This port keeps
	// them in the Redis of the instance when it names one, and in the process
	// when it names none.
	//
	Limiter *ratelimit.Limiter
	// Uploads takes one of the slots the uploads of the instance are read
	// through, and answers with the function that frees the slot and with
	// whether a slot was free. The slots bound the uploads that are read at
	// once, so that a flood of uploads cannot ask the instance for more
	// temporary files and memory than the instance has room for.
	//
	// The server sets it when the dependencies reach it. A nil value means
	// the slots are not wired yet, and a caller that finds no value reads
	// its uploads without a slot.
	Uploads func() (func(), bool)
	// Abuses is the service of the abuse package, built once by the
	// composition root.
	Abuses *abuse.Service
	// AccountMoves is the service of the accountmove package, built once by the
	// composition root.
	AccountMoves *accountmove.Service
	// Achievements is the service of the achievement package, built once by the
	// composition root.
	Achievements *achievement.Service
	// Announcements is the service of the announcement package, built once by the
	// composition root.
	Announcements *announcement.Service
	// Antennas is the service of the antenna package, built once by the
	// composition root.
	Antennas *antenna.Service
	// Apps is the service of the apps package, built once by the
	// composition root.
	Apps *apps.Service
	// Backups is the service of the backup package, built once by the
	// composition root.
	Backups *backup.Service
	// Blockings is the service of the blocking package, built once by the
	// composition root.
	Blockings *blocking.Service
	Arcade    *arcade.Service

	// BubbleGames is the service of the bubble game package, built once by
	// the composition root.
	BubbleGames *bubblegame.Service
	// Channels is the service of the channel package, built once by the
	// composition root.
	Channels *channel.Service
	// Chat is the service of the chat package, built once by the composition
	// root.
	Chat *chat.Service
	// Clips is the service of the clip package, built once by the
	// composition root.
	Clips *clip.Service

	// DeleteAccounts is the service of the deleteaccount package, built once by the
	// composition root.
	DeleteAccounts *deleteaccount.Service
	// Drafts is the service of the draft package, built once by the
	// composition root.
	Drafts *draft.Service
	// Drives is the service of the drive package, built once by the
	// composition root. It is built last of the services of the account,
	// because its third argument is the user package, which the composition
	// root hands in through UsersOf rather than here.
	Drives *drive.Service
	// Emojis is the service of the emoji package, built once by the
	// composition root.
	Emojis *emoji.Service
	// Exports is the service of the export package, built once by the
	// composition root.
	Exports *export.Service
	// Favorites is the service of the favorite package, built once by the
	// composition root.
	Favorites *favorite.Service
	// Flashes is the service of the flash package, built once by the
	// composition root.
	Flashes *flash.Service
	// Featured is the service of the featured package, built once by the
	// composition root.
	Featured *featured.Service
	// FederatedInstances is the service of the federatedinstance package, built once by the
	// composition root.
	FederatedInstances *federatedinstance.Service
	// Following is the service of the following package, built once by the
	// composition root.
	Following *following.Service
	Novels    *novel.Service

	// Galleries is the service of the gallery package, built once by the
	// composition root.
	Galleries *gallery.Service
	// Hashtags is the service of the hashtag package, built once by the
	// composition root.
	Hashtags *hashtag.Service
	// Instances is the service of the instance package, built once by the
	// composition root.
	Instances *instance.Service
	// Invites is the service of the invite package, built once by the
	// composition root.
	Invites *invite.Service
	// Mails is the service of the mail package, built once by the
	// composition root.
	Mails *mail.Service
	// MarketItems is the service of the market package, built once by the
	// composition root.
	MarketItems *market.Service
	// Meta is the service of the meta package, built once by the
	// composition root.
	Meta *meta.Service
	// Mutings is the service of the muting package, built once by the
	// composition root.
	Mutings *muting.Service
	// Notes is the service of the note package, built once by the
	// composition root.
	Notes *note.Service
	// Notifications is the service of the notification package, built once by the
	// composition root.
	Notifications *notification.Service
	// OAuth is the service of the oauth package, built once by the
	// composition root.
	OAuth *oauth.Service
	// Pages is the service of the page package, built once by the
	// composition root.
	Pages *page.Service
	// Polls is the service of the poll package, built once by the
	// composition root.
	Polls *poll.Service
	// Reactions is the service of the reaction package, built once by the
	// composition root.
	Reactions *reaction.Service
	// RegistrySettings is the service of the registry package, built once by the
	// composition root.
	RegistrySettings *registry.Service
	// Reversi is the service of the reversi package, built once by the
	// composition root.
	Reversi *reversi.Service
	// Roles is the service of the role package, built once by the
	// composition root.
	Roles *role.Service
	// Searches is the service of the search package, built once by the
	// composition root.
	Searches *search.Service
	// ServiceWorkers is the service of the sw package, built once by the
	// composition root.
	ServiceWorkers *sw.Service
	// SystemAccounts is the service of the systemaccount package, built once by the
	// composition root.
	SystemAccounts *systemaccount.Service
	// SystemWebhooks is the service of the systemwebhook package, built once by the
	// composition root.
	SystemWebhooks *systemwebhook.Service
	// ThreadMutings is the service of the threadmuting package, built once by the
	// composition root.
	ThreadMutings *threadmuting.Service
	// Timelines is the service of the timeline package, built once by the
	// composition root.
	Timelines *timeline.Service
	// UserLists is the service of the userlist package, built once by the
	// composition root.
	UserLists *userlist.Service
	// UserReactions is the service of the userreaction package, built once by the
	// composition root.
	UserReactions *userreaction.Service
	// UserStatuses is the service of the userstatus package, built once by the
	// composition root.
	UserStatuses *userstatus.Service
	// Users is the service of the user package, built once by the
	// composition root.
	Users *user.Service
	// Accounts is the service of the users package, built once by the
	// composition root. It is not the same package as Users above: the user
	// package answers the record of one account, the users package answers
	// the lists over many of them.
	Accounts *users.Service
	// WebAuthns is the service of the webauthn package, built once by the
	// composition root.
	WebAuthns *webauthn.Service
	// Webhooks is the service of the webhook package, built once by the
	// composition root.
	Webhooks *webhook.Service
	// Updater is the core service coordinating local upgrade tasks, built
	// once by the composition root.
	Updater *updater.Service
}

// RawError is an error that carries a complete response body.
//
// The upstream backend registers the sign in and the sign up routes outside
// of the API call service, so a failure there is answered by the default
// error handler of the web framework instead of the API error envelope. The
// same holds for the sign in route, which answers with a plain object that
// only holds the identifier of the error.
type RawError struct {
	// StatusCode is the HTTP status code of the response.
	StatusCode int
	// Body is the JSON body of the response. A nil body answers with an
	// empty response.
	Body any
}

// Error implements the error interface.
func (e *RawError) Error() string { return "raw error" }
