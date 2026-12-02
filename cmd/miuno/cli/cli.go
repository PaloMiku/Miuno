/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package cli holds the commands of the instance that do not run the server.
//
// The upstream backend has a command of its own for the things that an
// operator does to a running instance or to a database of an instance
// (packages/backend/src/boot/cli.ts), and the port has the same ones.
//
// The commands are:
//
//	ping            tells whether the instance answers
//	reset-captcha   turns the captcha of the instance off
//	config          writes or shows the configuration of the instance
//	check           tells whether the instance can reach its database and its
//	                Redis
//	search-index    makes the index that the notes are searched through, or
//	                tells whether the instance has it
//	migrate-from    moves the database of another instance into this one,
//	                one table at a time, and names what it leaves behind
//
// Source: packages/backend/src/boot/cli.ts,
// packages/backend/src/cli/CommandService.ts
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/portmigrate"
)

// ErrUnknownCommand reports a command that the port does not have.
//
// The upstream backend answers with the same failure, and it names the
// commands that it has in the message.
//
// Source: packages/backend/src/boot/cli.ts
var ErrUnknownCommand = errors.New("cli: unknown command")

// Command is a command of the instance.
type Command struct {
	// Name is the name of the command.
	Name string

	// Run carries the command out.
	Run func(ctx context.Context, out io.Writer, env *Environment) error
}

// commands holds the commands of the instance.
//
// The list is the one of the upstream backend
// (packages/backend/src/boot/cli.ts), and the commands that the port adds are
// marked in the comment of them.
var commands = []Command{
	{Name: "ping", Run: runPing},
	{Name: "reset-captcha", Run: runResetCaptcha},
	{Name: "config", Run: runConfig},
	{Name: "check", Run: runCheck},
	// The port adds the command that writes the description of the API,
	// which the upstream backend writes with the script
	// `packages/backend/scripts/generate_api_json.js`.
	{Name: "api-json", Run: runAPIJSON},
	// The port adds the command that writes the description of the Miuno
	// API, the versioned surface of the same registry.
	{Name: "api-native-json", Run: runAPINativeJSON},
	// The port adds the command that makes the index of the search, which the
	// upstream backend asks the operator to make with a statement of SQL that
	// its documentation holds (its README of the search of the notes).
	{Name: "search-index", Run: runSearchIndex},
	// The port adds the command that moves the database of another instance
	// into this one. The upstream backend has none, because it is the program
	// the others fork.
	{Name: "migrate-from", Run: runMigrateFrom},
}

// Environment is what a command of the instance works with.
type Environment struct {
	// Config is the configuration of the instance.
	//
	// It is empty when the instance holds no configuration file, because the
	// commands that need no configuration of the instance still run then.
	Config *config.Config

	// ConfigPath is the path of the configuration file of the instance.
	//
	// It is the path the operator named, or the path the file of the
	// configuration was found at.
	ConfigPath string

	// Args are the arguments of the command, without the name of the
	// command and without the flags of the process.
	//
	// The commands of the upstream backend take no argument, so this is the
	// shape the port adds: a command that reads a database of another
	// program needs to be told which one.
	Args []string
}

// Run carries the command of the given name out.
//
// The rules are the ones of the upstream backend, which reads the name of the
// command out of the arguments of the process and refuses a name that it
// does not know.
//
// Source: packages/backend/src/boot/cli.ts
func Run(ctx context.Context, name string, out io.Writer, env *Environment) error {
	if name == "" || name == "help" {
		WriteHelp(out)
		return nil
	}

	for _, command := range commands {
		if command.Name != name {
			continue
		}
		return command.Run(ctx, out, env)
	}

	return fmt.Errorf("%w: %s\n\nRun 'miuno help' to see the commands of the instance", ErrUnknownCommand, name)
}

// WriteHelp writes the list of the commands of the instance.
//
// The rules are the ones of the upstream backend, which writes the list of
// the commands and the text of each one of them.
//
// Source: packages/backend/src/boot/cli.ts
func WriteHelp(out io.Writer) {
	fmt.Fprintln(out, "Available commands:")
	fmt.Fprintln(out, "  help - Displays this help message")
	fmt.Fprintln(out, "  ping - Tells whether the instance answers")
	fmt.Fprintln(out, "  reset-captcha - Turns the captcha of the instance off")
	fmt.Fprintln(out, "  config - Writes or shows the configuration of the instance")
	fmt.Fprintln(out, "  check - Tells whether the instance reaches its database and its Redis")
	fmt.Fprintln(out, "  search-index - Makes the index that the notes are searched through, or tells whether the instance has it")
	// The names come from the profiles themselves, so that adding a profile
	// cannot leave this line naming fewer programs than the command accepts.
	fmt.Fprintf(out, "  migrate-from - Moves the database of another instance (%s) into this one\n",
		strings.Join(portmigrate.ProfileNames(), ", "))
}

// runPing tells whether the instance answers.
//
// The upstream backend answers with the word `pong` and nothing else.
//
// Source: packages/backend/src/cli/CommandService.ts
func runPing(_ context.Context, out io.Writer, _ *Environment) error {
	fmt.Fprintln(out, "pong")
	return nil
}

// runConfig writes the configuration file of a fresh instance, or shows the
// configuration of the instance.
//
// The command writes the file when the file is not there, and shows the
// configuration of the instance when it is.
//
// The upstream backend has no such command: the file of the example of the
// configuration of it is a file of the repository that the operator copies by
// hand. The port writes it, so that the operator does not have to.
func runConfig(_ context.Context, out io.Writer, env *Environment) error {
	path := env.ConfigPath
	if path == "" {
		path = config.DefaultPath
	}

	if _, err := os.Stat(path); err == nil {
		rendered, err := env.Config.Render()
		if err != nil {
			return err
		}
		fmt.Fprint(out, rendered)
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("cli: look at %s: %w", path, err)
	}

	if err := config.WriteTemplate(path); err != nil {
		return err
	}

	fmt.Fprintf(out, "the configuration of the instance was written to %s\n", path)
	return nil
}
