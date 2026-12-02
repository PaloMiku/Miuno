/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 *
 * Command apilist writes the names of the endpoints of the port as a JSON
 * array, in the order of the registry.
 *
 * The names are the ones the client calls, so the check of the contract of the
 * two repositories reads them from here rather than from a copy: a name that
 * the port serves and the client does not know is a call the client cannot
 * make, and a name the client asks for and the port does not serve is a call
 * that answers 404.
 */
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
)

func main() {
	native := flag.Bool("native", false, "write Miuno route descriptors for the client")
	out := flag.String("out", "", "write to this file instead of the standard output")
	flag.Parse()
	endpoints.Register(api.Default)

	var output any = api.Default.Names()
	if *native {
		routes := make(map[string]api.NativeRoute)
		for _, spec := range api.Default.All() {
			if spec.Native.Method != "" {
				route := spec.Native
				route.Path = api.NativeBasePath + route.Path
				routes[spec.Name] = route
			}
		}
		output = routes
	}

	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, "apilist: write the routes:", err)
		os.Exit(1)
	}

	if *out == "" {
		if _, err := os.Stdout.Write(buffer.Bytes()); err != nil {
			fmt.Fprintln(os.Stderr, "apilist: write the routes:", err)
			os.Exit(1)
		}
		return
	}
	if err := os.WriteFile(*out, buffer.Bytes(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "apilist: write the routes:", err)
		os.Exit(1)
	}
}
