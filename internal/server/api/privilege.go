/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api

// Privilege is the set of instance wide privileges that a caller holds.
//
// The upstream backend answers the same question through the `isModerator` and
// `isAdministrator` of its RoleService, both of which read the roles of the
// account. The set is passed in here rather than looked up, so that the
// decision of an endpoint can be tested without a database.
type Privilege struct {
	// Moderator reports whether the account holds a role that grants the
	// moderator privilege.
	Moderator bool
	// Administrator reports whether the account holds a role that grants
	// the administrator privilege, or owns the instance.
	Administrator bool
	// Policies holds the policies of the roles of the caller, with the
	// default policies of the instance underneath them.
	//
	// It is nil for a caller whose privileges were read without the
	// policies, and for an endpoint that declares none of them.
	Policies map[string]any
}

// Denial names the reason why an endpoint refuses a caller.
type Denial int

const (
	// DenialNone means the endpoint takes the caller.
	DenialNone Denial = iota
	// DenialPrivilege means the endpoint needs the moderator privilege.
	DenialPrivilege
	// DenialAdministrator means the endpoint needs the administrator
	// privilege.
	DenialAdministrator
	// DenialPolicy means the endpoint needs a policy of the roles that the
	// caller does not hold.
	DenialPolicy
)

// NeedsPrivilege reports whether the endpoint declares a privilege.
//
// A caller that holds no privilege is refused by such an endpoint, and an
// endpoint that declares nothing is never refused here. The declaration is the
// only thing this asks about: whether the caller holds the privilege is the
// business of DenialOf.
//
// This is the whole of the privilege the upstream backend names in its `meta`
// export: it declares `requireModerator` and `requireAdmin` and no third field,
// and an endpoint that needs a privilege declares one of the two.
func (s Spec) NeedsPrivilege() bool {
	return s.RequireModerator || s.RequireAdmin
}

// NeedsPolicy reports whether the endpoint declares a policy of the roles.
//
// The policies are a second gate, not a wider one: the upstream backend asks
// them for the endpoints of the moderation that a role other than the
// moderator may also reach, and it judges a caller that did not sign in by the
// default policies of the instance.
func (s Spec) NeedsPolicy() bool {
	return s.RequiredRolePolicy != ""
}

// NeedsCredential reports whether the endpoint refuses an anonymous caller.
//
// The declaration of the credential, the privilege and the policy are three
// ways of asking for the caller, and the runtime refuses an anonymous caller
// for each of them, so a description of the API that tells the truth about the
// authentication says the same thing.
func (s Spec) NeedsCredential() bool {
	return s.RequireCredential || s.NeedsPrivilege() || s.NeedsPolicy()
}

// DenialOf reports whether the endpoint refuses a caller that holds the given
// privileges.
//
// An administrator passes RequireModerator, because an administrator is a
// moderator as well; the comment of the field says so, and the upstream
// RoleService answers both questions from the same list of roles. A moderator
// does not pass RequireAdmin.
//
// RequireAdmin wins when an endpoint declares both, because it is the narrower
// of the two: an endpoint that says both is an endpoint that needs the
// administrator, not one that accepts either.
//
// The policy is asked last and is passed by an administrator, which is the
// rule of the upstream ApiCallService: it reads the policies of the roles only
// when the caller holds no administrator role.
func (s Spec) DenialOf(p Privilege) Denial {
	switch {
	case s.RequireAdmin:
		if !p.Administrator {
			return DenialAdministrator
		}
	case s.RequireModerator:
		if !p.Moderator && !p.Administrator {
			return DenialPrivilege
		}
	}

	return s.policyDenial(p)
}

// policyDenial reports whether the caller holds the policy of the endpoint.
//
// The policy is read as a switch: a caller holds it or holds it not.
//
// The administrator of the instance is exempt from it: the upstream backend
// asks the policy of the endpoint only of a caller that is not the
// administrator of the instance, and the administrator passes it by the
// privilege alone.
//
// Source: packages/backend/src/server/api/ApiCallService.ts
func (s Spec) policyDenial(p Privilege) Denial {
	if s.RequiredRolePolicy == "" || p.Administrator {
		return DenialNone
	}

	if allowed, _ := p.Policies[s.RequiredRolePolicy].(bool); allowed {
		return DenialNone
	}
	return DenialPolicy
}
