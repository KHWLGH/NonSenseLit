package updatecheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultMirrorHeaderTimeout = 10 * time.Second
	defaultProbeTimeout        = 10 * time.Second
	sampleMirrorTargetURL      = "https://github.com/KHWLGH/NonSenseLit/releases/latest/download/update-windows-amd64.json"
)

// ErrInvalidMirrorURL reports that a user-supplied GitHub mirror URL is
// malformed or violates the HTTPS-only policy.
var ErrInvalidMirrorURL = errors.New("updatecheck: invalid mirror URL")

// NormalizeMirrorURL validates and normalizes a custom GitHub acceleration
// prefix or URL template.
//
// Supported forms:
//   - Empty string: direct GitHub (returns "", nil).
//   - Prefix mode: "https://mirror.example.com" or "https://mirror.example.com/"
//     (normalized with a trailing slash; rewrites target URLs to "<prefix><target>").
//   - Template mode: URL containing "{url}" (full original URL) and/or "{path}"
//     (path and optional query after the host).
//
// Only HTTPS URLs are permitted, except plain HTTP on loopback addresses for
// local proxies and automated tests.
func NormalizeMirrorURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= 0x20 || s[i] == 0x7f {
			return "", fmt.Errorf("%w: contains whitespace or control characters", ErrInvalidMirrorURL)
		}
	}

	isTemplate := strings.Contains(s, "{url}") || strings.Contains(s, "{path}")
	probe := s
	if isTemplate {
		probe = strings.ReplaceAll(probe, "{url}", sampleMirrorTargetURL)
		if strings.Contains(probe, "/{path}") {
			probe = strings.ReplaceAll(probe, "/{path}", "/KHWLGH/NonSenseLit/releases")
		} else {
			probe = strings.ReplaceAll(probe, "{path}", "/KHWLGH/NonSenseLit/releases")
		}
	}

	u, err := url.Parse(probe)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidMirrorURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("%w: missing host", ErrInvalidMirrorURL)
	}
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(host)) {
		return "", fmt.Errorf("%w: mirror URL must use https://", ErrInvalidMirrorURL)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: embedded credentials are not allowed", ErrInvalidMirrorURL)
	}
	if u.Fragment != "" {
		return "", fmt.Errorf("%w: URL fragment is not allowed", ErrInvalidMirrorURL)
	}
	if IsAcceleratableGitHubHost(host) {
		return "", fmt.Errorf("%w: mirror host cannot be github.com itself", ErrInvalidMirrorURL)
	}
	if !isTemplate {
		if u.RawQuery != "" {
			return "", fmt.Errorf("%w: prefix URL cannot have a query string without {url} or {path}", ErrInvalidMirrorURL)
		}
		if !strings.HasSuffix(s, "/") {
			s += "/"
		}
	}
	if _, ok := RewriteMirrorURL(s, sampleMirrorTargetURL); !ok {
		return "", fmt.Errorf("%w: failed to build valid accelerated URL", ErrInvalidMirrorURL)
	}
	return s, nil
}

// IsAcceleratableGitHubHost reports whether host is a GitHub origin that update
// mirror prefixes should rewrite. Signed release asset CDN hosts
// (release-assets.githubusercontent.com, objects.githubusercontent.com) are
// intentionally excluded so mirrors that return 302 asset redirects do not fail
// on double-prefixed CDN URLs.
func IsAcceleratableGitHubHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "github.com" || h == "api.github.com"
}

// RewriteMirrorURL rewrites a GitHub request URL through mirror when target
// points to an acceleratable GitHub host. Returns (target, false) unchanged if
// mirror is empty/invalid or target should not be rewritten.
func RewriteMirrorURL(mirror, target string) (string, bool) {
	m := strings.TrimSpace(mirror)
	if m == "" {
		return target, false
	}
	tu, err := url.Parse(target)
	if err != nil || !IsAcceleratableGitHubHost(tu.Hostname()) {
		return target, false
	}
	if !strings.EqualFold(tu.Scheme, "https") && !strings.EqualFold(tu.Scheme, "http") {
		return target, false
	}

	var out string
	if strings.Contains(m, "{url}") || strings.Contains(m, "{path}") {
		pq := tu.EscapedPath()
		if tu.RawQuery != "" {
			pq += "?" + tu.RawQuery
		}
		out = m
		out = strings.ReplaceAll(out, "{url}", target)
		if strings.Contains(out, "/{path}") {
			out = strings.ReplaceAll(out, "/{path}", "/"+strings.TrimPrefix(pq, "/"))
		} else {
			out = strings.ReplaceAll(out, "{path}", pq)
		}
	} else {
		if !strings.HasSuffix(m, "/") {
			m += "/"
		}
		out = m + target
	}

	ru, err := url.Parse(out)
	if err != nil || ru.Hostname() == "" {
		return target, false
	}
	scheme := strings.ToLower(ru.Scheme)
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(ru.Hostname())) {
		return target, false
	}
	return out, true
}

// MirrorTransport is an http.RoundTripper that routes GitHub update requests
// through a user-configured mirror prefix/template and optionally falls back to
// direct GitHub when the mirror fails.
type MirrorTransport struct {
	Base                http.RoundTripper
	Mirror              string
	Fallback            bool
	MirrorHeaderTimeout time.Duration
}

// RoundTrip executes req, rewriting github.com and api.github.com GET/HEAD
// requests through Mirror. When Fallback is true, network errors, header
// timeouts, and mirror rejection statuses automatically fall back to direct
// GitHub without mutating the caller's request.
func (t *MirrorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	if req == nil || req.URL == nil || (req.Method != http.MethodGet && req.Method != http.MethodHead) {
		return base.RoundTrip(req)
	}
	rewritten, ok := RewriteMirrorURL(t.Mirror, req.URL.String())
	if !ok {
		return base.RoundTrip(req)
	}
	rewrittenURL, err := url.Parse(rewritten)
	if err != nil {
		return base.RoundTrip(req)
	}

	origHost := req.URL.Hostname()
	if !t.Fallback {
		mirrorReq := req.Clone(req.Context())
		mirrorReq.URL = rewrittenURL
		mirrorReq.Host = ""
		return base.RoundTrip(mirrorReq)
	}

	headerTimeout := t.MirrorHeaderTimeout
	if headerTimeout <= 0 {
		headerTimeout = defaultMirrorHeaderTimeout
	}
	reqCtx, cancel := context.WithCancel(req.Context())
	mirrorReq := req.Clone(reqCtx)
	mirrorReq.URL = rewrittenURL
	mirrorReq.Host = ""

	var timedOut atomic.Bool
	timer := time.AfterFunc(headerTimeout, func() {
		timedOut.Store(true)
		cancel()
	})
	resp, err := base.RoundTrip(mirrorReq)
	if !timer.Stop() && timedOut.Load() {
		if resp != nil {
			_ = resp.Body.Close()
			resp = nil
		}
		if err == nil {
			err = errors.New("updatecheck: mirror response header timeout")
		}
	}

	if err != nil {
		cancel()
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		return base.RoundTrip(req)
	}

	if shouldFallbackMirrorStatus(origHost, resp.StatusCode) && req.Context().Err() == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		cancel()
		return base.RoundTrip(req)
	}

	resp.Body = &cancelOnCloseBody{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

func shouldFallbackMirrorStatus(origHost string, status int) bool {
	if status >= 500 || status == http.StatusForbidden || status == http.StatusMethodNotAllowed || status == http.StatusTooManyRequests {
		return true
	}
	// Many lightweight gh-proxy instances do not proxy api.github.com and
	// answer 404; fall back to direct api.github.com in that case while
	// keeping legitimate 404s on github.com release manifests intact.
	if strings.EqualFold(origHost, "api.github.com") && status == http.StatusNotFound {
		return true
	}
	return false
}

type cancelOnCloseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelOnCloseBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// ProbeOptions configures ProbeMirror connectivity testing.
type ProbeOptions struct {
	Base     http.RoundTripper
	Repo     string
	Target   string
	Timeout  time.Duration
	ProbeURL string // optional override for deterministic unit tests
}

// ProbeMirror checks whether mirrorURL (or direct GitHub when empty) can reach
// NonSenseLit's GitHub release/repository assets without falling back to direct
// GitHub, returning the round-trip latency on success.
func ProbeMirror(ctx context.Context, mirrorURL string, opts ProbeOptions) (time.Duration, error) {
	norm, err := NormalizeMirrorURL(mirrorURL)
	if err != nil {
		return 0, err
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultProbeTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	repo := strings.Trim(strings.TrimSpace(opts.Repo), "/")
	if repo == "" {
		repo = DefaultRepo
	}
	target := strings.TrimSpace(opts.Target)
	if target == "" {
		target = runtime.GOOS + "-" + runtime.GOARCH
	}

	cli := &http.Client{
		Transport: &MirrorTransport{
			Base:     opts.Base,
			Mirror:   norm,
			Fallback: false,
		},
		CheckRedirect: probeCheckRedirect,
	}

	start := time.Now()
	if strings.TrimSpace(opts.ProbeURL) != "" {
		if err := probeJSONEndpoint(ctx, cli, opts.ProbeURL, ""); err != nil {
			return 0, err
		}
		return time.Since(start), nil
	}

	// 1. Prefer probing the actual MyGo release manifest path.
	manifestURL := "https://github.com/" + repo + "/releases/latest/download/update-" + url.PathEscape(target) + ".json"
	err = probeJSONEndpoint(ctx, cli, manifestURL, "")
	if err == nil {
		return time.Since(start), nil
	}
	// 2. If the repository has no signed release manifest yet (404), fall back
	// to probing mygo.json from the repository so the mirror can still be verified.
	var statusErr *probeStatusError
	if errors.As(err, &statusErr) && statusErr.Code == http.StatusNotFound {
		rawURL := "https://github.com/" + repo + "/raw/main/mygo.json"
		if err2 := probeJSONEndpoint(ctx, cli, rawURL, "NonSenseLit"); err2 == nil {
			return time.Since(start), nil
		} else {
			return 0, err2
		}
	}
	return 0, err
}

type probeStatusError struct {
	Code   int
	Status string
}

func (e *probeStatusError) Error() string {
	return "HTTP " + e.Status
}

func probeJSONEndpoint(ctx context.Context, cli *http.Client, targetURL, wantSubstr string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "mygo-updater")
	resp, err := cli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &probeStatusError{Code: resp.StatusCode, Status: resp.Status}
	}
	sample, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if err != nil {
		return err
	}
	trimmed := bytes.TrimSpace(sample)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("unexpected non-JSON response (possible mirror error page)")
	}
	if wantSubstr != "" && !bytes.Contains(trimmed, []byte(wantSubstr)) {
		return errors.New("unexpected response content from mirror")
	}
	return nil
}

func probeCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	scheme := strings.ToLower(req.URL.Scheme)
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(req.URL.Hostname())) {
		return fmt.Errorf("refusing non-HTTPS redirect to %s", req.URL.Redacted())
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isCanonicalGitHubRepoURL(raw, repo string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || !strings.EqualFold(u.Hostname(), "github.com") {
		return false
	}
	r := strings.Trim(strings.TrimSpace(repo), "/")
	if r == "" {
		r = DefaultRepo
	}
	prefix := "/" + strings.ToLower(r) + "/"
	return strings.HasPrefix(strings.ToLower(u.Path), prefix)
}
