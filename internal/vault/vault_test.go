package vault

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestResolve(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"", ".", "../x.md", "a/../../x.md", "/etc/passwd", "a/.."} {
		if _, err := Resolve(root, bad); err != ErrOutside {
			t.Errorf("Resolve(%q) = %v, want ErrOutside", bad, err)
		}
	}
	got, err := Resolve(root, "a/./b.md")
	if err != nil || got != filepath.Join(root, "a", "b.md") {
		t.Errorf("Resolve(a/./b.md) = %q, %v", got, err)
	}
	blocker := filepath.Join(root, "blocker")
	if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(filepath.Join(blocker, "project"), "Welcome.md"); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("Read through file ancestor = %v, want non-ErrNotExist error", err)
	}
}

func TestListSkipsHiddenAssetsAndNonMarkdown(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"b.md",
		"A.markdown",
		"notes/z.MD",
		"notes/deep/y.mdx",
		"legacy.arcmd",
		"board.excalidraw",
		"board.excalidraw.svg",
		"paper.pdf",
		"page.html",
		"page.htm",
		"book.epub",
		"pack.mdz",
		".git/c.md",
		".hidden.md",
		"img.png",
		"node_modules/x.md",
		"assets/embedded.md",
		"notes/z.assets/inside.md",
	}
	for _, p := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	docs, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, d := range docs {
		paths = append(paths, d.Path)
	}
	want := []string{"A.markdown", "b.md", "notes/z.MD", "notes/deep/y.mdx"}
	if !slices.Equal(paths, want) {
		t.Errorf("List = %q, want %q", paths, want)
	}

	for _, md := range []string{"a.md", "dir/B.MARKDOWN", "post.mdx", "schema.db.md"} {
		if !IsMarkdown(md) || !IsDocument(md) {
			t.Errorf("expected %q to be recognized as Markdown", md)
		}
	}
	for _, nonMD := range []string{
		".md", ".markdown", ".mdx",
		"note.arcmd", "board.excalidraw", "board.excalidraw.svg",
		"paper.pdf", "page.html", "page.htm", "book.epub", "pack.mdz", "pic.png",
	} {
		if IsMarkdown(nonMD) || IsDocument(nonMD) {
			t.Errorf("expected %q NOT to be recognized as Markdown", nonMD)
		}
	}
}

func TestCreateWriteRead(t *testing.T) {
	root := t.TempDir()
	a, err := Create(root, "", "Idea: one/two")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Create(root, "", "Idea: one/two")
	if err != nil {
		t.Fatal(err)
	}
	if a != "Idea- one-two.md" || b != "Idea- one-two 2.md" {
		t.Errorf("Create = %q, %q", a, b)
	}
	if err := Write(root, "sub/n.md", "hello"); err != nil {
		t.Fatal(err)
	}
	if got, err := Read(root, "sub/n.md"); err != nil || got != "hello" {
		t.Errorf("Read = %q, %v", got, err)
	}
	if Title("sub/n.md") != "n" {
		t.Errorf("Title = %q", Title("sub/n.md"))
	}
}

func TestTreeAndMoves(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{
		"b.md",
		"Zed/a.md",
		"alpha/x.md",
		"alpha/deep/y.md",
		"assets/logo.png",
		"b.assets/pic.png",
		".git/c.md",
		"node_modules/pkg/readme.md",
		"img.png",
		"paper.pdf",
		"legacy.arcmd",
	} {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	nodes, err := Tree(root)
	if err != nil {
		t.Fatal(err)
	}
	var top []string
	for _, n := range nodes {
		top = append(top, n.Name)
	}
	if !slices.Equal(top, []string{"alpha", "empty", "Zed", "b.md"}) {
		t.Errorf("top = %q", top)
	}
	if Find(nodes, "assets") != nil || Find(nodes, "b.assets") != nil {
		t.Errorf("Tree exposed assets directory: %+v", nodes)
	}
	if n := Find(nodes, "alpha/deep/y.md"); n == nil || n.Title() != "y" {
		t.Errorf("Find = %+v", n)
	}

	dir, err := Mkdir(root, "alpha", "")
	if err != nil || dir != "alpha/New Folder" {
		t.Fatalf("Mkdir = %q, %v", dir, err)
	}
	moved, err := Move(root, "b.md", "alpha")
	if err != nil || moved != "alpha/b.md" {
		t.Fatalf("Move = %q, %v", moved, err)
	}
	if _, err := Move(root, "alpha", "alpha/deep"); err == nil {
		t.Error("moved a folder into itself")
	}
	renamed, err := Rename(root, "alpha/b.md", "Better")
	if err != nil || renamed != "alpha/Better.md" {
		t.Fatalf("Rename = %q, %v", renamed, err)
	}
	if _, err := Rename(root, "alpha/Better.md", "x"); err != ErrExists {
		t.Errorf("Rename onto x.md = %v, want ErrExists", err)
	}
	if renamed, err := Rename(root, "Zed", "Zeta"); err != nil || renamed != "Zeta" {
		t.Errorf("Rename folder = %q, %v", renamed, err)
	}
}

func TestCreateFileMarkdownOnlyAndExclusiveCreation(t *testing.T) {
	root := t.TempDir()
	first, err := CreateFile(root, "", "Note", ".md", "# One\n")
	if err != nil || first != "Note.md" {
		t.Fatalf("CreateFile first = %q, %v", first, err)
	}
	second, err := CreateFile(root, "", "Note", ".md", "# Two\n")
	if err != nil || second != "Note 2.md" {
		t.Fatalf("CreateFile collision = %q, %v", second, err)
	}
	mdx, err := CreateFile(root, "Posts", "Guide", ".mdx", "# Guide\n")
	if err != nil || mdx != "Posts/Guide.mdx" {
		t.Fatalf("CreateFile mdx = %q, %v", mdx, err)
	}
	for _, badExt := range []string{".arcmd", ".excalidraw", ".excalidraw.svg", ".pdf", ".html", ".epub", ".mdz", ".txt"} {
		if _, err := CreateFile(root, "", "Bad", badExt, "x"); err == nil {
			t.Errorf("CreateFile accepted unsupported extension %q", badExt)
		}
	}
	docs, err := List(root)
	if err != nil || len(docs) != 3 {
		t.Fatalf("List = %+v, %v", docs, err)
	}
	renamed, err := Rename(root, first, "Changed")
	if err != nil || renamed != "Changed.md" {
		t.Fatalf("Rename = %q, %v", renamed, err)
	}
	renamedExt, err := Rename(root, renamed, "Changed.markdown")
	if err != nil || renamedExt != "Changed.markdown" {
		t.Fatalf("Rename markdown ext = %q, %v", renamedExt, err)
	}
}

func TestExclusiveDocAssetsAndAssetsTree(t *testing.T) {
	root := t.TempDir()
	if err := Write(root, "Design/Flow.md", "# Flow\n"); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "assets/logo.png", "png"); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "Design/Flow.assets/diagram.png", "png"); err != nil {
		t.Fatal(err)
	}
	tree, err := Tree(root)
	if err != nil {
		t.Fatal(err)
	}
	if Find(tree, "assets") != nil || Find(tree, "Design/Flow.assets") != nil {
		t.Fatalf("expected Tree to skip assets and *.assets folders, got %+v", tree)
	}
	if aRel, _, ok := ExclusiveDocAssets(root, "Design/Flow.md"); !ok || aRel != "Design/Flow.assets" {
		t.Fatalf("ExclusiveDocAssets = %q, %v; want Design/Flow.assets, true", aRel, ok)
	}
	if err := Write(root, "Design/Flow.markdown", "# Sibling\n"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := ExclusiveDocAssets(root, "Design/Flow.md"); ok {
		t.Fatal("ExclusiveDocAssets should be false when another sibling document shares the same stem")
	}
	if _, _, ok := ExclusiveDocAssets(root, "Design/Flow.md", "Flow.markdown"); !ok {
		t.Fatal("ExclusiveDocAssets should succeed when sibling is ignored")
	}
}

func TestWritePreservesHardLinks(t *testing.T) {
	root, peerDir := t.TempDir(), t.TempDir()
	if err := Write(root, "Note.md", "# Original\n\nLong initial paragraph.\n"); err != nil {
		t.Fatal(err)
	}
	primary := filepath.Join(root, "Note.md")
	peer := filepath.Join(peerDir, "Mirror.md")
	if err := os.Link(primary, peer); err != nil {
		t.Skipf("hard links are unavailable: %v", err)
	}
	if err := Write(root, "Note.md", "# Short\n"); err != nil {
		t.Fatal(err)
	}
	fi1, err := os.Stat(primary)
	if err != nil {
		t.Fatal(err)
	}
	fi2, err := os.Stat(peer)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(fi1, fi2) {
		t.Fatal("vault.Write broke external hard link")
	}
	got, err := os.ReadFile(peer)
	if err != nil || string(got) != "# Short\n" {
		t.Fatalf("peer content = %q (%v), want %q", string(got), err, "# Short\n")
	}
}

func TestSanitizeName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"CON", "_CON"},
		{"con", "_con"},
		{"PRN", "_PRN"},
		{"aux.txt", "_aux.txt"},
		{"NUL.tar.gz", "_NUL.tar.gz"},
		{"lpt1.md", "_lpt1.md"},
		{"COM0", "_COM0"},
		{"com9.md", "_com9.md"},
		{"COM\u00b9", "_COM\u00b9"},
		{"com\u00b2.md", "_com\u00b2.md"},
		{"lpt\u00b3.txt", "_lpt\u00b3.txt"},
		{"CON.", "_CON"},
		{"CON .md", "_CON .md"},
		{"Note .", "Note"},
		{"Note . .   ", "Note"},
		{"  ...  ", ""},
		{" . . ", ""},
		{"hello\x00\n\tworld", "helloworld"},
		{"Idea: one/two", "Idea- one-two"},
		{"Connect.md", "Connect.md"},
	}
	for _, tc := range cases {
		if got := SanitizeName(tc.in); got != tc.want {
			t.Errorf("SanitizeName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestListStatAndTreeModified(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := Write(outside, "Secret.md", "outside"); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "Alpha.md", "hello world"); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "Folder/Nested.markdown", "# Nested\n"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "Empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	hasLinks := true
	if err := os.Symlink(filepath.Join(root, "Alpha.md"), filepath.Join(root, "Alias.md")); err != nil {
		hasLinks = false
	} else {
		_ = os.Symlink(outside, filepath.Join(root, "EscapeDir"))
		_ = os.Symlink(filepath.Join(outside, "Secret.md"), filepath.Join(root, "Escape.md"))
	}

	stats, err := ListStat(root)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]DocStat{}
	for _, s := range stats {
		byPath[s.Path] = s
		full := filepath.Join(root, filepath.FromSlash(s.Path))
		fi, err := os.Stat(full)
		if err != nil {
			t.Fatalf("Stat(%s): %v", s.Path, err)
		}
		if s.Size != fi.Size() || !s.Modified.Equal(fi.ModTime()) {
			t.Fatalf("ListStat(%s) = (size=%d, mod=%v), want (size=%d, mod=%v)", s.Path, s.Size, s.Modified, fi.Size(), fi.ModTime())
		}
	}
	if _, ok := byPath["Alpha.md"]; !ok {
		t.Fatal("ListStat missed Alpha.md")
	}
	if _, ok := byPath["Folder/Nested.markdown"]; !ok {
		t.Fatal("ListStat missed Folder/Nested.markdown")
	}
	if _, ok := byPath["Escape.md"]; ok {
		t.Fatal("ListStat exposed outside symlink")
	}
	if hasLinks {
		if _, ok := byPath["Alias.md"]; !ok {
			t.Fatal("ListStat missed internal symlink Alias.md")
		}
	}

	nodes, err := Tree(root)
	if err != nil {
		t.Fatal(err)
	}
	alphaNode := Find(nodes, "Alpha.md")
	nestedNode := Find(nodes, "Folder/Nested.markdown")
	folderNode := Find(nodes, "Folder")
	emptyNode := Find(nodes, "Empty")
	if alphaNode == nil || nestedNode == nil || folderNode == nil || emptyNode == nil {
		t.Fatalf("Tree missing expected nodes: %+v", nodes)
	}
	if alphaNode.Modified.IsZero() || nestedNode.Modified.IsZero() || folderNode.Modified.IsZero() || emptyNode.Modified.IsZero() {
		t.Fatalf("Tree left zero Modified times: alpha=%v nested=%v folder=%v empty=%v",
			alphaNode.Modified, nestedNode.Modified, folderNode.Modified, emptyNode.Modified)
	}
	if folderNode.Modified.Before(nestedNode.Modified) {
		t.Fatalf("folder Modified %v older than child %v", folderNode.Modified, nestedNode.Modified)
	}
}

func TestDocSubdirAssetsHelpersAndCustomAssetsName(t *testing.T) {
	if !IsAssetsDirNameWith("assets", "") || !IsAssetsDirNameWith("Plan.assets", "") {
		t.Fatal("IsAssetsDirNameWith should keep default assets and *.assets recognition")
	}
	if !IsAssetsDirNameWith("images", "images") || IsAssetsDirNameWith("other", "images") {
		t.Fatal("IsAssetsDirNameWith custom name mismatch")
	}
	if got := DocAssetSubdirName("notes/Plan.md"); got != "Plan" {
		t.Fatalf("DocAssetSubdirName = %q, want Plan", got)
	}
	if got := DocAssetSubdirName(".hidden.md"); got != "" {
		t.Fatalf("DocAssetSubdirName hidden = %q, want empty", got)
	}
	if got := DocSubdirAssetsDirName("notes/Plan.md", ""); got != "assets/Plan" {
		t.Fatalf("DocSubdirAssetsDirName default = %q, want assets/Plan", got)
	}
	if got := DocSubdirAssetsDirName("notes/Plan.md", "images"); got != "images/Plan" {
		t.Fatalf("DocSubdirAssetsDirName custom = %q, want images/Plan", got)
	}
	if got := DocSubdirAssetsRel("Plan.md", ""); got != "assets/Plan" {
		t.Fatalf("DocSubdirAssetsRel root = %q, want assets/Plan", got)
	}
	if got := DocSubdirAssetsRel("notes/Plan.md", "images"); got != "notes/images/Plan" {
		t.Fatalf("DocSubdirAssetsRel nested = %q, want notes/images/Plan", got)
	}

	root := t.TempDir()
	if err := Write(root, "notes/Plan.md", "# Plan\n"); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, "notes/images/Plan/a.png", "png"); err != nil {
		t.Fatal(err)
	}
	rel, full, ok := ExclusiveDocSubdirAssets(root, "notes/Plan.md", "images")
	if !ok || rel != "notes/images/Plan" || full != filepath.Join(root, "notes", "images", "Plan") {
		t.Fatalf("ExclusiveDocSubdirAssets = %q, %q, %v", rel, full, ok)
	}
	// Sibling with the same stem (case-insensitively) denies exclusivity.
	if err := Write(root, "notes/plan.mdx", "# Sibling\n"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := ExclusiveDocSubdirAssets(root, "notes/Plan.md", "images"); ok {
		t.Fatal("ExclusiveDocSubdirAssets should be false when sibling shares stem")
	}
	// ignoreBase lets a rename/check exclude a known file.
	if _, _, ok := ExclusiveDocSubdirAssets(root, "notes/Plan.md", "images", "plan.mdx"); !ok {
		t.Fatal("ExclusiveDocSubdirAssets should succeed when sibling is ignored")
	}
}
