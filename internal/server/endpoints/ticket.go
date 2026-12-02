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

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/ticket"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The limits of a ticket and of a word of it.
const (
	ticketTitleLimit  = 256
	ticketBodyLimit   = 16 * 1024
	ticketDefaultList = 30
)

// isStaff answers whether the caller is of the staff of the instance.
func isStaff(ctx context.Context, req *api.Request, me *sqlc.User) bool {
	administrator, err := req.Deps.Users.IsAdministrator(ctx, me.ID)
	if err != nil {
		return false
	}
	return administrator
}

// packTicketMessages writes the name of the account behind every word of a
// ticket, so that a reader of the ticket knows who wrote it.
func packTicketMessages(ctx context.Context, req *api.Request, messages []ticket.Message) []map[string]any {
	accounts := map[string]*sqlc.User{}
	service := req.Deps.Users

	out := make([]map[string]any, 0, len(messages))
	for i := range messages {
		message := &messages[i]

		account := accounts[message.UserID]
		if account == nil {
			found, err := service.FindByID(ctx, message.UserID)
			if err == nil {
				account = found
				accounts[message.UserID] = found
			}
		}

		out = append(out, map[string]any{
			"id":        message.ID,
			"ticketId":  message.TicketID,
			"userId":    message.UserID,
			"isStaff":   message.IsStaff,
			"body":      message.Body,
			"createdAt": message.CreatedAt,
			"user":      packTicketUser(account),
		})
	}

	return out
}

// packTicketUser writes the few fields of an account a reader of a ticket
// needs beside a word of it.
func packTicketUser(account *sqlc.User) map[string]any {
	if account == nil {
		return nil
	}
	return map[string]any{
		"id":        account.ID,
		"username":  account.Username,
		"name":      account.Name,
		"avatarUrl": account.AvatarURL,
	}
}

// ticketCreate opens a ticket.
func ticketCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	title, _ := req.Params.String("title")
	category, _ := req.Params.String("category")
	priority, _ := req.Params.String("priority")
	body, _ := req.Params.String("body")
	fileIDs, _ := stringArrayParam(req.Params, "fileIds")

	if title == "" || len(title) > ticketTitleLimit {
		return nil, apierr.NewInvalidParamWithReason("the title of a ticket holds a line of text")
	}
	if body == "" || len(body) > ticketBodyLimit {
		return nil, apierr.NewInvalidParamWithReason("the text of a ticket holds the question itself")
	}
	if len(fileIDs) > ticket.MaxAttachments {
		return nil, apierr.NewInvalidParamWithReason(fmt.Sprintf("a ticket carries at most %d files of the drive", ticket.MaxAttachments))
	}

	service := req.Deps.Tickets

	opened, err := service.Create(ctx, me.ID, title, category, priority, body, fileIDs)
	if err != nil {
		return nil, ticketError(err)
	}

	// The staff is told of the new ticket after the ticket is written: the
	// caller holds the ticket either way, so a failure of the telling is
	// reported rather than taken back.
	if err := ticket.NotifyStaff(ctx, req.Deps.Pool, req.Deps.Queries, req.Deps.Config, opened.ID, me.ID, opened.Title); err != nil {
		return nil, err
	}

	return map[string]any{"ticket": opened}, nil
}

// ticketDelete removes a closed ticket.
//
// Only the creator of the ticket or a member of the staff may delete it, and
// only once it is closed. The removal is recorded in the log of the
// moderators, so an account that lost a ticket of its own can be told why.
func ticketDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	id, ok := req.Params.String("ticketId")
	if !ok {
		return nil, apierr.NewInvalidParamWithReason("ticketId is required")
	}

	staff := isStaff(ctx, req, me)

	service := req.Deps.Tickets

	found, messages, err := service.Show(ctx, me.ID, id, staff)
	if err != nil {
		return nil, ticketError(err)
	}

	if err := service.Delete(ctx, me.ID, id, staff); err != nil {
		return nil, ticketError(err)
	}

	if staff {
		if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteTicket", map[string]any{
			"ticketId":   id,
			"ticketUser": found.UserID,
			"title":      found.Title,
			"category":   found.Category,
			"messages":   len(messages),
		}); err != nil {
			return nil, fmt.Errorf("ticket: write the log of the deletion: %w", err)
		}
	}

	return map[string]any{}, nil
}

// ticketList answers the tickets of the caller.
//
// The staff asks for the tickets of every account with the parameter `all`.
func ticketList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	state, _ := req.Params.String("state")
	all, _ := req.Params.Bool("all")

	service := req.Deps.Tickets

	tickets, err := service.List(ctx, me.ID, all && isStaff(ctx, req, me), state, ticketDefaultList, 0)
	if err != nil {
		return nil, err
	}

	return map[string]any{"tickets": tickets}, nil
}

// ticketShow answers a ticket and the words of it.
func ticketShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	id, ok := req.Params.String("ticketId")
	if !ok {
		return nil, apierr.NewInvalidParamWithReason("ticketId is required")
	}

	staff := isStaff(ctx, req, me)

	service := req.Deps.Tickets

	found, messages, err := service.Show(ctx, me.ID, id, staff)
	if err != nil {
		return nil, ticketError(err)
	}

	attachments, err := service.Attachments(ctx, id)
	if err != nil {
		return nil, err
	}
	packedAttachments, err := packTicketAttachments(ctx, req, attachments)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"ticket":      found,
		"messages":    packTicketMessages(ctx, req, messages),
		"attachments": packedAttachments,
	}, nil
}

// ticketReply writes a word on a ticket.
func ticketReply(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	id, ok := req.Params.String("ticketId")
	if !ok {
		return nil, apierr.NewInvalidParamWithReason("ticketId is required")
	}

	body, _ := req.Params.String("body")
	if body == "" || len(body) > ticketBodyLimit {
		return nil, apierr.NewInvalidParamWithReason("the text of a word holds the answer itself")
	}

	staff := isStaff(ctx, req, me)

	service := req.Deps.Tickets

	_, messages, err := service.Reply(ctx, me.ID, id, body, staff)
	if err != nil {
		return nil, ticketError(err)
	}

	return map[string]any{"messages": messages}, nil
}

// ticketClose marks a ticket of the caller.
func ticketClose(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	id, ok := req.Params.String("ticketId")
	if !ok {
		return nil, apierr.NewInvalidParamWithReason("ticketId is required")
	}

	state, _ := req.Params.String("state")
	if state != ticket.StateOpen && state != ticket.StateClosed {
		state = ticket.StateClosed
	}

	staff := isStaff(ctx, req, me)

	service := req.Deps.Tickets

	marked, err := service.SetState(ctx, me.ID, id, state, staff)
	if err != nil {
		return nil, ticketError(err)
	}

	return map[string]any{"ticket": marked}, nil
}

// ticketPriority marks how loud a ticket is.
//
// The staff changes it; the account that opened the ticket picked a level when
// it wrote the ticket.
func ticketPriority(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	id, ok := req.Params.String("ticketId")
	if !ok {
		return nil, apierr.NewInvalidParamWithReason("ticketId is required")
	}

	priority, _ := req.Params.String("priority")
	if !ticket.IsPriority(priority) {
		return nil, apierr.NewInvalidParamWithReason("the priority is low, medium, high or urgent")
	}

	service := req.Deps.Tickets

	marked, err := service.SetPriority(ctx, id, priority, isStaff(ctx, req, me))
	if err != nil {
		return nil, ticketError(err)
	}

	return map[string]any{"ticket": marked}, nil
}

// ticketAttach hangs files of the caller on a ticket.
func ticketAttach(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	id, ok := req.Params.String("ticketId")
	if !ok {
		return nil, apierr.NewInvalidParamWithReason("ticketId is required")
	}

	fileIDs, ok := stringArrayParam(req.Params, "fileIds")
	if !ok || len(fileIDs) == 0 {
		return nil, apierr.NewInvalidParamWithReason("fileIds is required")
	}
	if len(fileIDs) > ticket.MaxAttachments {
		return nil, apierr.NewInvalidParamWithReason(fmt.Sprintf("a ticket carries at most %d files of the drive", ticket.MaxAttachments))
	}

	service := req.Deps.Tickets

	attachments, err := service.Attach(ctx, me.ID, id, fileIDs, isStaff(ctx, req, me))
	if err != nil {
		return nil, ticketError(err)
	}

	packed, err := packTicketAttachments(ctx, req, attachments)
	if err != nil {
		return nil, err
	}

	return map[string]any{"attachments": packed}, nil
}

// ticketDetach takes a file off a ticket.
func ticketDetach(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	id, ok := req.Params.String("ticketId")
	if !ok {
		return nil, apierr.NewInvalidParamWithReason("ticketId is required")
	}

	fileID, _ := req.Params.String("fileId")
	if fileID == "" {
		return nil, apierr.NewInvalidParamWithReason("fileId is required")
	}

	service := req.Deps.Tickets

	attachments, err := service.Detach(ctx, me.ID, id, fileID, isStaff(ctx, req, me))
	if err != nil {
		return nil, ticketError(err)
	}

	packed, err := packTicketAttachments(ctx, req, attachments)
	if err != nil {
		return nil, err
	}

	return map[string]any{"attachments": packed}, nil
}

// packTicketAttachments writes the files hung on a ticket.
//
// A row whose file has left the drive is left out rather than shown as a file
// that is not there: the row is a name, and the drive is the truth of whether
// the file still exists.
func packTicketAttachments(ctx context.Context, req *api.Request, attachments []ticket.Attachment) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(attachments))
	if len(attachments) == 0 {
		return out, nil
	}

	ids := make([]string, 0, len(attachments))
	for _, attachment := range attachments {
		ids = append(ids, attachment.FileID)
	}

	files, err := driveService(req).FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*sqlc.DriveFile, len(files))
	for _, file := range files {
		byID[file.ID] = file
	}

	for _, attachment := range attachments {
		file := byID[attachment.FileID]
		if file == nil {
			continue
		}
		packed, err := packDriveFile(ctx, req, file, drive.PackOptions{})
		if err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id":        attachment.ID,
			"fileId":    attachment.FileID,
			"userId":    attachment.UserID,
			"createdAt": attachment.CreatedAt,
			"file":      packed,
		})
	}

	return out, nil
}

// ticketError renders an error of the ticket endpoints.
func ticketError(err error) error {
	if errors.Is(err, ticket.ErrNoSuchTicket) {
		return newNoSuchTicketError()
	}
	if errors.Is(err, ticket.ErrForbidden) {
		return newTicketForbiddenError()
	}
	if errors.Is(err, ticket.ErrNotClosed) {
		return newTicketNotClosedError()
	}
	if errors.Is(err, ticket.ErrTooManyAttachments) {
		return apierr.NewInvalidParamWithReason(fmt.Sprintf("a ticket carries at most %d files of the drive", ticket.MaxAttachments))
	}
	if errors.Is(err, ticket.ErrForeignFile) {
		return apierr.NewInvalidParamWithReason("the file belongs to another account")
	}
	if errors.Is(err, ticket.ErrUnknownPriority) {
		return apierr.NewInvalidParamWithReason("the priority is low, medium, high or urgent")
	}
	return err
}

// newTicketNotClosedError returns the error that names a ticket that is still
// open and so cannot be deleted.
func newTicketNotClosedError() *apierr.APIError {
	return &apierr.APIError{
		Message:        "The ticket is not closed.",
		Code:           "TICKET_NOT_CLOSED",
		ID:             "ea8e5e8d-9c1e-4f4c-8f9c-2e1c1a3b4d03",
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusConflict,
	}
}

// newNoSuchTicketError returns the error that names a ticket nobody wrote.
func newNoSuchTicketError() *apierr.APIError {
	return &apierr.APIError{
		Message:        "No such ticket.",
		Code:           "NO_SUCH_TICKET",
		ID:             "ea8e5e8d-9c1e-4f4c-8f9c-2e1c1a3b4d01",
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusNotFound,
	}
}

// newTicketForbiddenError returns the error that names a ticket of another
// account.
func newTicketForbiddenError() *apierr.APIError {
	return &apierr.APIError{
		Message:        "The ticket belongs to another account.",
		Code:           "FORBIDDEN",
		ID:             "ea8e5e8d-9c1e-4f4c-8f9c-2e1c1a3b4d02",
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusForbidden,
	}
}
