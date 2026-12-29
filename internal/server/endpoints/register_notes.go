/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerNotes adds the endpoints of the notes of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them, and a function of four thousand lines is a function that a merge
// conflict is written in.
func registerNotes(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "notes/create",
		Tags:              []string{"notes"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Create a note.",
		Handler:           notesCreate,
	})

	r.Register(api.Spec{
		Name:        "notes/show",
		Tags:        []string{"notes"},
		Description: "Show a note.",
		Handler:     notesShow,
	})

	r.Register(api.Spec{
		Name:        "notes/show-partial-bulk",
		Tags:        []string{"notes"},
		Description: "Show the reactions of the notes with the given identifiers.",
		Handler:     notesShowPartialBulk,
	})

	r.Register(api.Spec{
		Name:              "notes/timeline",
		Tags:              []string{"notes"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the timeline of the caller.",
		Handler:           notesTimeline,
	})

	r.Register(api.Spec{
		Name:              "notes/user-list-timeline",
		Tags:              []string{"notes", "lists"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the timeline of a list of accounts.",
		Handler:           notesUserListTimeline,
	})

	r.Register(api.Spec{
		Name:        "notes/local-timeline",
		Tags:        []string{"notes"},
		Description: "Show the local timeline.",
		Handler:     notesLocalTimeline,
	})

	r.Register(api.Spec{
		Name:        "notes/global-timeline",
		Tags:        []string{"notes"},
		Description: "Show the global timeline.",
		Handler:     notesGlobalTimeline,
	})

	r.Register(api.Spec{
		Name:        "notes/bubble-timeline",
		Tags:        []string{"notes"},
		Limit:       &api.Limit{Duration: 5 * time.Second, Max: 10},
		Description: "Show the bubble timeline.",
		Handler:     notesBubbleTimeline,
	})

	r.Register(api.Spec{
		Name:              "notes/hybrid-timeline",
		Tags:              []string{"notes"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the social timeline.",
		Handler:           notesHybridTimeline,
	})

	r.Register(api.Spec{
		Name:        "notes/reactions",
		Tags:        []string{"notes", "reactions"},
		Description: "Show the reactions of a note.",
		Handler:     notesReactions,
	})

	r.Register(api.Spec{
		Name:              "notes/reactions/create",
		Tags:              []string{"notes", "reactions"},
		AppPermission:     "write:reactions",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "React to a note.",
		Handler:           notesReactionCreate,
	})

	r.Register(api.Spec{
		Name:              "notes/reactions/delete",
		Tags:              []string{"notes", "reactions"},
		AppPermission:     "write:reactions",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 60},
		Description:       "Take a reaction back from a note.",
		Handler:           notesReactionDelete,
	})

	r.Register(api.Spec{
		Name:              "notes/delete",
		Tags:              []string{"notes"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Delete a note.",
		Handler:           notesDelete,
	})

	r.Register(api.Spec{
		Name:              "notes/edit",
		Tags:              []string{"notes"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Edit the body of a note.",
		Handler:           notesEdit,
	})

	r.Register(api.Spec{
		Name:              "notes/revisions",
		Tags:              []string{"notes"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Show the versions of a note that its edits replaced.",
		Handler:           notesRevisions,
	})

	r.Register(api.Spec{
		Name:              "notes/unrenote",
		Tags:              []string{"notes"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Undo a renote.",
		Handler:           notesUnrenote,
	})

	r.Register(api.Spec{
		Name:        "notes/replies",
		Tags:        []string{"notes"},
		Description: "Show the replies of a note.",
		Handler:     notesReplies,
	})

	r.Register(api.Spec{
		Name:        "notes/renotes",
		Tags:        []string{"notes"},
		Description: "Show the renotes of a note.",
		Handler:     notesRenotes,
	})

	r.Register(api.Spec{
		Name:        "notes/children",
		Tags:        []string{"notes"},
		Description: "Show the children of a note.",
		Handler:     notesChildren,
	})

	r.Register(api.Spec{
		Name:              "notes/mentions",
		Tags:              []string{"notes"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the notes that mention the caller.",
		Handler:           notesMentions,
	})

	r.Register(api.Spec{
		Name:              "notes/favorites/create",
		Tags:              []string{"notes", "favorites"},
		AppPermission:     "write:favorites",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 20},
		Description:       "Mark a note as a favorite of the account.",
		Handler:           notesFavoritesCreate,
	})

	r.Register(api.Spec{
		Name:              "notes/favorites/delete",
		Tags:              []string{"notes", "favorites"},
		AppPermission:     "write:favorites",
		RequireCredential: true,
		Description:       "Take the favorite of a note away.",
		Handler:           notesFavoritesDelete,
	})

	r.Register(api.Spec{
		Name:              "notes/thread-muting/create",
		Tags:              []string{"notes"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 10},
		Description:       "Mute a thread for the account.",
		Handler:           notesThreadMutingCreate,
	})

	r.Register(api.Spec{
		Name:              "notes/thread-muting/delete",
		Tags:              []string{"notes"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Unmute a thread for the account.",
		Handler:           notesThreadMutingDelete,
	})

	r.Register(api.Spec{
		Name:              "notes/polls/recommendation",
		Tags:              []string{"notes"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List of the notes that hold a poll the account may vote for.",
		Handler:           notesPollsRecommendation,
	})

	r.Register(api.Spec{
		Name:              "notes/polls/vote",
		Tags:              []string{"notes"},
		AppPermission:     "write:votes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Vote for a choice of the poll of a note.",
		Handler:           notesPollsVote,
	})

	r.Register(api.Spec{
		Name:              "notes/polls/refresh",
		Tags:              []string{"notes"},
		AppPermission:     "read:federation",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Second, Max: 2},
		Description:       "Refresh the counts of the votes of a poll of a note of another instance.",
		Handler:           notesPollsRefresh,
	})

	r.Register(api.Spec{
		Name:        "notes/conversation",
		Tags:        []string{"notes"},
		Description: "Show the conversation of a note.",
		Handler:     notesConversation,
	})

	r.Register(api.Spec{
		Name:              "notes/state",
		Tags:              []string{"notes"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the state of a note for the authenticated user.",
		Handler:           notesState,
	})

	r.Register(api.Spec{
		Name:        "notes/featured",
		Tags:        []string{"notes"},
		AllowGet:    true,
		CacheSec:    3600,
		Description: "Show the notes that the instance highlights.",
		Handler:     notesFeatured,
	})

	r.Register(api.Spec{
		Name:        "notes/search",
		Tags:        []string{"notes"},
		Description: "Search the notes of the instance.",
		Handler:     notesSearch,
	})

	r.Register(api.Spec{
		Name:        "notes/search-by-tag",
		Tags:        []string{"notes", "hashtags"},
		Description: "Search the notes that hold a hashtag.",
		Handler:     notesSearchByTag,
	})

	r.Register(api.Spec{
		Name:              "notes/drafts/count",
		Tags:              []string{"notes", "drafts"},
		AppPermission:     "read:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Tell how many drafts the account holds.",
		Handler:           notesDraftsCount,
	})

	r.Register(api.Spec{
		Name:              "notes/drafts/create",
		Tags:              []string{"notes", "drafts"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Record a draft of a note.",
		Handler:           notesDraftsCreate,
	})

	r.Register(api.Spec{
		Name:              "notes/drafts/delete",
		Tags:              []string{"notes", "drafts"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Take a draft of a note away.",
		Handler:           notesDraftsDelete,
	})

	r.Register(api.Spec{
		Name:              "notes/drafts/list",
		Tags:              []string{"notes", "drafts"},
		AppPermission:     "read:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Show the drafts of the account.",
		Handler:           notesDraftsList,
	})

	r.Register(api.Spec{
		Name:              "notes/drafts/update",
		Tags:              []string{"notes", "drafts"},
		AppPermission:     "write:notes",
		RequireCredential: true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 300},
		Description:       "Change a draft of a note.",
		Handler:           notesDraftsUpdate,
	})

}
