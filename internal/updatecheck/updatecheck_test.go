package updatecheck

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"v0.1.0", "0.1.0", 0},
		{"0.1.0", "0.2.0", -1},
		{"0.10.0", "0.2.0", 1},
		{"1.0.0-beta.2", "1.0.0-beta.10", -1},
		{"1.0.0-beta.10", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0-alpha.1", "1.0.0-beta.1", -1},
		{"1.0.0-1", "1.0.0-alpha", -1},
		{"1.0.0+build.1", "1.0.0+build.2", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestIsPrerelease(t *testing.T) {
	if IsPrerelease("v0.1.0") {
		t.Fatal("v0.1.0 should not be prerelease")
	}
	if !IsPrerelease("v0.2.0-beta.1") {
		t.Fatal("v0.2.0-beta.1 should be prerelease")
	}
	if IsPrerelease("0.2.0+build.5") {
		t.Fatal("build metadata alone should not be prerelease")
	}
}

func TestClientCheckLatestStable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/KHWLGH/NonSenseLit/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.2.0",
			"name": "NonSenseLit v0.2.0",
			"body": "### Added\r\n- Faster rendering\r\n",
			"html_url": "https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.2.0",
			"draft": false,
			"prerelease": false,
			"published_at": "2026-12-10T10:00:00Z"
		}`))
	}))
	defer srv.Close()

	cli := &Client{HTTPClient: srv.Client(), APIBase: srv.URL}

	rel, err := cli.CheckLatest(context.Background(), "0.1.0", false)
	if err != nil {
		t.Fatalf("CheckLatest: %v", err)
	}
	if rel == nil || rel.Version != "0.2.0" || rel.Prerelease {
		t.Fatalf("unexpected release: %+v", rel)
	}
	if rel.Notes != "### Added\n- Faster rendering" {
		t.Fatalf("notes not normalized: %q", rel.Notes)
	}

	// Already on 0.2.0 -> up to date.
	rel, err = cli.CheckLatest(context.Background(), "0.2.0", false)
	if err != nil || rel != nil {
		t.Fatalf("expected up to date, got rel=%+v err=%v", rel, err)
	}
}

func TestClientCheckLatestPrereleasesAndNoRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/KHWLGH/NonSenseLit/releases/latest":
			http.NotFound(w, r)
		case "/repos/KHWLGH/NonSenseLit/releases":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[
				{"tag_name":"v0.3.0-draft","draft":true,"prerelease":true},
				{"tag_name":"v0.2.0-beta.2","body":"Beta 2","html_url":"https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.2.0-beta.2","draft":false,"prerelease":true},
				{"tag_name":"v0.2.0-beta.10","body":"Beta 10","html_url":"https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.2.0-beta.10","draft":false,"prerelease":true},
				{"tag_name":"v0.1.5","body":"Stable","html_url":"https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.1.5","draft":false,"prerelease":false}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cli := &Client{HTTPClient: srv.Client(), APIBase: srv.URL}

	// 404 on /releases/latest (no stable release yet) -> up to date without error.
	rel, err := cli.CheckLatest(context.Background(), "0.1.0", false)
	if err != nil || rel != nil {
		t.Fatalf("expected (nil, nil) on 404, got rel=%+v err=%v", rel, err)
	}

	// Prereleases enabled picks highest SemVer non-draft (0.2.0-beta.10 > 0.2.0-beta.2).
	rel, err = cli.CheckLatest(context.Background(), "0.2.0-beta.2", true)
	if err != nil {
		t.Fatalf("CheckLatest prerelease: %v", err)
	}
	if rel == nil || rel.Version != "0.2.0-beta.10" || !rel.Prerelease {
		t.Fatalf("unexpected prerelease: %+v", rel)
	}
}

func TestClientCheckRateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	cli := &Client{HTTPClient: srv.Client(), APIBase: srv.URL}
	_, err := cli.CheckLatest(context.Background(), "0.1.0", false)
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited, got %v", err)
	}
}
