← Back to [README](../README.md) · **English** | [简体中文](GUIDE.zh-CN.md)

# User Guide

This guide covers NonSenseLit's launch options, multi-window workflow, editorial views, rich Markdown authoring, dual image policy, external-edit three-way merge, themes & `style.json`, pure-Go exports, and complete keyboard shortcuts.

## Table of Contents

- [Launch Modes, CLI Arguments & Multi-Window Coordination](#launch-modes-cli-arguments--multi-window-coordination)
- [Workspace, Chrome, and View Modes](#workspace-chrome-and-view-modes)
- [Markdown Authoring, Math, Mermaid, Code & Annotations](#markdown-authoring-math-mermaid-code--annotations)
- [Relative Links, Quick Switcher & Folder Search](#relative-links-quick-switcher--folder-search)
- [Dual Image Management Policy & Floating Lightbox](#dual-image-management-policy--floating-lightbox)
- [External-Edit Protection & Three-Way Merge](#external-edit-protection--three-way-merge)
- [Themes, style.json & Settings](#themes-stylejson--settings)
- [Pure-Go Exports (PDF, HTML, DOCX)](#pure-go-exports-pdf-html-docx)
- [Keyboard Shortcuts Reference](#keyboard-shortcuts-reference)
- [Data Paths & Troubleshooting](#data-paths--troubleshooting)

---

## Launch Modes, CLI Arguments & Multi-Window Coordination

NonSenseLit follows a **Typora-style multi-window** model inside a single coordinated native process: each open document gets its own native window (with its own editor, outline, view mode, scroll position, and file watcher) without browser-style tab clutter.

### Command-Line Arguments & Environment Variables

| Argument / Env | Behavior |
| --- | --- |
| *(no arguments)* | Opens a fresh in-memory untitled draft (or reopens `lastFile` if **Settings → General → On Launch** is set to **Reopen Last File**). |
| `<file.md> ...` | Opens one or more `.md` / `.markdown` / `.mdx` files (supports `file://` URIs). Multiple paths open in separate cascaded windows; if a file is already open, its existing window is focused instead of creating a duplicate. |
| `<folder>` | Opens a folder as the active writing context without cluttering the sidebar with a file tree. |
| `--new-window` / `-n` | Forces a fresh blank untitled window instead of restoring the last file. |
| `--new-process` | Bypasses the single-instance lock to launch an independent OS process. |
| `NONSENSELIT_HOME=<dir>` | Overrides the configuration directory (default `UserConfigDir/NonSenseLit`) and runs independently from your primary instance — ideal for isolated profiles or testing. |

```sh
# Open two Markdown files side-by-side in coordinated windows
nonsenselit notes/draft.md notes/outline.md

# Open a fresh untitled window in the running instance
nonsenselit --new-window

# Launch with an isolated profile directory
NONSENSELIT_HOME=/tmp/nonsenselit-work nonsenselit
```

### Multi-Window & Untitled Draft Behavior

- **In-Memory Untitled Drafts**: Launching NonSenseLit or pressing `Ctrl+N` creates an untitled buffer purely in memory — nothing is written to disk until you save (`Ctrl+S`).
- **Seamless Window Reuse**: Opening a file while focused on a clean, empty untitled window loads the document right in that window instead of leaving stray blank windows behind.
- **Live Cross-Window Sync**: Changing theme, UI language, shortcuts, preferences, or editing `style.json` propagates live to every open window without `prefs.json` write races.
- **File Associations & Drag-Drop**: Packaged installers register `.md`/`.markdown`/`.mdx` associations automatically across Windows, macOS, and Linux. On Windows (including portable ZIP builds), you can also register user-level Default Apps entries and open Windows Default Apps directly from **Settings → General → File Associations**. Dropping `.md`/`.markdown`/`.mdx` files onto the window opens them; dropping images inserts them according to your [Dual Image Management Policy](#dual-image-management-policy--floating-lightbox).

---

## Workspace, Chrome, and View Modes

NonSenseLit is designed as a **book-spine editorial workspace**: a full-height left Contents spine paired with a headerless pure-paper writing canvas, centered running title, scroll-reactive ink rule, and quiet folio footer.

### Editorial Chrome

- **Headerless Pure-Paper Canvas**: Writing begins directly at the document body with zero Notion-style page cover, icon, or metadata hover bar. Existing YAML frontmatter (`--- ... ---`) in external files is preserved passively and losslessly on save, and remains editable in Source mode.
- **Outline-Only Left Spine (`Ctrl+Shift+L` / `Ctrl+\`)**: Displays only the live document heading hierarchy with active section tracking, click-to-jump navigation, drag-to-reorder entire sections, and an edge resize handle (`180`–`480` DIP). Transitions run with zero layout jitter and stationary top-left controls.
- **Centered Running Title & Note Switcher**: Clicking the centered document title in the top bar opens a quick note switcher for sibling documents in the open folder, recent documents, rename, reveal in file manager, and move to trash.
- **Top-Right Quick Tools**: Quick switcher (`Ctrl+P`), one-click **Light / Dark mode crossfade** (toggles cleanly between `Midnight` and your preferred light paper theme), and the **More (`···`)** menu.
- **Quiet Folio Status Bar (`Ctrl+Alt+B`)**: Left side offers quick chips for **Source**, **Split**, and **Swap Panes**; right side displays save state, word count & reading time, active zoom reset pill, and line-ending toggle (`LF` / `CRLF`) in source mode. Automatically hides in Focus mode (`F8`).

### Three Synchronized View Modes

| Mode | Shortcut | Description |
| --- | --- | --- |
| **WYSIWYG Paper** | Default | Distraction-free native rendered Markdown canvas with instant inline formatting and untouched-block preservation (`ImportSource`). |
| **Source Mode** | `Ctrl+/` | Syntax-highlighted raw Markdown editor with line-number gutter, in-source find/replace, and line-ending switcher. |
| **Split Live Preview** | `Ctrl+Alt+/` or `Ctrl+Shift+\` | Side-by-side Markdown source and rendered WYSIWYG paper with bidirectional anchor/scroll sync, a draggable split divider (`25%`–`75%`), and **Swap Split Panes** (available from the status bar, More menu, and command palette). |

### Distraction-Free Reading & Writing Controls

- **Focus Mode (`F8` / `Ctrl+Shift+Enter`)**: Collapses the sidebar and status bar and dims surrounding paragraphs (dimming can be toggled off via `noDim` in `prefs.json`).
- **Typewriter Mode (`F9`)**: Keeps the active line vertically centered on screen as you type.
- **Page Width & Zoom**: Switch between **Narrow** (`680` DIP), **Medium** (`820` DIP), **Wide** (`1040` DIP), and **Full Width** (`Ctrl+Alt+P`), and scale proportionally from `50%` to `200%` in `10%` steps (`Ctrl+=` / `Ctrl+-` / `Ctrl+0`).

<table>
  <tr>
    <td width="50%" align="center">
      <img src="images/nonsenselit-split-preview.png" alt="Split Source and Live Preview" /><br />
      <sub>Split Live Preview with syntax-highlighted source &amp; draggable divider</sub>
    </td>
    <td width="50%" align="center">
      <img src="images/nonsenselit-settings-about-dark-en.png" alt="Settings About in Midnight Dark Theme" /><br />
      <sub>Settings &amp; integrated About colophon (Midnight dark theme)</sub>
    </td>
  </tr>
</table>

---

## Markdown Authoring, Math, Mermaid, Code & Annotations

NonSenseLit edits standard `.md`, `.markdown`, and `.mdx` files while keeping untouched blocks byte-faithful (`ImportSource`):

- **Core & GFM Markdown**: Headings (`H1`–`H6`), paragraphs, bold/italic/underline/strikethrough/inline code, blockquotes, ordered/unordered/task checklists, horizontal rules, tables (with column alignment, cell fills, row shifting, and inline images), footnotes, collapsible toggles, and GitHub Alerts (`> [!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]`, `[!CAUTION]`).
- **Passive YAML Frontmatter**: Leading `--- ... ---` metadata blocks in external files are kept intact across WYSIWYG edits and can be directly edited in Source mode (`Ctrl+/`).
- **Native LaTeX Math (`$...$` & `$$...$$`)**: Rendered purely in Go via `internal/tex` using six embedded unmodified KaTeX TrueType fonts (`Main`, `Math`, `AMS`, `Size1`).
- **Native Mermaid Diagrams**: Rendered offline in pure Go (`internal/mermaid`) for five diagram families:
  - `flowchart` / `graph` (including nested `subgraph` blocks)
  - `sequenceDiagram`
  - `stateDiagram` / `stateDiagram-v2`
  - `timeline`
  - `xychart-beta` / `xychart`
- **Syntax-Highlighted Code Blocks**: Incremental per-line lexer supporting 20+ languages including Go, Rust, Zig, C/C++/C#, Java, Kotlin, Swift, Dart, JavaScript/JSX, TypeScript/TSX, Python, Ruby, PHP, Lua, Shell (`sh`/`bash`/`zsh`), Dockerfile, JSON/JSONC, YAML, TOML, Terraform/HCL, GraphQL, Protobuf, SQL, HTML/XML/SVG, CSS/SCSS/Less, Markdown, and Mermaid. Optional line wrapping and auto-formatting on paste.
- **12 Hand-Drawn Text Annotations**: Apply expressive editorial marks (`<span data-mark="..." data-mark-color="...">`) natively rendered with seeded hand-drawn strokes: `wavy`, `circle`, `highlight`, `underline`, `line`, `dotted`, `double`, `strike`, `cross`, `arrow`, `bracket`, and `box` (with optional open animation in **Settings → Appearance**).

---

## Relative Links, Quick Switcher & Folder Search

- **Standard Markdown Relative Links** (no proprietary `[[wikilinks]]`):
  - Same-document heading jumps: `[section](#heading-slug)`
  - Cross-document relative links: `[guide](./other.md)` or `[section](../sub/other.md#heading)`
  - External URIs (`https://`, `mailto:`, etc.) open in your default system handler.
  - If the linked target is already open in another NonSenseLit window, clicking focuses that window and jumps directly to the heading anchor.
- **Path Completion & Automatic Link Maintenance**: Type `](` to get fuzzy + Chinese Pinyin path completions across the active folder. Renaming or moving a document automatically updates relative links pointing to it.
- **Navigation History**: Step back and forward across visited documents and heading anchors with `Alt+Left` / `Alt+Right` (or `Ctrl+[` / `Ctrl+]`) or the stationary top-left arrows.
- **Quick Switcher & Command Palette (`Ctrl+P` / `Ctrl+K`)**:
  - Search open windows, sibling Markdown files (by title or path with fuzzy + Pinyin matching), and app commands in one unified modal.
  - Prefix with `>` to filter commands only.
- **Folder-Wide Search & Replace (`Ctrl+Shift+F`)**: Full-text incremental search across the active project folder (including unsaved live buffers), with case-sensitivity toggle and batch replace.

---

## Dual Image Management Policy & Floating Lightbox

Configure image insertion under **Settings → Images**:

| Policy | Setting (`imageInsertMode`) | Behavior |
| --- | --- | --- |
| **In-Place (Default)** | `in-place` | References images inside the active folder directly via relative paths without copying. When moving a `.md` file, NonSenseLit rebases relative image paths without touching the original image files. Optional **Copy External Images** (`imageCopyExternal`, on by default) copies images dragged from outside the folder so links stay portable. |
| **Assets Folder** | `assets` | Copies inserted images into your chosen assets folder with SHA-256 content deduplication. |

### Assets Location & Clipboard Options

- **Assets folder style (`imageAssetsStyle`)**:
  - `./assets` (`assets`) — alongside the Markdown file
  - `${name}.assets` (`filename.assets`) — per-document assets folder
  - `/assets` (`root-assets`) — at the project root
- **Clipboard screenshots (`imageClipboardFallback`)**: Save pasted screenshots into the configured assets folder (`assets`) or beside the document (`same-dir`).
- **Untitled draft staging**: Images pasted into an unsaved untitled draft are staged under `ConfigDir/cache/untitled-images` and automatically migrated to clean relative local paths the moment you save the document.
- **Side-by-Side Images & Table Images**: Pure multi-image rows and HTML flex/grid/div image containers render horizontally (equal-height justified photos or proportional explicit widths, while preserving small badge wrapping). Images inside Markdown and HTML tables support width estimation, hover zoom badges, double-click, and right-click menus.
- **SVG Badges, Data URIs & Online Refresh**: Shields.io, Badgen, and Satori/Awesome MyGo SVG badges with embedded `<image>` vector/raster icons and direct `data:image/...` URIs render crisply across editor views, lightbox, and exports. Press **Reload** (`Ctrl+R`, or **More `···` → Reload**) to reload from disk and force-refresh all remote images/badges with `Cache-Control: no-cache` (following the system proxy and preserving previous cached visuals when offline).
- **Floating Editorial Lightbox**: Double-click any image (or click its zoom badge) to inspect it in a theme-matched vellum lightbox with smooth zoom (`5%`–`800%`), drag panning, and crisp SVG rasterization up to `2048px`.

---

## External-Edit Protection & Three-Way Merge

NonSenseLit is engineered to coexist safely with AI coding agents, Git checkouts, cloud sync tools, and external text editors:

1. **File Watching & Silent Clean Reload**: When a file changes on disk while your editor buffer has no unsaved edits, NonSenseLit silently reloads it (deferring reload if an IME composition is in progress).
2. **Pre-Write CAS Guard**: Before writing to disk, NonSenseLit verifies the on-disk SHA-256 hash against its last synced baseline (`baseText` / `diskHash`) so background autosaves never silently clobber external edits.
3. **Automatic Non-Overlapping Merge (`internal/merge`)**: When both you and an external tool edited the same file, NonSenseLit runs a pure-Go line-level Myers/diff3 three-way merge against `baseText`. If changes do not overlap, they merge automatically without interrupting your flow.
4. **Per-Hunk Compare & Merge Modal**: When changes overlap on the same lines, an unobtrusive conflict banner appears offering:
   - **Compare & Merge…**: Opens a hunk-by-hunk resolution modal showing auto-merged counts and letting you choose per conflict: **Keep Mine**, **Use Disk**, **Keep Both (Mine First)**, or **Keep Both (Disk First)**. Before applying, NonSenseLit re-verifies the disk file hasn't changed again.
   - **Reload from Disk**: Discard local edits and adopt the on-disk file.
   - **Keep Current & Save**: Explicitly overwrite disk with your current buffer.

---

## Themes, `style.json` & Settings

Open **Settings** with `Ctrl+,` (macOS: `Cmd+,`) to configure five sections:

1. **General**: UI language (`Follow System` / `简体中文` / `繁體中文` / `English`), startup action (`New Blank File` / `Reopen Last File`), autosave toggle (`700ms` debounce), default line ending (`Auto` / `LF` / `CRLF`), CJK-Latin auto-spacing, bracket/quote auto-pairing, status bar visibility, copy-as-plain-text, and (on Windows) a **File Associations** shortcut (**Set as Default** / **Unregister**) that writes user-level `HKCU` Default Apps registration for `.md` / `.markdown` / `.mdx` (for both installer and portable builds) and opens `ms-settings:defaultapps`.
2. **Appearance**:
   - **Four Curated Editorial Themes (2 Light + 2 Dark, remembering your preferred light/dark pair)**:
     - **Bungaku** (default light) — cool white paper (`#FAFBFC`), carbon ink (`#101114`), cobalt-blue accent (`#264BD9`)
     - **Midnight** (dark) — deep ink-black (`#0D0E11`), crisp cool white (`#EFEFF3`), electric blue (`#426AEF`)
     - **Newsprint** (low-glare light, legacy `sepia` auto-migrates) — dry ash-newsprint (`#EFECE3`), charcoal ink (`#1E1D1A`), proofreader crimson (`#B83428`)
     - **Graphite** (matte monochrome dark, legacy `mono` auto-migrates) — pencil-graphite slate (`#1D1E22`), ash-silver ink (`#E2E4E9`), pure achromatic silver inversion (`#E6E8EE`)
   - Body typeface (**Sans**, **Serif**, **Kai**, **Mono**), page width (**Narrow** / **Medium** / **Wide** / **Full**), font size (`12`–`26` px in UI, `12`–`28` px in `prefs.json`), hand-drawn annotation animation, code line wrap, and **`style.json` Open / Reload**.
3. **Images**: Dual image insertion policy, external image auto-copy, clipboard screenshot destination, and assets directory layout.
4. **Shortcuts**: Click any command keycap to record a custom shortcut (`Esc` cancels), or reset all bindings to defaults.
5. **About**: Application colophon, current version, MIT license badge, a dedicated **Star on GitHub** button (`https://github.com/KHWLGH/NonSenseLit`), an integrated **Software Updates** card (MyGo signed delta auto-updates with crash rollback and GitHub Releases fallback, inline release notes, download progress & cancel, skip/restore version, automatic launch checks, Beta prerelease toggle, and a customizable **GitHub Mirror** acceleration input supporting `gh-proxy` prefixes, `{url}`/`{path}` templates, live connectivity testing, and automatic direct-GitHub fallback while preserving Ed25519 signature verification), and clickable open-source acknowledgments.

### Customizing `style.json`

Click **Open** next to `style.json` in **Settings → Appearance** (or edit `UserConfigDir/NonSenseLit/style.json` directly). Changes are automatically detected every `1.5s` while the window is active and broadcast live to all windows.

Supported top-level typography keys: `boldWeight`, `headingWeight`, `tableHeaderWeight` (`400`–`900`), `tableAlign`, `tableHeaderAlign` (`"left"` / `"center"` / `"right"`).

Supported color keys inside `"light"` and `"dark"` palettes (accepts `#RGB`, `#RGBA`, `#RRGGBB`, `#RRGGBBAA`, `rgb(...)`, `rgba(...)`):
`paper`, `text`, `muted`, `headingText`, `boldText`, `accent`, `tableHeader`, `tableHeaderText`, `tableLine`, `tableStripe`, `highlight`, `highlights`, `textColors`, `cellFills`, `codeFill`, `codeBorder`, `codeText`, `inlineCodeFill`, `inlineCodeText`, `inlineTexFill`, `texBlockFill`, `quoteBar`.

```json
{
  "boldWeight": 600,
  "headingWeight": 600,
  "tableAlign": "left",
  "light": {
    "paper": "#FAF8F4",
    "accent": "#C93B2B"
  },
  "dark": {
    "paper": "#16161A",
    "accent": "#E85645"
  }
}
```

---

## Pure-Go Exports (PDF, HTML, DOCX)

Available from the **More (`···`) → Export** submenu or Command Palette (`Ctrl+P` → `>`):

| Format | Engine | Output Highlights |
| --- | --- | --- |
| **Vector PDF** (`Ctrl+Shift+E`) | `internal/pdf` | A4 vector pages with embedded Unicode & KaTeX Type 3 glyph subsets, hierarchical PDF outline bookmarks, clickable internal/external links, and embedded raster/SVG images. |
| **Standalone HTML** | `internal/editor/htmlexport.go` | Single self-contained HTML5 file pairing NonSenseLit's Bungaku (light) and Midnight (dark) CSS via `prefers-color-scheme: dark`, plus inline SVG Mermaid diagrams and highlighted code. |
| **Word (`.docx`)** | `internal/docx` | Standard OOXML document with heading styles, formatted runs, tables, embedded images, and native OMML math (with PNG fallback where needed). |

---

## Keyboard Shortcuts Reference

On macOS, replace `Ctrl` with `Cmd` (`⌘`). Every shortcut below can be customized in **Settings → Shortcuts** or via the `"keys"` map in `prefs.json` (set a key to `"none"` to unbind).

### Window, File & Navigation

| Command | Default Shortcut |
| --- | --- |
| New Document | `Ctrl+N` |
| New Window | `Ctrl+Shift+N` |
| Open Document… | `Ctrl+O` |
| Save | `Ctrl+S` |
| Save As… | `Ctrl+Shift+S` |
| Close Window | `Ctrl+W` |
| Reload (disk file & remote images/badges) | `Ctrl+R` |
| Quick Switcher / Command Palette | `Ctrl+P` / `Ctrl+K` |
| Search & Replace in Folder | `Ctrl+Shift+F` |
| Navigate Back | `Alt+Left` / `Ctrl+[` |
| Navigate Forward | `Alt+Right` / `Ctrl+]` |
| Export PDF | `Ctrl+Shift+E` |
| Settings | `Ctrl+,` |

### View & Layout

| Command | Default Shortcut |
| --- | --- |
| Toggle Outline Sidebar | `Ctrl+Shift+L` / `Ctrl+\` |
| Toggle Source Mode | `Ctrl+/` |
| Toggle Split Live Preview | `Ctrl+Alt+/` / `Ctrl+Shift+\` |
| Focus Mode | `F8` / `Ctrl+Shift+Enter` |
| Typewriter Mode | `F9` |
| Show / Hide Status Bar | `Ctrl+Alt+B` |
| Toggle Full Width | `Ctrl+Alt+P` |
| Zoom In | `Ctrl+=` (`Cmd+=` / `Cmd+Shift+=` on macOS) |
| Zoom Out | `Ctrl+-` |
| Reset Zoom (`100%`) | `Ctrl+0` |

### Editing & Formatting

| Command | Default Shortcut |
| --- | --- |
| Bold | `Ctrl+B` |
| Italic | `Ctrl+I` |
| Underline | `Ctrl+U` |
| Strikethrough | `Ctrl+Shift+X` |
| Inline Code | `Ctrl+E` |
| Clear Formatting | `Ctrl+Shift+\` *(rebindable)* |
| Copy as Plain Text | `Ctrl+Shift+C` |
| Paragraph (`H0`) | `Ctrl+Alt+0` |
| Heading 1–6 | `Ctrl+1` – `Ctrl+6` |
| Find in Document | `Ctrl+F` |
| Find & Replace in Document | `Ctrl+Shift+H` |
| New Paragraph Below | `Ctrl+Enter` |
| Move Line / Block Up | `Alt+Up` |
| Move Line / Block Down | `Alt+Down` |

---

## Data Paths & Troubleshooting

### Configuration & Cache Locations

NonSenseLit never writes inside your project folders. All app files live under `ConfigDir`:

| OS | Default `ConfigDir` |
| --- | --- |
| **Windows** | `%APPDATA%\NonSenseLit` |
| **macOS** | `~/Library/Application Support/NonSenseLit` |
| **Linux** | `${XDG_CONFIG_HOME:-~/.config}/NonSenseLit` |

Files inside `ConfigDir`:
- `prefs.json` — Preferences, themes, dual image policy, recent files/projects, and per-project UI sessions (written atomically via `internal/fsutil`).
- `style.json` — Optional custom typography and color overrides.
- `cache/` — Disk-backed incremental search index cache, cached remote images, and temporary untitled draft images.
- `crash.log` — Automatic panic and fatal startup log (capped at `1 MiB`, falls back to system temp dir if `ConfigDir` is unwritable).

### Common Questions

- **Why isn't there a file tree in the sidebar?**
  NonSenseLit intentionally keeps the left spine dedicated solely to the live document **Outline** so writing stays distraction-free. Use the clickable centered title-bar switcher, `Ctrl+P` quick switcher (fuzzy + Pinyin), or `Ctrl+Shift+F` folder search to jump between notes in the same folder.
- **How do I edit YAML frontmatter?**
  Press `Ctrl+/` (or `Ctrl+Alt+/` for Split view) to edit the leading `--- ... ---` block directly in Source mode. In WYSIWYG mode, existing frontmatter is preserved silently and losslessly on every save.
- **How do I test a clean configuration without touching my daily settings?**
  Launch with `NONSENSELIT_HOME=/path/to/temp-dir`. This isolates `prefs.json`, `style.json`, caches, and also skips the primary single-instance lock.

---

[Technical Architecture →](ARCHITECTURE.md) · [Development & Build →](DEVELOPMENT.md) · [Back to Home](../README.md)
