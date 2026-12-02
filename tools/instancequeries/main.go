/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"text/template"
)

type variant struct {
	Name  string `json:"name"`
	Order string `json:"order"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("instancequeries", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	source := flags.String("template", "tools/instancequeries/list.sql.tmpl", "template path")
	variants := flags.String("variants", "tools/instancequeries/variants.json", "variant path")
	out := flags.String("out", "sql/federatedinstance-list.sql", "output path")
	check := flags.Bool("check", false, "check output without writing")
	if err := flags.Parse(args); err != nil {
		return err
	}
	templateText, err := os.ReadFile(*source)
	if err != nil {
		return err
	}
	variantText, err := os.ReadFile(*variants)
	if err != nil {
		return err
	}
	var entries []variant
	if err := json.Unmarshal(variantText, &entries); err != nil {
		return err
	}
	tmpl, err := template.New("queries").Option("missingkey=error").Parse(string(templateText))
	if err != nil {
		return err
	}
	var result bytes.Buffer
	if err := tmpl.Execute(&result, entries); err != nil {
		return err
	}
	if *check {
		existing, err := os.ReadFile(*out)
		if err != nil {
			return err
		}
		if !bytes.Equal(existing, result.Bytes()) {
			return fmt.Errorf("instancequeries: %s is stale; run make sqlc", *out)
		}
		return nil
	}
	return os.WriteFile(*out, result.Bytes(), 0o644)
}
