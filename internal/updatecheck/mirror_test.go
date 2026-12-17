package updatecheck

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func makeHTTPResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestNormalizeMirrorURL(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"https://mirror.example.com", "https://mirror.example.com/"},
		{"https://mirror.example.com/", "https://mirror.example.com/"},
		{"https://cdn.example.com/gh", "https://cdn.example.com/gh/"},
		{"https://mirror.example.com/{url}", "https://mirror.example.com/{url}"},
		{"https://mirror.example.com/proxy?u={url}", "https://mirror.example.com/proxy?u={url}"},
		{"https://mirror.example.com/gh/{path}", "https://mirror.example.com/gh/{path}"},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080/"},
		{"http://localhost:8080/", "http://localhost:8080/"},
	}
	for _, tc := range valid {
		got, err := NormalizeMirrorURL(tc.in)
		if err != nil {
			t.Errorf("NormalizeMirrorURL(%q) error = %v, want %q", tc.in, err, tc.want)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeMirrorURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"http://mirror.example.com/",
		"ftp://mirror.example.com/",
		"mirror.example.com",
		"https://github.com/",
		"https://api.github.com/",
		"https://user:pass@mirror.example.com/",
		"https://mirror.example.com/#frag",
		"https://mirror.example.com/?foo=bar",
		"https://mirror.example.com/bad url",
	}
	for _, raw := range invalid {
		if got, err := NormalizeMirrorURL(raw); err == nil {
			t.Errorf("NormalizeMirrorURL(%q) unexpectedly succeeded with %q", raw, got)
		} else if !errors.Is(err, ErrInvalidMirrorURL) {
			t.Errorf("NormalizeMirrorURL(%q) err = %v, want ErrInvalidMirrorURL", raw, err)
		}
	}
}

func TestRewriteMirrorURL(t *testing.T) {
	target := "https://github.com/KHWLGH/NonSenseLit/releases/latest/download/update-windows-amd64.json"
	apiTarget := "https://api.github.com/repos/KHWLGH/NonSenseLit/releases?per_page=20"

	got, ok := RewriteMirrorURL("https://gh.example.com/", target)
	if !ok || got != "https://gh.example.com/"+target {
		t.Fatalf("prefix github.com = (%q, %v)", got, ok)
	}
	got, ok = RewriteMirrorURL("https://gh.example.com/", apiTarget)
	if !ok || got != "https://gh.example.com/"+apiTarget {
		t.Fatalf("prefix api.github.com = (%q, %v)", got, ok)
	}
	got, ok = RewriteMirrorURL("https://gh.example.com/p?u={url}", target)
	if !ok || got != "https://gh.example.com/p?u="+target {
		t.Fatalf("template {url} = (%q, %v)", got, ok)
	}
	got, ok = RewriteMirrorURL("https://gh.example.com/{path}", apiTarget)
	if !ok || got != "https://gh.example.com/repos/KHWLGH/NonSenseLit/releases?per_page=20" {
		t.Fatalf("template {path} = (%q, %v)", got, ok)
	}

	// Signed CDN asset hosts and unrelated domains must never be rewritten.
	for _, untouched := range []string{
		"https://release-assets.githubusercontent.com/github-production-release-asset/123?sig=abc",
		"https://objects.githubusercontent.com/github-production-release-asset-2e65be/456",
		"https://gh.example.com/https://github.com/KHWLGH/NonSenseLit/releases/latest",
	} {
		if got, ok := RewriteMirrorURL("https://gh.example.com/", untouched); ok || got != untouched {
			t.Fatalf("URL %q should not be rewritten, got (%q, %v)", untouched, got, ok)
		}
	}
}

func TestMirrorTransportRoutingAndFallback(t *testing.T) {
	t.Run("routes github.com through mirror and leaves asset CDN untouched", func(t *testing.T) {
		var seen []string
		tr := &MirrorTransport{
			Mirror:   "https://mirror.example.com/",
			Fallback: true,
			Base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				seen = append(seen, r.URL.String())
				if r.URL.Host == "mirror.example.com" && r.Host != "" {
					t.Errorf("mirror request preserved stale Host %q", r.Host)
				}
				return makeHTTPResp(http.StatusOK, `{"ok":true}`), nil
			}),
		}

		req, _ := http.NewRequest(http.MethodGet, sampleMirrorTargetURL, nil)
		resp, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatalf("RoundTrip mirror: %v", err)
		}
		_ = resp.Body.Close()

		cdnURL := "https://release-assets.githubusercontent.com/asset.tar.gz"
		req2, _ := http.NewRequest(http.MethodGet, cdnURL, nil)
		resp2, err := tr.RoundTrip(req2)
		if err != nil {
			t.Fatalf("RoundTrip cdn: %v", err)
		}
		_ = resp2.Body.Close()

		if len(seen) != 2 || seen[0] != "https://mirror.example.com/"+sampleMirrorTargetURL || seen[1] != cdnURL {
			t.Fatalf("seen requests = %v", seen)
		}
	})

	t.Run("fallback on mirror 502 and api.github.com 404, but preserves github.com 404", func(t *testing.T) {
		var seen []string
		tr := &MirrorTransport{
			Mirror:   "https://mirror.example.com/",
			Fallback: true,
			Base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				seen = append(seen, r.URL.String())
				switch r.URL.Host {
				case "mirror.example.com":
					if strings.Contains(r.URL.Path, "api.github.com") {
						return makeHTTPResp(http.StatusNotFound, "not supported"), nil
					}
					if strings.Contains(r.URL.Path, "missing.json") {
						return makeHTTPResp(http.StatusNotFound, "no manifest"), nil
					}
					return makeHTTPResp(http.StatusBadGateway, "bad gateway"), nil
				default:
					return makeHTTPResp(http.StatusOK, "direct-ok"), nil
				}
			}),
		}

		// 1. github.com 502 from mirror -> falls back to direct github.com.
		req1, _ := http.NewRequest(http.MethodGet, sampleMirrorTargetURL, nil)
		resp1, err := tr.RoundTrip(req1)
		if err != nil || resp1.StatusCode != http.StatusOK {
			t.Fatalf("502 fallback failed: resp=%v err=%v", resp1, err)
		}
		_ = resp1.Body.Close()

		// 2. api.github.com 404 from mirror -> falls back to direct api.github.com.
		req2, _ := http.NewRequest(http.MethodGet, "https://api.github.com/repos/KHWLGH/NonSenseLit/releases/latest", nil)
		resp2, err := tr.RoundTrip(req2)
		if err != nil || resp2.StatusCode != http.StatusOK {
			t.Fatalf("api 404 fallback failed: resp=%v err=%v", resp2, err)
		}
		_ = resp2.Body.Close()

		// 3. github.com 404 from mirror -> preserved without retrying direct.
		seenBefore := len(seen)
		req3, _ := http.NewRequest(http.MethodGet, "https://github.com/KHWLGH/NonSenseLit/releases/latest/download/missing.json", nil)
		resp3, err := tr.RoundTrip(req3)
		if err != nil || resp3.StatusCode != http.StatusNotFound {
			t.Fatalf("github 404 should stay 404: resp=%v err=%v", resp3, err)
		}
		_ = resp3.Body.Close()
		if len(seen)-seenBefore != 1 {
			t.Fatalf("github 404 unexpectedly retried direct: %v", seen[seenBefore:])
		}
	})

	t.Run("fallback on mirror header timeout", func(t *testing.T) {
		tr := &MirrorTransport{
			Mirror:              "https://mirror.example.com/",
			Fallback:            true,
			MirrorHeaderTimeout: 30 * time.Millisecond,
			Base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host == "mirror.example.com" {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				return makeHTTPResp(http.StatusOK, "direct-fast"), nil
			}),
		}

		req, _ := http.NewRequest(http.MethodGet, sampleMirrorTargetURL, nil)
		resp, err := tr.RoundTrip(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("timeout fallback failed: resp=%v err=%v", resp, err)
		}
		_ = resp.Body.Close()
	})

	t.Run("strict mirror mode does not fall back", func(t *testing.T) {
		var calls int
		tr := &MirrorTransport{
			Mirror:   "https://mirror.example.com/",
			Fallback: false,
			Base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				return makeHTTPResp(http.StatusBadGateway, "down"), nil
			}),
		}
		req, _ := http.NewRequest(http.MethodGet, sampleMirrorTargetURL, nil)
		resp, err := tr.RoundTrip(req)
		if err != nil || resp.StatusCode != http.StatusBadGateway || calls != 1 {
			t.Fatalf("strict mode got status=%v err=%v calls=%d", resp, err, calls)
		}
		_ = resp.Body.Close()
	})
}

func TestProbeMirror(t *testing.T) {
	// 1. Manifest 404 -> falls back to probing raw/main/mygo.json through the mirror.
	var paths []string
	baseOK := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.String())
		if strings.Contains(r.URL.Path, "update-") {
			return makeHTTPResp(http.StatusNotFound, "not found"), nil
		}
		if strings.Contains(r.URL.Path, "mygo.json") {
			return makeHTTPResp(http.StatusOK, `{"name":"NonSenseLit"}`), nil
		}
		return makeHTTPResp(http.StatusBadRequest, "unexpected"), nil
	})
	lat, err := ProbeMirror(context.Background(), "https://mirror.example.com/", ProbeOptions{
		Base:   baseOK,
		Target: "windows-amd64",
	})
	if err != nil || lat < 0 {
		t.Fatalf("ProbeMirror raw fallback failed: lat=%v err=%v", lat, err)
	}
	if len(paths) != 2 || !strings.HasPrefix(paths[0], "https://mirror.example.com/https://github.com/") || !strings.HasPrefix(paths[1], "https://mirror.example.com/https://github.com/") {
		t.Fatalf("unexpected probe paths: %v", paths)
	}

	// 2. HTML error page disguised as HTTP 200 must be rejected.
	baseHTML := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return makeHTTPResp(http.StatusOK, "<!DOCTYPE html><html><body>Parked domain</body></html>"), nil
	})
	if _, err := ProbeMirror(context.Background(), "https://mirror.example.com/", ProbeOptions{Base: baseHTML}); err == nil {
		t.Fatal("expected HTML response to fail ProbeMirror")
	}

	// 3. Invalid mirror URL fails immediately.
	if _, err := ProbeMirror(context.Background(), "http://insecure.example.com/", ProbeOptions{Base: baseOK}); !errors.Is(err, ErrInvalidMirrorURL) {
		t.Fatalf("expected ErrInvalidMirrorURL, got %v", err)
	}
}

func TestClientRejectsSpoofedHTMLURLFromMirror(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.2.0",
			"name": "v0.2.0",
			"body": "Notes",
			"html_url": "https://evil.example.com/fake-installer.exe",
			"draft": false,
			"prerelease": false
		}`))
	}))
	defer srv.Close()

	cli := &Client{HTTPClient: srv.Client(), APIBase: srv.URL}
	rel, err := cli.CheckLatest(context.Background(), "0.1.0", false)
	if err != nil || rel == nil {
		t.Fatalf("CheckLatest: rel=%+v err=%v", rel, err)
	}
	want := "https://github.com/KHWLGH/NonSenseLit/releases/tag/v0.2.0"
	if rel.URL != want {
		t.Fatalf("spoofed HTMLURL was not sanitized: got %q, want %q", rel.URL, want)
	}
}
