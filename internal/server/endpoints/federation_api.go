/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The sorts of the list of the instances of the federation.
//
// The rules are the ones of the upstream param definition of the
// federation/instances endpoint.
//
// Source: packages/backend/src/server/api/endpoints/federation/instances.ts
var federationInstanceSorts = []string{
	"+pubSub",
	"-pubSub",
	"+notes",
	"-notes",
	"+users",
	"-users",
	"+following",
	"-following",
	"+followers",
	"-followers",
	"+firstRetrievedAt",
	"-firstRetrievedAt",
	"+latestRequestReceivedAt",
	"-latestRequestReceivedAt",
}

// federationFollowers shows the followers that live on the given instance.
//
// The rules are the ones of the upstream federation/followers endpoint: the
// list holds the relations whose followee lives on the instance, and only a
// moderator sees the relations of the accounts that are not visible.
//
// Source: packages/backend/src/server/api/endpoints/federation/followers.ts
func federationFollowers(ctx context.Context, req *api.Request) (any, error) {
	host, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	limit, err := readFederationLimitParam(req.Params)
	if err != nil {
		return nil, err
	}

	me, err := optionalCaller(ctx, req)
	if err != nil {
		return nil, err
	}

	iAmModerator, err := isModerator(ctx, req, me)
	if err != nil {
		return nil, err
	}

	// The upstream backend reads the relations whose followee lives on the
	// instance.
	//
	// Source: packages/backend/src/server/api/endpoints/federation/followers.ts
	relations, err := listRelationsOfHost(ctx, req, true, host, limit)
	if err != nil {
		return nil, err
	}

	return packRelations(ctx, req, relations, me, iAmModerator, "followers")
}

// federationFollowing shows the accounts that the given instance follows.
//
// The rules are the ones of the upstream federation/following endpoint: the
// list holds the relations whose follower lives on the instance, and only a
// moderator sees the relations of the accounts that are not visible.
//
// Source: packages/backend/src/server/api/endpoints/federation/following.ts
func federationFollowing(ctx context.Context, req *api.Request) (any, error) {
	host, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	limit, err := readFederationLimitParam(req.Params)
	if err != nil {
		return nil, err
	}

	me, err := optionalCaller(ctx, req)
	if err != nil {
		return nil, err
	}

	iAmModerator, err := isModerator(ctx, req, me)
	if err != nil {
		return nil, err
	}

	// The upstream backend reads the relations whose follower lives on the
	// instance.
	//
	// Source: packages/backend/src/server/api/endpoints/federation/following.ts
	relations, err := listRelationsOfHost(ctx, req, false, host, limit)
	if err != nil {
		return nil, err
	}

	return packRelations(ctx, req, relations, me, iAmModerator, "following")
}

// federationInstances shows the instances of the federation.
//
// The rules are the ones of the upstream federation/instances endpoint: the
// filters of the parameters narrow the list down, and the sort names the
// column the list is ordered by.
//
// Source: packages/backend/src/server/api/endpoints/federation/instances.ts
func federationInstances(ctx context.Context, req *api.Request) (any, error) {
	opts := federatedinstance.ListOptions{
		Limit: 30,
	}

	if raw, present := req.Params["host"]; present && raw != nil {
		host, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.Host = &host
	}

	for _, filter := range []struct {
		name   string
		target **bool
	}{
		{"blocked", &opts.Blocked},
		{"bubble", &opts.Bubble},
		{"notResponding", &opts.NotResponding},
		{"suspended", &opts.Suspended},
		{"silenced", &opts.Silenced},
		{"federating", &opts.Federating},
		{"subscribing", &opts.Subscribing},
		{"publishing", &opts.Publishing},
	} {
		raw, present := req.Params[filter.name]
		if !present || raw == nil {
			continue
		}
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		*filter.target = &value
	}

	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Limit = int(value)
	}

	if raw, present := req.Params["offset"]; present {
		value, ok := raw.(float64)
		if !ok || !validOffset(value) {
			return nil, apierr.NewInvalidParam()
		}
		opts.Offset = int(value)
	}

	if raw, present := req.Params["sort"]; present && raw != nil {
		sort, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		found := false
		for _, candidate := range federationInstanceSorts {
			if candidate == sort {
				found = true
				break
			}
		}
		if !found {
			return nil, apierr.NewInvalidParam()
		}
		opts.Sort = sort
	}

	me, err := optionalCaller(ctx, req)
	if err != nil {
		return nil, err
	}

	iAmModerator, err := isModerator(ctx, req, me)
	if err != nil {
		return nil, err
	}

	if opts.Bubble != nil {
		var userID *string
		if me != nil {
			userID = &me.ID
		}
		policies, err := req.Deps.Users.PoliciesOf(ctx, userID)
		if err != nil {
			return nil, err
		}
		administrator := false
		if me != nil {
			administrator, err = req.Deps.Users.IsAdministrator(ctx, me.ID)
			if err != nil {
				return nil, err
			}
		}
		if available, _ := policies["btlAvailable"].(bool); !available && !administrator {
			opts.Bubble = nil
		}
	}

	service := req.Deps.FederatedInstances

	instances, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	service.RefreshMetadataIfNeeded(ctx, instances)
	return service.PackMany(ctx, instances, iAmModerator)
}

// federationShowInstance shows one instance of the federation.
//
// The rules are the ones of the upstream federation/show-instance endpoint: the
// answer holds nothing when the instance of the federation does not know the
// host.
//
// Source: packages/backend/src/server/api/endpoints/federation/show-instance.ts
func federationShowInstance(ctx context.Context, req *api.Request) (any, error) {
	host, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	me, err := optionalCaller(ctx, req)
	if err != nil {
		return nil, err
	}

	iAmModerator, err := isModerator(ctx, req, me)
	if err != nil {
		return nil, err
	}

	service := req.Deps.FederatedInstances

	instance, err := service.Fetch(ctx, host)
	if err != nil {
		return nil, err
	}
	if instance == nil {
		// The upstream backend answers with a null value, because the schema
		// of the answer allows it.
		//
		// Source: packages/backend/src/server/api/endpoints/federation/show-instance.ts
		return json.RawMessage("null"), nil
	}

	service.RefreshMetadataIfNeeded(ctx, []*federatedinstance.Instance{instance})
	return service.Pack(ctx, instance, iAmModerator)
}

// federationStats shows the instances of the federation that carry the most
// of the traffic.
//
// The rules are the ones of the upstream federation/stats endpoint: the
// answer holds the instances that follow the instance, the instances that the
// instance follows, and the number of the accounts of the other instances.
//
// Source: packages/backend/src/server/api/endpoints/federation/stats.ts
func federationStats(ctx context.Context, req *api.Request) (any, error) {
	limit, err := readFederationLimitParam(req.Params)
	if err != nil {
		return nil, err
	}

	me, err := optionalCaller(ctx, req)
	if err != nil {
		return nil, err
	}

	iAmModerator, err := isModerator(ctx, req, me)
	if err != nil {
		return nil, err
	}

	service := req.Deps.FederatedInstances

	topSub, err := service.List(ctx, federatedinstance.ListOptions{
		Sort:  "+followers",
		Limit: limit,
	})
	if err != nil {
		return nil, err
	}

	topPub, err := service.List(ctx, federatedinstance.ListOptions{
		Sort:  "+following",
		Limit: limit,
	})
	if err != nil {
		return nil, err
	}

	allSubCount, allPubCount, err := countFederationRelations(ctx, req)
	if err != nil {
		return nil, err
	}

	var gotSubCount, gotPubCount int32
	for _, instance := range topSub {
		gotSubCount += instance.FollowersCount
	}
	for _, instance := range topPub {
		gotPubCount += instance.FollowingCount
	}

	otherFollowers := allSubCount - gotSubCount
	if otherFollowers < 0 {
		otherFollowers = 0
	}
	otherFollowing := allPubCount - gotPubCount
	if otherFollowing < 0 {
		otherFollowing = 0
	}

	packedSub, err := service.PackMany(ctx, topSub, iAmModerator)
	if err != nil {
		return nil, err
	}
	packedPub, err := service.PackMany(ctx, topPub, iAmModerator)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"topSubInstances":     packedSub,
		"otherFollowersCount": otherFollowers,
		"topPubInstances":     packedPub,
		"otherFollowingCount": otherFollowing,
	}, nil
}

// federationUpdateRemoteUser reads the metadata of a remote account again.
//
// The rules are the ones of the upstream federation/update-remote-user
// endpoint: the account has to live on another instance, and the instance
// reads its document again.
//
// Source: packages/backend/src/server/api/endpoints/federation/update-remote-user.ts
func federationUpdateRemoteUser(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	target, err := req.Deps.Users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, apierr.NewNoSuchUser()
	}
	if target.IsLocal() {
		return nil, apierr.NewInvalidParam()
	}
	if target.URI == nil || *target.URI == "" {
		return nil, apierr.NewNoSuchUser()
	}

	if err := refreshRemoteUser(ctx, req, *target.URI); err != nil {
		return nil, err
	}

	return nil, nil
}

// federationUsers shows the accounts that live on the given instance.
//
// The rules are the ones of the upstream federation/users endpoint: the list
// holds the accounts of the instance, and it is ordered like every other
// list of the port.
//
// Source: packages/backend/src/server/api/endpoints/federation/users.ts
func federationUsers(ctx context.Context, req *api.Request) (any, error) {
	host, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	limit, err := readFederationLimitParam(req.Params)
	if err != nil {
		return nil, err
	}

	me, err := optionalCaller(ctx, req)
	if err != nil {
		return nil, err
	}

	users, err := listUsersOfHost(ctx, req, host, limit)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for _, account := range users {
		packed, err := packRemoteUser(ctx, req, account, me)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// listRelationsOfHost returns the relations of the federation whose follower
// or whose followee lives on the given instance.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
//
// Source: packages/backend/src/server/api/endpoints/federation/followers.ts,
// packages/backend/src/server/api/endpoints/federation/following.ts
func listRelationsOfHost(ctx context.Context, req *api.Request, followers bool, host string, limit int) ([]*sqlc.Following, error) {
	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return nil, err
	}
	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return nil, err
	}

	bounds := pagination.Resolve(pagination.Params{
		SinceID:   stringParam(req.Params, "sinceId"),
		UntilID:   stringParam(req.Params, "untilId"),
		SinceDate: sinceDate,
		UntilDate: untilDate,
	})

	var rows []sqlc.Following
	if followers {
		rows, err = req.Deps.Queries.FederationFollowersOfHost(ctx, sqlc.FederationFollowersOfHostParams{
			Host:      &host,
			SinceID:   bounds.SinceID,
			UntilID:   bounds.UntilID,
			Ascending: bounds.Ascending,
			Limit:     int32(limit),
		})
	} else {
		rows, err = req.Deps.Queries.FederationFollowingOfHost(ctx, sqlc.FederationFollowingOfHostParams{
			Host:      &host,
			SinceID:   bounds.SinceID,
			UntilID:   bounds.UntilID,
			Ascending: bounds.Ascending,
			Limit:     int32(limit),
		})
	}
	if err != nil {
		return nil, fmt.Errorf("endpoints: read the relations of the federation: %w", err)
	}

	out := make([]*sqlc.Following, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// packRelations renders the relations of the federation as the upstream
// backend renders them.
//
// The rules are the ones of the upstream
// QueryService.generateFollowingRelationVisibilityQuery: a caller who is no
// moderator sees only the relations that are visible, and the account that
// holds them is always packed.
//
// Source: packages/backend/src/core/QueryService.ts,
// packages/backend/src/core/entities/FollowingEntityService.ts
func packRelations(ctx context.Context, req *api.Request, relations []*sqlc.Following, me *sqlc.User, iAmModerator bool, kind string) (any, error) {
	service := followingService(req)

	visible := make([]*sqlc.Following, 0, len(relations))
	for _, relation := range relations {
		if !iAmModerator {
			ok, err := relationVisibleTo(ctx, req, relation, kind, me)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		visible = append(visible, relation)
	}

	// The accounts of the relations are read and packed for the whole page.
	packed, err := service.PackMany(ctx, visible, me, followingPackOptions())
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// packRemoteUser renders an account of another instance as the upstream
// backend renders it.
//
// The rules are the ones of the upstream UserEntityService.pack: the answer
// holds the host of the account, the address of it, and the moment it was
// read for the last time.
//
// The service of the users of the port always writes a null host, because the
// port had no federation when it was written, so the endpoints of the
// federation fill the federated fields of the account in here.
//
// Source: packages/backend/src/core/entities/UserEntityService.ts
func packRemoteUser(ctx context.Context, req *api.Request, account *sqlc.User, me *sqlc.User) (map[string]any, error) {
	packed, err := req.Deps.Users.Pack(ctx, account, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	if account.Host != nil {
		packed["host"] = *account.Host
	}
	if account.URI != nil {
		packed["uri"] = *account.URI
	}
	if sqlc.HasMoment(account.LastFetchedAt) {
		packed["lastFetchedAt"] = isoTime(sqlc.Moment(account.LastFetchedAt))
	}

	return packed, nil
}

// listUsersOfHost returns the accounts that live on the given instance.
//
// The pagination is the one of the upstream QueryService.makePaginationQuery.
//
// Source: packages/backend/src/server/api/endpoints/federation/users.ts
func listUsersOfHost(ctx context.Context, req *api.Request, host string, limit int) ([]*sqlc.User, error) {
	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return nil, err
	}
	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return nil, err
	}

	bounds := pagination.Resolve(pagination.Params{
		SinceID:   stringParam(req.Params, "sinceId"),
		UntilID:   stringParam(req.Params, "untilId"),
		SinceDate: sinceDate,
		UntilDate: untilDate,
	})

	rows, err := req.Deps.Queries.FederationUsersOfHost(ctx, sqlc.FederationUsersOfHostParams{
		Host:      &host,
		SinceID:   bounds.SinceID,
		UntilID:   bounds.UntilID,
		Ascending: bounds.Ascending,
		Limit:     int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("endpoints: read the accounts of the instance: %w", err)
	}

	out := make([]*sqlc.User, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// countFederationRelations counts the relations of the federation.
//
// The rules are the ones of the upstream federation/stats endpoint: the count
// of the followers holds the relations whose followee lives on another
// instance, and the count of the following holds the relations whose
// follower lives on another instance.
//
// Source: packages/backend/src/server/api/endpoints/federation/stats.ts
func countFederationRelations(ctx context.Context, req *api.Request) (int32, int32, error) {
	row, err := req.Deps.Queries.FederationCountRelations(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("endpoints: count the relations of the federation: %w", err)
	}
	return int32(row.Subscribers), int32(row.Publishers), nil
}

// readFederationLimitParam reads the number of the rows of a list of the
// federation.
//
// The rules are the ones of the upstream param definitions of the endpoints of
// the federation: the limit is between one and a hundred, and it is ten when
// the client sends none.
//
// Source: packages/backend/src/server/api/endpoints/federation/followers.ts
func readFederationLimitParam(params api.Params) (int, error) {
	raw, present := params["limit"]
	if !present {
		return 10, nil
	}
	value, ok := raw.(float64)
	if !ok || value < 1 || value > 100 {
		return 0, apierr.NewInvalidParam()
	}
	return int(value), nil
}

// optionalCaller returns the authenticated caller of a request, and nothing
// when the request is anonymous.
//
// The rules are the ones of the upstream ApiCallService: an endpoint that does
// not ask for a credential serves anonymous callers too.
func optionalCaller(ctx context.Context, req *api.Request) (*sqlc.User, error) {
	if req.User == nil {
		return nil, nil
	}
	return requireUser(ctx, req)
}

// isModerator reports whether the caller holds the moderator privilege.
//
// The upstream backend asks the service of the roles whether the caller is a
// moderator, and it lets the caller see everything when it is.
func isModerator(ctx context.Context, req *api.Request, me *sqlc.User) (bool, error) {
	if me == nil {
		return false, nil
	}
	return req.Deps.Users.IsModerator(ctx, me.ID)
}

// stringParam reads a parameter that holds a text, and it holds nothing when
// the client sends none.
//
// The rules are the ones of the upstream param definitions of the endpoints of
// the federation: the pagination of the lists of the federation takes the
// identifiers of the rows and the moments of them.
func stringParam(params api.Params, name string) *string {
	raw, present := params[name]
	if !present || raw == nil {
		return nil
	}
	value, ok := raw.(string)
	if !ok || value == "" {
		return nil
	}
	return &value
}
