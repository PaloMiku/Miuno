/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"math"
	"net/url"
	"sort"
	"strings"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/core/mail"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/policy"
	"github.com/PaloMiku/miuno/internal/core/reactionbuffering"
	"github.com/PaloMiku/miuno/internal/core/systemaccount"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/storage"
	"github.com/PaloMiku/miuno/internal/webpush"
)

// adminMetaList renders the list of the names of the instances of a setting.
//
// The upstream backend writes the names of the instances in small letters,
// because it compares them in small letters, and it orders the names of the
// instances the account silences and takes the names that are there twice out
// of them.
//
// Source: packages/backend/src/server/api/endpoints/admin/update-meta.ts
func adminMetaList(param adminMetaParam, list []string) []string {
	if param.lower {
		out := make([]string, 0, len(list))
		for _, text := range list {
			out = append(out, strings.ToLower(text))
		}
		list = out
	}

	if param.sort {
		sort.Strings(list)

		out := make([]string, 0, len(list))
		last := ""
		for _, text := range list {
			if text == "" || text == last {
				continue
			}
			last = text
			out = append(out, text)
		}
		list = out
	}

	return list
}

// adminMeta shows the settings of the instance to the administration.
//
// The rules are the ones of the upstream admin/meta endpoint: only an
// administrator may call it, and the answer holds every setting of the
// instance.
func adminMeta(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	settings, err := meta.LoadAdmin(ctx, req.Deps.Queries)
	if err != nil {
		return nil, err
	}

	out := meta.PackAdmin(settings)
	out["driveStorageConfig"] = redactSettingSecrets(out["driveStorageConfig"])

	// The upstream backend answers with the version of the backend and with
	// the address of the instance.
	out["version"] = appinfo.Version
	out["uri"] = req.Deps.Config.URL

	// The port has no other instance, so the account of the proxy holds
	// nothing but the description of it. The account has to be there anyway,
	// because the administration of the instance shows it.
	proxy, err := req.Deps.SystemAccounts.Fetch(ctx, systemaccount.KindProxy)
	if err != nil {
		return nil, err
	}
	out["proxyAccountId"] = proxy.ID

	// The policies of the instance are the policies of the default role
	// together with the ones that the instance sets.
	instance, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}
	policies, err := policy.Merge(instance.Policies)
	if err != nil {
		return nil, err
	}
	out["policies"] = policies

	return out, nil
}

// validateMailSettings refuses provider settings that no sender could use.
func validateMailSettings(sets map[string]any) error {
	if value, present := sets["emailProvider"]; present {
		provider, ok := value.(string)
		if !ok || !mail.ValidProvider(provider) {
			return apierr.NewInvalidParam()
		}
	}
	if value, present := sets["mailgunRegion"]; present {
		region, ok := value.(string)
		if !ok || !mail.ValidMailgunRegion(region) {
			return apierr.NewInvalidParam()
		}
	}
	if value, present := sets["sesRegion"]; present {
		region, ok := value.(string)
		if !ok || !mail.ValidSESRegion(region) {
			return apierr.NewInvalidParam()
		}
	}
	return nil
}

// validateDriveStorageParams refuses storage settings that no backend could
// use. The type of every setting is checked where it is read; these checks
// guard the values that the storage itself would otherwise meet at upload
// time, when a refused configuration would take every upload with it.
func validateDriveStorageParams(sets map[string]any) error {
	if value, ok := sets["driveFolder"]; ok {
		folder, ok := value.(string)
		if !ok || !validDriveFolder(folder) {
			return apierr.NewInvalidParam()
		}
	}
	if value, ok := sets["driveBaseUrl"]; ok && value != nil {
		text, ok := value.(string)
		if !ok {
			return apierr.NewInvalidParam()
		}
		parsed, err := url.Parse(text)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return apierr.NewInvalidParam()
		}
	}
	if value, ok := sets["drivePreviousFolders"]; ok {
		folders, ok := value.([]string)
		if !ok {
			return apierr.NewInvalidParam()
		}
		for _, folder := range folders {
			if !validDriveFolder(folder) {
				return apierr.NewInvalidParam()
			}
		}
	}
	if value, ok := sets["drivePreviousS3"]; ok {
		locations, ok := value.([]any)
		if !ok {
			return apierr.NewInvalidParam()
		}
		for _, item := range locations {
			fields, ok := item.(map[string]any)
			if !ok {
				return apierr.NewInvalidParam()
			}
			bucket, _ := fields["bucket"].(string)
			endpoint, _ := fields["endpoint"].(string)
			accessKey, _ := fields["accessKey"].(string)
			secretKey, _ := fields["secretKey"].(string)
			if bucket == "" || strings.ContainsAny(bucket, "/\\?#@") ||
				strings.ContainsAny(endpoint, "/\\?#@") || (accessKey == "") != (secretKey == "") {
				return apierr.NewInvalidParam()
			}
			for _, name := range []string{"useSSL", "forcePathStyle"} {
				if raw, exists := fields[name]; exists {
					if _, ok := raw.(bool); !ok {
						return apierr.NewInvalidParam()
					}
				}
			}
		}
	}
	if value, ok := sets["driveStorageBackend"]; ok {
		backend, ok := value.(string)
		if !ok || len(backend) > 64 {
			return apierr.NewInvalidParam()
		}
		if backend != "" && !validStorageBackendName(backend) {
			return apierr.NewInvalidParam()
		}
		if raw, exists := sets["driveStorageConfig"]; exists && backend != "" {
			encoded, err := json.Marshal(raw)
			if err != nil {
				return apierr.NewInvalidParam()
			}
			switch backend {
			case "webdav":
				var config storage.WebDAVConfig
				if json.Unmarshal(encoded, &config) != nil {
					return apierr.NewInvalidParam()
				}
				if _, err := storage.NewWebDAV(config, "https://miuno.invalid"); err != nil {
					return apierr.NewInvalidParam()
				}
			case "sftp":
				var config storage.SFTPConfig
				if json.Unmarshal(encoded, &config) != nil {
					return apierr.NewInvalidParam()
				}
				if _, err := storage.NewSFTP(config, "https://miuno.invalid"); err != nil {
					return apierr.NewInvalidParam()
				}
			case "ftps":
				var config storage.FTPSConfig
				if json.Unmarshal(encoded, &config) != nil {
					return apierr.NewInvalidParam()
				}
				if _, err := storage.NewFTPS(config, "https://miuno.invalid"); err != nil {
					return apierr.NewInvalidParam()
				}
			}
		}
	}
	if value, ok := sets["driveStorageConfig"]; ok {
		if _, ok := value.(map[string]any); !ok {
			return apierr.NewInvalidParam()
		}
	}
	return nil
}

func validStorageBackendName(value string) bool {
	for i, char := range value {
		if (char >= 'a' && char <= 'z') || (i > 0 && char >= '0' && char <= '9') || (i > 0 && (char == '-' || char == '_')) {
			continue
		}
		return false
	}
	return value != ""
}

func preserveDriveStorageSecrets(ctx context.Context, req *api.Request, sets map[string]any) error {
	incoming, ok := sets["driveStorageConfig"].(map[string]any)
	if !ok {
		return nil
	}
	current, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return err
	}
	selected := current.DriveStorageBackend
	if value, exists := sets["driveStorageBackend"]; exists {
		selected, _ = value.(string)
	}
	if selected != current.DriveStorageBackend {
		return nil
	}
	var existing map[string]any
	if len(current.DriveStorageConfig) > 0 {
		if err := json.Unmarshal(current.DriveStorageConfig, &existing); err != nil {
			return err
		}
	}
	mergeSettingSecrets(incoming, existing)
	sets["driveStorageConfig"] = incoming
	return nil
}

func mergeSettingSecrets(incoming, existing map[string]any) {
	for key, oldValue := range existing {
		value, present := incoming[key]
		lower := strings.ToLower(key)
		secret := strings.Contains(lower, "password") || strings.Contains(lower, "secret") ||
			strings.Contains(lower, "privatekey") || strings.Contains(lower, "accesskey")
		if secret {
			if !present || value == nil || value == "" || value == "********" || value == "[redacted]" {
				incoming[key] = oldValue
			}
			continue
		}
		newMap, newOK := value.(map[string]any)
		oldMap, oldOK := oldValue.(map[string]any)
		if present && newOK && oldOK {
			mergeSettingSecrets(newMap, oldMap)
		}
	}
}

func retainPreviousDriveStorage(ctx context.Context, req *api.Request, sets map[string]any) error {
	changed := false
	for key := range sets {
		if key == "driveStorageBackend" || key == "driveStorageConfig" || key == "driveFolder" ||
			key == "driveBaseUrl" || key == "useObjectStorage" || strings.HasPrefix(key, "objectStorage") {
			changed = true
			break
		}
	}
	if !changed {
		return nil
	}
	current, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return err
	}
	kind := current.DriveStorageBackend
	var config json.RawMessage
	if kind == "" {
		kind = "local"
		if current.UseObjectStorage {
			kind = "s3"
		}
		config, err = json.Marshal(legacyDriveStorageSettings(current))
	} else {
		config = append(json.RawMessage(nil), current.DriveStorageConfig...)
	}
	if err != nil || len(config) == 0 {
		return err
	}
	type previous struct {
		Kind   string          `json:"kind"`
		Config json.RawMessage `json:"config"`
	}
	list := make([]previous, 0)
	if len(current.DrivePreviousStorage) > 0 {
		if err := json.Unmarshal(current.DrivePreviousStorage, &list); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return err
	}
	for _, item := range list {
		prior, _ := json.Marshal(item.Config)
		if item.Kind == kind && subtle.ConstantTimeCompare(prior, encoded) == 1 {
			return nil
		}
	}
	list = append(list, previous{Kind: kind, Config: config})
	sets["drivePreviousStorage"] = list
	return nil
}

func legacyDriveStorageSettings(current *meta.Meta) map[string]any {
	settings := map[string]any{
		"DriveFolder":                current.DriveFolder,
		"DriveBaseURL":               current.DriveBaseURL,
		"DriveAllowNonDurableWrites": current.DriveAllowNonDurableWrites,
		"UseObjectStorage":           current.UseObjectStorage,
	}
	if current.UseObjectStorage {
		settings["ObjectStorageBucket"] = current.ObjectStorageBucket
		settings["ObjectStoragePrefix"] = current.ObjectStoragePrefix
		settings["ObjectStorageBaseURL"] = current.ObjectStorageBaseURL
		settings["ObjectStorageEndpoint"] = current.ObjectStorageEndpoint
		settings["ObjectStorageRegion"] = current.ObjectStorageRegion
		settings["ObjectStorageAccessKey"] = current.ObjectStorageAccessKey
		settings["ObjectStorageSecretKey"] = current.ObjectStorageSecretKey
		settings["ObjectStoragePort"] = current.ObjectStoragePort
		settings["ObjectStorageUseSSL"] = current.ObjectStorageUseSSL
		settings["ObjectStorageUseProxy"] = current.ObjectStorageUseProxy
		settings["ObjectStorageSetPublicRead"] = current.ObjectStorageSetPublicRead
		settings["ObjectStorageS3ForcePathStyle"] = current.ObjectStorageS3ForcePathStyle
	}
	return settings
}

func redactAdminSettings(settings meta.AdminSettings) map[string]any {
	redacted := make(map[string]any, len(settings))
	for key, value := range settings {
		redacted[key] = redactSettingSecrets(value)
	}
	return redacted
}

func redactSettingSecrets(value any) any {
	switch item := value.(type) {
	case map[string]any:
		redacted := make(map[string]any, len(item))
		for key, nested := range item {
			lower := strings.ToLower(key)
			if strings.Contains(lower, "password") || strings.Contains(lower, "secret") ||
				strings.Contains(lower, "privatekey") || strings.Contains(lower, "accesskey") ||
				strings.Contains(lower, "token") || strings.Contains(lower, "credential") || strings.Contains(lower, "apikey") {
				redacted[key] = "[redacted]"
			} else {
				redacted[key] = redactSettingSecrets(nested)
			}
		}
		return redacted
	case []any:
		redacted := make([]any, len(item))
		for i, nested := range item {
			redacted[i] = redactSettingSecrets(nested)
		}
		return redacted
	case json.RawMessage:
		var decoded any
		if json.Unmarshal(item, &decoded) == nil {
			return redactSettingSecrets(decoded)
		}
		return "[redacted]"
	case []byte:
		var decoded any
		if json.Unmarshal(item, &decoded) == nil {
			return redactSettingSecrets(decoded)
		}
		return "[redacted]"
	default:
		return value
	}
}

func validDriveFolder(folder string) bool {
	return strings.TrimSpace(folder) != "" && !strings.ContainsRune(folder, 0)
}

// adminUpdateMeta changes the settings of the instance.
//
// The rules are the ones of the upstream admin/update-meta endpoint: only an
// administrator may call it, and only the settings that the caller names
// change.
func adminUpdateMeta(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	sets, err := readAdminMetaParams(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := preserveDriveStorageSecrets(ctx, req, sets); err != nil {
		return nil, err
	}
	if err := retainPreviousDriveStorage(ctx, req, sets); err != nil {
		return nil, err
	}
	// The storage settings are checked before they are written: a rejected
	// configuration would otherwise make the next upload fail.
	if err := validateDriveStorageParams(sets); err != nil {
		return nil, err
	}
	if err := validateMailSettings(sets); err != nil {
		return nil, err
	}

	before, err := meta.LoadAdmin(ctx, req.Deps.Queries)
	if err != nil {
		return nil, err
	}

	if err := meta.UpdateAdmin(ctx, req.Deps.Queries, sets); err != nil {
		return nil, err
	}
	if req.Deps.PerfConfig != nil {
		if err := req.Deps.PerfConfig.Refresh(ctx); err != nil {
			slog.Default().Warn("the performance settings were saved but this node did not refresh them", "error", err)
		}
	}

	after, err := meta.LoadAdmin(ctx, req.Deps.Queries)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateServerSettings", map[string]any{
		"before": redactAdminSettings(before),
		"after":  redactAdminSettings(after),
	}); err != nil {
		return nil, err
	}

	// The buffering of the reactions follows the setting. Pending movements
	// stay in the outbox and are drained by the shared worker, whichever way
	// the switch moved.
	if before["enableReactionsBuffering"] != after["enableReactionsBuffering"] {
		reactionbuffering.Notify()
	}

	// The service worker of the client signs the notifications of the browser
	// with a pair of the keys of the application, and a browser subscribes
	// with the public key of it. The keys are made when the service worker is
	// turned on and the instance holds none, because an instance that serves
	// the subscriptions with no key serves a subscription that no
	// notification is ever signed for.
	if err := ensureVAPIDKeys(ctx, req); err != nil {
		return nil, err
	}

	return nil, nil
}

// ensureVAPIDKeys makes the pair of the keys of the notifications of the
// browser when the service worker of the client is on and the instance holds
// none.
//
// The rules are the ones of the upstream ServerService, which makes the pair
// when the operator turns the service worker on.
func ensureVAPIDKeys(ctx context.Context, req *api.Request) error {
	settings, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return err
	}
	if !settings.EnableServiceWorker {
		return nil
	}
	if settings.SwPublicKey != nil && *settings.SwPublicKey != "" &&
		settings.SwPrivateKey != nil && *settings.SwPrivateKey != "" {
		return nil
	}

	keys, err := webpush.GenerateKeys()
	if err != nil {
		return err
	}

	return meta.UpdateAdmin(ctx, req.Deps.Queries, map[string]any{
		"swPublicKey":  keys.PublicKey,
		"swPrivateKey": keys.PrivateKey,
	})
}

// The kinds of the values of the parameters of the admin/update-meta
// endpoint.
const (
	adminMetaBool        = "bool"
	adminMetaString      = "string"
	adminMetaInt         = "int"
	adminMetaBigInt      = "bigint"
	adminMetaStringArray = "stringArray"
	adminMetaDocument    = "document"
	// adminMetaDocumentArray holds a list of the documents.
	//
	// The software whose delivery the instance suspends is a list of the
	// entries of it (each one names the software and the range of the
	// versions of it), and a list is what the panel of the administration
	// sends: a value that is read as one document refuses the list.
	adminMetaDocumentArray = "documentArray"
)

// adminMetaParam is one parameter of the admin/update-meta endpoint.
type adminMetaParam struct {
	// name is the name of the parameter.
	name string
	// kind is the kind of the value of the parameter.
	kind string
	// empty turns an empty text into a null value.
	//
	// The upstream backend does that for the settings that hold a secret, so
	// that a client may clear them without knowing the value.
	empty bool
	// filter drops the empty texts of a list.
	filter bool
	// lower writes the texts of a list in small letters.
	//
	// The upstream backend does that for the names of the instances, because
	// it compares them in small letters.
	lower bool
	// sort orders the texts of a list.
	//
	// The upstream backend does that for the instances the account silences,
	// so that the list of them holds no name twice.
	sort bool
}

// adminMetaParams lists the parameters of the admin/update-meta endpoint.
//
// The rules are the ones of the upstream admin/update-meta endpoint.
var adminMetaParams = []adminMetaParam{
	{name: "disableRegistration", kind: adminMetaBool},
	{name: "approvalRequiredForRegistration", kind: adminMetaBool},
	{name: "pinnedUsers", kind: adminMetaStringArray, filter: true},
	{name: "hiddenTags", kind: adminMetaStringArray, filter: true},
	{name: "blockedHosts", kind: adminMetaStringArray, filter: true, lower: true},
	{name: "bubbleInstances", kind: adminMetaStringArray, filter: true, lower: true},
	{name: "silencedHosts", kind: adminMetaStringArray, sort: true},
	{name: "mediaSilencedHosts", kind: adminMetaStringArray, sort: true},
	{name: "federation", kind: adminMetaString},
	{name: "federationHosts", kind: adminMetaStringArray, filter: true, lower: true},
	{name: "sensitiveWords", kind: adminMetaStringArray, filter: true},
	{name: "prohibitedWords", kind: adminMetaStringArray, filter: true},
	{name: "prohibitedWordsForNameOfUser", kind: adminMetaStringArray, filter: true},
	{name: "themeColor", kind: adminMetaString},
	{name: "bannerUrl", kind: adminMetaString},
	{name: "serverErrorImageUrl", kind: adminMetaString},
	{name: "infoImageUrl", kind: adminMetaString},
	{name: "notFoundImageUrl", kind: adminMetaString},
	{name: "iconUrl", kind: adminMetaString},
	{name: "app192IconUrl", kind: adminMetaString},
	{name: "app512IconUrl", kind: adminMetaString},
	{name: "backgroundImageUrl", kind: adminMetaString},
	{name: "logoImageUrl", kind: adminMetaString},
	{name: "name", kind: adminMetaString},
	{name: "shortName", kind: adminMetaString},
	{name: "description", kind: adminMetaString},
	{name: "defaultLightTheme", kind: adminMetaString},
	{name: "defaultDarkTheme", kind: adminMetaString},
	{name: "clientOptions", kind: adminMetaDocument},
	{name: "cacheRemoteFiles", kind: adminMetaBool},
	{name: "cacheRemoteSensitiveFiles", kind: adminMetaBool},
	{name: "emailRequiredForSignup", kind: adminMetaBool},
	{name: "enableActiveEmailValidation", kind: adminMetaBool},
	{name: "enableVerifymailApi", kind: adminMetaBool},
	{name: "verifymailAuthKey", kind: adminMetaString, empty: true},
	{name: "enableTruemailApi", kind: adminMetaBool},
	{name: "truemailInstance", kind: adminMetaString, empty: true},
	{name: "truemailAuthKey", kind: adminMetaString, empty: true},
	{name: "enableHcaptcha", kind: adminMetaBool},
	{name: "hcaptchaSiteKey", kind: adminMetaString},
	{name: "hcaptchaSecretKey", kind: adminMetaString},
	{name: "enableMcaptcha", kind: adminMetaBool},
	{name: "mcaptchaSiteKey", kind: adminMetaString},
	{name: "mcaptchaInstanceUrl", kind: adminMetaString},
	{name: "mcaptchaSecretKey", kind: adminMetaString},
	{name: "enableRecaptcha", kind: adminMetaBool},
	{name: "recaptchaSiteKey", kind: adminMetaString},
	{name: "recaptchaSecretKey", kind: adminMetaString},
	{name: "enableTurnstile", kind: adminMetaBool},
	{name: "turnstileSiteKey", kind: adminMetaString},
	{name: "turnstileSecretKey", kind: adminMetaString},
	{name: "googleAnalyticsMeasurementId", kind: adminMetaString, empty: true},
	{name: "microsoftClarityProjectId", kind: adminMetaString, empty: true},
	{name: "cloudflareAnalyticsToken", kind: adminMetaString, empty: true},
	{name: "githubClientId", kind: adminMetaString, empty: true},
	{name: "githubClientSecret", kind: adminMetaString, empty: true},
	{name: "googleClientId", kind: adminMetaString, empty: true},
	{name: "googleClientSecret", kind: adminMetaString, empty: true},
	{name: "twoFactorPolicy", kind: adminMetaString},
	{name: "sensitiveMediaDetection", kind: adminMetaString},
	{name: "sensitiveMediaDetectionSensitivity", kind: adminMetaString},
	{name: "setSensitiveFlagAutomatically", kind: adminMetaBool},
	{name: "enableSensitiveMediaDetectionForVideos", kind: adminMetaBool},
	{name: "sensitiveMediaDetectionApiUrl", kind: adminMetaString, empty: true},
	{name: "sensitiveMediaDetectionApiKey", kind: adminMetaString, empty: true},
	{name: "sensitiveMediaDetectionTimeout", kind: adminMetaInt},
	{name: "sensitiveMediaDetectionMaxImagesPerRequest", kind: adminMetaInt},
	{name: "maintainerName", kind: adminMetaString},
	{name: "maintainerEmail", kind: adminMetaString},
	{name: "langs", kind: adminMetaStringArray, filter: true},
	{name: "enableEmail", kind: adminMetaBool},
	{name: "email", kind: adminMetaString},
	{name: "smtpSecure", kind: adminMetaBool},
	{name: "smtpHost", kind: adminMetaString},
	{name: "smtpPort", kind: adminMetaInt},
	{name: "smtpUser", kind: adminMetaString},
	{name: "smtpPass", kind: adminMetaString},
	{name: "emailProvider", kind: adminMetaString},
	{name: "resendApiKey", kind: adminMetaString, empty: true},
	{name: "sendgridApiKey", kind: adminMetaString, empty: true},
	{name: "mailgunApiKey", kind: adminMetaString, empty: true},
	{name: "mailgunDomain", kind: adminMetaString},
	{name: "mailgunRegion", kind: adminMetaString},
	{name: "sesAccessKeyId", kind: adminMetaString, empty: true},
	{name: "sesSecretAccessKey", kind: adminMetaString, empty: true},
	{name: "sesRegion", kind: adminMetaString},
	{name: "enableServiceWorker", kind: adminMetaBool},
	{name: "swPublicKey", kind: adminMetaString},
	{name: "swPrivateKey", kind: adminMetaString},
	{name: "tosUrl", kind: adminMetaString},
	{name: "repositoryUrl", kind: adminMetaString},
	{name: "feedbackUrl", kind: adminMetaString},
	{name: "impressumUrl", kind: adminMetaString},
	{name: "privacyPolicyUrl", kind: adminMetaString},
	{name: "inquiryUrl", kind: adminMetaString},
	{name: "driveFolder", kind: adminMetaString},
	{name: "driveBaseUrl", kind: adminMetaString, empty: true},
	{name: "driveAllowNonDurableWrites", kind: adminMetaBool},
	{name: "drivePreviousFolders", kind: adminMetaStringArray},
	{name: "drivePreviousS3", kind: adminMetaDocumentArray},
	{name: "driveStorageBackend", kind: adminMetaString},
	{name: "driveStorageConfig", kind: adminMetaDocument},
	{name: "useObjectStorage", kind: adminMetaBool},
	{name: "objectStorageBaseUrl", kind: adminMetaString},
	{name: "objectStorageBucket", kind: adminMetaString},
	{name: "objectStoragePrefix", kind: adminMetaString},
	{name: "objectStorageEndpoint", kind: adminMetaString},
	{name: "objectStorageRegion", kind: adminMetaString},
	{name: "objectStoragePort", kind: adminMetaInt},
	{name: "objectStorageAccessKey", kind: adminMetaString},
	{name: "objectStorageSecretKey", kind: adminMetaString},
	{name: "objectStorageUseSSL", kind: adminMetaBool},
	{name: "objectStorageUseProxy", kind: adminMetaBool},
	{name: "objectStorageSetPublicRead", kind: adminMetaBool},
	{name: "objectStorageS3ForcePathStyle", kind: adminMetaBool},
	{name: "deeplAuthKey", kind: adminMetaString, empty: true},
	{name: "deeplIsPro", kind: adminMetaBool},
	{name: "enableIpLogging", kind: adminMetaBool},
	{name: "ipLoggingHeader", kind: adminMetaString, empty: true},
	{name: "enableActiveEmailValidation", kind: adminMetaBool},
	{name: "enableVerifymailApi", kind: adminMetaBool},
	{name: "verifymailAuthKey", kind: adminMetaString, empty: true},
	{name: "enableTruemailApi", kind: adminMetaBool},
	{name: "truemailInstance", kind: adminMetaString, empty: true},
	{name: "truemailAuthKey", kind: adminMetaString, empty: true},
	{name: "enableChartsForRemoteUser", kind: adminMetaBool},
	{name: "enableChartsForFederatedInstances", kind: adminMetaBool},
	{name: "enableStatsForFederatedInstances", kind: adminMetaBool},
	{name: "enableServerMachineStats", kind: adminMetaBool},
	{name: "enableIdenticonGeneration", kind: adminMetaBool},
	{name: "serverRules", kind: adminMetaStringArray},
	{name: "bannedEmailDomains", kind: adminMetaStringArray},
	{name: "preservedUsernames", kind: adminMetaStringArray},
	{name: "manifestJsonOverride", kind: adminMetaString},
	{name: "enableFanoutTimeline", kind: adminMetaBool},
	{name: "enableFanoutTimelineDbFallback", kind: adminMetaBool},
	{name: "perLocalUserUserTimelineCacheMax", kind: adminMetaInt},
	{name: "perRemoteUserUserTimelineCacheMax", kind: adminMetaInt},
	{name: "perUserHomeTimelineCacheMax", kind: adminMetaInt},
	{name: "perUserListTimelineCacheMax", kind: adminMetaInt},
	{name: "enableReactionsBuffering", kind: adminMetaBool},
	{name: "notesPerOneAd", kind: adminMetaInt},
	{name: "maxNoteTextLength", kind: adminMetaInt},
	{name: "urlPreviewEnabled", kind: adminMetaBool},
	{name: "urlPreviewAllowRedirect", kind: adminMetaBool},
	{name: "urlPreviewTimeout", kind: adminMetaInt},
	{name: "urlPreviewMaximumContentLength", kind: adminMetaBigInt},
	{name: "urlPreviewRequireContentLength", kind: adminMetaBool},
	{name: "urlPreviewUserAgent", kind: adminMetaString, empty: true},
	{name: "urlPreviewSummaryProxyUrl", kind: adminMetaString, empty: true},
	{name: "urlPreviewSensitiveList", kind: adminMetaStringArray, filter: true},
	{name: "deliverSuspendedSoftware", kind: adminMetaDocumentArray},
	{name: "singleUserMode", kind: adminMetaBool},
	{name: "ugcVisibilityForVisitor", kind: adminMetaString},
	{name: "proxyRemoteFiles", kind: adminMetaBool},
	{name: "signToActivityPubGet", kind: adminMetaBool},
	{name: "allowExternalApRedirect", kind: adminMetaBool},
	{name: "enableRemoteNotesCleaning", kind: adminMetaBool},
	{name: "remoteNotesCleaningExpiryDaysForEachNotes", kind: adminMetaInt},
	{name: "remoteNotesCleaningMaxProcessingDurationInMinutes", kind: adminMetaInt},
	{name: "showRoleBadgesOfRemoteUsers", kind: adminMetaBool},
	{name: "defaultFollowApprovalLocalSeconds", kind: adminMetaInt},
}

// validIPLoggingHeader reports whether the name is a request header name.
func validIPLoggingHeader(name string) bool {
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return name != ""
}

// readAdminMetaParams reads the settings that the caller wants to change.
//
// The rules are the ones of the upstream admin/update-meta endpoint: a setting
// that the caller did not name stays as it is, and a setting that the caller
// named with an empty text is cleared when it holds a secret.
func readAdminMetaParams(ctx context.Context, req *api.Request) (map[string]any, error) {
	out := map[string]any{}

	for _, param := range adminMetaParams {
		raw, present := req.Params[param.name]
		if !present {
			continue
		}

		// The upstream backend leaves a setting alone when the client sends
		// null for a setting that holds no null.
		if raw == nil && param.kind != adminMetaString && param.kind != adminMetaDocument {
			continue
		}

		switch param.kind {
		case adminMetaBool:
			value, ok := raw.(bool)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			out[meta.AdminColumnName(param.name)] = value

		case adminMetaString:
			if raw == nil {
				out[meta.AdminColumnName(param.name)] = nil
				continue
			}
			value, ok := raw.(string)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			if param.empty && value == "" {
				out[meta.AdminColumnName(param.name)] = nil
				continue
			}
			out[meta.AdminColumnName(param.name)] = value

		case adminMetaInt, adminMetaBigInt:
			value, ok := raw.(float64)
			if !ok || value != math.Trunc(value) {
				return nil, apierr.NewInvalidParam()
			}
			if param.kind == adminMetaBigInt {
				if value < -9223372036854775808.0 || value >= 9223372036854775808.0 {
					return nil, apierr.NewInvalidParam()
				}
				out[meta.AdminColumnName(param.name)] = int64(value)
				continue
			}
			if value < math.MinInt32 || value > math.MaxInt32 {
				return nil, apierr.NewInvalidParam()
			}
			out[meta.AdminColumnName(param.name)] = int32(value)

		case adminMetaStringArray:
			if raw == nil {
				continue
			}
			values, ok := raw.([]any)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			list := []string{}
			for _, item := range values {
				text, ok := item.(string)
				if !ok {
					return nil, apierr.NewInvalidParam()
				}
				if param.filter && text == "" {
					continue
				}
				list = append(list, text)
			}
			out[meta.AdminColumnName(param.name)] = adminMetaList(param, list)

		case adminMetaDocument:
			if raw == nil {
				out[meta.AdminColumnName(param.name)] = nil
				continue
			}
			value, ok := raw.(map[string]any)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			out[meta.AdminColumnName(param.name)] = value

		case adminMetaDocumentArray:
			if raw == nil {
				continue
			}
			values, ok := raw.([]any)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			out[meta.AdminColumnName(param.name)] = values
		}
	}

	// The upstream backend only keeps the address of the source of the
	// instance when it is an address.
	if value, ok := out["repositoryUrl"].(string); ok {
		if _, err := url.ParseRequestURI(value); err != nil {
			out["repositoryUrl"] = nil
		}
	}

	if value, ok := out["maxNoteTextLength"].(int32); ok {
		if value < 1 || int(value) > note.DBMaxNoteTextLength {
			return nil, apierr.NewInvalidParam()
		}
	}

	if value, ok := out["ipLoggingHeader"].(string); ok {
		header := strings.TrimSpace(value)
		if header == "" {
			out["ipLoggingHeader"] = nil
		} else if !validIPLoggingHeader(header) {
			return nil, apierr.NewInvalidParam()
		} else {
			out["ipLoggingHeader"] = header
		}
	}

	// The upstream backend takes the address of the proxy of the previews
	// from the parameter that it deprecated.
	if _, ok := out["urlPreviewSummaryProxyUrl"]; !ok {
		if value, present := req.Params["summalyProxy"]; present {
			text, ok := value.(string)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			if strings.TrimSpace(text) == "" {
				out["urlPreviewSummaryProxyUrl"] = nil
			} else {
				out["urlPreviewSummaryProxyUrl"] = text
			}
		}
	}

	// The upstream backend adds the options of the client to the ones that
	// the instance holds.
	if value, ok := out["clientOptions"].(map[string]any); ok {
		current, err := meta.Load(ctx, req.Deps.Pool)
		if err != nil {
			return nil, err
		}
		merged := map[string]any{}
		if len(current.ClientOptions) > 0 {
			if err := json.Unmarshal(current.ClientOptions, &merged); err != nil {
				return nil, err
			}
		}
		for key, item := range value {
			merged[key] = item
		}
		out["clientOptions"] = merged
	}

	return out, nil
}
