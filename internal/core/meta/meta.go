/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package meta

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/ad"
	"github.com/PaloMiku/miuno/internal/core/perfcache"
	"github.com/PaloMiku/miuno/internal/core/policy"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Meta holds the settings of the instance that the backend reads.
type Meta struct {
	// RootUserID is the identifier of the first account of the instance.
	//
	// It is nil until the first account is created.
	RootUserID *string `db:"rootUserId"`
	// Name is the name of the instance.
	Name *string `db:"name"`
	// ShortName is the short name of the instance.
	ShortName *string `db:"shortName"`
	// Description describes the instance.
	Description *string `db:"description"`
	// MaintainerName is the name of the person that keeps the instance.
	MaintainerName *string `db:"maintainerName"`
	// MaintainerEmail is the address of the person that keeps the instance.
	MaintainerEmail *string `db:"maintainerEmail"`
	// Policies holds the instance wide role policies.
	Policies json.RawMessage `db:"policies"`
	// PreservedUsernames lists the usernames that cannot be registered.
	PreservedUsernames []string `db:"preservedUsernames"`
	// ProhibitedWordsForNameOfUser lists the words a username must not
	// contain.
	ProhibitedWordsForNameOfUser []string `db:"prohibitedWordsForNameOfUser"`
	// ProhibitedWords lists the words a note must not contain.
	ProhibitedWords []string `db:"prohibitedWords"`
	// SensitiveWords lists the words that turn a public note into a note
	// that is only visible to the followers.
	SensitiveWords []string `db:"sensitiveWords"`
	// HiddenTags lists the tags that do not join the ranking of the trending
	// hashtags of the instance.
	HiddenTags []string `db:"hiddenTags"`
	// Langs lists the languages of the instance.
	Langs []string `db:"langs"`
	// ServerRules lists the rules of the instance.
	ServerRules []string `db:"serverRules"`
	// ClientOptions holds the options the frontend reads.
	ClientOptions json.RawMessage `db:"clientOptions"`
	// EmailRequiredForSignup tells whether a signup needs a verified email
	// address.
	EmailRequiredForSignup bool `db:"emailRequiredForSignup"`
	// ApprovalRequiredForRegistration makes a signup wait for the approval of
	// a moderator.
	//
	// The upstream backend held this switch until it replaced the approval of
	// a signup with the verification of the address of the mail. The port
	// keeps it, because an instance that only opens its doors to people it
	// knows has no other way to hold a signup back.
	ApprovalRequiredForRegistration bool `db:"approvalRequiredForRegistration"`
	// DisableRegistration turns the registration off.
	DisableRegistration bool `db:"disableRegistration"`
	// EnableReactionsBuffering keeps the changes of the reactions in the
	// Redis until the job of the baking writes them down.
	EnableReactionsBuffering bool `db:"enableReactionsBuffering"`
	// ShowRoleBadgesOfRemoteUsers shows the badge roles of remote users.
	//
	// The setting names the roles of the accounts of the other instances that
	// are shown as badges.
	ShowRoleBadgesOfRemoteUsers bool `db:"showRoleBadgesOfRemoteUsers"`
	// UGCVisibilityForVisitor tells who may read a note of a visitor.
	//
	// The upstream backend hides the notes of a visitor when the setting is
	// "none". The other values, "local" and "all", show the local notes and
	// all of the notes.
	UGCVisibilityForVisitor string `db:"ugcVisibilityForVisitor"`
	// TermsOfServiceURL is the address of the terms of service.
	TermsOfServiceURL *string `db:"termsOfServiceUrl"`
	// RepositoryURL is the address of the source of the instance.
	RepositoryURL *string `db:"repositoryUrl"`
	// FeedbackURL is the address of the place to give feedback.
	FeedbackURL *string `db:"feedbackUrl"`
	// ImpressumURL is the address of the legal notice.
	ImpressumURL *string `db:"impressumUrl"`
	// PrivacyPolicyURL is the address of the privacy policy.
	PrivacyPolicyURL *string `db:"privacyPolicyUrl"`
	// InquiryURL is the address of the contact form.
	InquiryURL *string `db:"inquiryUrl"`
	// EnableHcaptcha turns the hcaptcha on.
	EnableHcaptcha bool `db:"enableHcaptcha"`
	// HcaptchaSiteKey is the key of the hcaptcha.
	HcaptchaSiteKey *string `db:"hcaptchaSiteKey"`
	// HcaptchaSecretKey is the secret of the hcaptcha.
	HcaptchaSecretKey *string `db:"hcaptchaSecretKey"`
	// EnableMcaptcha turns the mcaptcha on.
	EnableMcaptcha bool `db:"enableMcaptcha"`
	// McaptchaSiteKey is the key of the mcaptcha.
	McaptchaSiteKey *string `db:"mcaptchaSitekey"`
	// McaptchaSecretKey is the secret of the mcaptcha.
	McaptchaSecretKey *string `db:"mcaptchaSecretKey"`
	// McaptchaInstanceURL is the address of the mcaptcha.
	McaptchaInstanceURL *string `db:"mcaptchaInstanceUrl"`
	// EnableRecaptcha turns the recaptcha on.
	EnableRecaptcha bool `db:"enableRecaptcha"`
	// RecaptchaSiteKey is the key of the recaptcha.
	RecaptchaSiteKey *string `db:"recaptchaSiteKey"`
	// RecaptchaSecretKey is the secret of the recaptcha.
	RecaptchaSecretKey *string `db:"recaptchaSecretKey"`
	// EnableTurnstile turns the turnstile on.
	EnableTurnstile bool `db:"enableTurnstile"`
	// TurnstileSiteKey is the key of the turnstile.
	TurnstileSiteKey *string `db:"turnstileSiteKey"`
	// TurnstileSecretKey is the secret of the turnstile.
	TurnstileSecretKey *string `db:"turnstileSecretKey"`
	// EnableCap turns the cap on.
	//
	// Cap is a self-hosted proof-of-work captcha, and the server of it is the
	// one the instance runs, so the address of the server is a setting of the
	// instance rather than a constant of the port.
	EnableCap bool `db:"enableCap"`
	// CapSiteKey is the key of the site of the cap.
	CapSiteKey *string `db:"capSitekey"`
	// CapSecretKey is the secret of the cap.
	CapSecretKey *string `db:"capSecretKey"`
	// CapInstanceURL is the address of the server of the cap.
	CapInstanceURL *string `db:"capInstanceUrl"`
	// CapDifficulty is the difficulty of the proof of work of the built-in
	// Cap challenge service. A nil value keeps the configured default.
	CapDifficulty *int `db:"capDifficulty"`
	// EnableCaptchaGate asks a browser that has not opened the instance for a
	// long time to pass the captcha before the client boots.
	EnableCaptchaGate bool `db:"enableCaptchaGate"`
	// CaptchaGateTTLSeconds is how long a passed open-screen captcha gate
	// stays valid, in seconds. A nil value keeps the configured default.
	CaptchaGateTTLSeconds *int `db:"captchaGateTtlSeconds"`
	// GoogleAnalyticsMeasurementID is the key of the analytics.
	GoogleAnalyticsMeasurementID *string `db:"googleAnalyticsMeasurementId"`
	// MicrosoftClarityProjectID is the key of the analytics of Microsoft.
	MicrosoftClarityProjectID *string `db:"microsoftClarityProjectId"`
	// CloudflareAnalyticsToken is the token of the analytics of Cloudflare.
	CloudflareAnalyticsToken *string `db:"cloudflareAnalyticsToken"`
	// GithubClientID is the identifier of the instance at GitHub.
	GithubClientID *string `db:"githubClientId"`
	// GithubClientSecret is the secret of the instance at GitHub.
	GithubClientSecret *string `db:"githubClientSecret"`
	// GoogleClientID is the identifier of the instance at Google.
	GoogleClientID *string `db:"googleClientId"`
	// GoogleClientSecret is the secret of the instance at Google.
	GoogleClientSecret *string `db:"googleClientSecret"`
	// TwoFactorPolicy is the rule of the second step of the sign in.
	//
	// The values are `off`, `recommend` and `require`.
	TwoFactorPolicy string `db:"twoFactorPolicy"`
	// SwPublicKey is the public key of the service worker.
	SwPublicKey *string `db:"swPublicKey"`
	// SwPrivateKey is the private key of the service worker.
	SwPrivateKey *string `db:"swPrivateKey"`
	// ThemeColor is the colour of the theme of the instance.
	ThemeColor *string `db:"themeColor"`
	// DefaultLightTheme is the theme the frontend uses in the light mode.
	DefaultLightTheme *string `db:"defaultLightTheme"`
	// DefaultDarkTheme is the theme the frontend uses in the dark mode.
	DefaultDarkTheme *string `db:"defaultDarkTheme"`
	// BannerURL is the banner of the instance.
	BannerURL *string `db:"bannerUrl"`
	// InfoImageURL is the picture that shows the information of the instance.
	InfoImageURL *string `db:"infoImageUrl"`
	// ServerErrorImageURL is the picture of the error page.
	ServerErrorImageURL *string `db:"serverErrorImageUrl"`
	// NotFoundImageURL is the picture of the page that is not found.
	NotFoundImageURL *string `db:"notFoundImageUrl"`
	// IconURL is the icon of the instance.
	IconURL *string `db:"iconUrl"`
	// App192IconURL is the picture of the icon of the application of the
	// instance, in the manifest of it.
	App192IconURL *string `db:"app192IconUrl"`
	// App512IconURL is the picture of the icon of the application of the
	// instance, in the manifest of it.
	App512IconURL *string `db:"app512IconUrl"`
	// ManifestJSONOverride holds the parts of the manifest of the instance
	// that the administration changes.
	ManifestJSONOverride *string `db:"manifestJsonOverride"`
	// BackgroundImageURL is the background of the instance.
	BackgroundImageURL *string `db:"backgroundImageUrl"`
	// LogoImageURL is the logo of the instance.
	LogoImageURL *string `db:"logoImageUrl"`
	// NotesPerOneAd is the number of notes between two advertisements.
	NotesPerOneAd int `db:"notesPerOneAd"`
	// MaxNoteTextLength is the longest body of a note that the accounts of
	// the instance may send.
	MaxNoteTextLength int `db:"maxNoteTextLength"`
	// EnableEmail turns the email of the instance on.
	EnableEmail bool `db:"enableEmail"`
	// Email is the address that the mails of the instance come from.
	Email *string `db:"email"`
	// SMTPSecure tells whether the connection to the mail server is encrypted
	// from the start.
	SMTPSecure bool `db:"smtpSecure"`
	// SMTPHost is the host of the mail server.
	SMTPHost *string `db:"smtpHost"`
	// SMTPPort is the port of the mail server.
	SMTPPort *int `db:"smtpPort"`
	// SMTPUser is the name of the account of the mail server.
	SMTPUser *string `db:"smtpUser"`
	// SMTPPass is the password of the account of the mail server.
	SMTPPass *string `db:"smtpPass"`
	// EmailProvider is the service that sends the mails of the instance.
	EmailProvider string `db:"emailProvider"`
	// ResendAPIKey is the key of the API of Resend.
	ResendAPIKey *string `db:"resendApiKey"`
	// SendGridAPIKey is the key of the API of SendGrid.
	SendGridAPIKey *string `db:"sendgridApiKey"`
	// MailgunAPIKey is the key of the API of Mailgun.
	MailgunAPIKey *string `db:"mailgunApiKey"`
	// MailgunDomain is the domain that Mailgun sends the mails from.
	MailgunDomain *string `db:"mailgunDomain"`
	// MailgunRegion is the region of Mailgun: us or eu.
	MailgunRegion string `db:"mailgunRegion"`
	// SESAccessKeyID is the identifier of the key of Amazon SES.
	SESAccessKeyID *string `db:"sesAccessKeyId"`
	// SESSecretAccessKey is the secret of the key of Amazon SES.
	SESSecretAccessKey *string `db:"sesSecretAccessKey"`
	// SESRegion is the region of Amazon SES.
	SESRegion string `db:"sesRegion"`
	// EnableServiceWorker turns the service worker on.
	EnableServiceWorker bool `db:"enableServiceWorker"`
	// EnableServerMachineStats tells the instance to tell the state of the
	// machine it runs on.
	EnableServerMachineStats bool `db:"enableServerMachineStats"`
	// EnableIdenticonGeneration tells the instance to draw the icon of the
	// accounts that have no picture of their own.
	EnableIdenticonGeneration bool `db:"enableIdenticonGeneration"`
	// DeeplAuthKey is the key of the translator.
	DeeplAuthKey *string `db:"deeplAuthKey"`
	// DeeplIsPro tells whether the key of the translator belongs to the paid
	// plan of the translator.
	DeeplIsPro bool `db:"deeplIsPro"`
	// URLPreviewEnabled turns the preview of the links on.
	URLPreviewEnabled bool `db:"urlPreviewEnabled"`
	// URLPreviewAllowRedirect tells the instance to follow the redirections of
	// the pages of the web.
	URLPreviewAllowRedirect bool `db:"urlPreviewAllowRedirect"`
	// URLPreviewTimeout is the number of the milliseconds the instance waits
	// for a page of the web.
	URLPreviewTimeout int `db:"urlPreviewTimeout"`
	// URLPreviewMaximumContentLength is the number of the bytes a page of the
	// web may hold.
	URLPreviewMaximumContentLength int64 `db:"urlPreviewMaximumContentLength"`
	// URLPreviewRequireContentLength tells the instance to refuse a page of the
	// web whose length the server does not name.
	URLPreviewRequireContentLength bool `db:"urlPreviewRequireContentLength"`
	// URLPreviewUserAgent is the agent the instance sends to the servers of
	// the pages of the web.
	URLPreviewUserAgent *string `db:"urlPreviewUserAgent"`
	// URLPreviewSummaryProxyURL is the address of the service that holds the
	// summaries of the pages of the web.
	URLPreviewSummaryProxyURL *string `db:"urlPreviewSummaryProxyUrl"`
	// URLPreviewSensitiveList lists the words that mark a page of the web as
	// sensitive.
	URLPreviewSensitiveList []string `db:"urlPreviewSensitiveList"`
	// DriveFolder is the local directory the files of the drive live in.
	DriveFolder string `db:"driveFolder"`
	// DriveBaseURL is the address local Drive files are served at. An empty
	// text leaves the address of the instance as the base.
	DriveBaseURL *string `db:"driveBaseUrl"`
	// DriveAllowNonDurableWrites publishes a file before the contents and its
	// name are committed to the disk device.
	DriveAllowNonDurableWrites bool `db:"driveAllowNonDurableWrites"`
	// DrivePreviousFolders are the local directories that still hold files
	// of the drive after the directory changed.
	DrivePreviousFolders []string `db:"drivePreviousFolders"`
	// DrivePreviousS3 holds the object storage locations that still hold
	// files of the drive after the object storage changed.
	DrivePreviousS3 json.RawMessage `db:"drivePreviousS3"`
	// DriveStorageBackend selects a built-in or compiled storage backend. Empty
	// keeps the historical Local/S3 selector authoritative.
	DriveStorageBackend string `db:"driveStorageBackend"`
	// DriveStorageConfig holds the selected backend's private configuration.
	DriveStorageConfig json.RawMessage `db:"driveStorageConfig"`
	// DrivePreviousStorage holds prior backend configurations for old file reads.
	DrivePreviousStorage json.RawMessage `db:"drivePreviousStorage"`
	// UseObjectStorage stores the files outside of the instance.
	UseObjectStorage bool `db:"useObjectStorage"`
	// ObjectStorageBucket is the name of the bucket the files of the drive
	// live in.
	ObjectStorageBucket *string `db:"objectStorageBucket"`
	// ObjectStoragePrefix is the folder of the bucket the files of the drive
	// live in.
	ObjectStoragePrefix *string `db:"objectStoragePrefix"`
	// ObjectStorageBaseURL is the address the files of the drive are served
	// at.
	//
	// An empty text means that the address of the object storage and the name
	// of the bucket are the address of the files.
	ObjectStorageBaseURL *string `db:"objectStorageBaseUrl"`
	// ObjectStorageEndpoint is the address of the object storage.
	//
	// An empty text means the object storage of the Amazon Web Services.
	ObjectStorageEndpoint *string `db:"objectStorageEndpoint"`
	// ObjectStorageRegion is the region the bucket lives in.
	ObjectStorageRegion *string `db:"objectStorageRegion"`
	// ObjectStorageAccessKey is the name of the account of the object
	// storage.
	ObjectStorageAccessKey *string `db:"objectStorageAccessKey"`
	// ObjectStorageSecretKey is the key of the account of the object storage.
	ObjectStorageSecretKey *string `db:"objectStorageSecretKey"`
	// ObjectStoragePort is the port of the object storage.
	ObjectStoragePort *int `db:"objectStoragePort"`
	// ObjectStorageUseSSL tells whether the connection to the object storage
	// is encrypted.
	ObjectStorageUseSSL bool `db:"objectStorageUseSSL"`
	// ObjectStorageUseProxy tells the instance to reach the object storage
	// through the proxy.
	//
	// The port keeps no proxy of its own, so the setting only exists for
	// compatibility with the upstream configuration.
	ObjectStorageUseProxy bool `db:"objectStorageUseProxy"`
	// ObjectStorageSetPublicRead tells the object storage to let everybody
	// read the files.
	ObjectStorageSetPublicRead bool `db:"objectStorageSetPublicRead"`
	// ObjectStorageS3ForcePathStyle tells the object storage to name the
	// bucket in the path of the address and not in the name of it.
	ObjectStorageS3ForcePathStyle bool `db:"objectStorageS3ForcePathStyle"`
	// CacheRemoteFiles keeps the files of the other instances.
	//
	// The setting tells whether the files of the accounts of the other
	// instances are kept in the drive of the instance.
	CacheRemoteFiles bool `db:"cacheRemoteFiles"`
	// CacheRemoteSensitiveFiles keeps the sensitive files of the other
	// instances.
	//
	// The setting tells whether the sensitive files of the accounts of the
	// other instances are kept in the drive of the instance.
	CacheRemoteSensitiveFiles bool `db:"cacheRemoteSensitiveFiles"`
	// ProxyRemoteFiles tells the instance to serve the linked files of the
	// other instances through its proxy of the media.
	ProxyRemoteFiles bool `db:"proxyRemoteFiles"`
	// PinnedUsers lists the accounts the instance pins.
	PinnedUsers []string `db:"pinnedUsers"`
	// BannedEmailDomains lists the domains of the addresses of mail that no
	// account may use.
	BannedEmailDomains []string `db:"bannedEmailDomains"`
	// EnableActiveEmailValidation tells the instance to ask the services of
	// the mail whether an address of mail may be used.
	EnableActiveEmailValidation bool `db:"enableActiveEmailValidation"`
	// EnableVerifymailAPI tells the instance to ask the service of
	// verifymail.io about the addresses of mail.
	EnableVerifymailAPI bool `db:"enableVerifymailApi"`
	// VerifymailAuthKey is the key of the instance at the service of
	// verifymail.io.
	VerifymailAuthKey *string `db:"verifymailAuthKey"`
	// EnableTruemailAPI tells the instance to ask the service of trueMail
	// about the addresses of mail.
	EnableTruemailAPI bool `db:"enableTruemailApi"`
	// TruemailInstance is the address of the service of trueMail.
	TruemailInstance *string `db:"truemailInstance"`
	// TruemailAuthKey is the key of the instance at the service of trueMail.
	TruemailAuthKey *string `db:"truemailAuthKey"`
	// EnableIPLogging tells the instance to remember the addresses of its
	// accounts.
	EnableIPLogging bool `db:"enableIpLogging"`
	// IPLoggingHeader is the request header that carries the address of the
	// caller behind a reverse proxy.
	IPLoggingHeader *string `db:"ipLoggingHeader"`
	// SensitiveMediaDetection tells which accounts the instance asks about when
	// it looks for the sensitive pictures of the drive.
	//
	// It is `none`, `all`, `local` or `remote`.
	SensitiveMediaDetection string `db:"sensitiveMediaDetection"`
	// SensitiveMediaDetectionSensitivity tells how eager the instance is to
	// mark a picture sensitive.
	//
	// It is `medium`, `low`, `high`, `veryLow` or `veryHigh`.
	SensitiveMediaDetectionSensitivity string `db:"sensitiveMediaDetectionSensitivity"`
	// SetSensitiveFlagAutomatically tells the instance to mark the pictures
	// that the service of it holds sensitive as sensitive.
	SetSensitiveFlagAutomatically bool `db:"setSensitiveFlagAutomatically"`
	// EnableSensitiveMediaDetectionForVideos tells the instance to look for the
	// sensitive pictures of the videos of the drive.
	EnableSensitiveMediaDetectionForVideos bool `db:"enableSensitiveMediaDetectionForVideos"`
	// SensitiveMediaDetectionAPIURL is the address of the service that tells
	// the instance about the sensitive pictures.
	SensitiveMediaDetectionAPIURL *string `db:"sensitiveMediaDetectionApiUrl"`
	// SensitiveMediaDetectionAPIKey is the key the instance shows to the
	// service that tells.
	SensitiveMediaDetectionAPIKey *string `db:"sensitiveMediaDetectionApiKey"`
	// SensitiveMediaDetectionTimeout is the number of the milliseconds the
	// instance waits for the service that tells.
	SensitiveMediaDetectionTimeout int `db:"sensitiveMediaDetectionTimeout"`
	// SensitiveMediaDetectionMaxImagesPerRequest is the number of the pictures
	// the instance sends to the service that tells at once.
	SensitiveMediaDetectionMaxImagesPerRequest int `db:"sensitiveMediaDetectionMaxImagesPerRequest"`
	// Federation tells which instances the instance federates with.
	//
	// It is "all", "specified" or "none". The upstream backend reads it to
	// decide whether a remote instance may be fetched at all.
	//
	// Source: packages/backend/src/models/Meta.ts:684
	Federation string `db:"federation"`
	// SignToActivityPubGet tells whether the instance signs the documents of
	// the federation that it fetches.
	//
	// The upstream backend signs them with the account of the actor of the
	// instance when the setting is on, and it fetches them without a
	// signature otherwise.
	//
	// Source: packages/backend/src/models/Meta.ts:760
	SignToActivityPubGet bool `db:"signToActivityPubGet"`
	// FederationHosts lists the instances the instance federates with, when
	// the setting Federation names them one by one.
	//
	// Source: packages/backend/src/models/Meta.ts:691
	FederationHosts []string `db:"federationHosts"`
	// SilencedHosts lists the instances whose accounts are silenced.
	//
	// Source: packages/backend/src/models/Meta.ts:96
	SilencedHosts []string `db:"silencedHosts"`
	// BlockedHosts lists the instances the instance does not federate with.
	//
	// Source: packages/backend/src/models/Meta.ts:82
	BlockedHosts []string `db:"blockedHosts"`
	// BubbleInstances lists the instances whose notes are carried by the
	// bubble timeline.
	//
	// Source: packages/backend/src/models/Meta.ts
	BubbleInstances []string `db:"bubbleInstances"`
	// MediaSilencedHosts lists the instances whose media are silenced.
	//
	// Source: packages/backend/src/models/Meta.ts:102
	MediaSilencedHosts []string `db:"mediaSilencedHosts"`
	// EnableChartsForRemoteUser tells whether the charts of the accounts count
	// the accounts of the other instances.
	//
	// Source: packages/backend/src/models/Meta.ts:545
	EnableChartsForRemoteUser bool `db:"enableChartsForRemoteUser"`
	// EnableChartsForFederatedInstances tells whether the charts of the
	// instance count the instances of the other instances.
	//
	// Source: packages/backend/src/models/Meta.ts:550
	EnableChartsForFederatedInstances bool `db:"enableChartsForFederatedInstances"`
	// EnableStatsForFederatedInstances tells whether the statistics of the
	// instance count the instances of the other instances.
	//
	// Source: packages/backend/src/models/Meta.ts:555
	EnableStatsForFederatedInstances bool `db:"enableStatsForFederatedInstances"`
	// DefaultFollowApprovalLocalSeconds is the number of the seconds a local
	// account has to wait before it may be followed without an approval,
	// when the account itself has set none.
	//
	// The column is not one of the upstream backend: upstream keeps the rule
	// per account only. The port holds the default of the instance here, so
	// that an instance that wants its new accounts guarded sets it once
	// instead of asking every account to set it.
	DefaultFollowApprovalLocalSeconds int `db:"defaultFollowApprovalLocalSeconds"`
}

// DriveS3Location is an object storage location that still holds files of the
// drive. The settings of the instance keep these locations so an operator can
// change the storage without making the files of the old one unreadable.
type DriveS3Location struct {
	Endpoint       string `json:"endpoint"`
	Region         string `json:"region"`
	Bucket         string `json:"bucket"`
	AccessKey      string `json:"accessKey"`
	SecretKey      string `json:"secretKey"`
	UseSSL         bool   `json:"useSSL"`
	ForcePathStyle bool   `json:"forcePathStyle"`
}

// PreviousS3Locations answers the retained object storage locations. A row
// written before the setting existed holds nothing, which is the same as an
// empty list.
func (m *Meta) PreviousS3Locations() []DriveS3Location {
	var locations []DriveS3Location
	if len(m.DrivePreviousS3) == 0 {
		return locations
	}
	if err := json.Unmarshal(m.DrivePreviousS3, &locations); err != nil {
		return nil
	}
	return locations
}

// Load reads the settings of the instance.
//
// The settings are read on nearly every call of the instance, so they live
// in the memory of the process for a moment: the first call of a window
// reads the row of the settings, and the calls that follow in the window
// read what it read. A write of the settings takes the memory away, so the
// process that writes them sees its own write at once, and the processes
// that did not write see it within the window.
//
// The value is shared with every caller. A caller that wants to change it
// copies it first.
//
// The upstream backend keeps the settings in a single row of the meta table
// and creates that row the first time it is read. This port does the same,
// so that a fresh installation ends up with the same row.
func Load(ctx context.Context, pool *db.Pool) (*Meta, error) {
	if e := metaCache.Load(); e != nil && metaCacheNow().Before(e.expires) {
		return e.value, nil
	}

	metaCacheMu.Lock()
	defer metaCacheMu.Unlock()

	if e := metaCache.Load(); e != nil && metaCacheNow().Before(e.expires) {
		return e.value, nil
	}

	manager := metaCacheManager.Load()
	if manager != nil {
		return loadCached(ctx, pool, manager)
	}

	m, err := load(ctx, pool)
	if errors.Is(err, pgx.ErrNoRows) {
		return create(ctx, pool)
	}
	if err != nil {
		return nil, err
	}

	metaCache.Store(&metaCacheEntry{value: m, expires: metaCacheNow().Add(metaCacheTTL)})
	return m, nil
}

func loadCached(ctx context.Context, pool *db.Pool, manager *perfcache.Manager) (*Meta, error) {
	queries := sqlc.New(pool)
	version, err := queries.MetaConfigVersion(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return create(ctx, pool)
	}
	if err != nil {
		return nil, err
	}

	current := metaCache.Load()
	if current != nil && current.value != nil && current.version == version {
		metaCache.Store(&metaCacheEntry{value: current.value, version: version, expires: metaCacheNow().Add(metaCacheTTL)})
		return current.value, nil
	}

	loaded, err := perfcache.GetJSONVersion[Meta](ctx, manager, "meta", strconv.FormatInt(version, 10), "row", func(ctx context.Context) (Meta, error) {
		m, err := load(ctx, pool)
		if errors.Is(err, pgx.ErrNoRows) {
			created, err := create(ctx, pool)
			if err != nil {
				return Meta{}, err
			}
			return *created, nil
		}
		if err != nil {
			return Meta{}, err
		}
		return *m, nil
	})
	if err != nil {
		return nil, err
	}
	value := &loaded
	metaCache.Store(&metaCacheEntry{value: value, version: version, expires: metaCacheNow().Add(metaCacheTTL)})
	return value, nil
}

// ConfigureCache installs the shared cache manager of the process.
func ConfigureCache(manager *perfcache.Manager) {
	metaCacheManager.Store(manager)
	Forget()
}

// metaCacheEntry is the settings of the instance as the process holds them
// for a moment.
type metaCacheEntry struct {
	value   *Meta
	version int64
	expires time.Time
}

// metaCacheTTL is the time the settings of the instance live in the memory
// of the process. A write of the settings takes them away in the process
// that writes, and the processes that did not write see the new settings
// within this time.
const metaCacheTTL = 5 * time.Second

var (
	// metaCache holds the settings of the instance as the process read them.
	metaCache atomic.Pointer[metaCacheEntry]

	// metaCacheMu keeps the calls that found no settings in the memory from
	// reading the row of the settings together: the first one reads, and
	// the ones that waited read what it read.
	metaCacheMu sync.Mutex

	// metaCacheNow names the moment for the cache of the settings, so that
	// a test can hold the time and let it pass.
	metaCacheNow = time.Now

	// metaCacheManager is the shared cache of the process, when the
	// composition root assembled one.
	metaCacheManager atomic.Pointer[perfcache.Manager]

	// metaGeneration moves up when the settings are forgotten, so that the
	// packed settings of the services in the process are built again.
	metaGeneration atomic.Uint64
)

// Forget takes the settings of the instance out of the memory of the
// process, so that the next call reads them from the row again.
//
// The writer of the settings takes them away in the process that writes, and
// the tests of the packages that read the settings write a row of their own
// and ask for the settings again, where the settings the process held would
// answer for the row that is gone.
func Forget() {
	metaGeneration.Add(1)
	metaCache.Store(nil)
	if manager := metaCacheManager.Load(); manager != nil {
		manager.DropNamespace("meta")
	}
}

// load reads the row of the settings.
func load(ctx context.Context, pool *db.Pool) (*Meta, error) {
	queries := sqlc.New(pool)
	row, err := queries.MetaLoad(ctx)
	if err != nil {
		return nil, err
	}
	return metaOf(row), nil
}

// ptrOf answers a pointer to the value.
func ptrOf[T any](value T) *T {
	return &value
}

// intPtrOf answers a pointer to the number of the pointer of the compiler.
//
// The compiler of the queries holds a number of 32 bits, and the domain
// holds a number of the machine: a number that is nothing stays nothing.
func intPtrOf(value *int32) *int {
	if value == nil {
		return nil
	}
	out := int(*value)
	return &out
}

// metaOf answers the settings of the instance as the domain holds them.
//
// The compiler of the queries reads the row of the settings into a row of
// its own, and the domain holds the settings in a struct of its own: the
// two hold the same columns in the same order, and the name of a column of
// the instance is the name of the field of the row, with a few exceptions
// the upstream backend has kept as they are.
func metaOf(row sqlc.MetaLoadRow) *Meta {
	return &Meta{
		RootUserID:                             row.RootUserID,
		Name:                                   row.Name,
		ShortName:                              row.ShortName,
		Description:                            row.Description,
		MaintainerName:                         row.MaintainerName,
		MaintainerEmail:                        row.MaintainerEmail,
		Policies:                               row.Policies,
		PreservedUsernames:                     row.PreservedUsernames,
		ProhibitedWordsForNameOfUser:           row.ProhibitedWordsForNameOfUser,
		EmailRequiredForSignup:                 row.EmailRequiredForSignup,
		ApprovalRequiredForRegistration:        row.ApprovalRequiredForRegistration,
		DisableRegistration:                    row.DisableRegistration,
		ShowRoleBadgesOfRemoteUsers:            row.ShowRoleBadgesOfRemoteUsers,
		ProhibitedWords:                        row.ProhibitedWords,
		SensitiveWords:                         row.SensitiveWords,
		HiddenTags:                             row.HiddenTags,
		UGCVisibilityForVisitor:                row.UgcVisibilityForVisitor,
		Langs:                                  row.Langs,
		ServerRules:                            row.ServerRules,
		ClientOptions:                          row.ClientOptions,
		TermsOfServiceURL:                      row.TermsOfServiceURL,
		RepositoryURL:                          row.RepositoryURL,
		FeedbackURL:                            row.FeedbackURL,
		ImpressumURL:                           row.ImpressumURL,
		PrivacyPolicyURL:                       row.PrivacyPolicyURL,
		InquiryURL:                             row.InquiryURL,
		EnableHcaptcha:                         row.EnableHcaptcha,
		HcaptchaSiteKey:                        row.HcaptchaSiteKey,
		HcaptchaSecretKey:                      row.HcaptchaSecretKey,
		EnableMcaptcha:                         row.EnableMcaptcha,
		McaptchaSiteKey:                        row.McaptchaSitekey,
		McaptchaSecretKey:                      row.McaptchaSecretKey,
		McaptchaInstanceURL:                    row.McaptchaInstanceURL,
		EnableRecaptcha:                        row.EnableRecaptcha,
		RecaptchaSiteKey:                       row.RecaptchaSiteKey,
		RecaptchaSecretKey:                     row.RecaptchaSecretKey,
		EnableTurnstile:                        row.EnableTurnstile,
		TurnstileSiteKey:                       row.TurnstileSiteKey,
		TurnstileSecretKey:                     row.TurnstileSecretKey,
		EnableCap:                              row.EnableCap,
		CapSiteKey:                             row.CapSitekey,
		CapSecretKey:                           row.CapSecretKey,
		CapInstanceURL:                         row.CapInstanceURL,
		CapDifficulty:                          intPtrOf(row.CapDifficulty),
		EnableCaptchaGate:                      row.EnableCaptchaGate,
		CaptchaGateTTLSeconds:                  intPtrOf(row.CaptchaGateTTLSeconds),
		GoogleAnalyticsMeasurementID:           row.GoogleAnalyticsMeasurementID,
		SwPublicKey:                            row.SwPublicKey,
		SwPrivateKey:                           row.SwPrivateKey,
		ThemeColor:                             row.ThemeColor,
		MicrosoftClarityProjectID:              row.MicrosoftClarityProjectID,
		CloudflareAnalyticsToken:               row.CloudflareAnalyticsToken,
		GithubClientID:                         row.GithubClientID,
		GithubClientSecret:                     row.GithubClientSecret,
		GoogleClientID:                         row.GoogleClientID,
		GoogleClientSecret:                     row.GoogleClientSecret,
		TwoFactorPolicy:                        row.TwoFactorPolicy,
		DefaultLightTheme:                      row.DefaultLightTheme,
		DefaultDarkTheme:                       row.DefaultDarkTheme,
		BannerURL:                              row.BannerURL,
		InfoImageURL:                           row.InfoImageURL,
		ServerErrorImageURL:                    row.ServerErrorImageURL,
		NotFoundImageURL:                       row.NotFoundImageURL,
		IconURL:                                row.IconURL,
		App192IconURL:                          row.App192IconURL,
		App512IconURL:                          row.App512IconURL,
		ManifestJSONOverride:                   ptrOf(row.ManifestJSONOverride),
		BackgroundImageURL:                     row.BackgroundImageURL,
		LogoImageURL:                           row.LogoImageURL,
		NotesPerOneAd:                          int(row.NotesPerOneAd),
		MaxNoteTextLength:                      int(row.MaxNoteTextLength),
		EnableEmail:                            row.EnableEmail,
		Email:                                  row.Email,
		SMTPSecure:                             row.SMTPSecure,
		SMTPHost:                               row.SMTPHost,
		SMTPPort:                               intPtrOf(row.SMTPPort),
		SMTPUser:                               row.SMTPUser,
		SMTPPass:                               row.SMTPPass,
		EmailProvider:                          row.EmailProvider,
		ResendAPIKey:                           row.ResendAPIKey,
		SendGridAPIKey:                         row.SendgridAPIKey,
		MailgunAPIKey:                          row.MailgunAPIKey,
		MailgunDomain:                          row.MailgunDomain,
		MailgunRegion:                          row.MailgunRegion,
		SESAccessKeyID:                         row.SesAccessKeyID,
		SESSecretAccessKey:                     row.SesSecretAccessKey,
		SESRegion:                              row.SesRegion,
		EnableServiceWorker:                    row.EnableServiceWorker,
		EnableServerMachineStats:               row.EnableServerMachineStats,
		EnableIdenticonGeneration:              row.EnableIdenticonGeneration,
		DeeplAuthKey:                           row.DeeplAuthKey,
		DeeplIsPro:                             row.DeeplIsPro,
		URLPreviewEnabled:                      row.URLPreviewEnabled,
		URLPreviewAllowRedirect:                row.URLPreviewAllowRedirect,
		URLPreviewTimeout:                      int(row.URLPreviewTimeout),
		URLPreviewMaximumContentLength:         row.URLPreviewMaximumContentLength,
		URLPreviewRequireContentLength:         row.URLPreviewRequireContentLength,
		URLPreviewUserAgent:                    row.URLPreviewUserAgent,
		URLPreviewSummaryProxyURL:              row.URLPreviewSummaryProxyURL,
		URLPreviewSensitiveList:                row.URLPreviewSensitiveList,
		DriveFolder:                            row.DriveFolder,
		DriveBaseURL:                           row.DriveBaseURL,
		DriveAllowNonDurableWrites:             row.DriveAllowNonDurableWrites,
		DrivePreviousFolders:                   row.DrivePreviousFolders,
		DrivePreviousS3:                        row.DrivePreviousS3,
		DriveStorageBackend:                    row.DriveStorageBackend,
		DriveStorageConfig:                     row.DriveStorageConfig,
		DrivePreviousStorage:                   row.DrivePreviousStorage,
		UseObjectStorage:                       row.UseObjectStorage,
		ObjectStorageBucket:                    row.ObjectStorageBucket,
		ObjectStoragePrefix:                    row.ObjectStoragePrefix,
		ObjectStorageBaseURL:                   row.ObjectStorageBaseURL,
		ObjectStorageEndpoint:                  row.ObjectStorageEndpoint,
		ObjectStorageRegion:                    row.ObjectStorageRegion,
		ObjectStorageAccessKey:                 row.ObjectStorageAccessKey,
		ObjectStorageSecretKey:                 row.ObjectStorageSecretKey,
		ObjectStoragePort:                      intPtrOf(row.ObjectStoragePort),
		ObjectStorageUseSSL:                    row.ObjectStorageUseSSL,
		ObjectStorageUseProxy:                  row.ObjectStorageUseProxy,
		ObjectStorageSetPublicRead:             row.ObjectStorageSetPublicRead,
		ObjectStorageS3ForcePathStyle:          row.ObjectStorageS3ForcePathStyle,
		CacheRemoteFiles:                       row.CacheRemoteFiles,
		CacheRemoteSensitiveFiles:              row.CacheRemoteSensitiveFiles,
		ProxyRemoteFiles:                       row.ProxyRemoteFiles,
		SignToActivityPubGet:                   row.SignToActivityPubGet,
		PinnedUsers:                            row.PinnedUsers,
		BannedEmailDomains:                     row.BannedEmailDomains,
		EnableActiveEmailValidation:            row.EnableActiveEmailValidation,
		EnableVerifymailAPI:                    row.EnableVerifymailAPI,
		VerifymailAuthKey:                      row.VerifymailAuthKey,
		EnableTruemailAPI:                      row.EnableTruemailAPI,
		TruemailInstance:                       row.TruemailInstance,
		TruemailAuthKey:                        row.TruemailAuthKey,
		EnableIPLogging:                        row.EnableIPLogging,
		IPLoggingHeader:                        row.IPLoggingHeader,
		SensitiveMediaDetection:                string(row.SensitiveMediaDetection),
		SensitiveMediaDetectionSensitivity:     string(row.SensitiveMediaDetectionSensitivity),
		SetSensitiveFlagAutomatically:          row.SetSensitiveFlagAutomatically,
		EnableSensitiveMediaDetectionForVideos: row.EnableSensitiveMediaDetectionForVideos,
		SensitiveMediaDetectionAPIURL:          row.SensitiveMediaDetectionAPIURL,
		SensitiveMediaDetectionAPIKey:          row.SensitiveMediaDetectionAPIKey,
		SensitiveMediaDetectionTimeout:         int(row.SensitiveMediaDetectionTimeout),
		SensitiveMediaDetectionMaxImagesPerRequest: int(row.SensitiveMediaDetectionMaxImagesPerRequest),
		Federation:                        row.Federation,
		FederationHosts:                   row.FederationHosts,
		SilencedHosts:                     row.SilencedHosts,
		BlockedHosts:                      row.BlockedHosts,
		BubbleInstances:                   row.BubbleInstances,
		MediaSilencedHosts:                row.MediaSilencedHosts,
		EnableChartsForRemoteUser:         row.EnableChartsForRemoteUser,
		EnableChartsForFederatedInstances: row.EnableChartsForFederatedInstances,
		EnableStatsForFederatedInstances:  row.EnableStatsForFederatedInstances,
		EnableReactionsBuffering:          row.EnableReactionsBuffering,
		DefaultFollowApprovalLocalSeconds: int(row.DefaultFollowApprovalLocalSeconds),
	}
}

// create writes the row of the settings when the table is still empty.
//
// The upstream implementation uses an upsert, because two requests may read
// the empty table at the same time.
func create(ctx context.Context, pool *db.Pool) (*Meta, error) {
	queries := sqlc.New(pool)
	row, err := queries.MetaCreate(ctx)
	if err != nil {
		return nil, err
	}
	m := metaOf(sqlc.MetaLoadRow(row))
	metaCache.Store(&metaCacheEntry{value: m, expires: metaCacheNow().Add(metaCacheTTL)})
	return m, nil
}

// IsBubbledHost reports whether the host is one of the instances of the
// bubble timeline.
func (m *Meta) IsBubbledHost(host string) bool {
	if m == nil || host == "" {
		return false
	}
	lower := strings.ToLower(host)
	for _, candidate := range m.BubbleInstances {
		if strings.HasSuffix("."+lower, "."+strings.ToLower(candidate)) {
			return true
		}
	}
	return false
}

// AllowsHost reports whether the instance federates with the instance of the
// given host.
//
// The upstream backend asks the same question with
// `UtilityService.isFederationAllowedHost`, and it asks it from the two places
// that read the documents of the federation and its queues. The port asks it
// here as well, so that the answer of the reader of the documents and the
// answer of the routes of the federation are the same answer.
//
// The caller tells whether the host is the host of the instance itself,
// because the instance always federates with itself and the settings of the
// instance do not name it.
//
// Source: packages/backend/src/core/UtilityService.ts
func (m *Meta) AllowsHost(host string) bool {
	if m == nil || host == "" {
		return false
	}

	if m.Federation == "none" {
		return false
	}

	lower := strings.ToLower(host)

	if m.Federation == "specified" {
		allowed := false
		for _, candidate := range m.FederationHosts {
			if strings.HasSuffix("."+lower, "."+strings.ToLower(candidate)) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}

	for _, candidate := range m.BlockedHosts {
		if strings.HasSuffix("."+lower, "."+strings.ToLower(candidate)) {
			return false
		}
	}

	return true
}

// oauthAvailable reports whether the instance can sign in with a service of
// the given built-in type, either by the configuration file or by the meta
// settings saved by the administration.
func (s *Service) oauthAvailable(providerType string, clientID, clientSecret *string) bool {
	if clientID != nil && *clientID != "" && clientSecret != nil && *clientSecret != "" {
		return true
	}
	if s == nil || s.cfg == nil {
		return false
	}
	for _, provider := range s.cfg.OAuth.Providers {
		if provider.Type == providerType && provider.ClientID != "" && provider.ClientSecret != "" {
			return true
		}
	}
	return false
}

// Service reads the settings of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config

	packCache atomic.Pointer[packedCacheEntry]
	packMu    sync.Mutex
}

// packedCacheEntry holds the packed settings of the instance for a moment.
type packedCacheEntry struct {
	pack       map[string]any
	detailed   map[string]any
	generation uint64
	expires    time.Time
}

// packedCacheTTL is the time the packed settings live in the memory of the
// process. It matches the cache of the settings themselves, so that a change
// of the settings reaches the pages with the same delay as the settings.
const packedCacheTTL = metaCacheTTL

// NewService returns a Service that reads from the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// Instance returns the settings of the instance.
//
// The transport asks the service rather than loading the settings itself, so
// that the read of the settings lives in the domain that owns them.
func (s *Service) Instance(ctx context.Context) (*Meta, error) {
	return Load(ctx, s.pool)
}

// Pack renders the settings of the instance in the packed form.
//
// The rules are the ones of the upstream MetaEntityService.
func (s *Service) Pack(ctx context.Context) (map[string]any, error) {
	entry, err := s.packed(ctx)
	if err != nil {
		return nil, err
	}
	return maps.Clone(entry.pack), nil
}

// packed returns the packed settings of the instance, building them when the
// process has none or when the moment of the cache has passed.
func (s *Service) packed(ctx context.Context) (*packedCacheEntry, error) {
	generation := metaGeneration.Load()
	if entry := s.packCache.Load(); entry != nil && entry.generation == generation && metaCacheNow().Before(entry.expires) {
		return entry, nil
	}

	s.packMu.Lock()
	defer s.packMu.Unlock()

	generation = metaGeneration.Load()
	if entry := s.packCache.Load(); entry != nil && entry.generation == generation && metaCacheNow().Before(entry.expires) {
		return entry, nil
	}

	m, err := Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	pack, err := s.buildPack(ctx, m)
	if err != nil {
		return nil, err
	}
	detailed, err := s.buildDetailed(ctx, pack, m)
	if err != nil {
		return nil, err
	}

	entry := &packedCacheEntry{
		pack:       pack,
		detailed:   detailed,
		generation: generation,
		expires:    metaCacheNow().Add(packedCacheTTL),
	}
	s.packCache.Store(entry)
	return entry, nil
}

// buildPack builds the packed settings from the settings that were read.
func (s *Service) buildPack(ctx context.Context, m *Meta) (map[string]any, error) {
	policies, err := policy.Merge(m.Policies)
	if err != nil {
		return nil, err
	}

	// The upstream backend puts the advertisements that the instance shows
	// into the settings of it.
	ads, err := ad.New(s.pool, s.queries).Running(ctx, time.Now())
	if err != nil {
		return nil, err
	}

	packedAds := make([]any, 0, len(ads))
	for _, a := range ads {
		packedAds = append(packedAds, ad.Pack(a))
	}

	out := map[string]any{
		"maintainerName":                  m.MaintainerName,
		"maintainerEmail":                 m.MaintainerEmail,
		"version":                         appinfo.Version,
		"providesTarball":                 false,
		"name":                            m.Name,
		"shortName":                       m.ShortName,
		"uri":                             s.cfg.URL,
		"description":                     m.Description,
		"langs":                           stringSlice(m.Langs),
		"tosUrl":                          m.TermsOfServiceURL,
		"repositoryUrl":                   m.RepositoryURL,
		"feedbackUrl":                     m.FeedbackURL,
		"impressumUrl":                    m.ImpressumURL,
		"privacyPolicyUrl":                m.PrivacyPolicyURL,
		"inquiryUrl":                      m.InquiryURL,
		"disableRegistration":             m.DisableRegistration,
		"emailRequiredForSignup":          m.EmailRequiredForSignup,
		"approvalRequiredForRegistration": m.ApprovalRequiredForRegistration,
		"enableHcaptcha":                  m.EnableHcaptcha,
		"hcaptchaSiteKey":                 m.HcaptchaSiteKey,
		"enableMcaptcha":                  m.EnableMcaptcha,
		"mcaptchaSiteKey":                 m.McaptchaSiteKey,
		"mcaptchaInstanceUrl":             m.McaptchaInstanceURL,
		"enableRecaptcha":                 m.EnableRecaptcha,
		"recaptchaSiteKey":                m.RecaptchaSiteKey,
		"enableTurnstile":                 m.EnableTurnstile,
		"turnstileSiteKey":                m.TurnstileSiteKey,
		"enableCap":                       m.EnableCap,
		"capSiteKey":                      m.CapSiteKey,
		"capInstanceUrl":                  m.CapInstanceURL,
		"googleAnalyticsMeasurementId":    m.GoogleAnalyticsMeasurementID,
		"microsoftClarityProjectId":       m.MicrosoftClarityProjectID,
		"cloudflareAnalyticsToken":        m.CloudflareAnalyticsToken,
		"githubOAuthAvailable":            s.oauthAvailable(config.OAuthTypeGithub, m.GithubClientID, m.GithubClientSecret),
		"googleOAuthAvailable":            s.oauthAvailable(config.OAuthTypeGoogle, m.GoogleClientID, m.GoogleClientSecret),
		"twoFactorPolicy":                 m.TwoFactorPolicy,
		"swPublickey":                     m.SwPublicKey,
		"themeColor":                      m.ThemeColor,
		"bannerUrl":                       m.BannerURL,
		"infoImageUrl":                    m.InfoImageURL,
		"serverErrorImageUrl":             m.ServerErrorImageURL,
		"notFoundImageUrl":                m.NotFoundImageURL,
		"iconUrl":                         m.IconURL,
		"backgroundImageUrl":              m.BackgroundImageURL,
		"logoImageUrl":                    m.LogoImageURL,
		"maxNoteTextLength":               m.MaxNoteTextLength,
		"defaultLightTheme":               theme(m.DefaultLightTheme),
		"defaultDarkTheme":                theme(m.DefaultDarkTheme),
		"clientOptions":                   clientOptions(m.ClientOptions),
		"ads":                             packedAds,
		"notesPerOneAd":                   m.NotesPerOneAd,
		"enableEmail":                     m.EnableEmail,
		"enableServiceWorker":             m.EnableServiceWorker,
		"serverRules":                     stringSlice(m.ServerRules),
		"policies":                        policies,
		"sentryForFrontend":               s.sentryForFrontend(),
		"mediaProxy":                      s.cfg.MediaProxyURL(),
		"enableUrlPreview":                m.URLPreviewEnabled,
		"noteSearchableScope":             s.noteSearchableScope(),
		"maxFileSize":                     s.cfg.MaxFileSize,
		// The setting names the instances the instance federates with. It
		// holds "none" until the administration turns the federation on.
		//
		// The rules are the ones of the upstream MetaEntityService.pack.
		//
		// Source: packages/backend/src/core/entities/MetaEntityService.ts:137
		"federation": m.Federation,
	}

	return out, nil
}

// PackDetailed renders the settings of the instance in the detailed packed
// form.
//
// The rules are the ones of the upstream MetaEntityService.
func (s *Service) PackDetailed(ctx context.Context) (map[string]any, error) {
	entry, err := s.packed(ctx)
	if err != nil {
		return nil, err
	}
	return maps.Clone(entry.detailed), nil
}

// buildDetailed adds the detailed fields to the packed settings.
func (s *Service) buildDetailed(ctx context.Context, pack map[string]any, m *Meta) (map[string]any, error) {
	packed := maps.Clone(pack)

	policies, _ := packed["policies"].(map[string]any)

	packed["cacheRemoteFiles"] = m.CacheRemoteFiles
	packed["cacheRemoteSensitiveFiles"] = m.CacheRemoteSensitiveFiles
	packed["proxyRemoteFiles"] = m.ProxyRemoteFiles
	// The instance needs its first account before it is ready.
	packed["requireSetup"] = m.RootUserID == nil
	packed["proxyAccountName"] = s.proxyAccountName(ctx)

	packed["features"] = map[string]any{
		"localTimeline":          policyBool(policies, "ltlAvailable"),
		"globalTimeline":         policyBool(policies, "gtlAvailable"),
		"registration":           !m.DisableRegistration,
		"emailRequiredForSignup": m.EmailRequiredForSignup,
		"hcaptcha":               m.EnableHcaptcha,
		"recaptcha":              m.EnableRecaptcha,
		"turnstile":              m.EnableTurnstile,
		"objectStorage":          m.UseObjectStorage,
		"serviceWorker":          m.EnableServiceWorker,
		"miauth":                 true,
	}
	return packed, nil
}

// proxyAccountName returns the name of the account that fetches the files of
// the other instances.
//
// The upstream backend reads the account of the type "proxy" out of the
// system accounts.
func (s *Service) proxyAccountName(ctx context.Context) string {
	name, err := s.queries.MetaProxyAccountName(ctx)
	if err != nil {
		// The instance has no proxy account. The upstream backend creates one
		// when the federation is turned on.
		return ""
	}
	return name
}

// noteSearchableScope tells where the notes may be searched.
func (s *Service) noteSearchableScope() string {
	if s.cfg.Meilisearch != nil && s.cfg.Meilisearch.Scope == "local" {
		return "local"
	}
	return "global"
}

// theme renders a theme of the instance.
//
// The upstream backend stores the theme as a JSON5 document and publishes it
// as a JSON text, so that the frontend may read it without a parser. The port
// has no JSON5 parser, so a theme that is not plain JSON is published as it
// is.
func theme(value *string) any {
	if value == nil {
		return nil
	}

	var parsed any
	if err := json.Unmarshal([]byte(*value), &parsed); err != nil {
		return *value
	}
	raw, err := json.Marshal(parsed)
	if err != nil {
		return *value
	}
	return string(raw)
}

// clientOptions renders the options the frontend reads.
func clientOptions(raw json.RawMessage) any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

// policyBool reads a boolean policy.
func policyBool(policies map[string]any, name string) bool {
	value, _ := policies[name].(bool)
	return value
}

// stringSlice renders a list of strings, never as null.
func stringSlice(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// sentryForFrontend tells the client of the instance where to send the errors
// of the browser.
//
// The upstream backend writes the setting of its configuration into the meta
// of the instance (packages/backend/src/core/entities/MetaEntityService.ts),
// and the client of the instance reads it there and starts the library of
// Sentry when it is there.
//
// The setting is nothing when the instance sends its errors nowhere, and the
// client of the instance does not start the library of Sentry then.
func (s *Service) sentryForFrontend() any {
	if s == nil || s.cfg == nil {
		return nil
	}

	setting := s.cfg.SentryForFrontendOf()
	if setting == nil {
		return nil
	}

	out := map[string]any{
		"options": setting.Options,
	}

	// The three integrations are named by the upstream backend, and the
	// client of the instance reads them by their names. An integration
	// that the setting does not name is an integration that the client
	// does not start, and the client decides that by the name of it
	// being there.
	if setting.VueIntegration != nil {
		out["vueIntegration"] = setting.VueIntegration
	}
	if setting.BrowserTracingIntegration != nil {
		out["browserTracingIntegration"] = setting.BrowserTracingIntegration
	}
	if setting.ReplayIntegration != nil {
		out["replayIntegration"] = setting.ReplayIntegration
	}

	return out
}
