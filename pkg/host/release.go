package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
)

// Release describes a single extension release returned by a fetcher.
type Release struct {
	// Tag is the release tag name, e.g. "v1.2.3".
	Tag string
	// AilloyDocsVersion is the ailloy version whose docs/ this release
	// was built from. Read from the release's manifest.json asset (if
	// present); empty for extensions that don't mirror ailloy content.
	AilloyDocsVersion string
	// PublishedAt is when the release was published.
	PublishedAt time.Time
	// Assets lists the downloadable artifacts.
	Assets []Asset
}

// Asset is a single downloadable file in a release.
type Asset struct {
	Name string
	URL  string
	Size int64
}

// ReleaseFetcher resolves the right release for the host's ailloy
// version. Implementations are expected to return the highest semver
// release whose recorded ailloy_docs_version is ≤ the host's version.
// If no such release exists, the most recent release is returned with
// no error (the host warns about version drift via WarnFn).
type ReleaseFetcher interface {
	LatestMatching(owner, repo, ailloyVersion string) (Release, error)
	Checksum(rel Release, assetName string) (string, error)
}

// GitHubReleases is the production ReleaseFetcher backed by the
// anonymous GitHub releases API. No auth required for public repos.
type GitHubReleases struct {
	Client *http.Client
	// BaseURL allows tests to point at a local fake. Defaults to
	// "https://api.github.com".
	BaseURL string
}

func (g GitHubReleases) baseURL() string {
	if g.BaseURL != "" {
		return strings.TrimRight(g.BaseURL, "/")
	}
	return "https://api.github.com"
}

func (g GitHubReleases) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return http.DefaultClient
}

// LatestMatching pulls the release list and chooses the best match.
func (g GitHubReleases) LatestMatching(owner, repo, ailloyVersion string) (Release, error) {
	releases, err := g.list(owner, repo)
	if err != nil {
		return Release{}, err
	}
	if len(releases) == 0 {
		return Release{}, fmt.Errorf("%s/%s has no releases", owner, repo)
	}

	// Try to honor ailloy version: pick the highest semver whose
	// AilloyDocsVersion ≤ ailloyVersion. If none qualify, fall back to
	// the highest semver overall.
	target, _ := semver.NewVersion(strings.TrimPrefix(ailloyVersion, "v"))
	var best Release
	bestSet := false
	var fallback Release
	fallbackSet := false
	for _, r := range releases {
		rv, err := semver.NewVersion(strings.TrimPrefix(r.Tag, "v"))
		if err != nil {
			continue
		}
		if !fallbackSet || mustVer(fallback.Tag).LessThan(rv) {
			fallback = r
			fallbackSet = true
		}
		if target == nil || r.AilloyDocsVersion == "" {
			continue
		}
		dv, err := semver.NewVersion(strings.TrimPrefix(r.AilloyDocsVersion, "v"))
		if err != nil {
			continue
		}
		if dv.LessThan(target) || dv.Equal(target) {
			if !bestSet || mustVer(best.Tag).LessThan(rv) {
				best = r
				bestSet = true
			}
		}
	}
	if bestSet {
		return best, nil
	}
	if fallbackSet {
		return fallback, nil
	}
	return Release{}, fmt.Errorf("no usable release for %s/%s", owner, repo)
}

// Checksum looks up the SHA256 for assetName in the release's
// "checksums.txt" asset (the convention used by goreleaser and the
// release workflows in nimble-giant repos).
func (g GitHubReleases) Checksum(rel Release, assetName string) (string, error) {
	var checksumAsset Asset
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, "checksums.txt") {
			checksumAsset = a
			break
		}
	}
	if checksumAsset.URL == "" {
		return "", errors.New("release has no checksums.txt asset")
	}

	req, err := http.NewRequest(http.MethodGet, checksumAsset.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := g.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch checksums.txt: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("fetch checksums.txt: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && strings.EqualFold(fields[1], assetName) {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("no checksum for %s in checksums.txt", assetName)
}

func (g GitHubReleases) list(owner, repo string) ([]Release, error) {
	apiURL := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=30", g.baseURL(), owner, repo)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := g.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("list releases: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("list releases: status %d", resp.StatusCode)
	}

	var raw []struct {
		TagName     string    `json:"tag_name"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		Body        string    `json:"body"`
		PublishedAt time.Time `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("parse releases: %w", err)
	}

	out := make([]Release, 0, len(raw))
	for _, r := range raw {
		if r.Draft || r.Prerelease {
			continue
		}
		assets := make([]Asset, 0, len(r.Assets))
		for _, a := range r.Assets {
			assets = append(assets, Asset{
				Name: a.Name,
				URL:  a.BrowserDownloadURL,
				Size: a.Size,
			})
		}
		out = append(out, Release{
			Tag:               r.TagName,
			AilloyDocsVersion: parseAilloyDocsVersion(r.Body),
			PublishedAt:       r.PublishedAt,
			Assets:            assets,
		})
	}
	return out, nil
}

// parseAilloyDocsVersion looks for a `Built from ailloy docs vX.Y.Z`
// line in the release body. Embedded extensions add it via the release
// workflow when they sync from a new ailloy release.
func parseAilloyDocsVersion(body string) string {
	const marker = "ailloy docs "
	for _, line := range strings.Split(body, "\n") {
		idx := strings.Index(strings.ToLower(line), marker)
		if idx < 0 {
			continue
		}
		rest := strings.TrimSpace(line[idx+len(marker):])
		// Stop at first space or non-version char.
		end := len(rest)
		for i, r := range rest {
			if r == ' ' || r == ',' || r == ')' || r == '\r' {
				end = i
				break
			}
		}
		return strings.TrimPrefix(rest[:end], "v")
	}
	return ""
}

// mustVer returns a semver.Version, treating parse errors as 0.0.0.
func mustVer(tag string) *semver.Version {
	v, err := semver.NewVersion(strings.TrimPrefix(tag, "v"))
	if err != nil {
		v, _ = semver.NewVersion("0.0.0")
	}
	return v
}
