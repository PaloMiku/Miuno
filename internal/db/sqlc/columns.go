/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package sqlc

// ColumnDoc holds what one column of the schema means.
type ColumnDoc struct {
	// Table is the table the column belongs to.
	Table string
	// Column is the name of the column.
	Column string
	// Doc is what the column means.
	Doc string
}

// Columns is the registry of the columns the port documents.
//
// The registry exists because the types of the rows carry no prose: a
// null that means "this account lives on this instance" is a rule of the
// code and not a decoration of it. The key of a column is the table and
// the column, joined with a dot.
//
// The entries were moved out of the package of the hand-written rows,
// and the file is edited by hand from here on: the tool that carried
// them out is gone with that package, and the history of the repository
// keeps the record of how the prose was moved. The prose of the table
// `registry_item` is the one the rows carried before the commit that
// rewrote the domain of the registry.
var Columns = map[string]ColumnDoc{
	"__chart__active_users.id":                                       {Table: "__chart__active_users", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__active_users.id":                                   {Table: "__chart_day__active_users", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__drive.id":                                              {Table: "__chart__drive", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__drive.date":                                            {Table: "__chart__drive", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart_day__drive.id":                                          {Table: "__chart_day__drive", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__drive.date":                                        {Table: "__chart_day__drive", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart__notes.id":                                              {Table: "__chart__notes", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__notes.date":                                            {Table: "__chart__notes", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart_day__notes.id":                                          {Table: "__chart_day__notes", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__notes.date":                                        {Table: "__chart_day__notes", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart__users.id":                                              {Table: "__chart__users", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__users.date":                                            {Table: "__chart__users", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart_day__users.id":                                          {Table: "__chart_day__users", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__users.date":                                        {Table: "__chart_day__users", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart__per_user_notes.id":                                     {Table: "__chart__per_user_notes", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__per_user_notes.date":                                   {Table: "__chart__per_user_notes", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart__per_user_notes.group":                                  {Table: "__chart__per_user_notes", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart_day__per_user_notes.id":                                 {Table: "__chart_day__per_user_notes", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__per_user_notes.date":                               {Table: "__chart_day__per_user_notes", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart_day__per_user_notes.group":                              {Table: "__chart_day__per_user_notes", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart__per_user_drive.id":                                     {Table: "__chart__per_user_drive", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__per_user_drive.date":                                   {Table: "__chart__per_user_drive", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart__per_user_drive.group":                                  {Table: "__chart__per_user_drive", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart_day__per_user_drive.id":                                 {Table: "__chart_day__per_user_drive", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__per_user_drive.date":                               {Table: "__chart_day__per_user_drive", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart_day__per_user_drive.group":                              {Table: "__chart_day__per_user_drive", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart__per_user_following.id":                                 {Table: "__chart__per_user_following", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__per_user_following.date":                               {Table: "__chart__per_user_following", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart__per_user_following.group":                              {Table: "__chart__per_user_following", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart_day__per_user_following.id":                             {Table: "__chart_day__per_user_following", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__per_user_following.date":                           {Table: "__chart_day__per_user_following", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart_day__per_user_following.group":                          {Table: "__chart_day__per_user_following", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart__per_user_pv.id":                                        {Table: "__chart__per_user_pv", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__per_user_pv.group":                                     {Table: "__chart__per_user_pv", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart_day__per_user_pv.id":                                    {Table: "__chart_day__per_user_pv", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__per_user_pv.group":                                 {Table: "__chart_day__per_user_pv", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart__per_user_reaction.id":                                  {Table: "__chart__per_user_reaction", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__per_user_reaction.date":                                {Table: "__chart__per_user_reaction", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart__per_user_reaction.group":                               {Table: "__chart__per_user_reaction", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart_day__per_user_reaction.id":                              {Table: "__chart_day__per_user_reaction", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__per_user_reaction.date":                            {Table: "__chart_day__per_user_reaction", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart_day__per_user_reaction.group":                           {Table: "__chart_day__per_user_reaction", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart__ap_request.id":                                         {Table: "__chart__ap_request", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__ap_request.date":                                       {Table: "__chart__ap_request", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart_day__ap_request.id":                                     {Table: "__chart_day__ap_request", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__ap_request.date":                                   {Table: "__chart_day__ap_request", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart__federation.id":                                         {Table: "__chart__federation", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__federation.id":                                     {Table: "__chart_day__federation", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__instance.id":                                           {Table: "__chart__instance", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart__instance.date":                                         {Table: "__chart__instance", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart__instance.group":                                        {Table: "__chart__instance", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart_day__instance.id":                                       {Table: "__chart_day__instance", Column: "id", Doc: "The identifier of the chart bucket."},
	"__chart_day__instance.date":                                     {Table: "__chart_day__instance", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart_day__instance.group":                                    {Table: "__chart_day__instance", Column: "group", Doc: "The account or instance whose chart this bucket holds."},
	"__chart__active_users.date":                                     {Table: "__chart__active_users", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart__active_users.unique_temp___read":                       {Table: "__chart__active_users", Column: "unique_temp___read", Doc: "Distinct accounts that read during this bucket."},
	"__chart__active_users.unique_temp___write":                      {Table: "__chart__active_users", Column: "unique_temp___write", Doc: "Distinct accounts that wrote during this bucket."},
	"__chart__active_users.unique_temp___registeredWithinWeek":       {Table: "__chart__active_users", Column: "unique_temp___registeredWithinWeek", Doc: "Distinct active accounts registered within one week."},
	"__chart__active_users.unique_temp___registeredWithinMonth":      {Table: "__chart__active_users", Column: "unique_temp___registeredWithinMonth", Doc: "Distinct active accounts registered within one month."},
	"__chart__active_users.unique_temp___registeredWithinYear":       {Table: "__chart__active_users", Column: "unique_temp___registeredWithinYear", Doc: "Distinct active accounts registered within one year."},
	"__chart__active_users.unique_temp___registeredOutsideWeek":      {Table: "__chart__active_users", Column: "unique_temp___registeredOutsideWeek", Doc: "Distinct active accounts registered more than one week ago."},
	"__chart__active_users.unique_temp___registeredOutsideMonth":     {Table: "__chart__active_users", Column: "unique_temp___registeredOutsideMonth", Doc: "Distinct active accounts registered more than one month ago."},
	"__chart__active_users.unique_temp___registeredOutsideYear":      {Table: "__chart__active_users", Column: "unique_temp___registeredOutsideYear", Doc: "Distinct active accounts registered more than one year ago."},
	"__chart__per_user_pv.date":                                      {Table: "__chart__per_user_pv", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart__per_user_pv.unique_temp___upv_user":                    {Table: "__chart__per_user_pv", Column: "unique_temp___upv_user", Doc: "Distinct signed-in visitors to the account during this bucket."},
	"__chart__per_user_pv.unique_temp___upv_visitor":                 {Table: "__chart__per_user_pv", Column: "unique_temp___upv_visitor", Doc: "Distinct anonymous visitors to the account during this bucket."},
	"__chart__federation.date":                                       {Table: "__chart__federation", Column: "date", Doc: "The UTC start of the hour bucket in Unix seconds."},
	"__chart__federation.unique_temp___deliveredInstances":           {Table: "__chart__federation", Column: "unique_temp___deliveredInstances", Doc: "Distinct instances delivered to during this bucket."},
	"__chart__federation.unique_temp___inboxInstances":               {Table: "__chart__federation", Column: "unique_temp___inboxInstances", Doc: "Distinct instances that sent inbox traffic during this bucket."},
	"__chart__federation.unique_temp___stalled":                      {Table: "__chart__federation", Column: "unique_temp___stalled", Doc: "Distinct instances whose delivery stalled during this bucket."},
	"__chart_day__active_users.date":                                 {Table: "__chart_day__active_users", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart_day__active_users.unique_temp___read":                   {Table: "__chart_day__active_users", Column: "unique_temp___read", Doc: "Distinct accounts that read during this bucket."},
	"__chart_day__active_users.unique_temp___write":                  {Table: "__chart_day__active_users", Column: "unique_temp___write", Doc: "Distinct accounts that wrote during this bucket."},
	"__chart_day__active_users.unique_temp___registeredWithinWeek":   {Table: "__chart_day__active_users", Column: "unique_temp___registeredWithinWeek", Doc: "Distinct active accounts registered within one week."},
	"__chart_day__active_users.unique_temp___registeredWithinMonth":  {Table: "__chart_day__active_users", Column: "unique_temp___registeredWithinMonth", Doc: "Distinct active accounts registered within one month."},
	"__chart_day__active_users.unique_temp___registeredWithinYear":   {Table: "__chart_day__active_users", Column: "unique_temp___registeredWithinYear", Doc: "Distinct active accounts registered within one year."},
	"__chart_day__active_users.unique_temp___registeredOutsideWeek":  {Table: "__chart_day__active_users", Column: "unique_temp___registeredOutsideWeek", Doc: "Distinct active accounts registered more than one week ago."},
	"__chart_day__active_users.unique_temp___registeredOutsideMonth": {Table: "__chart_day__active_users", Column: "unique_temp___registeredOutsideMonth", Doc: "Distinct active accounts registered more than one month ago."},
	"__chart_day__active_users.unique_temp___registeredOutsideYear":  {Table: "__chart_day__active_users", Column: "unique_temp___registeredOutsideYear", Doc: "Distinct active accounts registered more than one year ago."},
	"__chart_day__per_user_pv.date":                                  {Table: "__chart_day__per_user_pv", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart_day__per_user_pv.unique_temp___upv_user":                {Table: "__chart_day__per_user_pv", Column: "unique_temp___upv_user", Doc: "Distinct signed-in visitors to the account during this bucket."},
	"__chart_day__per_user_pv.unique_temp___upv_visitor":             {Table: "__chart_day__per_user_pv", Column: "unique_temp___upv_visitor", Doc: "Distinct anonymous visitors to the account during this bucket."},
	"__chart_day__federation.date":                                   {Table: "__chart_day__federation", Column: "date", Doc: "The UTC start of the day bucket in Unix seconds."},
	"__chart_day__federation.unique_temp___deliveredInstances":       {Table: "__chart_day__federation", Column: "unique_temp___deliveredInstances", Doc: "Distinct instances delivered to during this bucket."},
	"__chart_day__federation.unique_temp___inboxInstances":           {Table: "__chart_day__federation", Column: "unique_temp___inboxInstances", Doc: "Distinct instances that sent inbox traffic during this bucket."},
	"__chart_day__federation.unique_temp___stalled":                  {Table: "__chart_day__federation", Column: "unique_temp___stalled", Doc: "Distinct instances whose delivery stalled during this bucket."},
	"abuse_report_notification_recipient.id": {
		Table:  "abuse_report_notification_recipient",
		Column: "id",
		Doc:    `ID is the identifier of the recipient.`,
	},
	"abuse_report_notification_recipient.isActive": {
		Table:  "abuse_report_notification_recipient",
		Column: "isActive",
		Doc:    `IsActive reports whether the recipient is used.`,
	},
	"abuse_report_notification_recipient.method": {
		Table:  "abuse_report_notification_recipient",
		Column: "method",
		Doc:    `Method tells how the recipient is told. It holds "email" or "webhook".`,
	},
	"abuse_report_notification_recipient.name": {
		Table:  "abuse_report_notification_recipient",
		Column: "name",
		Doc:    `Name is the name of the recipient.`,
	},
	"abuse_report_notification_recipient.systemWebhookId": {
		Table:  "abuse_report_notification_recipient",
		Column: "systemWebhookId",
		Doc: `SystemWebhookID is the identifier of the webhook of the system of the
recipient.

It is nothing when the recipient is an account.`,
	},
	"abuse_report_notification_recipient.updatedAt": {
		Table:  "abuse_report_notification_recipient",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the recipient was changed at.`,
	},
	"abuse_report_notification_recipient.userId": {
		Table:  "abuse_report_notification_recipient",
		Column: "userId",
		Doc: `UserID is the identifier of the account of the recipient.

It is nothing when the recipient is a webhook of the system.`,
	},
	"abuse_user_report.assigneeId": {
		Table:  "abuse_user_report",
		Column: "assigneeId",
		Doc:    `AssigneeID is the identifier of the moderator that handles the report.`,
	},
	"abuse_user_report.comment": {
		Table:  "abuse_user_report",
		Column: "comment",
		Doc:    `Comment is the text of the report.`,
	},
	"abuse_user_report.forwarded": {
		Table:  "abuse_user_report",
		Column: "forwarded",
		Doc: `Forwarded reports whether the report was sent to the instance of the
reported account.

The rules are the ones of the upstream MiAbuseUserReport.forwarded,
which the upstream backend sets when it forwards a report of the abuse
of an account of another instance.

Source: packages/backend/src/models/AbuseUserReport.ts:61`,
	},
	"abuse_user_report.id": {
		Table:  "abuse_user_report",
		Column: "id",
		Doc: `ID is the identifier of the report. It is an AID, so it holds the moment
the report was made.`,
	},
	"abuse_user_report.moderationNote": {
		Table:  "abuse_user_report",
		Column: "moderationNote",
		Doc:    `ModerationNote is the note of the moderator about the report.`,
	},
	"abuse_user_report.reporterHost": {
		Table:  "abuse_user_report",
		Column: "reporterHost",
		Doc: `ReporterHost is the instance of the account that made the report. A null
value means that the account lives on this instance.

The rules are the ones of the upstream MiAbuseUserReport.reporterHost.

Source: packages/backend/src/models/AbuseUserReport.ts:96`,
	},
	"abuse_user_report.reporterId": {
		Table:  "abuse_user_report",
		Column: "reporterId",
		Doc:    `ReporterID is the identifier of the account that made the report.`,
	},
	"abuse_user_report.resolved": {
		Table:  "abuse_user_report",
		Column: "resolved",
		Doc:    `Resolved reports whether the report is handled.`,
	},
	"abuse_user_report.resolvedAs": {
		Table:  "abuse_user_report",
		Column: "resolvedAs",
		Doc: `ResolvedAs tells how the report was handled.

It holds "accept" when the report was right, "reject" when it was wrong,
and nothing when it was neither.`,
	},
	"abuse_user_report.targetUserHost": {
		Table:  "abuse_user_report",
		Column: "targetUserHost",
		Doc: `TargetUserHost is the instance of the reported account. A null value
means that the reported account lives on this instance.

The rules are the ones of the upstream MiAbuseUserReport.targetUserHost,
which the upstream backend keeps beside the report so that a query may
filter on the host without joining the user table.

Source: packages/backend/src/models/AbuseUserReport.ts:89`,
	},
	"abuse_user_report.targetUserId": {
		Table:  "abuse_user_report",
		Column: "targetUserId",
		Doc:    `TargetUserID is the identifier of the reported account.`,
	},
	"ad.dayOfWeek": {
		Table:  "ad",
		Column: "dayOfWeek",
		Doc:    `DayOfWeek tells the day of the week the ad is shown on.`,
	},
	"ad.expiresAt": {
		Table:  "ad",
		Column: "expiresAt",
		Doc:    `ExpiresAt is the moment the ad stops being shown.`,
	},
	"ad.id": {
		Table:  "ad",
		Column: "id",
		Doc: `ID is the identifier of the ad. It is an AID, so it holds the moment the
ad was made.`,
	},
	"ad.imageUrl": {
		Table:  "ad",
		Column: "imageUrl",
		Doc:    `ImageURL is the address of the picture of the ad.`,
	},
	"ad.isSensitive": {
		Table:  "ad",
		Column: "isSensitive",
		Doc: `IsSensitive reports whether the ad is only shown to the accounts that
want to see the sensitive ones.`,
	},
	"ad.memo": {
		Table:  "ad",
		Column: "memo",
		Doc:    `Memo describes the ad.`,
	},
	"ad.place": {
		Table:  "ad",
		Column: "place",
		Doc:    `Place tells where the ad is shown.`,
	},
	"ad.priority": {
		Table:  "ad",
		Column: "priority",
		Doc:    `Priority orders the ads.`,
	},
	"ad.ratio": {
		Table:  "ad",
		Column: "ratio",
		Doc:    `Ratio is the share of the ads that the ad takes.`,
	},
	"ad.startsAt": {
		Table:  "ad",
		Column: "startsAt",
		Doc:    `StartsAt is the moment the ad starts being shown.`,
	},
	"ad.url": {
		Table:  "ad",
		Column: "url",
		Doc:    `URL is the address the ad leads to.`,
	},
	"announcement.autoArchiveAt": {
		Table:  "announcement",
		Column: "autoArchiveAt",
		Doc:    `AutoArchiveAt is the moment the announcement is archived at.`,
	},
	"announcement.display": {
		Table:  "announcement",
		Column: "display",
		Doc: `Display tells where the announcement is shown.

It holds "normal", "banner" or "dialog".`,
	},
	"announcement.forExistingUsers": {
		Table:  "announcement",
		Column: "forExistingUsers",
		Doc: `ForExistingUsers reports whether the announcement is only shown to the
accounts that were there when it was made.`,
	},
	"announcement.icon": {
		Table:  "announcement",
		Column: "icon",
		Doc: `Icon is the kind of the announcement.

It holds "info", "warning", "error" or "success".`,
	},
	"announcement.id": {
		Table:  "announcement",
		Column: "id",
		Doc: `ID is the identifier of the announcement. It is an AID, so it holds the
moment the announcement was made.`,
	},
	"announcement.imageUrl": {
		Table:  "announcement",
		Column: "imageUrl",
		Doc:    `ImageURL is the address of the picture of the announcement.`,
	},
	"announcement.isActive": {
		Table:  "announcement",
		Column: "isActive",
		Doc:    `IsActive reports whether the announcement is shown.`,
	},
	"announcement.needConfirmationToRead": {
		Table:  "announcement",
		Column: "needConfirmationToRead",
		Doc: `NeedConfirmationToRead reports whether the announcement has to be
confirmed before it counts as read.`,
	},
	"announcement.silence": {
		Table:  "announcement",
		Column: "silence",
		Doc:    `Silence reports whether the announcement is shown without a sound.`,
	},
	"announcement.text": {
		Table:  "announcement",
		Column: "text",
		Doc:    `Text is the body of the announcement.`,
	},
	"announcement.title": {
		Table:  "announcement",
		Column: "title",
		Doc:    `Title is the title of the announcement.`,
	},
	"announcement.updatedAt": {
		Table:  "announcement",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the announcement was changed at.`,
	},
	"announcement.userId": {
		Table:  "announcement",
		Column: "userId",
		Doc: `UserID is the identifier of the account the announcement belongs to.

It is nil for an announcement of the instance.`,
	},
	"announcement_read.announcementId": {
		Table:  "announcement_read",
		Column: "announcementId",
		Doc:    `AnnouncementID is the identifier of the announcement that was read.`,
	},
	"announcement_read.id": {
		Table:  "announcement_read",
		Column: "id",
		Doc:    `ID is the identifier of the read.`,
	},
	"announcement_read.userId": {
		Table:  "announcement_read",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that read the announcement.`,
	},
	"market_favorite.createdAt": {
		Table:  "market_favorite",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the account kept the resource in its favorites.`,
	},
	"market_favorite.id": {
		Table:  "market_favorite",
		Column: "id",
		Doc:    `ID is the identifier of the favorite.`,
	},
	"market_favorite.itemId": {
		Table:  "market_favorite",
		Column: "itemId",
		Doc:    `ItemID is the identifier of the resource the account keeps.`,
	},
	"market_favorite.userId": {
		Table:  "market_favorite",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that keeps the resource.`,
	},
	"market_item.body": {
		Table:  "market_item",
		Column: "body",
		Doc:    `Body is the text of the resource that an installer takes.`,
	},
	"market_item.coverUrl": {
		Table:  "market_item",
		Column: "coverUrl",
		Doc:    `CoverURL is the address of the picture that stands for the resource.`,
	},
	"market_item.createdAt": {
		Table:  "market_item",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the resource was published.`,
	},
	"market_item.css": {
		Table:  "market_item",
		Column: "css",
		Doc:    `CSS is the sheet of the styles of a theme.`,
	},
	"market_item.description": {
		Table:  "market_item",
		Column: "description",
		Doc:    `Description describes the resource.`,
	},
	"market_item.downloads": {
		Table:  "market_item",
		Column: "downloads",
		Doc:    `Downloads is the number of the times the text of the resource was taken.`,
	},
	"market_item.favoriteCount": {
		Table:  "market_item",
		Column: "favoriteCount",
		Doc:    `FavoriteCount is the number of the accounts that keep the resource in their favorites.`,
	},
	"market_item.id": {
		Table:  "market_item",
		Column: "id",
		Doc:    `ID is the identifier of the resource.`,
	},
	"market_item.images": {
		Table:  "market_item",
		Column: "images",
		Doc:    `Images is the list of the addresses of the other pictures of the resource.`,
	},
	"market_item.kind": {
		Table:  "market_item",
		Column: "kind",
		Doc:    `Kind is the kind of the resource: a plugin or a theme.`,
	},
	"market_item.likeCount": {
		Table:  "market_item",
		Column: "likeCount",
		Doc:    `LikeCount is the number of the accounts that like the resource.`,
	},
	"market_item.name": {
		Table:  "market_item",
		Column: "name",
		Doc:    `Name is the name of the resource.`,
	},
	"market_item.preview": {
		Table:  "market_item",
		Column: "preview",
		Doc:    `Preview holds the colours of a theme, computed by the client that published it.`,
	},
	"market_item.sha256": {
		Table:  "market_item",
		Column: "sha256",
		Doc:    `SHA256 is the digest of the text of the resource.`,
	},
	"market_item.size": {
		Table:  "market_item",
		Column: "size",
		Doc:    `Size is the length of the text of the resource in bytes.`,
	},
	"market_item.slug": {
		Table:  "market_item",
		Column: "slug",
		Doc:    `Slug is the name the accounts install the resource under.`,
	},
	"market_item.sourceUrl": {
		Table:  "market_item",
		Column: "sourceUrl",
		Doc:    `SourceURL is the address of the source of the resource.`,
	},
	"market_item.state": {
		Table:  "market_item",
		Column: "state",
		Doc:    `State is the state of the resource: the review, the market or the archive.`,
	},
	"market_item.updatedAt": {
		Table:  "market_item",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the resource changed.`,
	},
	"market_item.userId": {
		Table:  "market_item",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that published the resource.`,
	},
	"market_like.createdAt": {
		Table:  "market_like",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the account liked the resource.`,
	},
	"market_like.id": {
		Table:  "market_like",
		Column: "id",
		Doc:    `ID is the identifier of the like.`,
	},
	"market_like.itemId": {
		Table:  "market_like",
		Column: "itemId",
		Doc:    `ItemID is the identifier of the resource the account likes.`,
	},
	"market_like.userId": {
		Table:  "market_like",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that likes the resource.`,
	},
	"meta.allowExternalApRedirect": {
		Table:  "meta",
		Column: "allowExternalApRedirect",
		Doc:    `AllowExternalApRedirect lets a redirect of another instance point outside of it.`,
	},
	"meta.app192IconUrl": {
		Table:  "meta",
		Column: "app192IconUrl",
		Doc:    `App192IconUrl is a setting of the instance.`,
	},
	"meta.app512IconUrl": {
		Table:  "meta",
		Column: "app512IconUrl",
		Doc:    `App512IconUrl is a setting of the instance.`,
	},
	"meta.approvalRequiredForRegistration": {
		Table:  "meta",
		Column: "approvalRequiredForRegistration",
		Doc:    `ApprovalRequiredForRegistration is a setting of the instance.`,
	},
	"meta.backgroundImageUrl": {
		Table:  "meta",
		Column: "backgroundImageUrl",
		Doc:    `BackgroundImageUrl is a setting of the instance.`,
	},
	"meta.bannedEmailDomains": {
		Table:  "meta",
		Column: "bannedEmailDomains",
		Doc:    `BannedEmailDomains is a setting of the instance.`,
	},
	"meta.bannerUrl": {
		Table:  "meta",
		Column: "bannerUrl",
		Doc:    `BannerUrl is a setting of the instance.`,
	},
	"meta.blockedHosts": {
		Table:  "meta",
		Column: "blockedHosts",
		Doc:    `BlockedHosts is a setting of the instance.`,
	},
	"meta.cacheRemoteFiles": {
		Table:  "meta",
		Column: "cacheRemoteFiles",
		Doc:    `CacheRemoteFiles is a setting of the instance.`,
	},
	"meta.cacheRemoteSensitiveFiles": {
		Table:  "meta",
		Column: "cacheRemoteSensitiveFiles",
		Doc:    `CacheRemoteSensitiveFiles is a setting of the instance.`,
	},
	"meta.capInstanceUrl": {
		Table:  "meta",
		Column: "capInstanceUrl",
		Doc:    `CapInstanceUrl is a setting of the instance.`,
	},
	"meta.capSecretKey": {
		Table:  "meta",
		Column: "capSecretKey",
		Doc:    `CapSecretKey is a setting of the instance.`,
	},
	"meta.capSitekey": {
		Table:  "meta",
		Column: "capSitekey",
		Doc:    `CapSitekey is a setting of the instance.`,
	},
	"meta.clientOptions": {
		Table:  "meta",
		Column: "clientOptions",
		Doc:    `ClientOptions is a setting of the instance.`,
	},
	"meta.cloudflareAnalyticsToken": {
		Table:  "meta",
		Column: "cloudflareAnalyticsToken",
		Doc:    `CloudflareAnalyticsToken is a setting of the instance.`,
	},
	"meta.deeplAuthKey": {
		Table:  "meta",
		Column: "deeplAuthKey",
		Doc:    `DeeplAuthKey is a setting of the instance.`,
	},
	"meta.deeplIsPro": {
		Table:  "meta",
		Column: "deeplIsPro",
		Doc:    `DeeplIsPro is a setting of the instance.`,
	},
	"meta.defaultDarkTheme": {
		Table:  "meta",
		Column: "defaultDarkTheme",
		Doc:    `DefaultDarkTheme is a setting of the instance.`,
	},
	"meta.defaultFollowApprovalLocalSeconds": {
		Table:  "meta",
		Column: "defaultFollowApprovalLocalSeconds",
		Doc:    `DefaultFollowApprovalLocalSeconds is a setting of the instance.`,
	},
	"meta.defaultLightTheme": {
		Table:  "meta",
		Column: "defaultLightTheme",
		Doc:    `DefaultLightTheme is a setting of the instance.`,
	},
	"meta.deliverSuspendedSoftware": {
		Table:  "meta",
		Column: "deliverSuspendedSoftware",
		Doc:    `DeliverSuspendedSoftware is the software whose delivery the instance holds.`,
	},
	"meta.description": {
		Table:  "meta",
		Column: "description",
		Doc:    `Description is a setting of the instance.`,
	},
	"meta.disableRegistration": {
		Table:  "meta",
		Column: "disableRegistration",
		Doc:    `DisableRegistration is a setting of the instance.`,
	},
	"meta.email": {
		Table:  "meta",
		Column: "email",
		Doc:    `Email is a setting of the instance.`,
	},
	"meta.emailRequiredForSignup": {
		Table:  "meta",
		Column: "emailRequiredForSignup",
		Doc:    `EmailRequiredForSignup is a setting of the instance.`,
	},
	"meta.enableActiveEmailValidation": {
		Table:  "meta",
		Column: "enableActiveEmailValidation",
		Doc:    `EnableActiveEmailValidation is a setting of the instance.`,
	},
	"meta.enableCap": {
		Table:  "meta",
		Column: "enableCap",
		Doc:    `EnableCap is a setting of the instance.`,
	},
	"meta.enableChartsForFederatedInstances": {
		Table:  "meta",
		Column: "enableChartsForFederatedInstances",
		Doc:    `EnableChartsForFederatedInstances is a setting of the instance.`,
	},
	"meta.enableChartsForRemoteUser": {
		Table:  "meta",
		Column: "enableChartsForRemoteUser",
		Doc:    `EnableChartsForRemoteUser lets the charts of the remote accounts be drawn.`,
	},
	"meta.enableEmail": {
		Table:  "meta",
		Column: "enableEmail",
		Doc:    `EnableEmail is a setting of the instance.`,
	},
	"meta.enableFanoutTimeline": {
		Table:  "meta",
		Column: "enableFanoutTimeline",
		Doc:    `EnableFanoutTimeline writes the timeline of a note to the accounts that follow its author.`,
	},
	"meta.enableFanoutTimelineDbFallback": {
		Table:  "meta",
		Column: "enableFanoutTimelineDbFallback",
		Doc:    `EnableFanoutTimelineDbFallback reads the timeline from the database when the fanout holds nothing.`,
	},
	"meta.enableHcaptcha": {
		Table:  "meta",
		Column: "enableHcaptcha",
		Doc:    `EnableHcaptcha is a setting of the instance.`,
	},
	"meta.enableIdenticonGeneration": {
		Table:  "meta",
		Column: "enableIdenticonGeneration",
		Doc:    `EnableIdenticonGeneration is a setting of the instance.`,
	},
	"meta.enableIpLogging": {
		Table:  "meta",
		Column: "enableIpLogging",
		Doc:    `EnableIpLogging is a setting of the instance.`,
	},
	"meta.enableMcaptcha": {
		Table:  "meta",
		Column: "enableMcaptcha",
		Doc:    `EnableMcaptcha is a setting of the instance.`,
	},
	"meta.enableReactionsBuffering": {
		Table:  "meta",
		Column: "enableReactionsBuffering",
		Doc:    `EnableReactionsBuffering is a setting of the instance.`,
	},
	"meta.enableRecaptcha": {
		Table:  "meta",
		Column: "enableRecaptcha",
		Doc:    `EnableRecaptcha is a setting of the instance.`,
	},
	"meta.enableSensitiveMediaDetectionForVideos": {
		Table:  "meta",
		Column: "enableSensitiveMediaDetectionForVideos",
		Doc:    `EnableSensitiveMediaDetectionForVideos is a setting of the instance.`,
	},
	"meta.enableServerMachineStats": {
		Table:  "meta",
		Column: "enableServerMachineStats",
		Doc:    `EnableServerMachineStats is a setting of the instance.`,
	},
	"meta.enableServiceWorker": {
		Table:  "meta",
		Column: "enableServiceWorker",
		Doc:    `EnableServiceWorker is a setting of the instance.`,
	},
	"meta.enableStatsForFederatedInstances": {
		Table:  "meta",
		Column: "enableStatsForFederatedInstances",
		Doc:    `EnableStatsForFederatedInstances is a setting of the instance.`,
	},
	"meta.enableTruemailApi": {
		Table:  "meta",
		Column: "enableTruemailApi",
		Doc:    `EnableTruemailApi is a setting of the instance.`,
	},
	"meta.enableTurnstile": {
		Table:  "meta",
		Column: "enableTurnstile",
		Doc:    `EnableTurnstile is a setting of the instance.`,
	},
	"meta.enableVerifymailApi": {
		Table:  "meta",
		Column: "enableVerifymailApi",
		Doc:    `EnableVerifymailApi is a setting of the instance.`,
	},
	"meta.federation": {
		Table:  "meta",
		Column: "federation",
		Doc:    `Federation is a setting of the instance.`,
	},
	"meta.federationHosts": {
		Table:  "meta",
		Column: "federationHosts",
		Doc:    `FederationHosts is a setting of the instance.`,
	},
	"meta.feedbackUrl": {
		Table:  "meta",
		Column: "feedbackUrl",
		Doc:    `FeedbackUrl is a setting of the instance.`,
	},
	"meta.githubClientId": {
		Table:  "meta",
		Column: "githubClientId",
		Doc:    `GithubClientId is a setting of the instance.`,
	},
	"meta.githubClientSecret": {
		Table:  "meta",
		Column: "githubClientSecret",
		Doc:    `GithubClientSecret is a setting of the instance.`,
	},
	"meta.googleAnalyticsMeasurementId": {
		Table:  "meta",
		Column: "googleAnalyticsMeasurementId",
		Doc:    `GoogleAnalyticsMeasurementId is a setting of the instance.`,
	},
	"meta.googleClientId": {
		Table:  "meta",
		Column: "googleClientId",
		Doc:    `GoogleClientId is a setting of the instance.`,
	},
	"meta.googleClientSecret": {
		Table:  "meta",
		Column: "googleClientSecret",
		Doc:    `GoogleClientSecret is a setting of the instance.`,
	},
	"meta.hcaptchaSecretKey": {
		Table:  "meta",
		Column: "hcaptchaSecretKey",
		Doc:    `HcaptchaSecretKey is a setting of the instance.`,
	},
	"meta.hcaptchaSiteKey": {
		Table:  "meta",
		Column: "hcaptchaSiteKey",
		Doc:    `HcaptchaSiteKey is a setting of the instance.`,
	},
	"meta.hiddenTags": {
		Table:  "meta",
		Column: "hiddenTags",
		Doc:    `HiddenTags is a setting of the instance.`,
	},
	"meta.iconUrl": {
		Table:  "meta",
		Column: "iconUrl",
		Doc:    `IconUrl is a setting of the instance.`,
	},
	"meta.id": {
		Table:  "meta",
		Column: "id",
		Doc:    `Id is a setting of the instance.`,
	},
	"meta.impressumUrl": {
		Table:  "meta",
		Column: "impressumUrl",
		Doc:    `ImpressumUrl is a setting of the instance.`,
	},
	"meta.infoImageUrl": {
		Table:  "meta",
		Column: "infoImageUrl",
		Doc:    `InfoImageUrl is a setting of the instance.`,
	},
	"meta.inquiryUrl": {
		Table:  "meta",
		Column: "inquiryUrl",
		Doc:    `InquiryUrl is a setting of the instance.`,
	},
	"meta.langs": {
		Table:  "meta",
		Column: "langs",
		Doc:    `Langs is a setting of the instance.`,
	},
	"meta.logoImageUrl": {
		Table:  "meta",
		Column: "logoImageUrl",
		Doc:    `LogoImageUrl is a setting of the instance.`,
	},
	"meta.maintainerEmail": {
		Table:  "meta",
		Column: "maintainerEmail",
		Doc:    `MaintainerEmail is a setting of the instance.`,
	},
	"meta.maintainerName": {
		Table:  "meta",
		Column: "maintainerName",
		Doc:    `MaintainerName is a setting of the instance.`,
	},
	"meta.manifestJsonOverride": {
		Table:  "meta",
		Column: "manifestJsonOverride",
		Doc:    `ManifestJsonOverride is a setting of the instance.`,
	},
	"meta.mcaptchaInstanceUrl": {
		Table:  "meta",
		Column: "mcaptchaInstanceUrl",
		Doc:    `McaptchaInstanceUrl is a setting of the instance.`,
	},
	"meta.mcaptchaSecretKey": {
		Table:  "meta",
		Column: "mcaptchaSecretKey",
		Doc:    `McaptchaSecretKey is a setting of the instance.`,
	},
	"meta.mcaptchaSitekey": {
		Table:  "meta",
		Column: "mcaptchaSitekey",
		Doc:    `McaptchaSitekey is a setting of the instance.`,
	},
	"meta.mediaSilencedHosts": {
		Table:  "meta",
		Column: "mediaSilencedHosts",
		Doc:    `MediaSilencedHosts is a setting of the instance.`,
	},
	"meta.microsoftClarityProjectId": {
		Table:  "meta",
		Column: "microsoftClarityProjectId",
		Doc:    `MicrosoftClarityProjectId is a setting of the instance.`,
	},
	"meta.name": {
		Table:  "meta",
		Column: "name",
		Doc:    `Name is a setting of the instance.`,
	},
	"meta.notFoundImageUrl": {
		Table:  "meta",
		Column: "notFoundImageUrl",
		Doc:    `NotFoundImageUrl is a setting of the instance.`,
	},
	"meta.notesPerOneAd": {
		Table:  "meta",
		Column: "notesPerOneAd",
		Doc:    `NotesPerOneAd is a setting of the instance.`,
	},
	"meta.objectStorageAccessKey": {
		Table:  "meta",
		Column: "objectStorageAccessKey",
		Doc:    `ObjectStorageAccessKey is a setting of the instance.`,
	},
	"meta.objectStorageBaseUrl": {
		Table:  "meta",
		Column: "objectStorageBaseUrl",
		Doc:    `ObjectStorageBaseUrl is a setting of the instance.`,
	},
	"meta.objectStorageBucket": {
		Table:  "meta",
		Column: "objectStorageBucket",
		Doc:    `ObjectStorageBucket is a setting of the instance.`,
	},
	"meta.objectStorageEndpoint": {
		Table:  "meta",
		Column: "objectStorageEndpoint",
		Doc:    `ObjectStorageEndpoint is a setting of the instance.`,
	},
	"meta.objectStoragePort": {
		Table:  "meta",
		Column: "objectStoragePort",
		Doc:    `ObjectStoragePort is a setting of the instance.`,
	},
	"meta.objectStoragePrefix": {
		Table:  "meta",
		Column: "objectStoragePrefix",
		Doc:    `ObjectStoragePrefix is a setting of the instance.`,
	},
	"meta.objectStorageRegion": {
		Table:  "meta",
		Column: "objectStorageRegion",
		Doc:    `ObjectStorageRegion is a setting of the instance.`,
	},
	"meta.objectStorageS3ForcePathStyle": {
		Table:  "meta",
		Column: "objectStorageS3ForcePathStyle",
		Doc:    `ObjectStorageS3ForcePathStyle is a setting of the instance.`,
	},
	"meta.objectStorageSecretKey": {
		Table:  "meta",
		Column: "objectStorageSecretKey",
		Doc:    `ObjectStorageSecretKey is a setting of the instance.`,
	},
	"meta.objectStorageSetPublicRead": {
		Table:  "meta",
		Column: "objectStorageSetPublicRead",
		Doc:    `ObjectStorageSetPublicRead is a setting of the instance.`,
	},
	"meta.objectStorageUseProxy": {
		Table:  "meta",
		Column: "objectStorageUseProxy",
		Doc:    `ObjectStorageUseProxy is a setting of the instance.`,
	},
	"meta.objectStorageUseSSL": {
		Table:  "meta",
		Column: "objectStorageUseSSL",
		Doc:    `ObjectStorageUseSSL is a setting of the instance.`,
	},
	"meta.perLocalUserUserTimelineCacheMax": {
		Table:  "meta",
		Column: "perLocalUserUserTimelineCacheMax",
		Doc:    `PerLocalUserUserTimelineCacheMax is the number of the notes the timeline of a local account keeps.`,
	},
	"meta.perRemoteUserUserTimelineCacheMax": {
		Table:  "meta",
		Column: "perRemoteUserUserTimelineCacheMax",
		Doc:    `PerRemoteUserUserTimelineCacheMax is the number of the notes the timeline of a remote account keeps.`,
	},
	"meta.perUserHomeTimelineCacheMax": {
		Table:  "meta",
		Column: "perUserHomeTimelineCacheMax",
		Doc:    `PerUserHomeTimelineCacheMax is the number of the notes the home timeline of an account keeps.`,
	},
	"meta.perUserListTimelineCacheMax": {
		Table:  "meta",
		Column: "perUserListTimelineCacheMax",
		Doc:    `PerUserListTimelineCacheMax is the number of the notes the list timeline of an account keeps.`,
	},
	"meta.pinnedUsers": {
		Table:  "meta",
		Column: "pinnedUsers",
		Doc:    `PinnedUsers is a setting of the instance.`,
	},
	"meta.policies": {
		Table:  "meta",
		Column: "policies",
		Doc:    `Policies is a setting of the instance.`,
	},
	"meta.preservedUsernames": {
		Table:  "meta",
		Column: "preservedUsernames",
		Doc:    `PreservedUsernames is a setting of the instance.`,
	},
	"meta.privacyPolicyUrl": {
		Table:  "meta",
		Column: "privacyPolicyUrl",
		Doc:    `PrivacyPolicyUrl is a setting of the instance.`,
	},
	"meta.prohibitedWords": {
		Table:  "meta",
		Column: "prohibitedWords",
		Doc:    `ProhibitedWords is a setting of the instance.`,
	},
	"meta.prohibitedWordsForNameOfUser": {
		Table:  "meta",
		Column: "prohibitedWordsForNameOfUser",
		Doc:    `ProhibitedWordsForNameOfUser is a setting of the instance.`,
	},
	"meta.proxyRemoteFiles": {
		Table:  "meta",
		Column: "proxyRemoteFiles",
		Doc:    `ProxyRemoteFiles makes the instance serve the files of the remote instances by itself.`,
	},
	"meta.recaptchaSecretKey": {
		Table:  "meta",
		Column: "recaptchaSecretKey",
		Doc:    `RecaptchaSecretKey is a setting of the instance.`,
	},
	"meta.recaptchaSiteKey": {
		Table:  "meta",
		Column: "recaptchaSiteKey",
		Doc:    `RecaptchaSiteKey is a setting of the instance.`,
	},
	"meta.repositoryUrl": {
		Table:  "meta",
		Column: "repositoryUrl",
		Doc:    `RepositoryUrl is a setting of the instance.`,
	},
	"meta.rootUserId": {
		Table:  "meta",
		Column: "rootUserId",
		Doc:    `RootUserId is a setting of the instance.`,
	},
	"meta.sensitiveMediaDetection": {
		Table:  "meta",
		Column: "sensitiveMediaDetection",
		Doc:    `SensitiveMediaDetection is a setting of the instance.`,
	},
	"meta.sensitiveMediaDetectionApiKey": {
		Table:  "meta",
		Column: "sensitiveMediaDetectionApiKey",
		Doc:    `SensitiveMediaDetectionApiKey is a setting of the instance.`,
	},
	"meta.sensitiveMediaDetectionApiUrl": {
		Table:  "meta",
		Column: "sensitiveMediaDetectionApiUrl",
		Doc:    `SensitiveMediaDetectionApiUrl is a setting of the instance.`,
	},
	"meta.sensitiveMediaDetectionMaxImagesPerRequest": {
		Table:  "meta",
		Column: "sensitiveMediaDetectionMaxImagesPerRequest",
		Doc:    `SensitiveMediaDetectionMaxImagesPerRequest is a setting of the instance.`,
	},
	"meta.sensitiveMediaDetectionSensitivity": {
		Table:  "meta",
		Column: "sensitiveMediaDetectionSensitivity",
		Doc:    `SensitiveMediaDetectionSensitivity is a setting of the instance.`,
	},
	"meta.sensitiveMediaDetectionTimeout": {
		Table:  "meta",
		Column: "sensitiveMediaDetectionTimeout",
		Doc:    `SensitiveMediaDetectionTimeout is a setting of the instance.`,
	},
	"meta.sensitiveWords": {
		Table:  "meta",
		Column: "sensitiveWords",
		Doc:    `SensitiveWords is a setting of the instance.`,
	},
	"meta.serverErrorImageUrl": {
		Table:  "meta",
		Column: "serverErrorImageUrl",
		Doc:    `ServerErrorImageUrl is a setting of the instance.`,
	},
	"meta.serverRules": {
		Table:  "meta",
		Column: "serverRules",
		Doc:    `ServerRules is a setting of the instance.`,
	},
	"meta.setSensitiveFlagAutomatically": {
		Table:  "meta",
		Column: "setSensitiveFlagAutomatically",
		Doc:    `SetSensitiveFlagAutomatically is a setting of the instance.`,
	},
	"meta.shortName": {
		Table:  "meta",
		Column: "shortName",
		Doc:    `ShortName is a setting of the instance.`,
	},
	"meta.showRoleBadgesOfRemoteUsers": {
		Table:  "meta",
		Column: "showRoleBadgesOfRemoteUsers",
		Doc:    `ShowRoleBadgesOfRemoteUsers is a setting of the instance.`,
	},
	"meta.signToActivityPubGet": {
		Table:  "meta",
		Column: "signToActivityPubGet",
		Doc:    `SignToActivityPubGet is a setting of the instance.`,
	},
	"meta.silencedHosts": {
		Table:  "meta",
		Column: "silencedHosts",
		Doc:    `SilencedHosts is a setting of the instance.`,
	},
	"meta.singleUserMode": {
		Table:  "meta",
		Column: "singleUserMode",
		Doc:    `SingleUserMode lets only one account sign up.`,
	},
	"meta.smtpHost": {
		Table:  "meta",
		Column: "smtpHost",
		Doc:    `SmtpHost is a setting of the instance.`,
	},
	"meta.smtpPass": {
		Table:  "meta",
		Column: "smtpPass",
		Doc:    `SmtpPass is a setting of the instance.`,
	},
	"meta.smtpPort": {
		Table:  "meta",
		Column: "smtpPort",
		Doc:    `SmtpPort is a setting of the instance.`,
	},
	"meta.smtpSecure": {
		Table:  "meta",
		Column: "smtpSecure",
		Doc:    `SmtpSecure is a setting of the instance.`,
	},
	"meta.smtpUser": {
		Table:  "meta",
		Column: "smtpUser",
		Doc:    `SmtpUser is a setting of the instance.`,
	},
	"meta.swPrivateKey": {
		Table:  "meta",
		Column: "swPrivateKey",
		Doc:    `SwPrivateKey is a setting of the instance.`,
	},
	"meta.swPublicKey": {
		Table:  "meta",
		Column: "swPublicKey",
		Doc:    `SwPublicKey is a setting of the instance.`,
	},
	"meta.termsOfServiceUrl": {
		Table:  "meta",
		Column: "termsOfServiceUrl",
		Doc:    `TermsOfServiceUrl is a setting of the instance.`,
	},
	"meta.themeColor": {
		Table:  "meta",
		Column: "themeColor",
		Doc:    `ThemeColor is a setting of the instance.`,
	},
	"meta.truemailAuthKey": {
		Table:  "meta",
		Column: "truemailAuthKey",
		Doc:    `TruemailAuthKey is a setting of the instance.`,
	},
	"meta.truemailInstance": {
		Table:  "meta",
		Column: "truemailInstance",
		Doc:    `TruemailInstance is a setting of the instance.`,
	},
	"meta.turnstileSecretKey": {
		Table:  "meta",
		Column: "turnstileSecretKey",
		Doc:    `TurnstileSecretKey is a setting of the instance.`,
	},
	"meta.turnstileSiteKey": {
		Table:  "meta",
		Column: "turnstileSiteKey",
		Doc:    `TurnstileSiteKey is a setting of the instance.`,
	},
	"meta.twoFactorPolicy": {
		Table:  "meta",
		Column: "twoFactorPolicy",
		Doc:    `TwoFactorPolicy is a setting of the instance.`,
	},
	"meta.ugcVisibilityForVisitor": {
		Table:  "meta",
		Column: "ugcVisibilityForVisitor",
		Doc:    `UgcVisibilityForVisitor is a setting of the instance.`,
	},
	"meta.urlPreviewAllowRedirect": {
		Table:  "meta",
		Column: "urlPreviewAllowRedirect",
		Doc:    `UrlPreviewAllowRedirect is a setting of the instance.`,
	},
	"meta.urlPreviewEnabled": {
		Table:  "meta",
		Column: "urlPreviewEnabled",
		Doc:    `UrlPreviewEnabled is a setting of the instance.`,
	},
	"meta.urlPreviewMaximumContentLength": {
		Table:  "meta",
		Column: "urlPreviewMaximumContentLength",
		Doc:    `UrlPreviewMaximumContentLength is a setting of the instance.`,
	},
	"meta.urlPreviewRequireContentLength": {
		Table:  "meta",
		Column: "urlPreviewRequireContentLength",
		Doc:    `UrlPreviewRequireContentLength is a setting of the instance.`,
	},
	"meta.urlPreviewSensitiveList": {
		Table:  "meta",
		Column: "urlPreviewSensitiveList",
		Doc:    `UrlPreviewSensitiveList is a setting of the instance.`,
	},
	"meta.urlPreviewSummaryProxyUrl": {
		Table:  "meta",
		Column: "urlPreviewSummaryProxyUrl",
		Doc:    `UrlPreviewSummaryProxyUrl is a setting of the instance.`,
	},
	"meta.urlPreviewTimeout": {
		Table:  "meta",
		Column: "urlPreviewTimeout",
		Doc:    `UrlPreviewTimeout is a setting of the instance.`,
	},
	"meta.urlPreviewUserAgent": {
		Table:  "meta",
		Column: "urlPreviewUserAgent",
		Doc:    `UrlPreviewUserAgent is a setting of the instance.`,
	},
	"meta.useObjectStorage": {
		Table:  "meta",
		Column: "useObjectStorage",
		Doc:    `UseObjectStorage is a setting of the instance.`,
	},
	"meta.verifymailAuthKey": {
		Table:  "meta",
		Column: "verifymailAuthKey",
		Doc:    `VerifymailAuthKey is a setting of the instance.`,
	},
	"channel_following.id": {
		Table:  "channel_following",
		Column: "id",
		Doc:    `ID is the identifier of the follow. It is an AID, so the order of the followings is the order of the moments they were made at.`,
	},
	"channel_following.followeeId": {
		Table:  "channel_following",
		Column: "followeeId",
		Doc:    `FolloweeID is the channel that is followed.`,
	},
	"channel_following.followerId": {
		Table:  "channel_following",
		Column: "followerId",
		Doc:    `FollowerID is the account that follows the channel.`,
	},
	"channel_following.role": {
		Table:  "channel_following",
		Column: "role",
		Doc:    `Role is the role of the member in the channel. It is member or moderator; the owner is channel.userId rather than a row.`,
	},
	"channel_muting.id": {
		Table:  "channel_muting",
		Column: "id",
		Doc:    `ID is the identifier of the mute. It is an AID, so the order of the mutes is the order of the moments they were made at.`,
	},
	"channel_muting.channelId": {
		Table:  "channel_muting",
		Column: "channelId",
		Doc:    `ChannelID is the channel that is muted.`,
	},
	"channel_muting.expiresAt": {
		Table:  "channel_muting",
		Column: "expiresAt",
		Doc:    `ExpiresAt is the moment the mute of the channel ends. A mute that ends is not a mute any more.`,
	},
	"channel_muting.userId": {
		Table:  "channel_muting",
		Column: "userId",
		Doc:    `UserID is the account that muted the channel.`,
	},
	"channel_favorite.id": {
		Table:  "channel_favorite",
		Column: "id",
		Doc:    `ID is the identifier of the favorite. It is an AID, so the order of the favorites is the order of the moments they were made at.`,
	},
	"channel_favorite.channelId": {
		Table:  "channel_favorite",
		Column: "channelId",
		Doc:    `ChannelID is the channel that is a favorite of the account.`,
	},
	"channel_favorite.userId": {
		Table:  "channel_favorite",
		Column: "userId",
		Doc:    `UserID is the account that marked the channel as a favorite.`,
	},
	"channel_read.id": {
		Table:  "channel_read",
		Column: "id",
		Doc:    `ID is the identifier of the read marker. It is an AID, so it holds the moment the marker was made.`,
	},
	"channel_read.userId": {
		Table:  "channel_read",
		Column: "userId",
		Doc:    `UserID is the account that read the channel.`,
	},
	"channel_read.channelId": {
		Table:  "channel_read",
		Column: "channelId",
		Doc:    `ChannelID is the channel that was read.`,
	},
	"channel_read.lastReadAt": {
		Table:  "channel_read",
		Column: "lastReadAt",
		Doc:    `LastReadAt is the moment the account last read the channel. A note written later makes the channel unread again.`,
	},
	"poll.choices": {
		Table:  "poll",
		Column: "choices",
		Doc:    `Choices are the choices the poll holds.`,
	},
	"poll.channelId": {
		Table:  "poll",
		Column: "channelId",
		Doc:    `ChannelID is the channel the note of the poll belongs to.`,
	},
	"poll.expiresAt": {
		Table:  "poll",
		Column: "expiresAt",
		Doc:    `ExpiresAt is the moment the poll ends. A poll that is over takes no vote any more.`,
	},
	"poll.multiple": {
		Table:  "poll",
		Column: "multiple",
		Doc:    `Multiple tells whether the caller votes for more than one choice.`,
	},
	"poll.noteId": {
		Table:  "poll",
		Column: "noteId",
		Doc:    `NoteID is the note whose poll this is.`,
	},
	"poll.noteVisibility": {
		Table:  "poll",
		Column: "noteVisibility",
		Doc:    `NoteVisibility is the visibility of the note the poll belongs to, which the list of the recommended polls reads without joining the notes.`,
	},
	"poll.userId": {
		Table:  "poll",
		Column: "userId",
		Doc:    `UserID is the account that wrote the question.`,
	},
	"poll.votes": {
		Table:  "poll",
		Column: "votes",
		Doc:    `Votes are the numbers of the votes of every choice. The array of the database starts at one.`,
	},
	"poll_vote.choice": {
		Table:  "poll_vote",
		Column: "choice",
		Doc:    `Choice is the choice the vote names. It starts at nothing, and the array of the counts of the poll starts at one.`,
	},
	"poll_vote.id": {
		Table:  "poll_vote",
		Column: "id",
		Doc:    `ID is the identifier of the vote.`,
	},
	"poll_vote.noteId": {
		Table:  "poll_vote",
		Column: "noteId",
		Doc:    `NoteID is the note whose poll the vote was given to.`,
	},
	"poll_vote.userId": {
		Table:  "poll_vote",
		Column: "userId",
		Doc:    `UserID is the account that gave the vote.`,
	},
	"access_token.appId": {
		Table:  "access_token",
		Column: "appId",
		Doc:    `AppID is the application the token belongs to, when the token belongs to one.`,
	},
	"access_token.description": {
		Table:  "access_token",
		Column: "description",
		Doc:    `Description describes the token.`,
	},
	"access_token.fetched": {
		Table:  "access_token",
		Column: "fetched",
		Doc:    `Fetched tells whether the token was fetched from an account of another instance.`,
	},
	"access_token.hash": {
		Table:  "access_token",
		Column: "hash",
		Doc:    `Hash is the hash of the token, which the calls of the API name the token by.`,
	},
	"access_token.iconUrl": {
		Table:  "access_token",
		Column: "iconUrl",
		Doc:    `IconURL is the address of the picture of the token.`,
	},
	"access_token.id": {
		Table:  "access_token",
		Column: "id",
		Doc:    `ID is the identifier of the token.`,
	},
	"access_token.lastUsedAt": {
		Table:  "access_token",
		Column: "lastUsedAt",
		Doc:    `LastUsedAt is the moment the token was used the last time.`,
	},
	"access_token.name": {
		Table:  "access_token",
		Column: "name",
		Doc:    `Name is the name of the token.`,
	},
	"access_token.permission": {
		Table:  "access_token",
		Column: "permission",
		Doc:    `Permission lists the permissions the token holds.`,
	},
	"access_token.session": {
		Table:  "access_token",
		Column: "session",
		Doc:    `Session is the session the token belongs to, when the token belongs to one.`,
	},
	"access_token.token": {
		Table:  "access_token",
		Column: "token",
		Doc:    `Token is the token itself.`,
	},
	"access_token.userId": {
		Table:  "access_token",
		Column: "userId",
		Doc:    `UserID is the account the token belongs to.`,
	},
	"app.callbackUrl": {
		Table:  "app",
		Column: "callbackUrl",
		Doc:    `CallbackURL is the address the answer of the application is sent to.`,
	},
	"app.description": {
		Table:  "app",
		Column: "description",
		Doc:    `Description describes the application.`,
	},
	"app.id": {
		Table:  "app",
		Column: "id",
		Doc:    `ID is the identifier of the application.`,
	},
	"app.name": {
		Table:  "app",
		Column: "name",
		Doc:    `Name is the name of the application.`,
	},
	"app.permission": {
		Table:  "app",
		Column: "permission",
		Doc:    `Permission lists the permissions the application asks for.`,
	},
	"app.secret": {
		Table:  "app",
		Column: "secret",
		Doc:    `Secret is the secret the application proves itself with.`,
	},
	"app.userId": {
		Table:  "app",
		Column: "userId",
		Doc:    `UserID is the account that made the application.`,
	},
	"auth_session.id": {
		Table:  "auth_session",
		Column: "id",
		Doc:    `ID is the identifier of the session of the authorization.`,
	},
	"auth_session.token": {
		Table:  "auth_session",
		Column: "token",
		Doc:    `Token is the secret the session carries.`,
	},
	"auth_session.userId": {
		Table:  "auth_session",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that authorized the session.`,
	},
	"auth_session.appId": {
		Table:  "auth_session",
		Column: "appId",
		Doc:    `AppID is the identifier of the application the session is for.`,
	},
	"promo_read.id": {
		Table:  "promo_read",
		Column: "id",
		Doc:    `ID is the identifier of the read of the promotion.`,
	},
	"promo_read.noteId": {
		Table:  "promo_read",
		Column: "noteId",
		Doc:    `NoteID is the identifier of the note of the promotion.`,
	},
	"promo_read.userId": {
		Table:  "promo_read",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that read the note of the promotion.`,
	},
	"retention_aggregation.id": {
		Table:  "retention_aggregation",
		Column: "id",
		Doc:    `ID is the identifier of the aggregation, which is the moment it was made at.`,
	},
	"retention_aggregation.createdAt": {
		Table:  "retention_aggregation",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the aggregation was made at.`,
	},
	"retention_aggregation.usersCount": {
		Table:  "retention_aggregation",
		Column: "usersCount",
		Doc:    `UsersCount is the number of the accounts the aggregation holds.`,
	},
	"retention_aggregation.data": {
		Table:  "retention_aggregation",
		Column: "data",
		Doc:    `Data is the aggregation itself, as the JSON the client reads.`,
	},
	"role_assignment.id": {
		Table:  "role_assignment",
		Column: "id",
		Doc:    `ID is the identifier of the assignment.`,
	},
	"role_assignment.userId": {
		Table:  "role_assignment",
		Column: "userId",
		Doc:    `UserID is the identifier of the account the role is assigned to.`,
	},
	"role_assignment.roleId": {
		Table:  "role_assignment",
		Column: "roleId",
		Doc:    `RoleID is the identifier of the role that is assigned.`,
	},
	"role_assignment.expiresAt": {
		Table:  "role_assignment",
		Column: "expiresAt",
		Doc:    `ExpiresAt is the moment the assignment of the role is over at.`,
	},
	"meta.enableRemoteNotesCleaning": {
		Table:  "meta",
		Column: "enableRemoteNotesCleaning",
		Doc:    `EnableRemoteNotesCleaning tells whether the notes of the other instances are cleaned.`,
	},
	"meta.remoteNotesCleaningExpiryDaysForEachNotes": {
		Table:  "meta",
		Column: "remoteNotesCleaningExpiryDaysForEachNotes",
		Doc:    `RemoteNotesCleaningExpiryDaysForEachNotes is the number of the days a note of another instance is kept for.`,
	},
	"meta.remoteNotesCleaningMaxProcessingDurationInMinutes": {
		Table:  "meta",
		Column: "remoteNotesCleaningMaxProcessingDurationInMinutes",
		Doc:    `RemoteNotesCleaningMaxProcessingDurationInMinutes is the number of the minutes a run of the cleaning takes at most.`,
	},
	"retention_aggregation.dateKey": {
		Table:  "retention_aggregation",
		Column: "dateKey",
		Doc:    `DateKey is the day the aggregation counts the accounts of.`,
	},
	"retention_aggregation.userIds": {
		Table:  "retention_aggregation",
		Column: "userIds",
		Doc:    `UserIDs are the identifiers of the accounts the aggregation counts.`,
	},
	"retention_aggregation.updatedAt": {
		Table:  "retention_aggregation",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the aggregation was written at.`,
	},
	"user_ip.createdAt": {
		Table:  "user_ip",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the address was seen at.`,
	},
	"avatar_decoration.category": {
		Table:  "avatar_decoration",
		Column: "category",
		Doc: `Category is the group the decoration is shown in.

It is nil for a decoration that belongs to no group.`,
	},
	"avatar_decoration.description": {
		Table:  "avatar_decoration",
		Column: "description",
		Doc:    `Description describes the decoration.`,
	},
	"avatar_decoration.id": {
		Table:  "avatar_decoration",
		Column: "id",
		Doc: `ID is the identifier of the decoration. It is an AID, so it holds the
moment the decoration was made.`,
	},
	"avatar_decoration.name": {
		Table:  "avatar_decoration",
		Column: "name",
		Doc:    `Name is the name of the decoration.`,
	},
	"avatar_decoration.roleIdsThatCanBeUsedThisDecoration": {
		Table:  "avatar_decoration",
		Column: "roleIdsThatCanBeUsedThisDecoration",
		Doc: `RoleIDsThatCanBeUsedThisDecoration holds the identifiers of the roles
whose accounts may use the decoration.`,
	},
	"avatar_decoration.updatedAt": {
		Table:  "avatar_decoration",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the decoration was changed at.`,
	},
	"avatar_decoration.url": {
		Table:  "avatar_decoration",
		Column: "url",
		Doc:    `URL is the address of the picture of the decoration.`,
	},
	"blocking.blockeeId": {
		Table:  "blocking",
		Column: "blockeeId",
		Doc:    `BlockeeID is the identifier of the blocked account.`,
	},
	"blocking.blockerId": {
		Table:  "blocking",
		Column: "blockerId",
		Doc:    `BlockerID is the identifier of the account that blocks.`,
	},
	"blocking.id": {
		Table:  "blocking",
		Column: "id",
		Doc:    `ID is the identifier of the relation.`,
	},
	"channel.allowRenoteToExternal": {
		Table:  "channel",
		Column: "allowRenoteToExternal",
		Doc: `AllowRenoteToExternal lets the notes of the channel be renoted to
another instance.`,
	},
	"channel.bannerId": {
		Table:  "channel",
		Column: "bannerId",
		Doc: `BannerID is the identifier of the file that is the banner of the
channel.`,
	},
	"channel.color": {
		Table:  "channel",
		Column: "color",
		Doc:    `Color is the colour of the channel.`,
	},
	"channel.description": {
		Table:  "channel",
		Column: "description",
		Doc:    `Description describes the channel.`,
	},
	"channel.id": {
		Table:  "channel",
		Column: "id",
		Doc: `ID is the identifier of the channel. It is an AID, so it holds the
moment the channel was made.`,
	},
	"channel.isArchived": {
		Table:  "channel",
		Column: "isArchived",
		Doc:    `IsArchived marks a channel that nobody writes to any more.`,
	},
	"channel.isSensitive": {
		Table:  "channel",
		Column: "isSensitive",
		Doc:    `IsSensitive marks a channel whose notes are sensitive.`,
	},
	"channel.lastNotedAt": {
		Table:  "channel",
		Column: "lastNotedAt",
		Doc:    `LastNotedAt is the moment the last note of the channel was written.`,
	},
	"channel.name": {
		Table:  "channel",
		Column: "name",
		Doc:    `Name is the name of the channel.`,
	},
	"channel.notesCount": {
		Table:  "channel",
		Column: "notesCount",
		Doc:    `NotesCount is the number of the notes of the channel.`,
	},
	"channel.pinnedNoteIds": {
		Table:  "channel",
		Column: "pinnedNoteIds",
		Doc:    `PinnedNoteIDs holds the notes the channel pins.`,
	},
	"channel.postingPermission": {
		Table:  "channel",
		Column: "postingPermission",
		Doc:    `PostingPermission says who may write notes to the channel: everyone, the members, or the managers.`,
	},
	"channel.rules": {
		Table:  "channel",
		Column: "rules",
		Doc:    `Rules are the rules the channel asks the accounts that write to it to keep.`,
	},
	"channel.userId": {
		Table:  "channel",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that owns the channel.`,
	},
	"channel.usersCount": {
		Table:  "channel",
		Column: "usersCount",
		Doc:    `UsersCount is the number of the accounts that follow the channel.`,
	},
	"instance.description": {
		Table:  "instance",
		Column: "description",
		Doc:    `Description is the description of the instance of the federation.`,
	},
	"instance.faviconUrl": {
		Table:  "instance",
		Column: "faviconUrl",
		Doc:    `FaviconURL is the address of the little icon of the instance of the federation.`,
	},
	"instance.firstRetrievedAt": {
		Table:  "instance",
		Column: "firstRetrievedAt",
		Doc:    `FirstRetrievedAt is the moment the instance of the federation was caught for the first time.`,
	},
	"instance.followersCount": {
		Table:  "instance",
		Column: "followersCount",
		Doc:    `FollowersCount is the number of the accounts of the instance of the federation that follow the instance.`,
	},
	"instance.followingCount": {
		Table:  "instance",
		Column: "followingCount",
		Doc:    `FollowingCount is the number of the accounts of the instance that the instance of the federation follows.`,
	},
	"instance.host": {
		Table:  "instance",
		Column: "host",
		Doc:    `Host is the name of the host of the instance of the federation, in its punycode form.`,
	},
	"instance.iconUrl": {
		Table:  "instance",
		Column: "iconUrl",
		Doc:    `IconURL is the address of the icon of the instance of the federation.`,
	},
	"instance.id": {
		Table:  "instance",
		Column: "id",
		Doc:    `ID is the identifier of the row.`,
	},
	"instance.infoUpdatedAt": {
		Table:  "instance",
		Column: "infoUpdatedAt",
		Doc:    `InfoUpdatedAt is the moment the metadata of the instance of the federation was read for the last time.`,
	},
	"instance.isNotResponding": {
		Table:  "instance",
		Column: "isNotResponding",
		Doc:    `IsNotResponding tells whether the instance of the federation answers the requests of the instance.`,
	},
	"instance.latestRequestReceivedAt": {
		Table:  "instance",
		Column: "latestRequestReceivedAt",
		Doc:    `LatestRequestReceivedAt is the moment the instance of the federation sent a request to the instance for the last time.`,
	},
	"instance.maintainerEmail": {
		Table:  "instance",
		Column: "maintainerEmail",
		Doc:    `MaintainerEmail is the address of the mail of the one that keeps the instance of the federation.`,
	},
	"instance.maintainerName": {
		Table:  "instance",
		Column: "maintainerName",
		Doc:    `MaintainerName is the name of the one that keeps the instance of the federation.`,
	},
	"instance.moderationNote": {
		Table:  "instance",
		Column: "moderationNote",
		Doc:    `ModerationNote is the note of the moderators about the instance of the federation.`,
	},
	"instance.name": {
		Table:  "instance",
		Column: "name",
		Doc:    `Name is the name of the instance of the federation.`,
	},
	"instance.notesCount": {
		Table:  "instance",
		Column: "notesCount",
		Doc:    `NotesCount is the number of the notes the instance of the federation holds.`,
	},
	"instance.notRespondingSince": {
		Table:  "instance",
		Column: "notRespondingSince",
		Doc:    `NotRespondingSince is the moment the instance of the federation stopped answering.`,
	},
	"instance.openRegistrations": {
		Table:  "instance",
		Column: "openRegistrations",
		Doc:    `OpenRegistrations tells whether the instance of the federation accepts new accounts.`,
	},
	"instance.softwareName": {
		Table:  "instance",
		Column: "softwareName",
		Doc:    `SoftwareName is the name of the software of the instance of the federation.`,
	},
	"instance.softwareVersion": {
		Table:  "instance",
		Column: "softwareVersion",
		Doc:    `SoftwareVersion is the version of the software of the instance of the federation.`,
	},
	"instance.suspensionState": {
		Table:  "instance",
		Column: "suspensionState",
		Doc:    `SuspensionState tells whether the instance of the federation suspended the instance.`,
	},
	"instance.themeColor": {
		Table:  "instance",
		Column: "themeColor",
		Doc:    `ThemeColor is the colour of the theme of the instance of the federation.`,
	},
	"instance.usersCount": {
		Table:  "instance",
		Column: "usersCount",
		Doc:    `UsersCount is the number of the accounts of the instance of the federation.`,
	},
	"relay.id": {
		Table:  "relay",
		Column: "id",
		Doc:    `ID is the identifier of the relay.`,
	},
	"relay.inbox": {
		Table:  "relay",
		Column: "inbox",
		Doc:    `Inbox is the address of the inbox of the relay.`,
	},
	"relay.status": {
		Table:  "relay",
		Column: "status",
		Doc:    `Status tells whether the relay asked for the activities of the instance, whether it accepted them, or whether it refused them.`,
	},
	"password_reset_request.id": {
		Table:  "password_reset_request",
		Column: "id",
		Doc:    `ID is the identifier of the request for a new password.`,
	},
	"password_reset_request.token": {
		Table:  "password_reset_request",
		Column: "token",
		Doc:    `Token is the token the link of the mail holds, and the request is looked up by it.`,
	},
	"password_reset_request.userId": {
		Table:  "password_reset_request",
		Column: "userId",
		Doc:    `UserID is the account that asked for the new password.`,
	},
	"user_pending.code": {
		Table:  "user_pending",
		Column: "code",
		Doc:    `Code is the code that the client sends to the completion endpoint.`,
	},
	"user_pending.email": {
		Table:  "user_pending",
		Column: "email",
		Doc:    `Email is the address of the mail of the account the signup makes.`,
	},
	"user_pending.id": {
		Table:  "user_pending",
		Column: "id",
		Doc:    `ID is the identifier of the signup that waits for a mail.`,
	},
	"user_pending.password": {
		Table:  "user_pending",
		Column: "password",
		Doc:    `Password is the bcrypt hash of the password of the account the signup makes.`,
	},
	"user_pending.username": {
		Table:  "user_pending",
		Column: "username",
		Doc:    `Username is the username of the account the signup makes.`,
	},
	"user_profile.email": {
		Table:  "user_profile",
		Column: "email",
		Doc:    `Email is the address of the mail of the account. An address the account did not prove it holds is written here as well.`,
	},
	"user_profile.emailVerified": {
		Table:  "user_profile",
		Column: "emailVerified",
		Doc:    `EmailVerified tells whether the account proved it holds the address of the mail.`,
	},
	"user_profile.emailVerifyCode": {
		Table:  "user_profile",
		Column: "emailVerifyCode",
		Doc:    `EmailVerifyCode is the code the mail of the verification holds, and the address is verified by it.`,
	},
	"user_profile.achievements": {
		Table:  "user_profile",
		Column: "achievements",
		Doc:    `Achievements are the achievements the profile of the account holds, as the JSON the client reads.`,
	},
	"user_profile.birthday": {
		Table:  "user_profile",
		Column: "birthday",
		Doc:    `Birthday is the day the account was born on, as the month and the day the profile holds.`,
	},
	"chat_message.fileId":                    {Table: "chat_message", Column: "fileId", Doc: "The Drive attachment of the chat message."},
	"chat_message.id":                        {Table: "chat_message", Column: "id", Doc: "The identifier of the chat message."},
	"chat_message.fromUserId":                {Table: "chat_message", Column: "fromUserId", Doc: "The account that sent the chat message."},
	"chat_message.toUserId":                  {Table: "chat_message", Column: "toUserId", Doc: "The account the direct chat message is sent to."},
	"chat_message.toRoomId":                  {Table: "chat_message", Column: "toRoomId", Doc: "The room the chat message is sent to."},
	"chat_message.text":                      {Table: "chat_message", Column: "text", Doc: "The body of the chat message."},
	"chat_message.uri":                       {Table: "chat_message", Column: "uri", Doc: "The ActivityPub identifier of a message federated into the chat."},
	"chat_message.reads":                     {Table: "chat_message", Column: "reads", Doc: "The accounts that have read the message."},
	"chat_message.reactions":                 {Table: "chat_message", Column: "reactions", Doc: "The reactions of the message, each a reaction string and the accounts that made it."},
	"chat_room.id":                           {Table: "chat_room", Column: "id", Doc: "The identifier of the chat room."},
	"chat_room.name":                         {Table: "chat_room", Column: "name", Doc: "The display name of the chat room."},
	"chat_room.ownerId":                      {Table: "chat_room", Column: "ownerId", Doc: "The account that owns the chat room."},
	"chat_room.description":                  {Table: "chat_room", Column: "description", Doc: "The description of the chat room."},
	"chat_room.isArchived":                   {Table: "chat_room", Column: "isArchived", Doc: "Whether the room is archived and no longer takes new messages."},
	"chat_room_membership.id":                {Table: "chat_room_membership", Column: "id", Doc: "The identifier of the membership."},
	"chat_room_membership.userId":            {Table: "chat_room_membership", Column: "userId", Doc: "The account that is a member of the room."},
	"chat_room_membership.roomId":            {Table: "chat_room_membership", Column: "roomId", Doc: "The room the membership belongs to."},
	"chat_room_membership.isMuted":           {Table: "chat_room_membership", Column: "isMuted", Doc: "Whether the member has muted the notifications of the room."},
	"chat_room_invitation.id":                {Table: "chat_room_invitation", Column: "id", Doc: "The identifier of the invitation."},
	"chat_room_invitation.userId":            {Table: "chat_room_invitation", Column: "userId", Doc: "The account that is invited to the room."},
	"chat_room_invitation.roomId":            {Table: "chat_room_invitation", Column: "roomId", Doc: "The room the invitation is made for."},
	"chat_room_invitation.ignored":           {Table: "chat_room_invitation", Column: "ignored", Doc: "Whether the invited account has ignored the invitation."},
	"chat_approval.id":                       {Table: "chat_approval", Column: "id", Doc: "The identifier of the approval."},
	"chat_approval.userId":                   {Table: "chat_approval", Column: "userId", Doc: "The account that approves the other account for the direct chat."},
	"chat_approval.otherId":                  {Table: "chat_approval", Column: "otherId", Doc: "The account that is approved for the direct chat."},
	"gallery_post.fileIds":                   {Table: "gallery_post", Column: "fileIds", Doc: "The Drive attachments of the gallery post, in display order."},
	"gallery_post.id":                        {Table: "gallery_post", Column: "id", Doc: "The identifier of the gallery post."},
	"gallery_post.updatedAt":                 {Table: "gallery_post", Column: "updatedAt", Doc: "The time the gallery post was last edited."},
	"gallery_post.title":                     {Table: "gallery_post", Column: "title", Doc: "The title of the gallery post."},
	"gallery_post.description":               {Table: "gallery_post", Column: "description", Doc: "The description of the gallery post."},
	"gallery_post.userId":                    {Table: "gallery_post", Column: "userId", Doc: "The account that published the gallery post."},
	"gallery_post.isSensitive":               {Table: "gallery_post", Column: "isSensitive", Doc: "Whether the attachments of the post are marked as sensitive."},
	"gallery_post.likedCount":                {Table: "gallery_post", Column: "likedCount", Doc: "The number of likes of the post, kept in step with its likes."},
	"gallery_post.tags":                      {Table: "gallery_post", Column: "tags", Doc: "The tags of the post, in display order."},
	"gallery_like.id":                        {Table: "gallery_like", Column: "id", Doc: "The identifier of the like."},
	"gallery_like.userId":                    {Table: "gallery_like", Column: "userId", Doc: "The account that likes the gallery post."},
	"gallery_like.postId":                    {Table: "gallery_like", Column: "postId", Doc: "The gallery post that is liked."},
	"page.eyeCatchingImageId":                {Table: "page", Column: "eyeCatchingImageId", Doc: "The Drive file used as the header image of the page."},
	"page.id":                                {Table: "page", Column: "id", Doc: "The identifier of the page."},
	"page.updatedAt":                         {Table: "page", Column: "updatedAt", Doc: "The time the page was last edited."},
	"page.title":                             {Table: "page", Column: "title", Doc: "The title of the page."},
	"page.name":                              {Table: "page", Column: "name", Doc: "The name of the page in the route that addresses it."},
	"page.summary":                           {Table: "page", Column: "summary", Doc: "The summary shown where the page is listed."},
	"page.alignCenter":                       {Table: "page", Column: "alignCenter", Doc: "Whether the content is centered in the page."},
	"page.font":                              {Table: "page", Column: "font", Doc: "The font the page is rendered in."},
	"page.userId":                            {Table: "page", Column: "userId", Doc: "The account that owns the page."},
	"page.content":                           {Table: "page", Column: "content", Doc: "The content of the page, as the blocks of its editor."},
	"page.variables":                         {Table: "page", Column: "variables", Doc: "The variables the script of the page declares."},
	"page.visibility":                        {Table: "page", Column: "visibility", Doc: "The visibility of the page."},
	"page.visibleUserIds":                    {Table: "page", Column: "visibleUserIds", Doc: "The accounts that may read the page when its visibility names them."},
	"page.likedCount":                        {Table: "page", Column: "likedCount", Doc: "The number of likes of the page, kept in step with its likes."},
	"page.hideTitleWhenPinned":               {Table: "page", Column: "hideTitleWhenPinned", Doc: "Whether the title is hidden when the page is pinned to the profile."},
	"page.script":                            {Table: "page", Column: "script", Doc: "The script the page runs."},
	"page_like.id":                           {Table: "page_like", Column: "id", Doc: "The identifier of the like."},
	"page_like.userId":                       {Table: "page_like", Column: "userId", Doc: "The account that likes the page."},
	"page_like.pageId":                       {Table: "page_like", Column: "pageId", Doc: "The page that is liked."},
	"drive_storage.file_id":                  {Table: "drive_storage", Column: "file_id", Doc: "Drive file or unpublished upload reservation identifier."},
	"drive_storage.backend_id":               {Table: "drive_storage", Column: "backend_id", Doc: "Stable identity of the physical object namespace, when known."},
	"drive_storage.backend_kind":             {Table: "drive_storage", Column: "backend_kind", Doc: "Kind of the recorded backend, when known."},
	"drive_storage.object_keys":              {Table: "drive_storage", Column: "object_keys", Doc: "The original and derivative keys in the backend namespace."},
	"drive_storage.public_urls":              {Table: "drive_storage", Column: "public_urls", Doc: "Published or reserved addresses corresponding to the object keys."},
	"drive_storage.state":                    {Table: "drive_storage", Column: "state", Doc: "Publication, compensation or retention state."},
	"drive_storage.attempts":                 {Table: "drive_storage", Column: "attempts", Doc: "Number of times the compensation entry has been claimed."},
	"drive_storage.next_attempt":             {Table: "drive_storage", Column: "next_attempt", Doc: "The earliest time the compensation entry can be claimed again."},
	"drive_storage.last_error":               {Table: "drive_storage", Column: "last_error", Doc: "Sanitized reason for a failure or retention."},
	"drive_storage.unpublished_compensation": {Table: "drive_storage", Column: "unpublished_compensation", Doc: "The compensation originated from a never-published write reservation."},
	"drive_file_reference.file_id":           {Table: "drive_file_reference", Column: "file_id", Doc: "Drive file named by a structured reference."},
	"drive_file_reference.owner_kind":        {Table: "drive_file_reference", Column: "owner_kind", Doc: "Kind of the row that holds the reference, such as note or user."},
	"drive_file_reference.owner_id":          {Table: "drive_file_reference", Column: "owner_id", Doc: "Identifier of the row that holds the reference."},
	"drive_file_reference.created_at":        {Table: "drive_file_reference", Column: "created_at", Doc: "Time the reference was first registered."},
	"drive_file.accessKey": {
		Table:  "drive_file",
		Column: "accessKey",
		Doc:    `AccessKey is the secret the direct address of the file holds.`,
	},
	"drive_file.blurhash": {
		Table:  "drive_file",
		Column: "blurhash",
		Doc:    `Blurhash is the blur the client shows before the picture arrives.`,
	},
	"drive_file.comment": {
		Table:  "drive_file",
		Column: "comment",
		Doc:    `Comment is the text the account gave the file.`,
	},
	"drive_file.folderId": {
		Table:  "drive_file",
		Column: "folderId",
		Doc:    `FolderID is the folder of the drive the file is in.`,
	},
	"drive_file.isLink": {
		Table:  "drive_file",
		Column: "isLink",
		Doc:    `IsLink tells whether the file lives on another instance and the instance only points at it.`,
	},
	"drive_file.isSensitive": {
		Table:  "drive_file",
		Column: "isSensitive",
		Doc:    `IsSensitive tells whether the account marked the file as a sensitive one.`,
	},
	"drive_file.maybePorn": {
		Table:  "drive_file",
		Column: "maybePorn",
		Doc:    `MaybePorn tells whether the reading of the picture guessed the file holds one.`,
	},
	"drive_file.maybeSensitive": {
		Table:  "drive_file",
		Column: "maybeSensitive",
		Doc:    `MaybeSensitive tells whether the reading of the picture guessed the file is a sensitive one.`,
	},
	"drive_file.md5": {
		Table:  "drive_file",
		Column: "md5",
		Doc:    `MD5 is the hash of the bytes of the file.`,
	},
	"drive_file.name": {
		Table:  "drive_file",
		Column: "name",
		Doc:    `Name is the name the file carries.`,
	},
	"drive_file.properties": {
		Table:  "drive_file",
		Column: "properties",
		Doc:    `Properties are the properties of the picture the file holds, as the JSON the client reads.`,
	},
	"drive_file.requestHeaders": {
		Table:  "drive_file",
		Column: "requestHeaders",
		Doc:    `RequestHeaders are the headers the request to the other instance held, when the file lives there.`,
	},
	"drive_file.requestIp": {
		Table:  "drive_file",
		Column: "requestIp",
		Doc:    `RequestIP is the address the request to the other instance came from, when the file lives there.`,
	},
	"drive_file.size": {
		Table:  "drive_file",
		Column: "size",
		Doc:    `Size is the number of the bytes of the file.`,
	},
	"drive_file.storedInternal": {
		Table:  "drive_file",
		Column: "storedInternal",
		Doc:    `StoredInternal tells whether the instance holds the bytes of the file.`,
	},
	"drive_file.thumbnailAccessKey": {
		Table:  "drive_file",
		Column: "thumbnailAccessKey",
		Doc:    `ThumbnailAccessKey is the secret the direct address of the thumbnail holds.`,
	},
	"drive_file.thumbnailUrl": {
		Table:  "drive_file",
		Column: "thumbnailUrl",
		Doc:    `ThumbnailURL is the address of the thumbnail of the file.`,
	},
	"drive_file.type": {
		Table:  "drive_file",
		Column: "type",
		Doc:    `Type is the kind of the file, as the kind the browser names.`,
	},
	"drive_file.url": {
		Table:  "drive_file",
		Column: "url",
		Doc:    `URL is the address the file is served at.`,
	},
	"drive_file.webpublicAccessKey": {
		Table:  "drive_file",
		Column: "webpublicAccessKey",
		Doc:    `WebpublicAccessKey is the secret the direct address of the copy for the web holds.`,
	},
	"drive_file.webpublicType": {
		Table:  "drive_file",
		Column: "webpublicType",
		Doc:    `WebpublicType is the kind of the copy for the web of the file.`,
	},
	"drive_file.webpublicUrl": {
		Table:  "drive_file",
		Column: "webpublicUrl",
		Doc:    `WebpublicURL is the address the copy for the web is served at.`,
	},
	"drive_file.id": {
		Table:  "drive_file",
		Column: "id",
		Doc:    `ID is the identifier of the file.`,
	},
	"drive_file.userId": {
		Table:  "drive_file",
		Column: "userId",
		Doc:    `UserID is the account that owns the file.`,
	},
	"ticket.category": {
		Table:  "ticket",
		Column: "category",
		Doc:    `Category is the kind of the question the ticket asks.`,
	},
	"ticket.createdAt": {
		Table:  "ticket",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the ticket was opened.`,
	},
	"ticket.id": {
		Table:  "ticket",
		Column: "id",
		Doc:    `ID is the identifier of the ticket.`,
	},
	"ticket.priority": {
		Table:  "ticket",
		Column: "priority",
		Doc:    `Priority tells how loud the ticket is. The account that opens the ticket picks a level once, and only the staff changes it afterwards.`,
	},
	"ticket.state": {
		Table:  "ticket",
		Column: "state",
		Doc:    `State tells whether the ticket is open or closed. An account closes its own ticket, and only the staff opens one again.`,
	},
	"ticket.title": {
		Table:  "ticket",
		Column: "title",
		Doc:    `Title is the summary the ticket carries.`,
	},
	"ticket.updatedAt": {
		Table:  "ticket",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the ticket was written the last time.`,
	},
	"ticket.userId": {
		Table:  "ticket",
		Column: "userId",
		Doc:    `UserID is the account that opened the ticket.`,
	},
	"ticket_drive_file.createdAt": {
		Table:  "ticket_drive_file",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the file was hung on the ticket.`,
	},
	"ticket_drive_file.fileId": {
		Table:  "ticket_drive_file",
		Column: "fileId",
		Doc:    `FileID is the file of the drive the ticket names.`,
	},
	"ticket_drive_file.id": {
		Table:  "ticket_drive_file",
		Column: "id",
		Doc:    `ID is the identifier of the row that hangs the file on the ticket.`,
	},
	"ticket_drive_file.ticketId": {
		Table:  "ticket_drive_file",
		Column: "ticketId",
		Doc:    `TicketID is the ticket the file hangs on.`,
	},
	"ticket_drive_file.userId": {
		Table:  "ticket_drive_file",
		Column: "userId",
		Doc:    `UserID is the account that hung the file on the ticket.`,
	},
	"ticket_message.body": {
		Table:  "ticket_message",
		Column: "body",
		Doc:    `Body is the word the message carries.`,
	},
	"ticket_message.createdAt": {
		Table:  "ticket_message",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the word was written.`,
	},
	"ticket_message.id": {
		Table:  "ticket_message",
		Column: "id",
		Doc:    `ID is the identifier of the word.`,
	},
	"ticket_message.isStaff": {
		Table:  "ticket_message",
		Column: "isStaff",
		Doc:    `IsStaff tells whether a member of the staff wrote the word.`,
	},
	"ticket_message.ticketId": {
		Table:  "ticket_message",
		Column: "ticketId",
		Doc:    `TicketID is the ticket the word belongs to.`,
	},
	"ticket_message.userId": {
		Table:  "ticket_message",
		Column: "userId",
		Doc:    `UserID is the account that wrote the word.`,
	},
	"drive_file.src": {
		Table:  "drive_file",
		Column: "src",
		Doc: `Src is the address the file was fetched from.

The rules are the ones of the upstream MiDriveFile.src, which the
upstream backend fetches the file again from.

Source: packages/backend/src/models/DriveFile.ts:135`,
	},
	"drive_file.uri": {
		Table:  "drive_file",
		Column: "uri",
		Doc: `URI is the ActivityPub identifier of a remote file.

The rules are the ones of the upstream MiDriveFile.uri, which the
upstream backend looks the file up by.

Source: packages/backend/src/models/DriveFile.ts:130`,
	},
	"drive_file.userHost": {
		Table:  "drive_file",
		Column: "userHost",
		Doc: `UserHost is the instance the owner of the file lives on. A null value
means that the owner lives on this instance.

The rules are the ones of the upstream MiDriveFile.userHost, which the
upstream backend keeps beside the file so that a query may filter on
the host without joining the user table.

Source: packages/backend/src/models/DriveFile.ts:36`,
	},
	"drive_folder.id": {
		Table:  "drive_folder",
		Column: "id",
		Doc: `ID is the identifier of the folder. It is an AID, so it holds the
moment the folder was made.`,
	},
	"drive_folder.name": {
		Table:  "drive_folder",
		Column: "name",
		Doc:    `Name is the name of the folder.`,
	},
	"drive_folder.parentId": {
		Table:  "drive_folder",
		Column: "parentId",
		Doc: `ParentID is the identifier of the folder that holds the folder.
A null value means that the folder is at the root of the drive.`,
	},
	"drive_folder.userId": {
		Table:  "drive_folder",
		Column: "userId",
		Doc:    `UserID is the identifier of the account the folder belongs to.`,
	},
	"emoji.aliases": {
		Table:  "emoji",
		Column: "aliases",
		Doc:    `Aliases lists the other names of the emoji.`,
	},
	"emoji.category": {
		Table:  "emoji",
		Column: "category",
		Doc:    `Category is the category of the emoji.`,
	},
	"emoji.host": {
		Table:  "emoji",
		Column: "host",
		Doc: `Host is the instance the emoji was fetched from. A null value means
that the emoji lives on this instance.

The rules are the ones of the upstream MiEmoji.host, which the upstream
backend uses to tell a local emoji from a remote one.

Source: packages/backend/src/models/Emoji.ts:31`,
	},
	"emoji.id": {
		Table:  "emoji",
		Column: "id",
		Doc:    `ID is the identifier of the emoji.`,
	},
	"emoji.isSensitive": {
		Table:  "emoji",
		Column: "isSensitive",
		Doc:    `IsSensitive marks the emoji as sensitive.`,
	},
	"emoji.license": {
		Table:  "emoji",
		Column: "license",
		Doc:    `License is the license of the emoji.`,
	},
	"emoji.localOnly": {
		Table:  "emoji",
		Column: "localOnly",
		Doc:    `LocalOnly keeps the emoji on this instance.`,
	},
	"emoji.name": {
		Table:  "emoji",
		Column: "name",
		Doc:    `Name is the name of the emoji.`,
	},
	"emoji.originalUrl": {
		Table:  "emoji",
		Column: "originalUrl",
		Doc:    `OriginalURL is the address the emoji had before it was moved.`,
	},
	"emoji.publicUrl": {
		Table:  "emoji",
		Column: "publicUrl",
		Doc:    `PublicURL is the address of the emoji.`,
	},
	"emoji.roleIdsThatCanBeUsedThisEmojiAsReaction": {
		Table:  "emoji",
		Column: "roleIdsThatCanBeUsedThisEmojiAsReaction",
		Doc:    `RoleIDs lists the roles that may use the emoji as a reaction.`,
	},
	"emoji.type": {
		Table:  "emoji",
		Column: "type",
		Doc:    `Type is the kind of the contents of the emoji.`,
	},
	"emoji.updatedAt": {
		Table:  "emoji",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the emoji changed.`,
	},
	"emoji.uri": {
		Table:  "emoji",
		Column: "uri",
		Doc: `URI is the ActivityPub identifier of a remote emoji.

The rules are the ones of the upstream MiEmoji.uri, which the upstream
backend looks the emoji up by.

Source: packages/backend/src/models/Emoji.ts:53`,
	},
	"flash.id": {
		Table:  "flash",
		Column: "id",
		Doc:    `ID is the identifier of the Play, and the moment it was written at.`,
	},
	"flash.updatedAt": {
		Table:  "flash",
		Column: "updatedAt",
		Doc: `UpdatedAt is the moment the Play was last written to, which the featured
list orders the Plays liked alike by.

Source: packages/backend/src/models/Flash.ts:22`,
	},
	"flash.title": {
		Table:  "flash",
		Column: "title",
		Doc:    `Title is the name of the Play, which the search reads.`,
	},
	"flash.summary": {
		Table:  "flash",
		Column: "summary",
		Doc:    `Summary is the line the lists show under the title, which the search reads.`,
	},
	"flash.userId": {
		Table:  "flash",
		Column: "userId",
		Doc: `UserID is the account that wrote the Play. Only that account changes or
deletes it, unless the caller moderates the instance.`,
	},
	"flash.script": {
		Table:  "flash",
		Column: "script",
		Doc: `Script is the program of the Play, in the language of the client of the
instance. The backend stores it and never runs it.`,
	},
	"flash.permissions": {
		Table:  "flash",
		Column: "permissions",
		Doc: `Permissions names the Application Programming Interface endpoints the Play
asks the reader to grant before it runs.`,
	},
	"flash.likedCount": {
		Table:  "flash",
		Column: "likedCount",
		Doc: `LikedCount is the number of the accounts that liked the Play, kept beside
the marks the way the upstream service keeps it.`,
	},
	"flash.visibility": {
		Table:  "flash",
		Column: "visibility",
		Doc: `Visibility is "public" or "private". A private Play is the one its author does
not show on the profile: the endpoints that read a Play by its identifier
answer it whatever the visibility, as the upstream backend does.`,
	},
	"flash_like.id": {
		Table:  "flash_like",
		Column: "id",
		Doc:    `ID is the identifier of the mark, and the moment it was made at.`,
	},
	"flash_like.userId": {
		Table:  "flash_like",
		Column: "userId",
		Doc:    `UserID is the account that liked the Play.`,
	},
	"flash_like.flashId": {
		Table:  "flash_like",
		Column: "flashId",
		Doc: `FlashID is the Play that was liked. A pair of an account and a Play is
liked once, which the unique index holds.`,
	},
	"follow_request.followeeHost": {
		Table:  "follow_request",
		Column: "followeeHost",
		Doc: `FolloweeHost is the instance the followee lives on. A null value means
that the followee lives on this instance.

The rules are the ones of the upstream MiFollowRequest.followeeHost.

Source: packages/backend/src/models/FollowRequest.ts:77`,
	},
	"follow_request.followeeId": {
		Table:  "follow_request",
		Column: "followeeId",
		Doc: `FolloweeID is the identifier of the user that was asked to be
followed.`,
	},
	"follow_request.followeeInbox": {
		Table:  "follow_request",
		Column: "followeeInbox",
		Doc: `FolloweeInbox is the ActivityPub inbox of a remote followee.

The rules are the ones of the upstream MiFollowRequest.followeeInbox.

Source: packages/backend/src/models/FollowRequest.ts:83`,
	},
	"follow_request.followeeSharedInbox": {
		Table:  "follow_request",
		Column: "followeeSharedInbox",
		Doc: `FolloweeSharedInbox is the ActivityPub shared inbox of a remote
followee.

The rules are the ones of the upstream MiFollowRequest.followeeSharedInbox.

Source: packages/backend/src/models/FollowRequest.ts:89`,
	},
	"follow_request.followerHost": {
		Table:  "follow_request",
		Column: "followerHost",
		Doc: `FollowerHost is the instance the follower lives on. A null value means
that the follower lives on this instance.

The rules are the ones of the upstream MiFollowRequest.followerHost,
which the upstream backend keeps beside the request so that a query
may filter on the host without joining the user table.

Source: packages/backend/src/models/FollowRequest.ts:58`,
	},
	"follow_request.followerId": {
		Table:  "follow_request",
		Column: "followerId",
		Doc:    `FollowerID is the identifier of the user that asked.`,
	},
	"follow_request.followerInbox": {
		Table:  "follow_request",
		Column: "followerInbox",
		Doc: `FollowerInbox is the ActivityPub inbox of a remote follower.

The rules are the ones of the upstream MiFollowRequest.followerInbox,
which the delivery queue sends the activities of the instance to.

Source: packages/backend/src/models/FollowRequest.ts:64`,
	},
	"follow_request.followerSharedInbox": {
		Table:  "follow_request",
		Column: "followerSharedInbox",
		Doc: `FollowerSharedInbox is the ActivityPub shared inbox of a remote
follower.

The rules are the ones of the upstream MiFollowRequest.followerSharedInbox.

Source: packages/backend/src/models/FollowRequest.ts:70`,
	},
	"follow_request.id": {
		Table:  "follow_request",
		Column: "id",
		Doc: `ID is the identifier of the request. It is an AID, so it holds the
moment the request was made.`,
	},
	"follow_request.requestId": {
		Table:  "follow_request",
		Column: "requestId",
		Doc: `RequestID holds the identifier of the federated request the row came
from. It is null for a request that the instance made itself.`,
	},
	"follow_request.withReplies": {
		Table:  "follow_request",
		Column: "withReplies",
		Doc: `WithReplies tells whether the follower wants the replies of the
followee as well.`,
	},
	"following.followeeHost": {
		Table:  "following",
		Column: "followeeHost",
		Doc: `FolloweeHost is the instance the followee lives on. A null value means
that the followee lives on this instance.

The rules are the ones of the upstream MiFollowing.followeeHost.

Source: packages/backend/src/models/Following.ts:86`,
	},
	"following.followeeId": {
		Table:  "following",
		Column: "followeeId",
		Doc:    `FolloweeID is the identifier of the user that is followed.`,
	},
	"following.followeeInbox": {
		Table:  "following",
		Column: "followeeInbox",
		Doc: `FolloweeInbox is the ActivityPub inbox of a remote followee.

The rules are the ones of the upstream MiFollowing.followeeInbox.

Source: packages/backend/src/models/Following.ts:92`,
	},
	"following.followeeSharedInbox": {
		Table:  "following",
		Column: "followeeSharedInbox",
		Doc: `FolloweeSharedInbox is the ActivityPub shared inbox of a remote
followee.

The rules are the ones of the upstream MiFollowing.followeeSharedInbox.

Source: packages/backend/src/models/Following.ts:98`,
	},
	"following.followerHost": {
		Table:  "following",
		Column: "followerHost",
		Doc: `FollowerHost is the instance the follower lives on. A null value means
that the follower lives on this instance.

The rules are the ones of the upstream MiFollowing.followerHost, which
the upstream backend keeps beside the relation so that a query may
filter on the host without joining the user table.

Source: packages/backend/src/models/Following.ts:67`,
	},
	"following.followerId": {
		Table:  "following",
		Column: "followerId",
		Doc:    `FollowerID is the identifier of the user that follows.`,
	},
	"following.followerInbox": {
		Table:  "following",
		Column: "followerInbox",
		Doc: `FollowerInbox is the ActivityPub inbox of a remote follower.

The rules are the ones of the upstream MiFollowing.followerInbox, which
the delivery queue sends the activities of the instance to.

Source: packages/backend/src/models/Following.ts:73`,
	},
	"following.followerSharedInbox": {
		Table:  "following",
		Column: "followerSharedInbox",
		Doc: `FollowerSharedInbox is the ActivityPub shared inbox of a remote
follower.

The rules are the ones of the upstream MiFollowing.followerSharedInbox.

Source: packages/backend/src/models/Following.ts:79`,
	},
	"following.id": {
		Table:  "following",
		Column: "id",
		Doc: `ID is the identifier of the relation. It is an AID, so it holds the
moment the relation was made.`,
	},
	"following.isFollowerHibernated": {
		Table:  "following",
		Column: "isFollowerHibernated",
		Doc:    `IsFollowerHibernated marks a follower that is hibernated.`,
	},
	"following.notify": {
		Table:  "following",
		Column: "notify",
		Doc: `Notify tells how the follower wants to be notified about the followee.
A null value means that the follower wants no notification at all.`,
	},
	"following.withReplies": {
		Table:  "following",
		Column: "withReplies",
		Doc: `WithReplies tells whether the follower wants the replies of the
followee as well.`,
	},
	"hashtag.attachedLocalUserIds": {
		Table:  "hashtag",
		Column: "attachedLocalUserIds",
		Doc: `AttachedLocalUserIDs names the accounts of this instance that hold the
hashtag in their profile.`,
	},
	"hashtag.attachedLocalUsersCount": {
		Table:  "hashtag",
		Column: "attachedLocalUsersCount",
		Doc: `AttachedLocalUsersCount is the number of the accounts of this instance
that hold the hashtag in their profile.`,
	},
	"hashtag.attachedRemoteUserIds": {
		Table:  "hashtag",
		Column: "attachedRemoteUserIds",
		Doc: `AttachedRemoteUserIDs names the accounts of the other instances that
hold the hashtag in their profile.

The rules are the ones of the upstream MiHashtag.attachedRemoteUserIds.

Source: packages/backend/src/models/Hashtag.ts:82`,
	},
	"hashtag.attachedRemoteUsersCount": {
		Table:  "hashtag",
		Column: "attachedRemoteUsersCount",
		Doc: `AttachedRemoteUsersCount is the number of the accounts of the other
instances that hold the hashtag in their profile.

The rules are the ones of the upstream MiHashtag.attachedRemoteUsersCount.

Source: packages/backend/src/models/Hashtag.ts:88`,
	},
	"hashtag.attachedUserIds": {
		Table:  "hashtag",
		Column: "attachedUserIds",
		Doc: `AttachedUserIDs names the accounts that hold the hashtag in their
profile.`,
	},
	"hashtag.attachedUsersCount": {
		Table:  "hashtag",
		Column: "attachedUsersCount",
		Doc: `AttachedUsersCount is the number of the accounts that hold the hashtag
in their profile.`,
	},
	"followed_tag.userId": {Table: "followed_tag", Column: "userId", Doc: `The account following the tag.`},
	"followed_tag.name":   {Table: "followed_tag", Column: "name", Doc: `The normalized followed hashtag.`},
	"hashtag.id": {
		Table:  "hashtag",
		Column: "id",
		Doc:    `ID is the identifier of the hashtag.`,
	},
	"hashtag.mentionedLocalUserIds": {
		Table:  "hashtag",
		Column: "mentionedLocalUserIds",
		Doc: `MentionedLocalUserIDs names the accounts of this instance that mention
the hashtag.`,
	},
	"hashtag.mentionedLocalUsersCount": {
		Table:  "hashtag",
		Column: "mentionedLocalUsersCount",
		Doc: `MentionedLocalUsersCount is the number of the accounts of this instance
that mention the hashtag.`,
	},
	"hashtag.mentionedRemoteUserIds": {
		Table:  "hashtag",
		Column: "mentionedRemoteUserIds",
		Doc: `MentionedRemoteUserIDs names the accounts of the other instances that
mention the hashtag.

The rules are the ones of the upstream MiHashtag.mentionedRemoteUserIds,
which the upstream backend keeps beside the local ones so that a query
may count them without joining the user table.

Source: packages/backend/src/models/Hashtag.ts:52`,
	},
	"hashtag.mentionedRemoteUsersCount": {
		Table:  "hashtag",
		Column: "mentionedRemoteUsersCount",
		Doc: `MentionedRemoteUsersCount is the number of the accounts of the other
instances that mention the hashtag.

The rules are the ones of the upstream MiHashtag.mentionedRemoteUsersCount.

Source: packages/backend/src/models/Hashtag.ts:58`,
	},
	"hashtag.mentionedUserIds": {
		Table:  "hashtag",
		Column: "mentionedUserIds",
		Doc:    `MentionedUserIDs names the accounts that mention the hashtag.`,
	},
	"hashtag.mentionedUsersCount": {
		Table:  "hashtag",
		Column: "mentionedUsersCount",
		Doc: `MentionedUsersCount is the number of the accounts that mention the
hashtag.`,
	},
	"hashtag.name": {
		Table:  "hashtag",
		Column: "name",
		Doc:    `Name is the name of the hashtag, in the form it is searched in.`,
	},
	"mastodon_filter.context": {
		Table:  "mastodon_filter",
		Column: "context",
		Doc:    `Context is the page the filter hides the phrase from.`,
	},
	"mastodon_filter.expiresAt": {
		Table:  "mastodon_filter",
		Column: "expiresAt",
		Doc: `ExpiresAt is the moment the filter ends. It is nil when the filter
lasts as long as the account lives.`,
	},
	"mastodon_filter.filterAction": {
		Table:  "mastodon_filter",
		Column: "filterAction",
		Doc:    "FilterAction is the rule the filter of the network applies.\n\nIt is `warn`, `hide` or `blur`.",
	},
	"mastodon_filter.groupId": {
		Table:  "mastodon_filter",
		Column: "groupId",
		Doc: `GroupID is the identifier of the filter of the network that the row
belongs to.

The filter of the network is one entity with a list of contexts, and
the port keeps one row for every context of it: the rows of a filter
are gathered by this identifier.`,
	},
	"mastodon_filter.id": {
		Table:  "mastodon_filter",
		Column: "id",
		Doc:    `ID is the identifier of the filter.`,
	},
	"mastodon_filter.phrase": {
		Table:  "mastodon_filter",
		Column: "phrase",
		Doc:    `Phrase is the text the filter hides.`,
	},
	"mastodon_filter.title": {
		Table:  "mastodon_filter",
		Column: "title",
		Doc: `Title is the name of the filter of the network that the row belongs to.

The first version of the filters of the network names a filter by its
phrase alone, and the second version names a group of keywords by a
title, so the title is empty for a filter of the first version.`,
	},
	"mastodon_filter.wholeWord": {
		Table:  "mastodon_filter",
		Column: "wholeWord",
		Doc: `WholeWord reports whether the phrase is hidden only when it stands
as a word of its own.`,
	},
	"mastodon_filter.userId": {
		Table:  "mastodon_filter",
		Column: "userId",
		Doc:    `UserID is the account the filter belongs to.`,
	},
	"mastodon_report.category": {
		Table:  "mastodon_report",
		Column: "category",
		Doc:    "Category is the kind of the report in the vocabulary of the network.",
	},
	"mastodon_report.createdAt": {
		Table:  "mastodon_report",
		Column: "createdAt",
		Doc:    "CreatedAt is the moment the report of the network was written.",
	},
	"mastodon_report.id": {
		Table:  "mastodon_report",
		Column: "id",
		Doc:    `ID is the identifier of the row beside the report.`,
	},
	"mastodon_report.reportId": {
		Table:  "mastodon_report",
		Column: "reportId",
		Doc:    `ReportID is the report of the port the fields belong to.`,
	},
	"mastodon_report.ruleIds": {
		Table:  "mastodon_report",
		Column: "ruleIds",
		Doc:    "RuleIDs are the rules of the instance that the report names.",
	},
	"mastodon_report.statusIds": {
		Table:  "mastodon_report",
		Column: "statusIds",
		Doc:    `StatusIDs are the statuses of the port that the report names.`,
	},
	"moderation_log.id": {
		Table:  "moderation_log",
		Column: "id",
		Doc: `ID is the identifier of the action. It is an AID, so it holds the moment
the action was made.`,
	},
	"moderation_log.info": {
		Table:  "moderation_log",
		Column: "info",
		Doc:    `Info holds the details of the action.`,
	},
	"moderation_log.type": {
		Table:  "moderation_log",
		Column: "type",
		Doc:    `Type is the kind of the action.`,
	},
	"moderation_log.userId": {
		Table:  "moderation_log",
		Column: "userId",
		Doc:    `UserID is the identifier of the moderator that made the action.`,
	},
	"muting.expiresAt": {
		Table:  "muting",
		Column: "expiresAt",
		Doc: `ExpiresAt is the moment the mute ends. It is nil when the mute lasts
as long as the account lives.`,
	},
	"muting.id": {
		Table:  "muting",
		Column: "id",
		Doc:    `ID is the identifier of the relation.`,
	},
	"muting.muteeId": {
		Table:  "muting",
		Column: "muteeId",
		Doc:    `MuteeID is the identifier of the muted account.`,
	},
	"muting.muterId": {
		Table:  "muting",
		Column: "muterId",
		Doc:    `MuterID is the identifier of the account that mutes.`,
	},
	"notification_read_state.notificationId": {
		Table:  "notification_read_state",
		Column: "notificationId",
		Doc:    `NotificationID is the notification the account read last.`,
	},
	"notification_read_state.userId": {
		Table:  "notification_read_state",
		Column: "userId",
		Doc:    `UserID is the account the read state belongs to.`,
	},
	"notification_timeline.data": {
		Table:  "notification_timeline",
		Column: "data",
		Doc:    `Data is the notification, kept as the JSON of the shape the port reads.`,
	},
	"notification_timeline.id": {
		Table:  "notification_timeline",
		Column: "id",
		Doc:    `ID is the identifier of the notification. It is an AID, so it holds the moment it was made.`,
	},
	"notification_timeline.userId": {
		Table:  "notification_timeline",
		Column: "userId",
		Doc:    `UserID is the account the notification belongs to.`,
	},
	"note.id": {
		Table:  "note",
		Column: "id",
		Doc:    `ID is the identifier of the note. It is an AID, so it holds the moment the note was made.`,
	},
	"note.mentions": {
		Table:  "note",
		Column: "mentions",
		Doc:    `Mentions are the accounts the note names.`,
	},
	"note.renoteUserId": {
		Table:  "note",
		Column: "renoteUserId",
		Doc:    `RenoteUserID is the account whose note this note renotes.`,
	},
	"note.replyUserId": {
		Table:  "note",
		Column: "replyUserId",
		Doc:    `ReplyUserID is the account the note replies to.`,
	},
	"note.userId": {
		Table:  "note",
		Column: "userId",
		Doc:    `UserID is the account that wrote the note.`,
	},
	"note.visibility": {
		Table:  "note",
		Column: "visibility",
		Doc:    `Visibility tells who may see the note.`,
	},
	"note.visibleUserIds": {
		Table:  "note",
		Column: "visibleUserIds",
		Doc:    `VisibleUserIDs are the accounts the note is shown to alone.`,
	},
	"note_reaction.id": {
		Table:  "note_reaction",
		Column: "id",
		Doc:    `ID is the identifier of the reaction. It is an AID, so it holds the moment the reaction was given.`,
	},
	"note_reaction.noteId": {
		Table:  "note_reaction",
		Column: "noteId",
		Doc:    `NoteID is the note the reaction was given to.`,
	},
	"note_reaction.reaction": {
		Table:  "note_reaction",
		Column: "reaction",
		Doc:    `Reaction is the reaction itself, the name of an emoji of the instance.`,
	},
	"note_reaction.userId": {
		Table:  "note_reaction",
		Column: "userId",
		Doc:    `UserID is the account that gave the reaction.`,
	},
	"note.attachedFileTypes": {
		Table:  "note",
		Column: "attachedFileTypes",
		Doc:    `AttachedFileTypes are the kinds of the files the note holds.`,
	},
	"note.channelId": {
		Table:  "note",
		Column: "channelId",
		Doc:    `ChannelID is the channel the note belongs to.`,
	},
	"note.cw": {
		Table:  "note",
		Column: "cw",
		Doc:    `CW is the warning of the note, which hides the text of it.`,
	},
	"note.emojis": {
		Table:  "note",
		Column: "emojis",
		Doc:    `Emojis are the names of the reactions the note holds.`,
	},
	"note.fileIds": {
		Table:  "note",
		Column: "fileIds",
		Doc:    `FileIDs are the files the note holds.`,
	},
	"note.hasPoll": {
		Table:  "note",
		Column: "hasPoll",
		Doc:    `HasPoll tells whether the note holds a poll.`,
	},
	"note.localOnly": {
		Table:  "note",
		Column: "localOnly",
		Doc:    `LocalOnly tells whether the note is shown only on this instance.`,
	},
	"note.name": {
		Table:  "note",
		Column: "name",
		Doc:    `Name is the name of the files the note holds, when the note holds files alone.`,
	},
	"note.reactionAcceptance": {
		Table:  "note",
		Column: "reactionAcceptance",
		Doc:    `ReactionAcceptance tells which reactions the note takes.`,
	},
	"note.reactionAndUserPairCache": {
		Table:  "note",
		Column: "reactionAndUserPairCache",
		Doc:    `ReactionAndUserPairCache holds the pairs of a reaction and an account, for the notes that take few reactions.`,
	},
	"note.reactions": {
		Table:  "note",
		Column: "reactions",
		Doc:    `Reactions are the reactions the note holds, with the number of each of them.`,
	},
	"note.renoteChannelId": {
		Table:  "note",
		Column: "renoteChannelId",
		Doc:    `RenoteChannelID is the channel the renote belongs to.`,
	},
	"note.renoteCount": {
		Table:  "note",
		Column: "renoteCount",
		Doc:    `RenoteCount is the number of the renotes of the note.`,
	},
	"note.renoteId": {
		Table:  "note",
		Column: "renoteId",
		Doc:    `RenoteID is the note the note renotes.`,
	},
	"note.repliesCount": {
		Table:  "note",
		Column: "repliesCount",
		Doc:    `RepliesCount is the number of the replies of the note.`,
	},
	"note.replyId": {
		Table:  "note",
		Column: "replyId",
		Doc:    `ReplyID is the note the note replies to.`,
	},
	"note.pageCount": {Table: "note", Column: "pageCount", Doc: "The number of the pages the note links to."},
	"note.tags": {
		Table:  "note",
		Column: "tags",
		Doc:    `Tags are the words the note is found by.`,
	},
	"note.text": {
		Table:  "note",
		Column: "text",
		Doc:    `Text is the text of the note.`,
	},
	"note.threadId": {
		Table:  "note",
		Column: "threadId",
		Doc:    `ThreadID is the thread the note belongs to.`,
	},
	"user.isDeleted": {
		Table:  "user",
		Column: "isDeleted",
		Doc:    `IsDeleted tells whether the account is deleted and waits for the queue of the database to take it away.`,
	},
	"note.mentionedRemoteUsers": {
		Table:  "note",
		Column: "mentionedRemoteUsers",
		Doc: `MentionedRemoteUsers holds the mentions of the accounts of the other
instances, serialised as a JSON text.

The rules are the ones of the upstream MiNote.mentionedRemoteUsers,
which the upstream backend parses with JSON.parse.

Source: packages/backend/src/models/Note.ts:180`,
	},
	"note.renoteUserHost": {
		Table:  "note",
		Column: "renoteUserHost",
		Doc: `RenoteUserHost is the instance the author of the renoted note lives on.

The rules are the ones of the upstream MiNote.renoteUserHost.

Source: packages/backend/src/models/Note.ts:249`,
	},
	"note.replyUserHost": {
		Table:  "note",
		Column: "replyUserHost",
		Doc: `ReplyUserHost is the instance the author of the replied note lives on.

The rules are the ones of the upstream MiNote.replyUserHost.

Source: packages/backend/src/models/Note.ts:236`,
	},
	"note.clippedCount": {
		Table:  "note",
		Column: "clippedCount",
		Doc: `ClippedCount is the number of the clips that hold the note.

The column is kept beside the clips rather than counted from clip_note on
every read, because a timeline reads the count of every note of a page.
The port raises it in the service that adds a note to a clip and lowers it
in the service that takes one out, and it never lowers it below zero.

The column was dropped with the clips
(migrations/0037) and came back with them (migrations/0055), so an
installation that was restored starts every note at zero and the count of a
note of a clip that was made before the restore is short by the notes that
were clipped then.

Source: packages/backend/src/models/Note.ts:112`,
	},
	"note.isClosed": {
		Table:  "note",
		Column: "isClosed",
		Doc:    `IsClosed says whether the thread takes no new reply. The flag is kept on the root note of a channel thread.`,
	},
	"note.acceptedAnswerId": {
		Table:  "note",
		Column: "acceptedAnswerId",
		Doc:    `AcceptedAnswerID names the reply the author of a channel question chose as the answer, and it is null when no answer was chosen. The reply keeps its place in the thread.`,
	},
	"note.updatedAt": {
		Table:  "note",
		Column: "updatedAt",
		Doc: `UpdatedAt is the moment the note was edited, and it is null when the
note was never edited.

The upstream backend held the column while it edited notes, and it
dropped it with the feature
(packages/backend/migration/1696388600237-revert-note-edit.js).`,
	},
	"note.uri": {
		Table:  "note",
		Column: "uri",
		Doc: `URI is the ActivityPub identifier of a remote note.

The rules are the ones of the upstream MiNote.uri, which the upstream
backend looks the note up by.

Source: packages/backend/src/models/Note.ts:143`,
	},
	"note.url": {
		Table:  "note",
		Column: "url",
		Doc: `URL is the address a remote note is read at.

The rules are the ones of the upstream MiNote.url, which the upstream
backend publishes instead of the identifier.

Source: packages/backend/src/models/Note.ts:150`,
	},
	"note.userHost": {
		Table:  "note",
		Column: "userHost",
		Doc: `UserHost is the instance the author of the note lives on. A null value
means that the author lives on this instance.

The rules are the ones of the upstream MiNote.userHost, which the
upstream backend keeps beside the note so that a query may filter on
the host without joining the user table.

Source: packages/backend/src/models/Note.ts:223`,
	},
	"note_draft.channelId": {
		Table:  "note_draft",
		Column: "channelId",
		Doc:    `ChannelID is the channel the note of the draft belongs to.`,
	},
	"note_draft.cw": {
		Table:  "note_draft",
		Column: "cw",
		Doc:    `CW is the content warning of the draft.`,
	},
	"note_draft.fileIds": {
		Table:  "note_draft",
		Column: "fileIds",
		Doc:    `FileIDs are the files of the drive that the note of the draft shows.`,
	},
	"note_draft.hasPoll": {
		Table:  "note_draft",
		Column: "hasPoll",
		Doc:    `HasPoll reports whether the note of the draft holds a poll.`,
	},
	"note_draft.hashtag": {
		Table:  "note_draft",
		Column: "hashtag",
		Doc:    `Hashtag is the hashtag of the note of the draft.`,
	},
	"note_draft.id": {
		Table:  "note_draft",
		Column: "id",
		Doc: `ID is the identifier of the draft. It is an AID, so it holds the moment
the draft was made.`,
	},
	"note_draft.isActuallyScheduled": {
		Table:  "note_draft",
		Column: "isActuallyScheduled",
		Doc: `IsActuallyScheduled reports whether the note of the draft is sent at the
moment it names.`,
	},
	"note_draft.localOnly": {
		Table:  "note_draft",
		Column: "localOnly",
		Doc:    `LocalOnly keeps the note of the draft on this instance.`,
	},
	"note_draft.pollChoices": {
		Table:  "note_draft",
		Column: "pollChoices",
		Doc:    `PollChoices are the answers of the poll of the draft.`,
	},
	"note_draft.pollExpiredAfter": {
		Table:  "note_draft",
		Column: "pollExpiredAfter",
		Doc: `PollExpiredAfter is the number of milliseconds the poll of the draft
runs.`,
	},
	"note_draft.pollExpiresAt": {
		Table:  "note_draft",
		Column: "pollExpiresAt",
		Doc:    `PollExpiresAt is the moment the poll of the draft ends at.`,
	},
	"note_draft.pollMultiple": {
		Table:  "note_draft",
		Column: "pollMultiple",
		Doc: `PollMultiple reports whether the poll of the draft takes more than one
answer.`,
	},
	"note_draft.reactionAcceptance": {
		Table:  "note_draft",
		Column: "reactionAcceptance",
		Doc:    `ReactionAcceptance limits the reactions the note of the draft accepts.`,
	},
	"note_draft.renoteId": {
		Table:  "note_draft",
		Column: "renoteId",
		Doc:    `RenoteID is the note the draft renotes.`,
	},
	"note_draft.replyId": {
		Table:  "note_draft",
		Column: "replyId",
		Doc:    `ReplyID is the note the draft replies to.`,
	},
	"note_draft.scheduledAt": {
		Table:  "note_draft",
		Column: "scheduledAt",
		Doc:    `ScheduledAt is the moment the note of the draft is sent at.`,
	},
	"note_draft.text": {
		Table:  "note_draft",
		Column: "text",
		Doc:    `Text is the body of the draft.`,
	},
	"note_draft.userId": {
		Table:  "note_draft",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that owns the draft.`,
	},
	"note_draft.visibility": {
		Table:  "note_draft",
		Column: "visibility",
		Doc: `Visibility tells who may see the note of the draft.

It holds "public", "home", "followers" or "specified".`,
	},
	"note_draft.visibleUserIds": {
		Table:  "note_draft",
		Column: "visibleUserIds",
		Doc: `VisibleUserIDs are the accounts that may see the note of the draft when
it is only visible to some of them.`,
	},
	"note_edit.cw": {
		Table:  "note_edit",
		Column: "cw",
		Doc:    `CW is the content warning of the note at that moment.`,
	},
	"note_edit.fileIds": {
		Table:  "note_edit",
		Column: "fileIds",
		Doc:    `FileIDs are the files of the note at that moment.`,
	},
	"note_edit.id": {
		Table:  "note_edit",
		Column: "id",
		Doc: `ID is the identifier of the version. It is an AID, so it holds the
moment the version was written.`,
	},
	"note_edit.noteId": {
		Table:  "note_edit",
		Column: "noteId",
		Doc:    `NoteID is the note the version belongs to.`,
	},
	"note_edit.text": {
		Table:  "note_edit",
		Column: "text",
		Doc:    `Text is the body of the note at that moment.`,
	},
	"note_edit.updatedAt": {
		Table:  "note_edit",
		Column: "updatedAt",
		Doc: `UpdatedAt is the moment the version was the body of the note: the
moment of the edit that replaced it, or the moment the note was made
for the first version.`,
	},
	"note_favorite.id": {
		Table:  "note_favorite",
		Column: "id",
		Doc:    `ID is the identifier of the favorite.`,
	},
	"note_favorite.noteId": {
		Table:  "note_favorite",
		Column: "noteId",
		Doc:    `NoteID is the note that was marked as a favorite.`,
	},
	"note_favorite.userId": {
		Table:  "note_favorite",
		Column: "userId",
		Doc:    `UserID is the account that marked the note as a favorite.`,
	},
	"note_thread_muting.id": {
		Table:  "note_thread_muting",
		Column: "id",
		Doc:    `ID is the identifier of the mute of the thread.`,
	},
	"note_thread_muting.threadId": {
		Table:  "note_thread_muting",
		Column: "threadId",
		Doc:    `ThreadID is the thread that was muted.`,
	},
	"note_thread_muting.userId": {
		Table:  "note_thread_muting",
		Column: "userId",
		Doc:    `UserID is the account that muted the thread.`,
	},
	"promo_note.expiresAt": {
		Table:  "promo_note",
		Column: "expiresAt",
		Doc:    `ExpiresAt is the moment the promotion of the note ends.`,
	},
	"promo_note.noteId": {
		Table:  "promo_note",
		Column: "noteId",
		Doc:    `NoteID is the note that was promoted.`,
	},
	"promo_note.userId": {
		Table:  "promo_note",
		Column: "userId",
		Doc: `UserID is the account that promoted the note.

The upstream backend keeps the field beside the note rather than reading it
of the note, so that the promotion is read without a join.`,
	},
	"poll.userHost": {
		Table:  "poll",
		Column: "userHost",
		Doc: `UserHost is the instance the author of the note the poll belongs to
lives on. A null value means that the author lives on this instance.

The rules are the ones of the upstream MiPoll.userHost, which the
upstream backend keeps beside the poll so that a query may filter on
the host without joining the user table.

Source: packages/backend/src/models/Poll.ts:61`,
	},
	"registration_ticket.code": {
		Table:  "registration_ticket",
		Column: "code",
		Doc:    `Code is the code of the ticket, which is what a client sends.`,
	},
	"registration_ticket.createdById": {
		Table:  "registration_ticket",
		Column: "createdById",
		Doc:    `CreatedByID is the identifier of the account that made the ticket.`,
	},
	"registration_ticket.expiresAt": {
		Table:  "registration_ticket",
		Column: "expiresAt",
		Doc:    `ExpiresAt is the moment the ticket stops working at.`,
	},
	"registration_ticket.id": {
		Table:  "registration_ticket",
		Column: "id",
		Doc: `ID is the identifier of the ticket. It is an AID, so it holds the
moment the ticket was made.`,
	},
	"registration_ticket.pendingUserId": {
		Table:  "registration_ticket",
		Column: "pendingUserId",
		Doc: `PendingUserID is the identifier of the account that is about to use the
ticket.`,
	},
	"registration_ticket.usedAt": {
		Table:  "registration_ticket",
		Column: "usedAt",
		Doc:    `UsedAt is the moment the ticket was used at.`,
	},
	"registration_ticket.usedById": {
		Table:  "registration_ticket",
		Column: "usedById",
		Doc:    `UsedByID is the identifier of the account that used the ticket.`,
	},
	"registry_item.domain": {
		Table:  "registry_item",
		Column: "domain",
		Doc: `Domain names the application the item belongs to. It is nil for the
items of the instance itself.`,
	},
	"registry_item.id": {
		Table:  "registry_item",
		Column: "id",
		Doc:    `ID is the identifier of the item.`,
	},
	"registry_item.key": {
		Table:  "registry_item",
		Column: "key",
		Doc:    `Key is the name of the item.`,
	},
	"registry_item.scope": {
		Table:  "registry_item",
		Column: "scope",
		Doc:    "Scope holds the parts of the path of the item, for example\n`[\"client\", \"theme\"]`.",
	},
	"registry_item.updatedAt": {
		Table:  "registry_item",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the item was written the last time.`,
	},
	"registry_item.userId": {
		Table:  "registry_item",
		Column: "userId",
		Doc:    `UserID is the identifier of the owner of the item.`,
	},
	"registry_item.value": {
		Table:  "registry_item",
		Column: "value",
		Doc:    `Value is the value of the item, stored as JSON.`,
	},
	"renote_muting.id": {
		Table:  "renote_muting",
		Column: "id",
		Doc:    `ID is the identifier of the relation.`,
	},
	"renote_muting.muteeId": {
		Table:  "renote_muting",
		Column: "muteeId",
		Doc:    `MuteeID is the identifier of the muted account.`,
	},
	"renote_muting.muterId": {
		Table:  "renote_muting",
		Column: "muterId",
		Doc:    `MuterID is the identifier of the account that mutes.`,
	},
	"role.asBadge": {
		Table:  "role",
		Column: "asBadge",
		Doc:    `AsBadge reports whether the role is shown as a badge.`,
	},
	"role.canEditMembersByModerator": {
		Table:  "role",
		Column: "canEditMembersByModerator",
		Doc: `CanEditMembersByModerator reports whether a moderator may change the
accounts of the role.`,
	},
	"role.color": {
		Table:  "role",
		Column: "color",
		Doc:    `Color is the colour of the badge of the role.`,
	},
	"role.condFormula": {
		Table:  "role",
		Column: "condFormula",
		Doc:    `CondFormula holds the condition of a conditional role.`,
	},
	"role.description": {
		Table:  "role",
		Column: "description",
		Doc:    `Description describes the role.`,
	},
	"role.displayOrder": {
		Table:  "role",
		Column: "displayOrder",
		Doc: `DisplayOrder orders the roles, the larger the value the earlier the
role is shown.`,
	},
	"role.iconUrl": {
		Table:  "role",
		Column: "iconUrl",
		Doc:    `IconURL is the icon of the badge of the role.`,
	},
	"role.id": {
		Table:  "role",
		Column: "id",
		Doc:    `ID is the identifier of the role.`,
	},
	"role.isAdministrator": {
		Table:  "role",
		Column: "isAdministrator",
		Doc: `IsAdministrator reports whether the role grants the administrator
privilege.`,
	},
	"role.isExplorable": {
		Table:  "role",
		Column: "isExplorable",
		Doc:    `IsExplorable reports whether the accounts of the role may be looked up.`,
	},
	"role.isModerator": {
		Table:  "role",
		Column: "isModerator",
		Doc:    `IsModerator reports whether the role grants the moderator privilege.`,
	},
	"role.isPublic": {
		Table:  "role",
		Column: "isPublic",
		Doc:    `IsPublic reports whether every user may see the role.`,
	},
	"role.lastUsedAt": {
		Table:  "role",
		Column: "lastUsedAt",
		Doc:    `LastUsedAt is the moment the role was used the last time.`,
	},
	"role.name": {
		Table:  "role",
		Column: "name",
		Doc:    `Name is the display name of the role.`,
	},
	"role.policies": {
		Table:  "role",
		Column: "policies",
		Doc:    `Policies holds the policies the role overrides.`,
	},
	"role.preserveAssignmentOnMoveAccount": {
		Table:  "role",
		Column: "preserveAssignmentOnMoveAccount",
		Doc: `PreserveAssignmentOnMoveAccount reports whether the accounts of the
role keep the role when they move.`,
	},
	"role.target": {
		Table:  "role",
		Column: "target",
		Doc:    "Target is `manual` for a role that is assigned by hand and\n`conditional` for a role that is assigned by a condition.",
	},
	"role.updatedAt": {
		Table:  "role",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the role changed.`,
	},
	"studio_collection.created_at":  {Table: "studio_collection", Column: "created_at", Doc: "When the volume was created."},
	"studio_collection.description": {Table: "studio_collection", Column: "description", Doc: "The optional volume description, empty when unset."},
	"studio_collection.id":          {Table: "studio_collection", Column: "id", Doc: "The stable identifier of the volume."},
	"studio_collection.kind":        {Table: "studio_collection", Column: "kind", Doc: "The collection type, currently volume."},
	"studio_collection.owner_id":    {Table: "studio_collection", Column: "owner_id", Doc: "The owner shared with the containing project."},
	"studio_collection.position":    {Table: "studio_collection", Column: "position", Doc: "The positive sparse ordering position within the project."},
	"studio_collection.project_id":  {Table: "studio_collection", Column: "project_id", Doc: "The novel project that contains this volume."},
	"studio_collection.title":       {Table: "studio_collection", Column: "title", Doc: "The volume title."},
	"studio_collection.updated_at":  {Table: "studio_collection", Column: "updated_at", Doc: "When the volume was last changed."},

	"studio_collection_entry.collection_id": {Table: "studio_collection_entry", Column: "collection_id", Doc: "The volume that contains the document."},
	"studio_collection_entry.content_id":    {Table: "studio_collection_entry", Column: "content_id", Doc: "The Studio document assigned to this volume."},
	"studio_collection_entry.created_at":    {Table: "studio_collection_entry", Column: "created_at", Doc: "When the document was attached."},
	"studio_collection_entry.owner_id":      {Table: "studio_collection_entry", Column: "owner_id", Doc: "The owner shared by the project, volume and document."},
	"studio_collection_entry.position":      {Table: "studio_collection_entry", Column: "position", Doc: "The positive sparse ordering position within the volume."},
	"studio_collection_entry.project_id":    {Table: "studio_collection_entry", Column: "project_id", Doc: "The project shared with the containing volume."},

	"studio_organization_request.created_at":   {Table: "studio_organization_request", Column: "created_at", Doc: "When the request key was claimed."},
	"studio_organization_request.operation":    {Table: "studio_organization_request", Column: "operation", Doc: "The organization operation that scopes the request identifier."},
	"studio_organization_request.owner_id":     {Table: "studio_organization_request", Column: "owner_id", Doc: "The author who owns the organization request."},
	"studio_organization_request.request_hash": {Table: "studio_organization_request", Column: "request_hash", Doc: "The 32-byte digest of the canonical input."},
	"studio_organization_request.request_id":   {Table: "studio_organization_request", Column: "request_id", Doc: "The client request identifier within this author and operation."},
	"studio_organization_request.response":     {Table: "studio_organization_request", Column: "response", Doc: "The write receipt for idempotent replay, null until completed."},

	"studio_project.created_at":           {Table: "studio_project", Column: "created_at", Doc: "When the project was created."},
	"studio_project.deleted_at":           {Table: "studio_project", Column: "deleted_at", Doc: "When the project was logically deleted, null while active."},
	"studio_project.description":          {Table: "studio_project", Column: "description", Doc: "The optional project description, empty when unset."},
	"studio_project.id":                   {Table: "studio_project", Column: "id", Doc: "The stable identifier of the Studio project."},
	"studio_project.kind":                 {Table: "studio_project", Column: "kind", Doc: "The project type, currently novel."},
	"studio_project.organization_version": {Table: "studio_project", Column: "organization_version", Doc: "The optimistic concurrency version of the project organization."},
	"studio_project.owner_id":             {Table: "studio_project", Column: "owner_id", Doc: "The account that owns the project."},
	"studio_project.public_index_version": {Table: "studio_project", Column: "public_index_version", Doc: "The version reserved for the public chapter index."},
	"studio_project.serial_state":         {Table: "studio_project", Column: "serial_state", Doc: "The serial status, ongoing or completed."},
	"studio_project.status":               {Table: "studio_project", Column: "status", Doc: "The project visibility state, draft, public or withdrawn."},
	"studio_project.title":                {Table: "studio_project", Column: "title", Doc: "The project title."},
	"studio_project.updated_at":           {Table: "studio_project", Column: "updated_at", Doc: "When the project was last changed."},

	"studio_content.active_publication_id": {Table: "studio_content", Column: "active_publication_id", Doc: "The currently visible publication, or null after withdrawal."},
	"studio_content.deleted_at":            {Table: "studio_content", Column: "deleted_at", Doc: "When the content was logically deleted."},
	"studio_content.draft_revision_id":     {Table: "studio_content", Column: "draft_revision_id", Doc: "The current private draft revision."},
	"studio_content.id":                    {Table: "studio_content", Column: "id", Doc: "The stable identifier of the Studio content."},
	"studio_content.kind":                  {Table: "studio_content", Column: "kind", Doc: "The type of payload owned by the content."},
	"studio_content.owner_id":              {Table: "studio_content", Column: "owner_id", Doc: "The local account that owns the content."},
	"studio_content.updated_at":            {Table: "studio_content", Column: "updated_at", Doc: "The last change to the workspace."},
	"studio_content.version":               {Table: "studio_content", Column: "version", Doc: "The optimistic concurrency version of the workspace."},
	"studio_document.body":                 {Table: "studio_document", Column: "body", Doc: "The immutable plain text of the revision."},
	"studio_document.body_format":          {Table: "studio_document", Column: "body_format", Doc: "The format used to interpret the document body."},
	"studio_document.revision_id":          {Table: "studio_document", Column: "revision_id", Doc: "The revision that owns this document payload."},
	"studio_publication.audience":          {Table: "studio_publication", Column: "audience", Doc: "The audience recorded at publication."},
	"studio_publication.content_id":        {Table: "studio_publication", Column: "content_id", Doc: "The content whose revision was published."},
	"studio_publication.id":                {Table: "studio_publication", Column: "id", Doc: "The immutable identity of this publication."},
	"studio_publication.published_at":      {Table: "studio_publication", Column: "published_at", Doc: "When the snapshot was published."},
	"studio_publication.revision_id":       {Table: "studio_publication", Column: "revision_id", Doc: "The immutable revision published to the audience."},
	"studio_revision.content_id":           {Table: "studio_revision", Column: "content_id", Doc: "The content that owns the revision."},
	"studio_revision.id":                   {Table: "studio_revision", Column: "id", Doc: "The identity of the immutable revision."},
	"studio_revision.revision_no":          {Table: "studio_revision", Column: "revision_no", Doc: "The workspace version when this revision was created."},
	"studio_revision.summary":              {Table: "studio_revision", Column: "summary", Doc: "The summary at this revision."},
	"studio_revision.title":                {Table: "studio_revision", Column: "title", Doc: "The title at this revision."},
	"studio_write_request.digest":          {Table: "studio_write_request", Column: "digest", Doc: "The SHA-256 digest of the canonical input."},
	"studio_write_request.operation":       {Table: "studio_write_request", Column: "operation", Doc: "The write operation that owns the idempotency key."},
	"studio_write_request.owner_id":        {Table: "studio_write_request", Column: "owner_id", Doc: "The author that owns the idempotency key."},
	"studio_write_request.request_id":      {Table: "studio_write_request", Column: "request_id", Doc: "The client request identifier within an author and operation."},
	"studio_write_request.result":          {Table: "studio_write_request", Column: "result", Doc: "The committed write receipt used for replay."},

	"sw_subscription.auth": {
		Table:  "sw_subscription",
		Column: "auth",
		Doc:    `Auth is the secret of the subscription.`,
	},
	"sw_subscription.endpoint": {
		Table:  "sw_subscription",
		Column: "endpoint",
		Doc:    `Endpoint is the address the notifications are sent to.`,
	},
	"sw_subscription.id": {
		Table:  "sw_subscription",
		Column: "id",
		Doc: `ID is the identifier of the subscription. It is an AID, so it holds the
moment the subscription was made.`,
	},
	"sw_subscription.publickey": {
		Table:  "sw_subscription",
		Column: "publickey",
		Doc:    `PublicKey is the public key of the subscription.`,
	},
	"sw_subscription.sendReadMessage": {
		Table:  "sw_subscription",
		Column: "sendReadMessage",
		Doc: `SendReadMessage tells whether the instance tells the account that it
read its notifications.`,
	},
	"sw_subscription.userId": {
		Table:  "sw_subscription",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that owns the subscription.`,
	},
	"system_webhook.id": {
		Table:  "system_webhook",
		Column: "id",
		Doc: `ID is the identifier of the webhook. It is an AID, so it holds the moment
the webhook was made.`,
	},
	"system_webhook.isActive": {
		Table:  "system_webhook",
		Column: "isActive",
		Doc:    `IsActive reports whether the webhook is used.`,
	},
	"system_webhook.latestSentAt": {
		Table:  "system_webhook",
		Column: "latestSentAt",
		Doc:    `LatestSentAt is the moment the last event was sent at.`,
	},
	"system_webhook.latestStatus": {
		Table:  "system_webhook",
		Column: "latestStatus",
		Doc:    `LatestStatus is the status of the answer of the last event.`,
	},
	"system_webhook.name": {
		Table:  "system_webhook",
		Column: "name",
		Doc:    `Name is the name of the webhook.`,
	},
	"system_webhook.on": {
		Table:  "system_webhook",
		Column: "on",
		Doc:    `On holds the events the webhook listens to.`,
	},
	"system_webhook.secret": {
		Table:  "system_webhook",
		Column: "secret",
		Doc:    `Secret is the value that proves that the event comes from the instance.`,
	},
	"system_webhook.updatedAt": {
		Table:  "system_webhook",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the webhook was changed at.`,
	},
	"system_webhook.url": {
		Table:  "system_webhook",
		Column: "url",
		Doc:    `URL is the address the events are sent to.`,
	},
	"user.featured": {
		Table:  "user",
		Column: "featured",
		Doc: `Featured is the ActivityPub collection of the featured notes of a remote
account.

The rules are the ones of the upstream MiUser.featured, which the
collection of the featured notes of the instance is built from.

Source: packages/backend/src/models/User.ts:267`,
	},
	"user.followersUri": {
		Table:  "user",
		Column: "followersUri",
		Doc: `FollowersURI is the ActivityPub collection of the followers of a remote
account.

The rules are the ones of the upstream MiUser.followersUri, which the
collection of the followers of the instance is built from.

Source: packages/backend/src/models/User.ts:279`,
	},
	"user.host": {
		Table:  "user",
		Column: "host",
		Doc: `Host is the instance the account lives on. A null value means that the
account lives on this instance.

The rules are the ones of the upstream MiUser.host, which the upstream
backend reads to tell a local account from a remote one.

Source: packages/backend/src/models/User.ts:248`,
	},
	"user.inbox": {
		Table:  "user",
		Column: "inbox",
		Doc: `Inbox is the ActivityPub inbox of a remote account.

The rules are the ones of the upstream MiUser.inbox, which the delivery
queue sends the activities of the instance to.

Source: packages/backend/src/models/User.ts:255`,
	},
	"user.lastFetchedAt": {
		Table:  "user",
		Column: "lastFetchedAt",
		Doc: `LastFetchedAt is the moment the metadata of a remote account was read
the last time.

The rules are the ones of the upstream MiUser.lastFetchedAt, which the
cleaner of the remote notes uses to tell the stale accounts from the
fresh ones.

Source: packages/backend/src/models/User.ts:26`,
	},
	"user.sharedInbox": {
		Table:  "user",
		Column: "sharedInbox",
		Doc: `SharedInbox is the ActivityPub shared inbox of a remote account.

The rules are the ones of the upstream MiUser.sharedInbox, which the
delivery queue prefers over the inbox of the account.

Source: packages/backend/src/models/User.ts:262`,
	},
	"user.uri": {
		Table:  "user",
		Column: "uri",
		Doc: `URI is the ActivityPub identifier of a remote account.

The rules are the ones of the upstream MiUser.uri, which is the address
the account is known by.

Source: packages/backend/src/models/User.ts:273`,
	},
	"user_list.id": {
		Table:  "user_list",
		Column: "id",
		Doc:    `ID is the identifier of the list.`,
	},
	"user_list.isPublic": {
		Table:  "user_list",
		Column: "isPublic",
		Doc:    `IsPublic reports whether every user may see the list.`,
	},
	"user_list.name": {
		Table:  "user_list",
		Column: "name",
		Doc:    `Name is the name of the list.`,
	},
	"user_list.userId": {
		Table:  "user_list",
		Column: "userId",
		Doc:    `UserID is the identifier of the owner of the list.`,
	},
	"user_list_favorite.id": {
		Table:  "user_list_favorite",
		Column: "id",
		Doc:    `ID is the identifier of the favorite.`,
	},
	"user_list_favorite.userId": {
		Table:  "user_list_favorite",
		Column: "userId",
		Doc:    `UserID is the identifier of the account of the favorite.`,
	},
	"user_list_favorite.userListId": {
		Table:  "user_list_favorite",
		Column: "userListId",
		Doc:    `UserListID is the identifier of the list of the favorite.`,
	},
	"user_security_key.counter": {
		Table:  "user_security_key",
		Column: "counter",
		Doc: `Counter is the number of the signatures the credential has given.

The upstream backend writes the counter back after every use of the
credential, and a signature that repeats a counter is a sign of a copy of
the credential.`,
	},
	"user_security_key.credentialBackedUp": {
		Table:  "user_security_key",
		Column: "credentialBackedUp",
		Doc:    `CredentialBackedUp tells whether the credential is kept in a place that backs it up.`,
	},
	"user_security_key.credentialDeviceType": {
		Table:  "user_security_key",
		Column: "credentialDeviceType",
		Doc:    `CredentialDeviceType is the kind of the device the credential lives in.`,
	},
	"user_security_key.id": {
		Table:  "user_security_key",
		Column: "id",
		Doc:    `ID is the identifier of the credential, which the browser sent.`,
	},
	"user_security_key.lastUsed": {
		Table:  "user_security_key",
		Column: "lastUsed",
		Doc:    `LastUsed is the moment the credential was used the last time.`,
	},
	"user_security_key.name": {
		Table:  "user_security_key",
		Column: "name",
		Doc:    `Name is the name the account gave to the credential.`,
	},
	"user_security_key.publicKey": {
		Table:  "user_security_key",
		Column: "publicKey",
		Doc: `PublicKey is the public key of the credential, in the form of COSE.

The upstream backend keeps the keys of the credentials that were made
before the WebAuthn of the browser was in the form of a curve without its
head in the form of a curve, and it turns them into the form of COSE when
it reads them.`,
	},
	"user_security_key.transports": {
		Table:  "user_security_key",
		Column: "transports",
		Doc:    `Transports name the ways the credential is reached.`,
	},
	"user_security_key.userId": {
		Table:  "user_security_key",
		Column: "userId",
		Doc:    `UserID is the account the credential belongs to.`,
	},
	"user_pending_approval.email": {
		Table:  "user_pending_approval",
		Column: "email",
		Doc:    `Email is the address the signup asks to reach the account at.`,
	},
	"user_pending_approval.id": {
		Table:  "user_pending_approval",
		Column: "id",
		Doc:    `ID is the identifier of the signup that waits.`,
	},
	"user_pending_approval.password": {
		Table:  "user_pending_approval",
		Column: "password",
		Doc: `Password is the hash of the password of the signup.

The signup that waits holds the hash of the password of the account it
asks for, so that a moderator who answers it may make the account without
asking for the password again.`,
	},
	"user_pending_approval.reason": {
		Table:  "user_pending_approval",
		Column: "reason",
		Doc:    `Reason is the text the signup gives for its own name.`,
	},
	"user_pending_approval.username": {
		Table:  "user_pending_approval",
		Column: "username",
		Doc: `Username is the name the signup asks for.

The name belongs to the signup until a moderator answers it, and the name
of the instance is unique whatever the case of it.`,
	},
	"user.id": {
		Table:  "user",
		Column: "id",
		Doc:    `ID is the identifier of the account. It is an AID, so it holds the moment the account was made.`,
	},
	"user.alsoKnownAs": {
		Table:  "user",
		Column: "alsoKnownAs",
		Doc:    `AlsoKnownAs are the other names of the account.`,
	},
	"user.avatarBlurhash": {
		Table:  "user",
		Column: "avatarBlurhash",
		Doc:    `AvatarBlurhash is the blurhash of the picture of the avatar.`,
	},
	"user.avatarDecorations": {
		Table:  "user",
		Column: "avatarDecorations",
		Doc:    `AvatarDecorations are the decorations of the avatar of the account.`,
	},
	"user.avatarId": {
		Table:  "user",
		Column: "avatarId",
		Doc:    `AvatarID is the file of the picture of the avatar.`,
	},
	"user.avatarUrl": {
		Table:  "user",
		Column: "avatarUrl",
		Doc:    `AvatarUrl is the address of the picture of the avatar.`,
	},
	"user.bannerBlurhash": {
		Table:  "user",
		Column: "bannerBlurhash",
		Doc:    `BannerBlurhash is the blurhash of the picture of the banner.`,
	},
	"user.bannerId": {
		Table:  "user",
		Column: "bannerId",
		Doc:    `BannerID is the file of the picture of the banner.`,
	},
	"user.bannerUrl": {
		Table:  "user",
		Column: "bannerUrl",
		Doc:    `BannerUrl is the address of the picture of the banner.`,
	},
	"user.emojis": {
		Table:  "user",
		Column: "emojis",
		Doc:    `Emojis are the names of the reactions the account uses alone.`,
	},
	"user.followersCount": {
		Table:  "user",
		Column: "followersCount",
		Doc:    `FollowersCount is the number of the accounts that follow the account.`,
	},
	"user.followingCount": {
		Table:  "user",
		Column: "followingCount",
		Doc:    `FollowingCount is the number of the accounts the account follows.`,
	},
	"user.hideOnlineStatus": {
		Table:  "user",
		Column: "hideOnlineStatus",
		Doc:    `HideOnlineStatus tells whether the presence of the account is hidden.`,
	},
	"user.isCat": {
		Table:  "user",
		Column: "isCat",
		Doc:    `IsCat tells whether the account is a cat.`,
	},
	"user.isHibernated": {
		Table:  "user",
		Column: "isHibernated",
		Doc:    `IsHibernated tells whether the account sleeps and does not speak for long.`,
	},
	"user.lastActiveDate": {
		Table:  "user",
		Column: "lastActiveDate",
		Doc:    `LastActiveDate is the day the account was seen the last time.`,
	},
	"user.makeNotesFollowersOnlyBefore": {
		Table:  "user",
		Column: "makeNotesFollowersOnlyBefore",
		Doc:    `MakeNotesFollowersOnlyBefore is the day the notes of the account are shown to the accounts that follow it alone.`,
	},
	"user.makeNotesHiddenBefore": {
		Table:  "user",
		Column: "makeNotesHiddenBefore",
		Doc:    `MakeNotesHiddenBefore is the day the notes of the account are hidden.`,
	},
	"user.movedAt": {
		Table:  "user",
		Column: "movedAt",
		Doc:    `MovedAt is the moment the account was moved to another instance.`,
	},
	"user.movedToUri": {
		Table:  "user",
		Column: "movedToUri",
		Doc:    `MovedToUri is the address of the account on the instance it was moved to.`,
	},
	"user.notesCount": {
		Table:  "user",
		Column: "notesCount",
		Doc:    `NotesCount is the number of the notes of the account.`,
	},
	"user.requireSigninToViewContents": {
		Table:  "user",
		Column: "requireSigninToViewContents",
		Doc:    `RequireSigninToViewContents tells whether the contents of the account are shown to the accounts that are signed in alone.`,
	},
	"user.score": {
		Table:  "user",
		Column: "score",
		Doc:    `Score is the score of the account in the ranking of the instance.`,
	},
	"user.tags": {
		Table:  "user",
		Column: "tags",
		Doc:    `Tags are the words the profile of the account is found by.`,
	},
	"user.isSuspended": {
		Table:  "user",
		Column: "isSuspended",
		Doc:    `IsSuspended tells whether the account is suspended, which hides its notes from the others.`,
	},
	"user.isBot": {
		Table:  "user",
		Column: "isBot",
		Doc:    `IsBot tells whether the account acts as a bot.`,
	},
	"user.isExplorable": {
		Table:  "user",
		Column: "isExplorable",
		Doc:    `IsExplorable tells whether the account is found by a search.`,
	},
	"user.isLocked": {
		Table:  "user",
		Column: "isLocked",
		Doc:    `IsLocked tells whether the account may not follow anybody.`,
	},
	"user.name": {
		Table:  "user",
		Column: "name",
		Doc:    `Name is the name the account shows beside its own name.`,
	},
	"user.token": {
		Table:  "user",
		Column: "token",
		Doc:    `Token is the secret the account signs the requests of the instance with.`,
	},
	"user.updatedAt": {
		Table:  "user",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the account was written the last time.`,
	},
	"user.username": {
		Table:  "user",
		Column: "username",
		Doc:    `Username is the name of the account.`,
	},
	"user.usernameLower": {
		Table:  "user",
		Column: "usernameLower",
		Doc: `UsernameLower is the name of the account in lower case.

The name of an account is unique whatever the case of it, and the name in
lower case is what the uniqueness is checked against.`,
	},
	"user.chatScope": {Table: "user", Column: "chatScope", Doc: "Who may send a direct chat to the account: nobody, the accounts it follows, the accounts that follow it, the accounts it follows back, or every account."},
	"user_profile.autoAcceptFollowed": {
		Table:  "user_profile",
		Column: "autoAcceptFollowed",
		Doc:    `AutoAcceptFollowed tells whether the account accepts a follow without asking.`,
	},
	"user_profile.description": {
		Table:  "user_profile",
		Column: "description",
		Doc:    `Description is the description the account gives of itself.`,
	},
	"user_profile.password": {
		Table:  "user_profile",
		Column: "password",
		Doc: `Password is the hash of the password of the account.

A null value means that the account lives on another instance, and that the
hash of its password is not known here.`,
	},
	"user_profile.userId": {
		Table:  "user_profile",
		Column: "userId",
		Doc:    `UserID is the account the profile belongs to.`,
	},
	"oauth_state.binding": {
		Table:  "oauth_state",
		Column: "binding",
		Doc:    `Binding tells whether the state binds a service to an account rather than signs one in.`,
	},
	"oauth_state.createdAt": {
		Table:  "oauth_state",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the state was written down.`,
	},
	"oauth_state.id": {
		Table:  "oauth_state",
		Column: "id",
		Doc:    `ID is the state itself, which the service sends back with its answer.`,
	},
	"oauth_state.provider": {
		Table:  "oauth_state",
		Column: "provider",
		Doc:    `Provider is the service the state belongs to.`,
	},
	"oauth_state.userId": {
		Table:  "oauth_state",
		Column: "userId",
		Doc:    `UserID is the account the state belongs to, when the state signs one in.`,
	},
	"user_oauth.createdAt": {
		Table:  "user_oauth",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the mark of the service was written down.`,
	},
	"user_oauth.id": {
		Table:  "user_oauth",
		Column: "id",
		Doc:    `ID is the identifier of the mark of the service.`,
	},
	"user_oauth.provider": {
		Table:  "user_oauth",
		Column: "provider",
		Doc:    `Provider is the service the mark belongs to.`,
	},
	"user_oauth.providerUserId": {
		Table:  "user_oauth",
		Column: "providerUserId",
		Doc:    `ProviderUserID is the account of the service that the mark names.`,
	},
	"user_oauth.providerUsername": {
		Table:  "user_oauth",
		Column: "providerUsername",
		Doc:    `ProviderUsername is the name the service gives to the account of it.`,
	},
	"user_oauth.userId": {
		Table:  "user_oauth",
		Column: "userId",
		Doc:    `UserID is the account of the instance that holds the mark of the service.`,
	},
	"system_account.id": {
		Table:  "system_account",
		Column: "id",
		Doc:    `ID is the identifier of the row of the account of the system.`,
	},
	"system_account.type": {
		Table:  "system_account",
		Column: "type",
		Doc:    `Type is the kind of the account of the system.`,
	},
	"system_account.userId": {
		Table:  "system_account",
		Column: "userId",
		Doc:    `UserID is the account that acts as the account of the system.`,
	},
	"used_username.createdAt": {
		Table:  "used_username",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the name was taken.`,
	},
	"used_username.username": {
		Table:  "used_username",
		Column: "username",
		Doc: `Username is the name that was taken.

The name of an account is unique whatever the case of it, and the name
stays taken after the account is gone, so that no other account may take
it.`,
	},
	"user_keypair.privateKey": {
		Table:  "user_keypair",
		Column: "privateKey",
		Doc:    `PrivateKey is the private key of the account.`,
	},
	"user_keypair.publicKey": {
		Table:  "user_keypair",
		Column: "publicKey",
		Doc:    `PublicKey is the public key of the account.`,
	},
	"user_keypair.userId": {
		Table:  "user_keypair",
		Column: "userId",
		Doc:    `UserID is the account the key pair belongs to.`,
	},
	"user_list_membership.id": {
		Table:  "user_list_membership",
		Column: "id",
		Doc:    `ID is the identifier of the membership.`,
	},
	"user_list_membership.userId": {
		Table:  "user_list_membership",
		Column: "userId",
		Doc:    `UserID is the identifier of the account of the membership.`,
	},
	"user_list_membership.userListId": {
		Table:  "user_list_membership",
		Column: "userListId",
		Doc:    `UserListID is the identifier of the list of the membership.`,
	},
	"user_list_membership.userListUserId": {
		Table:  "user_list_membership",
		Column: "userListUserId",
		Doc:    `UserListUserID is the identifier of the owner of the list.`,
	},
	"user_list_membership.withReplies": {
		Table:  "user_list_membership",
		Column: "withReplies",
		Doc:    `WithReplies reports whether the replies of the account are wanted.`,
	},
	"user_profile.mutedInstances": {
		Table:  "user_profile",
		Column: "mutedInstances",
		Doc: `MutedInstances lists the instances the account muted.

The rules are the ones of the upstream MiUserProfile.mutedInstances,
which the notes of the muted instances are hidden from the account.

Source: packages/backend/src/models/UserProfile.ts:250`,
	},
	"user_profile.url": {
		Table:  "user_profile",
		Column: "url",
		Doc: `URL is the address of the profile of a remote account.

The rules are the ones of the upstream MiUserProfile.url, which only
the upstream ApPersonService writes.

Source: packages/backend/src/models/UserProfile.ts:76`,
	},
	"user_profile.userHost": {
		Table:  "user_profile",
		Column: "userHost",
		Doc: `UserHost is the instance the account lives on. A null value means that
the account lives on this instance.

The rules are the ones of the upstream MiUserProfile.userHost, which the
upstream backend keeps beside the account so that a query may filter on
the host without joining the user table.

Source: packages/backend/src/models/UserProfile.ts:293`,
	},
	"user_publickey.keyId": {
		Table:  "user_publickey",
		Column: "keyId",
		Doc:    `KeyID is the address of the public key.`,
	},
	"user_publickey.keyPem": {
		Table:  "user_publickey",
		Column: "keyPem",
		Doc:    `KeyPem is the public key in the PEM form.`,
	},
	"user_publickey.userId": {
		Table:  "user_publickey",
		Column: "userId",
		Doc:    `UserID is the account the public key belongs to.`,
	},
	"user_status.emoji": {
		Table:  "user_status",
		Column: "emoji",
		Doc: `Emoji is the emoji the status shows before its name. It is empty when
the account set no emoji.`,
	},
	"user_status.expiresAt": {
		Table:  "user_status",
		Column: "expiresAt",
		Doc: `ExpiresAt is the moment the status ends at. A null value means that the
status lasts until the account clears it.`,
	},
	"user_status.presence": {
		Table:  "user_status",
		Column: "presence",
		Doc: `Presence is the presence the account chose by hand.

It holds one of the Presence* constants.`,
	},
	"user_status.text": {
		Table:  "user_status",
		Column: "text",
		Doc: `Text is the short name of the status. It is empty when the account set
no name.`,
	},
	"user_status.updatedAt": {
		Table:  "user_status",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the status was written the last time.`,
	},
	"user_status.userId": {
		Table:  "user_status",
		Column: "userId",
		Doc:    `UserID is the identifier of the account the status belongs to.`,
	},
	"webhook.active": {
		Table:  "webhook",
		Column: "active",
		Doc:    `Active tells whether the events are sent to the webhook.`,
	},
	"webhook.id": {
		Table:  "webhook",
		Column: "id",
		Doc: `ID is the identifier of the webhook. It is an AID, so it holds the
moment the webhook was made.`,
	},
	"webhook.latestSentAt": {
		Table:  "webhook",
		Column: "latestSentAt",
		Doc:    `LatestSentAt is the moment of the last request the instance sent.`,
	},
	"webhook.latestStatus": {
		Table:  "webhook",
		Column: "latestStatus",
		Doc: `LatestStatus is the status of the answer of the last request the
instance sent.`,
	},
	"webhook.name": {
		Table:  "webhook",
		Column: "name",
		Doc:    `Name is the name of the webhook.`,
	},
	"webhook.on": {
		Table:  "webhook",
		Column: "on",
		Doc:    `On lists the events the webhook asks for.`,
	},
	"webhook.secret": {
		Table:  "webhook",
		Column: "secret",
		Doc:    `Secret is the secret the requests of the webhook are signed with.`,
	},
	"webhook.url": {
		Table:  "webhook",
		Column: "url",
		Doc:    `URL is the address the events are sent to.`,
	},
	"webhook.userId": {
		Table:  "webhook",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that owns the webhook.`,
	},
	"signin.headers": {
		Table:  "signin",
		Column: "headers",
		Doc:    `Headers are the headers of the request of the sign in.`,
	},
	"signin.id": {
		Table:  "signin",
		Column: "id",
		Doc: `ID is the identifier of the sign in. It is an AID, so it holds the
moment of the sign in.`,
	},
	"signin.ip": {
		Table:  "signin",
		Column: "ip",
		Doc:    `IP is the address the sign in came from.`,
	},
	"signin.success": {
		Table:  "signin",
		Column: "success",
		Doc:    `Success tells whether the sign in was good.`,
	},
	"signin.userId": {
		Table:  "signin",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that signed in.`,
	},
	"user_ip.id": {
		Table:  "user_ip",
		Column: "id",
		Doc:    `ID is the identifier of the row.`,
	},
	"user_ip.ip": {
		Table:  "user_ip",
		Column: "ip",
		Doc:    `IP is the address the account called the instance from.`,
	},
	"user_ip.userId": {
		Table:  "user_ip",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that called the instance.`,
	},
	"user_memo.id": {
		Table:  "user_memo",
		Column: "id",
		Doc:    `ID is the identifier of the note the caller wrote about the account.`,
	},
	"user_memo.memo": {
		Table:  "user_memo",
		Column: "memo",
		Doc:    `Memo is the note the caller wrote about the account.`,
	},
	"user_memo.targetUserId": {
		Table:  "user_memo",
		Column: "targetUserId",
		Doc:    `TargetUserID is the identifier of the account the note is about.`,
	},
	"user_memo.userId": {
		Table:  "user_memo",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that wrote the note.`,
	},
	"user_note_pining.id": {
		Table:  "user_note_pining",
		Column: "id",
		Doc: `ID is the identifier of the pin. It is an AID, so it holds the moment
the note was pinned.`,
	},
	"user_note_pining.noteId": {
		Table:  "user_note_pining",
		Column: "noteId",
		Doc:    `NoteID is the identifier of the pinned note.`,
	},
	"user_note_pining.userId": {
		Table:  "user_note_pining",
		Column: "userId",
		Doc:    `UserID is the identifier of the account that pinned the note.`,
	},
	"user_profile.alwaysMarkNsfw": {
		Table:  "user_profile",
		Column: "alwaysMarkNsfw",
		Doc:    `AlwaysMarkNsfw tells whether the contents of the account are always sensitive.`,
	},
	"user_profile.autoSensitive": {
		Table:  "user_profile",
		Column: "autoSensitive",
		Doc:    `AutoSensitive tells whether the files the account uploads are sensitive by default.`,
	},
	"user_profile.carefulBot": {
		Table:  "user_profile",
		Column: "carefulBot",
		Doc:    `CarefulBot tells whether the account sends the activity of a bot carefully.`,
	},
	"user_profile.clientData": {
		Table:  "user_profile",
		Column: "clientData",
		Doc:    `ClientData holds the settings the client of the account keeps.`,
	},
	"user_profile.emailNotificationTypes": {
		Table:  "user_profile",
		Column: "emailNotificationTypes",
		Doc:    `EmailNotificationTypes are the notifications the account wants by mail.`,
	},
	"user_profile.enableWordMute": {
		Table:  "user_profile",
		Column: "enableWordMute",
		Doc:    `EnableWordMute tells whether the muted words of the account are applied.`,
	},
	"user_profile.fields": {
		Table:  "user_profile",
		Column: "fields",
		Doc:    `Fields are the fields of the profile of the account.`,
	},
	"user_profile.followApprovalLocalSeconds": {
		Table:  "user_profile",
		Column: "followApprovalLocalSeconds",
		Doc:    `FollowApprovalLocalSeconds is the wait before a local account is followed.`,
	},
	"user_profile.followApprovalRemoteSeconds": {
		Table:  "user_profile",
		Column: "followApprovalRemoteSeconds",
		Doc:    `FollowApprovalRemoteSeconds is the wait before an account of another instance is followed.`,
	},
	"user_profile.followedMessage": {
		Table:  "user_profile",
		Column: "followedMessage",
		Doc:    `FollowedMessage is the message the account shows to its new followers.`,
	},
	"user_profile.followersVisibility": {
		Table:  "user_profile",
		Column: "followersVisibility",
		Doc:    `FollowersVisibility is who may read the followers of the account.`,
	},
	"user_profile.followingVisibility": {
		Table:  "user_profile",
		Column: "followingVisibility",
		Doc:    `FollowingVisibility is who may read the accounts the account follows.`,
	},
	"user_profile.hardMutedWords": {
		Table:  "user_profile",
		Column: "hardMutedWords",
		Doc:    `HardMutedWords are the words the account muted from its notifications.`,
	},
	"user_profile.injectFeaturedNote": {
		Table:  "user_profile",
		Column: "injectFeaturedNote",
		Doc:    `InjectFeaturedNote tells whether a featured note is shown in the timeline of the account.`,
	},
	"user_profile.lang": {
		Table:  "user_profile",
		Column: "lang",
		Doc:    `Lang is the language of the account.`,
	},
	"user_profile.location": {
		Table:  "user_profile",
		Column: "location",
		Doc:    `Location is the place the account names.`,
	},
	"user_profile.loggedInDates": {
		Table:  "user_profile",
		Column: "loggedInDates",
		Doc:    `LoggedInDates are the days the account signed in on.`,
	},
	"user_profile.moderationNote": {
		Table:  "user_profile",
		Column: "moderationNote",
		Doc:    `ModerationNote is the note the moderators keep about the account.`,
	},
	"user_profile.mutedWords": {
		Table:  "user_profile",
		Column: "mutedWords",
		Doc:    `MutedWords are the words the account muted.`,
	},
	"user_profile.noCrawle": {
		Table:  "user_profile",
		Column: "noCrawle",
		Doc:    `NoCrawle tells whether the account asks the crawlers to leave its contents.`,
	},
	"user_profile.notificationRecieveConfig": {
		Table:  "user_profile",
		Column: "notificationRecieveConfig",
		Doc:    `NotificationRecieveConfig tells which notifications the account wants.`,
	},
	"user_profile.preventAiLearning": {
		Table:  "user_profile",
		Column: "preventAiLearning",
		Doc:    `PreventAiLearning tells whether the account asks the models not to learn from it.`,
	},
	"user_profile.publicReactions": {
		Table:  "user_profile",
		Column: "publicReactions",
		Doc:    `PublicReactions tells whether the reactions of the account are public.`,
	},
	"user_profile.receiveAnnouncementEmail": {
		Table:  "user_profile",
		Column: "receiveAnnouncementEmail",
		Doc:    `ReceiveAnnouncementEmail tells whether the account wants the announcements by mail.`,
	},
	"user_profile.room": {
		Table:  "user_profile",
		Column: "room",
		Doc:    `Room holds the room of the account.`,
	},
	"user_profile.securityKeysAvailable": {
		Table:  "user_profile",
		Column: "securityKeysAvailable",
		Doc:    `SecurityKeysAvailable tells whether the account may use security keys.`,
	},
	"user_profile.twoFactorBackupSecret": {
		Table:  "user_profile",
		Column: "twoFactorBackupSecret",
		Doc:    `TwoFactorBackupSecret holds the backup codes of the second factor.`,
	},
	"user_profile.twoFactorEnabled": {
		Table:  "user_profile",
		Column: "twoFactorEnabled",
		Doc:    `TwoFactorEnabled tells whether the second factor is on.`,
	},
	"user_profile.twoFactorSecret": {
		Table:  "user_profile",
		Column: "twoFactorSecret",
		Doc:    `TwoFactorSecret is the secret of the one time passwords of the account.`,
	},
	"user_profile.twoFactorTempSecret": {
		Table:  "user_profile",
		Column: "twoFactorTempSecret",
		Doc:    `TwoFactorTempSecret is the secret of the second factor before it is confirmed.`,
	},
	"user_profile.usePasswordLessLogin": {
		Table:  "user_profile",
		Column: "usePasswordLessLogin",
		Doc:    `UsePasswordLessLogin tells whether the account signs in without a password.`,
	},
	"user_profile.verifiedLinks": {
		Table:  "user_profile",
		Column: "verifiedLinks",
		Doc:    `VerifiedLinks are the links of the profile the instance verified.`,
	},
	"user_profile.pinnedPageId": {Table: "user_profile", Column: "pinnedPageId", Doc: "The page pinned to the profile of the account."},
	"blog_post.content": {
		Table:  "blog_post",
		Column: "content",
		Doc:    `Content is the sanitized HTML body of the article.`,
	},
	"blog_post.contentVersion": {
		Table:  "blog_post",
		Column: "contentVersion",
		Doc:    `ContentVersion is the version of the body that an autosave names.`,
	},
	"blog_post.coverUrl": {
		Table:  "blog_post",
		Column: "coverUrl",
		Doc:    `CoverURL is the picture that stands for the article.`,
	},
	"blog_post.createdAt": {
		Table:  "blog_post",
		Column: "createdAt",
		Doc:    `CreatedAt is the moment the article was written.`,
	},
	"blog_post.id": {
		Table:  "blog_post",
		Column: "id",
		Doc:    `ID is the identifier of the article.`,
	},
	"blog_post.pinned": {
		Table:  "blog_post",
		Column: "pinned",
		Doc:    `Pinned tells whether the article is pinned in the blog of its author.`,
	},
	"blog_post.publishedAt": {
		Table:  "blog_post",
		Column: "publishedAt",
		Doc:    `PublishedAt is the moment the article was published, or nothing for a draft.`,
	},
	"blog_post.readingMinutes": {
		Table:  "blog_post",
		Column: "readingMinutes",
		Doc:    `ReadingMinutes is the estimated minutes a reader spends on the article.`,
	},
	"blog_post.slug": {
		Table:  "blog_post",
		Column: "slug",
		Doc:    `Slug is the unique address of the article.`,
	},
	"blog_post.state": {
		Table:  "blog_post",
		Column: "state",
		Doc:    `State is the draft, published or archived state of the article.`,
	},
	"blog_post.summary": {
		Table:  "blog_post",
		Column: "summary",
		Doc:    `Summary is the summary of the article that a card shows.`,
	},
	"blog_post.tags": {
		Table:  "blog_post",
		Column: "tags",
		Doc:    `Tags are the tags of the article.`,
	},
	"blog_post.timelineNoteId": {
		Table:  "blog_post",
		Column: "timelineNoteId",
		Doc:    `TimelineNoteID identifies the local announcement for this public publication, including after manual deletion of that note.`,
	},
	"blog_post.title": {
		Table:  "blog_post",
		Column: "title",
		Doc:    `Title is the title of the article.`,
	},
	"blog_post.updatedAt": {
		Table:  "blog_post",
		Column: "updatedAt",
		Doc:    `UpdatedAt is the moment the article last changed.`,
	},
	"blog_post.userId": {
		Table:  "blog_post",
		Column: "userId",
		Doc:    `UserID is the account that wrote the article.`,
	},
	"blog_post.visibility": {
		Table:  "blog_post",
		Column: "visibility",
		Doc:    `Visibility tells whether a published article enters the public lists.`,
	},
	"blog_post.remoteUri":              {Table: "blog_post", Column: "remoteUri", Doc: "The verified identifier of a remote article."},
	"blog_post.remoteUrl":              {Table: "blog_post", Column: "remoteUrl", Doc: "The original reading address of a remote article."},
	"blog_post.remoteDeleted":          {Table: "blog_post", Column: "remoteDeleted", Doc: "Whether the remote author deleted the article."},
	"blog_post.outboxId":               {Table: "blog_post", Column: "outboxId", Doc: "The cursor assigned to the current publication."},
	"note_federation_event.id":         {Table: "note_federation_event", Column: "id", Doc: "The ordered note delivery identifier."},
	"note_federation_event.noteId":     {Table: "note_federation_event", Column: "noteId", Doc: "The note whose activities are ordered."},
	"note_federation_event.payload":    {Table: "note_federation_event", Column: "payload", Doc: "The ActivityPub activity and its delivery instructions."},
	"note_federation_event.leaseToken": {Table: "note_federation_event", Column: "leaseToken", Doc: "The token of the worker holding the delivery."},
	"note_federation_event.leaseUntil": {Table: "note_federation_event", Column: "leaseUntil", Doc: "When the lease or retry delay expires."},
	"blog_federation_event.id":         {Table: "blog_federation_event", Column: "id", Doc: "The ordered event identifier."},
	"blog_federation_event.postId":     {Table: "blog_federation_event", Column: "postId", Doc: "The article whose changes are ordered."},
	"blog_federation_event.kind":       {Table: "blog_federation_event", Column: "kind", Doc: "The ActivityPub operation to deliver."},
	"blog_federation_event.payload":    {Table: "blog_federation_event", Column: "payload", Doc: "The article snapshot for the operation."},
	"blog_federation_event.leaseToken": {Table: "blog_federation_event", Column: "leaseToken", Doc: "The token of the worker holding the event."},
	"blog_federation_event.leaseUntil": {Table: "blog_federation_event", Column: "leaseUntil", Doc: "When the lease or retry delay expires."},
	"blog_remote_tombstone.uri":        {Table: "blog_remote_tombstone", Column: "uri", Doc: "The deleted remote article identifier."},
	"blog_remote_tombstone.userId":     {Table: "blog_remote_tombstone", Column: "userId", Doc: "The remote author who sent the deletion."},

	// The clips. The three tables were dropped with the feature and came back
	// with it, so these are the columns of the port again.
	"clip.id":       {Table: "clip", Column: "id", Doc: "The clip identifier, and the moment the clip was made at."},
	"clip.userId":   {Table: "clip", Column: "userId", Doc: "The account that owns the clip; only the owner adds a note to it or changes it."},
	"clip.name":     {Table: "clip", Column: "name", Doc: "The name the owner gave the clip, which the owner may change."},
	"clip.isPublic": {Table: "clip", Column: "isPublic", Doc: "Whether an account other than the owner may read the clip and the notes in it."},
	"clip.description": {Table: "clip", Column: "description", Doc: `The description of the clip, and null when the owner wrote none.

An empty description is written as a null one: the upstream endpoints turn
the empty text into a null before they store it.`},
	"clip.lastClippedAt": {Table: "clip", Column: "lastClippedAt", Doc: `The moment a note was last added to the clip, and null for a clip no note
was added to since the column came back.

The column orders the clips of an account by how recently they were used.`},
	"clip_favorite.id":     {Table: "clip_favorite", Column: "id", Doc: "The mark identifier, and the moment the mark was made at."},
	"clip_favorite.userId": {Table: "clip_favorite", Column: "userId", Doc: "The account that marked the clip."},
	"clip_favorite.clipId": {Table: "clip_favorite", Column: "clipId", Doc: `The clip that was marked. A pair of an account and a clip is marked once,
which the unique index holds.`},
	"clip_note.id": {Table: "clip_note", Column: "id", Doc: "The membership identifier, and the moment the note was added to the clip."},
	"clip_note.noteId": {Table: "clip_note", Column: "noteId", Doc: `The note the clip holds. A note leaves the clip when the note or the clip is
deleted, which the foreign keys cascade.`},
	"clip_note.clipId": {Table: "clip_note", Column: "clipId", Doc: `The clip that holds the note. A pair of a note and a clip is held once, which
the unique index holds.`},

	// The antennas. The table was dropped with the feature and came back with
	// it, so these are the columns of the port again. The notes of an antenna
	// are read from the notes of the instance rather than stored beside it, so
	// the only table is the antenna itself.
	"antenna.id":     {Table: "antenna", Column: "id", Doc: "The antenna identifier, and the moment the antenna was made at."},
	"antenna.userId": {Table: "antenna", Column: "userId", Doc: "The account that owns the antenna; only the owner reads or changes it."},
	"antenna.name":   {Table: "antenna", Column: "name", Doc: "The name the owner gave the antenna, which the owner may change."},
	"antenna.src": {Table: "antenna", Column: "src", Doc: `Which notes the antenna watches: the whole instance (all), the accounts it
names (users) or all but them (users_blacklist), the members of a list (list),
or the notes the timeline of the owner holds (home).

The value is the type over the column, and the keywords narrow it further.`},
	"antenna.userListId": {Table: "antenna", Column: "userListId", Doc: `The list whose members the antenna watches, and null for an antenna of another
source. The list cascades with the antenna of its owner, and the antenna goes
when the list goes.`},
	"antenna.keywords": {Table: "antenna", Column: "keywords", Doc: `The words a note must hold to enter the antenna, as groups of words that must
all be in the note. A group is one search; an empty group matches nothing, so
the groups are read without the empty ones.`},
	"antenna.excludeKeywords": {Table: "antenna", Column: "excludeKeywords", Doc: `The words that keep a note out of the antenna, in the same groups as the
keywords. A note that matches one group is left out.`},
	"antenna.users": {Table: "antenna", Column: "users", Doc: `The accounts the antenna names, as an acct (with the host for a remote
account), for the sources users and users_blacklist.`},
	"antenna.withFile":      {Table: "antenna", Column: "withFile", Doc: "Whether the antenna keeps only the notes that hold a file."},
	"antenna.expression":    {Table: "antenna", Column: "expression", Doc: "The expression of the antenna, which the upstream backend keeps for a future filter and does not read yet."},
	"antenna.caseSensitive": {Table: "antenna", Column: "caseSensitive", Doc: "Whether the keywords of the antenna are compared with the case of the note."},
	"antenna.withReplies":   {Table: "antenna", Column: "withReplies", Doc: "Whether the antenna keeps the replies of the notes it watches."},
	"antenna.lastUsedAt": {Table: "antenna", Column: "lastUsedAt", Doc: `The moment the owner last read the notes of the antenna, which the read of
them moves forward. The antenna the owner never read keeps the moment it was
made at.`},
	"antenna.isActive": {Table: "antenna", Column: "isActive", Doc: `Whether the antenna watches the notes of the instance. An antenna is made
active and a read makes it active again, which is the rule of the upstream
backend, where an antenna that fell out of the timeline of the Redis is
inactive until it is read.`},
	"antenna.localOnly":   {Table: "antenna", Column: "localOnly", Doc: "Whether the antenna keeps only the notes of the accounts of this instance."},
	"antenna.excludeBots": {Table: "antenna", Column: "excludeBots", Doc: "Whether the antenna leaves out the notes of the accounts marked as bots."},
	"antenna.excludeNotesInSensitiveChannel": {Table: "antenna", Column: "excludeNotesInSensitiveChannel", Doc: `Whether the antenna leaves out the notes of a channel marked as sensitive.
The name of the column in the schema is the one the upstream backend gives it,
and the constraint that carries the not-null is named after the older name of
the flag.`},
	"reversi_game.id":                   {Table: "reversi_game", Column: "id", Doc: "The identifier of the reversi game."},
	"reversi_game.startedAt":            {Table: "reversi_game", Column: "startedAt", Doc: "The time the game started."},
	"reversi_game.black":                {Table: "reversi_game", Column: "black", Doc: "The index of the player who plays black."},
	"reversi_game.isStarted":            {Table: "reversi_game", Column: "isStarted", Doc: "Whether both players are ready and the game has started."},
	"reversi_game.isEnded":              {Table: "reversi_game", Column: "isEnded", Doc: "Whether the game has ended."},
	"reversi_game.winnerId":             {Table: "reversi_game", Column: "winnerId", Doc: "The account that won the game."},
	"reversi_game.surrenderedUserId":    {Table: "reversi_game", Column: "surrenderedUserId", Doc: "The account that surrendered the game."},
	"reversi_game.logs":                 {Table: "reversi_game", Column: "logs", Doc: "The moves of the game, in the order they were made."},
	"reversi_game.map":                  {Table: "reversi_game", Column: "map", Doc: "The board of the game, as rows of cells."},
	"reversi_game.bw":                   {Table: "reversi_game", Column: "bw", Doc: "The side the board is written from, black or white."},
	"reversi_game.isLlotheo":            {Table: "reversi_game", Column: "isLlotheo", Doc: "Whether the game is played under the Llotheo rule, where the fewer pieces win."},
	"reversi_game.canPutEverywhere":     {Table: "reversi_game", Column: "canPutEverywhere", Doc: "Whether a piece may be placed on any cell, whatever the rules say."},
	"reversi_game.loopedBoard":          {Table: "reversi_game", Column: "loopedBoard", Doc: "Whether the board wraps around at its edges."},
	"reversi_game.timeoutUserId":        {Table: "reversi_game", Column: "timeoutUserId", Doc: "The account whose turn timed out, ending the game."},
	"reversi_game.endedAt":              {Table: "reversi_game", Column: "endedAt", Doc: "The time the game ended."},
	"reversi_game.timeLimitForEachTurn": {Table: "reversi_game", Column: "timeLimitForEachTurn", Doc: "The seconds a turn is given before its player times out."},
	"reversi_game.noIrregularRules":     {Table: "reversi_game", Column: "noIrregularRules", Doc: "Whether the game is played without the irregular boards and rules."},
	"reversi_game.user1Id":              {Table: "reversi_game", Column: "user1Id", Doc: "The account of the first player."},
	"reversi_game.user1Ready":           {Table: "reversi_game", Column: "user1Ready", Doc: "Whether the first player is ready to start the game."},
	"reversi_game.user2Id":              {Table: "reversi_game", Column: "user2Id", Doc: "The account of the second player."},
	"reversi_game.user2Ready":           {Table: "reversi_game", Column: "user2Ready", Doc: "Whether the second player is ready to start the game."},
	"reversi_game.form1":                {Table: "reversi_game", Column: "form1", Doc: "The board of the first player, as the packed string the client shows."},
	"reversi_game.form2":                {Table: "reversi_game", Column: "form2", Doc: "The board of the second player, as the packed string the client shows."},
	"reversi_game.crc32":                {Table: "reversi_game", Column: "crc32", Doc: "The checksum of the logs, so that a replayed game can be compared with the recorded one."},
	"bubble_game_record.id":             {Table: "bubble_game_record", Column: "id", Doc: "The identifier of the recorded game."},
	"bubble_game_record.userId":         {Table: "bubble_game_record", Column: "userId", Doc: "The account that played the game."},
	"bubble_game_record.seededAt":       {Table: "bubble_game_record", Column: "seededAt", Doc: "The time the seed of the game was taken."},
	"bubble_game_record.seed":           {Table: "bubble_game_record", Column: "seed", Doc: "The seed the game was generated from."},
	"bubble_game_record.gameVersion":    {Table: "bubble_game_record", Column: "gameVersion", Doc: "The version of the rules the game was played under."},
	"bubble_game_record.gameMode":       {Table: "bubble_game_record", Column: "gameMode", Doc: "The mode the game was played in."},
	"bubble_game_record.score":          {Table: "bubble_game_record", Column: "score", Doc: "The score the game ended with."},
	"bubble_game_record.logs":           {Table: "bubble_game_record", Column: "logs", Doc: "The actions of the game, in the order they were made."},
	"bubble_game_record.isVerified":     {Table: "bubble_game_record", Column: "isVerified", Doc: "Whether the server verified the score against the logs."},

	// The SHA-256 value was added to Drive rows to identify content without
	// relying on the historical MD5 digest. Old rows keep an empty value until
	// the bytes can be verified and backfilled.
	"drive_file.sha256": {Table: "drive_file", Column: "sha256", Doc: "The lowercase hexadecimal SHA-256 digest of the file, or empty for an older row not yet backfilled."},

	// Resumable uploads keep their session and part state in the database while
	// part bytes live in private files under the configured Drive directory.
	"drive_upload_part.session_id":             {Table: "drive_upload_part", Column: "session_id", Doc: "The upload session that owns this part; deleting the session cascades to its parts."},
	"drive_upload_part.part_number":            {Table: "drive_upload_part", Column: "part_number", Doc: "The zero-based position of this part in the upload session."},
	"drive_upload_part.size":                   {Table: "drive_upload_part", Column: "size", Doc: "The expected byte count of this part."},
	"drive_upload_part.sha256":                 {Table: "drive_upload_part", Column: "sha256", Doc: "The lowercase hexadecimal SHA-256 digest verified for this part."},
	"drive_upload_part.token":                  {Table: "drive_upload_part", Column: "token", Doc: "The random claim token that names the private part file currently owned by this row."},
	"drive_upload_part.state":                  {Table: "drive_upload_part", Column: "state", Doc: "Whether the part is being written or is complete and ready for assembly."},
	"drive_upload_part.updated_at":             {Table: "drive_upload_part", Column: "updated_at", Doc: "When the current part claim was last changed, used to reclaim stale writes."},
	"drive_upload_session.id":                  {Table: "drive_upload_session", Column: "id", Doc: "The random identifier of the upload session."},
	"drive_upload_session.user_id":             {Table: "drive_upload_session", Column: "user_id", Doc: "The account that owns the upload session and may resume or complete it."},
	"drive_upload_session.directory":           {Table: "drive_upload_session", Column: "directory", Doc: "The absolute private staging root that contains the parts of this session."},
	"drive_upload_session.name":                {Table: "drive_upload_session", Column: "name", Doc: "The caller-provided filename to use when the completed file is created."},
	"drive_upload_session.storage_purpose":     {Table: "drive_upload_session", Column: "storage_purpose", Doc: "The storage purpose selected when the session began."},
	"drive_upload_session.storage_instance_id": {Table: "drive_upload_session", Column: "storage_instance_id", Doc: "The selected backend instance pinned for this session; empty for the legacy backend."},
	"drive_upload_session.expected_size":       {Table: "drive_upload_session", Column: "expected_size", Doc: "The declared total size in bytes of the completed file."},
	"drive_upload_session.part_size":           {Table: "drive_upload_session", Column: "part_size", Doc: "The fixed byte size of each non-final part."},
	"drive_upload_session.total_parts":         {Table: "drive_upload_session", Column: "total_parts", Doc: "The number of parts required to complete the file."},
	"drive_upload_session.expected_sha256":     {Table: "drive_upload_session", Column: "expected_sha256", Doc: "The optional lowercase hexadecimal SHA-256 digest expected for the complete file."},
	"drive_upload_session.folder_id":           {Table: "drive_upload_session", Column: "folder_id", Doc: "The optional Drive folder that must own the completed file."},
	"drive_upload_session.comment":             {Table: "drive_upload_session", Column: "comment", Doc: "The optional comment to save with the completed Drive file."},
	"drive_upload_session.is_sensitive":        {Table: "drive_upload_session", Column: "is_sensitive", Doc: "Whether the completed Drive file is marked sensitive."},
	"drive_upload_session.state":               {Table: "drive_upload_session", Column: "state", Doc: "Whether the session is accepting parts, completing, completed, canceled, or expired."},
	"drive_upload_session.completion_token":    {Table: "drive_upload_session", Column: "completion_token", Doc: "The lease token that fences the worker assembling and storing the file."},
	"drive_upload_session.file_id":             {Table: "drive_upload_session", Column: "file_id", Doc: "The Drive file created by a completed session, used for idempotent retries."},
	"drive_upload_session.created_at":          {Table: "drive_upload_session", Column: "created_at", Doc: "When the upload session was created."},
	"drive_upload_session.updated_at":          {Table: "drive_upload_session", Column: "updated_at", Doc: "When the session or its completion lease was last renewed."},
	"drive_upload_session.expires_at":          {Table: "drive_upload_session", Column: "expires_at", Doc: "When the session expires unless activity or a completion lease extends it."},

	// These columns belong to the pre-existing drive-storage configuration.
	// The values may be retained for legacy installations while instances are
	// introduced alongside them.
	"meta.driveFolder":                {Table: "meta", Column: "driveFolder", Doc: "The local directory used by the legacy Drive storage backend and its upload staging."},
	"meta.driveBaseUrl":               {Table: "meta", Column: "driveBaseUrl", Doc: "The optional public base URL of files held by the legacy local backend."},
	"meta.driveAllowNonDurableWrites": {Table: "meta", Column: "driveAllowNonDurableWrites", Doc: "Whether the legacy local backend may acknowledge writes before syncing their bytes to disk."},
	"meta.drivePreviousFolders":       {Table: "meta", Column: "drivePreviousFolders", Doc: "The legacy local directories retained for reading older Drive files."},
	"meta.drivePreviousS3":            {Table: "meta", Column: "drivePreviousS3", Doc: "The legacy S3 locations retained for reading older Drive files."},
	"meta.driveStorageBackend":        {Table: "meta", Column: "driveStorageBackend", Doc: "The legacy storage provider selected before per-instance storage configuration."},
	"meta.driveStorageConfig":         {Table: "meta", Column: "driveStorageConfig", Doc: "The legacy provider settings and the configured Drive storage instances."},
	"meta.drivePreviousStorage":       {Table: "meta", Column: "drivePreviousStorage", Doc: "The legacy storage configurations retained for reading older Drive files."},

	"note_lottery.id":                                  {Table: "note_lottery", Column: "id", Doc: "The identifier of the lottery."},
	"note_lottery.note_id":                             {Table: "note_lottery", Column: "note_id", Doc: "The note that carries this lottery, cleared when the note is deleted."},
	"note_lottery.owner_id":                            {Table: "note_lottery", Column: "owner_id", Doc: "The account that created the lottery, cleared when the account is deleted."},
	"note_lottery.state":                               {Table: "note_lottery", Column: "state", Doc: "Whether the lottery is open, frozen, drawn, or cancelled."},
	"note_lottery.winner_count":                        {Table: "note_lottery", Column: "winner_count", Doc: "The maximum number of winners configured for the lottery."},
	"note_lottery.ends_at":                             {Table: "note_lottery", Column: "ends_at", Doc: "The deadline after which the participant list may be frozen."},
	"note_lottery.frozen_at":                           {Table: "note_lottery", Column: "frozen_at", Doc: "When the participant list was frozen."},
	"note_lottery.drawn_at":                            {Table: "note_lottery", Column: "drawn_at", Doc: "When the winners were recorded."},
	"note_lottery.cancelled_at":                        {Table: "note_lottery", Column: "cancelled_at", Doc: "When the open lottery was cancelled."},
	"note_lottery.created_at":                          {Table: "note_lottery", Column: "created_at", Doc: "When the lottery was created."},
	"note_lottery.source_note_id":                      {Table: "note_lottery", Column: "source_note_id", Doc: "The post that announces this lottery, cleared when the post is deleted."},
	"note_lottery.beacon_round":                        {Table: "note_lottery", Column: "beacon_round", Doc: "The public randomness beacon round used for the draw."},
	"note_lottery.seed":                                {Table: "note_lottery", Column: "seed", Doc: "The verified randomness beacon value used to select winners."},
	"note_lottery.seed_commit":                         {Table: "note_lottery", Column: "seed_commit", Doc: "The commitment to the random seed published before the draw."},
	"note_lottery.participants_hash":                   {Table: "note_lottery", Column: "participants_hash", Doc: "The hash of the ordered participant snapshot used for the draw."},
	"note_lottery.proof":                               {Table: "note_lottery", Column: "proof", Doc: "The public beacon proof and verification details for the draw."},
	"note_lottery_participant.lottery_id":              {Table: "note_lottery_participant", Column: "lottery_id", Doc: "The lottery the account joined."},
	"note_lottery_participant.user_id":                 {Table: "note_lottery_participant", Column: "user_id", Doc: "The account with one participation record for this lottery."},
	"note_lottery_participant.state":                   {Table: "note_lottery_participant", Column: "state", Doc: "Whether the account is currently joined or has withdrawn."},
	"note_lottery_participant.joined_at":               {Table: "note_lottery_participant", Column: "joined_at", Doc: "When the account most recently joined."},
	"note_lottery_participant.withdrawn_at":            {Table: "note_lottery_participant", Column: "withdrawn_at", Doc: "When the account most recently withdrew, if it is not currently joined."},
	"note_lottery_participant.credential":              {Table: "note_lottery_participant", Column: "credential", Doc: "The participant's hashed eligibility credential used to prevent duplicate entries."},
	"note_lottery_snapshot_entry.lottery_id":           {Table: "note_lottery_snapshot_entry", Column: "lottery_id", Doc: "The lottery whose frozen participant list contains this account."},
	"note_lottery_snapshot_entry.user_id":              {Table: "note_lottery_snapshot_entry", Column: "user_id", Doc: "The account identifier retained in the frozen participant list."},
	"note_lottery_snapshot_entry.position":             {Table: "note_lottery_snapshot_entry", Column: "position", Doc: "The stable position assigned when the participant list was frozen."},
	"note_lottery_winner.lottery_id":                   {Table: "note_lottery_winner", Column: "lottery_id", Doc: "The lottery that recorded this winner."},
	"note_lottery_winner.user_id":                      {Table: "note_lottery_winner", Column: "user_id", Doc: "The winning account, which must appear in the frozen list."},
	"note_lottery_winner.position":                     {Table: "note_lottery_winner", Column: "position", Doc: "The winner's order in the recorded result."},
	"note_lottery_audit.id":                            {Table: "note_lottery_audit", Column: "id", Doc: "The identifier of the append-only audit event."},
	"note_lottery_audit.lottery_id":                    {Table: "note_lottery_audit", Column: "lottery_id", Doc: "The lottery whose history this event records."},
	"note_lottery_audit.actor_id":                      {Table: "note_lottery_audit", Column: "actor_id", Doc: "The account that caused the event, cleared when the account is deleted."},
	"note_lottery_audit.action":                        {Table: "note_lottery_audit", Column: "action", Doc: "The lifecycle or participation action that occurred."},
	"note_lottery_audit.payload":                       {Table: "note_lottery_audit", Column: "payload", Doc: "The immutable JSON details recorded with the action."},
	"note_lottery_audit.created_at":                    {Table: "note_lottery_audit", Column: "created_at", Doc: "When the audit event was recorded."},
	"note_lottery_notification_outbox.id":              {Table: "note_lottery_notification_outbox", Column: "id", Doc: "The identifier of the durable lottery notification delivery."},
	"note_lottery_notification_outbox.lottery_id":      {Table: "note_lottery_notification_outbox", Column: "lottery_id", Doc: "The lottery that produced this notification."},
	"note_lottery_notification_outbox.recipient_id":    {Table: "note_lottery_notification_outbox", Column: "recipient_id", Doc: "The account that receives the notification."},
	"note_lottery_notification_outbox.event_type":      {Table: "note_lottery_notification_outbox", Column: "event_type", Doc: "Whether the durable notification reports a win or cancellation."},
	"note_lottery_notification_outbox.notification_id": {Table: "note_lottery_notification_outbox", Column: "notification_id", Doc: "The idempotent notification record to deliver."},
	"note_lottery_notification_outbox.attempts":        {Table: "note_lottery_notification_outbox", Column: "attempts", Doc: "The number of delivery attempts made so far."},
	"note_lottery_notification_outbox.available_at":    {Table: "note_lottery_notification_outbox", Column: "available_at", Doc: "The earliest time a worker may retry this delivery."},
	"note_lottery_notification_outbox.claimed_until":   {Table: "note_lottery_notification_outbox", Column: "claimed_until", Doc: "The time when the current worker claim expires."},
	"note_lottery_notification_outbox.delivered_at":    {Table: "note_lottery_notification_outbox", Column: "delivered_at", Doc: "When the notification was successfully delivered."},
	"note_lottery_notification_outbox.last_error":      {Table: "note_lottery_notification_outbox", Column: "last_error", Doc: "The most recent delivery error, if a retry is pending."},
	"note_lottery_notification_outbox.created_at":      {Table: "note_lottery_notification_outbox", Column: "created_at", Doc: "When this durable delivery was queued."},
}
