/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/captcha"
	"github.com/PaloMiku/miuno/internal/core/account"
	"github.com/PaloMiku/miuno/internal/core/invite"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/signupapproval"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/passwd"
	"github.com/PaloMiku/miuno/internal/secure"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// signup creates an account.
//
// The rules are the ones of the upstream SignupApiService.
//
// The upstream backend registers this route outside of the API call service,
// so a failure is answered by the default error handler of the web framework
// and not by the API error envelope.
//
// The upstream implementation asks for a verified address of mail when the
// instance needs one. It then makes a signup that waits for the mail and
// answers with 204, so that the client waits for the mail before it signs the
// account in.
//
// An instance that asks for the approval of a moderator holds the signup in
// the queue of the moderators instead and answers the same 204, because the
// account of it is made when a moderator answers rather than while the client
// waits. The approval is read first: an instance that asks for both would
// otherwise make the account as soon as the mail answered.
func signup(ctx context.Context, req *api.Request) (any, error) {
	settings, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}

	// The upstream implementation asks the provider of the captcha whether the
	// answer of the client is a good one, before it does anything else.
	if err := captcha.NewService().Verify(ctx, captcha.SettingsOf(settings), captchaAnswers(req.Params)); err != nil {
		return nil, captchaRawError(err)
	}

	username, _ := req.Params.String("username")

	// The upstream implementation checks the address of the mail of the
	// signup before it does anything else.
	address := ""
	if settings.EmailRequiredForSignup {
		value, ok := req.Params.String("emailAddress")
		if !ok || value == "" {
			return nil, &api.RawError{StatusCode: http.StatusBadRequest}
		}
		address = value

		available, _, err := req.Deps.Instances.
			EmailAvailable(ctx, address)
		if err != nil {
			return nil, err
		}
		if !available {
			return nil, &api.RawError{StatusCode: http.StatusBadRequest}
		}
	}

	// The upstream implementation demands an invitation code when the
	// registration is disabled.
	tickets := req.Deps.Invites

	ticket, err := reserveTicket(ctx, tickets, settings, req)
	if err != nil {
		return nil, err
	}

	// The instance may hold a signup for the approval of a moderator.
	//
	// The approval is read before the mail, because a signup of an instance
	// that asks for both would otherwise make the account as soon as the mail
	// answered, and the approval would be a switch that opens nothing.
	if settings.ApprovalRequiredForRegistration {
		if err := signupWaitingForApproval(ctx, req, tickets, ticket, username, address); err != nil {
			// The code of the invitation is given back, so that a signup
			// that fails does not waste it.
			if ticket != nil {
				if err := tickets.Release(ctx, ticket.ID); err != nil {
					return nil, err
				}
			}
			return nil, err
		}

		return nil, nil
	}

	if settings.EmailRequiredForSignup {
		if err := signupWaitingForMail(ctx, req, tickets, ticket, username, address); err != nil {
			// The code of the invitation is given back, so that a signup
			// that fails does not waste it.
			if ticket != nil {
				if err := tickets.Release(ctx, ticket.ID); err != nil {
					return nil, err
				}
			}
			return nil, err
		}

		return nil, nil
	}

	password, hasPassword := req.Params.String("password")

	var plain *string
	if hasPassword {
		plain = &password
	}

	service := req.Deps.Users

	created, secret, err := service.Signup(ctx, user.SignupOptions{
		Username: username,
		Password: plain,
	})
	if err != nil {
		// The code of the invitation is given back, so that a signup that
		// fails does not waste it.
		if ticket != nil {
			if err := tickets.Release(ctx, ticket.ID); err != nil {
				return nil, err
			}
		}
		return nil, &api.RawError{
			StatusCode: http.StatusBadRequest,
			Body:       rawErrorBody(http.StatusBadRequest, "Error: "+err.Error()),
		}
	}

	// The code of the invitation belongs to the account that used it.
	if ticket != nil {
		if err := tickets.Use(ctx, ticket.ID, created.ID); err != nil {
			return nil, err
		}
	}

	packed, err := service.Pack(ctx, created, user.PackOptions{
		Schema:         user.SchemaMeDetailed,
		IncludeSecrets: true,
		Me:             created,
	})
	if err != nil {
		return nil, err
	}
	packed["token"] = secret

	return packed, nil
}

// signupWaitingForMail makes a signup that waits for a mail.
//
// The rules are the ones of the upstream SignupApiService: the name of the
// account is checked before the mail goes out, the password is hashed and
// kept with the address of the mail until the client answers with the code of
// the mail, and the answer of the call is 204.
//
// The upstream implementation does not check the password here, because the
// account is made later with the hash of it.
func signupWaitingForMail(
	ctx context.Context,
	req *api.Request,
	tickets *invite.Service,
	ticket *sqlc.RegistrationTicket,
	username, address string,
) error {
	accounts := account.New(req.Deps.Pool, req.Deps.Queries)
	users := req.Deps.Users

	// The upstream implementation refuses a name that an account uses, a name
	// that an account used before and a name that the instance keeps.
	if err := users.CheckUsername(ctx, user.SignupOptions{Username: username}); err != nil {
		return &api.RawError{
			StatusCode: http.StatusBadRequest,
			Body:       rawErrorBody(http.StatusBadRequest, "Error: "+err.Error()),
		}
	}

	password, _ := req.Params.String("password")

	hash, err := passwd.Hash(password)
	if err != nil {
		return fmt.Errorf("endpoints: hash the password: %w", err)
	}

	// The upstream implementation draws the code of the mail from the
	// lowercase alphabet.
	code, err := secure.Lower(16)
	if err != nil {
		return fmt.Errorf("endpoints: draw the code of the mail: %w", err)
	}

	pending, err := accounts.CreatePendingSignup(ctx, username, address, hash, code)
	if err != nil {
		return err
	}

	// The upstream implementation holds the invitation code until the client
	// answers with the code of the mail.
	if ticket != nil {
		if err := tickets.BindPending(ctx, ticket.ID, pending.ID); err != nil {
			return err
		}
	}

	link := req.Deps.Config.URL + "/signup-complete/" + code

	// The upstream implementation sends the mail without waiting for it, so
	// a failure of the mail server does not fail the call.
	err = req.Deps.Mails.Send(ctx, address, "Signup",
		`To complete signup, please click this link:<br><a href="`+link+`">`+link+`</a>`,
		"To complete signup, please click this link: "+link)
	if err != nil {
		loggerOf(req).Error("the mail of the signup could not be sent", "error", err)
	}

	return nil
}

// signupWaitingForApproval holds a signup until a moderator answers it.
//
// The name of the account and the password are checked here, because nothing
// else reads them until a moderator answers: a name that is taken or a
// password that the instance refuses is refused at the moment the person asks,
// not days later when a moderator gets to the request.
//
// The invitation code stays with the signup, the way it does with a signup
// that waits for its mail, so that the code is used by the account the
// moderator lets in rather than by the request that asked for it.
func signupWaitingForApproval(
	ctx context.Context,
	req *api.Request,
	tickets *invite.Service,
	ticket *sqlc.RegistrationTicket,
	username, address string,
) error {
	users := req.Deps.Users

	// The name of a signup that waits is held by it, so the check reads both
	// the accounts of the instance and the signups that wait.
	if err := users.CheckUsername(ctx, user.SignupOptions{Username: username}); err != nil {
		return &api.RawError{
			StatusCode: http.StatusBadRequest,
			Body:       rawErrorBody(http.StatusBadRequest, "Error: "+err.Error()),
		}
	}

	password, _ := req.Params.String("password")

	hash, err := passwd.Hash(password)
	if err != nil {
		return fmt.Errorf("endpoints: hash the password: %w", err)
	}

	var email *string
	if address != "" {
		email = &address
	}

	var reason *string
	if value, ok := req.Params.String("reason"); ok && value != "" {
		reason = &value
	}

	pending, err := signupapproval.New(req.Deps.Queries).Create(ctx, username, email, hash, reason)
	if err != nil {
		if errors.Is(err, signupapproval.ErrUsernameTaken) {
			return &api.RawError{StatusCode: http.StatusBadRequest}
		}
		return err
	}

	if ticket != nil {
		if err := tickets.BindPending(ctx, ticket.ID, pending.ID); err != nil {
			return err
		}
	}

	return nil
}

// reserveTicket reserves the invitation code of a signup.
//
// The rules are the ones of the upstream SignupApiService: the code is only
// read when the registration of the instance is disabled, and it is only
// reserved when it exists, when no account used it, when it did not expire
// and when no other request holds it.
//
// When the instance asks for a verified address of mail, a code that was
// reserved less than half an hour ago is refused, because the mail of the
// signup that reserved it is still out.
//
// It returns nil when the signup does not need a code.
func reserveTicket(
	ctx context.Context,
	tickets *invite.Service,
	settings *meta.Meta,
	req *api.Request,
) (*sqlc.RegistrationTicket, error) {
	if !settings.DisableRegistration {
		return nil, nil
	}

	code, _ := req.Params.String("invitationCode")
	if code == "" {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}

	ticket, err := tickets.FindByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if ticket == nil || ticket.UsedByID != nil {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}
	if sqlc.HasMoment(ticket.ExpiresAt) && sqlc.Moment(ticket.ExpiresAt).Before(time.Now()) {
		return nil, &api.RawError{StatusCode: http.StatusBadRequest}
	}

	if sqlc.HasMoment(ticket.UsedAt) {
		// The upstream backend refuses a code that was reserved less than
		// half an hour ago when the signup waits for a mail, because the
		// mail of that signup is still out. A code that was reserved
		// before that may be used again.
		if !settings.EmailRequiredForSignup ||
			sqlc.Moment(ticket.UsedAt).Add(invite.MailTimeout).After(time.Now()) {
			return nil, &api.RawError{StatusCode: http.StatusBadRequest}
		}
	}

	claimed, err := tickets.Claim(ctx, ticket.ID, invite.ClaimOptions{
		Mail: settings.EmailRequiredForSignup,
	})
	if err != nil {
		return nil, err
	}
	if !claimed {
		// The upstream backend takes the signup that waits for a mail away
		// when it is too old, so that the code may be used again.
		claimed, err = releaseStaleSignup(ctx, req, tickets, ticket)
		if err != nil {
			return nil, err
		}
		if !claimed {
			return nil, &api.RawError{StatusCode: http.StatusBadRequest}
		}
	}

	return ticket, nil
}

// releaseStaleSignup takes the signup that waits for a mail away when it is
// too old, and reserves the invitation code again.
//
// The rules are the ones of the upstream SignupApiService.claimRegistrationTicket:
// a signup that waited for its mail for more than half an hour is gone, so
// that the code may be used again.
func releaseStaleSignup(
	ctx context.Context,
	req *api.Request,
	tickets *invite.Service,
	ticket *sqlc.RegistrationTicket,
) (bool, error) {
	if ticket.PendingUserID == nil {
		return false, nil
	}

	// The upstream backend reads the moment of the signup out of its
	// identifier, so a signup that is gone is one that is too old.
	created, err := mid.ParseAID(*ticket.PendingUserID)
	if err != nil {
		created = time.Time{}
	}
	if created.Add(invite.MailTimeout).After(time.Now()) {
		return false, nil
	}

	detached, err := tickets.DetachPending(ctx, ticket.ID, *ticket.PendingUserID)
	if err != nil {
		return false, err
	}
	if !detached {
		return false, nil
	}

	if err := account.New(req.Deps.Pool, req.Deps.Queries).DeletePendingSignup(ctx, *ticket.PendingUserID); err != nil {
		return false, err
	}

	return tickets.Claim(ctx, ticket.ID, invite.ClaimOptions{Mail: true})
}

// rawErrorBody renders the body of the default error handler of the web
// framework.
//
// The upstream backend answers a failed signup with this shape, because the
// route is registered outside of the API call service.
func rawErrorBody(status int, message string) map[string]any {
	return map[string]any{
		"statusCode": status,
		"error":      http.StatusText(status),
		"message":    message,
	}
}
