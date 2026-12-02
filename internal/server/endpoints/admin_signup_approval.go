/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/invite"
	"github.com/PaloMiku/miuno/internal/core/mail"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/signupapproval"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The endpoints here are the queue of the signup that waits for the approval
// of a moderator.
//
// The upstream backend has no endpoint of the three, because it took the
// approval of a signup out when it let the verification of the address of the
// mail answer for it. The switch is kept by the port, and an instance that
// holds a signup for days needs the two things the upstream backend answered
// with a mail: a list a moderator reads, and one request that answers many
// signups at once.
//
// An answer is mailed to the signup when the instance sends mail, and it is
// recorded in the log of the moderators either way. A signup that was turned
// down has no account to carry a notification, and a signup that was let in
// has one only after the answer, so the notification of it is the mail.

// adminSignupApprovalList lists the signup that waits for an approval.
func adminSignupApprovalList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	pending, err := signupapproval.New(req.Deps.Queries).List(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(pending))
	for i := range pending {
		out = append(out, packPendingApproval(&pending[i]))
	}
	return out, nil
}

// adminSignupApprovalApprove makes the accounts of the given signup.
//
// One signup that cannot be made does not hold back the others: an
// administrator answers a page of requests in one action, and a name that was
// taken while the page was open is an answer about that name only.
func adminSignupApprovalApprove(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	ids, err := stringListParam(req.Params, "ids")
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, apierr.NewInvalidParam()
	}

	pending := signupapproval.New(req.Deps.Queries)
	accounts := req.Deps.Users
	tickets := req.Deps.Invites
	logs := moderationlog.New(req.Deps.Queries)
	mailer := req.Deps.Mails

	succeeded := []string{}
	failed := []map[string]any{}

	for _, id := range ids {
		if err := approveOne(ctx, req, me.ID, id, pending, accounts, tickets, logs, mailer); err != nil {
			failed = append(failed, map[string]any{"id": id, "error": err.Error()})
			continue
		}
		succeeded = append(succeeded, id)
	}

	return map[string]any{"succeeded": succeeded, "failed": failed}, nil
}

// approveOne makes the account of one signup, clears the signup and tells the
// person that the account exists.
func approveOne(
	ctx context.Context,
	req *api.Request,
	moderatorID, id string,
	pending *signupapproval.Service,
	accounts *user.Service,
	tickets *invite.Service,
	logs *moderationlog.Service,
	mailer *mail.Service,
) error {
	target, err := pending.Find(ctx, id)
	if err != nil {
		return err
	}
	if target == nil {
		return errors.New("no such signup")
	}

	// The name is checked again, because the list a moderator reads may be a
	// page that was read before an account took the name.
	if err := accounts.CheckUsername(ctx, user.SignupOptions{Username: target.Username}); err != nil {
		return err
	}

	hash := target.Password

	created, _, err := accounts.Signup(ctx, user.SignupOptions{
		Username:     target.Username,
		PasswordHash: &hash,
	})
	if err != nil {
		return err
	}

	if target.Email != nil && *target.Email != "" {
		// The address is marked verified, because the instance answers a
		// signup with an approval rather than with a mail: an address that
		// stays unverified would be free for a second signup, and the person
		// who asked has no way of verifying it after the fact.
		if err := req.Deps.Queries.UserProfileEmailSetVerified(ctx, sqlc.UserProfileEmailSetVerifiedParams{
			Email:  *target.Email,
			UserID: created.ID,
		}); err != nil {
			return err
		}
	}

	// The invitation code belongs to the account that the moderator let in.
	if ticket, err := tickets.FindByPendingUser(ctx, id); err != nil {
		return err
	} else if ticket != nil {
		if err := tickets.Use(ctx, ticket.ID, created.ID); err != nil {
			return err
		}
	}

	if _, err := pending.Delete(ctx, id); err != nil {
		return err
	}

	if err := logs.Log(ctx, moderatorID, "approveSignup", map[string]any{
		"id":       id,
		"username": target.Username,
	}); err != nil {
		return err
	}

	if target.Email != nil && *target.Email != "" {
		notifySignupApproval(ctx, mailer, req, *target.Email, target.Username, true, "")
	}

	return nil
}

// adminSignupApprovalReject takes the given signup away.
func adminSignupApprovalReject(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	ids, err := stringListParam(req.Params, "ids")
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, apierr.NewInvalidParam()
	}

	note, _ := req.Params.String("note")

	pending := signupapproval.New(req.Deps.Queries)
	tickets := req.Deps.Invites
	logs := moderationlog.New(req.Deps.Queries)
	mailer := req.Deps.Mails

	succeeded := []string{}
	failed := []map[string]any{}

	for _, id := range ids {
		target, err := pending.Find(ctx, id)
		if err != nil {
			failed = append(failed, map[string]any{"id": id, "error": err.Error()})
			continue
		}
		if target == nil {
			failed = append(failed, map[string]any{"id": id, "error": "no such signup"})
			continue
		}

		// The code of the invitation is given back, because the account it
		// was held for will never exist.
		if ticket, err := tickets.FindByPendingUser(ctx, id); err != nil {
			failed = append(failed, map[string]any{"id": id, "error": err.Error()})
			continue
		} else if ticket != nil {
			if err := tickets.Release(ctx, ticket.ID); err != nil {
				failed = append(failed, map[string]any{"id": id, "error": err.Error()})
				continue
			}
		}

		if _, err := pending.Delete(ctx, id); err != nil {
			failed = append(failed, map[string]any{"id": id, "error": err.Error()})
			continue
		}

		if err := logs.Log(ctx, me.ID, "rejectSignup", map[string]any{
			"id":       id,
			"username": target.Username,
			"note":     note,
		}); err != nil {
			failed = append(failed, map[string]any{"id": id, "error": err.Error()})
			continue
		}

		if target.Email != nil && *target.Email != "" {
			notifySignupApproval(ctx, mailer, req, *target.Email, target.Username, false, note)
		}

		succeeded = append(succeeded, id)
	}

	return map[string]any{"succeeded": succeeded, "failed": failed}, nil
}

// notifySignupApproval writes to the address of a signup that a moderator
// answered it.
//
// A failure of the mail does not fail the answer, because the signup is gone
// either way and the log of the moderators holds the record of it.
func notifySignupApproval(
	ctx context.Context,
	mailer *mail.Service,
	req *api.Request,
	address, username string,
	approved bool,
	note string,
) {
	subject := "Your request of an account was turned down"
	body := "The moderator of this instance turned down your request of an account."
	text := "The moderator of this instance turned down your request of an account."
	if approved {
		subject = "Your account is ready"
		body = "The moderator of this instance let in the account you asked for. You may sign in now."
		text = "The moderator of this instance let in the account you asked for. You may sign in now."
	}
	if strings.TrimSpace(note) != "" {
		body += "<br><br>" + note
		text += "\n\n" + note
	}
	body += "<br><br>" + username
	text += "\n\n" + username

	if err := mailer.Send(ctx, address, subject, body, text); err != nil {
		loggerOf(req).Error("the mail of the answer to a signup could not be sent", "error", err)
	}
}

// packPendingApproval renders a signup that waits, as the administration reads
// it.
func packPendingApproval(pending *signupapproval.Pending) map[string]any {
	return map[string]any{
		"id":        pending.ID,
		"username":  pending.Username,
		"email":     pending.Email,
		"reason":    pending.Reason,
		"createdAt": pending.CreatedAt().UTC().Format("2006-01-02T15:04:05.000Z"),
	}
}
