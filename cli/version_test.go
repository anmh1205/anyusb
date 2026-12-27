package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseSemver(t *testing.T) {
	cases := []struct {
		text  string
		want  [3]int
		valid bool
	}{
		{"0.2.0", [3]int{0, 2, 0}, true},
		{"v1.10.3", [3]int{1, 10, 3}, true},
		{"v0.2.0", [3]int{0, 2, 0}, true},
		{"dev", [3]int{}, false},
		{"", [3]int{}, false},
		{"1.2", [3]int{}, false},
		{"1.2.3.4", [3]int{}, false},
		{"v1.2.x", [3]int{}, false},
		{"99999999.0.0", [3]int{}, false},
	}
	for _, item := range cases {
		got, ok := parseSemver(item.text)
		if ok != item.valid {
			t.Fatalf("parseSemver(%q) valid=%v want %v", item.text, ok, item.valid)
		}
		if ok && got != item.want {
			t.Fatalf("parseSemver(%q) = %v want %v", item.text, got, item.want)
		}
	}
}

func TestSemverLess(t *testing.T) {
	cases := []struct {
		left, right [3]int
		want        bool
	}{
		{[3]int{0, 1, 9}, [3]int{0, 2, 0}, true},
		{[3]int{0, 2, 0}, [3]int{0, 2, 0}, false},
		{[3]int{1, 0, 0}, [3]int{0, 9, 9}, false},
		{[3]int{0, 2, 0}, [3]int{0, 2, 1}, true},
	}
	for _, item := range cases {
		if got := semverLess(item.left, item.right); got != item.want {
			t.Fatalf("semverLess(%v, %v) = %v want %v", item.left, item.right, got, item.want)
		}
	}
}

func TestCheckUpdateAgainstFeed(t *testing.T) {
	originalVersion := version
	version = "0.2.0"
	defer func() { version = originalVersion }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://example.com/r"}`))
		case "/none":
			w.WriteHeader(http.StatusNotFound)
		case "/broken":
			w.Write([]byte(`{"nope":true}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	defer server.Close()

	originalFetch := fetchLatestRelease
	fetchLatestRelease = func(ctx context.Context, c *http.Client) (releaseInfo, error) {
		return fetchReleaseFrom(ctx, server.URL+"/latest", c)
	}
	defer func() { fetchLatestRelease = originalFetch }()

	report, err := checkUpdate(context.Background())
	if err != nil {
		t.Fatalf("checkUpdate against v0.3.0: %v", err)
	}
	if !report.Update || report.Latest != "v0.3.0" || report.Note != "" {
		t.Fatalf("unexpected report: %+v", report)
	}

	fetchLatestRelease = func(ctx context.Context, c *http.Client) (releaseInfo, error) {
		return fetchReleaseFrom(ctx, server.URL+"/none", c)
	}
	report, err = checkUpdate(context.Background())
	if err != nil || report.Check != "no-release" || report.Update {
		t.Fatalf("no-release report: (%+v, %v)", report, err)
	}

	fetchLatestRelease = func(ctx context.Context, c *http.Client) (releaseInfo, error) {
		return fetchReleaseFrom(ctx, server.URL+"/broken", c)
	}
	if _, err := checkUpdate(context.Background()); !errors.Is(err, errNoRelease) && err == nil {
		t.Fatalf("broken feed should error, got %v", err)
	}
}
