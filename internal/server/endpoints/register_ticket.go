/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerTicket adds the endpoints of the tickets of the instance.
//
// The endpoints live in the namespace of the port: the upstream backend has
// no ticket to be compatible with. A ticket is not a report of the abuse of
// an account, so the endpoints of the two share nothing.
func registerTicket(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "miuno/ticket/create",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Open a ticket with the staff of the instance.",
		Handler:           ticketCreate,
	})

	r.Register(api.Spec{
		Name:              "miuno/ticket/list",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Show the tickets of the caller, or of every account when the caller is of the staff.",
		Handler:           ticketList,
	})

	r.Register(api.Spec{
		Name:              "miuno/ticket/show",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Show a ticket and the words of it.",
		Handler:           ticketShow,
	})

	r.Register(api.Spec{
		Name:              "miuno/ticket/reply",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Write a word on a ticket.",
		Handler:           ticketReply,
	})

	r.Register(api.Spec{
		Name:              "miuno/ticket/close",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Mark a ticket closed or open.",
		Handler:           ticketClose,
	})

	r.Register(api.Spec{
		Name:              "miuno/ticket/priority",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Mark how loud a ticket is. Only the staff changes it.",
		Handler:           ticketPriority,
	})

	r.Register(api.Spec{
		Name:              "miuno/ticket/attach",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Hang files of the caller on a ticket.",
		Handler:           ticketAttach,
	})

	r.Register(api.Spec{
		Name:              "miuno/ticket/detach",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Take a file off a ticket.",
		Handler:           ticketDetach,
	})

	r.Register(api.Spec{
		Name:              "miuno/ticket/delete",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Delete a ticket that is closed. The creator of the ticket or the staff may delete it.",
		Handler:           ticketDelete,
	})
}
