/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package config

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// The template of the configuration file.
//
// The upstream backend ships a file of the example (`.config/example.yml`)
// that names every setting of it, and a fresh installation starts from a copy
// of it. The port writes the template instead, so that the operator gets a
// file that holds only the settings the port reads, and the keys that the
// upstream backend accepts but the port ignores are left out.
//
// The settings that the port reads are the ones of the upstream
// configuration file (packages/backend/src/config.ts), and the ones the port
// does not read are listed in the comment of the configuration file of the
// port (internal/config/config.go).
const template = `# Miuno — the configuration of the instance
#
# The keys of this file are the keys of the upstream configuration file
# (packages/backend/src/config.ts), so an installation of the upstream
# backend may be pointed at this backend without rewriting its configuration.
#
# The settings that the upstream backend keeps in the table of the settings of
# the instance are not here: the administration of the instance reads and
# writes them there.

# The address of the instance, as the user of it sees it.
url: http://localhost:3000

# The address the instance listens on.
host: localhost
port: 3000

# The least serious level written to stderr: debug, info, warn or error.
#
# logLevel: info

# The database of the instance.
db:
  host: localhost
  port: 5432
  db: misskey
  user: misskey
  pass: misskey

# The Redis of the instance. The queues of the instance keep their jobs in
# the Redis of the setting 'redisForJobQueue', and they fall back to the
# Redis of this setting when the configuration names none.
redis:
  host: localhost
  port: 6379

# The password that the first account of a fresh instance needs. It is not
# used after the first account is made.
#
# setupPassword: change-me

# The directory the files of the drive live in and the storage provider.
#
# The settings of this section take precedence over the storage settings the
# administration saves in the database. Leave the section out, or omit the
# storage fields, to keep following the administration page.
#
# storageBackend names local, s3, webdav, sftp or ftps. storageConfig holds
# the settings of the named backend, for example the url, username, password,
# root and prefix of a WebDAV server.
#
# The fields of objectStorage override the settings of the same name of the S3
# compatible object storage; useObjectStorage is the legacy switch between
# local and S3 storage.
#
# drive:
#   folder: ./files/
#   baseUrl: https://files.example.com
#   storageBackend: s3
#   storageConfig: {}
#   useObjectStorage: true
#   objectStorage:
#     bucket: miuno
#     prefix: drive
#     endpoint: s3.example.com
#     region: us-east-1
#     accessKey: CHANGE_ME
#     secretKey: CHANGE_ME
#     port: 443
#     useSSL: true
#     useProxy: true
#     setPublicRead: false
#     s3ForcePathStyle: true

# The number of the bytes a file of the drive may hold.
#
# maxFileSize: 52428800

# The number of the notifications an account keeps.
#
# perUserNotificationsMaxCount: 500

# The number of the attempts of a delivery of the federation.
#
# deliverJobMaxAttempts: 12

# The number of the attempts of an activity that the instance receives.
#
# inboxJobMaxAttempts: 8

# The addresses the instance may read the addresses of the other instances
# of. The feeds of the networks that are not listed here never reach the
# instance.
#
# allowedPrivateNetworks:
#   - 127.0.0.0/8

# The build of the frontend.
#
# The upstream backend has no such setting, because the build of the frontend
# always lies in the directories of the build of the instance. The port keeps
# the frontend in a repository of its own, so the directories of it are named
# here.
#
# The build of the frontend is copied into this directory by
# scripts/frontend-assets.ps1.
#
# frontend:
#   dir: ./frontend/dist/
#
# The directory the pictures of the emoji lie in. The pictures are far too
# many and far too big to be copied around, so the directory is named here
# and the instance reads them out of it.
#
# frontend:
#   emojiDir: ../web/packages/frontend/node_modules/@misskey-dev/emoji-assets/built

# How the text of the notes is searched.
#
# sqlLike (the default) reads every note that a search may return.
# sqlPgroonga reads the index of pgroonga instead, which is the one that makes
# a search of Chinese notes fast: the full text search of PostgreSQL holds the
# words of a language that writes spaces between them, and a run of Chinese
# characters is a single word to it.
#
# The two of them answer the same notes. sqlPgroonga needs the extension of
# pgroonga in the database and the index that the command 'miuno search-index'
# makes.
#
# fulltextSearch:
#   provider: sqlLike

# The built-in Cap-compatible proof-of-work challenge service. A zero field
# keeps the default of the reference server of Cap. The pending challenges
# and verified tokens live in the memory of one process, so a deployment with
# several instances needs sticky routing for the /cap/ routes or an external
# Cap server named in the administration.
#
# captcha:
#   challengeCount: 50
#   challengeSize: 32
#   challengeDifficulty: 4
#   challengeTtlSeconds: 600
#   tokenTtlSeconds: 1200
#   maxPending: 10000
#   gateTtlSeconds: 86400

# The optional local updater service. It is disabled by default and the core
# starts without it. The updater is a separate binary, systemd unit and Unix
# socket; install docs/updater.md before enabling this block.
#
# publicKeys lists root-managed minisign public key files used for local signed
# packages. The updater process loads and trusts those key files itself.
# releaseSource is the GitHub repository URL whose Releases provide the
# online version list and full packages for the current architecture.
#
# updater:
#   enabled: false
#   socket: /run/miuno-updater/updater.sock
#   channel: stable
#   releaseSource: https://github.com/example/miuno
#   publicKeys:
#     - /etc/miuno-updater/keys/release-1.pub

# The external services an account may sign in with or bind itself to.
#
# The type names the protocol: github and google use the built-in endpoint
# templates of the two services (credentials left out fall back to the meta
# settings saved by the administration), oidc reads the endpoints from the
# discovery document of the issuer, and oauth2 uses the endpoints named here.
# Every endpoint, scope and claim of a built-in template may be overridden.
#
# oauth:
#   providers:
#     - id: github
#       type: github
#       clientId: ""
#       clientSecret: ""
#     - id: google
#       type: google
#       clientId: ""
#       clientSecret: ""
#     - id: corp-oidc
#       type: oidc
#       name: Corporate SSO
#       issuer: https://sso.example.com
#       clientId: ""
#       clientSecret: ""
#       scopes: [openid, profile, email]
#     - id: corp-oauth2
#       type: oauth2
#       name: Corporate OAuth2
#       authorizationUrl: https://sso.example.com/oauth/authorize
#       tokenUrl: https://sso.example.com/oauth/token
#       userinfoUrl: https://sso.example.com/api/me
#       clientId: ""
#       clientSecret: ""
#       userIdClaim: id
#       usernameClaim: name
#       tokenAuthMethod: client_secret_post
`

// WriteTemplate writes the configuration file of a fresh instance at path.
//
// It refuses to overwrite a file that is already there, because the
// configuration of an instance holds its secrets and its address, and
// overwriting it would lose them.
func WriteTemplate(path string) error {
	if path == "" {
		path = DefaultPath
	}

	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("config: %s is already there", path)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("config: look at %s: %w", path, err)
	}

	if err := os.WriteFile(path, []byte(template), 0o600); err != nil {
		return fmt.Errorf("config: write %s: %w", path, err)
	}

	return nil
}

// The settings that hold a secret of the instance.
//
// They are left out of the rendering of the configuration, because the
// rendering is read by people and is sent to the administration of the
// instance.
//
// The names are the names of the settings of the configuration file of the
// port, and the ones of the sections that the upstream backend reads with
// their own names are named with the section in front of them.
var secretSettings = map[string]bool{
	"db.pass":                       true,
	"redis.pass":                    true,
	"redisForPubsub.pass":           true,
	"redisForJobQueue.pass":         true,
	"redisForTimelines.pass":        true,
	"redisForReactions.pass":        true,
	"meilisearch.apiKey":            true,
	"setupPassword":                 true,
	"drive.objectStorage.accessKey": true,
	"drive.objectStorage.secretKey": true,
}

// The settings that hold a value of their own even when it is the value that
// the instance uses anyway.
//
// The rate limit of the sign in route is on unless the configuration turns it
// off explicitly, so a configuration that says nothing about it and a
// configuration that says `false` are not the same. The rendering keeps it,
// so that the file of the settings does not turn the limit on again by
// accident.
//
// Source: packages/backend/src/config.ts
var explicitSettings = map[string]bool{
	"enableIpRateLimit": true,
}

// Render renders the configuration of the instance as the file of its
// settings.
//
// The file it writes is a configuration file of the port, so the instance can
// read it back.
//
// The rendering holds the settings that the instance uses, and not the fields
// of the structure of the configuration: a setting that the instance does not
// use is left out, and a setting that the instance fills in for itself is
// written with the value the instance uses.
//
// The secrets of the instance are left out, because the file of the settings
// is read by people.
//
// The settings are the ones of the upstream configuration file
// (packages/backend/src/config.ts).
func (c *Config) Render() (string, error) {
	if c == nil {
		return "", fmt.Errorf("config: there is no configuration to render")
	}

	settings := c.effective()

	// The settings are put in the order of the file of the settings before
	// they are written, so that the rendering and the configuration file of
	// the port can be read side by side.
	ordered := sortSettings(settings, settingOrder)

	raw, err := yaml.Marshal(ordered)
	if err != nil {
		return "", fmt.Errorf("config: render: %w", err)
	}

	var document yaml.Node
	if err := yaml.Unmarshal(raw, &document); err != nil {
		return "", fmt.Errorf("config: render: %w", err)
	}

	// The rendering of the configuration is the root of the document, which
	// holds the mapping of the settings.
	if len(document.Content) > 0 {
		prune(document.Content[0], nil)
	}

	out, err := yaml.Marshal(&document)
	if err != nil {
		return "", fmt.Errorf("config: render: %w", err)
	}

	header := "# Miuno — the configuration of the instance\n" +
		"#\n" +
		"# The secrets of the instance are left out of this file.\n\n"

	return header + string(out), nil
}

// effective returns the settings of the instance, with the settings that the
// instance fills in for itself written with the value it uses.
//
// The settings that the instance reads from the table of the settings of the
// instance are not here, because the table holds them and not the
// configuration file.
func (c *Config) effective() map[string]any {
	settings := map[string]any{}

	set := func(name string, value any) {
		settings[name] = value
	}

	if c.URL != "" {
		set("url", c.URL)
	}
	if c.Host != "" {
		set("host", c.Host)
	}
	if c.Port != 0 {
		set("port", c.Port)
	}
	if c.Socket != "" {
		set("socket", c.Socket)
	}
	if c.ChmodSocket != "" {
		set("chmodSocket", c.ChmodSocket)
	}
	if c.TrustProxy != nil {
		set("trustProxy", c.TrustProxy)
	}
	if c.LogLevel != "" {
		set("logLevel", c.LogLevel)
	}

	// The rate limit of the sign in route is on unless the configuration
	// turns it off explicitly, so the rendering writes what it is.
	set("enableIpRateLimit", c.IPRateLimitEnabled())
	if c.DisableHsts {
		set("disableHsts", true)
	}

	db := map[string]any{}
	if c.DB.Host != "" {
		db["host"] = c.DB.Host
	}
	if c.DB.Port != 0 {
		db["port"] = c.DB.Port
	}
	if c.DB.DB != "" {
		db["db"] = c.DB.DB
	}
	if c.DB.User != "" {
		db["user"] = c.DB.User
	}
	if c.DB.DisableCache {
		db["disableCache"] = true
	}
	if len(c.DB.Extra) > 0 {
		db["extra"] = c.DB.Extra
	}
	if len(db) > 0 {
		set("db", db)
	}

	if c.DBReplications {
		set("dbReplications", true)
	}
	if len(c.DBSlaves) > 0 {
		set("dbSlaves", c.DBSlaves)
	}

	if redis := redisSettings(c.Redis); len(redis) > 0 {
		set("redis", redis)
	}
	if c.RedisForPubsub != nil {
		if redis := redisSettings(*c.RedisForPubsub); len(redis) > 0 {
			set("redisForPubsub", redis)
		}
	}
	if c.RedisForJobQueue != nil {
		if redis := redisSettings(*c.RedisForJobQueue); len(redis) > 0 {
			set("redisForJobQueue", redis)
		}
	}
	if c.RedisForTimelines != nil {
		if redis := redisSettings(*c.RedisForTimelines); len(redis) > 0 {
			set("redisForTimelines", redis)
		}
	}
	if c.RedisForReactions != nil {
		if redis := redisSettings(*c.RedisForReactions); len(redis) > 0 {
			set("redisForReactions", redis)
		}
	}

	if c.Meilisearch != nil {
		set("meilisearch", c.Meilisearch)
	}

	// The provider of the search is written out even when it is the one of
	// the upstream default, because it is the setting that decides whether a
	// search of the notes reads the whole table or the index of it.
	set("fulltextSearch", map[string]any{"provider": c.FulltextSearch.Provider})

	if oauth := oauthSettings(c.OAuth); len(oauth) > 0 {
		set("oauth", oauth)
	}

	if drive := driveSettings(c.Drive); len(drive) > 0 {
		set("drive", drive)
	}

	// The section of the frontend is written out, because the paths of it
	// name where the build of the frontend lies and where the pictures of the
	// emoji lie, and the operator needs to see them to know whether the
	// instance has the frontend of it.
	//
	// The paths of the upstream backend are not written out, because the
	// upstream backend has no section of the frontend: the build of the
	// frontend always lies in the directories of the build of the instance.
	if frontend := frontendSettings(c.Frontend); len(frontend) > 0 {
		set("frontend", frontend)
	}

	if captcha := captchaSettings(c.Captcha); len(captcha) > 0 {
		set("captcha", captcha)
	}

	if c.Proxy != "" {
		set("proxy", c.Proxy)
	}
	if c.ProxySMTP != "" {
		set("proxySmtp", c.ProxySMTP)
	}
	if len(c.ProxyBypassHosts) > 0 {
		set("proxyBypassHosts", c.ProxyBypassHosts)
	}
	if len(c.AllowedPrivateNetworks) > 0 {
		set("allowedPrivateNetworks", c.AllowedPrivateNetworks)
	}

	if c.MediaProxy != "" {
		set("mediaProxy", c.MediaProxy)
	}
	if c.VideoThumbnailGenerator != "" {
		set("videoThumbnailGenerator", c.VideoThumbnailGenerator)
	}

	if c.ID != "" {
		set("id", c.ID)
	}
	if c.OutgoingAddress != "" {
		set("outgoingAddress", c.OutgoingAddress)
	}
	if c.OutgoingAddressFamily != "" {
		set("outgoingAddressFamily", c.OutgoingAddressFamily)
	}

	if c.MaxFileSize != 0 {
		set("maxFileSize", c.MaxFileSize)
	}
	if c.ThreadPoolSize != 0 {
		set("threadPoolSize", c.ThreadPoolSize)
	}
	if c.PerUserNotificationsMaxCount != 0 {
		set("perUserNotificationsMaxCount", c.PerUserNotificationsMaxCount)
	}

	if c.DeliverJobConcurrency != 0 {
		set("deliverJobConcurrency", c.DeliverJobConcurrency)
	}
	if c.InboxJobConcurrency != 0 {
		set("inboxJobConcurrency", c.InboxJobConcurrency)
	}
	if c.RelationshipJobConcurrency != 0 {
		set("relationshipJobConcurrency", c.RelationshipJobConcurrency)
	}
	if c.DeliverJobPerSec != 0 {
		set("deliverJobPerSec", c.DeliverJobPerSec)
	}
	if c.InboxJobPerSec != 0 {
		set("inboxJobPerSec", c.InboxJobPerSec)
	}
	if c.RelationshipJobPerSec != 0 {
		set("relationshipJobPerSec", c.RelationshipJobPerSec)
	}

	// The number of the attempts is written with the number the instance
	// uses, because the configuration names none and the instance uses the
	// number of the upstream backend.
	set("deliverJobMaxAttempts", c.DeliverJobAttempts())
	set("inboxJobMaxAttempts", c.InboxJobAttempts())

	if c.IAmAGod {
		set("iAmAGod", true)
	}

	return settings
}

// redisSettings returns the settings of a Redis of the instance.
func redisSettings(redis RedisConfig) map[string]any {
	settings := map[string]any{}

	if redis.Host != "" {
		settings["host"] = redis.Host
	}
	if redis.Port != 0 {
		settings["port"] = redis.Port
	}
	if redis.DB != 0 {
		settings["db"] = redis.DB
	}
	if redis.Prefix != "" {
		settings["prefix"] = redis.Prefix
	}
	if redis.Family != 0 {
		settings["family"] = redis.Family
	}
	if redis.Unsecure {
		settings["unsecure"] = true
	}

	return settings
}

// captchaSettings returns the settings of the built-in challenge service.
func captchaSettings(captcha CaptchaConfig) map[string]any {
	settings := map[string]any{}
	if captcha.ChallengeCount != 0 {
		settings["challengeCount"] = captcha.ChallengeCount
	}
	if captcha.ChallengeSize != 0 {
		settings["challengeSize"] = captcha.ChallengeSize
	}
	if captcha.ChallengeDifficulty != 0 {
		settings["challengeDifficulty"] = captcha.ChallengeDifficulty
	}
	if captcha.ChallengeTTLSeconds != 0 {
		settings["challengeTtlSeconds"] = captcha.ChallengeTTLSeconds
	}
	if captcha.TokenTTLSeconds != 0 {
		settings["tokenTtlSeconds"] = captcha.TokenTTLSeconds
	}
	if captcha.MaxPending != 0 {
		settings["maxPending"] = captcha.MaxPending
	}
	if captcha.GateTTLSeconds != nil {
		settings["gateTtlSeconds"] = *captcha.GateTTLSeconds
	}
	return settings
}

// oauthSettings returns the settings of the external sign in services.//
// The client secret of a service is left out of the rendering, the way the
// other secrets of the instance are.
func oauthSettings(oauth OAuthConfig) map[string]any {
	if len(oauth.Providers) == 0 {
		return nil
	}

	providers := make([]map[string]any, 0, len(oauth.Providers))
	for _, provider := range oauth.Providers {
		item := map[string]any{}
		if provider.ID != "" {
			item["id"] = provider.ID
		}
		if provider.Type != "" {
			item["type"] = provider.Type
		}
		if provider.Name != "" {
			item["name"] = provider.Name
		}
		if provider.ClientID != "" {
			item["clientId"] = provider.ClientID
		}
		if len(provider.Scopes) > 0 {
			item["scopes"] = provider.Scopes
		}
		if provider.Issuer != "" {
			item["issuer"] = provider.Issuer
		}
		if provider.DiscoveryURL != "" {
			item["discoveryUrl"] = provider.DiscoveryURL
		}
		if provider.AuthorizationURL != "" {
			item["authorizationUrl"] = provider.AuthorizationURL
		}
		if provider.TokenURL != "" {
			item["tokenUrl"] = provider.TokenURL
		}
		if provider.UserinfoURL != "" {
			item["userinfoUrl"] = provider.UserinfoURL
		}
		if provider.UserIDClaim != "" {
			item["userIdClaim"] = provider.UserIDClaim
		}
		if provider.UsernameClaim != "" {
			item["usernameClaim"] = provider.UsernameClaim
		}
		if provider.TokenAuthMethod != "" {
			item["tokenAuthMethod"] = provider.TokenAuthMethod
		}
		if len(item) > 0 {
			providers = append(providers, item)
		}
	}
	if len(providers) == 0 {
		return nil
	}
	return map[string]any{"providers": providers}
}

// frontendSettings returns the settings of the section of the frontend.
//
// The section is not a section of the upstream configuration file, because
// the upstream backend keeps the build of the frontend in the directories of
// the build of the instance. The port keeps the frontend in a repository of
// its own, so the directories of it are named here, and the operator needs to
// see them.
// driveSettings returns the settings of the section of the drive.
func driveSettings(drive DriveConfig) map[string]any {
	settings := map[string]any{}
	if drive.Folder != "" {
		settings["folder"] = drive.Folder
	}
	if drive.BaseURL != "" {
		settings["baseUrl"] = drive.BaseURL
	}
	if drive.AllowNonDurableWrites != nil {
		settings["allowNonDurableWrites"] = *drive.AllowNonDurableWrites
	}
	if drive.StorageBackend != nil {
		settings["storageBackend"] = *drive.StorageBackend
	}
	if drive.StorageConfig != nil {
		settings["storageConfig"] = redactSettingMap(drive.StorageConfig)
	}
	if drive.UseObjectStorage != nil {
		settings["useObjectStorage"] = *drive.UseObjectStorage
	}
	if object := drive.ObjectStorage; object != nil {
		objectSettings := map[string]any{}
		addString := func(name string, value *string) {
			if value != nil {
				objectSettings[name] = *value
			}
		}
		addBool := func(name string, value *bool) {
			if value != nil {
				objectSettings[name] = *value
			}
		}
		addString("bucket", object.Bucket)
		addString("prefix", object.Prefix)
		addString("baseUrl", object.BaseURL)
		addString("endpoint", object.Endpoint)
		addString("region", object.Region)
		addString("accessKey", object.AccessKey)
		addString("secretKey", object.SecretKey)
		if object.Port != nil {
			objectSettings["port"] = *object.Port
		}
		addBool("useSSL", object.UseSSL)
		addBool("useProxy", object.UseProxy)
		addBool("setPublicRead", object.SetPublicRead)
		addBool("s3ForcePathStyle", object.S3ForcePathStyle)
		if len(objectSettings) > 0 {
			settings["objectStorage"] = objectSettings
		}
	}
	return settings
}

func redactSettingMap(value map[string]any) map[string]any {
	clean := make(map[string]any, len(value))
	for key, item := range value {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") ||
			strings.Contains(lower, "privatekey") || strings.Contains(lower, "accesskey") ||
			strings.Contains(lower, "token") {
			continue
		}
		switch nested := item.(type) {
		case map[string]any:
			clean[key] = redactSettingMap(nested)
		default:
			clean[key] = item
		}
	}
	return clean
}

func frontendSettings(frontend FrontendConfig) map[string]any {
	settings := map[string]any{}

	if frontend.Dir != "" {
		settings["dir"] = frontend.Dir
	}
	if frontend.ClientDir != "" {
		settings["clientDir"] = frontend.ClientDir
	}
	if frontend.EmojiDir != "" {
		settings["emojiDir"] = frontend.EmojiDir
	}

	return settings
}

// The order of the settings of the rendering.
//
// The order is the order of the fields of the configuration file of the port
// (internal/config/config.go), which is the order of the settings of the
// upstream configuration file, so that the file of the settings and the
// rendering of it can be read side by side.
var settingOrder = []string{
	"url", "host", "port", "logLevel", "socket", "chmodSocket", "trustProxy",
	"enableIpRateLimit", "disableHsts",
	"db", "dbReplications", "dbSlaves",
	"redis", "redisForPubsub", "redisForJobQueue", "redisForTimelines", "redisForReactions",
	"fulltextSearch", "meilisearch",
	"oauth",
	"drive",
	"frontend",
	"captcha",
	"proxy", "proxySmtp", "proxyBypassHosts",
	"allowedPrivateNetworks",
	"mediaProxy", "videoThumbnailGenerator",
	"id",
	"outgoingAddress", "outgoingAddressFamily",
	"maxFileSize", "threadPoolSize",
	"perUserNotificationsMaxCount",
	"deliverJobConcurrency", "inboxJobConcurrency", "relationshipJobConcurrency",
	"deliverJobPerSec", "inboxJobPerSec", "relationshipJobPerSec",
	"deliverJobMaxAttempts", "inboxJobMaxAttempts",
	"iAmAGod",
}

// The order of the settings of a section of the rendering.
var redisSettingOrder = []string{
	"host", "port", "db", "prefix", "family", "unsecure", "pass",
}

// The order of the settings of the section of the database of the rendering.
var dbSettingOrder = []string{
	"host", "port", "db", "user", "pass", "disableCache", "extra",
}

// The order of the settings of the section of the drive of the rendering.
var driveSettingOrder = []string{
	"folder", "baseUrl", "allowNonDurableWrites", "storageBackend", "storageConfig",
	"useObjectStorage", "objectStorage",
}

// The order of the settings of the section of the frontend of the rendering.
var frontendSettingOrder = []string{
	"dir", "clientDir", "emojiDir",
}

// The order of the settings of each section of the rendering.
//
// The sections that have no order of their own are written with the order of
// the alphabet.
var sectionOrders = map[string][]string{
	"db":                dbSettingOrder,
	"drive":             driveSettingOrder,
	"frontend":          frontendSettingOrder,
	"redis":             redisSettingOrder,
	"redisForPubsub":    redisSettingOrder,
	"redisForJobQueue":  redisSettingOrder,
	"redisForTimelines": redisSettingOrder,
	"redisForReactions": redisSettingOrder,
}

// sortSettings puts the settings of a section in the order of the file of the
// settings.
//
// The settings that the order does not name are written after the ones it
// names, in the order of the alphabet, so that the rendering is the same
// every time it is written.
//
// A section that has an order of its own is sorted with it.
func sortSettings(settings map[string]any, order []string) *yaml.Node {
	node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}

	for _, name := range order {
		value, ok := settings[name]
		if !ok {
			continue
		}
		delete(settings, name)
		node.Content = append(node.Content, settingNode(name), valueNode(name, value))
	}

	names := make([]string, 0, len(settings))
	for name := range settings {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		node.Content = append(node.Content, settingNode(name), valueNode(name, settings[name]))
	}

	return node
}

// settingNode builds the name of a setting of the rendering.
func settingNode(name string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}
}

// valueNode builds the value of a setting of the rendering.
//
// The value of the setting is a section of its own when the rendering has an
// order for it, and it is sorted with that order.
func valueNode(name string, value any) *yaml.Node {
	if section, ok := value.(map[string]any); ok {
		if order, ok := sectionOrders[name]; ok {
			return sortSettings(section, order)
		}
	}

	encoded, err := yaml.Marshal(value)
	if err != nil {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
	}

	var document yaml.Node
	if err := yaml.Unmarshal(encoded, &document); err != nil {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
	}

	// The reading of the value answers with a document, and the document
	// holds the value itself.
	if len(document.Content) > 0 {
		return document.Content[0]
	}

	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
}

// prune removes the settings that hold nothing from a mapping.
//
// The path holds the names of the settings that lead to the mapping, so that
// the secrets are found at the depth they live at.
func prune(node *yaml.Node, path []string) {
	if node.Kind != yaml.MappingNode {
		return
	}

	content := make([]*yaml.Node, 0, len(node.Content))

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i]
		value := node.Content[i+1]

		name := key.Value
		if len(path) > 0 {
			name = strings.Join(path, ".") + "." + name
		}

		if secretSettings[name] {
			continue
		}

		if value.Kind == yaml.MappingNode {
			prune(value, append(path, key.Value))
			if len(value.Content) == 0 {
				continue
			}
		}

		if holdsNothing(value) && !explicitSettings[name] {
			continue
		}

		content = append(content, key, value)
	}

	node.Content = content
}

// holdsNothing reports whether a setting holds nothing.
//
// The settings that hold an empty text, an empty list, an empty table and
// nothing at all are left out of the rendering, because the operator reads
// the file of the settings and the empty settings are noise in it.
func holdsNothing(node *yaml.Node) bool {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return true
		}
		return node.Value == ""
	case yaml.SequenceNode:
		return len(node.Content) == 0
	case yaml.MappingNode:
		return len(node.Content) == 0
	default:
		return false
	}
}
