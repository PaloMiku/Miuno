/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/userstatus"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// PackCache holds what the packing of a batch of accounts shares.
//
// A timeline packs the notes of many accounts, and the packing of every
// account reads the settings of the instance, the privilege of the viewer and
// the roles of the account. The reads are the same for every account of the
// page, so they are read once for the batch rather than once per account.
//
// A cache belongs to one call and is not safe for concurrent use.
type PackCache struct {
	service *Service
	me      *sqlc.User

	instance     *meta.Meta
	instanceRead bool

	moderator     bool
	moderatorRead bool

	conditional     []Role
	conditionalRead bool

	assigned     map[string][]Role
	assignedRead bool

	// resolvedRoles holds the roles of the accounts already resolved in this
	// cache. The packing of a single account reads them for the badges, the
	// policies and the roles themselves, and each read would repeat the query
	// without this map.
	resolvedRoles map[string][]Role

	decorationURLs map[string]string
	emojiURLs      map[string]string

	// profiles holds the profiles of the batch, by the account. A nil value
	// is an account that holds no row, which is packed with the profile of an
	// account that set nothing.
	profiles     map[string]*sqlc.UserProfile
	profilesRead bool
	// pinned holds the pins of the batch, by the account, newest first.
	pinned     map[string][]string
	pinnedRead bool
	// statuses holds the statuses of the local accounts of the batch.
	statuses     map[string]*sqlc.UserStatus
	statusesRead bool
	// memos holds the memos the viewer wrote about the accounts of the batch.
	memos     map[string]string
	memosRead bool
	// relations holds the relation of the viewer to the accounts of the batch.
	relations     map[string]*Relation
	relationsRead bool
}

// NewPackCache returns the cache of the packing of a batch for the viewer.
func (s *Service) NewPackCache(me *sqlc.User) *PackCache {
	return &PackCache{service: s, me: me}
}

// Prefetch reads what every account of the batch shares.
//
// The detailed form of an account holds the profile, the pins and the status
// of it, and the reads of the batch are only made for a batch that packs the
// detailed form: a batch of the lightweight form reads nothing of them.
func (c *PackCache) Prefetch(ctx context.Context, users []*sqlc.User, schema Schema) error {
	if _, err := c.instanceOf(ctx); err != nil {
		return err
	}

	ids := make([]string, 0, len(users)+1)
	if c.me != nil {
		ids = append(ids, c.me.ID)
	}
	userIDs := make([]string, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
		userIDs = append(userIDs, u.ID)
	}
	userIDs = uniqueIDs(userIDs)
	if err := c.prefetchRoles(ctx, uniqueIDs(ids)); err != nil {
		return err
	}

	if schema == SchemaDetailed {
		if err := c.prefetchProfiles(ctx, userIDs); err != nil {
			return err
		}
		if err := c.prefetchPinned(ctx, userIDs); err != nil {
			return err
		}
		if err := c.prefetchStatuses(ctx, users); err != nil {
			return err
		}
		if err := c.prefetchMemos(ctx, userIDs); err != nil {
			return err
		}
		if err := c.prefetchRelations(ctx, userIDs); err != nil {
			return err
		}
	}

	if _, err := c.moderatorOf(ctx); err != nil {
		return err
	}
	if err := c.prefetchDecorations(ctx, users); err != nil {
		return err
	}
	return c.prefetchEmojis(ctx, users)
}

// prefetchProfiles reads the profiles of the batch in one query.
func (c *PackCache) prefetchProfiles(ctx context.Context, ids []string) error {
	if c.profilesRead {
		return nil
	}

	profiles := make(map[string]*sqlc.UserProfile, len(ids))
	for _, id := range ids {
		profiles[id] = nil
	}
	if len(ids) > 0 {
		rows, err := c.service.queries.UserProfilesOfIDs(ctx, ids)
		if err != nil {
			return fmt.Errorf("user: read the profiles: %w", err)
		}
		for i := range rows {
			profiles[rows[i].UserID] = &rows[i]
		}
	}

	c.profiles, c.profilesRead = profiles, true
	return nil
}

// profileOf reads the profile of an account, out of the batch when it is there.
func (c *PackCache) profileOf(ctx context.Context, userID string) (*sqlc.UserProfile, error) {
	if c.profilesRead {
		if profile, ok := c.profiles[userID]; ok {
			return profile, nil
		}
	}
	return c.service.Profile(ctx, userID)
}

// prefetchPinned reads the pins of the batch in one query.
func (c *PackCache) prefetchPinned(ctx context.Context, ids []string) error {
	if c.pinnedRead {
		return nil
	}

	pinned := make(map[string][]string, len(ids))
	for _, id := range ids {
		pinned[id] = []string{}
	}
	if len(ids) > 0 {
		rows, err := c.service.queries.UserPinnedNoteIDsOfUsers(ctx, ids)
		if err != nil {
			return fmt.Errorf("user: read the pins: %w", err)
		}
		for _, row := range rows {
			pinned[row.UserID] = append(pinned[row.UserID], row.NoteID)
		}
	}

	c.pinned, c.pinnedRead = pinned, true
	return nil
}

// pinnedNoteIDsOf reads the notes an account pinned, newest first.
func (c *PackCache) pinnedNoteIDsOf(ctx context.Context, userID string) ([]string, error) {
	if c.pinnedRead {
		if ids, ok := c.pinned[userID]; ok {
			return ids, nil
		}
	}
	return c.service.pinnedNoteIDs(ctx, userID)
}

// prefetchStatuses reads the statuses of the local accounts of the batch in one
// query.
func (c *PackCache) prefetchStatuses(ctx context.Context, users []*sqlc.User) error {
	if c.statusesRead {
		return nil
	}

	ids := make([]string, 0, len(users))
	for _, u := range users {
		if u.IsLocal() {
			ids = append(ids, u.ID)
		}
	}
	ids = uniqueIDs(ids)

	statuses := make(map[string]*sqlc.UserStatus, len(ids))
	for _, id := range ids {
		statuses[id] = nil
	}
	if len(ids) > 0 {
		rows, err := c.service.queries.UserStatusesOfIDs(ctx, ids)
		if err != nil {
			return fmt.Errorf("user: read the statuses: %w", err)
		}
		for i := range rows {
			statuses[rows[i].UserID] = &rows[i]
		}
	}

	c.statuses, c.statusesRead = statuses, true
	return nil
}

// statusOf reads the status of a local account, with the parts that ran out
// laid aside the way userstatus.Of lays them aside.
func (c *PackCache) statusOf(ctx context.Context, u *sqlc.User) (*sqlc.UserStatus, error) {
	if !u.IsLocal() {
		return nil, nil
	}
	if c.statusesRead {
		if status, ok := c.statuses[u.ID]; ok {
			if status == nil {
				return nil, nil
			}
			userstatus.Expire(status)
			return status, nil
		}
	}
	return userstatus.NewService(c.service.queries).Of(ctx, u.ID)
}

// prefetchMemos reads the memos the viewer wrote about the batch in one query.
func (c *PackCache) prefetchMemos(ctx context.Context, ids []string) error {
	if c.memosRead {
		return nil
	}

	memos := make(map[string]string, len(ids))
	for _, id := range ids {
		memos[id] = ""
	}
	if c.me != nil && len(ids) > 0 {
		rows, err := c.service.queries.UserMemosOfTargets(ctx, sqlc.UserMemosOfTargetsParams{
			MeID:      c.me.ID,
			TargetIDs: ids,
		})
		if err != nil {
			return fmt.Errorf("user: read the memos: %w", err)
		}
		for _, row := range rows {
			memos[row.TargetUserID] = row.Memo
		}
	}

	c.memos, c.memosRead = memos, true
	return nil
}

// memoOf reads the memo the viewer wrote about an account.
func (c *PackCache) memoOf(ctx context.Context, targetID string) (*string, error) {
	if c.me == nil {
		return nil, nil
	}
	if c.memosRead {
		if memo, ok := c.memos[targetID]; ok {
			if memo == "" {
				return nil, nil
			}
			return &memo, nil
		}
	}
	return c.service.memo(ctx, c.me, targetID)
}

// prefetchRelations reads the relations of the viewer to the batch in one
// query.
func (c *PackCache) prefetchRelations(ctx context.Context, ids []string) error {
	if c.relationsRead {
		return nil
	}

	relations := make(map[string]*Relation, len(ids))
	if c.me != nil {
		targets := make([]string, 0, len(ids))
		for _, id := range ids {
			if id != c.me.ID {
				targets = append(targets, id)
			}
		}
		if len(targets) > 0 {
			rows, err := c.service.queries.UserRelationsOfTargets(ctx, sqlc.UserRelationsOfTargetsParams{
				MeID:      c.me.ID,
				TargetIDs: targets,
			})
			if err != nil {
				return fmt.Errorf("user: read the relations: %w", err)
			}
			for _, row := range rows {
				relation := &Relation{
					ID:                             row.TargetID,
					Notify:                         "none",
					IsFollowing:                    row.IsFollowing,
					IsFollowed:                     row.IsFollowed,
					HasPendingFollowRequestFromYou: row.HasPendingFollowRequestFromYou,
					HasPendingFollowRequestToYou:   row.HasPendingFollowRequestToYou,
					IsBlocking:                     row.IsBlocking,
					IsBlocked:                      row.IsBlocked,
					IsMuted:                        row.IsMuted,
					IsRenoteMuted:                  row.IsRenoteMuted,
				}
				if row.Notify != nil {
					relation.Notify = *row.Notify
				}
				if row.WithReplies != nil {
					relation.WithReplies = *row.WithReplies
				}
				relations[row.TargetID] = relation
			}
		}
	}

	c.relations, c.relationsRead = relations, true
	return nil
}

// relationOf answers with the relation of the viewer to an account, out of the
// batch when it is there.
func (c *PackCache) relationOf(ctx context.Context, u *sqlc.User) (*Relation, error) {
	if c.me == nil || c.me.ID == u.ID {
		return nil, nil
	}
	if c.relationsRead {
		if relation, ok := c.relations[u.ID]; ok {
			return relation, nil
		}
	}
	return c.service.Relation(ctx, c.me.ID, u.ID)
}

// policiesOf answers with the policies of the account, over the roles of the
// batch.
func (c *PackCache) policiesOf(ctx context.Context, u *sqlc.User) (map[string]any, error) {
	instance, err := c.instanceOf(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := c.rolesOf(ctx, u)
	if err != nil {
		return nil, err
	}
	return policiesWith(instance, roles, c.service.cfg.MaxFileSize)
}

// packedRolesOf answers with the public roles of the account, over the roles of
// the batch.
func (c *PackCache) packedRolesOf(ctx context.Context, u *sqlc.User) ([]packedRole, error) {
	roles, err := c.rolesOf(ctx, u)
	if err != nil {
		return nil, err
	}
	return packedRolesOf(roles), nil
}

// instanceOf reads the settings of the instance once for the batch.
func (c *PackCache) instanceOf(ctx context.Context) (*meta.Meta, error) {
	if c.instanceRead {
		return c.instance, nil
	}

	instance, err := meta.Load(ctx, c.service.pool)
	if err != nil {
		return nil, err
	}
	c.instance, c.instanceRead = instance, true
	return instance, nil
}

// moderatorOf reports whether the viewer holds the moderator privilege.
func (c *PackCache) moderatorOf(ctx context.Context) (bool, error) {
	if c.moderatorRead {
		return c.moderator, nil
	}
	if c.me == nil {
		c.moderatorRead = true
		return false, nil
	}

	instance, err := c.instanceOf(ctx)
	if err != nil {
		return false, err
	}
	if instance.RootUserID != nil && *instance.RootUserID == c.me.ID {
		c.moderator, c.moderatorRead = true, true
		return true, nil
	}

	roles, err := c.rolesOf(ctx, c.me)
	if err != nil {
		return false, err
	}
	for _, role := range roles {
		if IsModeratorRole(role, true) {
			c.moderator = true
			break
		}
	}
	c.moderatorRead = true
	return c.moderator, nil
}

// prefetchRoles reads the roles of the accounts in one query each.
func (c *PackCache) prefetchRoles(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		c.assigned, c.assignedRead = map[string][]Role{}, true
		return nil
	}

	rows, err := c.service.queries.RoleAssignedOfUsers(ctx, ids)
	if err != nil {
		return fmt.Errorf("user: read the roles: %w", err)
	}

	roleIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		roleIDs = append(roleIDs, row.RoleID)
	}

	roles := []Role{}
	if ids := uniqueIDs(roleIDs); len(ids) > 0 {
		roles, err = c.service.queries.RoleOfIDs(ctx, ids)
		if err != nil {
			return fmt.Errorf("user: read the roles: %w", err)
		}
	}

	byID := make(map[string]Role, len(roles))
	for _, role := range roles {
		byID[role.ID] = role
	}

	assigned := make(map[string][]Role, len(rows))
	for _, row := range rows {
		role, ok := byID[row.RoleID]
		if !ok {
			continue
		}
		assigned[row.UserID] = append(assigned[row.UserID], role)
	}
	c.assigned, c.assignedRead = assigned, true
	return nil
}

// conditionalOf reads the roles that are assigned by a condition once.
func (c *PackCache) conditionalOf(ctx context.Context) ([]Role, error) {
	if c.conditionalRead {
		return c.conditional, nil
	}

	roles, err := c.service.conditionalRoles(ctx)
	if err != nil {
		return nil, err
	}
	c.conditional, c.conditionalRead = roles, true
	return roles, nil
}

// rolesOf returns the roles of an account, assigned and conditional.
func (c *PackCache) rolesOf(ctx context.Context, u *sqlc.User) ([]Role, error) {
	if roles, ok := c.resolvedRoles[u.ID]; ok {
		return roles, nil
	}

	var roles []Role
	if c.assignedRead {
		assigned := c.assigned[u.ID]
		conditional, err := c.conditionalOf(ctx)
		if err != nil {
			return nil, err
		}
		roles = assigned
		if len(conditional) > 0 {
			roles = append([]Role(nil), assigned...)
			for _, role := range conditional {
				formula, err := sqlc.JSONObject(role.CondFormula)
				if err != nil {
					return nil, fmt.Errorf("user: read the condition of the role: %w", err)
				}
				if evalCond(u, assigned, formula) {
					roles = append(roles, role)
				}
			}
		}
	} else {
		var err error
		roles, err = c.service.Roles(ctx, u.ID)
		if err != nil {
			return nil, err
		}
	}

	if c.resolvedRoles == nil {
		c.resolvedRoles = map[string][]Role{}
	}
	c.resolvedRoles[u.ID] = roles
	return roles, nil
}

// prefetchDecorations reads the decorations of the avatars of the batch.
func (c *PackCache) prefetchDecorations(ctx context.Context, users []*sqlc.User) error {
	ids := make([]string, 0, len(users))
	for _, u := range users {
		for _, decoration := range avatarDecorationsOf(u) {
			ids = append(ids, decoration.ID)
		}
	}

	ids = uniqueIDs(ids)
	if len(ids) == 0 {
		c.decorationURLs = map[string]string{}
		return nil
	}

	rows, err := c.service.queries.AvatarDecorationOfIDs(ctx, ids)
	if err != nil {
		return fmt.Errorf("user: read the avatar decorations: %w", err)
	}

	urls := make(map[string]string, len(rows))
	for _, row := range rows {
		urls[row.ID] = row.URL
	}
	c.decorationURLs = urls
	return nil
}

// decorationsOf renders the decorations of the avatar of an account.
func (c *PackCache) decorationsOf(ctx context.Context, u *sqlc.User) ([]packedAvatarDecoration, error) {
	used := avatarDecorationsOf(u)
	out := make([]packedAvatarDecoration, 0, len(used))
	if len(used) == 0 {
		return out, nil
	}

	urls := c.decorationURLs
	if urls == nil {
		ids := make([]string, 0, len(used))
		for _, decoration := range used {
			ids = append(ids, decoration.ID)
		}
		rows, err := c.service.queries.AvatarDecorationOfIDs(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("user: read the avatar decorations: %w", err)
		}
		urls = make(map[string]string, len(rows))
		for _, row := range rows {
			urls[row.ID] = row.URL
		}
		c.decorationURLs = urls
	}

	for _, decoration := range used {
		url, ok := urls[decoration.ID]
		if frame, builtin := builtinFrame(decoration.ID); builtin {
			url, ok = c.service.cfg.URL+frame.Path, true
		}
		if !ok {
			continue
		}
		out = append(out, packedAvatarDecoration{
			ID:      decoration.ID,
			Angle:   nonZeroFloat(decoration.Angle),
			FlipH:   nonZeroBool(decoration.FlipH),
			OffsetX: nonZeroFloat(decoration.OffsetX),
			OffsetY: nonZeroFloat(decoration.OffsetY),
			URL:     url,
		})
	}
	return out, nil
}

// prefetchEmojis reads the custom emojis of the batch in one query.
func (c *PackCache) prefetchEmojis(ctx context.Context, users []*sqlc.User) error {
	names := make([]string, 0, len(users))
	for _, u := range users {
		for _, raw := range u.Emojis {
			if name, ok := localEmojiName(raw); ok {
				names = append(names, name)
			}
		}
	}

	names = uniqueIDs(names)
	if len(names) == 0 {
		c.emojiURLs = map[string]string{}
		return nil
	}

	rows, err := c.service.queries.EmojisOfNames(ctx, names)
	if err != nil {
		return fmt.Errorf("user: read the emojis: %w", err)
	}

	urls := make(map[string]string, len(rows))
	for _, row := range rows {
		if row.PublicURL != "" {
			urls[row.Name] = row.PublicURL
			continue
		}
		urls[row.Name] = row.OriginalURL
	}
	c.emojiURLs = urls
	return nil
}

// emojisOf renders the custom emojis of an account.
func (c *PackCache) emojisOf(ctx context.Context, u *sqlc.User) (map[string]string, error) {
	out := map[string]string{}
	if len(u.Emojis) == 0 {
		return out, nil
	}

	names := make([]string, 0, len(u.Emojis))
	for _, raw := range u.Emojis {
		if name, ok := localEmojiName(raw); ok {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return out, nil
	}

	urls := c.emojiURLs
	if urls == nil {
		rows, err := c.service.queries.EmojisOfNames(ctx, uniqueIDs(names))
		if err != nil {
			return nil, fmt.Errorf("user: read the emojis: %w", err)
		}
		urls = make(map[string]string, len(rows))
		for _, row := range rows {
			if row.PublicURL != "" {
				urls[row.Name] = row.PublicURL
				continue
			}
			urls[row.Name] = row.OriginalURL
		}
		c.emojiURLs = urls
	}

	for _, name := range names {
		if url, ok := urls[name]; ok {
			out[name] = url
		}
	}
	return out, nil
}

// badgeRoles renders the roles of an account that are shown as badges.
func (c *PackCache) badgeRoles(ctx context.Context, u *sqlc.User, iAmModerator bool) ([]packedBadgeRole, error) {
	if u.Host != nil && *u.Host != "" {
		instance, err := c.instanceOf(ctx)
		if err != nil {
			return nil, err
		}
		if instance == nil || !instance.ShowRoleBadgesOfRemoteUsers {
			return []packedBadgeRole{}, nil
		}
	}

	roles, err := c.rolesOf(ctx, u)
	if err != nil {
		return nil, err
	}

	out := make([]packedBadgeRole, 0, len(roles))
	for _, role := range roles {
		if !role.AsBadge {
			continue
		}
		if !role.IsPublic && !iAmModerator {
			continue
		}
		out = append(out, packedBadgeRole{
			Name:         role.Name,
			IconURL:      role.IconURL,
			DisplayOrder: role.DisplayOrder,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].DisplayOrder > out[j].DisplayOrder
	})
	return out, nil
}

// avatarDecoration is one decoration an account wears.
type avatarDecoration struct {
	ID      string   `json:"id"`
	Angle   *float64 `json:"angle"`
	FlipH   *bool    `json:"flipH"`
	OffsetX *float64 `json:"offsetX"`
	OffsetY *float64 `json:"offsetY"`
}

// avatarDecorationsOf reads the decorations an account wears out of its row.
func avatarDecorationsOf(u *sqlc.User) []avatarDecoration {
	if len(u.AvatarDecorations) == 0 {
		return nil
	}

	var used []avatarDecoration
	if err := json.Unmarshal(u.AvatarDecorations, &used); err != nil {
		return nil
	}
	return used
}

// uniqueIDs answers the identifiers without the repetitions, in order.
func uniqueIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
