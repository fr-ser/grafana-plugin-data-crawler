package github_crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v93/github"

	"grafana-plugin-loader/pkg/testutils"
)

// serveGithub returns a client that sends its requests to the given handler
func serveGithub(t *testing.T, handler http.HandlerFunc) *github.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	url := server.URL + "/"
	client, err := github.NewClient(github.WithURLs(&url, &url))
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	return client
}

func TestGetReleasesLoadsAllPages(t *testing.T) {
	client := serveGithub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/fr-ser/grafana-sqlite-datasource/releases" {
			t.Errorf("Unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("page") == "2" {
			testutils.Write(t, w, `[{"tag_name": "v1.0.0"}]`)
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?page=2>; rel="next"`, r.Host, r.URL.Path))
		testutils.Write(t, w, `[{"tag_name": "v3.0.0"}, {"tag_name": "v2.0.0"}]`)
	})

	releases, err := GetReleases(context.Background(), client)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if len(releases) != 3 || releases[2].TagName != "v1.0.0" {
		t.Errorf("Expected 3 releases. Got: %v", releases)
	}
}

func TestGetTrafficViews(t *testing.T) {
	client := serveGithub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/fr-ser/grafana-sqlite-datasource/traffic/views" {
			t.Errorf("Unexpected path: %s", r.URL.Path)
		}
		testutils.Write(t, w, `{"count": 5, "uniques": 3, "views": [{"timestamp": "2026-12-25T00:00:00Z", "count": 5, "uniques": 3}]}`)
	})

	views, err := GetTrafficViews(context.Background(), client)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if len(views) != 1 || *views[0].Count != 5 || *views[0].Uniques != 3 {
		t.Errorf("Unexpected views: %v", views)
	}
}

func TestRequestErrors(t *testing.T) {
	client := serveGithub(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })

	if _, err := GetReleases(context.Background(), client); err == nil {
		t.Errorf("Expected an error for the releases")
	}
	if _, err := GetTrafficViews(context.Background(), client); err == nil {
		t.Errorf("Expected an error for the traffic views")
	}
}
