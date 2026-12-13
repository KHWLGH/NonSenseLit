package app

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newExportFixtureApp(t *testing.T) *App {
	t.Helper()
	md := `# NonSenseLit Editorial Sample

An introduction with **bold**, *italic*, inline code ` + "`go test`" + `, and inline math $E = mc^2$.

## Mathematical Formula

$$
\int_{0}^{\infty} e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}
$$

## Code & Table

` + "```go\npackage main\n\nfunc main() {\n\tprintln(\"NonSenseLit\")\n}\n```" + `

| Feature | Status | Notes |
| --- | --- | --- |
| Pure Go | Ready | CGO_ENABLED=0 |
| Zero Pollution | Ready | No hidden dirs |

## Embedded Local Image

![Sample Diagram](./diagram.png)
`
	a, projDir := newTestAppWithProject(t, map[string]string{
		"sample.md": md,
	})
	if err := os.WriteFile(filepath.Join(projDir, "diagram.png"), makeTestPNG(t, 201, 59, 43), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.openProjectDoc("sample.md", false); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestExportPDF(t *testing.T) {
	a := newExportFixtureApp(t)
	data, err := a.ExportPDF(a.doc)
	if err != nil {
		t.Fatalf("ExportPDF: %v", err)
	}
	if len(data) < 512 {
		t.Fatalf("ExportPDF returned suspiciously small payload: %d bytes", len(data))
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("PDF header missing; starts with %q", data[:min(16, len(data))])
	}
	if !bytes.Contains(data, []byte("%%EOF")) {
		t.Fatalf("PDF trailer %%EOF missing")
	}
	if !bytes.Contains(data, []byte("/Type /Page")) {
		t.Fatalf("PDF missing /Type /Page object")
	}
	if !bytes.Contains(data, []byte("/Outlines")) {
		t.Fatalf("PDF missing /Outlines bookmarks for headings")
	}
}

func TestExportHTML(t *testing.T) {
	a := newExportFixtureApp(t)
	htmlStr, err := a.ExportHTML(a.doc)
	if err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}
	for _, want := range []string{
		"<!DOCTYPE html>",
		`<meta name="generator" content="NonSenseLit`,
		"prefers-color-scheme: dark",
		"NonSenseLit Editorial Sample",
		"<table",
		"<code",
	} {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("ExportHTML output missing %q", want)
		}
	}
}

func TestExportDOCX(t *testing.T) {
	a := newExportFixtureApp(t)
	data, err := a.ExportDOCX(a.doc)
	if err != nil {
		t.Fatalf("ExportDOCX: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("ExportDOCX did not produce valid ZIP: %v", err)
	}

	files := make(map[string]string, len(zr.File))
	hasMediaPNG := false
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "word/media/") && strings.HasSuffix(f.Name, ".png") {
			hasMediaPNG = true
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}

	if _, ok := files["[Content_Types].xml"]; !ok {
		t.Fatalf("DOCX missing [Content_Types].xml")
	}
	docXML, ok := files["word/document.xml"]
	if !ok {
		t.Fatalf("DOCX missing word/document.xml")
	}
	if !strings.Contains(docXML, "NonSenseLit Editorial Sample") {
		t.Fatalf("DOCX word/document.xml missing heading text")
	}
	if !strings.Contains(docXML, "m:oMath") {
		t.Fatalf("DOCX word/document.xml missing native OMML equation markup")
	}
	if !hasMediaPNG {
		t.Fatalf("DOCX missing embedded PNG in word/media/")
	}
	if appXML := files["docProps/app.xml"]; !strings.Contains(appXML, "NonSenseLit") {
		t.Fatalf("DOCX docProps/app.xml missing NonSenseLit application tag: %s", appXML)
	}
}
