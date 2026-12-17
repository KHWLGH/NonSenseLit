← Back to [README](../README.md) · **English** | [简体中文](ARCHITECTURE.zh-CN.md)

# Technical Architecture

This document describes NonSenseLit's package structure, strict domain/UI boundaries, design invariants, coordinated multi-window lifecycle, custom WYSIWYG/source editor engine, external-edit merge pipeline, and pure-Go rendering & export subsystems.

## Table of Contents

- [Repository & Package Layout](#repository--package-layout)
- [Core Design Invariants](#core-design-invariants)
- [Multi-Window Coordination & Reactive UI Model](#multi-window-coordination--reactive-ui-model)
- [Document Engine, Virtualized Editor & Source Sync](#document-engine-virtualized-editor--source-sync)
- [External-Edit Protection & Three-Way Merge Pipeline](#external-edit-protection--three-way-merge-pipeline)
- [Search Index, Image Pipeline & Pure-Go Export Stack](#search-index-image-pipeline--pure-go-export-stack)
- [Platform Integration & Storage Boundaries](#platform-integration--storage-boundaries)

---

## Repository & Package Layout

NonSenseLit compiles as a single pure-Go binary (`CGO_ENABLED=0`) on top of [MyGo](https://github.com/egoist/mygo) (`mygo`, `ui`, `style`, `plugins/glass`) with zero WebView, HTML/JS engine, or external runtime dependencies.

```text
NonSenseLit/
├── cmd/nonsenselit/            # Desktop entrypoint, single-instance lock, crash.log & startup error dialog
├── internal/
│   ├── app/                    # Typora-style multi-window Manager & per-window App controller/chrome
│   ├── editor/                 # Custom WYSIWYG Markdown editor, UTF-16 IME, lightbox, source map & export bridges
│   ├── document/               # Pure-Go structured document model, transactions, undo stack & reading stats
│   ├── merge/                  # Pure-Go line-level Myers diff & diff3 three-way merge engine
│   ├── vault/                  # Markdown-only (.md/.markdown/.mdx) project tree, safe symlink/junction boundary & relpaths
│   ├── search/                 # Incremental mtime full-text index, disk cache & unsaved live overlay
│   ├── prefs/                  # prefs.json (themes, dual image policy, sessions) & style.json parser/merger
│   ├── fuzzy/                  # Fuzzy file/command scorer (with Chinese Pinyin support via internal/pinyin)
│   ├── pinyin/                 # Offline Hanzi-to-Pinyin & initials lookup table
│   ├── fsutil/                 # Atomic file writes, cross-platform rename & hardlink helpers
│   ├── imagecodec/             # Pure-Go WebP/animated image codec helpers
│   ├── tex/                    # Pure-Go TeX math layout & OMML converter (paired with embedded KaTeX OFL fonts)
│   ├── mermaid/                # Pure-Go Mermaid diagram layout (flowchart/subgraph, sequence, state, timeline, xychart)
│   ├── pdf/                    # Pure-Go vector PDF writer (Type 3 glyph subsets, outlines, links, images)
│   ├── docx/                   # Pure-Go OOXML DOCX writer (styles, tables, OMML/PNG math, embedded images)
│   ├── i18n/                   # Localization tables (zh-Hans, zh-Hant, en)
│   ├── updatecheck/            # Pure-Go SemVer comparison, GitHub Releases fallback checker & custom HTTPS mirror transport
│   ├── canvasinput/            # Canvas text/pointer input adapter for MyGo
│   ├── textlayout/             # Shared MyGo rich-text measurement & shaping helpers
│   ├── uimenu/                 # Shared popup menu panel surface & IME-aware input styling
│   ├── uistate/                # Scroll position & UI state helpers
│   └── uitest/                 # Reusable MyGo ui.Tester menu & interaction test helpers
├── tools/
│   ├── ci/                     # Version consistency validator (mygo.json vs internal/app.Version) & release packager
│   ├── dev/                    # Hot-reload development launcher (mygo dev + isolated .mygo/data)
│   ├── internal/toolutil/      # Shared JSON/hashing/process utilities for tools
│   └── gofmt                   # Toolchain-pinned gofmt wrapper matching go.mod
├── resources/                  # App icons (icon.png, icon.icns)
├── third_party/                # Bundled license notices (KaTeX OFL/MIT, Textus MIT, Opensource UI MIT)
├── packaging/                  # Local packaging wrappers (package.ps1, release-notes.ps1) & Winget manifests (MyGo native NSIS)
├── docs/                       # Bilingual User Guide, Architecture, Development Guide & visual snapshots
├── changelog/                  # Per-version bilingual changelog bodies (unreleased / <version>)
├── CHANGELOG.md                # Single-index release changelog
├── mygo.json                   # Packaging metadata, file associations & bundled resources
└── .github/workflows/build.yml # CI check, 5-target packaging matrix, Arch pkg & GitHub Release workflow
```

### Domain vs. UI Layer Classification

| Layer | Packages | MyGo Dependency |
| --- | --- | :---: |
| **Pure-Domain Core** | `document`, `vault`, `search`, `prefs`, `merge`, `fuzzy`, `pinyin`, `fsutil`, `imagecodec`, `tex`, `mermaid`, `pdf`, `docx`, `i18n`, `updatecheck` | **None** |
| **UI & Rendering** | `app`, `editor`, `canvasinput`, `textlayout`, `uimenu`, `uistate`, `uitest` | `egoist/mygo` |
| **Entry & Tooling** | `cmd/nonsenselit`, `tools/ci`, `tools/dev`, `tools/internal/toolutil` | Process/CLI only |

---

## Core Design Invariants

1. **Strict Domain/UI Isolation**: The 15 pure-domain packages never import `mygo`, `mygo/ui`, or `mygo/style`. This keeps document transactions, Markdown/YAML handling, three-way merge, vault security, search indexing, math/Mermaid layout, update version checks, and PDF/DOCX writers fast and deterministic to test without a window.
2. **Custom Markdown Engine Only**: NonSenseLit implements its own WYSIWYG editor and structured document model in `internal/document` + `internal/editor` (never relying on MyGo's `ui/richtext` or `ui/editor`).
3. **Headerless Pure-Paper Canvas**: The editor canvas begins directly at the document body with zero Notion-style icon, cover, or property-bar chrome. Existing YAML frontmatter (`--- ... ---`) is parsed passively and serialized losslessly without forcing visual headers.
4. **Outline-Only Sidebar & Invisible Project Context**: The left book spine renders only the active document's live heading outline. The surrounding folder acts as a silent writing context powering the title-bar note switcher, `Ctrl+P` quick switcher, `Ctrl+Shift+F` search & replace, relative links, and dual-mode images.
5. **Zero Project Folder Pollution**: NonSenseLit never creates hidden metadata folders inside user directories. Every persistent artifact (`prefs.json`, `style.json`, caches, crash logs) lives strictly under `UserConfigDir/NonSenseLit` (or `NONSENSELIT_HOME`).
6. **Cross-Platform Pure Go (`CGO_ENABLED=0`)**: Every package compiles cleanly with `CGO_ENABLED=0` across macOS, Windows, and Linux.
7. **License & OFL Compliance**: Root `LICENSE` retains both NonSenseLit and ArcMD MIT copyrights, and `third_party/` (including KaTeX SIL OFL 1.1 Reserved Font Names) is always bundled via `mygo.json`.

---

## Multi-Window Coordination & Reactive UI Model

### `Manager` and Per-Window `*App`

`internal/app/manager.go` implements a single-process, multi-window coordinator (`Manager`):

- **Single-Instance Forwarding**: `cmd/nonsenselit` calls `app.AcquireSingleInstance` (skipped when `NONSENSELIT_HOME` or `--new-process` is active). Subsequent launches forward CLI paths/flags via `mygo.App.OnSecondInstance` to the active `Manager`.
- **Independent Document Windows**: Each native window owns an isolated `*App` (active `*document`, `*editor.Editor`, Outline state, view mode, scroll offsets, file watcher, modals, and undo toasts).
- **Window Deduplication & Reuse**: `Manager.OpenPath` canonicalizes file paths (`canonicalFileKey`); if already open, it focuses the existing window. If the requester holds a clean empty untitled draft, it reuses that window; otherwise it spawns a cascaded window.
- **Shared Preference & Style Broadcast**: `Manager` holds the single `prefs.Store` and `*prefs.Prefs` instance. Theme, language, shortcut, preference, and `style.json` hot-reload updates broadcast live across all windows without file lock races.

### Reactive Signals & Zero-Jitter Transitions

- **Model vs. Sidebar Signal Isolation**: `App` splits high-frequency sidebar width/open transitions (`sidebarRev`) from general document/chrome updates (`modelRev`) and shortcut rebuilds (`shortcutRevision`).
- **Zero-Jitter Sidebar Motion**: During sidebar expand/collapse (`220ms` ease-out), `wrap.Transitioning()` sets `sidebarTransitioning` so the editor enters `Resizing` mode, horizontally centers live during paint without lag, keeps `s.Width(s.Fill)` to eliminate horizontal scrollbar flicker, defers session disk writes, and anchors top-left sidebar/history controls on `root` so they never jump under the pointer.
- **Modal & Theme Crossfade Stability**: Modals mount via `ui.DynamicOn` keyed by `(modalKind, lang)` rather than theme or tab index, preventing card remount flashes when switching Settings tabs or toggling Light/Dark mode.

---

## Document Engine, Virtualized Editor & Source Sync

### `internal/document`

- Represents Markdown documents as typed structured blocks (`heading`, `paragraph`, `code`, `math`, `mermaid`, `table`, `blockquote`, `list`, `task`, `callout`, `toggle`, `hr`, `footnote`, etc.) with inline runs (styles, links, inline code, inline math, inline images with optional `WidthPercent`, and hand-drawn annotations).
- **Untouched-Block Fidelity (`ImportSource`)**: Imported blocks remember their original Markdown source slice so saving edits elsewhere in the file preserves untouched formatting byte-for-byte.
- **Transactional Edits & Undo**: Every mutation goes through `Engine` transactions with atomic undo/redo history, line/block/section shifting, and table row operations.

### `internal/editor`

- **Virtualized Viewport Layout**: Uses spatial indexing (`spatial.go`) and Fenwick-tree prefix sums (`fenwick.go`) to measure, hit-test, and paint only visible blocks smoothly on large documents.
- **UTF-16 IME & Text Shaping**: Implements `ui.TextInputClient` with proper UTF-16 composition ranges (`ime_darwin.go`, `ime_other.go`) and `ui.ShapeRichText`.
- **Incremental Syntax Highlighting**: `highlight.go` caches per-line lex states (`codeLexCache`) across 20+ languages so editing one line only re-lexes affected lines.
- **Side-by-Side & Table Image Layout**: Pure multi-image paragraphs and HTML flex/grid/div image containers compute horizontal equal-height or proportional rows while allowing small badges to wrap naturally; table cells estimate image column widths and route double-click/hover-badge/right-click events accurately into the floating editorial lightbox (`lightbox.go`).
- **Bidirectional Source Mapping (`sourcemap.go`)**: `MarkdownSourceMap` maps WYSIWYG block/rune anchors ↔ raw Markdown source offsets for instant switching between WYSIWYG (`Ctrl+/`), Source, and Split Live Preview (`Ctrl+Alt+/`) with live scroll and caret synchronization.

---

## External-Edit Protection & Three-Way Merge Pipeline

```mermaid
flowchart TD
  EXT["External File Change<br/>(WatchFiles / Pre-Save Check)"] --> HASH{"Disk SHA-256 ==<br/>d.diskHash ?"}
  HASH -->|"Same"| NOOP["Update mtime/size<br/>Clear stale conflict"]
  HASH -->|"Changed"| IME{"IME Composing<br/>or Save In-Flight?"}
  IME -->|"Yes"| DEFER["Set pendingDiskCheck<br/>Cancel autosave timer"]
  IME -->|"No"| DIRTY{"Local buffer<br/>has unsaved edits?"}
  DIRTY -->|"Clean"| RELOAD["Silent reload from disk<br/>Update baseText &amp; diskHash"]
  DIRTY -->|"Dirty"| DIFF3["merge.ThreeWay(baseText, ours, disk)<br/>Line-level Myers + diff3"]
  DIFF3 -->|"No overlapping hunks"| AUTOMERGE["Auto-merge into buffer<br/>Update baseline &amp; schedule save"]
  DIFF3 -->|"Overlapping conflicts"| BANNER["Show conflict banner<br/>Compare &amp; Merge Modal (per-hunk choice)"]
  BANNER -->|"Apply Merge"| CAS["Re-verify disk unchanged<br/>Normalize line endings &amp; atomic save"]
```

- **Pre-Write CAS**: `saveCurrentSyncMode` reads the current on-disk bytes before writing (unless explicitly forced via conflict resolution) and refuses to overwrite if the SHA-256 hash diverges from `d.diskHash`.
- **Pure-Go `internal/merge`**: Normalizes line endings to LF during diffing so CRLF/LF differences never create spurious full-file conflicts, computes Myers edit scripts for both sides against `baseText`, auto-merges non-overlapping spans, and emits structured `ChunkConflict` records supporting four resolution choices (`ChoiceOurs`, `ChoiceTheirs`, `ChoiceBothOursFirst`, `ChoiceBothTheirsFirst`).

---

## Search Index, Image Pipeline & Pure-Go Export Stack

- **Incremental Folder Search (`internal/search`)**: Maintains an mtime-indexed inverted/line search index with disk-backed serialization under `ConfigDir/cache/`, layered with a live in-memory overlay for the currently edited unsaved buffer. File watch events trigger debounced refreshes (`80ms` debounce / `400ms` max delay).
- **Image Pipeline (`internal/app/images.go`, `internal/app/svgimage.go` & `internal/imagecodec`)**:
  - Resolves relative paths safely through `vault.ResolveRelative`, decodes raster/GIF/WebP/SVG/`data:` images asynchronously behind a bounded decode semaphore, expands embedded SVG `<image>` data URIs (vector inlining + high-DPI raster compositing with `clip-path`/`mask` preservation for badges), and caches remote HTTP(S) images strictly inside `ConfigDir`.
  - Enforces dual policies (`in-place` vs. `assets` with SHA-256 dedup), stages untitled-draft screenshots under `ConfigDir/cache/untitled-images` until first save, and rebases relative paths on document move/rename.
- **Pure-Go Rendering & Export**:
  - **Math (`internal/tex`)**: Parses LaTeX commands, arrays, delimiters, and annotations; lays out glyph boxes using six embedded KaTeX TrueType fonts (`internal/editor/fonts/`), and also translates math trees into Word OMML (`omml.go`).
  - **Diagrams (`internal/mermaid`)**: Parses and lays out `flowchart`/`graph` (with nested subgraphs), `sequenceDiagram`, `stateDiagram`/`stateDiagram-v2`, `timeline`, and `xychart-beta` directly to native vector primitives and SVG.
  - **Vector PDF (`internal/pdf`)**: Paginates a cloned document in Bungaku light style, writes A4 vector pages with embedded Unicode & KaTeX Type 3 font subsets, outline bookmarks, links, and synchronous image loading.
  - **Standalone HTML5 & DOCX**: `ExportHTML` embeds adaptive Bungaku/Midnight CSS and inline SVGs; `internal/docx` packs standard OOXML archives with tables, styles, embedded images, and OMML math.

---

## Platform Integration & Storage Boundaries

- **Window Frames (`windowframe_*.go`)**: Adapts native titlebar insets and caption controls per OS (`darwin`, `windows`, `linux`).
- **Windows File Association Shortcut (`fileassoc_*.go`)**: Provides a user-level (`HKCU`) Default Apps & `OpenWithProgids` registration helper (`RegisteredApplications` + `Capabilities\FileAssociations` + `SHChangeNotify`) and `ms-settings:defaultapps` launcher in **Settings → General**, supporting both installer and portable ZIP builds without requiring administrator privileges.
- **Filesystem Safety (`internal/vault` & `internal/fsutil`)**:
  - `vault` restricts document discovery strictly to `.md`, `.markdown`, and `.mdx`, resolves symlinks and Windows junctions safely (`evalsymlinks_windows.go`, `junction_windows_test.go`), and ignores hidden directories (`.git`, etc.) and `node_modules`.
  - `fsutil.WriteFileAtomic` writes temporary files and performs OS-safe atomic replacement (`rename_windows.go`, `rename_other.go`) to prevent partial writes of Markdown files or `prefs.json`.
- **Crash Reporting (`cmd/nonsenselit/crashlog.go`)**: Registers `debug.SetCrashOutput` to `ConfigDir/crash.log` (capped at `1 MiB`) so GUI builds without an attached console retain panic stack traces, and displays native fatal startup dialogs (`fatal_windows.go`, `fatal_other.go`) when initialization fails.

---

[← User Guide](GUIDE.md) · [Development & Build →](DEVELOPMENT.md) · [Back to Home](../README.md)
