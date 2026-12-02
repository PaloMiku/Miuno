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
	"reflect"
	"testing"
)

func TestFetchNodeInfoFollowsDiscoveryAndReadsSoftware(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/nodeinfo":
			fmt.Fprintf(w, `{"links":[{"rel":"http://nodeinfo.diaspora.software/ns/schema/2.0","href":%q},{"rel":"http://nodeinfo.diaspora.software/ns/schema/2.1","href":%q}]}`, server.URL+"/old", server.URL+"/nodeinfo")
		case "/nodeinfo":
			fmt.Fprint(w, `{"software":{"name":"CinderFish","version":"0.2.0"},"openRegistrations":false}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	metadata, err := FetchNodeInfo(context.Background(), server.Client(), server.URL, true)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.SoftwareName != "cinderfish" || metadata.SoftwareVersion != "0.2.0" || metadata.OpenRegistrations == nil || *metadata.OpenRegistrations {
		t.Fatalf("wrong metadata: %+v", metadata)
	}
}

func TestFetchNodeInfoRejectsOtherHosts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"links":[{"rel":"http://nodeinfo.diaspora.software/ns/schema/2.1","href":"http://other.example/nodeinfo"}]}`)
	}))
	defer server.Close()
	if _, err := FetchNodeInfo(context.Background(), server.Client(), server.URL, true); err == nil {
		t.Fatal("cross-host nodeinfo accepted")
	}
}

func TestFetchNodeInfoRejectsRedirectToAnotherHost(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("followed redirect to another host")
	}))
	defer other.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer server.Close()
	if _, err := FetchNodeInfo(context.Background(), server.Client(), server.URL, true); err == nil {
		t.Fatal("cross-host redirect accepted")
	}
}

type metadataRefreshRecorder struct {
	hosts []string
}

func (r *metadataRefreshRecorder) RefreshIfStale(_ context.Context, host string) {
	r.hosts = append(r.hosts, host)
}

func TestRefreshMetadataIfNeededUsesCompleteMetadataRefresherForInstancesWithoutImages(t *testing.T) {
	refresher := &metadataRefreshRecorder{}
	service := NewService(nil, nil).WithMetadataRefresher(refresher)
	empty := ""
	iconURL := "https://has-icon.example/icon.png"

	service.RefreshMetadataIfNeeded(context.Background(), []*Instance{
		{Host: "one.example"},
		nil,
		{Host: "two.example", FaviconURL: &empty},
		{Host: "has-icon.example", IconURL: &iconURL},
	})

	want := []string{"one.example", "two.example"}
	if !reflect.DeepEqual(refresher.hosts, want) {
		t.Fatalf("refreshed hosts %v, want %v", refresher.hosts, want)
	}
}
