package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	relaiGitHubDownloadBaseURL = relaiGitHubRepoURL + "/releases/download"
	maxReleaseJSONBytes        = 512 * 1024
	maxUpdateChecksumBytes     = 4 * 1024
	maxUpdateZipBytes          = 256 * 1024 * 1024
)

var (
	updateHTTPClient       = &http.Client{Timeout: 15 * time.Second}
	updateLatestReleaseURL = relaiGitHubLatestReleaseURL
	updateDownloadBaseURL  = relaiGitHubDownloadBaseURL
)

type versionNumber struct {
	major int
	minor int
	patch int
}

func (v versionNumber) String() string {
	return strconv.Itoa(v.major) + "." + strconv.Itoa(v.minor) + "." + strconv.Itoa(v.patch)
}

func (v versionNumber) equal(other versionNumber) bool {
	return v.major == other.major && v.minor == other.minor && v.patch == other.patch
}

func (v versionNumber) greater(other versionNumber) bool {
	if v.major != other.major {
		return v.major > other.major
	}
	if v.minor != other.minor {
		return v.minor > other.minor
	}
	return v.patch > other.patch
}

func parseVersionNumber(raw string) (versionNumber, bool) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return versionNumber{}, false
	}
	var values [3]int
	for i, part := range parts {
		if len(part) == 0 || len(part) > 6 {
			return versionNumber{}, false
		}
		for j := range len(part) {
			if part[j] < '0' || part[j] > '9' {
				return versionNumber{}, false
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return versionNumber{}, false
		}
		values[i] = n
	}
	return versionNumber{major: values[0], minor: values[1], patch: values[2]}, true
}

type releaseTag struct {
	raw    string
	plugin versionNumber
	ts     versionNumber
}

func parseReleaseTag(raw string) (releaseTag, bool) {
	if len(raw) < 8 || len(raw) > 64 || raw[0] != 'v' {
		return releaseTag{}, false
	}
	pluginRaw, tsRaw, ok := strings.Cut(raw[1:], "-ts")
	if !ok || pluginRaw == "" || tsRaw == "" {
		return releaseTag{}, false
	}
	pluginVersion, ok := parseVersionNumber(pluginRaw)
	if !ok {
		return releaseTag{}, false
	}
	tsVersion, ok := parseVersionNumber(tsRaw)
	if !ok {
		return releaseTag{}, false
	}
	return releaseTag{raw: raw, plugin: pluginVersion, ts: tsVersion}, true
}

type updateStatus int

const (
	updateUpToDate updateStatus = iota
	updateAvailable
	updateIncompatibleTS
)

type updateCheckResult struct {
	Status updateStatus
	Latest releaseTag
}

func evaluateUpdate(currentPlugin, localTS versionNumber, latest releaseTag) updateCheckResult {
	result := updateCheckResult{Status: updateUpToDate, Latest: latest}
	if latest.plugin.greater(currentPlugin) {
		if latest.ts.equal(localTS) {
			result.Status = updateAvailable
		} else {
			result.Status = updateIncompatibleTS
		}
	}
	return result
}

type githubLatestRelease struct {
	TagName string `json:"tag_name"`
}

func fetchLatestReleaseTag(ctx context.Context) (releaseTag, error) {
	body, err := fetchGitHubBytes(ctx, updateLatestReleaseURL, maxReleaseJSONBytes)
	if err != nil {
		return releaseTag{}, err
	}
	var release githubLatestRelease
	if err := json.Unmarshal(body, &release); err != nil {
		return releaseTag{}, fmt.Errorf("reponse GitHub invalide : %w", err)
	}
	tag, ok := parseReleaseTag(strings.TrimSpace(release.TagName))
	if !ok {
		return releaseTag{}, fmt.Errorf("tag de release invalide : %q", release.TagName)
	}
	return tag, nil
}

func fetchGitHubBytes(ctx context.Context, target string, limit int64) ([]byte, error) {
	resp, err := requestGitHub(ctx, target)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("reponse GitHub trop volumineuse")
	}
	return data, nil
}

func requestGitHub(ctx context.Context, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Relai/"+pluginVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := updateHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func releaseAssetURL(tag releaseTag, asset string) string {
	return updateDownloadBaseURL + "/" + url.PathEscape(tag.raw) + "/" + url.PathEscape(asset)
}

func checkForUpdate(ctx context.Context) (updateCheckResult, error) {
	tag, err := fetchLatestReleaseTag(ctx)
	if err != nil {
		return updateCheckResult{}, err
	}
	current, ok := parseVersionNumber(pluginVersion)
	if !ok {
		return updateCheckResult{}, errors.New("version locale du plugin invalide")
	}
	localTS, ok := parseVersionNumber(requiredTS3Version)
	if !ok {
		return updateCheckResult{}, errors.New("version TS3 locale invalide")
	}
	return evaluateUpdate(current, localTS, tag), nil
}
