/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerMCPOAuth adds the endpoints of the consent flow of the MCP OAuth
// authorization.
func registerMCPOAuth(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "miuno/mcp/oauth/authorization",
		Tags:        []string{"mcp"},
		AllowGet:    true,
		Description: "Show the details of a pending MCP authorization request.",
		Handler:     mcpOAuthAuthorization,
	})

	r.Register(api.Spec{
		Name:              "miuno/mcp/oauth/approve",
		Tags:              []string{"mcp"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Approve a pending MCP authorization request and issue its code.",
		Handler:           mcpOAuthApprove,
	})

	r.Register(api.Spec{
		Name:              "miuno/mcp/oauth/deny",
		Tags:              []string{"mcp"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Deny a pending MCP authorization request.",
		Handler:           mcpOAuthDeny,
	})
}
