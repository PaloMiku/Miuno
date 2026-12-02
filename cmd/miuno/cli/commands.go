/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/queue/redis"
	"github.com/PaloMiku/miuno/internal/core/search"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/frontend"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
	"github.com/PaloMiku/miuno/internal/server/openapi"
	"github.com/PaloMiku/miuno/internal/videoproc"
)

// The time the commands of the instance wait for the database and the Redis.
//
// The upstream backend has no such time, because it waits for the answer of
// the database as long as it takes. The commands of the port are run by hand,
// so a command that hangs is worse than a command that fails.
const timeout = 10 * time.Second

// The time the command that makes the index of the search waits for the
// database.
//
// The index of a table of a million notes takes a minute on the machine the
// measurement of the documentation comes from, and the index of an instance of
// millions of them takes longer than that. The build holds no lock of the
// notes, so waiting for it is the only thing the command does.
const indexTimeout = 30 * time.Minute

// runResetCaptcha turns the captcha of the instance off.
//
// The upstream backend turns every provider of the captcha off and takes the
// keys of them away, so that a client that cannot answer the captcha may
// sign up again.
//
// Source: packages/backend/src/cli/CommandService.ts
func runResetCaptcha(ctx context.Context, out io.Writer, env *Environment) error {
	pool, err := db.Connect(ctx, db.Options{DSN: env.Config.PostgresDSN()})
	if err != nil {
		return err
	}
	defer pool.Close()

	sets := map[string]any{
		"enableHcaptcha":    false,
		"hcaptchaSiteKey":   nil,
		"hcaptchaSecretKey": nil,

		"enableMcaptcha":      false,
		"mcaptchaSitekey":     nil,
		"mcaptchaSecretKey":   nil,
		"mcaptchaInstanceUrl": nil,

		"enableRecaptcha":    false,
		"recaptchaSiteKey":   nil,
		"recaptchaSecretKey": nil,

		"enableTurnstile":    false,
		"turnstileSiteKey":   nil,
		"turnstileSecretKey": nil,
	}

	if err := meta.UpdateAdmin(ctx, sqlc.New(pool), sets); err != nil {
		return err
	}

	fmt.Fprintln(out, "Captcha has been reset.")
	return nil
}

// runCheck tells whether the instance reaches its database and its Redis.
//
// The upstream backend has a script of its own that does the same
// (packages/backend/scripts/check_connect.js), and it connects to the
// database and to every Redis that the configuration names.
//
// The port connects to the database and to the Redis of the queues, which is
// the Redis that the queues of the instance use.
//
// The port tells whether the frontend of the instance is there as well,
// because the upstream backend serves the API without the build of the
// frontend, and the operator of the port needs to know that the browser of
// the user sees nothing before the user says so.
//
// Source: packages/backend/scripts/check_connect.js
func runCheck(ctx context.Context, out io.Writer, env *Environment) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var failed bool

	pool, err := db.Connect(ctx, db.Options{DSN: env.Config.PostgresDSN()})
	if err != nil {
		fmt.Fprintf(out, "the database of the instance does not answer: %v\n", err)
		failed = true
	} else {
		defer pool.Close()
		fmt.Fprintf(out, "the database of the instance answers: %s\n", env.Config.PostgresDSN())

		// The search of the notes answers the same notes with the index as
		// without it, so the instance is right without the one and the check
		// does not fail because of it. What the operator loses without the
		// index is the time of the search: every note of the candidates is
		// read for every search of the instance.
		checkSearch(ctx, out, env, pool)
	}

	if err := checkRedis(ctx, env); err != nil {
		fmt.Fprintf(out, "the Redis of the queues of the instance does not answer: %v\n", err)
		failed = true
	} else {
		options := env.Config.JobQueueRedis()
		fmt.Fprintf(out, "the Redis of the queues of the instance answers: %s\n", options.Addr())
	}

	// The frontend of the instance is told apart from the rest, because the
	// instance runs without it and the operator needs to know why the browser
	// of the user sees nothing.
	//
	// The check does not fail because of it. The upstream backend serves the
	// API without the build of the frontend, and the script that is the
	// counterpart of this one fails only when the database or the Redis is
	// out of reach.
	checkFrontend(out, env)

	// The thumbnails of the videos are the same kind of a part: the instance
	// runs without an FFmpeg, and a video of the drive is simply shown with
	// the picture of its kind.
	checkVideo(out, env)

	if failed {
		return errors.New("cli: the instance cannot reach everything it needs")
	}

	fmt.Fprintln(out, "the instance reaches everything it needs")
	return nil
}

// checkFrontend tells whether the instance has the frontend of it.
//
// The upstream backend serves the API without the build of the frontend, so
// the port does not refuse to run without it either, and the check of the
// instance does not fail because of it. The check tells the operator what is
// missing, so that the missing part is copied before the user of the
// instance sees a blank page.
//
// The pictures of the emoji are not a part of the failure either, because the
// instance runs without them and the emoji of the notes are simply not
// drawn.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func checkFrontend(out io.Writer, env *Environment) bool {
	if env.Config == nil {
		return true
	}

	status := frontend.Check(env.Config.Frontend.Dir, env.Config.Frontend.EmojiDir)

	if len(status.Trees) > 0 {
		fmt.Fprintf(out, "the frontend of the instance is not there: %s\n", status.Describe())
		fmt.Fprintf(out, "  copy the build of the frontend with scripts/frontend-assets.ps1\n")
		return false
	}

	fmt.Fprintf(out, "the frontend of the instance is there: %s\n", env.Config.Frontend.Dir)

	if len(status.Emoji) > 0 {
		fmt.Fprintf(out, "the pictures of the emoji are not there: %s\n", status.Describe())
	}

	return true
}

// checkVideo tells whether the instance can make the thumbnails of its videos.
//
// The FFmpeg is a program of the machine rather than a library of the tree, so
// an instance may run without one, and the check does not fail because of it.
// The check tells the operator why the videos of the uploads have no preview,
// which is a question that no answer of the API asks.
func checkVideo(out io.Writer, env *Environment) bool {
	if env.Config != nil && env.Config.VideoThumbnailGenerator != "" {
		fmt.Fprintf(out, "the thumbnails of the videos are those of %s\n", env.Config.VideoThumbnailGenerator)
		return true
	}

	if videoproc.Available() {
		fmt.Fprintln(out, "the thumbnails of the videos are made with the FFmpeg of the machine")
		return true
	}

	fmt.Fprintln(out, "the machine holds no FFmpeg, and a video of the drive gets no thumbnail")
	fmt.Fprintln(out, "  install FFmpeg, or name the build of it with MIUNO_FFMPEG")
	return false
}

// checkSearch tells whether the search of the notes reads the index of
// pgroonga.
//
// The two providers of the configuration answer the same notes, and the one of
// pgroonga answers them out of the index of the text. An operator who names it
// and holds no index of it has an instance that searches slowly rather than a
// broken one, and the line of the check is what tells the two apart.
func checkSearch(ctx context.Context, out io.Writer, env *Environment, pool *db.Pool) {
	if env.Config == nil {
		return
	}

	provider := env.Config.FulltextSearch.Provider

	// The index of Meilisearch lives in a server rather than in the database,
	// and the state of it is told by the server.
	if env.Config.SearchesWithMeilisearch() {
		if err := search.PingMeilisearch(ctx, env.Config); err != nil {
			fmt.Fprintf(out, "the notes are searched through Meilisearch, and the server does not answer: %v\n", err)
			return
		}
		fmt.Fprintf(out, "the notes are searched through Meilisearch at %s:%s, index %s---notes (fulltextSearch.provider: %s)\n",
			env.Config.Meilisearch.Host, env.Config.Meilisearch.Port, env.Config.Meilisearch.Index, provider)
		return
	}

	status, err := search.Inspect(ctx, pool)
	if err != nil {
		fmt.Fprintf(out, "the state of the index of the search cannot be read: %v\n", err)
		return
	}

	if status.Ready() {
		fmt.Fprintf(out, "the notes are searched through the index %s (fulltextSearch.provider: %s)\n", search.IndexName, provider)
		return
	}

	if env.Config.SearchesWithPgroonga() {
		fmt.Fprintf(out, "the configuration asks for pgroonga and the database cannot serve it (fulltextSearch.provider: %s)\n", provider)
	} else {
		fmt.Fprintf(out, "the search of the notes reads every note, because the database holds no index of them (fulltextSearch.provider: %s)\n", provider)
	}

	if !status.Extension {
		fmt.Fprintln(out, "  the database has no pgroonga: install the extension of it, and run 'miuno search-index'")
		return
	}
	fmt.Fprintln(out, "  the database has pgroonga and no index of it: run 'miuno search-index'")
}

// runSearchIndex makes the index that the notes are searched through.
//
// The command belongs to the port: the upstream backend asks the operator to
// make the index with a statement of SQL that its documentation holds, and the
// statement of the port names a tokenizer that a mistake in it turns into a
// search that finds nothing at all (internal/core/search/index.go holds the
// measurement). The command makes the statement the code reads, so that the
// index of an instance and the search of it cannot drift apart.
//
// The command tells the state of the index and makes it only when it is
// missing, so that an operator may run it after every update of the instance.
func runSearchIndex(ctx context.Context, out io.Writer, env *Environment) error {
	// The build of the index reads every note of the instance, and the notes
	// of a large instance take longer than the time a command that reads one
	// row may take. The build holds no lock of the notes, so a long one is
	// slow rather than harmful.
	ctx, cancel := context.WithTimeout(ctx, indexTimeout)
	defer cancel()

	if env.Config == nil {
		return errors.New("cli: the instance holds no configuration file")
	}

	pool, err := db.Connect(ctx, db.Options{DSN: env.Config.PostgresDSN()})
	if err != nil {
		return err
	}
	defer pool.Close()

	// The index of Meilisearch is written by the command: a server that was
	// added to an instance that already holds notes holds no note of it, and
	// a search of the notes of such an instance finds nothing.
	if env.Config.SearchesWithMeilisearch() {
		fmt.Fprintf(out, "writing the notes of the instance to the index %s---notes\n", env.Config.Meilisearch.Index)

		total, err := search.Reindex(ctx, pool, env.Config, func(count int) {
			if count%10000 == 0 {
				fmt.Fprintf(out, "%d notes written\n", count)
			}
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%d notes are searched through the index %s---notes\n", total, env.Config.Meilisearch.Index)
		return nil
	}

	status, err := search.Inspect(ctx, pool)
	if err != nil {
		return err
	}

	if status.Ready() {
		fmt.Fprintf(out, "the notes are searched through the index %s\n", search.IndexName)
		return nil
	}

	if !status.Extension {
		return errors.New("cli: the database has no extension of pgroonga: install it in the database, and run the command again")
	}

	fmt.Fprintf(out, "making the index %s over the notes of the instance\n", search.IndexName)

	if err := search.MakeIndex(ctx, pool); err != nil {
		return err
	}

	fmt.Fprintf(out, "the notes are searched through the index %s\n", search.IndexName)
	return nil
}

// checkRedis tells whether the Redis of the queues of the instance answers.
//
// The upstream backend connects to every Redis that the configuration names
// (packages/backend/scripts/check_connect.js), and the port connects to the
// Redis of the queues, because that is the one that the instance uses.
//
// The connection is closed before the command ends, so that the command does
// not hold the connection of the server of the instance.
func checkRedis(ctx context.Context, env *Environment) error {
	if env.Config.JobQueueRedis().Host == "" {
		return errors.New("cli: the configuration names no Redis for the queues")
	}

	backend := redis.NewFromConfig(env.Config)
	defer func() {
		_ = backend.Close()
	}()

	return backend.Ping(ctx)
}

// runAPIJSON writes the description of the API of the instance.
//
// The description is the text that the generator of the client of the upstream
// backend reads, and the port writes it so that the types of the client
// follow the endpoints of the instance rather than the endpoints of the
// upstream backend.
//
// The command needs no database and no Redis: the endpoints are registered in
// the process of the instance, and the description is written out of them.
//
// The upstream backend writes the description with the command
// `pnpm generate-api-json` (packages/backend/scripts/generate_api_json.js),
// and the port has the same one under the same name.
//
// Source: packages/backend/scripts/generate_api_json.js
func runAPIJSON(ctx context.Context, out io.Writer, env *Environment) error {
	serverURL := ""
	if env.Config != nil {
		serverURL = env.Config.URL
	}

	// The endpoints of the instance are registered before the description
	// is written, because the description is written out of them. The
	// registration is the one of the start up of the instance, and it
	// needs no database and no Redis.
	endpoints.Register(api.Default)

	raw, err := openapi.Write(api.Default, serverURL)
	if err != nil {
		return err
	}

	if _, err := out.Write(raw); err != nil {
		return fmt.Errorf("cli: write the description of the api: %w", err)
	}
	if _, err := fmt.Fprintln(out); err != nil {
		return fmt.Errorf("cli: write the description of the api: %w", err)
	}

	return nil
}

// runAPINativeJSON writes the description of the Miuno API.
//
// The description of the versioned API is not the one of the compatibility
// layer: it names the routes under /api/miuno/v1, which are the ones the
// instance treats as its own. Both descriptions are written out of the same
// registry, so the check of the scripts reads them together.
func runAPINativeJSON(ctx context.Context, out io.Writer, env *Environment) error {
	serverURL := ""
	if env.Config != nil {
		serverURL = env.Config.URL
	}

	endpoints.Register(api.Default)

	raw, err := openapi.WriteNative(api.Default, serverURL)
	if err != nil {
		return err
	}

	if _, err := out.Write(raw); err != nil {
		return fmt.Errorf("cli: write the description of the native api: %w", err)
	}
	if _, err := fmt.Fprintln(out); err != nil {
		return fmt.Errorf("cli: write the description of the native api: %w", err)
	}

	return nil
}
