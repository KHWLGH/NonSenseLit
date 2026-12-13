package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelativeLinksFollowAndHistory(t *testing.T) {
	a, _ := newTestAppWithProject(t, map[string]string{
		"index.md":      "# Home\n\nGo to [Guide](./docs/guide.md#usage).\n",
		"docs/guide.md": "# Guide\n\n## Intro\n\nHello.\n\n## Usage\n\nDetails here.\n",
	})
	var externalOpened string
	a.onOpenExternal = func(u string) { externalOpened = u }

	if err := a.openProjectDoc("index.md", true); err != nil {
		t.Fatal(err)
	}

	// Follow relative link with heading anchor.
	a.followLink("./docs/guide.md#usage")
	if a.doc == nil || a.doc.rel != "docs/guide.md" {
		t.Fatalf("after followLink, active doc = %v, want docs/guide.md", a.doc)
	}

	// Same-doc heading anchor jump.
	a.followLink("#intro")
	if a.doc.rel != "docs/guide.md" {
		t.Fatalf("same-doc anchor changed file to %q", a.doc.rel)
	}

	// Alt+Left history back to docs/guide.md#usage, then back to index.md.
	if !a.goHistory(-1) {
		t.Fatalf("expected history back #1 to succeed")
	}
	if !a.goHistory(-1) {
		t.Fatalf("expected history back #2 to succeed")
	}
	if a.doc.rel != "index.md" {
		t.Fatalf("after Alt+Left history back, doc = %q, want index.md", a.doc.rel)
	}

	// Alt+Right history forward back to docs/guide.md.
	if !a.goHistory(1) {
		t.Fatalf("expected history forward to succeed")
	}
	if a.doc.rel != "docs/guide.md" {
		t.Fatalf("after Alt+Right history forward, doc = %q, want docs/guide.md", a.doc.rel)
	}

	// External link invokes external opener without navigating away.
	a.followLink("https://example.com/zine")
	if externalOpened != "https://example.com/zine" {
		t.Fatalf("externalOpened = %q, want https://example.com/zine", externalOpened)
	}
	if a.doc.rel != "docs/guide.md" {
		t.Fatalf("external link unexpectedly changed active doc to %q", a.doc.rel)
	}
}

func TestLinkSuggestFilesPinyinAndHeadings(t *testing.T) {
	a, _ := newTestAppWithProject(t, map[string]string{
		"index.md":       "# 首页\n\n## 目录概览\n\n## 写作规范\n",
		"notes/文学笔记.md":  "# 文学笔记\n\n## 叙事结构\n",
		"notes/guide.md": "# Guide\n",
	})
	if err := a.openProjectDoc("index.md", true); err != nil {
		t.Fatal(err)
	}

	// 1. Pinyin fuzzy completion for Chinese filename ("wxbj" -> 文学笔记).
	items := a.suggestLinks(a.doc, "wxbj")
	foundCN := false
	for _, it := range items {
		if strings.HasSuffix(it.Path, "notes/文学笔记.md") {
			foundCN = true
			break
		}
	}
	if !foundCN {
		t.Fatalf("pinyin link suggest 'wxbj' missed notes/文学笔记.md; got %+v", items)
	}

	// 2. Same-document heading completion via "#".
	heads := a.suggestLinks(a.doc, "#")
	if len(heads) < 2 {
		t.Fatalf("expected >=2 heading completions for '#', got %+v", heads)
	}

	// 3. Cross-document heading completion via "notes/文学笔记.md#".
	cross := a.suggestLinks(a.doc, "./notes/文学笔记.md#")
	foundCross := false
	for _, it := range cross {
		if strings.Contains(it.Label, "叙事结构") {
			foundCross = true
			break
		}
	}
	if !foundCross {
		t.Fatalf("cross-doc heading suggest missed 叙事结构; got %+v", cross)
	}
}

func TestRenameAndMoveRewritesProjectRelativeLinks(t *testing.T) {
	a, projDir := newTestAppWithProject(t, map[string]string{
		"index.md":        "# Index\n\nRead [Intro](./intro.md#start) and [Guide](./notes/guide.md).\n",
		"intro.md":        "# Intro\n\n## Start\n\nSee [Guide](./notes/guide.md) and [Index](./index.md).\n",
		"notes/guide.md":  "# Guide\n\nBack to [Intro](../intro.md) and [Ref](./ref.md).\n",
		"notes/ref.md":    "# Ref\n\nFrom [Guide](./guide.md).\n",
		"archive/hold.md": "# Archive\n",
	})
	if err := a.openProjectDoc("index.md", true); err != nil {
		t.Fatal(err)
	}

	// 1. Move intro.md into archive/intro.md -> updates incoming links in index.md & notes/guide.md
	// AND outgoing links inside archive/intro.md!
	a.moveProjectItem("intro.md", "archive", false)

	indexBytes, _ := os.ReadFile(filepath.Join(projDir, "index.md"))
	if !strings.Contains(string(indexBytes), "./archive/intro.md#start") {
		t.Fatalf("index.md incoming link not rewritten after move:\n%s", string(indexBytes))
	}

	movedIntroBytes, _ := os.ReadFile(filepath.Join(projDir, "archive", "intro.md"))
	movedIntro := string(movedIntroBytes)
	if !strings.Contains(movedIntro, "../notes/guide.md") || !strings.Contains(movedIntro, "../index.md") {
		t.Fatalf("archive/intro.md outgoing links not rebased after move:\n%s", movedIntro)
	}

	guideBytes, _ := os.ReadFile(filepath.Join(projDir, "notes", "guide.md"))
	if !strings.Contains(string(guideBytes), "../archive/intro.md") {
		t.Fatalf("notes/guide.md incoming link not rewritten after move:\n%s", string(guideBytes))
	}

	// 2. Rename folder notes -> essays -> preserves intra-folder link (./ref.md)
	// and updates incoming links from index.md & archive/intro.md!
	a.renameProjectItem("notes", "essays", true)

	indexAfter, _ := os.ReadFile(filepath.Join(projDir, "index.md"))
	if !strings.Contains(string(indexAfter), "./essays/guide.md") {
		t.Fatalf("index.md link not updated after folder rename:\n%s", string(indexAfter))
	}
	essaysGuide, _ := os.ReadFile(filepath.Join(projDir, "essays", "guide.md"))
	if !strings.Contains(string(essaysGuide), "./ref.md") {
		t.Fatalf("intra-folder link broken after folder rename:\n%s", string(essaysGuide))
	}
	assertZeroProjectPollution(t, projDir)
}
