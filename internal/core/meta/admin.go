/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package meta holds the settings of the instance.
//
// The upstream backend holds them in the service `MetaService` and in the
// table of the settings of it, and the port holds them in the same way.
//
// Source: packages/backend/src/core/MetaService.ts
package meta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// AdminSettings holds the settings of the instance as the administration reads
// them.
//
// The keys are the names of the columns of the meta table.
type AdminSettings map[string]any

// adminMetaField is one field of the answer of the admin/meta endpoint.
//
// The name is the name of the field in the answer and the column is the
// column of the meta table that holds the value of it.
type adminMetaField struct {
	// name is the name of the field in the answer.
	name string
	// column is the column of the meta table that holds the value of it.
	column string
}

// adminMetaFields lists the fields of the answer of the admin/meta endpoint.
//
// The rules are the ones of the upstream admin/meta endpoint, which answers
// with every column of the row of the settings.
var adminMetaFields = []adminMetaField{
	{name: "maintainerName", column: "maintainerName"},
	{name: "maintainerEmail", column: "maintainerEmail"},
	{name: "name", column: "name"},
	{name: "shortName", column: "shortName"},
	{name: "description", column: "description"},
	{name: "langs", column: "langs"},
	{name: "tosUrl", column: "termsOfServiceUrl"},
	{name: "repositoryUrl", column: "repositoryUrl"},
	{name: "feedbackUrl", column: "feedbackUrl"},
	{name: "impressumUrl", column: "impressumUrl"},
	{name: "privacyPolicyUrl", column: "privacyPolicyUrl"},
	{name: "inquiryUrl", column: "inquiryUrl"},
	{name: "disableRegistration", column: "disableRegistration"},
	{name: "emailRequiredForSignup", column: "emailRequiredForSignup"},
	{name: "approvalRequiredForRegistration", column: "approvalRequiredForRegistration"},
	{name: "enableActiveEmailValidation", column: "enableActiveEmailValidation"},
	{name: "enableVerifymailApi", column: "enableVerifymailApi"},
	{name: "verifymailAuthKey", column: "verifymailAuthKey"},
	{name: "enableTruemailApi", column: "enableTruemailApi"},
	{name: "truemailInstance", column: "truemailInstance"},
	{name: "truemailAuthKey", column: "truemailAuthKey"},
	{name: "enableHcaptcha", column: "enableHcaptcha"},
	{name: "hcaptchaSiteKey", column: "hcaptchaSiteKey"},
	{name: "enableMcaptcha", column: "enableMcaptcha"},
	{name: "mcaptchaSiteKey", column: "mcaptchaSitekey"},
	{name: "mcaptchaInstanceUrl", column: "mcaptchaInstanceUrl"},
	{name: "enableRecaptcha", column: "enableRecaptcha"},
	{name: "recaptchaSiteKey", column: "recaptchaSiteKey"},
	{name: "enableTurnstile", column: "enableTurnstile"},
	{name: "turnstileSiteKey", column: "turnstileSiteKey"},
	{name: "enableCap", column: "enableCap"},
	{name: "capSiteKey", column: "capSitekey"},
	{name: "capInstanceUrl", column: "capInstanceUrl"},
	{name: "googleAnalyticsMeasurementId", column: "googleAnalyticsMeasurementId"},
	{name: "microsoftClarityProjectId", column: "microsoftClarityProjectId"},
	{name: "cloudflareAnalyticsToken", column: "cloudflareAnalyticsToken"},
	{name: "githubClientId", column: "githubClientId"},
	{name: "githubClientSecret", column: "githubClientSecret"},
	{name: "googleClientId", column: "googleClientId"},
	{name: "googleClientSecret", column: "googleClientSecret"},
	{name: "twoFactorPolicy", column: "twoFactorPolicy"},
	{name: "swPublickey", column: "swPublicKey"},
	{name: "themeColor", column: "themeColor"},
	{name: "bannerUrl", column: "bannerUrl"},
	{name: "serverErrorImageUrl", column: "serverErrorImageUrl"},
	{name: "notFoundImageUrl", column: "notFoundImageUrl"},
	{name: "infoImageUrl", column: "infoImageUrl"},
	{name: "iconUrl", column: "iconUrl"},
	{name: "app192IconUrl", column: "app192IconUrl"},
	{name: "app512IconUrl", column: "app512IconUrl"},
	{name: "backgroundImageUrl", column: "backgroundImageUrl"},
	{name: "logoImageUrl", column: "logoImageUrl"},
	{name: "defaultLightTheme", column: "defaultLightTheme"},
	{name: "defaultDarkTheme", column: "defaultDarkTheme"},
	{name: "clientOptions", column: "clientOptions"},
	{name: "enableEmail", column: "enableEmail"},
	{name: "enableServiceWorker", column: "enableServiceWorker"},
	{name: "cacheRemoteFiles", column: "cacheRemoteFiles"},
	{name: "cacheRemoteSensitiveFiles", column: "cacheRemoteSensitiveFiles"},
	{name: "pinnedUsers", column: "pinnedUsers"},
	{name: "hiddenTags", column: "hiddenTags"},
	{name: "blockedHosts", column: "blockedHosts"},
	{name: "silencedHosts", column: "silencedHosts"},
	{name: "mediaSilencedHosts", column: "mediaSilencedHosts"},
	{name: "sensitiveWords", column: "sensitiveWords"},
	{name: "prohibitedWords", column: "prohibitedWords"},
	{name: "prohibitedWordsForNameOfUser", column: "prohibitedWordsForNameOfUser"},
	{name: "preservedUsernames", column: "preservedUsernames"},
	{name: "hcaptchaSecretKey", column: "hcaptchaSecretKey"},
	{name: "mcaptchaSecretKey", column: "mcaptchaSecretKey"},
	{name: "recaptchaSecretKey", column: "recaptchaSecretKey"},
	{name: "turnstileSecretKey", column: "turnstileSecretKey"},
	{name: "capSecretKey", column: "capSecretKey"},
	{name: "sensitiveMediaDetection", column: "sensitiveMediaDetection"},
	{name: "sensitiveMediaDetectionSensitivity", column: "sensitiveMediaDetectionSensitivity"},
	{name: "setSensitiveFlagAutomatically", column: "setSensitiveFlagAutomatically"},
	{name: "enableSensitiveMediaDetectionForVideos", column: "enableSensitiveMediaDetectionForVideos"},
	{name: "sensitiveMediaDetectionApiUrl", column: "sensitiveMediaDetectionApiUrl"},
	{name: "sensitiveMediaDetectionApiKey", column: "sensitiveMediaDetectionApiKey"},
	{name: "sensitiveMediaDetectionTimeout", column: "sensitiveMediaDetectionTimeout"},
	{name: "sensitiveMediaDetectionMaxImagesPerRequest", column: "sensitiveMediaDetectionMaxImagesPerRequest"},
	{name: "email", column: "email"},
	{name: "smtpSecure", column: "smtpSecure"},
	{name: "smtpHost", column: "smtpHost"},
	{name: "smtpPort", column: "smtpPort"},
	{name: "smtpUser", column: "smtpUser"},
	{name: "smtpPass", column: "smtpPass"},
	{name: "emailProvider", column: "emailProvider"},
	{name: "resendApiKey", column: "resendApiKey"},
	{name: "sendgridApiKey", column: "sendgridApiKey"},
	{name: "mailgunApiKey", column: "mailgunApiKey"},
	{name: "mailgunDomain", column: "mailgunDomain"},
	{name: "mailgunRegion", column: "mailgunRegion"},
	{name: "sesAccessKeyId", column: "sesAccessKeyId"},
	{name: "sesSecretAccessKey", column: "sesSecretAccessKey"},
	{name: "sesRegion", column: "sesRegion"},
	{name: "swPrivateKey", column: "swPrivateKey"},
	{name: "driveFolder", column: "driveFolder"},
	{name: "driveBaseUrl", column: "driveBaseUrl"},
	{name: "driveAllowNonDurableWrites", column: "driveAllowNonDurableWrites"},
	{name: "drivePreviousFolders", column: "drivePreviousFolders"},
	{name: "drivePreviousS3", column: "drivePreviousS3"},
	{name: "driveStorageBackend", column: "driveStorageBackend"},
	{name: "driveStorageConfig", column: "driveStorageConfig"},
	{name: "useObjectStorage", column: "useObjectStorage"},
	{name: "objectStorageBaseUrl", column: "objectStorageBaseUrl"},
	{name: "objectStorageBucket", column: "objectStorageBucket"},
	{name: "objectStoragePrefix", column: "objectStoragePrefix"},
	{name: "objectStorageEndpoint", column: "objectStorageEndpoint"},
	{name: "objectStorageRegion", column: "objectStorageRegion"},
	{name: "objectStoragePort", column: "objectStoragePort"},
	{name: "objectStorageAccessKey", column: "objectStorageAccessKey"},
	{name: "objectStorageSecretKey", column: "objectStorageSecretKey"},
	{name: "objectStorageUseSSL", column: "objectStorageUseSSL"},
	{name: "objectStorageUseProxy", column: "objectStorageUseProxy"},
	{name: "objectStorageSetPublicRead", column: "objectStorageSetPublicRead"},
	{name: "objectStorageS3ForcePathStyle", column: "objectStorageS3ForcePathStyle"},
	{name: "deeplAuthKey", column: "deeplAuthKey"},
	{name: "deeplIsPro", column: "deeplIsPro"},
	{name: "enableIpLogging", column: "enableIpLogging"},
	{name: "enableActiveEmailValidation", column: "enableActiveEmailValidation"},
	{name: "enableVerifymailApi", column: "enableVerifymailApi"},
	{name: "verifymailAuthKey", column: "verifymailAuthKey"},
	{name: "enableTruemailApi", column: "enableTruemailApi"},
	{name: "truemailInstance", column: "truemailInstance"},
	{name: "truemailAuthKey", column: "truemailAuthKey"},
	{name: "enableChartsForRemoteUser", column: "enableChartsForRemoteUser"},
	{name: "enableChartsForFederatedInstances", column: "enableChartsForFederatedInstances"},
	{name: "enableStatsForFederatedInstances", column: "enableStatsForFederatedInstances"},
	{name: "enableServerMachineStats", column: "enableServerMachineStats"},
	{name: "enableIdenticonGeneration", column: "enableIdenticonGeneration"},
	{name: "bannedEmailDomains", column: "bannedEmailDomains"},
	{name: "manifestJsonOverride", column: "manifestJsonOverride"},
	{name: "enableFanoutTimeline", column: "enableFanoutTimeline"},
	{name: "enableFanoutTimelineDbFallback", column: "enableFanoutTimelineDbFallback"},
	{name: "perLocalUserUserTimelineCacheMax", column: "perLocalUserUserTimelineCacheMax"},
	{name: "perRemoteUserUserTimelineCacheMax", column: "perRemoteUserUserTimelineCacheMax"},
	{name: "perUserHomeTimelineCacheMax", column: "perUserHomeTimelineCacheMax"},
	{name: "perUserListTimelineCacheMax", column: "perUserListTimelineCacheMax"},
	{name: "enableReactionsBuffering", column: "enableReactionsBuffering"},
	{name: "notesPerOneAd", column: "notesPerOneAd"},
	{name: "summalyProxy", column: "urlPreviewSummaryProxyUrl"},
	{name: "urlPreviewEnabled", column: "urlPreviewEnabled"},
	{name: "urlPreviewAllowRedirect", column: "urlPreviewAllowRedirect"},
	{name: "urlPreviewTimeout", column: "urlPreviewTimeout"},
	{name: "urlPreviewMaximumContentLength", column: "urlPreviewMaximumContentLength"},
	{name: "urlPreviewRequireContentLength", column: "urlPreviewRequireContentLength"},
	{name: "urlPreviewUserAgent", column: "urlPreviewUserAgent"},
	{name: "urlPreviewSummaryProxyUrl", column: "urlPreviewSummaryProxyUrl"},
	{name: "urlPreviewSensitiveList", column: "urlPreviewSensitiveList"},
	{name: "federation", column: "federation"},
	{name: "federationHosts", column: "federationHosts"},
	{name: "deliverSuspendedSoftware", column: "deliverSuspendedSoftware"},
	{name: "singleUserMode", column: "singleUserMode"},
	{name: "ugcVisibilityForVisitor", column: "ugcVisibilityForVisitor"},
	{name: "proxyRemoteFiles", column: "proxyRemoteFiles"},
	{name: "signToActivityPubGet", column: "signToActivityPubGet"},
	{name: "allowExternalApRedirect", column: "allowExternalApRedirect"},
	{name: "enableRemoteNotesCleaning", column: "enableRemoteNotesCleaning"},
	{name: "remoteNotesCleaningExpiryDaysForEachNotes", column: "remoteNotesCleaningExpiryDaysForEachNotes"},
	{name: "remoteNotesCleaningMaxProcessingDurationInMinutes", column: "remoteNotesCleaningMaxProcessingDurationInMinutes"},
	{name: "showRoleBadgesOfRemoteUsers", column: "showRoleBadgesOfRemoteUsers"},
	{name: "defaultFollowApprovalLocalSeconds", column: "defaultFollowApprovalLocalSeconds"},
}

// LoadAdmin reads the settings of the instance for the administration.
//
// The rules are the ones of the upstream admin/meta endpoint: the answer
// holds every column of the row of the settings.
func LoadAdmin(ctx context.Context, queries *sqlc.Queries) (AdminSettings, error) {
	raw, err := queries.MetaAdmin(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminSettings{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("meta: read the settings: %w", err)
	}

	out := AdminSettings{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("meta: read the settings: %w", err)
	}

	return out, nil
}

// PackAdmin renders the settings of the instance for the administration.
//
// The rules are the ones of the upstream admin/meta endpoint.
func PackAdmin(settings AdminSettings) map[string]any {
	out := map[string]any{}

	for _, field := range adminMetaFields {
		out[field.name] = settings[field.column]
	}

	return out
}

// adminColumnNames maps the names of the parameters of the upstream endpoint
// to the names of the columns of the meta table.
//
// The name of a column of the meta table is the name of the parameter of the
// upstream endpoint, with a few exceptions.
var adminColumnNames = map[string]string{
	"tosUrl":                       "termsOfServiceUrl",
	"summalyProxy":                 "urlPreviewSummaryProxyUrl",
	"mcaptchaSiteKey":              "mcaptchaSitekey",
	"googleAnalyticsMeasurementId": "googleAnalyticsMeasurementId",
}

// AdminColumnName returns the name of the column of the meta table that holds
// the value of the parameter with the given name.
//
// The name of a column of the meta table is the name of the parameter of the
// upstream endpoint, with a few exceptions.
func AdminColumnName(name string) string {
	if column, ok := adminColumnNames[name]; ok {
		return column
	}
	return name
}

// UpdateAdmin writes the settings of the instance.
//
// The rules are the ones of the upstream admin/update-meta endpoint: only the
// properties that the caller names change.
//
// The sets hold the names of the columns of the meta table and the values of
// them. A value that is nothing writes the column as nothing, the way the
// upstream backend writes a setting that the caller takes away.
func UpdateAdmin(ctx context.Context, queries *sqlc.Queries, sets map[string]any) error {
	enableNoteLotteryRaw, updateNoteLottery := sets["enableNoteLottery"]
	if len(sets) == 0 && !updateNoteLottery {
		return nil
	}

	params := sqlc.MetaAdminUpdateParams{}
	if updateNoteLottery {
		enabled, ok := enableNoteLotteryRaw.(bool)
		if !ok {
			return fmt.Errorf("meta: enableNoteLottery must be boolean")
		}
		params.GivenEnableNoteLottery = true
		params.EnableNoteLottery = &enabled
	}

	for column, value := range sets {
		if column == "enableNoteLottery" {
			continue
		}
		setter, ok := adminSetters[column]
		if !ok {
			continue
		}
		setter(&params, value)
	}

	if err := queries.MetaAdminUpdate(ctx, params); err != nil {
		return fmt.Errorf("meta: write the settings: %w", err)
	}

	// The process that wrote the settings sees its own write at once: the
	// next read of the settings reads the row again.
	Forget()

	return nil
}
