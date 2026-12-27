/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/announcement"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Schema selects how much of a user is packed.
type Schema int

const (
	// SchemaLite packs the public summary of a user.
	SchemaLite Schema = iota
	// SchemaDetailed packs the full profile of a user.
	SchemaDetailed
	// SchemaMeDetailed packs the full profile of a user together with the
	// private fields of the authenticated user.
	SchemaMeDetailed
)

// PackOptions configures the packing of a user.
type PackOptions struct {
	// Schema selects how much of the user is packed.
	Schema Schema
	// IncludeSecrets adds the private fields of the user.
	IncludeSecrets bool
	// Me is the authenticated caller, or nil for an anonymous request.
	Me *sqlc.User
	// WithLastStatusAt adds the moment of the newest note of the account.
	//
	// The moment is read out of the notes of the account, so the layer that
	// asks for it asks the database for it once per account.
	WithLastStatusAt bool
	// Cache holds what the packing of a batch of accounts shares.
	//
	// A nil value packs the account with caches of its own, which is what a
	// call that packs one account needs.
	Cache *PackCache
}

// Relation holds the relation between the caller and a user.
type Relation struct {
	// ID is the identifier of the user the relation is about.
	ID string
	// Following holds the relation of the follow itself, when the caller
	// follows the user.
	//
	// The upstream backend gives it in the answer of the users/relation
	// endpoint.
	Following *sqlc.Following
	// IsFollowing reports whether the caller follows the user.
	IsFollowing bool
	// IsFollowed reports whether the user follows the caller.
	IsFollowed bool
	// HasPendingFollowRequestFromYou reports whether the caller asked the
	// user to follow.
	HasPendingFollowRequestFromYou bool
	// HasPendingFollowRequestToYou reports whether the user asked the
	// caller to follow.
	HasPendingFollowRequestToYou bool
	// IsBlocking reports whether the caller blocks the user.
	IsBlocking bool
	// IsBlocked reports whether the user blocks the caller.
	IsBlocked bool
	// IsMuted reports whether the caller mutes the user.
	IsMuted bool
	// IsRenoteMuted reports whether the caller mutes the renotes of the
	// user.
	IsRenoteMuted bool
	// Notify tells how the caller wants to be notified about the user.
	Notify string
	// WithReplies reports whether the caller wants the replies as well.
	WithReplies bool
}

// packedRole is the packed form of a role.
type packedRole struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Color           *string `json:"color"`
	IconURL         *string `json:"iconUrl"`
	Description     string  `json:"description"`
	IsModerator     bool    `json:"isModerator"`
	IsAdministrator bool    `json:"isAdministrator"`
	DisplayOrder    int32   `json:"displayOrder"`
}

// packedBadgeRole is the packed form of a badge role.
type packedBadgeRole struct {
	Name         string  `json:"name"`
	IconURL      *string `json:"iconUrl"`
	DisplayOrder int32   `json:"displayOrder"`
}

// packedAvatarDecoration is the packed form of a decoration of an avatar.
type packedAvatarDecoration struct {
	ID      string   `json:"id"`
	Angle   *float64 `json:"angle,omitempty"`
	FlipH   *bool    `json:"flipH,omitempty"`
	OffsetX *float64 `json:"offsetX,omitempty"`
	OffsetY *float64 `json:"offsetY,omitempty"`
	URL     string   `json:"url"`
}

// Pack renders a user in the packed form that the API returns.
//
// The fields that the upstream implementation leaves undefined are left out
// of the result, so that the JSON matches the upstream one.
//
// The federated fields of the upstream schema are always empty here, because
// the port has no federation.
func (s *Service) Pack(ctx context.Context, u *sqlc.User, opts PackOptions) (map[string]any, error) {
	if u == nil {
		return nil, errors.New("user: cannot pack a missing user")
	}

	cache := opts.Cache
	if cache == nil {
		cache = s.NewPackCache(opts.Me)
	}

	isMe := opts.Me != nil && opts.Me.ID == u.ID

	iAmModerator, err := cache.moderatorOf(ctx)
	if err != nil {
		return nil, err
	}

	instance, err := cache.instanceOf(ctx)
	if err != nil {
		return nil, err
	}

	decorations, err := cache.decorationsOf(ctx, u)
	if err != nil {
		return nil, err
	}

	emojis, err := cache.emojisOf(ctx, u)
	if err != nil {
		return nil, err
	}

	badgeRoles, err := cache.badgeRoles(ctx, u, iAmModerator)
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		"id":                u.ID,
		"name":              stringValue(u.Name),
		"username":          u.Username,
		"host":              u.Host,
		"avatarUrl":         s.avatarURL(u, instance),
		"avatarBlurhash":    stringValue(avatarBlurhash(u)),
		"avatarDecorations": decorations,
		"isBot":             u.IsBot,
		"isCat":             u.IsCat,
		"emojis":            emojis,
		"onlineStatus":      onlineStatus(u, time.Now()),
		"badgeRoles":        badgeRoles,
	}

	if u.RequireSigninToViewContents {
		out["requireSigninToViewContents"] = true
	}
	if u.MakeNotesFollowersOnlyBefore != nil {
		out["makeNotesFollowersOnlyBefore"] = int(*u.MakeNotesFollowersOnlyBefore)
	}
	if u.MakeNotesHiddenBefore != nil {
		out["makeNotesHiddenBefore"] = int(*u.MakeNotesHiddenBefore)
	}

	if opts.Schema == SchemaLite {
		return out, nil
	}

	profile, err := cache.profileOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		// An account whose profile is missing is an account of the instance
		// that was written without one. The upstream backend reads the
		// profile of an account with a query that fails when there is none,
		// because the table of the profiles holds a row for every account
		// and the database holds it so.
		//
		// The port reads the account anyway, with the profile of an account
		// that set nothing: a page of accounts reads every account it
		// finds, and one account without a profile took the whole page down
		// before.
		profile = &sqlc.UserProfile{UserID: u.ID}
	}

	relation, err := cache.relationOf(ctx, u)
	if err != nil {
		return nil, err
	}

	policies, err := cache.policiesOf(ctx, u)
	if err != nil {
		return nil, err
	}

	roles, err := cache.packedRolesOf(ctx, u)
	if err != nil {
		return nil, err
	}

	pinnedNoteIDs, err := cache.pinnedNoteIDsOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	memo, err := cache.memoOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	createdAt, err := mid.ParseAID(u.ID)
	if err != nil {
		return nil, fmt.Errorf("user: read the creation time: %w", err)
	}

	out["url"] = nil
	out["uri"] = nil
	out["movedTo"] = s.movedTo(u)
	out["alsoKnownAs"] = s.alsoKnownAs(u)
	out["lastFetchedAt"] = nil
	out["createdAt"] = isoString(createdAt)
	out["updatedAt"] = isoTime(u.UpdatedAt)
	out["bannerUrl"] = stringValue(bannerURL(u))
	out["bannerBlurhash"] = stringValue(bannerBlurhash(u))
	out["isLocked"] = u.IsLocked
	out["isSilenced"] = !policyBool(policies, "canPublicNote")
	out["isSuspended"] = u.IsSuspended
	out["description"] = stringValue(profile.Description)
	out["location"] = stringValue(profile.Location)
	out["birthday"] = stringValue(profile.Birthday)
	out["lang"] = stringValue(profile.Lang)
	out["fields"] = jsonValue(profile.Fields, []any{})
	out["verifiedLinks"] = stringSlice(profile.VerifiedLinks)
	out["followersCount"] = countForVisibility(string(profile.FollowersVisibility), int(u.FollowersCount), isMe, iAmModerator, relation)
	out["followingCount"] = countForVisibility(string(profile.FollowingVisibility), int(u.FollowingCount), isMe, iAmModerator, relation)
	out["notesCount"] = int(u.NotesCount)

	// The moment of the newest note of the account, which the network reads
	// as the moment of the last status of it.
	//
	// The upstream backend keeps the moment in the row of the account, and
	// the port keeps it out of the row, so it is read out of the notes of
	// the account when the caller asks for the account.
	if opts.WithLastStatusAt {
		last, err := s.lastStatusAt(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		out["lastStatusAt"] = last
	}
	out["pinnedNoteIds"] = stringSlice(pinnedNoteIDs)
	pinnedNotes, err := s.packedPinnedNotes(ctx, pinnedNoteIDs, opts.Me)
	if err != nil {
		return nil, err
	}
	out["pinnedNotes"] = pinnedNotes
	out["pinnedPageId"] = stringValue(profile.PinnedPageID)
	var pinnedPage any
	if profile.PinnedPageID != nil && s.pagePacker != nil {
		light, err := s.Pack(ctx, u, PackOptions{Schema: SchemaLite, Me: opts.Me, Cache: cache})
		if err != nil {
			return nil, err
		}
		pinnedPage, err = s.pagePacker.PackPinned(ctx, *profile.PinnedPageID, opts.Me, light)
		if err != nil {
			return nil, err
		}
	}
	out["pinnedPage"] = pinnedPage
	out["publicReactions"] = profile.PublicReactions
	out["followersVisibility"] = profile.FollowersVisibility
	out["followingVisibility"] = profile.FollowingVisibility
	chatAvailability, _ := policies["chatAvailability"].(string)
	out["chatScope"] = u.ChatScope
	out["canChat"] = chatAvailability == "available"
	out["roles"] = roles
	out["memo"] = stringValue(memo)

	// The status of the account follows the visibility of the account
	// itself: an account that locks itself shows its status to its followers
	// alone, the way it shows the rest of its profile. A remote account
	// carries no status of ours, because a status does not federate.
	if u.IsLocal() {
		visible := isMe || iAmModerator || !u.IsLocked ||
			(relation != nil && relation.IsFollowing)
		if visible {
			status, err := cache.statusOf(ctx, u)
			if err != nil {
				return nil, err
			}
			if status != nil {
				out["userStatus"] = packStatus(status)
				// A presence the account chose by hand is the presence the
				// API answers with; the one computed from the activity of
				// the account is only the fallback. An account that hides
				// itself shows no presence at all, invisibility included.
				switch status.Presence {
				case sqlc.PresenceOnline, sqlc.PresenceBusy, sqlc.PresenceDND:
					out["onlineStatus"] = status.Presence
				case sqlc.PresenceInvisibility:
					out["onlineStatus"] = "unknown"
				}
			}
		}
	}

	if iAmModerator {
		out["moderationNote"] = profile.ModerationNote
	}

	if isMe || iAmModerator {
		securityKeys, err := s.hasSecurityKeys(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		out["twoFactorEnabled"] = profile.TwoFactorEnabled
		out["usePasswordLessLogin"] = profile.UsePasswordLessLogin
		out["securityKeys"] = securityKeys
	}

	if relation != nil {
		out["isFollowing"] = relation.IsFollowing
		out["isFollowed"] = relation.IsFollowed
		out["hasPendingFollowRequestFromYou"] = relation.HasPendingFollowRequestFromYou
		out["hasPendingFollowRequestToYou"] = relation.HasPendingFollowRequestToYou
		out["isBlocking"] = relation.IsBlocking
		out["isBlocked"] = relation.IsBlocked
		out["isMuted"] = relation.IsMuted
		out["isRenoteMuted"] = relation.IsRenoteMuted
		out["notify"] = relation.Notify
		out["withReplies"] = relation.WithReplies
		if relation.IsFollowing {
			out["followedMessage"] = stringValue(profile.FollowedMessage)
		}
	}

	if isMe {
		isModerator, err := s.IsModerator(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		isAdmin, err := s.IsAdministrator(ctx, u.ID)
		if err != nil {
			return nil, err
		}

		hasPendingFollowRequest, err := s.hasPendingFollowRequest(ctx, u.ID)
		if err != nil {
			return nil, err
		}

		out["avatarId"] = stringValue(u.AvatarID)
		out["bannerId"] = stringValue(u.BannerID)
		out["followedMessage"] = stringValue(profile.FollowedMessage)
		out["isModerator"] = isModerator
		out["isAdmin"] = isAdmin
		out["injectFeaturedNote"] = profile.InjectFeaturedNote
		out["receiveAnnouncementEmail"] = profile.ReceiveAnnouncementEmail
		out["alwaysMarkNsfw"] = profile.AlwaysMarkNsfw
		out["autoSensitive"] = profile.AutoSensitive
		out["carefulBot"] = profile.CarefulBot
		out["autoAcceptFollowed"] = profile.AutoAcceptFollowed
		out["followApprovalLocalSeconds"] = int32Value(profile.FollowApprovalLocalSeconds)
		out["followApprovalRemoteSeconds"] = int32Value(profile.FollowApprovalRemoteSeconds)
		out["noCrawle"] = profile.NoCrawle
		out["preventAiLearning"] = profile.PreventAiLearning
		out["isExplorable"] = u.IsExplorable
		out["isDeleted"] = u.IsDeleted
		out["twoFactorBackupCodesStock"] = backupCodeStock(profile.TwoFactorBackupSecret)
		out["hideOnlineStatus"] = u.HideOnlineStatus

		unreadAnnouncements, err := s.unreadAnnouncements(ctx, u)
		if err != nil {
			return nil, err
		}
		unreadNotificationsCount, err := s.unreadNotifications(ctx, u.ID)
		if err != nil {
			return nil, err
		}

		// The channels the account follows decide this unread answer. A
		// favorite is a private bookmark and does not subscribe the account
		// to the notes of the channel.
		unreadChannels, err := s.queries.ChannelUnreadFollowingExists(ctx, u.ID)
		if err != nil {
			return nil, fmt.Errorf("user: read the unread channels: %w", err)
		}

		// The unread counters of the domains that are not ported yet are
		// always empty, the same way the upstream implementation keeps the
		// ones it deprecated for the same reason.
		out["hasUnreadSpecifiedNotes"] = false
		out["hasUnreadMentions"] = false
		out["hasUnreadAnnouncement"] = len(unreadAnnouncements) > 0
		out["unreadAnnouncements"] = unreadAnnouncements
		out["hasUnreadAntenna"] = false
		out["hasUnreadChannel"] = unreadChannels
		out["hasUnreadChatMessages"] = s.chatUnread != nil && s.chatUnread(u.ID)
		out["hasUnreadNotification"] = unreadNotificationsCount > 0
		out["hasPendingReceivedFollowRequest"] = hasPendingFollowRequest
		out["unreadNotificationsCount"] = unreadNotificationsCount
		out["mutedWords"] = jsonValue(profile.MutedWords, []any{})
		out["hardMutedWords"] = jsonValue(profile.HardMutedWords, []any{})
		out["hardMutedEmojis"] = jsonValue(profile.HardMutedEmojis, []any{})
		// The list of the muted instances is a federated concept.
		out["mutedInstances"] = []any{}
		notificationConfig, _ := jsonValue(profile.NotificationRecieveConfig, map[string]any{}).(map[string]any)
		out["notificationRecieveConfig"] = NormalizeNotificationReceiveConfig(notificationConfig)
		out["emailNotificationTypes"] = jsonValue(profile.EmailNotificationTypes, []any{})
		out["achievements"] = jsonValue(profile.Achievements, []any{})
		out["loggedInDays"] = len(profile.LoggedInDates)
		out["policies"] = policies
	}

	if opts.IncludeSecrets {
		securityKeysList, err := s.securityKeysList(ctx, u.ID, profile.TwoFactorEnabled)
		if err != nil {
			return nil, err
		}
		out["email"] = stringValue(profile.Email)
		out["emailVerified"] = profile.EmailVerified
		out["securityKeysList"] = securityKeysList
	}

	return out, nil
}

// PackMany renders a batch of accounts in the packed form that the API
// returns, in the order of the batch.
//
// The settings of the instance, the privilege of the viewer and the roles,
// decorations and emojis of the accounts are read once for the batch rather
// than once per account.
func (s *Service) PackMany(ctx context.Context, users []*sqlc.User, opts PackOptions) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(users))
	if len(users) == 0 {
		return out, nil
	}

	cache := opts.Cache
	if cache == nil {
		cache = s.NewPackCache(opts.Me)
	}
	if err := cache.Prefetch(ctx, users, opts.Schema); err != nil {
		return nil, err
	}
	opts.Cache = cache

	for _, u := range users {
		packed, err := s.Pack(ctx, u, opts)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// unreadNotifications returns the number of the notifications the account has
// not read.
//
// The rules are the ones of the upstream UserEntityService.getNotificationsInfo,
// which reads the notifications of the account from the same place the
// notifications of the instance are kept in.
func (s *Service) unreadNotifications(ctx context.Context, userID string) (int, error) {
	return s.notifications.Unread(ctx, userID)
}

// unreadAnnouncements returns the announcements the account has not read.
//
// The rules are the ones of the upstream UserEntityService, which gives the
// announcements the account has not read.
func (s *Service) unreadAnnouncements(ctx context.Context, me *sqlc.User) ([]any, error) {
	service := announcement.NewService(s.pool, s.queries, s.cfg)

	list, err := service.Unread(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	// The announcements of the list are the ones the account has not read.
	read := false

	out := make([]any, 0, len(list))
	for i := range list {
		packed, err := service.Pack(ctx, &list[i], announcement.PackOptions{
			Me:     me,
			IsRead: &read,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// packedPinnedNotes renders the notes the account pins.
//
// The rules are the ones of the upstream UserEntityService: the notes keep
// the order of the pins of the account.
func (s *Service) packedPinnedNotes(ctx context.Context, noteIDs []string, me *sqlc.User) ([]any, error) {
	if len(noteIDs) == 0 {
		return []any{}, nil
	}

	packer := currentNotePacker(s.pool)
	if packer == nil {
		return []any{}, nil
	}

	return packer.PackPinnedNotes(ctx, noteIDs, me)
}

// Relation returns the relation between two users.
//
// The rules are the ones of the upstream UserEntityService.getRelation.
func (s *Service) Relation(ctx context.Context, meID, targetID string) (*Relation, error) {
	relation := &Relation{ID: targetID, Notify: "none"}

	row, err := s.queries.UserRelationOfPair(ctx, sqlc.UserRelationOfPairParams{
		MeID:     meID,
		TargetID: targetID,
	})
	if err != nil {
		return nil, fmt.Errorf("user: read the relation: %w", err)
	}

	relation.IsFollowing = row.IsFollowing
	relation.IsFollowed = row.IsFollowed
	relation.HasPendingFollowRequestFromYou = row.HasPendingFollowRequestFromYou
	relation.HasPendingFollowRequestToYou = row.HasPendingFollowRequestToYou
	relation.IsBlocking = row.IsBlocking
	relation.IsBlocked = row.IsBlocked
	relation.IsMuted = row.IsMuted
	relation.IsRenoteMuted = row.IsRenoteMuted

	if relation.IsFollowing {
		following, err := s.queries.FollowingPair(ctx, sqlc.FollowingPairParams{
			FollowerID: meID,
			FolloweeID: targetID,
		})
		if err != nil {
			return nil, fmt.Errorf("user: read the following: %w", err)
		}
		relation.Following = &following
		if following.Notify != nil {
			relation.Notify = *following.Notify
		}
		relation.WithReplies = following.WithReplies
	}

	return relation, nil
}

// memo returns the memo the caller wrote about a user.
func (s *Service) memo(ctx context.Context, me *sqlc.User, targetID string) (*string, error) {
	if me == nil {
		return nil, nil
	}

	memo, err := s.queries.UserMemoOfPair(ctx, sqlc.UserMemoOfPairParams{
		MeID:     me.ID,
		TargetID: targetID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("user: read the memo: %w", err)
	}
	return &memo, nil
}

// pinnedNoteIDs returns the notes a user pinned, the newest first.
func (s *Service) pinnedNoteIDs(ctx context.Context, userID string) ([]string, error) {
	out, err := s.queries.UserPinnedNoteIDs(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("user: read the pinned notes: %w", err)
	}
	return out, nil
}

// packedRolesOf renders the roles of a user that every user may see, in the
// order the API answers with them.
func packedRolesOf(roles []Role) []packedRole {
	out := make([]packedRole, 0, len(roles))
	for _, role := range roles {
		if !role.IsPublic {
			continue
		}
		out = append(out, packedRole{
			ID:              role.ID,
			Name:            role.Name,
			Color:           role.Color,
			IconURL:         role.IconURL,
			Description:     role.Description,
			IsModerator:     IsModeratorRole(role, false),
			IsAdministrator: IsAdministratorRole(role),
			DisplayOrder:    role.DisplayOrder,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].DisplayOrder > out[j].DisplayOrder
	})
	return out
}

// securityKeysList returns the security keys of a user.
func (s *Service) securityKeysList(ctx context.Context, userID string, twoFactorEnabled bool) ([]map[string]any, error) {
	out := []map[string]any{}
	if !twoFactorEnabled {
		return out, nil
	}

	rows, err := s.queries.UserSecurityKeys(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("user: read the security keys: %w", err)
	}

	for _, row := range rows {
		out = append(out, map[string]any{
			"id":       row.ID,
			"name":     row.Name,
			"lastUsed": isoString(sqlc.Moment(row.LastUsed)),
		})
	}
	return out, nil
}

// hasPendingFollowRequest reports whether a user has a pending follow
// request.
func (s *Service) hasPendingFollowRequest(ctx context.Context, userID string) (bool, error) {
	count, err := s.queries.UserPendingFollowRequestCount(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("user: count the follow requests: %w", err)
	}
	return count > 0, nil
}

// LastStatusAts reads the moment of the newest note of each of the accounts.
//
// The moments are read once for a page of accounts rather than once for each
// account of it, because an account of a page asks a question the page
// already answered.
func (s *Service) LastStatusAts(ctx context.Context, userIDs []string) (map[string]any, error) {
	out := map[string]any{}
	if len(userIDs) == 0 {
		return out, nil
	}

	rows, err := s.queries.UsersNewestNotes(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("user: read the newest notes of the accounts: %w", err)
	}

	for _, row := range rows {
		moment, err := mid.ParseAID(row.ID)
		if err != nil {
			continue
		}
		out[row.UserID] = moment.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
	}

	return out, nil
}

// lastStatusAt reads the moment of the newest note of an account.
//
// The answer is the moment of the identifier of the note, the way the
// upstream backend reads the moment of a note out of the moment the
// identifier of it was made of.
func (s *Service) lastStatusAt(ctx context.Context, userID string) (any, error) {
	id, err := s.queries.UserLastNoteID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: read the newest note of the account: %w", err)
	}

	moment, err := mid.ParseAID(id)
	if err != nil {
		return nil, nil
	}
	return moment.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"), nil
}

// localEmojiName returns the name of an emoji of the local instance.
//
// A name that carries a host belongs to a remote instance, which this port
// does not have.
func localEmojiName(raw string) (string, bool) {
	if at := strings.IndexByte(raw, '@'); at >= 0 {
		return "", false
	}
	if raw == "" {
		return "", false
	}
	return raw, true
}

// AvatarURL returns the avatar of an account.
//
// The rules are the ones of the upstream UserEntityService: the avatar of the
// account when it has one, the icon of the instance when the account is the
// system account of the instance, and the icon of the account otherwise.
func (s *Service) AvatarURL(ctx context.Context, u *sqlc.User) (string, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return "", err
	}

	return s.avatarURL(u, instance), nil
}

// avatarURL returns the avatar of a user.
//
// The account of another instance holds the address of its avatar alone, and
// no file of the drive of the instance, so an account with an address and no
// file of its own shows the picture that the address names.
func (s *Service) avatarURL(u *sqlc.User, instance *meta.Meta) string {
	if u.AvatarURL != nil && *u.AvatarURL != "" {
		return *u.AvatarURL
	}

	// The system account of a local instance shows the icon of the
	// instance.
	if instance.IconURL != nil && IsSystemAccountUsername(u.Username) {
		return *instance.IconURL
	}

	return fmt.Sprintf("%s/identicon/%s@%s", s.cfg.URL, strings.ToLower(u.Username), s.cfg.Host)
}

// movedTo returns the identifier of the account the account moved to.
//
// The rules are the ones of the upstream UserEntityService: the answer holds
// the identifier of the account, and nothing when the account did not move.
func (s *Service) movedTo(u *sqlc.User) any {
	if u.MovedToURI == nil {
		return nil
	}

	id, ok := s.IDOfURI(*u.MovedToURI)
	if !ok {
		return nil
	}

	return id
}

// alsoKnownAs returns the identifiers of the accounts the account is known as.
//
// The rules are the ones of the upstream UserEntityService: the answer holds
// the identifiers of the accounts, and nothing when the account is not known
// as any account.
func (s *Service) alsoKnownAs(u *sqlc.User) any {
	addresses := sqlc.SplitSimpleArray(u.AlsoKnownAs)
	if len(addresses) == 0 {
		return nil
	}

	list := []any{}
	for _, address := range addresses {
		id, ok := s.IDOfURI(address)
		if !ok {
			continue
		}
		list = append(list, id)
	}

	return list
}

// avatarBlurhash returns the blurhash of the avatar of a user.
func avatarBlurhash(u *sqlc.User) *string {
	if u.AvatarID == nil {
		return nil
	}
	return u.AvatarBlurhash
}

// bannerURL returns the banner of a user.
//
// The account of another instance holds the address of its banner alone, and
// no file of the drive of the instance.
func bannerURL(u *sqlc.User) *string {
	if u.BannerURL != nil && *u.BannerURL != "" {
		return u.BannerURL
	}
	if u.BannerID == nil {
		return nil
	}
	return u.BannerURL
}

// bannerBlurhash returns the blurhash of the banner of a user.
func bannerBlurhash(u *sqlc.User) *string {
	if u.BannerID == nil {
		return nil
	}
	return u.BannerBlurhash
}

// onlineStatus returns the online status of a user.
//
// The thresholds are the ones of the upstream implementation: a user is
// online for ten minutes and active for three days.
func onlineStatus(u *sqlc.User, now time.Time) string {
	if u.HideOnlineStatus {
		return "unknown"
	}
	if !sqlc.HasMoment(u.LastActiveDate) {
		return "unknown"
	}

	elapsed := now.Sub(sqlc.Moment(u.LastActiveDate))
	switch {
	case elapsed < 10*time.Minute:
		return "online"
	case elapsed < 3*24*time.Hour:
		return "active"
	default:
		return "offline"
	}
}

// countForVisibility applies the visibility of the counters of a user.
//
// A counter is hidden unless the profile of the user is public, unless the
// caller is the user itself, unless the caller is a moderator, or unless the
// profile is visible to the followers and the caller follows the user.
func countForVisibility(visibility string, count int, isMe, iAmModerator bool, relation *Relation) int {
	if visibility == "public" || isMe || iAmModerator {
		return count
	}
	if visibility == "followers" && relation != nil && relation.IsFollowing {
		return count
	}
	return 0
}

// backupCodeStock reports how many backup codes are left.
func backupCodeStock(secrets []string) string {
	switch {
	case len(secrets) == 5:
		return "full"
	case len(secrets) > 0:
		return "partial"
	default:
		return "none"
	}
}

// isoString renders a time the way the JavaScript toISOString does.
func isoString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// isoTime renders a time that may be missing.
func isoTime(t pgtype.Timestamptz) any {
	if !t.Valid {
		return nil
	}
	return isoString(t.Time)
}

// packStatus renders a status the way the API answers.
func packStatus(status *sqlc.UserStatus) map[string]any {
	out := map[string]any{
		"presence": status.Presence,
	}
	if status.Emoji != nil {
		out["emoji"] = *status.Emoji
	}
	if status.Text != nil {
		out["text"] = *status.Text
	}
	if sqlc.HasMoment(status.ExpiresAt) {
		out["expiresAt"] = isoTime(status.ExpiresAt)
	}
	return out
}

// jsonValue decodes a JSON column, falling back to a default.

func jsonValue(raw []byte, fallback any) any {
	if len(raw) == 0 {
		return fallback
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return fallback
	}
	return out
}

// stringValue renders a nullable string.
func stringValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// int32Value renders a nullable number.
func int32Value(value *int32) any {
	if value == nil {
		return nil
	}
	return int(*value)
}

// stringSlice renders a list of strings, never as null.
func stringSlice(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// policyBool reads a boolean policy.
func policyBool(policies map[string]any, name string) bool {
	value, _ := policies[name].(bool)
	return value
}

// nonZeroFloat returns nil when the number is zero.
//
// The upstream implementation turns the zero values of the decorations into
// undefined, so that the field is left out of the JSON.
func nonZeroFloat(value *float64) *float64 {
	if value == nil || *value == 0 {
		return nil
	}
	return value
}

// nonZeroBool returns nil when the flag is false.
func nonZeroBool(value *bool) *bool {
	if value == nil || !*value {
		return nil
	}
	return value
}
