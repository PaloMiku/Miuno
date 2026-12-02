//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federatedinstance

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func TestMissingInstanceMetadataIsRefreshed(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/nodeinfo" {
			fmt.Fprintf(w, `{"links":[{"rel":"http://nodeinfo.diaspora.software/ns/schema/2.1","href":%q}]}`, server.URL+"/nodeinfo")
			return
		}
		fmt.Fprint(w, `{"software":{"name":"Example","version":"1.2.3"},"openRegistrations":false}`)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	queries := sqlc.New(pool)
	_, err := queries.InstanceCreate(ctx, sqlc.InstanceCreateParams{ID: "instance", Host: u.Host, FirstRetrievedAt: sqlc.At(time.Now())})
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(pool, queries).WithMetadataClient(server.Client(), true)
	row, err := service.Fetch(ctx, u.Host)
	if err != nil {
		t.Fatal(err)
	}
	service.RefreshMetadataIfNeeded(ctx, []*Instance{row})
	saved, err := service.Fetch(ctx, u.Host)
	if err != nil {
		t.Fatal(err)
	}
	if saved.SoftwareName == nil || *saved.SoftwareName != "example" || saved.SoftwareVersion == nil || *saved.SoftwareVersion != "1.2.3" || saved.InfoUpdatedAt == nil || saved.OpenRegistrations == nil || *saved.OpenRegistrations {
		t.Fatalf("metadata was not stored: %+v", saved)
	}
	if row.SoftwareVersion == nil || *row.SoftwareVersion != "1.2.3" {
		t.Fatalf("response instance did not get refreshed metadata: %+v", row)
	}
}

func TestFailedMetadataRefreshKeepsPreviousVersion(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	queries := sqlc.New(pool)
	if _, err := queries.InstanceCreate(ctx, sqlc.InstanceCreateParams{ID: "instance", Host: u.Host, FirstRetrievedAt: sqlc.At(time.Now())}); err != nil {
		t.Fatal(err)
	}
	service := NewService(pool, queries).WithMetadataClient(server.Client(), true)
	if err := service.Update(ctx, "instance", map[string]any{"softwareName": "old", "softwareVersion": "1.0"}); err != nil {
		t.Fatal(err)
	}
	row, err := service.Fetch(ctx, u.Host)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RefreshMetadata(ctx, row); err == nil {
		t.Fatal("failed metadata request reported success")
	}
	saved, err := service.Fetch(ctx, u.Host)
	if err != nil || saved.SoftwareVersion == nil || *saved.SoftwareVersion != "1.0" || saved.InfoUpdatedAt != nil {
		t.Fatalf("failed refresh changed metadata: %+v, %v", saved, err)
	}
}
