package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// version is set at build time with -ldflags "-X main.version=x.y.z";
// scripts/build.ps1 takes it from desktop/package.json.
var version = "dev"

const releaseFeed = "https://api.github.com/repos/anmh1205/anyusb/releases/latest"

type releaseInfo struct {
	Tag     string         `json:"tag_name"`
	HTMLURL string         `json:"html_url"`
	Assets  []releaseAsset `json:"assets"`
}

type updateReport struct {
	Current string `json:"current"`
	Latest  string `json:"latest,omitempty"`
	Update  bool   `json:"update_available"`
	Note    string `json:"note,omitempty"`
	HTMLURL string `json:"html_url,omitempty"`
	Check   string `json:"check"`
}

var semverPattern = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

func parseSemver(text string) ([3]int, bool) {
	match := semverPattern.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return [3]int{}, false
	}
	var parts [3]int
	for index := 0; index < 3; index++ {
		value, err := strconv.Atoi(match[index+1])
		if err != nil || value < 0 || value > 1<<24 {
			return [3]int{}, false
		}
		parts[index] = value
	}
	return parts, true
}

func semverLess(left, right [3]int) bool {
	for index := 0; index < 3; index++ {
		if left[index] != right[index] {
			return left[index] < right[index]
		}
	}
	return false
}

func fetchReleaseFrom(ctx context.Context, feed string, client *http.Client) (releaseInfo, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, feed, nil)
	if err != nil {
		return releaseInfo{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return releaseInfo{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return releaseInfo{}, err
	}
	if response.StatusCode == http.StatusNotFound {
		return releaseInfo{}, errNoRelease
	}
	if response.StatusCode != http.StatusOK {
		return releaseInfo{}, fmt.Errorf("release feed returned HTTP %d", response.StatusCode)
	}
	var info releaseInfo
	if err := json.Unmarshal(body, &info); err != nil || info.Tag == "" {
		return releaseInfo{}, errors.New("release feed returned no tag_name")
	}
	return info, nil
}

// fetchLatestRelease is a variable so tests can point it at a stub feed.
var fetchLatestRelease = func(ctx context.Context, client *http.Client) (releaseInfo, error) {
	return fetchReleaseFrom(ctx, releaseFeed, client)
}

var errNoRelease = errors.New("no release published on GitHub yet")

// checkUpdate compares the built version against the latest GitHub release.
func checkUpdate(ctx context.Context) (updateReport, error) {
	report := updateReport{Current: version, Check: "checked"}
	info, err := fetchLatestRelease(ctx, nil)
	if errors.Is(err, errNoRelease) {
		report.Check = "no-release"
		report.Note = "no release published on GitHub yet"
		return report, nil
	}
	if err != nil {
		report.Check = "unreachable"
		return report, err
	}
	report.Latest = info.Tag
	report.HTMLURL = info.HTMLURL
	current, currentOK := parseSemver(version)
	latest, latestOK := parseSemver(info.Tag)
	switch {
	case currentOK && latestOK && semverLess(current, latest):
		report.Update = true
	case currentOK && latestOK:
		report.Note = "up to date"
	case !currentOK:
		report.Note = "development build; cannot compare"
	default:
		report.Note = "latest tag is not a semantic version"
	}
	return report, nil
}
