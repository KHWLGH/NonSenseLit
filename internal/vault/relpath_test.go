package vault

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAssetsDirRel(t *testing.T) {
	cases := []struct {
		doc   string
		style string
		want  string
	}{
		{"Plan.md", "", "assets"},
		{"Plan.md", "assets", "assets"},
		{"notes/Plan.md", "assets", "notes/assets"},
		{"notes/sub/Plan.md", "", "notes/sub/assets"},
		{"Plan.md", "filename.assets", "Plan.assets"},
		{"notes/Plan.md", "filename.assets", "notes/Plan.assets"},
		{"", "filename.assets", "assets"},
		{"notes/sub/Plan.md", "root-assets", "assets"},
		{"", "root-assets", "assets"},
	}
	for _, tc := range cases {
		if got := AssetsDirRel(tc.doc, tc.style); got != tc.want {
			t.Errorf("AssetsDirRel(%q, %q) = %q; want %q", tc.doc, tc.style, got, tc.want)
		}
	}
}

func TestRelFromDirAndRelFromDoc(t *testing.T) {
	dirCases := []struct {
		from, to, want string
	}{
		{"", "a.md", "a.md"},
		{".", "notes/a.md", "notes/a.md"},
		{"notes", "notes/a.md", "a.md"},
		{"notes/sub", "notes/a.md", "../a.md"},
		{"notes/sub", "images/pic.png", "../../images/pic.png"},
		{"notes", "notes", "."},
		{"", "", "."},
	}
	for _, tc := range dirCases {
		got, err := RelFromDir(tc.from, tc.to)
		if err != nil || got != tc.want {
			t.Errorf("RelFromDir(%q, %q) = (%q, %v); want (%q, nil)", tc.from, tc.to, got, err, tc.want)
		}
		if link := RelLink(tc.from, tc.to); link != tc.want {
			t.Errorf("RelLink(%q, %q) = %q; want %q", tc.from, tc.to, link, tc.want)
		}
	}

	docCases := []struct {
		from, to, want string
	}{
		{"a.md", "b.md", "b.md"},
		{"a.md", "assets/pic.png", "assets/pic.png"},
		{"notes/a.md", "notes/b.md", "b.md"},
		{"notes/sub/a.md", "notes/b.md", "../b.md"},
		{"notes/sub/a.md", "images/pic.png", "../../images/pic.png"},
	}
	for _, tc := range docCases {
		got, err := RelFromDoc(tc.from, tc.to)
		if err != nil || got != tc.want {
			t.Errorf("RelFromDoc(%q, %q) = (%q, %v); want (%q, nil)", tc.from, tc.to, got, err, tc.want)
		}
		alias, err := RelativePath(tc.from, tc.to)
		if err != nil || alias != tc.want {
			t.Errorf("RelativePath(%q, %q) = (%q, %v); want (%q, nil)", tc.from, tc.to, alias, err, tc.want)
		}
	}

	for _, bad := range [][2]string{
		{"../outside/a.md", "b.md"},
		{"a.md", "../outside.png"},
		{"/abs/a.md", "b.md"},
		{"", "b.md"},
		{"a.md", ""},
	} {
		if _, err := RelFromDoc(bad[0], bad[1]); !errors.Is(err, ErrOutside) {
			t.Errorf("RelFromDoc(%q, %q) err = %v; want ErrOutside", bad[0], bad[1], err)
		}
	}
	if got := RelLink("../escape", "a.md"); got != "" {
		t.Errorf("RelLink escaping = %q; want empty", got)
	}
}

func TestRelWithin(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	img := filepath.Join(root, "photos", "cat.png")
	if err := os.MkdirAll(filepath.Dir(img), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(img, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	outImg := filepath.Join(outside, "dog.png")
	if err := os.WriteFile(outImg, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	rel, inside, err := RelWithin(root, img)
	if err != nil || !inside || rel != "photos/cat.png" {
		t.Fatalf("RelWithin(inside) = (%q, %v, %v); want (photos/cat.png, true, nil)", rel, inside, err)
	}
	// Non-existent file under an existing subdirectory inside root.
	future := filepath.Join(root, "photos", "new.png")
	rel, inside, err = RelWithin(root, future)
	if err != nil || !inside || rel != "photos/new.png" {
		t.Fatalf("RelWithin(future) = (%q, %v, %v); want (photos/new.png, true, nil)", rel, inside, err)
	}
	// Project root itself.
	rel, inside, err = RelWithin(root, root)
	if err != nil || !inside || rel != "" {
		t.Fatalf("RelWithin(root) = (%q, %v, %v); want (\"\", true, nil)", rel, inside, err)
	}
	// Outside file.
	rel, inside, err = RelWithin(root, outImg)
	if err != nil || inside || rel != "" {
		t.Fatalf("RelWithin(outside) = (%q, %v, %v); want (\"\", false, nil)", rel, inside, err)
	}
}

func TestResolveRelative(t *testing.T) {
	root := t.TempDir()
	if err := Write(root, "notes/sub/a.md", "# A\n"); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "notes/b.md", "# B\n"); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "assets/logo.png", "png"); err != nil {
		t.Fatal(err)
	}

	rel, full, err := ResolveRelative(root, "notes/sub/a.md", "../b.md#heading")
	if err != nil || rel != "notes/b.md" || full != filepath.Join(root, "notes", "b.md") {
		t.Fatalf("ResolveRelative(../b.md#heading) = (%q, %q, %v)", rel, full, err)
	}
	rel, full, err = ResolveRelative(root, "notes/sub/a.md", "/assets/logo.png?v=1")
	if err != nil || rel != "assets/logo.png" || full != filepath.Join(root, "assets", "logo.png") {
		t.Fatalf("ResolveRelative(/assets/logo.png) = (%q, %q, %v)", rel, full, err)
	}
	rel, full, err = ResolveRelative(root, "", "./notes/b.md")
	if err != nil || rel != "notes/b.md" || full != filepath.Join(root, "notes", "b.md") {
		t.Fatalf("ResolveRelative(root doc) = (%q, %q, %v)", rel, full, err)
	}

	for _, bad := range []string{
		"../../../etc/passwd",
		"https://example.com/a.md",
		"mailto:test@example.com",
		"#only-anchor",
		"//server/share/a.md",
		"",
	} {
		if _, _, err := ResolveRelative(root, "notes/sub/a.md", bad); !errors.Is(err, ErrOutside) {
			t.Errorf("ResolveRelative(%q) err = %v; want ErrOutside", bad, err)
		}
	}
}

func TestRebaseRelative(t *testing.T) {
	cases := []struct {
		oldDoc  string
		newDoc  string
		link    string
		want    string
		changed bool
	}{
		{"a.md", "notes/a.md", "photos/cat.png", "../photos/cat.png", true},
		{"a.md", "notes/a.md", "./photos/cat.png", "../photos/cat.png", true},
		{"notes/a.md", "a.md", "../photos/cat.png", "photos/cat.png", true},
		{"notes/sub/a.md", "notes/a.md", "../other.md#sec", "other.md#sec", true},
		{"notes/a.md", "archive/deep/a.md", "./other.md?raw=1#top", "../../notes/other.md?raw=1#top", true},
		{"a.md", "notes/sub/a.md", "./sub/x.md", "../../sub/x.md", true},
		{"notes/sub/a.md", "notes/a.md", "./sibling.md", "./sub/sibling.md", true},
		// Same directory rename leaves relative links untouched.
		{"notes/a.md", "notes/renamed.md", "./b.md", "./b.md", false},
		// URLs, anchors, root-anchored links, and escaping paths stay untouched.
		{"a.md", "notes/a.md", "https://example.com/a.png", "https://example.com/a.png", false},
		{"a.md", "notes/a.md", "#section", "#section", false},
		{"a.md", "notes/a.md", "/assets/logo.png", "/assets/logo.png", false},
		{"a.md", "notes/a.md", "../outside.png", "../outside.png", false},
	}
	for _, tc := range cases {
		got, changed := RebaseRelative(tc.oldDoc, tc.newDoc, tc.link)
		if got != tc.want || changed != tc.changed {
			t.Errorf("RebaseRelative(%q -> %q, %q) = (%q, %v); want (%q, %v)",
				tc.oldDoc, tc.newDoc, tc.link, got, changed, tc.want, tc.changed)
		}
	}
}

func TestRebaseTargetMove(t *testing.T) {
	cases := []struct {
		doc       string
		oldTarget string
		newTarget string
		link      string
		want      string
		changed   bool
	}{
		// Single file rename in same folder.
		{"notes/a.md", "notes/b.md", "notes/c.md", "./b.md#intro", "./c.md#intro", true},
		{"notes/a.md", "notes/b.md", "notes/c.md", "b.md", "c.md", true},
		// Single file moved to another folder.
		{"notes/a.md", "notes/b.md", "archive/b.md", "./b.md", "../archive/b.md", true},
		// Root-anchored link updated on file move.
		{"notes/a.md", "notes/b.md", "archive/b.md", "/notes/b.md#top", "/archive/b.md#top", true},
		// Folder move updates links pointing inside that folder.
		{"index.md", "guides", "docs/guides", "guides/setup.md#win", "docs/guides/setup.md#win", true},
		{"notes/a.md", "guides", "docs/guides", "../guides/setup.md", "../docs/guides/setup.md", true},
		// Unrelated target or external URL stays unchanged.
		{"notes/a.md", "notes/b.md", "notes/c.md", "./other.md", "./other.md", false},
		{"notes/a.md", "notes/b.md", "notes/c.md", "https://example.com/b.md", "https://example.com/b.md", false},
		{"notes/a.md", "notes/b.md", "notes/c.md", "#b", "#b", false},
	}
	for _, tc := range cases {
		got, changed := RebaseTargetMove(tc.doc, tc.oldTarget, tc.newTarget, tc.link)
		if got != tc.want || changed != tc.changed {
			t.Errorf("RebaseTargetMove(doc=%q, %q -> %q, %q) = (%q, %v); want (%q, %v)",
				tc.doc, tc.oldTarget, tc.newTarget, tc.link, got, changed, tc.want, tc.changed)
		}
	}
}
