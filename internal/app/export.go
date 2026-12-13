package app

import (
	"bytes"
	"fmt"
	"html"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/docx"
	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/fsutil"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/KHWLGH/NonSenseLit/internal/imagecodec"
	"github.com/KHWLGH/NonSenseLit/internal/pdf"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/KHWLGH/NonSenseLit/internal/tex"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pdfMarginPt = float32(48)
	pdfScaleDIP = float32(1.22)
)

// ExportPDF renders document d to a pure-Go vector PDF byte stream with Unicode
// glyphs, clickable links, embedded images, and hierarchical PDF outline bookmarks.
func (a *App) ExportPDF(d *document) ([]byte, error) {
	if d == nil || d.ed == nil {
		return nil, fmt.Errorf("no active document")
	}
	if a.sourceMode && d.sourceDirty {
		a.syncSourceToEditor(d)
	}
	docClone := d.ed.Committed().Clone()
	ed := editor.FromOwnedDocument(docClone)

	lightTheme := buildUITheme(prefs.ThemeBungaku, a.styleCfg.active)
	lightPage := buildPageStyle(prefs.ThemeBungaku, a.styleCfg.active)

	paperW := float32(pdf.A4Width) * pdfScaleDIP
	paperH := float32(pdf.A4Height) * pdfScaleDIP
	margin := pdfMarginPt * pdfScaleDIP
	contentW := paperW - 2*margin
	contentH := paperH - 2*margin

	opts := a.editorOptionsFor(d, lightTheme)
	opts.Theme = lightTheme
	opts.Page = lightPage
	opts.Width = contentW
	opts.Column = contentW
	opts.FullWidth = true
	opts.Zoom = 1.0
	opts.Outline = false
	opts.SetOutline = nil
	opts.Minimap = false
	opts.Typewriter = false
	opts.Dim = false
	opts.DisableFind = true
	opts.HideReadOnlyNotice = true
	// Synchronous local/cached image loader so every raster/SVG image paints immediately.
	opts.LoadImage = func(src string) editor.ImageResource {
		return a.loadImageSyncForExport(d, src)
	}
	opts.ProbeImage = opts.LoadImage

	tops := ed.Paginate(opts, contentH)
	if len(tops) == 0 {
		tops = []float32{0}
	}

	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, a.docDisplayTitle(d))
	editor.RegisterMathPDFFonts(w)
	w.ReservePages(len(tops))

	total := len(tops)
	for i, top := range tops {
		bottom := top + contentH
		if i+1 < total && tops[i+1] > top {
			bottom = tops[i+1]
		}
		vp := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
		ed.ExportVectorPage(vp, opts, top, bottom, i, total, tops, paperW, paperH, margin)
		if err := w.FinishVectorPage(vp); err != nil {
			return nil, err
		}
	}

	if outlines := ed.ExportOutlines(tops, paperH, margin, pdf.A4Height); len(outlines) > 0 {
		w.SetOutlines(outlines)
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportHTML produces a standalone, self-contained HTML5 page with NonSenseLit's
// Bungaku (light) and Midnight (dark) editorial styles and inline SVG Mermaid/code.
func (a *App) ExportHTML(d *document) (string, error) {
	if d == nil || d.ed == nil {
		return "", fmt.Errorf("no active document")
	}
	if a.sourceMode && d.sourceDirty {
		a.syncSourceToEditor(d)
	}
	doc := d.ed.Committed()
	lightTheme := buildUITheme(prefs.ThemeBungaku, a.styleCfg.active)
	lightPage := buildPageStyle(prefs.ThemeBungaku, a.styleCfg.active)
	darkTheme := buildUITheme(prefs.ThemeMidnight, a.styleCfg.active)
	darkPage := buildPageStyle(prefs.ThemeMidnight, a.styleCfg.active)

	body := editor.ExportHTMLPage(doc, editor.HTMLTheme{
		Light: editor.HTMLStyle{Theme: lightTheme, Page: lightPage},
		Dark:  editor.HTMLStyle{Theme: darkTheme, Page: darkPage},
	})

	title := html.EscapeString(a.docDisplayTitle(d))
	lightPal := themePalette(prefs.ThemeBungaku)
	darkPal := themePalette(prefs.ThemeMidnight)

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<meta name=\"generator\" content=\"NonSenseLit " + Version + "\">\n")
	b.WriteString("<title>" + title + "</title>\n<style>\n")
	b.WriteString(fmt.Sprintf(`:root {
  --bg: %s; --ink: %s; --muted: %s; --accent: %s; --border: %s;
  --code-bg: %s; --surface: %s;
}
@media (prefers-color-scheme: dark) {
  :root {
    --bg: %s; --ink: %s; --muted: %s; --accent: %s; --border: %s;
    --code-bg: %s; --surface: %s;
  }
}
* { box-sizing: border-box; }
body {
  margin: 0; padding: 48px 24px 80px;
  background: var(--bg); color: var(--ink);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
  font-size: 16px; line-height: 1.75;
}
main { max-width: 780px; margin: 0 auto; }
a { color: var(--accent); text-decoration: none; border-bottom: 1px solid currentColor; }
blockquote { margin: 1.2em 0; padding: 0.2em 1em; border-left: 3px solid var(--accent); color: var(--muted); }
pre { background: var(--code-bg); border: 1px solid var(--border); border-radius: 6px; padding: 14px 16px; overflow-x: auto; }
code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 0.9em; }
p code, li code { background: var(--surface); padding: 2px 5px; border-radius: 4px; }
table { border-collapse: collapse; width: 100%%; margin: 1.2em 0; }
th, td { border: 1px solid var(--border); padding: 8px 12px; text-align: left; }
th { background: var(--surface); font-weight: 600; }
img { max-width: 100%%; height: auto; border-radius: 4px; }
hr { border: 0; border-top: 1px solid var(--border); margin: 2em 0; }
`,
		cssHex(lightPal.paper), cssHex(lightPal.text), cssHex(lightPal.textMuted), cssHex(lightPal.accent), cssHex(lightPal.border), cssHex(lightPage.CodeFill), cssHex(lightPal.surface),
		cssHex(darkPal.paper), cssHex(darkPal.text), cssHex(darkPal.textMuted), cssHex(darkPal.accent), cssHex(darkPal.border), cssHex(darkPage.CodeFill), cssHex(darkPal.surface),
	))
	b.WriteString(editor.CodeTokenCSS(lightPage.Tokens))
	b.WriteString("\n")
	b.WriteString(editor.BlockBackgroundCSS(lightPage.CellFills))
	b.WriteString("\n@media (prefers-color-scheme: dark) {\n")
	b.WriteString(editor.CodeTokenCSS(darkPage.Tokens))
	b.WriteString("\n")
	b.WriteString(editor.BlockBackgroundCSS(darkPage.CellFills))
	b.WriteString("\n}\n</style>\n</head>\n<body>\n<main>\n")
	b.WriteString(body)
	b.WriteString("\n</main>\n</body>\n</html>\n")
	return b.String(), nil
}

// ExportDOCX generates a pure-Go Word (.docx) package with native OMML math,
// syntax-highlighted code blocks, rendered Mermaid diagrams, and embedded images.
func (a *App) ExportDOCX(d *document) ([]byte, error) {
	if d == nil || d.ed == nil {
		return nil, fmt.Errorf("no active document")
	}
	if a.sourceMode && d.sourceDirty {
		a.syncSourceToEditor(d)
	}
	doc := d.ed.Committed()
	lightTheme := buildUITheme(prefs.ThemeBungaku, a.styleCfg.active)
	lightPage := buildPageStyle(prefs.ThemeBungaku, a.styleCfg.active)

	eastAsia := "zh-CN"
	if i18n.Traditional() {
		eastAsia = "zh-TW"
	}

	opts := docx.Options{
		Title:           a.docDisplayTitle(d),
		Author:          "NonSenseLit",
		Now:             time.Now(),
		Palette:         buildDOCXPalette(lightTheme, lightPage),
		ShowPageNumbers: true,
		EastAsiaLang:    eastAsia,
		MathOMML:        tex.ToOMML,
		RenderMathPNG: func(src string, display bool) (*docx.RenderedMedia, error) {
			data, w, h, err := editor.RenderMathPNG(src, display, 15, 560, lightTheme, lightPage, 2)
			if err != nil {
				return nil, err
			}
			return &docx.RenderedMedia{Data: data, Ext: "png", WidthDIP: w, HeightDIP: h}, nil
		},
		RenderMermaidPNG: func(src string) (*docx.RenderedMedia, error) {
			data, w, h, err := editor.RenderMermaidPNG(src, 560, lightTheme, lightPage, 2)
			if err != nil {
				return nil, err
			}
			return &docx.RenderedMedia{Data: data, Ext: "png", WidthDIP: w, HeightDIP: h}, nil
		},
		LoadImage: func(src string) (*docx.RenderedMedia, error) {
			return a.loadDOCXImage(d, src)
		},
		LoadCoverPNG: func(cover string, coverY float64) (*docx.RenderedMedia, error) {
			var raw image.Image
			if cover != "" && !strings.HasPrefix(cover, "gradient:") {
				raw = a.loadRawImage(d, cover)
			}
			data, w, h, err := editor.RenderCoverPNG(cover, coverY, raw, 600, 180, lightPage, 2)
			if err != nil {
				return nil, err
			}
			return &docx.RenderedMedia{Data: data, Ext: "png", WidthDIP: w, HeightDIP: h}, nil
		},
		LexCode: func(code, lang string) [][]docx.CodeToken {
			lines := editor.LexCodeForDOCX(code, lang, lightPage)
			out := make([][]docx.CodeToken, len(lines))
			for i, ln := range lines {
				row := make([]docx.CodeToken, len(ln))
				for j, tok := range ln {
					row[j] = docx.CodeToken{
						Text:   tok.Text,
						Color:  tok.Color,
						HasCol: tok.HasCol,
						Bold:   tok.Bold,
						Italic: tok.Italic,
					}
				}
				out[i] = row
			}
			return out
		},
	}

	return docx.Export(doc, opts)
}

func (a *App) loadImageSyncForExport(d *document, src string) editor.ImageResource {
	if isRemoteImageURL(src) {
		p := a.remoteCachePath(src)
		if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
			return decodeImageBytes(raw, strings.ToLower(filepath.Ext(src)), false)
		}
		return editor.ImageResource{Problem: editor.ImageRemote}
	}
	full, ok := a.resolveImageDiskPath(d, src)
	if !ok {
		return editor.ImageResource{Problem: editor.ImageInvalid}
	}
	return decodeLocalImageFile(full)
}

func (a *App) loadDOCXImage(d *document, src string) (*docx.RenderedMedia, error) {
	var raw []byte
	var ext string
	if isRemoteImageURL(src) {
		b, err := os.ReadFile(a.remoteCachePath(src))
		if err != nil {
			return nil, err
		}
		raw = b
		ext = strings.ToLower(filepath.Ext(src))
	} else {
		full, ok := a.resolveImageDiskPath(d, src)
		if !ok {
			return nil, fmt.Errorf("invalid image path: %s", src)
		}
		b, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		raw = b
		ext = strings.ToLower(filepath.Ext(full))
	}

	img, format, err := imagecodec.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	w, h := float32(bounds.Dx()), float32(bounds.Dy())
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("empty image bounds")
	}

	// Preserve PNG/JPEG/GIF losslessly; transcode WebP/BMP to PNG for Word compatibility.
	switch format {
	case "png", "jpeg", "gif":
		return &docx.RenderedMedia{Data: raw, Ext: format, WidthDIP: w, HeightDIP: h}, nil
	default:
		_ = ext
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		return &docx.RenderedMedia{Data: buf.Bytes(), Ext: "png", WidthDIP: w, HeightDIP: h}, nil
	}
}

func colorRGB(c s.Color) [3]uint8 {
	return [3]uint8{c.R, c.G, c.B}
}

func cssHex(c s.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func buildDOCXPalette(th *ui.Theme, pg editor.Page) docx.Palette {
	p := docx.DefaultLightPalette()
	p.Dark = th.Dark
	p.Text = colorRGB(th.Text)
	p.TextMuted = colorRGB(th.TextMuted)
	p.Accent = colorRGB(th.Accent)
	p.Border = colorRGB(th.Border)
	p.CodeFill = colorRGB(pg.CodeFill)
	p.CodeHeader = colorRGB(pg.CodeCard.HeaderFill)
	p.CodeBorder = colorRGB(pg.CodeBorder)
	p.TableHeader = colorRGB(pg.TableHeader)
	p.QuoteBar = colorRGB(pg.QuoteBar)
	for k, c := range pg.TextColors {
		p.TextColors[k] = colorRGB(c)
	}
	for k, c := range pg.Highlights {
		p.Highlights[k] = colorRGB(c)
	}
	for k, c := range pg.CellFills {
		p.CellFills[k] = colorRGB(c)
	}
	for k, c := range pg.Callouts {
		p.CalloutFills[k] = colorRGB(c.Fill)
		p.CalloutBars[k] = colorRGB(c.Icon)
	}
	return p
}

// Native export dialogs.

func (a *App) defaultExportFilename(ext string) string {
	name := a.docDisplayTitle(a.doc)
	if name == "" {
		name = "NonSenseLit"
	}
	base := name + ext
	if a.projectRoot != "" {
		return filepath.Join(a.projectRoot, base)
	}
	if a.doc != nil && a.doc.standalonePath != "" {
		return filepath.Join(filepath.Dir(a.doc.standalonePath), base)
	}
	return base
}

func (a *App) exportPDFDialog() {
	if a.doc == nil || a.disableNativeDialog {
		return
	}
	d := a.doc
	defaultPath := a.defaultExportFilename(".pdf")
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             i18n.T("导出 PDF"),
			DefaultPath:       defaultPath,
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: "PDF", Extensions: []string{"pdf"}}},
		})
		if err != nil || dst == "" {
			return
		}
		if !strings.HasSuffix(strings.ToLower(dst), ".pdf") {
			dst += ".pdf"
		}
		data, err := a.ExportPDF(d)
		if err != nil {
			a.runOnMain(func() { a.notifyError("导出 PDF 失败：%v", err) })
			return
		}
		if err := fsutil.WriteFileAtomic(dst, data, 0o644); err != nil {
			a.runOnMain(func() { a.notifyError("写入 PDF 失败：%v", err) })
			return
		}
		a.runOnMain(func() { a.notify("已导出 PDF：%s", filepath.Base(dst)) })
	}()
}

func (a *App) exportHTMLDialog() {
	if a.doc == nil || a.disableNativeDialog {
		return
	}
	d := a.doc
	defaultPath := a.defaultExportFilename(".html")
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             i18n.T("导出 HTML"),
			DefaultPath:       defaultPath,
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: "HTML", Extensions: []string{"html", "htm"}}},
		})
		if err != nil || dst == "" {
			return
		}
		if !strings.HasSuffix(strings.ToLower(dst), ".html") && !strings.HasSuffix(strings.ToLower(dst), ".htm") {
			dst += ".html"
		}
		htmlStr, err := a.ExportHTML(d)
		if err != nil {
			a.runOnMain(func() { a.notifyError("导出 HTML 失败：%v", err) })
			return
		}
		if err := fsutil.WriteFileAtomic(dst, []byte(htmlStr), 0o644); err != nil {
			a.runOnMain(func() { a.notifyError("写入 HTML 失败：%v", err) })
			return
		}
		a.runOnMain(func() { a.notify("已导出 HTML：%s", filepath.Base(dst)) })
	}()
}

func (a *App) exportDOCXDialog() {
	if a.doc == nil || a.disableNativeDialog {
		return
	}
	d := a.doc
	defaultPath := a.defaultExportFilename(".docx")
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             i18n.T("导出 Word (.docx)"),
			DefaultPath:       defaultPath,
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: "Word Document", Extensions: []string{"docx"}}},
		})
		if err != nil || dst == "" {
			return
		}
		if !strings.HasSuffix(strings.ToLower(dst), ".docx") {
			dst += ".docx"
		}
		data, err := a.ExportDOCX(d)
		if err != nil {
			a.runOnMain(func() { a.notifyError("导出 Word 失败：%v", err) })
			return
		}
		if err := fsutil.WriteFileAtomic(dst, data, 0o644); err != nil {
			a.runOnMain(func() { a.notifyError("写入 Word 失败：%v", err) })
			return
		}
		a.runOnMain(func() { a.notify("已导出 Word：%s", filepath.Base(dst)) })
	}()
}
