-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The settings of the instance.
--
-- The upstream implementation keeps the settings in a single row of the
-- meta table and creates that row the first time it is read. The row is
-- read in the shape the backend reads it, and the administration reads
-- every column of the row as a document.
--
-- The name of a parameter of a query is the name of a column to the
-- parser of the compiler, so the name of the account of the proxy is read
-- from the row of the settings of the instance and not from a query of
-- its own.

-- name: MetaLoad :one
SELECT "rootUserId", "shortName", "maintainerName", "maintainerEmail", "preservedUsernames", "prohibitedWordsForNameOfUser", "emailRequiredForSignup", "approvalRequiredForRegistration", "disableRegistration", "showRoleBadgesOfRemoteUsers", "prohibitedWords", "sensitiveWords", "hiddenTags", "ugcVisibilityForVisitor", "serverRules", "clientOptions", "termsOfServiceUrl", "repositoryUrl", "feedbackUrl", "impressumUrl", "privacyPolicyUrl", "inquiryUrl", "enableHcaptcha", "hcaptchaSiteKey", "hcaptchaSecretKey", "enableMcaptcha", "mcaptchaSitekey", "mcaptchaSecretKey", "mcaptchaInstanceUrl", "enableRecaptcha", "recaptchaSiteKey", "recaptchaSecretKey", "enableTurnstile", "turnstileSiteKey", "turnstileSecretKey", "enableCap", "capSitekey", "capSecretKey", "capInstanceUrl", "capDifficulty", "enableCaptchaGate", "captchaGateTtlSeconds", "googleAnalyticsMeasurementId", "swPublicKey", "swPrivateKey", "themeColor", "microsoftClarityProjectId", "cloudflareAnalyticsToken", "githubClientId", "githubClientSecret", "googleClientId", "googleClientSecret", "twoFactorPolicy", "defaultLightTheme", "defaultDarkTheme", "bannerUrl", "infoImageUrl", "serverErrorImageUrl", "notFoundImageUrl", "iconUrl", "app192IconUrl", "app512IconUrl", "manifestJsonOverride", "backgroundImageUrl", "logoImageUrl", "notesPerOneAd", "maxNoteTextLength", "enableEmail", "smtpSecure", "smtpHost", "smtpPort", "smtpUser", "smtpPass", "emailProvider", "resendApiKey", "sendgridApiKey", "mailgunApiKey", "mailgunDomain", "mailgunRegion", "sesAccessKeyId", "sesSecretAccessKey", "sesRegion", "enableServiceWorker", "enableServerMachineStats", "enableIdenticonGeneration", "deeplAuthKey", "deeplIsPro", "urlPreviewEnabled", "urlPreviewAllowRedirect", "urlPreviewTimeout", "urlPreviewMaximumContentLength", "urlPreviewRequireContentLength", "urlPreviewUserAgent", "urlPreviewSummaryProxyUrl", "urlPreviewSensitiveList", "useObjectStorage", "objectStorageBucket", "objectStoragePrefix", "objectStorageBaseUrl", "objectStorageEndpoint", "objectStorageRegion", "objectStorageAccessKey", "objectStorageSecretKey", "objectStoragePort", "objectStorageUseSSL", "objectStorageUseProxy", "objectStorageSetPublicRead", "objectStorageS3ForcePathStyle", "driveFolder", "driveBaseUrl", "driveAllowNonDurableWrites", "drivePreviousFolders", "drivePreviousS3", "driveStorageBackend", "driveStorageConfig", "drivePreviousStorage", "cacheRemoteFiles", "cacheRemoteSensitiveFiles", "proxyRemoteFiles", "signToActivityPubGet", "pinnedUsers", "bannedEmailDomains", "enableActiveEmailValidation", "enableVerifymailApi", "verifymailAuthKey", "enableTruemailApi", "truemailInstance", "truemailAuthKey", "enableIpLogging", "ipLoggingHeader", "sensitiveMediaDetection", "sensitiveMediaDetectionSensitivity", "setSensitiveFlagAutomatically", "enableSensitiveMediaDetectionForVideos", "sensitiveMediaDetectionApiUrl", "sensitiveMediaDetectionApiKey", "sensitiveMediaDetectionTimeout", "sensitiveMediaDetectionMaxImagesPerRequest", "federationHosts", "silencedHosts", "bubbleInstances", "blockedHosts", "mediaSilencedHosts", "enableChartsForRemoteUser", "enableChartsForFederatedInstances", "enableStatsForFederatedInstances", "enableReactionsBuffering", "defaultFollowApprovalLocalSeconds", "name", "description", "policies", "langs", "email", "federation"
FROM meta
ORDER BY id DESC
LIMIT 1;

-- name: MetaCreate :one
INSERT INTO meta (id, "repositoryUrl", "feedbackUrl") VALUES ('x', 'https://github.com/PaloMiku/Miuno', 'https://github.com/PaloMiku/Miuno/issues/new')
ON CONFLICT (id) DO UPDATE SET id = 'x'
RETURNING "rootUserId", "shortName", "maintainerName", "maintainerEmail", "preservedUsernames", "prohibitedWordsForNameOfUser", "emailRequiredForSignup", "approvalRequiredForRegistration", "disableRegistration", "showRoleBadgesOfRemoteUsers", "prohibitedWords", "sensitiveWords", "hiddenTags", "ugcVisibilityForVisitor", "serverRules", "clientOptions", "termsOfServiceUrl", "repositoryUrl", "feedbackUrl", "impressumUrl", "privacyPolicyUrl", "inquiryUrl", "enableHcaptcha", "hcaptchaSiteKey", "hcaptchaSecretKey", "enableMcaptcha", "mcaptchaSitekey", "mcaptchaSecretKey", "mcaptchaInstanceUrl", "enableRecaptcha", "recaptchaSiteKey", "recaptchaSecretKey", "enableTurnstile", "turnstileSiteKey", "turnstileSecretKey", "enableCap", "capSitekey", "capSecretKey", "capInstanceUrl", "capDifficulty", "enableCaptchaGate", "captchaGateTtlSeconds", "googleAnalyticsMeasurementId", "swPublicKey", "swPrivateKey", "themeColor", "microsoftClarityProjectId", "cloudflareAnalyticsToken", "githubClientId", "githubClientSecret", "googleClientId", "googleClientSecret", "twoFactorPolicy", "defaultLightTheme", "defaultDarkTheme", "bannerUrl", "infoImageUrl", "serverErrorImageUrl", "notFoundImageUrl", "iconUrl", "app192IconUrl", "app512IconUrl", "manifestJsonOverride", "backgroundImageUrl", "logoImageUrl", "notesPerOneAd", "maxNoteTextLength", "enableEmail", "smtpSecure", "smtpHost", "smtpPort", "smtpUser", "smtpPass", "emailProvider", "resendApiKey", "sendgridApiKey", "mailgunApiKey", "mailgunDomain", "mailgunRegion", "sesAccessKeyId", "sesSecretAccessKey", "sesRegion", "enableServiceWorker", "enableServerMachineStats", "enableIdenticonGeneration", "deeplAuthKey", "deeplIsPro", "urlPreviewEnabled", "urlPreviewAllowRedirect", "urlPreviewTimeout", "urlPreviewMaximumContentLength", "urlPreviewRequireContentLength", "urlPreviewUserAgent", "urlPreviewSummaryProxyUrl", "urlPreviewSensitiveList", "useObjectStorage", "objectStorageBucket", "objectStoragePrefix", "objectStorageBaseUrl", "objectStorageEndpoint", "objectStorageRegion", "objectStorageAccessKey", "objectStorageSecretKey", "objectStoragePort", "objectStorageUseSSL", "objectStorageUseProxy", "objectStorageSetPublicRead", "objectStorageS3ForcePathStyle", "driveFolder", "driveBaseUrl", "driveAllowNonDurableWrites", "drivePreviousFolders", "drivePreviousS3", "driveStorageBackend", "driveStorageConfig", "drivePreviousStorage", "cacheRemoteFiles", "cacheRemoteSensitiveFiles", "proxyRemoteFiles", "signToActivityPubGet", "pinnedUsers", "bannedEmailDomains", "enableActiveEmailValidation", "enableVerifymailApi", "verifymailAuthKey", "enableTruemailApi", "truemailInstance", "truemailAuthKey", "enableIpLogging", "ipLoggingHeader", "sensitiveMediaDetection", "sensitiveMediaDetectionSensitivity", "setSensitiveFlagAutomatically", "enableSensitiveMediaDetectionForVideos", "sensitiveMediaDetectionApiUrl", "sensitiveMediaDetectionApiKey", "sensitiveMediaDetectionTimeout", "sensitiveMediaDetectionMaxImagesPerRequest", "federationHosts", "silencedHosts", "bubbleInstances", "blockedHosts", "mediaSilencedHosts", "enableChartsForRemoteUser", "enableChartsForFederatedInstances", "enableStatsForFederatedInstances", "enableReactionsBuffering", "defaultFollowApprovalLocalSeconds", "name", "description", "policies", "langs", "email", "federation";

-- name: MetaAdminUpdate :exec
--
-- The settings of the instance are held in a single row of the meta table, and
-- the administration changes the properties the caller names. Every column a
-- change may write is named here, and the flag of the column tells that the
-- caller named it: a column that is named is written as the caller named it,
-- and a column that is not named stays as the row holds it.
UPDATE meta SET
  "allowExternalApRedirect" = CASE WHEN sqlc.arg('given_Allowexternalapredirect')::boolean THEN sqlc.narg('Allowexternalapredirect')::boolean ELSE "allowExternalApRedirect" END,
  "app192IconUrl" = CASE WHEN sqlc.arg('given_App192iconurl')::boolean THEN sqlc.narg('App192iconurl')::text ELSE "app192IconUrl" END,
  "app512IconUrl" = CASE WHEN sqlc.arg('given_App512iconurl')::boolean THEN sqlc.narg('App512iconurl')::text ELSE "app512IconUrl" END,
  "approvalRequiredForRegistration" = CASE WHEN sqlc.arg('given_Approvalrequiredforregistration')::boolean THEN sqlc.narg('Approvalrequiredforregistration')::boolean ELSE "approvalRequiredForRegistration" END,
  "backgroundImageUrl" = CASE WHEN sqlc.arg('given_Backgroundimageurl')::boolean THEN sqlc.narg('Backgroundimageurl')::text ELSE "backgroundImageUrl" END,
  "bannedEmailDomains" = CASE WHEN sqlc.arg('given_Bannedemaildomains')::boolean THEN sqlc.narg('Bannedemaildomains')::text[] ELSE "bannedEmailDomains" END,
  "bannerUrl" = CASE WHEN sqlc.arg('given_Bannerurl')::boolean THEN sqlc.narg('Bannerurl')::text ELSE "bannerUrl" END,
  "blockedHosts" = CASE WHEN sqlc.arg('given_Blockedhosts')::boolean THEN sqlc.narg('Blockedhosts')::text[] ELSE "blockedHosts" END,
  "bubbleInstances" = CASE WHEN sqlc.arg('given_Bubbleinstances')::boolean THEN sqlc.narg('Bubbleinstances')::text[] ELSE "bubbleInstances" END,
  "cacheRemoteFiles" = CASE WHEN sqlc.arg('given_Cacheremotefiles')::boolean THEN sqlc.narg('Cacheremotefiles')::boolean ELSE "cacheRemoteFiles" END,
  "cacheRemoteSensitiveFiles" = CASE WHEN sqlc.arg('given_Cacheremotesensitivefiles')::boolean THEN sqlc.narg('Cacheremotesensitivefiles')::boolean ELSE "cacheRemoteSensitiveFiles" END,
  "capDifficulty" = CASE WHEN sqlc.arg('given_Capdifficulty')::boolean THEN sqlc.narg('Capdifficulty')::integer ELSE "capDifficulty" END,
  "capInstanceUrl" = CASE WHEN sqlc.arg('given_Capinstanceurl')::boolean THEN sqlc.narg('Capinstanceurl')::text ELSE "capInstanceUrl" END,
  "capSecretKey" = CASE WHEN sqlc.arg('given_Capsecretkey')::boolean THEN sqlc.narg('Capsecretkey')::text ELSE "capSecretKey" END,
  "capSitekey" = CASE WHEN sqlc.arg('given_Capsitekey')::boolean THEN sqlc.narg('Capsitekey')::text ELSE "capSitekey" END,
  "captchaGateTtlSeconds" = CASE WHEN sqlc.arg('given_Captchagatettlseconds')::boolean THEN sqlc.narg('Captchagatettlseconds')::integer ELSE "captchaGateTtlSeconds" END,
  "clientOptions" = CASE WHEN sqlc.arg('given_Clientoptions')::boolean THEN sqlc.narg('Clientoptions')::jsonb ELSE "clientOptions" END,
  "cloudflareAnalyticsToken" = CASE WHEN sqlc.arg('given_Cloudflareanalyticstoken')::boolean THEN sqlc.narg('Cloudflareanalyticstoken')::text ELSE "cloudflareAnalyticsToken" END,
  "deeplAuthKey" = CASE WHEN sqlc.arg('given_Deeplauthkey')::boolean THEN sqlc.narg('Deeplauthkey')::text ELSE "deeplAuthKey" END,
  "deeplIsPro" = CASE WHEN sqlc.arg('given_Deeplispro')::boolean THEN sqlc.narg('Deeplispro')::boolean ELSE "deeplIsPro" END,
  "defaultDarkTheme" = CASE WHEN sqlc.arg('given_Defaultdarktheme')::boolean THEN sqlc.narg('Defaultdarktheme')::text ELSE "defaultDarkTheme" END,
  "defaultFollowApprovalLocalSeconds" = CASE WHEN sqlc.arg('given_Defaultfollowapprovallocalseconds')::boolean THEN sqlc.narg('Defaultfollowapprovallocalseconds')::integer ELSE "defaultFollowApprovalLocalSeconds" END,
  "defaultLightTheme" = CASE WHEN sqlc.arg('given_Defaultlighttheme')::boolean THEN sqlc.narg('Defaultlighttheme')::text ELSE "defaultLightTheme" END,
  "deliverSuspendedSoftware" = CASE WHEN sqlc.arg('given_Deliversuspendedsoftware')::boolean THEN sqlc.narg('Deliversuspendedsoftware')::jsonb ELSE "deliverSuspendedSoftware" END,
  "description" = CASE WHEN sqlc.arg('given_Description')::boolean THEN sqlc.narg('Description')::text ELSE "description" END,
  "disableRegistration" = CASE WHEN sqlc.arg('given_Disableregistration')::boolean THEN sqlc.narg('Disableregistration')::boolean ELSE "disableRegistration" END,
  "driveAllowNonDurableWrites" = CASE WHEN sqlc.arg('given_Driveallownondurablewrites')::boolean THEN sqlc.narg('Driveallownondurablewrites')::boolean ELSE "driveAllowNonDurableWrites" END,
  "driveBaseUrl" = CASE WHEN sqlc.arg('given_Drivebaseurl')::boolean THEN sqlc.narg('Drivebaseurl')::text ELSE "driveBaseUrl" END,
  "driveFolder" = CASE WHEN sqlc.arg('given_Drivefolder')::boolean THEN sqlc.narg('Drivefolder')::text ELSE "driveFolder" END,
  "drivePreviousFolders" = CASE WHEN sqlc.arg('given_Drivepreviousfolders')::boolean THEN sqlc.narg('Drivepreviousfolders')::text[] ELSE "drivePreviousFolders" END,
  "drivePreviousS3" = CASE WHEN sqlc.arg('given_Drivepreviouss3')::boolean THEN sqlc.narg('Drivepreviouss3')::jsonb ELSE "drivePreviousS3" END,
  "drivePreviousStorage" = CASE WHEN sqlc.arg('given_Drivepreviousstorage')::boolean THEN sqlc.narg('Drivepreviousstorage')::jsonb ELSE "drivePreviousStorage" END,
  "driveStorageBackend" = CASE WHEN sqlc.arg('given_Drivestoragebackend')::boolean THEN sqlc.narg('Drivestoragebackend')::text ELSE "driveStorageBackend" END,
  "driveStorageConfig" = CASE WHEN sqlc.arg('given_Drivestorageconfig')::boolean THEN sqlc.narg('Drivestorageconfig')::jsonb ELSE "driveStorageConfig" END,
  "email" = CASE WHEN sqlc.arg('given_Email')::boolean THEN sqlc.narg('Email')::text ELSE "email" END,
  "emailProvider" = CASE WHEN sqlc.arg('given_Emailprovider')::boolean THEN sqlc.narg('Emailprovider')::text ELSE "emailProvider" END,
  "emailRequiredForSignup" = CASE WHEN sqlc.arg('given_Emailrequiredforsignup')::boolean THEN sqlc.narg('Emailrequiredforsignup')::boolean ELSE "emailRequiredForSignup" END,
  "enableActiveEmailValidation" = CASE WHEN sqlc.arg('given_Enableactiveemailvalidation')::boolean THEN sqlc.narg('Enableactiveemailvalidation')::boolean ELSE "enableActiveEmailValidation" END,
  "enableCap" = CASE WHEN sqlc.arg('given_Enablecap')::boolean THEN sqlc.narg('Enablecap')::boolean ELSE "enableCap" END,
  "enableCaptchaGate" = CASE WHEN sqlc.arg('given_Enablecaptchagate')::boolean THEN sqlc.narg('Enablecaptchagate')::boolean ELSE "enableCaptchaGate" END,
  "enableChartsForFederatedInstances" = CASE WHEN sqlc.arg('given_Enablechartsforfederatedinstances')::boolean THEN sqlc.narg('Enablechartsforfederatedinstances')::boolean ELSE "enableChartsForFederatedInstances" END,
  "enableChartsForRemoteUser" = CASE WHEN sqlc.arg('given_Enablechartsforremoteuser')::boolean THEN sqlc.narg('Enablechartsforremoteuser')::boolean ELSE "enableChartsForRemoteUser" END,
  "enableEmail" = CASE WHEN sqlc.arg('given_Enableemail')::boolean THEN sqlc.narg('Enableemail')::boolean ELSE "enableEmail" END,
  "enableFanoutTimeline" = CASE WHEN sqlc.arg('given_Enablefanouttimeline')::boolean THEN sqlc.narg('Enablefanouttimeline')::boolean ELSE "enableFanoutTimeline" END,
  "enableFanoutTimelineDbFallback" = CASE WHEN sqlc.arg('given_Enablefanouttimelinedbfallback')::boolean THEN sqlc.narg('Enablefanouttimelinedbfallback')::boolean ELSE "enableFanoutTimelineDbFallback" END,
  "enableHcaptcha" = CASE WHEN sqlc.arg('given_Enablehcaptcha')::boolean THEN sqlc.narg('Enablehcaptcha')::boolean ELSE "enableHcaptcha" END,
  "enableIdenticonGeneration" = CASE WHEN sqlc.arg('given_Enableidenticongeneration')::boolean THEN sqlc.narg('Enableidenticongeneration')::boolean ELSE "enableIdenticonGeneration" END,
  "enableIpLogging" = CASE WHEN sqlc.arg('given_Enableiplogging')::boolean THEN sqlc.narg('Enableiplogging')::boolean ELSE "enableIpLogging" END,
  "enableMcaptcha" = CASE WHEN sqlc.arg('given_Enablemcaptcha')::boolean THEN sqlc.narg('Enablemcaptcha')::boolean ELSE "enableMcaptcha" END,
  "enableReactionsBuffering" = CASE WHEN sqlc.arg('given_Enablereactionsbuffering')::boolean THEN sqlc.narg('Enablereactionsbuffering')::boolean ELSE "enableReactionsBuffering" END,
  "enableRecaptcha" = CASE WHEN sqlc.arg('given_Enablerecaptcha')::boolean THEN sqlc.narg('Enablerecaptcha')::boolean ELSE "enableRecaptcha" END,
  "enableRemoteNotesCleaning" = CASE WHEN sqlc.arg('given_Enableremotenotescleaning')::boolean THEN sqlc.narg('Enableremotenotescleaning')::boolean ELSE "enableRemoteNotesCleaning" END,
  "enableSensitiveMediaDetectionForVideos" = CASE WHEN sqlc.arg('given_Enablesensitivemediadetectionforvideos')::boolean THEN sqlc.narg('Enablesensitivemediadetectionforvideos')::boolean ELSE "enableSensitiveMediaDetectionForVideos" END,
  "enableServerMachineStats" = CASE WHEN sqlc.arg('given_Enableservermachinestats')::boolean THEN sqlc.narg('Enableservermachinestats')::boolean ELSE "enableServerMachineStats" END,
  "enableServiceWorker" = CASE WHEN sqlc.arg('given_Enableserviceworker')::boolean THEN sqlc.narg('Enableserviceworker')::boolean ELSE "enableServiceWorker" END,
  "enableStatsForFederatedInstances" = CASE WHEN sqlc.arg('given_Enablestatsforfederatedinstances')::boolean THEN sqlc.narg('Enablestatsforfederatedinstances')::boolean ELSE "enableStatsForFederatedInstances" END,
  "enableTruemailApi" = CASE WHEN sqlc.arg('given_Enabletruemailapi')::boolean THEN sqlc.narg('Enabletruemailapi')::boolean ELSE "enableTruemailApi" END,
  "enableTurnstile" = CASE WHEN sqlc.arg('given_Enableturnstile')::boolean THEN sqlc.narg('Enableturnstile')::boolean ELSE "enableTurnstile" END,
  "enableVerifymailApi" = CASE WHEN sqlc.arg('given_Enableverifymailapi')::boolean THEN sqlc.narg('Enableverifymailapi')::boolean ELSE "enableVerifymailApi" END,
  "federation" = CASE WHEN sqlc.arg('given_Federation')::boolean THEN sqlc.narg('Federation')::text ELSE "federation" END,
  "federationHosts" = CASE WHEN sqlc.arg('given_Federationhosts')::boolean THEN sqlc.narg('Federationhosts')::text[] ELSE "federationHosts" END,
  "feedbackUrl" = CASE WHEN sqlc.arg('given_Feedbackurl')::boolean THEN sqlc.narg('Feedbackurl')::text ELSE "feedbackUrl" END,
  "githubClientId" = CASE WHEN sqlc.arg('given_Githubclientid')::boolean THEN sqlc.narg('Githubclientid')::text ELSE "githubClientId" END,
  "githubClientSecret" = CASE WHEN sqlc.arg('given_Githubclientsecret')::boolean THEN sqlc.narg('Githubclientsecret')::text ELSE "githubClientSecret" END,
  "googleAnalyticsMeasurementId" = CASE WHEN sqlc.arg('given_Googleanalyticsmeasurementid')::boolean THEN sqlc.narg('Googleanalyticsmeasurementid')::text ELSE "googleAnalyticsMeasurementId" END,
  "googleClientId" = CASE WHEN sqlc.arg('given_Googleclientid')::boolean THEN sqlc.narg('Googleclientid')::text ELSE "googleClientId" END,
  "googleClientSecret" = CASE WHEN sqlc.arg('given_Googleclientsecret')::boolean THEN sqlc.narg('Googleclientsecret')::text ELSE "googleClientSecret" END,
  "hcaptchaSecretKey" = CASE WHEN sqlc.arg('given_Hcaptchasecretkey')::boolean THEN sqlc.narg('Hcaptchasecretkey')::text ELSE "hcaptchaSecretKey" END,
  "hcaptchaSiteKey" = CASE WHEN sqlc.arg('given_Hcaptchasitekey')::boolean THEN sqlc.narg('Hcaptchasitekey')::text ELSE "hcaptchaSiteKey" END,
  "hiddenTags" = CASE WHEN sqlc.arg('given_Hiddentags')::boolean THEN sqlc.narg('Hiddentags')::text[] ELSE "hiddenTags" END,
  "iconUrl" = CASE WHEN sqlc.arg('given_Iconurl')::boolean THEN sqlc.narg('Iconurl')::text ELSE "iconUrl" END,
  "impressumUrl" = CASE WHEN sqlc.arg('given_Impressumurl')::boolean THEN sqlc.narg('Impressumurl')::text ELSE "impressumUrl" END,
  "infoImageUrl" = CASE WHEN sqlc.arg('given_Infoimageurl')::boolean THEN sqlc.narg('Infoimageurl')::text ELSE "infoImageUrl" END,
  "inquiryUrl" = CASE WHEN sqlc.arg('given_Inquiryurl')::boolean THEN sqlc.narg('Inquiryurl')::text ELSE "inquiryUrl" END,
  "ipLoggingHeader" = CASE WHEN sqlc.arg('given_Iploggingheader')::boolean THEN sqlc.narg('Iploggingheader')::text ELSE "ipLoggingHeader" END,
  "langs" = CASE WHEN sqlc.arg('given_Langs')::boolean THEN sqlc.narg('Langs')::text[] ELSE "langs" END,
  "logoImageUrl" = CASE WHEN sqlc.arg('given_Logoimageurl')::boolean THEN sqlc.narg('Logoimageurl')::text ELSE "logoImageUrl" END,
  "mailgunApiKey" = CASE WHEN sqlc.arg('given_Mailgunapikey')::boolean THEN sqlc.narg('Mailgunapikey')::text ELSE "mailgunApiKey" END,
  "mailgunDomain" = CASE WHEN sqlc.arg('given_Mailgundomain')::boolean THEN sqlc.narg('Mailgundomain')::text ELSE "mailgunDomain" END,
  "mailgunRegion" = CASE WHEN sqlc.arg('given_Mailgunregion')::boolean THEN sqlc.narg('Mailgunregion')::text ELSE "mailgunRegion" END,
  "maintainerEmail" = CASE WHEN sqlc.arg('given_Maintaineremail')::boolean THEN sqlc.narg('Maintaineremail')::text ELSE "maintainerEmail" END,
  "maintainerName" = CASE WHEN sqlc.arg('given_Maintainername')::boolean THEN sqlc.narg('Maintainername')::text ELSE "maintainerName" END,
  "manifestJsonOverride" = CASE WHEN sqlc.arg('given_Manifestjsonoverride')::boolean THEN sqlc.narg('Manifestjsonoverride')::text ELSE "manifestJsonOverride" END,
  "maxNoteTextLength" = CASE WHEN sqlc.arg('given_Maxnotetextlength')::boolean THEN sqlc.narg('Maxnotetextlength')::integer ELSE "maxNoteTextLength" END,
  "mcaptchaInstanceUrl" = CASE WHEN sqlc.arg('given_Mcaptchainstanceurl')::boolean THEN sqlc.narg('Mcaptchainstanceurl')::text ELSE "mcaptchaInstanceUrl" END,
  "mcaptchaSecretKey" = CASE WHEN sqlc.arg('given_Mcaptchasecretkey')::boolean THEN sqlc.narg('Mcaptchasecretkey')::text ELSE "mcaptchaSecretKey" END,
  "mcaptchaSitekey" = CASE WHEN sqlc.arg('given_Mcaptchasitekey')::boolean THEN sqlc.narg('Mcaptchasitekey')::text ELSE "mcaptchaSitekey" END,
  "mediaSilencedHosts" = CASE WHEN sqlc.arg('given_Mediasilencedhosts')::boolean THEN sqlc.narg('Mediasilencedhosts')::text[] ELSE "mediaSilencedHosts" END,
  "microsoftClarityProjectId" = CASE WHEN sqlc.arg('given_Microsoftclarityprojectid')::boolean THEN sqlc.narg('Microsoftclarityprojectid')::text ELSE "microsoftClarityProjectId" END,
  "name" = CASE WHEN sqlc.arg('given_Name')::boolean THEN sqlc.narg('Name')::text ELSE "name" END,
  "notFoundImageUrl" = CASE WHEN sqlc.arg('given_Notfoundimageurl')::boolean THEN sqlc.narg('Notfoundimageurl')::text ELSE "notFoundImageUrl" END,
  "notesPerOneAd" = CASE WHEN sqlc.arg('given_Notesperonead')::boolean THEN sqlc.narg('Notesperonead')::integer ELSE "notesPerOneAd" END,
  "objectStorageAccessKey" = CASE WHEN sqlc.arg('given_Objectstorageaccesskey')::boolean THEN sqlc.narg('Objectstorageaccesskey')::text ELSE "objectStorageAccessKey" END,
  "objectStorageBaseUrl" = CASE WHEN sqlc.arg('given_Objectstoragebaseurl')::boolean THEN sqlc.narg('Objectstoragebaseurl')::text ELSE "objectStorageBaseUrl" END,
  "objectStorageBucket" = CASE WHEN sqlc.arg('given_Objectstoragebucket')::boolean THEN sqlc.narg('Objectstoragebucket')::text ELSE "objectStorageBucket" END,
  "objectStorageEndpoint" = CASE WHEN sqlc.arg('given_Objectstorageendpoint')::boolean THEN sqlc.narg('Objectstorageendpoint')::text ELSE "objectStorageEndpoint" END,
  "objectStoragePort" = CASE WHEN sqlc.arg('given_Objectstorageport')::boolean THEN sqlc.narg('Objectstorageport')::integer ELSE "objectStoragePort" END,
  "objectStoragePrefix" = CASE WHEN sqlc.arg('given_Objectstorageprefix')::boolean THEN sqlc.narg('Objectstorageprefix')::text ELSE "objectStoragePrefix" END,
  "objectStorageRegion" = CASE WHEN sqlc.arg('given_Objectstorageregion')::boolean THEN sqlc.narg('Objectstorageregion')::text ELSE "objectStorageRegion" END,
  "objectStorageS3ForcePathStyle" = CASE WHEN sqlc.arg('given_Objectstorages3forcepathstyle')::boolean THEN sqlc.narg('Objectstorages3forcepathstyle')::boolean ELSE "objectStorageS3ForcePathStyle" END,
  "objectStorageSecretKey" = CASE WHEN sqlc.arg('given_Objectstoragesecretkey')::boolean THEN sqlc.narg('Objectstoragesecretkey')::text ELSE "objectStorageSecretKey" END,
  "objectStorageSetPublicRead" = CASE WHEN sqlc.arg('given_Objectstoragesetpublicread')::boolean THEN sqlc.narg('Objectstoragesetpublicread')::boolean ELSE "objectStorageSetPublicRead" END,
  "objectStorageUseProxy" = CASE WHEN sqlc.arg('given_Objectstorageuseproxy')::boolean THEN sqlc.narg('Objectstorageuseproxy')::boolean ELSE "objectStorageUseProxy" END,
  "objectStorageUseSSL" = CASE WHEN sqlc.arg('given_Objectstorageusessl')::boolean THEN sqlc.narg('Objectstorageusessl')::boolean ELSE "objectStorageUseSSL" END,
  "perLocalUserUserTimelineCacheMax" = CASE WHEN sqlc.arg('given_Perlocaluserusertimelinecachemax')::boolean THEN sqlc.narg('Perlocaluserusertimelinecachemax')::integer ELSE "perLocalUserUserTimelineCacheMax" END,
  "perRemoteUserUserTimelineCacheMax" = CASE WHEN sqlc.arg('given_Perremoteuserusertimelinecachemax')::boolean THEN sqlc.narg('Perremoteuserusertimelinecachemax')::integer ELSE "perRemoteUserUserTimelineCacheMax" END,
  "perUserHomeTimelineCacheMax" = CASE WHEN sqlc.arg('given_Peruserhometimelinecachemax')::boolean THEN sqlc.narg('Peruserhometimelinecachemax')::integer ELSE "perUserHomeTimelineCacheMax" END,
  "perUserListTimelineCacheMax" = CASE WHEN sqlc.arg('given_Peruserlisttimelinecachemax')::boolean THEN sqlc.narg('Peruserlisttimelinecachemax')::integer ELSE "perUserListTimelineCacheMax" END,
  "pinnedUsers" = CASE WHEN sqlc.arg('given_Pinnedusers')::boolean THEN sqlc.narg('Pinnedusers')::text[] ELSE "pinnedUsers" END,
  "policies" = CASE WHEN sqlc.arg('given_Policies')::boolean THEN sqlc.narg('Policies')::jsonb ELSE "policies" END,
  "preservedUsernames" = CASE WHEN sqlc.arg('given_Preservedusernames')::boolean THEN sqlc.narg('Preservedusernames')::text[] ELSE "preservedUsernames" END,
  "privacyPolicyUrl" = CASE WHEN sqlc.arg('given_Privacypolicyurl')::boolean THEN sqlc.narg('Privacypolicyurl')::text ELSE "privacyPolicyUrl" END,
  "prohibitedWords" = CASE WHEN sqlc.arg('given_Prohibitedwords')::boolean THEN sqlc.narg('Prohibitedwords')::text[] ELSE "prohibitedWords" END,
  "prohibitedWordsForNameOfUser" = CASE WHEN sqlc.arg('given_Prohibitedwordsfornameofuser')::boolean THEN sqlc.narg('Prohibitedwordsfornameofuser')::text[] ELSE "prohibitedWordsForNameOfUser" END,
  "proxyRemoteFiles" = CASE WHEN sqlc.arg('given_Proxyremotefiles')::boolean THEN sqlc.narg('Proxyremotefiles')::boolean ELSE "proxyRemoteFiles" END,
  "recaptchaSecretKey" = CASE WHEN sqlc.arg('given_Recaptchasecretkey')::boolean THEN sqlc.narg('Recaptchasecretkey')::text ELSE "recaptchaSecretKey" END,
  "recaptchaSiteKey" = CASE WHEN sqlc.arg('given_Recaptchasitekey')::boolean THEN sqlc.narg('Recaptchasitekey')::text ELSE "recaptchaSiteKey" END,
  "remoteNotesCleaningExpiryDaysForEachNotes" = CASE WHEN sqlc.arg('given_Remotenotescleaningexpirydaysforeachnotes')::boolean THEN sqlc.narg('Remotenotescleaningexpirydaysforeachnotes')::integer ELSE "remoteNotesCleaningExpiryDaysForEachNotes" END,
  "remoteNotesCleaningMaxProcessingDurationInMinutes" = CASE WHEN sqlc.arg('given_Remotenotescleaningmaxprocessingdurationinminutes')::boolean THEN sqlc.narg('Remotenotescleaningmaxprocessingdurationinminutes')::integer ELSE "remoteNotesCleaningMaxProcessingDurationInMinutes" END,
  "repositoryUrl" = CASE WHEN sqlc.arg('given_Repositoryurl')::boolean THEN sqlc.narg('Repositoryurl')::text ELSE "repositoryUrl" END,
  "resendApiKey" = CASE WHEN sqlc.arg('given_Resendapikey')::boolean THEN sqlc.narg('Resendapikey')::text ELSE "resendApiKey" END,
  "rootUserId" = CASE WHEN sqlc.arg('given_Rootuserid')::boolean THEN sqlc.narg('Rootuserid')::text ELSE "rootUserId" END,
  "sendgridApiKey" = CASE WHEN sqlc.arg('given_Sendgridapikey')::boolean THEN sqlc.narg('Sendgridapikey')::text ELSE "sendgridApiKey" END,
  "sensitiveMediaDetection" = CASE WHEN sqlc.arg('given_Sensitivemediadetection')::boolean THEN sqlc.narg('Sensitivemediadetection')::public.meta_sensitivemediadetection_enum ELSE "sensitiveMediaDetection" END,
  "sensitiveMediaDetectionApiKey" = CASE WHEN sqlc.arg('given_Sensitivemediadetectionapikey')::boolean THEN sqlc.narg('Sensitivemediadetectionapikey')::text ELSE "sensitiveMediaDetectionApiKey" END,
  "sensitiveMediaDetectionApiUrl" = CASE WHEN sqlc.arg('given_Sensitivemediadetectionapiurl')::boolean THEN sqlc.narg('Sensitivemediadetectionapiurl')::text ELSE "sensitiveMediaDetectionApiUrl" END,
  "sensitiveMediaDetectionMaxImagesPerRequest" = CASE WHEN sqlc.arg('given_Sensitivemediadetectionmaximagesperrequest')::boolean THEN sqlc.narg('Sensitivemediadetectionmaximagesperrequest')::integer ELSE "sensitiveMediaDetectionMaxImagesPerRequest" END,
  "sensitiveMediaDetectionSensitivity" = CASE WHEN sqlc.arg('given_Sensitivemediadetectionsensitivity')::boolean THEN sqlc.narg('Sensitivemediadetectionsensitivity')::public.meta_sensitivemediadetectionsensitivity_enum ELSE "sensitiveMediaDetectionSensitivity" END,
  "sensitiveMediaDetectionTimeout" = CASE WHEN sqlc.arg('given_Sensitivemediadetectiontimeout')::boolean THEN sqlc.narg('Sensitivemediadetectiontimeout')::integer ELSE "sensitiveMediaDetectionTimeout" END,
  "sensitiveWords" = CASE WHEN sqlc.arg('given_Sensitivewords')::boolean THEN sqlc.narg('Sensitivewords')::text[] ELSE "sensitiveWords" END,
  "serverErrorImageUrl" = CASE WHEN sqlc.arg('given_Servererrorimageurl')::boolean THEN sqlc.narg('Servererrorimageurl')::text ELSE "serverErrorImageUrl" END,
  "serverRules" = CASE WHEN sqlc.arg('given_Serverrules')::boolean THEN sqlc.narg('Serverrules')::text[] ELSE "serverRules" END,
  "sesAccessKeyId" = CASE WHEN sqlc.arg('given_Sesaccesskeyid')::boolean THEN sqlc.narg('Sesaccesskeyid')::text ELSE "sesAccessKeyId" END,
  "sesRegion" = CASE WHEN sqlc.arg('given_Sesregion')::boolean THEN sqlc.narg('Sesregion')::text ELSE "sesRegion" END,
  "sesSecretAccessKey" = CASE WHEN sqlc.arg('given_Sessecretaccesskey')::boolean THEN sqlc.narg('Sessecretaccesskey')::text ELSE "sesSecretAccessKey" END,
  "setSensitiveFlagAutomatically" = CASE WHEN sqlc.arg('given_Setsensitiveflagautomatically')::boolean THEN sqlc.narg('Setsensitiveflagautomatically')::boolean ELSE "setSensitiveFlagAutomatically" END,
  "shortName" = CASE WHEN sqlc.arg('given_Shortname')::boolean THEN sqlc.narg('Shortname')::text ELSE "shortName" END,
  "showRoleBadgesOfRemoteUsers" = CASE WHEN sqlc.arg('given_Showrolebadgesofremoteusers')::boolean THEN sqlc.narg('Showrolebadgesofremoteusers')::boolean ELSE "showRoleBadgesOfRemoteUsers" END,
  "signToActivityPubGet" = CASE WHEN sqlc.arg('given_Signtoactivitypubget')::boolean THEN sqlc.narg('Signtoactivitypubget')::boolean ELSE "signToActivityPubGet" END,
  "silencedHosts" = CASE WHEN sqlc.arg('given_Silencedhosts')::boolean THEN sqlc.narg('Silencedhosts')::text[] ELSE "silencedHosts" END,
  "singleUserMode" = CASE WHEN sqlc.arg('given_Singleusermode')::boolean THEN sqlc.narg('Singleusermode')::boolean ELSE "singleUserMode" END,
  "smtpHost" = CASE WHEN sqlc.arg('given_Smtphost')::boolean THEN sqlc.narg('Smtphost')::text ELSE "smtpHost" END,
  "smtpPass" = CASE WHEN sqlc.arg('given_Smtppass')::boolean THEN sqlc.narg('Smtppass')::text ELSE "smtpPass" END,
  "smtpPort" = CASE WHEN sqlc.arg('given_Smtpport')::boolean THEN sqlc.narg('Smtpport')::integer ELSE "smtpPort" END,
  "smtpSecure" = CASE WHEN sqlc.arg('given_Smtpsecure')::boolean THEN sqlc.narg('Smtpsecure')::boolean ELSE "smtpSecure" END,
  "smtpUser" = CASE WHEN sqlc.arg('given_Smtpuser')::boolean THEN sqlc.narg('Smtpuser')::text ELSE "smtpUser" END,
  "swPrivateKey" = CASE WHEN sqlc.arg('given_Swprivatekey')::boolean THEN sqlc.narg('Swprivatekey')::text ELSE "swPrivateKey" END,
  "swPublicKey" = CASE WHEN sqlc.arg('given_Swpublickey')::boolean THEN sqlc.narg('Swpublickey')::text ELSE "swPublicKey" END,
  "termsOfServiceUrl" = CASE WHEN sqlc.arg('given_Termsofserviceurl')::boolean THEN sqlc.narg('Termsofserviceurl')::text ELSE "termsOfServiceUrl" END,
  "themeColor" = CASE WHEN sqlc.arg('given_Themecolor')::boolean THEN sqlc.narg('Themecolor')::text ELSE "themeColor" END,
  "truemailAuthKey" = CASE WHEN sqlc.arg('given_Truemailauthkey')::boolean THEN sqlc.narg('Truemailauthkey')::text ELSE "truemailAuthKey" END,
  "truemailInstance" = CASE WHEN sqlc.arg('given_Truemailinstance')::boolean THEN sqlc.narg('Truemailinstance')::text ELSE "truemailInstance" END,
  "turnstileSecretKey" = CASE WHEN sqlc.arg('given_Turnstilesecretkey')::boolean THEN sqlc.narg('Turnstilesecretkey')::text ELSE "turnstileSecretKey" END,
  "turnstileSiteKey" = CASE WHEN sqlc.arg('given_Turnstilesitekey')::boolean THEN sqlc.narg('Turnstilesitekey')::text ELSE "turnstileSiteKey" END,
  "twoFactorPolicy" = CASE WHEN sqlc.arg('given_Twofactorpolicy')::boolean THEN sqlc.narg('Twofactorpolicy')::text ELSE "twoFactorPolicy" END,
  "ugcVisibilityForVisitor" = CASE WHEN sqlc.arg('given_Ugcvisibilityforvisitor')::boolean THEN sqlc.narg('Ugcvisibilityforvisitor')::text ELSE "ugcVisibilityForVisitor" END,
  "urlPreviewAllowRedirect" = CASE WHEN sqlc.arg('given_Urlpreviewallowredirect')::boolean THEN sqlc.narg('Urlpreviewallowredirect')::boolean ELSE "urlPreviewAllowRedirect" END,
  "urlPreviewEnabled" = CASE WHEN sqlc.arg('given_Urlpreviewenabled')::boolean THEN sqlc.narg('Urlpreviewenabled')::boolean ELSE "urlPreviewEnabled" END,
  "urlPreviewMaximumContentLength" = CASE WHEN sqlc.arg('given_Urlpreviewmaximumcontentlength')::boolean THEN sqlc.narg('Urlpreviewmaximumcontentlength')::bigint ELSE "urlPreviewMaximumContentLength" END,
  "urlPreviewRequireContentLength" = CASE WHEN sqlc.arg('given_Urlpreviewrequirecontentlength')::boolean THEN sqlc.narg('Urlpreviewrequirecontentlength')::boolean ELSE "urlPreviewRequireContentLength" END,
  "urlPreviewSensitiveList" = CASE WHEN sqlc.arg('given_Urlpreviewsensitivelist')::boolean THEN sqlc.narg('Urlpreviewsensitivelist')::text[] ELSE "urlPreviewSensitiveList" END,
  "urlPreviewSummaryProxyUrl" = CASE WHEN sqlc.arg('given_Urlpreviewsummaryproxyurl')::boolean THEN sqlc.narg('Urlpreviewsummaryproxyurl')::text ELSE "urlPreviewSummaryProxyUrl" END,
  "urlPreviewTimeout" = CASE WHEN sqlc.arg('given_Urlpreviewtimeout')::boolean THEN sqlc.narg('Urlpreviewtimeout')::integer ELSE "urlPreviewTimeout" END,
  "urlPreviewUserAgent" = CASE WHEN sqlc.arg('given_Urlpreviewuseragent')::boolean THEN sqlc.narg('Urlpreviewuseragent')::text ELSE "urlPreviewUserAgent" END,
  "useObjectStorage" = CASE WHEN sqlc.arg('given_Useobjectstorage')::boolean THEN sqlc.narg('Useobjectstorage')::boolean ELSE "useObjectStorage" END,
  "verifymailAuthKey" = CASE WHEN sqlc.arg('given_Verifymailauthkey')::boolean THEN sqlc.narg('Verifymailauthkey')::text ELSE "verifymailAuthKey" END
WHERE id = (SELECT id FROM meta ORDER BY id DESC LIMIT 1);

-- name: MetaAdmin :one
SELECT to_jsonb(m) FROM meta m ORDER BY id DESC LIMIT 1;

-- name: MetaRuntimeConfig :one
SELECT
    "configVersion",
    "enableFanoutTimeline",
    "enableFanoutTimelineDbFallback",
    "perLocalUserUserTimelineCacheMax",
    "perRemoteUserUserTimelineCacheMax",
    "perUserHomeTimelineCacheMax",
    "perUserListTimelineCacheMax",
    "enableReactionsBuffering"
FROM meta
ORDER BY id DESC
LIMIT 1;

-- name: MetaProxyAccountName :one
SELECT u.username
FROM system_account sa
JOIN "user" u ON u.id = sa."userId"
WHERE sa.type = 'proxy'
LIMIT 1;

-- name: MetaPoliciesSet :exec
--
-- The policies of the roles are held in the row of the settings of the
-- instance, and the whole document is written at once: the endpoint that
-- changes them reads the document, changes the policies in it and writes it
-- back.
UPDATE meta SET policies = sqlc.arg('policies')::jsonb;
