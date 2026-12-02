/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckDetectsStaleOutput(t *testing.T) {
	dir := t.TempDir()
	template := filepath.Join(dir, "template")
	variants := filepath.Join(dir, "variants")
	output := filepath.Join(dir, "output")
	if err := os.WriteFile(template, []byte("{{range .}}{{.Name}}={{.Order}}\n{{end}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(variants, []byte(`[{"name":"one","order":"first"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-template", template, "-variants", variants, "-out", output}
	if err := run(args); err != nil {
		t.Fatalf("generate: %v", err)
	}
	check := append(append([]string{}, args...), "-check")
	if err := run(check); err != nil {
		t.Fatalf("check unchanged output: %v", err)
	}
	if err := os.WriteFile(output, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(check); err == nil {
		t.Fatal("check accepted stale output")
	}
}
