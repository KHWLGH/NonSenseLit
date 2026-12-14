<div align="center">
  <img src="resources/icon.png" width="84" alt="NonSenseLit icon" />

  <h1>NonSenseLit</h1>

  <p>
    A pure-Go, native, Typora-style Markdown editor with zero WebView, Electron, JavaScript, or cgo
  </p>

  <p>
    <a href="docs/DEVELOPMENT.md"><img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&labelColor=1E293B&logo=go&logoColor=white" alt="Go 1.27+" /></a>
    <a href="https://github.com/egoist/mygo"><img src="https://img.shields.io/badge/MyGo-Native%20UI-0EA5E9?style=flat-square&labelColor=1E293B" alt="MyGo Native UI" /></a>
    <a href="docs/ARCHITECTURE.md"><img src="https://img.shields.io/badge/Pure%20Go-CGO__ENABLED%3D0-0284C7?style=flat-square&labelColor=1E293B" alt="Pure Go (CGO_ENABLED=0)" /></a>
    <a href="#core-features"><img src="https://img.shields.io/badge/Markdown-Custom%20WYSIWYG-0F766E?style=flat-square&labelColor=1E293B&logo=markdown&logoColor=white" alt="Custom WYSIWYG Markdown Engine" /></a>
    <br />
    <a href="https://github.com/ebitengine/purego"><img src="https://img.shields.io/badge/PureGo-Zero--cgo%20FFI-475569?style=flat-square&labelColor=1E293B" alt="PureGo Zero-cgo FFI" /></a>
    <a href="https://github.com/go-text/typesetting"><img src="https://img.shields.io/badge/go--text-typesetting-475569?style=flat-square&labelColor=1E293B" alt="go-text/typesetting" /></a>
    <a href="third_party/README.md"><img src="https://img.shields.io/badge/LaTeX-KaTeX%20OFL-475569?style=flat-square&labelColor=1E293B&logo=latex&logoColor=white" alt="LaTeX Math with KaTeX OFL Fonts" /></a>
    <a href="#core-features"><img src="https://img.shields.io/badge/Mermaid-5%20Diagrams-475569?style=flat-square&labelColor=1E293B&logo=mermaid&logoColor=white" alt="Native Mermaid Diagrams" /></a>
  </p>

  <p>
    <a href="https://github.com/KHWLGH/NonSenseLit/releases"><img src="https://img.shields.io/github/downloads/KHWLGH/NonSenseLit/total?style=flat-square&label=Downloads&labelColor=1E293B&color=059669&logo=github&logoColor=white" alt="GitHub Downloads" /></a>
    <a href="https://github.com/KHWLGH/NonSenseLit/stargazers"><img src="https://img.shields.io/github/stars/KHWLGH/NonSenseLit?style=flat-square&label=Stars&labelColor=1E293B&color=D97706&logo=github&logoColor=white" alt="GitHub Stars" /></a>
    <a href="https://github.com/KHWLGH/NonSenseLit/issues"><img src="https://img.shields.io/github/issues/KHWLGH/NonSenseLit?style=flat-square&label=Issues&labelColor=1E293B&color=C93B2B&logo=github&logoColor=white" alt="GitHub Issues" /></a>
    <a href="https://github.com/KHWLGH/NonSenseLit/forks"><img src="https://img.shields.io/github/forks/KHWLGH/NonSenseLit?style=flat-square&label=Forks&labelColor=1E293B&color=64748B&logo=github&logoColor=white" alt="GitHub Forks" /></a>
    <br />
    <a href="#quick-start"><img src="https://img.shields.io/badge/Platform-macOS%20%C2%B7%20Windows%20%C2%B7%20Linux-0F172A?style=flat-square&labelColor=1E293B" alt="Platforms: macOS, Windows, Linux" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/KHWLGH/NonSenseLit?style=flat-square&label=License&labelColor=1E293B&color=334155" alt="MIT License" /></a>
    <a href="CHANGELOG.md"><img src="https://img.shields.io/badge/Version-v0.1.0--dev-C93B2B?style=flat-square&labelColor=1E293B" alt="Version v0.1.0-dev" /></a>
  </p>

  <p>
    <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a> &nbsp;|&nbsp;
    <a href="#interface-previews">Previews</a> ·
    <a href="#core-features">Features</a> ·
    <a href="#tech-stack--architecture">Architecture</a> ·
    <a href="#quick-start">Quick Start</a> ·
    <a href="#documentation">Documentation</a> ·
    <a href="CHANGELOG.md">Changelog</a>
  </p>
</div>

---

## Overview

**NonSenseLit** is a cross-platform native Markdown editor written in pure **Go (`CGO_ENABLED=0`)** on top of [`egoist/mygo`](https://github.com/egoist/mygo) Native UI — with zero HTML, JavaScript, WebView, or Electron runtime.

NonSenseLit pairs a restrained monochrome paper-and-ink editorial aesthetic with vermilion accents. You write directly on standard `.md` files in a headerless pure-paper canvas: no Notion-style cover/icon chrome, no hidden metadata folders, and coordinated Typora-style multi-window editing with instant source/split preview and three-way external-edit merge protection.

> [!NOTE]
> - **Zero Project Pollution**: NonSenseLit never creates hidden metadata directories (such as `.nonsenselit` or `.arcmd`) inside your folders. All preferences (`prefs.json`), custom palettes (`style.json`), search caches, and remote image caches live strictly under `UserConfigDir/NonSenseLit` (overridable via `NONSENSELIT_HOME`).
> - **Trilingual Interface**: Ships with built-in **Simplified Chinese (`简体中文`)**, **Traditional Chinese (`繁體中文`)**, and **English**, auto-matching the system locale with live switching in **Settings → General**.

## Interface Previews

> Rendered headlessly via MyGo's deterministic `ui.NewTester` (`internal/app/snapshot_test.go`).

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/nonsenselit-bungaku-light.png" alt="NonSenseLit Bungaku Light Theme" /><br />
      <sub><strong>Bungaku (Light)</strong> · Headerless paper canvas, Outline spine, KaTeX math, hand-drawn marks &amp; tables</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/nonsenselit-midnight-dark.png" alt="NonSenseLit Midnight Dark Theme" /><br />
      <sub><strong>Midnight (Dark)</strong> · Sumi-charcoal surfaces, warm parchment ink &amp; vermilion focus markers</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/nonsenselit-split-preview.png" alt="NonSenseLit Split Source and Live Preview" /><br />
      <sub><strong>Split Live Preview (<code>Ctrl+Alt+/</code>)</strong> · Syntax-highlighted Markdown source synced live with rendered paper</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/nonsenselit-settings-appearance.png" alt="NonSenseLit Appearance Settings" /><br />
      <sub><strong>Appearance &amp; Zine Themes</strong> · Four curated paper themes (Bungaku / Midnight / Sepia / Mono) + <code>style.json</code></sub>
    </td>
  </tr>
</table>

> Additional previews (including **Settings → About** and complete interaction guides) are in the [User Guide](docs/GUIDE.md#workspace-chrome-and-view-modes).

## Core Features

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>📄 Pure-Paper WYSIWYG, Source &amp; Split Live Preview</strong><br />
      <sub><code>WYSIWYG · SOURCE · SPLIT</code></sub><br /><br />
      Custom structured document engine (<code>internal/document</code> + <code>internal/editor</code>) with untouched-block fidelity (<code>ImportSource</code>), passive lossless YAML frontmatter preservation, <code>Ctrl+/</code> syntax-highlighted source mode, and <code>Ctrl+Alt+/</code> side-by-side split preview with a draggable divider and pane swap.
    </td>
    <td width="50%" valign="top">
      <strong>📚 Outline-Only Spine &amp; Coordinated Multi-Window</strong><br />
      <sub><code>OUTLINE · MULTI-WINDOW</code></sub><br /><br />
      Collapsible left book-spine sidebar dedicated strictly to the live heading <strong>Outline</strong> (zero-jitter transition, active tracking, click-to-jump, section drag reorder). Each document opens in its own coordinated native window with Typora-style in-memory untitled drafts, clickable title-bar switcher, <code>Ctrl+P</code> quick switcher (fuzzy + Pinyin), and <code>Ctrl+Shift+F</code> folder search &amp; replace.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>🔗 Standard Relative Links &amp; Dual Image Policy</strong><br />
      <sub><code>RELATIVE LINKS · IN-PLACE / ASSETS</code></sub><br /><br />
      Click <code>[text](./other.md#heading)</code> with <code>Alt+Left</code>/<code>Alt+Right</code> history, <code>](</code> fuzzy/Pinyin path completion, and automatic link rewriting on rename/move. Choose <code>in-place</code> (direct relative links with optional external auto-copy) or <code>assets</code> (<code>./assets</code>, <code>${name}.assets</code>, or <code>/assets</code> with SHA-256 deduplication), plus horizontal side-by-side multi-image layout and a floating editorial lightbox.
    </td>
    <td width="50%" valign="top">
      <strong>📐 Native Math, Mermaid, Code &amp; Hand-Drawn Marks</strong><br />
      <sub><code>KATEX · MERMAID · ANNOTATIONS</code></sub><br /><br />
      Pure-Go TeX math layout paired with six embedded KaTeX OFL fonts, native Mermaid diagrams (<code>flowchart</code>/<code>graph</code> with subgraphs, <code>sequenceDiagram</code>, <code>stateDiagram-v2</code>, <code>timeline</code>, <code>xychart-beta</code>), 20+ language syntax-highlighted code blocks, tables with inline images, GitHub Alerts, footnotes, and 12 hand-drawn text annotations.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>🛡️ External-Edit Protection &amp; Three-Way Merge</strong><br />
      <sub><code>CAS · MYERS / DIFF3</code></sub><br /><br />
      Safe to edit alongside AI agents, Git, or external editors: pre-write SHA-256 compare-and-swap (CAS) guards prevent silent overwrites, non-overlapping external changes auto-merge cleanly via pure-Go Myers/diff3 (<code>internal/merge</code>), and true overlaps open a per-hunk Compare &amp; Merge modal.
    </td>
    <td width="50%" valign="top">
      <strong>📦 Pure-Go Exports, Zine Themes &amp; Zero Pollution</strong><br />
      <sub><code>PDF · HTML · DOCX · STYLE.JSON</code></sub><br /><br />
      Zero-dependency export to vector PDF (Type 3 glyph subsets, outlines, links), standalone auto light/dark HTML5 with inline SVG, and DOCX (tables + native OMML math). Ships with four Zine themes (<code>Bungaku</code>, <code>Midnight</code>, <code>Sepia</code>, <code>Mono</code>), live light/dark crossfade toggle, hot-reloaded <code>style.json</code>, and zero hidden folder files.
    </td>
  </tr>
</table>

## Tech Stack & Architecture

```mermaid
flowchart LR
  ENTRY["cmd/nonsenselit<br/>Single-Instance Lock · Crash Log"] --> MGR["internal/app Manager &amp; App<br/>Multi-Window · Book-Spine Chrome · Settings"]
  MGR <--> ED["internal/editor<br/>Virtualized WYSIWYG · IME · Lightbox · SourceMap"]
  ED <--> DOC["internal/document<br/>Structured Blocks · Transactions · Undo"]
  MGR <--> IO["vault · search · prefs · merge<br/>Zero-Pollution Storage · Fuzzy/Pinyin · diff3"]
  ED --> RENDER["tex · mermaid · imagecodec<br/>KaTeX OFL · 5 Mermaid Diagrams · WebP/SVG"]
  MGR --> EXP["pdf · docx · htmlexport<br/>Pure-Go Vector PDF · HTML5 · DOCX"]
  MGR & ED --> MYGO["egoist/mygo Native UI<br/>macOS Metal · Windows D3D11 · Linux OpenGL"]
```

| Layer | Selection | Rationale |
| --- | --- | --- |
| Language & toolchain | Go 1.27+ (`CGO_ENABLED=0`) | Single pure-Go binary cross-compiling cleanly across macOS, Windows, and Linux with zero C/C++ toolchain dependency |
| Native UI & rendering | [`egoist/mygo`](https://github.com/egoist/mygo) `v1.0.0-beta.9` | Native GPU rendering, text shaping (`go-text/typesetting`), file watching, dialogs, and OS window frames without WebView/Electron |
| Editor & document model | Custom `internal/document` + `internal/editor` | Full ownership of Markdown lossless round-tripping (`ImportSource`), passive YAML frontmatter, UTF-16 IME, and bidirectional source sync |
| Conflict protection | Pure-Go `internal/merge` | Line-level Myers diff + diff3 three-way merge with LF normalization and pre-write CAS verification |
| Authoring & exports | `internal/tex`, `mermaid`, `pdf`, `docx` | Zero external binaries or headless browsers required for LaTeX math, Mermaid diagrams, vector PDF, standalone HTML5, or Word `.docx` |

See [Technical Architecture](docs/ARCHITECTURE.md) for the complete 25-package breakdown, design invariants, threading/signal model, and platform boundaries.

## Quick Start

### Run from Source

**Prerequisites:** Go 1.27+ (`CGO_ENABLED=0` — no C/C++ compiler needed).

```powershell
# Launch NonSenseLit (opens a fresh in-memory untitled draft by default)
$env:CGO_ENABLED = "0"
go run ./cmd/nonsenselit

# Open one or more Markdown files (or a project folder) in coordinated windows
go run ./cmd/nonsenselit path/to/note.md
go run ./cmd/nonsenselit note1.md note2.md

# Run with an isolated config directory (leaves your personal prefs untouched)
$env:NONSENSELIT_HOME = "$env:TEMP\nonsenselit-dev"
go run ./cmd/nonsenselit
```

On macOS / Linux shells:

```sh
CGO_ENABLED=0 go run ./cmd/nonsenselit
NONSENSELIT_HOME=/tmp/nonsenselit-dev CGO_ENABLED=0 go run ./cmd/nonsenselit
```

For hot-reload development with isolated data under `.mygo/data`:

```sh
go run ./tools/dev
```

### Verification & Packaging

```sh
./tools/gofmt --check .
CGO_ENABLED=0 go run ./tools/ci version
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go test ./...
```

Native platform packages (`.dmg` on macOS amd64/arm64, MyGo native NSIS installer + portable `.zip` on Windows amd64, `.deb` / `.tar.gz` / Arch `.pkg.tar.zst` on Linux amd64/arm64) are built via [`packaging/`](packaging/README.md) (`packaging/package.ps1`, `packaging/winget/`, `packaging/release-notes.ps1`), `go run ./tools/ci build <platform>`, and [`.github/workflows/build.yml`](.github/workflows/build.yml). See [Development & Build Guide](docs/DEVELOPMENT.md#packaging--cicd-pipeline) for details.

## Documentation

| Document | Contents |
| --- | --- |
| [User Guide](docs/GUIDE.md) ([简体中文](docs/GUIDE.zh-CN.md)) | Launch flags, multi-window workflow, view modes, Markdown/math/Mermaid/annotations, dual image policy, three-way merge, `style.json`, exports, and complete keyboard shortcuts |
| [Technical Architecture](docs/ARCHITECTURE.md) ([简体中文](docs/ARCHITECTURE.zh-CN.md)) | Full package layout, design invariants, `Manager`/`App` multi-window model, document/editor & source-map sync, CAS/diff3 merge pipeline, and storage boundaries |
| [Development & Build](docs/DEVELOPMENT.md) ([简体中文](docs/DEVELOPMENT.zh-CN.md)) | Prerequisites, `tools/dev` & `tools/gofmt`, verification gates, headless `ui.NewTester` visual snapshots, CI packaging matrix, and versioning/changelog workflow |
| [Changelog](CHANGELOG.md) | Release index and bilingual notes ([Unreleased EN](changelog/unreleased/en-US.md) · [简体中文草稿](changelog/unreleased/zh-CN.md)) |
| [License (MIT)](LICENSE) · [Third-Party Notices](third_party/README.md) | MIT license text, ArcMD upstream attribution, embedded KaTeX SIL OFL 1.1 notices, and open-source credits |

## License & Acknowledgments

- **License**: Released under the [MIT License](LICENSE) (`Copyright (c) 2026 NonSenseLit contributors; Copyright (c) 2026 ArcMD contributors`).
- **Upstream Foundation**: Derived from the MIT-licensed [ArcMD](https://github.com/Ciao1019/ArcMD) editor architecture.
- **Name**: Named after Eve's *Nonsense Bungaku* (*ナンセンス文学*).
- **Key Open-Source Components**: [`egoist/mygo`](https://github.com/egoist/mygo) (MIT) · [KaTeX Fonts](https://github.com/KaTeX/KaTeX) (SIL OFL 1.1 & MIT) · [Textus](https://github.com/CatVinci-Studio/Textus) (MIT) · [Opensource UI](https://github.com/bidyut10/opensourceui) (MIT) · [Lucide Icons](https://lucide.dev) (ISC) · [PureGo](https://github.com/ebitengine/purego) (Apache-2.0) · [`go-text/typesetting`](https://github.com/go-text/typesetting) (Unlicense / BSD-3). Complete notices and font licenses are preserved in [`third_party/README.md`](third_party/README.md).
