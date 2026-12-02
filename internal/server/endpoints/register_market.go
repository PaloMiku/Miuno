/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerMarket adds the endpoints of the market of the instance.
//
// The market is the market of the instance rather than one of a network, and
// the endpoints of it live in the namespace of the port: the upstream
// backend has no market, so there is nothing of it to be compatible with.
func registerMarket(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "miuno/market/publish",
		Tags:              []string{"market"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Publish a plugin or a theme into the market of the instance.",
		Handler:           marketPublish,
	})

	r.Register(api.Spec{
		Name:        "miuno/market/list",
		Tags:        []string{"market"},
		AllowGet:    true,
		Description: "List the resources of the market of the instance.",
		Handler:     marketList,
	})

	r.Register(api.Spec{
		Name:        "miuno/market/download",
		Tags:        []string{"market"},
		Description: "Read the text of a resource of the market and count the download.",
		Handler:     marketDownload,
	})

	r.Register(api.Spec{
		Name:              "miuno/market/remove",
		Tags:              []string{"market"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Remove a resource of the caller from the market.",
		Handler:           marketRemove,
	})

	r.Register(api.Spec{
		Name:             "miuno/market/moderate",
		Tags:             []string{"market"},
		RequireModerator: true,
		Description:      "Move a resource of the market between the states.",
		Handler:          marketModerate,
	})

	// The marks of the market. A mark belongs to an account, so the
	// endpoints of them ask for the credential of the caller.
	r.Register(api.Spec{
		Name:              "miuno/market/like",
		Tags:              []string{"market"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Put the like of the caller on a resource of the market or take it away.",
		Handler:           marketLike,
	})

	r.Register(api.Spec{
		Name:              "miuno/market/favorite",
		Tags:              []string{"market"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Keep a resource of the market in the favorites of the caller or take it out.",
		Handler:           marketFavorite,
	})
}
