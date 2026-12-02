/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartupRejectsArgumentsBeforeConfigDiscovery(t *testing.T) {
	for _, tt := range []struct {
		arg  string
		code int
		text string
	}{
		{"--help", 0, "Usage of miuno"},
		{"--misspelled-startup-flag", 2, "flag provided but not defined"},
	} {
		t.Run(tt.arg, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".config.yaml"), []byte("invalid: ["), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestStartupProcess$", "--", tt.arg)
			cmd.Dir = dir
			output, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			code := 0
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != tt.code || !strings.Contains(string(output), tt.text) {
				t.Fatalf("exit %d, output %q", code, output)
			}
		})
	}
}

func TestStartupProcess(t *testing.T) {
	if len(os.Args) == 4 && os.Args[1] == "-test.run=^TestStartupProcess$" && os.Args[2] == "--" {
		os.Args = []string{os.Args[0], os.Args[3]}
		main()
	}
}
