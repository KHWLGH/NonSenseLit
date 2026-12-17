// Package updatecheck implements pure-Go semantic version comparison and a
// GitHub Releases fallback update checker. It never imports mygo or any UI
// package so domain isolation is preserved.
package updatecheck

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
	DefaultRepo        = "KHWLGH/NonSenseLit"
	DefaultRepoURL     = "https://github.com/KHWLGH/NonSenseLit"
	DefaultReleasesURL = "https://github.com/KHWLGH/NonSenseLit/releases"
	DefaultAPIBase     = "https://api.github.com"

	maxResponseBytes = 2 << 20 // 2 MiB
	defaultTimeout   = 15 * time.Second
)

// ErrRateLimited reports that the GitHub Releases API rejected the check due
// to rate limiting.
var ErrRateLimited = errors.New("updatecheck: GitHub API rate limit exceeded")

// Release describes a newer GitHub Release discovered by Client.CheckLatest.
type Release struct {
	Version     string
	TagName     string
	Name        string
	Notes       string
	URL         string
	PublishedAt time.Time
	Prerelease  bool
}

// Client queries GitHub Releases for versions newer than the running app.
type Client struct {
	HTTPClient *http.Client
	APIBase    string
	Repo       string
	UserAgent  string
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
}

// NormalizeVersion strips surrounding whitespace and a single leading "v"/"V".
func NormalizeVersion(v string) string {
	s := strings.TrimSpace(v)
	if len(s) > 1 && (s[0] == 'v' || s[0] == 'V') {
		s = s[1:]
	}
	return s
}

// IsPrerelease reports whether v has a SemVer prerelease suffix (e.g. "-beta.1").
func IsPrerelease(v string) bool {
	s := NormalizeVersion(v)
	if before, _, ok := strings.Cut(s, "+"); ok {
		s = before
	}
	_, pre, ok := strings.Cut(s, "-")
	return ok && pre != ""
}

// ReleaseTagURL returns the canonical GitHub release page URL for version.
func ReleaseTagURL(repo, version string) string {
	r := strings.Trim(strings.TrimSpace(repo), "/")
	if r == "" {
		r = DefaultRepo
	}
	norm := NormalizeVersion(version)
	if norm == "" {
		return "https://github.com/" + r + "/releases"
	}
	return "https://github.com/" + r + "/releases/tag/" + url.PathEscape("v"+norm)
}

// CompareVersions compares two SemVer-style version strings (with optional "v"
// prefix), returning -1 if a < b, 0 if a == b, and +1 if a > b.
func CompareVersions(a, b string) int {
	va := parseSemver(a)
	vb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if va.core[i] != vb.core[i] {
			if va.core[i] < vb.core[i] {
				return -1
			}
			return 1
		}
	}
	// Release > prerelease.
	switch {
	case len(va.pre) == 0 && len(vb.pre) == 0:
		return 0
	case len(va.pre) == 0:
		return 1
	case len(vb.pre) == 0:
		return -1
	}
	n := min(len(va.pre), len(vb.pre))
	for i := 0; i < n; i++ {
		if c := comparePreIdent(va.pre[i], vb.pre[i]); c != 0 {
			return c
		}
	}
	if len(va.pre) < len(vb.pre) {
		return -1
	}
	if len(va.pre) > len(vb.pre) {
		return 1
	}
	return 0
}

type semver struct {
	core [3]int64
	pre  []string
}

func parseSemver(raw string) semver {
	s := NormalizeVersion(raw)
	if before, _, ok := strings.Cut(s, "+"); ok {
		s = before
	}
	coreStr, preStr, hasPre := strings.Cut(s, "-")
	var out semver
	parts := strings.Split(coreStr, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.ParseInt(parts[i], 10, 64)
		if err == nil && n >= 0 {
			out.core[i] = n
		}
	}
	if hasPre && preStr != "" {
		out.pre = strings.Split(preStr, ".")
	}
	return out
}

func comparePreIdent(a, b string) int {
	if a == b {
		return 0
	}
	na, errA := parseNumericIdent(a)
	nb, errB := parseNumericIdent(b)
	switch {
	case errA == nil && errB == nil:
		if na < nb {
			return -1
		}
		if na > nb {
			return 1
		}
		return 0
	case errA == nil:
		// Numeric identifiers always have lower precedence than non-numeric.
		return -1
	case errB == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

func parseNumericIdent(s string) (int64, error) {
	if s == "" {
		return 0, errors.New("empty")
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, errors.New("non-numeric")
		}
	}
	return strconv.ParseInt(s, 10, 64)
}

// CheckLatest returns the newest published GitHub Release strictly newer than
// currentVersion, or (nil, nil) when the app is already up to date (or the
// repository has no published releases yet).
func (c *Client) CheckLatest(ctx context.Context, currentVersion string, includePrereleases bool) (*Release, error) {
	repo := strings.Trim(strings.TrimSpace(c.Repo), "/")
	if repo == "" {
		repo = DefaultRepo
	}
	apiBase := strings.TrimRight(strings.TrimSpace(c.APIBase), "/")
	if apiBase == "" {
		apiBase = DefaultAPIBase
	}

	var endpoint string
	if includePrereleases {
		endpoint = apiBase + "/repos/" + repo + "/releases?per_page=20"
	} else {
		endpoint = apiBase + "/repos/" + repo + "/releases/latest"
	}

	body, found, err := c.fetchJSON(ctx, endpoint, currentVersion)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}

	current := NormalizeVersion(currentVersion)

	if !includePrereleases {
		var item ghRelease
		if err := json.Unmarshal(body, &item); err != nil {
			return nil, fmt.Errorf("updatecheck: decode latest release: %w", err)
		}
		if item.Draft || item.Prerelease {
			return nil, nil
		}
		rel := toRelease(repo, item)
		if rel.Version == "" || CompareVersions(rel.Version, current) <= 0 {
			return nil, nil
		}
		return &rel, nil
	}

	var items []ghRelease
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("updatecheck: decode releases: %w", err)
	}
	var best *Release
	for _, item := range items {
		if item.Draft {
			continue
		}
		rel := toRelease(repo, item)
		if rel.Version == "" {
			continue
		}
		if best == nil || CompareVersions(rel.Version, best.Version) > 0 {
			r := rel
			best = &r
		}
	}
	if best == nil || CompareVersions(best.Version, current) <= 0 {
		return nil, nil
	}
	return best, nil
}

func (c *Client) fetchJSON(ctx context.Context, endpoint, currentVersion string) ([]byte, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, false, fmt.Errorf("updatecheck: request: %w", err)
	}
	ua := strings.TrimSpace(c.UserAgent)
	if ua == "" {
		if v := NormalizeVersion(currentVersion); v != "" {
			ua = "NonSenseLit/" + v
		} else {
			ua = "NonSenseLit"
		}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", ua)

	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultTimeout}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("updatecheck: fetch: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, false, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests ||
		(resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0") {
		return nil, false, ErrRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("updatecheck: unexpected HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, false, fmt.Errorf("updatecheck: read response: %w", err)
	}
	return data, true, nil
}

func toRelease(repo string, item ghRelease) Release {
	ver := NormalizeVersion(item.TagName)
	notes := strings.TrimSpace(strings.ReplaceAll(item.Body, "\r\n", "\n"))
	link := strings.TrimSpace(item.HTMLURL)
	if !isCanonicalGitHubRepoURL(link, repo) {
		link = ReleaseTagURL(repo, item.TagName)
	}
	return Release{
		Version:     ver,
		TagName:     strings.TrimSpace(item.TagName),
		Name:        strings.TrimSpace(item.Name),
		Notes:       notes,
		URL:         link,
		PublishedAt: item.PublishedAt,
		Prerelease:  item.Prerelease || IsPrerelease(ver),
	}
}
