/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package ticket holds the conversations an account opens with the staff of
// the instance.
//
// A ticket is not a report of the abuse of an account: it names no one and it
// accuses no one. It is a question, a wish or a fault that an account brings
// to the staff of the instance, and the staff answers it on the ticket.
package ticket

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The states of a ticket.
const (
	StateOpen   = "open"
	StateClosed = "closed"
)

// The kinds of a ticket.
//
// The support of the instance comes first, because it is the kind an account
// that does not know where its question belongs picks, and a question that is
// filed as a fault of the software is read by the wrong reader.
const (
	CategorySupport = "support"
	CategoryBug     = "bug"
	CategoryFeature = "feature"
	CategoryAccount = "account"
	CategoryOther   = "other"
)

// The priorities of a ticket, from the quietest to the loudest.
//
// The value is stored in English and translated by the client, so that a
// change of the wording of a level is a change of the client alone.
const (
	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
	PriorityUrgent = "urgent"
)

// DefaultPriority is the priority of a ticket that names none.
const DefaultPriority = PriorityMedium

// MaxAttachments is the number of files one ticket carries.
const MaxAttachments = 10

// ErrNoSuchTicket names a ticket nobody wrote.
var ErrNoSuchTicket = errors.New("ticket: the ticket does not exist")

// ErrForbidden names a ticket an account may not read.
var ErrForbidden = errors.New("ticket: the ticket belongs to another account")

// ErrTooManyAttachments names a ticket that would carry more files than one
// ticket carries.
var ErrTooManyAttachments = errors.New("ticket: the ticket carries too many files")

// ErrForeignFile names a file that belongs to another account.
//
// The identifier of a file is a name an account may guess, so a file that the
// caller does not own is refused rather than hung on the ticket: without the
// check an account would read the file of another account through a ticket of
// its own.
var ErrForeignFile = errors.New("ticket: the file belongs to another account")

// ErrUnknownPriority names a priority the instance does not keep.
var ErrUnknownPriority = errors.New("ticket: the priority is not one of the four")

// ErrNotClosed names a ticket that is still open and so cannot be deleted.
var ErrNotClosed = errors.New("ticket: the ticket is not closed")

// NotifyStaff sends the notification of a new ticket to every account of the
// staff of the instance.
//
// Only the opening of a ticket is told: a reply reaches the other side of the
// conversation anyway, and a talk that went on would ring every bell of the
// staff once more for every word of it. The account that opened the ticket is
// left out, so a member of the staff that asks for help receives no
// notification of its own ticket twice.
func NotifyStaff(ctx context.Context, pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, ticketID, openerID, title string) error {
	accounts := user.NewService(pool, queries, cfg)
	staff, err := accounts.AdminList(ctx, user.AdminListOptions{State: "adminOrModerator"})
	if err != nil {
		return fmt.Errorf("ticket: read the staff: %w", err)
	}

	service := notification.NewService(pool, queries, cfg)
	notified := map[string]bool{}
	for _, account := range staff {
		if account == nil || account.ID == openerID || notified[account.ID] {
			continue
		}
		notified[account.ID] = true

		if err := service.Create(ctx, account.ID, sqlc.Notification{
			Type:       "ticket",
			NotifierID: openerID,
			TicketID:   ticketID,
		}); err != nil {
			return fmt.Errorf("ticket: tell the staff: %w", err)
		}
	}

	return nil
}

// IsCategory answers whether the kind is one the instance keeps.
func IsCategory(name string) bool {
	switch name {
	case CategorySupport, CategoryBug, CategoryFeature, CategoryAccount, CategoryOther:
		return true
	}
	return false
}

// IsPriority answers whether the priority is one the instance keeps.
func IsPriority(name string) bool {
	switch name {
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent:
		return true
	}
	return false
}

// Ticket is a conversation an account opened with the staff.
type Ticket struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Title     string    `json:"title"`
	Category  string    `json:"category"`
	Priority  string    `json:"priority"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// MessageCount is the number of the words of the talk. The list of the
	// tickets reads it as the progress of the talk without asking for the
	// words themselves.
	MessageCount int64 `json:"messageCount"`
}

// Attachment is a file of the drive hung on a ticket.
type Attachment struct {
	ID        string    `json:"id"`
	TicketID  string    `json:"ticketId"`
	FileID    string    `json:"fileId"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
}

// Message is one word of a conversation.
type Message struct {
	ID        string    `json:"id"`
	TicketID  string    `json:"ticketId"`
	UserID    string    `json:"userId"`
	IsStaff   bool      `json:"isStaff"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// Service keeps the tickets of the accounts.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries}
}

// Create opens a ticket.
//
// The files the account hangs on the ticket are checked in the transaction
// that writes the ticket, so that a ticket that names a file of another
// account is no ticket at all rather than a ticket with one file less.
func (s *Service) Create(ctx context.Context, userID, title, category, priority, body string, fileIDs []string) (*Ticket, error) {
	if !IsCategory(category) {
		category = CategoryOther
	}
	if !IsPriority(priority) {
		priority = DefaultPriority
	}

	now := sqlc.Now()
	id := mid.AID(now.Time)

	err := db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The writes of the ticket ask the compiler through the transaction,
		// so that the ticket, its first word and its files are written or
		// not written together.
		q := s.queries.WithTx(tx)

		if err := q.TicketCreate(ctx, sqlc.TicketCreateParams{
			ID:       id,
			UserID:   userID,
			Title:    title,
			Category: category,
			Priority: priority,
			State:    StateOpen,
			Now:      now,
		}); err != nil {
			return fmt.Errorf("ticket: open the ticket: %w", err)
		}

		if err := q.TicketMessageCreate(ctx, sqlc.TicketMessageCreateParams{
			ID:       mid.AID(now.Time),
			TicketID: id,
			UserID:   userID,
			IsStaff:  false,
			Body:     body,
			Now:      now,
		}); err != nil {
			return fmt.Errorf("ticket: write the first word: %w", err)
		}

		return hangFiles(ctx, q, id, userID, fileIDs, now)
	})
	if err != nil {
		return nil, err
	}

	return &Ticket{
		ID:        id,
		UserID:    userID,
		Title:     title,
		Category:  category,
		Priority:  priority,
		State:     StateOpen,
		CreatedAt: now.Time,
		UpdatedAt: now.Time,
	}, nil
}

// List answers the tickets of an account.
//
// The staff reads the tickets of every account; an account reads its own.
//
// The list of the staff is a queue of work, so it puts the loudest ticket
// first whatever its age. The list of an account is a history of its own
// questions, so it keeps the ticket it talked about last at the top.
func (s *Service) List(ctx context.Context, userID string, staff bool, state string, limit, offset int) ([]Ticket, error) {
	var filter *string
	if state == StateOpen || state == StateClosed {
		filter = &state
	}

	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}

	// The list of the staff is a queue of work, so it puts the loudest
	// ticket first whatever its age. The list of an account is a history of
	// its own questions, so it keeps the ticket it talked about last at the
	// top. The two orders are two queries.
	if staff {
		rows, err := s.queries.TicketListOfStaff(ctx, sqlc.TicketListOfStaffParams{
			State:  filter,
			Limit:  int32(limit),
			Offset: int32(offset),
		})
		if err != nil {
			return nil, fmt.Errorf("ticket: read the tickets: %w", err)
		}
		out := make([]Ticket, 0, len(rows))
		for _, r := range rows {
			out = append(out, Ticket{
				ID:           r.ID,
				UserID:       r.UserID,
				Title:        r.Title,
				Category:     r.Category,
				Priority:     r.Priority,
				State:        r.State,
				CreatedAt:    r.CreatedAt.Time,
				UpdatedAt:    r.UpdatedAt.Time,
				MessageCount: r.MessageCount,
			})
		}
		return out, nil
	}

	rows, err := s.queries.TicketListOfUser(ctx, sqlc.TicketListOfUserParams{
		UserID: userID,
		State:  filter,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("ticket: read the tickets: %w", err)
	}

	out := make([]Ticket, 0, len(rows))
	for _, r := range rows {
		out = append(out, Ticket{
			ID:           r.ID,
			UserID:       r.UserID,
			Title:        r.Title,
			Category:     r.Category,
			Priority:     r.Priority,
			State:        r.State,
			CreatedAt:    r.CreatedAt.Time,
			UpdatedAt:    r.UpdatedAt.Time,
			MessageCount: r.MessageCount,
		})
	}
	return out, nil
}

// Show answers a ticket and the words of it.
//
// The staff reads every ticket; an account reads its own.
func (s *Service) Show(ctx context.Context, userID, id string, staff bool) (*Ticket, []Message, error) {
	ticket, err := s.read(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if !staff && ticket.UserID != userID {
		return nil, nil, ErrForbidden
	}

	messages, err := s.messages(ctx, id)
	if err != nil {
		return nil, nil, err
	}

	return ticket, messages, nil
}

// Reply writes a word on a ticket.
//
// The answer of the staff reopens a ticket that the account closed, the way a
// question that arrives after an answer is not an answer but a talk that
// goes on.
func (s *Service) Reply(ctx context.Context, userID, id, body string, staff bool) (*Ticket, []Message, error) {
	ticket, err := s.read(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if !staff && ticket.UserID != userID {
		return nil, nil, ErrForbidden
	}

	now := sqlc.Now()

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The word and the mark of the ticket are written together.
		q := s.queries.WithTx(tx)

		if err := q.TicketMessageCreate(ctx, sqlc.TicketMessageCreateParams{
			ID:       mid.AID(now.Time),
			TicketID: id,
			UserID:   userID,
			IsStaff:  staff,
			Body:     body,
			Now:      now,
		}); err != nil {
			return fmt.Errorf("ticket: write the word: %w", err)
		}

		state := ticket.State
		if staff && state == StateClosed {
			state = StateOpen
		}

		if err := q.TicketSetState(ctx, sqlc.TicketSetStateParams{
			State: state,
			Now:   now,
			ID:    id,
		}); err != nil {
			return fmt.Errorf("ticket: mark the ticket: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	return s.Show(ctx, userID, id, staff)
}

// SetState marks a ticket.
//
// An account closes its own ticket; only the staff opens one again.
func (s *Service) SetState(ctx context.Context, userID, id, state string, staff bool) (*Ticket, error) {
	ticket, err := s.read(ctx, id)
	if err != nil {
		return nil, err
	}
	if !staff && ticket.UserID != userID {
		return nil, ErrForbidden
	}
	if !staff && ticket.State == StateClosed {
		// A closed ticket is closed for the account, too.
		return ticket, nil
	}

	now := sqlc.Now()
	if err := s.queries.TicketSetState(ctx, sqlc.TicketSetStateParams{
		State: state,
		Now:   now,
		ID:    id,
	}); err != nil {
		return nil, fmt.Errorf("ticket: mark the ticket: %w", err)
	}

	return s.read(ctx, id)
}

// SetPriority marks how loud a ticket is.
//
// Only the staff changes the priority. The account that opens the ticket picks
// a level once, and a level it could raise afterwards would let every account
// claim the loudest one.
func (s *Service) SetPriority(ctx context.Context, id, priority string, staff bool) (*Ticket, error) {
	if !staff {
		return nil, ErrForbidden
	}
	if !IsPriority(priority) {
		return nil, ErrUnknownPriority
	}

	if err := s.queries.TicketSetPriority(ctx, sqlc.TicketSetPriorityParams{
		Priority: priority,
		Now:      sqlc.Now(),
		ID:       id,
	}); err != nil {
		return nil, fmt.Errorf("ticket: mark the priority: %w", err)
	}

	return s.read(ctx, id)
}

// Attach hangs files of the caller on a ticket.
//
// The staff hangs its own files on the ticket of an account; the account hangs
// its own on its own.
func (s *Service) Attach(ctx context.Context, userID, id string, fileIDs []string, staff bool) ([]Attachment, error) {
	found, err := s.read(ctx, id)
	if err != nil {
		return nil, err
	}
	if !staff && found.UserID != userID {
		return nil, ErrForbidden
	}

	if len(fileIDs) > 0 {
		now := sqlc.Now()
		err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
			return hangFiles(ctx, s.queries.WithTx(tx), id, userID, fileIDs, now)
		})
		if err != nil {
			return nil, err
		}
	}

	return s.Attachments(ctx, id)
}

// Detach takes a file off a ticket.
//
// Either side takes a file off: the file belongs to the ticket rather than to
// the word that brought it, and the words of the ticket are not touched by it.
func (s *Service) Detach(ctx context.Context, userID, id, fileID string, staff bool) ([]Attachment, error) {
	found, err := s.read(ctx, id)
	if err != nil {
		return nil, err
	}
	if !staff && found.UserID != userID {
		return nil, ErrForbidden
	}

	if err := s.queries.TicketOfFileDelete(ctx, sqlc.TicketOfFileDeleteParams{
		TicketID: id,
		FileID:   fileID,
	}); err != nil {
		return nil, fmt.Errorf("ticket: take the file off: %w", err)
	}

	return s.Attachments(ctx, id)
}

// Delete removes a closed ticket, the words of it and the rows that hang the
// files of the drive on it.
//
// Only the creator of the ticket or a member of the staff may delete it, and
// only once it is closed: a talk that is still going on is not thrown away
// behind the back of the side that waits for an answer. The files of the drive
// are the account's own and outlive the ticket, so the rows that name them are
// deleted and the files are not.
func (s *Service) Delete(ctx context.Context, userID, id string, staff bool) error {
	found, err := s.read(ctx, id)
	if err != nil {
		return err
	}
	if !staff && found.UserID != userID {
		return ErrForbidden
	}
	if found.State != StateClosed {
		return ErrNotClosed
	}

	return db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		// The files, the words and the ticket go away together.
		q := s.queries.WithTx(tx)

		if err := q.TicketFilesDelete(ctx, id); err != nil {
			return fmt.Errorf("ticket: clear the files of the ticket: %w", err)
		}
		if err := q.TicketMessagesDelete(ctx, id); err != nil {
			return fmt.Errorf("ticket: clear the words of the ticket: %w", err)
		}
		if err := q.TicketDelete(ctx, id); err != nil {
			return fmt.Errorf("ticket: delete the ticket: %w", err)
		}
		return nil
	})
}

// Attachments answers the files hung on a ticket.
func (s *Service) Attachments(ctx context.Context, id string) ([]Attachment, error) {
	rows, err := s.queries.TicketAttachments(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("ticket: read the files: %w", err)
	}

	out := make([]Attachment, 0, len(rows))
	for _, r := range rows {
		out = append(out, Attachment{
			ID:        r.ID,
			TicketID:  r.TicketID,
			FileID:    r.FileID,
			UserID:    r.UserID,
			CreatedAt: r.CreatedAt.Time,
		})
	}
	return out, nil
}

// hangFiles hangs the files of the caller on a ticket.
//
// A file that the caller does not own is refused, and so is a ticket that
// would carry more files than one ticket carries. The rules of the drive on
// the size and the kind of a file are not repeated here: a file of the drive
// passed them when it was uploaded, and a file that is already there cannot
// fail them later.
func hangFiles(ctx context.Context, queries *sqlc.Queries, ticketID, userID string, fileIDs []string, now pgtype.Timestamptz) error {
	if len(fileIDs) == 0 {
		return nil
	}

	held, err := queries.TicketAttachmentCount(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("ticket: count the files: %w", err)
	}
	if int(held)+len(fileIDs) > MaxAttachments {
		return ErrTooManyAttachments
	}

	owned, err := queries.DriveFileCountOfOwner(ctx, sqlc.DriveFileCountOfOwnerParams{
		IDs:    fileIDs,
		UserID: &userID,
	})
	if err != nil {
		return fmt.Errorf("ticket: read the files: %w", err)
	}
	if int(owned) < len(fileIDs) {
		return ErrForeignFile
	}

	for _, fileID := range fileIDs {
		if err := queries.TicketAttachmentCreate(ctx, sqlc.TicketAttachmentCreateParams{
			ID:       mid.AID(now.Time),
			TicketID: ticketID,
			FileID:   fileID,
			UserID:   userID,
			Now:      now,
		}); err != nil {
			return fmt.Errorf("ticket: hang the file: %w", err)
		}
	}

	return nil
}

// read lays the row of a ticket out.
func (s *Service) read(ctx context.Context, id string) (*Ticket, error) {
	row, err := s.queries.TicketOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchTicket
	}
	if err != nil {
		return nil, fmt.Errorf("ticket: read the ticket: %w", err)
	}
	ticket := Ticket{
		ID:        row.ID,
		UserID:    row.UserID,
		Title:     row.Title,
		Category:  row.Category,
		Priority:  row.Priority,
		State:     row.State,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}
	return &ticket, nil
}

// messages answers the words of a ticket.
func (s *Service) messages(ctx context.Context, id string) ([]Message, error) {
	rows, err := s.queries.TicketMessages(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("ticket: read the words: %w", err)
	}

	out := make([]Message, 0, len(rows))
	for _, r := range rows {
		out = append(out, Message{
			ID:        r.ID,
			TicketID:  r.TicketID,
			UserID:    r.UserID,
			IsStaff:   r.IsStaff,
			Body:      r.Body,
			CreatedAt: r.CreatedAt.Time,
		})
	}
	return out, nil
}
