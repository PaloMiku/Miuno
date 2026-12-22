/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package config loads the instance configuration.
//
// The YAML keys mirror the upstream `.config.yaml` file
// (packages/backend/src/config.ts) so that an existing deployment can be
// pointed at this backend without rewriting its configuration.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DefaultPath is the default location of the configuration file.
const DefaultPath = ".config.yaml"

// healthTimeoutSeconds bounds the answer of the health probe of the instance.
//
// The probe is read by an orchestrator that kills the instance when the probe
// takes too long, so the answer of a dependency of the instance that hangs is
// bounded rather than kept. The two seconds are the bound that the probe had while
// it lived in the server of the API (`internal/server/server.go`,
// `healthCheckTimeout`), and it is a constant for the reason that the upsteam
// backend names no such setting: the answer of the probe is the shape of the
// instance, and a probe that may be made slower by the configuration of the
// deployment is a probe that an orchestrator fails on a healthy instance.
const healthTimeoutSeconds = 2

// DBConfig describes the PostgreSQL connection.
type DBConfig struct {
	Host         string            `yaml:"host"`
	Port         int               `yaml:"port"`
	DB           string            `yaml:"db"`
	User         string            `yaml:"user"`
	Pass         string            `yaml:"pass"`
	DisableCache bool              `yaml:"disableCache"`
	Extra        map[string]string `yaml:"extra"`

	// MaxConns limits the number of the connections of the pool.
	//
	// It is a setting of this port and not of the upstream backend, which
	// keeps the number of its connections in the options of the database.
	// Zero asks for the size of the pool of the instance, which is eight
	// times the processors of the machine, the way GoToSocial sizes its pool,
	// capped at 64 so that the default fits under the default connection limit
	// of PostgreSQL (../docs/plan/04-architecture-hardening.md, stage A6).
	MaxConns int `yaml:"maxConns"`

	// MinConns is the number of the connections that the pool keeps open.
	//
	// Zero asks for a quarter of MaxConns, which keeps a pool warm across a
	// quiet period of the instance without holding the memory of a connection
	// of the database that nothing uses.
	MinConns int `yaml:"minConns"`
}

// DBSlaveConfig describes a read replica.
type DBSlaveConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
	DB   string `yaml:"db"`
	User string `yaml:"user"`
	Pass string `yaml:"pass"`
}

// RedisConfig describes a Redis connection.
type RedisConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	DB       int    `yaml:"db"`
	Pass     string `yaml:"pass"`
	Prefix   string `yaml:"prefix"`
	Family   int    `yaml:"family"`
	Unsecure bool   `yaml:"unsecure"`
}

// MeilisearchConfig describes the full text search backend.
type MeilisearchConfig struct {
	Host   string `yaml:"host"`
	Port   string `yaml:"port"`
	APIKey string `yaml:"apiKey"`
	SSL    bool   `yaml:"ssl"`
	Index  string `yaml:"index"`
	Scope  string `yaml:"scope"`
}

// DriveConfig describes the settings of the drive.
//
// The storage fields override the settings the administration writes into the
// instance table. A field left out falls back to the table, so an instance
// that names no storage provider keeps using the one of the administration.
type DriveConfig struct {
	Folder                string                    `yaml:"folder"`
	BaseURL               string                    `yaml:"baseUrl"`
	AllowNonDurableWrites *bool                     `yaml:"allowNonDurableWrites"`
	StorageBackend        *string                   `yaml:"storageBackend"`
	StorageConfig         map[string]any            `yaml:"storageConfig"`
	UseObjectStorage      *bool                     `yaml:"useObjectStorage"`
	ObjectStorage         *DriveObjectStorageConfig `yaml:"objectStorage"`
}

// DriveObjectStorageConfig describes the S3-compatible object storage.
type DriveObjectStorageConfig struct {
	Bucket           *string `yaml:"bucket"`
	Prefix           *string `yaml:"prefix"`
	BaseURL          *string `yaml:"baseUrl"`
	Endpoint         *string `yaml:"endpoint"`
	Region           *string `yaml:"region"`
	AccessKey        *string `yaml:"accessKey"`
	SecretKey        *string `yaml:"secretKey"`
	Port             *int    `yaml:"port"`
	UseSSL           *bool   `yaml:"useSSL"`
	UseProxy         *bool   `yaml:"useProxy"`
	SetPublicRead    *bool   `yaml:"setPublicRead"`
	S3ForcePathStyle *bool   `yaml:"s3ForcePathStyle"`
}

// ConfiguresStorageProvider reports whether the configuration names a storage
// provider and therefore takes precedence over the administration settings.
func (d DriveConfig) ConfiguresStorageProvider() bool {
	return d.StorageBackend != nil || d.StorageConfig != nil || d.UseObjectStorage != nil || d.ObjectStorage != nil
}

// FulltextSearchConfig describes the backend that searches the text of the
// notes.
type FulltextSearchConfig struct {
	// Provider is the name of the backend of the search.
	//
	// The upstream backend names three of them, and its example of the
	// configuration documents the three
	// (`.config/example.yml` of the upstream tree): `sqlLike`,
	// `sqlPgroonga` and `meilisearch`.
	//
	// The two providers of SQL ask the database for the same pattern of LIKE
	// and differ in what the database does with the pattern:
	//
	//	sqlLike      reads every note that the search may return
	//	sqlPgroonga  reads the index of pgroonga, and every note it names
	//
	// The second one is the one that makes a search of Chinese notes fast.
	// The full text search of PostgreSQL holds the words of a language that
	// writes spaces between them, and a run of Chinese characters is a
	// single word to it, so no dictionary of it finds a part of the run.
	// pgroonga cuts the text into pairs of characters instead, and it
	// answers the pattern of LIKE with the notes that hold the pattern
	// (docs/chinese-search.md holds the measurement of it).
	//
	// The provider is not a different way of matching: the port asks for the
	// pattern of LIKE either way, and the provider only says whether the
	// instance has the index to read. The upstream backend hands the text to
	// the query language of Groonga for `sqlPgroonga`, which matches
	// different notes than its own `sqlLike`, and that difference is the one
	// thing a client would notice.
	//
	// The third provider is `meilisearch`: the text of the notes is searched
	// by a server of its own, which holds the index of it, rather than by the
	// database. The section `meilisearch` of the configuration names the
	// server, and it is required when the provider is named.
	Provider string `yaml:"provider"`
}

// The providers of the search of the notes that the port supports.
const (
	// FulltextSearchSQLLike searches the notes without an index, which is
	// the default of the upstream backend.
	FulltextSearchSQLLike = "sqlLike"
	// FulltextSearchSQLPgroonga searches the notes through the index of
	// pgroonga.
	FulltextSearchSQLPgroonga = "sqlPgroonga"
	// FulltextSearchMeilisearch searches the notes through the server of
	// Meilisearch that the configuration names.
	FulltextSearchMeilisearch = "meilisearch"
)

// The types of the external services an account may sign in with.
const (
	OAuthTypeGithub = "github"
	OAuthTypeGoogle = "google"
	OAuthTypeOIDC   = "oidc"
	OAuthTypeOAuth2 = "oauth2"
)

// The methods the token endpoint accepts the credentials of the instance by.
const (
	OAuthTokenAuthClientSecretPost  = "client_secret_post"
	OAuthTokenAuthClientSecretBasic = "client_secret_basic"
)

// OAuthConfig names the external services an account may sign in with or bind
// itself to.
type OAuthConfig struct {
	Providers []OAuthProviderConfig `yaml:"providers"`
}

// OAuthProviderConfig describes one external service.
//
// The type selects the defaults of the service: github and google use the
// built-in endpoints of them, oidc reads the endpoints from the discovery
// document of the issuer, and oauth2 uses the endpoints named here. Every
// endpoint, scope and claim may be overridden for a service of another host.
type OAuthProviderConfig struct {
	ID               string   `yaml:"id"`
	Type             string   `yaml:"type"`
	Name             string   `yaml:"name"`
	ClientID         string   `yaml:"clientId"`
	ClientSecret     string   `yaml:"clientSecret"`
	Scopes           []string `yaml:"scopes"`
	Issuer           string   `yaml:"issuer"`
	DiscoveryURL     string   `yaml:"discoveryUrl"`
	AuthorizationURL string   `yaml:"authorizationUrl"`
	TokenURL         string   `yaml:"tokenUrl"`
	UserinfoURL      string   `yaml:"userinfoUrl"`
	UserIDClaim      string   `yaml:"userIdClaim"`
	UsernameClaim    string   `yaml:"usernameClaim"`
	TokenAuthMethod  string   `yaml:"tokenAuthMethod"`
}

// FrontendConfig says where the build of the frontend is.
//
// The upstream backend reads the trees of the static files out of the
// directories of the build of the instance, and the port reads them out of
// the directories that this configuration names.
//
// The upstream backend names no such setting, because the build of the
// frontend always lies in the directories of the build of the instance. The
// port keeps the frontend in a repository of its own, so the directories are
// named here.
type FrontendConfig struct {
	// Dir holds the build of the frontend.
	//
	// It holds the trees that the port serves under the paths /vite/,
	// /embed_vite/ and /assets/, in the layout of the upstream backend:
	//
	//	<Dir>/vite/       the build of the frontend
	//	<Dir>/embed_vite/ the build of the embedded frontend
	//	<Dir>/dist/       the build that the service worker reads
	//	<Dir>/sw/         the build of the service worker
	//
	// It also holds the directory of the files that the frontend carries
	// with it, which the port serves under the path /client-assets/.
	Dir string `yaml:"dir"`

	// ClientDir holds the files that the frontend carries with it.
	//
	// It defaults to the directory of the client assets inside of Dir.
	ClientDir string `yaml:"clientDir"`

	// EmojiDir holds the pictures of the emoji of the instance.
	//
	// The upstream backend reads them out of the package of the assets of the
	// emoji, and the port reads them out of this directory. The directory
	// holds the two trees of them:
	//
	//	<EmojiDir>/fluent-emoji/ the pictures of the emoji of Fluent
	//	<EmojiDir>/twemoji/      the pictures of the emoji of Twemoji
	EmojiDir string `yaml:"emojiDir"`
}

// ProfileConfig says where the profile of the instance is served.
//
// The two addresses are settings of this port and not of the upstream backend,
// which serves no profile at all. Both are empty by default, and the empty
// address is the setting that serves nothing:
//
//   - The profile of the runtime holds the stack of every goroutine, the command
//     line of the process and the heap. It is read by an operator who is asked to
//     look at an instance that is slow, and it is not a part of the answer of the
//     instance to its callers.
//
//   - The variables of the process hold the counters of the process, which the
//     monitor of the instance polls rather than reads on demand.
//
// Both are switched off by default rather than served on the loopback by default,
// because a default that opens a port is a port that opens on every installation
// of the instance, and because the loopback of the machine is not the loopback of
// the container of the instance: the address of the container is the address of
// the network of the host of it under some of the runtimes, and the profile of an
// instance is the whole of the memory of it. An operator who wants the profile
// names the addresses, and the instance refuses an address that is not a loopback
// one (see `obs.ErrNotLoopback`).
type ProfileConfig struct {
	// Addr is the address of the profile of the runtime.
	//
	// The plan names the port 9464 of the loopback of the machine, which is the
	// port that GoToSocial serves the profile of its instance on
	// (../docs/plan/04-architecture-hardening.md, stage A1). It is written here
	// as the empty address, and an operator who wants it writes it.
	Addr string `yaml:"addr"`

	// VarsAddr is the address of the variables of the process.
	//
	// The plan names the port 9465 of the loopback of the machine, next to the
	// port of the profile (../docs/plan/04-architecture-hardening.md, section 3
	// of the execution notes). It is written here as the empty address for the
	// reason that Addr writes down.
	VarsAddr string `yaml:"varsAddr"`
}

// MetricsConfig says where the measures of the instance are served.
//
// It is a setting of this port and not of the upstream backend. The address is
// empty by default, which serves nothing, because the measures of an instance are
// read by the monitor of the operator and by nothing of the wire: the upstream
// client asks for no path of them, and a port that is open on every installation
// of the instance is a port that the plan of the deployment did not account for
// (../docs/plan/04-architecture-hardening.md, decision 4 of section 7: the
// measures are served on an address of their own, as GoToSocial serves them).
type MetricsConfig struct {
	// Addr is the address of the measures of the instance.
	//
	// The plan names the port 9466 of the loopback of the machine
	// (../docs/plan/04-architecture-hardening.md, stage A3), and the address is
	// written here as the empty address.
	Addr string `yaml:"addr"`
}

// CaptchaConfig configures the built-in Cap-compatible challenge service.
//
// Every field is a setting of this port and not of the upstream backend,
// which runs no built-in challenge service. A zero field keeps the default
// of the reference server of Cap: fifty challenges, thirty two bytes of salt,
// difficulty four, a challenge that lives ten minutes, a token that lives
// twenty minutes and at most ten thousand pending items.
type CaptchaConfig struct {
	// ChallengeCount is the number of challenges of one challenge token.
	ChallengeCount int `yaml:"challengeCount"`
	// ChallengeSize is the size in bytes of each salt.
	ChallengeSize int `yaml:"challengeSize"`
	// ChallengeDifficulty is the number of hex digits a solution must match.
	ChallengeDifficulty int `yaml:"challengeDifficulty"`
	// ChallengeTTLSeconds is the lifetime of a challenge token, in seconds.
	ChallengeTTLSeconds int `yaml:"challengeTtlSeconds"`
	// TokenTTLSeconds is the lifetime of a verified token, in seconds.
	TokenTTLSeconds int `yaml:"tokenTtlSeconds"`
	// MaxPending bounds the number of pending challenges and tokens the
	// service holds in memory.
	MaxPending int `yaml:"maxPending"`
	// GateTTLSeconds is how long a passed open-screen gate stays valid, in
	// seconds. A nil value keeps the default of one day, and zero turns the
	// gate off.
	GateTTLSeconds *int `yaml:"gateTtlSeconds"`
}

// Config is the whole instance configuration.
type Config struct {
	URL  string `yaml:"url"`
	Host string `yaml:"host"`
	Port int    `yaml:"port"`

	// LogLevel is the least serious level the instance writes to stderr.
	//
	// Empty asks for info, which is the level of the instance before this
	// setting existed. debug, info, warn and error are accepted. A busy
	// instance writes one request line per request at info, and an operator
	// that keeps only warnings and errors names warn or error here.
	LogLevel string `yaml:"logLevel"`

	// Listen is the address the server binds to.
	//
	// It is a setting of this port and not of the upstream backend, which
	// names no address at all and binds every interface unconditionally
	// (`fastify.listen({ port, host: '0.0.0.0' })`,
	// packages/backend/src/server/ServerService.ts). The port may not do the
	// same, because Host names the instance rather than the interface here:
	// the manifest takes its short name from Host and the identicon route
	// reads it as the domain of the accounts it draws, so a Host of 0.0.0.0
	// would give the instance the name of a wildcard.
	//
	// Empty asks for Host, which is the address that was bound before this
	// setting existed. The deployment that wants the instance on the network
	// of the machine, the way the upstream backend always is, names
	// `listen: 0.0.0.0` and keeps Host for the domain.
	Listen string `yaml:"listen"`

	Socket      string `yaml:"socket"`
	ChmodSocket string `yaml:"chmodSocket"`
	TrustProxy  any    `yaml:"trustProxy"`

	// EnableIPRateLimit turns the rate limit of the sign in route on.
	//
	// It is a pointer, because the upstream implementation enables the rate
	// limit unless the configuration turns it off explicitly.
	EnableIPRateLimit *bool `yaml:"enableIpRateLimit"`
	DisableHsts       bool  `yaml:"disableHsts"`

	DB             DBConfig        `yaml:"db"`
	DBReplications bool            `yaml:"dbReplications"`
	DBSlaves       []DBSlaveConfig `yaml:"dbSlaves"`

	Redis             RedisConfig  `yaml:"redis"`
	RedisForPubsub    *RedisConfig `yaml:"redisForPubsub"`
	RedisForJobQueue  *RedisConfig `yaml:"redisForJobQueue"`
	RedisForTimelines *RedisConfig `yaml:"redisForTimelines"`
	RedisForReactions *RedisConfig `yaml:"redisForReactions"`

	Meilisearch *MeilisearchConfig `yaml:"meilisearch"`

	// FulltextSearch says how the text of the notes is searched.
	FulltextSearch FulltextSearchConfig `yaml:"fulltextSearch"`

	// OAuth names the external services an account may sign in with.
	OAuth OAuthConfig `yaml:"oauth"`

	// Drive says where the files of the drive are stored.
	Drive DriveConfig `yaml:"drive"`

	// Frontend says where the build of the frontend is.
	Frontend FrontendConfig `yaml:"frontend"`

	// Profile says where the profile of the instance is served, and both of
	// its addresses are empty by default.
	Profile ProfileConfig `yaml:"profile"`

	// Metrics says where the measures of the instance are served, and its
	// address is empty by default.
	Metrics MetricsConfig `yaml:"metrics"`

	// Captcha configures the built-in Cap-compatible challenge service.
	Captcha CaptchaConfig `yaml:"captcha"`

	// Updater configures the optional local upgrade service.
	Updater UpdaterConfig `yaml:"updater"`

	Proxy            string   `yaml:"proxy"`
	ProxySMTP        string   `yaml:"proxySmtp"`
	ProxyBypassHosts []string `yaml:"proxyBypassHosts"`

	// AllowedPrivateNetworks holds the networks the instance may read the
	// addresses of other instances of.
	//
	// The upstream backend names it the same way, and it keeps the feeds of
	// the other networks away from the instance.
	AllowedPrivateNetworks []string `yaml:"allowedPrivateNetworks"`

	// FederationAllowHTTP tells the instance to read the documents of the
	// federation, and the WebFinger of them, over the plain web as well.
	//
	// The upstream backend decides it with the variable `NODE_ENV` and with
	// `MISSKEY_WEBFINGER_USE_HTTP`, which a deployment of the port does not
	// set. The setting is off until the operator turns it on: an instance of
	// a machine of a local network, or of a test, is the one that needs it,
	// because it has no certificate that the other instances trust.
	FederationAllowHTTP bool `yaml:"federationAllowHttp"`

	MediaProxy              string `yaml:"mediaProxy"`
	VideoThumbnailGenerator string `yaml:"videoThumbnailGenerator"`

	// SentryForFrontend tells the client of the instance where to send the
	// errors of the browser.
	//
	// The upstream backend names the setting the same way
	// (packages/backend/src/config.ts), and it holds the address of the
	// project of Sentry and the options of the library of it.
	//
	// The setting is empty when the instance sends its errors nowhere,
	// and that is the default of it: an instance that is not watched by
	// anybody has no project of Sentry.
	SentryForFrontend *SentryFrontendConfig `yaml:"sentryForFrontend"`

	// Mode names the way the instance runs: auto, standalone or full.
	//
	// The empty setting means auto, which keeps the behaviour the port has
	// always had: a Redis for the queues of the jobs means the mode full,
	// and no Redis means the mode standalone. The mode full refuses to
	// start when the Redis it needs is not there, and the mode standalone
	// reports the capabilities it does not carry.
	Mode string `yaml:"mode"`

	ID string `yaml:"id"`

	OutgoingAddress       string `yaml:"outgoingAddress"`
	OutgoingAddressFamily string `yaml:"outgoingAddressFamily"`

	MaxFileSize    int64 `yaml:"maxFileSize"`
	ThreadPoolSize int   `yaml:"threadPoolSize"`

	// PerUserNotificationsMaxCount is the number of the notifications a user
	// keeps.
	//
	// The upstream backend keeps them in a stream of Redis and lets the old
	// ones fall out of it. This port keeps them in the database of the
	// instance and lets the old ones fall out of it too, so it needs the same
	// limit.
	PerUserNotificationsMaxCount int `yaml:"perUserNotificationsMaxCount"`

	DeliverJobConcurrency      int `yaml:"deliverJobConcurrency"`
	InboxJobConcurrency        int `yaml:"inboxJobConcurrency"`
	RelationshipJobConcurrency int `yaml:"relationshipJobConcurrency"`
	DeliverJobPerSec           int `yaml:"deliverJobPerSec"`
	InboxJobPerSec             int `yaml:"inboxJobPerSec"`
	RelationshipJobPerSec      int `yaml:"relationshipJobPerSec"`
	DeliverJobMaxAttempts      int `yaml:"deliverJobMaxAttempts"`
	InboxJobMaxAttempts        int `yaml:"inboxJobMaxAttempts"`

	IAmAGod bool `yaml:"iAmAGod"`

	// SetupPassword is the password that the first account of a fresh
	// instance needs.
	//
	// The upstream backend names it the same way, and it uses it for the
	// endpoint that makes the first account.
	SetupPassword string `yaml:"setupPassword"`

	// Federation related settings are accepted for compatibility with the
	// upstream configuration file but are ignored: the settings that decide
	// which instances the instance federates with live in the table of the
	// settings of the instance, and the administration reads and writes them
	// there.
	//
	// The upstream backend holds those settings in the table of the settings
	// of the instance as well, and the port reads the table only, so that the
	// administration of the instance can change them without a restart.
	//
	// The decoder of the configuration file accepts the keys it does not
	// know, so a configuration file of the upstream backend loads here.
	//
	// Source: packages/backend/src/models/json-schema/meta.ts,
	// packages/backend/src/server/api/endpoints/admin/update-meta.ts
}

// ErrNoConfig is returned when the configuration file does not exist.
var ErrNoConfig = errors.New("config: configuration file not found")

// Load reads and validates the configuration file at path.
//
// An empty path falls back to DefaultPath. Missing files are reported as
// ErrNoConfig so that the caller can decide whether to run with defaults.
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultPath
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", ErrNoConfig, path)
		}
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}

	cfg := &Config{}
	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	dec.KnownFields(false)
	if err := dec.Decode(cfg); err != nil {
		return nil, fmt.Errorf("config: parse %s: %w", path, err)
	}

	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// applyDefaults fills in the values the upstream implementation defaults.
func (c *Config) applyDefaults() {
	if c.Port == 0 {
		c.Port = 3000
	}
	if c.Host == "" {
		c.Host = "localhost"
	}
	if c.DB.Port == 0 {
		c.DB.Port = 5432
	}
	if c.DB.User == "" {
		c.DB.User = "misskey"
	}
	if c.DB.DB == "" {
		c.DB.DB = "misskey"
	}
	if c.Redis.Port == 0 {
		c.Redis.Port = 6379
	}
	if c.ThreadPoolSize == 0 {
		c.ThreadPoolSize = 4
	}
	if c.MaxFileSize == 0 {
		c.MaxFileSize = 50 * 1024 * 1024
	}
	if c.Frontend.Dir == "" {
		c.Frontend.Dir = "./frontend/dist/"
	}
	if c.Frontend.ClientDir == "" {
		c.Frontend.ClientDir = filepath.Join(c.Frontend.Dir, "client")
	}
	c.applyUpdaterDefaults()

	// The upstream backend reads an empty provider as `sqlLike`
	// (packages/backend/src/core/SearchService.ts:133), and so does the port.
	if c.FulltextSearch.Provider == "" {
		c.FulltextSearch.Provider = FulltextSearchSQLLike
	}
}

// Validate reports whether the configuration is usable.
func (c *Config) Validate() error {
	if c.DB.Host == "" {
		return errors.New("config: db.host is required")
	}
	if c.Redis.Host == "" {
		return errors.New("config: redis.host is required")
	}
	if c.Port < 0 || c.Port > 65535 {
		return fmt.Errorf("config: port %d is out of range", c.Port)
	}
	if !validLogLevel(c.LogLevel) {
		return fmt.Errorf("config: logLevel %q: name debug, info, warn or error", c.LogLevel)
	}

	// A provider the port cannot serve is refused rather than read as one of
	// the ones it has: an instance that searched its notes with another
	// backend than the one it was asked to search them with would answer
	// with other notes, and the operator would read the difference as a bug
	// of the search.
	switch c.FulltextSearch.Provider {
	case FulltextSearchSQLLike, FulltextSearchSQLPgroonga:
	case FulltextSearchMeilisearch:
		if err := c.validateMeilisearch(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("config: fulltextSearch.provider %q: name %s, %s or %s",
			c.FulltextSearch.Provider, FulltextSearchSQLLike, FulltextSearchSQLPgroonga, FulltextSearchMeilisearch)
	}

	if err := c.validateOAuth(); err != nil {
		return err
	}
	if err := c.validateCaptcha(); err != nil {
		return err
	}
	if err := c.validateUpdater(); err != nil {
		return err
	}
	return c.validateDrive()
}

// validateCaptcha reports whether the configuration of the built-in
// challenge service is usable. A zero field keeps the default.
func (c *Config) validateCaptcha() error {
	if c.Captcha.ChallengeCount < 0 || c.Captcha.ChallengeCount > 10000 {
		return fmt.Errorf("config: captcha.challengeCount %d is out of range", c.Captcha.ChallengeCount)
	}
	if c.Captcha.ChallengeSize < 0 || c.Captcha.ChallengeSize > 256 {
		return fmt.Errorf("config: captcha.challengeSize %d is out of range", c.Captcha.ChallengeSize)
	}
	if c.Captcha.ChallengeDifficulty < 0 || c.Captcha.ChallengeDifficulty > 16 {
		return fmt.Errorf("config: captcha.challengeDifficulty %d is out of range", c.Captcha.ChallengeDifficulty)
	}
	if c.Captcha.ChallengeTTLSeconds < 0 {
		return fmt.Errorf("config: captcha.challengeTtlSeconds %d must not be negative", c.Captcha.ChallengeTTLSeconds)
	}
	if c.Captcha.TokenTTLSeconds < 0 {
		return fmt.Errorf("config: captcha.tokenTtlSeconds %d must not be negative", c.Captcha.TokenTTLSeconds)
	}
	if c.Captcha.MaxPending < 0 || c.Captcha.MaxPending > 1000000 {
		return fmt.Errorf("config: captcha.maxPending %d is out of range", c.Captcha.MaxPending)
	}
	if c.Captcha.GateTTLSeconds != nil && *c.Captcha.GateTTLSeconds < 0 {
		return fmt.Errorf("config: captcha.gateTtlSeconds %d must not be negative", *c.Captcha.GateTTLSeconds)
	}
	return nil
}

// CaptchaGateTTL is how long a browser that passed the open-screen human
// verification may open the instance without asking again. Zero disables the
// gate.
func (c *Config) CaptchaGateTTL() time.Duration {
	if c == nil {
		return 0
	}
	if c.Captcha.GateTTLSeconds == nil {
		return 24 * time.Hour
	}
	if *c.Captcha.GateTTLSeconds <= 0 {
		return 0
	}
	return time.Duration(*c.Captcha.GateTTLSeconds) * time.Second
}

// validateOAuth reports whether the configuration of the external sign in
// services is usable.
func (c *Config) validateOAuth() error {
	seen := map[string]bool{}
	for i := range c.OAuth.Providers {
		p := &c.OAuth.Providers[i]
		p.ID = strings.TrimSpace(p.ID)
		if !validOAuthProviderID(p.ID) {
			return fmt.Errorf("config: oauth.providers[%d].id %q: name lowercase letters, digits, '-' and '_'", i, p.ID)
		}
		if seen[p.ID] {
			return fmt.Errorf("config: oauth.providers: duplicate id %q", p.ID)
		}
		seen[p.ID] = true

		p.Type = strings.ToLower(strings.TrimSpace(p.Type))
		if p.Type == "" {
			if p.ID == OAuthTypeGithub || p.ID == OAuthTypeGoogle {
				p.Type = p.ID
			} else {
				return fmt.Errorf("config: oauth.providers.%s.type is required", p.ID)
			}
		}
		switch p.Type {
		case OAuthTypeGithub, OAuthTypeGoogle, OAuthTypeOIDC, OAuthTypeOAuth2:
		default:
			return fmt.Errorf("config: oauth.providers.%s.type %q: name %s, %s, %s or %s",
				p.ID, p.Type, OAuthTypeGithub, OAuthTypeGoogle, OAuthTypeOIDC, OAuthTypeOAuth2)
		}

		p.Name = strings.TrimSpace(p.Name)
		p.ClientID = strings.TrimSpace(p.ClientID)
		if (p.ClientID == "") != (p.ClientSecret == "") {
			return fmt.Errorf("config: oauth.providers.%s: name both clientId and clientSecret", p.ID)
		}
		if p.Type != OAuthTypeGithub && p.Type != OAuthTypeGoogle &&
			(p.ClientID == "" || p.ClientSecret == "") {
			return fmt.Errorf("config: oauth.providers.%s: clientId and clientSecret are required", p.ID)
		}

		scopes := make([]string, 0, len(p.Scopes))
		for _, scope := range p.Scopes {
			if scope = strings.TrimSpace(scope); scope != "" {
				scopes = append(scopes, scope)
			}
		}
		p.Scopes = scopes

		p.Issuer = strings.TrimSpace(p.Issuer)
		p.DiscoveryURL = strings.TrimSpace(p.DiscoveryURL)
		p.AuthorizationURL = strings.TrimSpace(p.AuthorizationURL)
		p.TokenURL = strings.TrimSpace(p.TokenURL)
		p.UserinfoURL = strings.TrimSpace(p.UserinfoURL)
		p.UserIDClaim = strings.TrimSpace(p.UserIDClaim)
		p.UsernameClaim = strings.TrimSpace(p.UsernameClaim)
		p.TokenAuthMethod = strings.ToLower(strings.TrimSpace(p.TokenAuthMethod))
		if p.TokenAuthMethod == "" {
			p.TokenAuthMethod = OAuthTokenAuthClientSecretPost
		}
		switch p.TokenAuthMethod {
		case OAuthTokenAuthClientSecretPost, OAuthTokenAuthClientSecretBasic:
		default:
			return fmt.Errorf("config: oauth.providers.%s.tokenAuthMethod %q: name %s or %s",
				p.ID, p.TokenAuthMethod, OAuthTokenAuthClientSecretPost, OAuthTokenAuthClientSecretBasic)
		}

		for name, value := range map[string]string{
			"issuer":           p.Issuer,
			"discoveryUrl":     p.DiscoveryURL,
			"authorizationUrl": p.AuthorizationURL,
			"tokenUrl":         p.TokenURL,
			"userinfoUrl":      p.UserinfoURL,
		} {
			if value != "" && !ValidOAuthURL(value) {
				return fmt.Errorf("config: oauth.providers.%s.%s %q: name an absolute https address (http is only allowed for a loopback host)", p.ID, name, value)
			}
		}

		switch p.Type {
		case OAuthTypeOIDC:
			if p.Issuer == "" && p.DiscoveryURL == "" {
				return fmt.Errorf("config: oauth.providers.%s: issuer or discoveryUrl is required", p.ID)
			}
		case OAuthTypeOAuth2:
			if p.AuthorizationURL == "" {
				return fmt.Errorf("config: oauth.providers.%s.authorizationUrl is required", p.ID)
			}
			if p.TokenURL == "" {
				return fmt.Errorf("config: oauth.providers.%s.tokenUrl is required", p.ID)
			}
			if p.UserinfoURL == "" {
				return fmt.Errorf("config: oauth.providers.%s.userinfoUrl is required", p.ID)
			}
		}
	}
	return nil
}

// validOAuthProviderID reports whether the identifier is usable in a path and
// a parameter.
func validOAuthProviderID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for i, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case i > 0 && (r == '-' || r == '_'):
		default:
			return false
		}
	}
	return true
}

// ValidOAuthURL reports whether the value is an absolute address of the OAuth
// provider that may carry the credentials of the instance. HTTP is accepted
// only for a loopback host, so the authorization code and the client secret
// never cross the network in the clear.
func ValidOAuthURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return true
	case "http":
		host := parsed.Hostname()
		if strings.EqualFold(host, "localhost") {
			return true
		}
		ip := net.ParseIP(host)
		return ip != nil && ip.IsLoopback()
	default:
		return false
	}
}

// validateDrive reports whether the configuration of the drive is usable.
func (c *Config) validateDrive() error {
	if c.Drive.StorageBackend != nil {
		*c.Drive.StorageBackend = strings.TrimSpace(*c.Drive.StorageBackend)
		switch *c.Drive.StorageBackend {
		case "", "local", "s3", "webdav", "sftp", "ftps":
		default:
			return fmt.Errorf("config: drive.storageBackend %q: name local, s3, webdav, sftp or ftps",
				*c.Drive.StorageBackend)
		}
	}
	if c.Drive.ObjectStorage != nil && c.Drive.ObjectStorage.Port != nil &&
		(*c.Drive.ObjectStorage.Port < 0 || *c.Drive.ObjectStorage.Port > 65535) {
		return fmt.Errorf("config: drive.objectStorage.port %d is out of range",
			*c.Drive.ObjectStorage.Port)
	}
	if c.Drive.StorageConfig != nil {
		if _, err := json.Marshal(c.Drive.StorageConfig); err != nil {
			return fmt.Errorf("config: drive.storageConfig: %w", err)
		}
	}
	return nil
}

// validateMeilisearch reports whether the configuration of Meilisearch is
// usable.
//
// The rules are the ones of the upstream GlobalModule: the server is required
// when the provider is named, and the instance does not start without it. The
// port refuses an incomplete section rather than searching the notes of an
// instance with a server that the operator did not name.
func (c *Config) validateMeilisearch() error {
	if c.Meilisearch == nil {
		return errors.New("config: fulltextSearch.provider meilisearch: the section meilisearch is required")
	}
	if c.Meilisearch.Host == "" {
		return errors.New("config: meilisearch.host is required")
	}
	if c.Meilisearch.Port == "" {
		c.Meilisearch.Port = "7700"
	}
	if c.Meilisearch.Index == "" {
		return errors.New("config: meilisearch.index is required")
	}

	// The upstream backend reads an absent scope as `local`, and so does the
	// port: an instance of its own does not search the notes of another one.
	if c.Meilisearch.Scope == "" {
		c.Meilisearch.Scope = "local"
	}
	switch c.Meilisearch.Scope {
	case "local", "global":
	default:
		return fmt.Errorf("config: meilisearch.scope %q: name local or global", c.Meilisearch.Scope)
	}

	return nil
}

// SearchesWithPgroonga reports whether the configuration asks for the index of
// pgroonga.
func (c *Config) SearchesWithPgroonga() bool {
	return c.FulltextSearch.Provider == FulltextSearchSQLPgroonga
}

// SearchesWithMeilisearch reports whether the configuration searches the notes
// through Meilisearch.
func (c *Config) SearchesWithMeilisearch() bool {
	return c.FulltextSearch.Provider == FulltextSearchMeilisearch && c.Meilisearch != nil
}

// ListenAddress returns the address the server binds to.
//
// It answers Host when the configuration names no Listen, which is the
// address the instance bound before the setting existed.
func (c *Config) ListenAddress() string {
	if c.Listen != "" {
		return c.Listen
	}
	return c.Host
}

// SlogLevel answers with the level of the log that the configuration names.
//
// An unknown value is read as info here; Validate refuses it at start up, and
// a caller that holds a Config whose validation was skipped still gets a
// usable logger.
func (c *Config) SlogLevel() slog.Level {
	if c == nil {
		return slog.LevelInfo
	}
	switch strings.ToLower(strings.TrimSpace(c.LogLevel)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// validLogLevel reports whether the configured log level is one of the names
// of SlogLevel.
func validLogLevel(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "debug", "info", "warn", "warning", "error":
		return true
	default:
		return false
	}
}

// IPRateLimitEnabled reports whether the rate limit of the sign in route is
// on.
//
// The upstream implementation enables the rate limit unless the
// configuration turns it off explicitly.
func (c *Config) IPRateLimitEnabled() bool {
	return c.EnableIPRateLimit == nil || *c.EnableIPRateLimit
}

// MediaProxyURL returns the address of the proxy of the media of the instance.
//
// The rules are the ones of the upstream backend, which uses the proxy of the
// outside when the configuration names one, and the proxy of the instance
// itself otherwise.
func (c *Config) MediaProxyURL() string {
	if c.MediaProxy != "" {
		return strings.TrimSuffix(c.MediaProxy, "/")
	}
	if c.URL != "" {
		return strings.TrimSuffix(c.URL, "/") + "/proxy"
	}
	return "/proxy"
}

// ExternalMediaProxyEnabled reports whether the instance sends the pictures of
// the outside to the proxy of the outside.
//
// The rules are the ones of the upstream backend, which turns it on when the
// configuration names a proxy of the media that is not the proxy of the
// instance itself.
func (c *Config) ExternalMediaProxyEnabled() bool {
	if c.MediaProxy == "" {
		return false
	}
	external := strings.TrimSuffix(c.MediaProxy, "/")
	internal := strings.TrimSuffix(c.URL, "/") + "/proxy"
	return external != internal
}

// FrontendViteDir returns the directory that holds the build of the frontend.
//
// The upstream backend reads it out of the directory of the build of the
// instance, under the name `_frontend_vite_`, and the port reads it out of the
// directory of the build of the frontend, under the name `vite`.
func (c *Config) FrontendViteDir() string {
	return filepath.Join(c.Frontend.Dir, "vite")
}

// FrontendEmbedViteDir returns the directory that holds the build of the
// embedded frontend.
//
// The upstream backend reads it out of the directory of the build of the
// instance, under the name `_frontend_embed_vite_`, and the port reads it out
// of the directory of the build of the frontend, under the name `embed_vite`.
func (c *Config) FrontendEmbedViteDir() string {
	return filepath.Join(c.Frontend.Dir, "embed_vite")
}

// FrontendDistDir returns the directory that holds the build of the frontend
// that the service worker reads.
//
// The upstream backend reads it out of the directory of the build of the
// instance, under the name `_frontend_dist_`, and the port reads it out of the
// directory of the build of the frontend, under the name `dist`.
func (c *Config) FrontendDistDir() string {
	return filepath.Join(c.Frontend.Dir, "dist")
}

// FrontendServiceWorkerDir returns the directory that holds the build of the
// service worker.
//
// The upstream backend reads it out of the directory of the build of the
// instance, under the name `_sw_dist_`, and the port reads it out of the
// directory of the build of the frontend, under the name `sw`.
func (c *Config) FrontendServiceWorkerDir() string {
	return filepath.Join(c.Frontend.Dir, "sw")
}

// FluentEmojiDir returns the directory that holds the pictures of the emoji
// of Fluent.
//
// The upstream backend reads them out of the package of the assets of the
// emoji, and the port reads them out of the directory of the assets of the
// emoji.
func (c *Config) FluentEmojiDir() string {
	return filepath.Join(c.Frontend.EmojiDir, "fluent-emoji")
}

// TwemojiDir returns the directory that holds the pictures of the emoji of
// Twemoji.
//
// The upstream backend reads them out of the package of the assets of the
// emoji, and the port reads them out of the directory of the assets of the
// emoji.
func (c *Config) TwemojiDir() string {
	return filepath.Join(c.Frontend.EmojiDir, "twemoji")
}

// PostgresDSN renders the primary database connection string.
func (c *Config) PostgresDSN() string {
	return fmt.Sprintf("host=%s port=%d dbname=%s user=%s password=%s sslmode=disable",
		c.DB.Host, c.DB.Port, c.DB.DB, c.DB.User, c.DB.Pass)
}

// RedisAddr renders the address of the main Redis connection.
func (c *Config) RedisAddr() string {
	return fmt.Sprintf("%s:%d", c.Redis.Host, c.Redis.Port)
}

// RedisOptions renders the choices of the connection to the Redis of the
// queues.
//
// The rules are the ones of the upstream convertRedisOptions
// (packages/backend/src/config.ts): the password of the setting, the number
// of the database, and the address of the server.
func (c *Config) RedisOptions() RedisOptions {
	return RedisOptions{
		Host:     c.Redis.Host,
		Port:     c.Redis.Port,
		DB:       c.Redis.DB,
		Password: c.Redis.Pass,
	}
}

// RedisOptions describes a connection to a Redis server.
type RedisOptions struct {
	// Host is the host of the Redis server.
	Host string

	// Port is the port of the Redis server.
	Port int

	// DB is the number of the database of the Redis server.
	DB int

	// Password is the password of the Redis server.
	Password string
}

// Addr renders the address of the Redis server.
//
// The rules are the ones of the upstream convertRedisOptions
// (packages/backend/src/config.ts), which names the server by its host and
// its port.
func (o RedisOptions) Addr() string {
	return fmt.Sprintf("%s:%d", o.Host, o.Port)
}

// JobQueueRedis returns the choices of the connection to the Redis of the
// queues of the instance.
//
// The rules are the ones of the upstream config
// (packages/backend/src/config.ts): the queues use the Redis of the setting
// `redisForJobQueue`, and they fall back to the Redis of the setting
// `redis` when the configuration names none.
func (c *Config) JobQueueRedis() RedisOptions {
	if c.RedisForJobQueue == nil {
		return c.RedisOptions()
	}
	return RedisOptions{
		Host:     c.RedisForJobQueue.Host,
		Port:     c.RedisForJobQueue.Port,
		DB:       c.RedisForJobQueue.DB,
		Password: c.RedisForJobQueue.Pass,
	}
}

// JobQueueRedisPrefix returns the prefix of the keys of the queues of the
// instance.
//
// The rules are the ones of the upstream baseQueueOptions
// (packages/backend/src/queue/const.ts): the prefix of the setting
// `redisForJobQueue`, and it is empty when the configuration names none.
func (c *Config) JobQueueRedisPrefix() string {
	if c.RedisForJobQueue == nil {
		return c.Redis.Prefix
	}
	return c.RedisForJobQueue.Prefix
}

// PubsubRedis returns the choices of the connection to the Redis of the
// publish and subscribe channel of the instance.
//
// The rules are the ones of the upstream config: the channel uses the Redis
// of the setting `redisForPubsub`, and it falls back to the Redis of the
// setting `redis` when the configuration names none.
func (c *Config) PubsubRedis() RedisOptions {
	if c.RedisForPubsub == nil {
		return c.RedisOptions()
	}
	return RedisOptions{
		Host:     c.RedisForPubsub.Host,
		Port:     c.RedisForPubsub.Port,
		DB:       c.RedisForPubsub.DB,
		Password: c.RedisForPubsub.Pass,
	}
}

// TimelinesRedis returns the choices of the connection to the Redis that
// caches the timelines of the instance.
//
// The rules are the ones of the upstream config
// (packages/backend/src/config.ts): the cache uses the Redis of the setting
// `redisForTimelines`, and it falls back to the Redis of the setting `redis`
// when the configuration names none.
func (c *Config) TimelinesRedis() RedisOptions {
	if c.RedisForTimelines == nil {
		return c.RedisOptions()
	}
	return RedisOptions{
		Host:     c.RedisForTimelines.Host,
		Port:     c.RedisForTimelines.Port,
		DB:       c.RedisForTimelines.DB,
		Password: c.RedisForTimelines.Pass,
	}
}

// TimelinesRedisPrefix returns the prefix of the keys of the timeline cache.
//
// The rules are the ones of the upstream convertRedisOptions: the prefix of
// the setting `redisForTimelines`, and the prefix of the setting `redis` when
// the configuration names no Redis for the timelines.
func (c *Config) TimelinesRedisPrefix() string {
	if c.RedisForTimelines == nil {
		return c.Redis.Prefix
	}
	return c.RedisForTimelines.Prefix
}

// ReactionsRedis returns the choices of the connection to the Redis that keeps
// the buffered reactions of the instance.
//
// The rules are the ones of the upstream config
// (packages/backend/src/config.ts): the buffering uses the Redis of the setting
// `redisForReactions`, and it falls back to the Redis of the setting `redis`
// when the configuration names none.
func (c *Config) ReactionsRedis() RedisOptions {
	if c.RedisForReactions == nil {
		return c.RedisOptions()
	}
	return RedisOptions{
		Host:     c.RedisForReactions.Host,
		Port:     c.RedisForReactions.Port,
		DB:       c.RedisForReactions.DB,
		Password: c.RedisForReactions.Pass,
	}
}

// ReactionsRedisPrefix returns the prefix of the keys of the buffered
// reactions.
//
// The rules are the ones of the upstream convertRedisOptions
// (packages/backend/src/config.ts): the prefix of the setting
// `redisForReactions`, and the prefix of the setting `redis` when the
// configuration names no Redis for the reactions.
func (c *Config) ReactionsRedisPrefix() string {
	if c.RedisForReactions == nil {
		return c.Redis.Prefix
	}
	return c.RedisForReactions.Prefix
}

// DeliverJobAttempts returns the number of the attempts that may be made for
// a job of the delivery.
//
// The rules are the ones of the upstream QueueService
// (packages/backend/src/core/QueueService.ts): the setting
// `deliverJobMaxAttempts` names the number of the attempts, and it is twelve
// when the configuration names none.
func (c *Config) DeliverJobAttempts() int {
	if c.DeliverJobMaxAttempts <= 0 {
		return 12
	}
	return c.DeliverJobMaxAttempts
}

// InboxJobAttempts returns the number of the attempts that may be made for a
// job of the inbox.
//
// The rules are the ones of the upstream QueueService
// (packages/backend/src/core/QueueService.ts): the setting
// `inboxJobMaxAttempts` names the number of the attempts, and it is eight
// when the configuration names none.
func (c *Config) InboxJobAttempts() int {
	if c.InboxJobMaxAttempts <= 0 {
		return 8
	}
	return c.InboxJobMaxAttempts
}

// ProfileAddr returns the address of the profile of the runtime, or the empty
// string when the profile is switched off.
//
// The plan names the port 9464 of the loopback of the machine
// (../docs/plan/04-architecture-hardening.md, stage A1), and the setting is empty
// rather than that address, because a profile that is served by default is a
// profile that is served on every installation of the instance.
//
//	profile:
//	  addr: 127.0.0.1:9464
func (c *Config) ProfileAddr() string {
	return strings.TrimSpace(c.Profile.Addr)
}

// ProfileVarsAddr returns the address of the variables of the process, or the
// empty string when they are switched off.
//
// The plan names the port 9465 of the loopback of the machine, next to the port of
// the profile (../docs/plan/04-architecture-hardening.md, section 3 of the
// execution notes), and the setting is empty for the reason that ProfileAddr
// writes down.
//
//	profile:
//	  varsAddr: 127.0.0.1:9465
func (c *Config) ProfileVarsAddr() string {
	return strings.TrimSpace(c.Profile.VarsAddr)
}

// MetricsAddr returns the address of the measures of the instance, or the empty
// string when the measures are switched off.
//
// The plan names the port 9466 of the loopback of the machine
// (../docs/plan/04-architecture-hardening.md, stage A3 and decision 4 of section
// 7), and the setting is empty rather than that address, because a port that is
// open on every installation of the instance is a port that the plan of the
// deployment did not account for.
//
//	metrics:
//	  addr: 127.0.0.1:9466
func (c *Config) MetricsAddr() string {
	return strings.TrimSpace(c.Metrics.Addr)
}

// DBMaxConns returns the number of the connections of the pool of the database.
//
// It answers with zero when the configuration names none, which asks for the size
// of the pool of the instance: eight times the processors of the machine,
// capped at 64 (`internal/db`, `connsPerProcs`, `maxDefaultConns`), the way
// GoToSocial sizes its pool. The number
// is not worked out here, because the processors that matter are the ones that the
// container allows, and the container is read by the start up of the instance
// (`internal/obs`, `SetContainerLimits`).
//
//	db:
//	  maxConns: 32
func (c *Config) DBMaxConns() int32 {
	if c.DB.MaxConns <= 0 {
		return 0
	}
	if c.DB.MaxConns > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(c.DB.MaxConns)
}

// DBMinConns returns the number of the connections that the pool keeps open, or
// zero when the configuration names none.
//
// Zero asks for a quarter of the pool (`internal/db`, `minConnShare`).
//
//	db:
//	  minConns: 8
func (c *Config) DBMinConns() int32 {
	if c.DB.MinConns <= 0 {
		return 0
	}
	if c.DB.MinConns > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(c.DB.MinConns)
}

// HealthTimeout returns the bound of the answer of the health probe.
//
// The probe is read by an orchestrator that kills the instance when the probe
// takes too long, so the bound is a constant of the port rather than a setting of
// the deployment (../docs/plan/04-architecture-hardening.md, stage A2).
func (c *Config) HealthTimeout() time.Duration {
	return time.Duration(healthTimeoutSeconds) * time.Second
}

// Find locates the configuration file by walking up from start.
func Find(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, DefaultPath)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoConfig
		}
		dir = parent
	}
}

// SentryFrontendConfig tells the client of the instance where to send the
// errors of the browser.
//
// The upstream backend holds the same shape
// (packages/backend/src/config.ts, `sentryForFrontend`):
//
//	sentryForFrontend:
//	  options:
//	    dsn: https://...@sentry.example.com/1
//	  vueIntegration: ...
//	  browserTracingIntegration: ...
//	  replayIntegration: ...
//
// The address of the project is the only part that the instance needs, and
// the three integrations are the parts that the upstream backend names and
// that the client of the instance reads.
type SentryFrontendConfig struct {
	// Options are the options of the library of Sentry.
	//
	// They hold the address of the project, which is the only part of
	// them that the instance needs to know about.
	Options map[string]any `yaml:"options"`

	// VueIntegration holds the options of the integration of the
	// framework of the client.
	VueIntegration map[string]any `yaml:"vueIntegration"`

	// BrowserTracingIntegration holds the options of the integration of
	// the tracing of the browser.
	BrowserTracingIntegration map[string]any `yaml:"browserTracingIntegration"`

	// ReplayIntegration holds the options of the integration of the
	// replay of the session of the browser.
	ReplayIntegration map[string]any `yaml:"replayIntegration"`
}

// SentryForFrontendOf answers with the setting of Sentry of the client.
//
// It answers with nothing when the instance names no setting or when the
// setting holds no address of a project: a setting without an address is a
// setting that sends the errors of the browser nowhere, and the client of the
// instance does not start the library of Sentry then.
func (c *Config) SentryForFrontendOf() *SentryFrontendConfig {
	if c == nil || c.SentryForFrontend == nil {
		return nil
	}

	if c.SentryForFrontend.Options == nil {
		return nil
	}
	if dsn, ok := c.SentryForFrontend.Options["dsn"].(string); !ok || dsn == "" {
		return nil
	}

	return c.SentryForFrontend
}
