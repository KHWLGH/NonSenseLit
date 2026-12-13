# NonSenseLit Architecture

NonSenseLit is a single pure-Go binary (`CGO_ENABLED=0`) rendered natively via [MyGo](https://github.com/egoist/mygo) (`package ui`) with no webview or JavaScript runtime.

## Package Layout

```text
cmd/nonsenselit/      Desktop entrypoint, single-instance lock, CLI file/folder forwarding, NONSENSELIT_HOME
internal/app/         Typora-style UI shell (chrome, clickable title-bar note switcher, Outline-only sidebar, document/source mode, images, links, export, settings)
internal/document/    Structured document model, editing transactions, undo stack (no UI imports)
internal/editor/      Headerless WYSIWYG Markdown editor, UTF-16 IME protocol, lossless Markdown + passive YAML frontmatter interchange, hand-drawn annotations, HTML/PDF/DOCX bridges
internal/vault/       Markdown-only (.md/.markdown/.mdx) project tree, file CRUD, safe symlink boundary, relative-link & assets helpers
internal/search/      Incremental mtime full-text index, disk-backed cache, live unsaved overlay, line-level search
internal/prefs/       prefs.json (themes, dual image policy, recent projects & per-project sessions) + style.json parser (UserConfigDir only)
internal/fuzzy/       Fuzzy command & quick-file matcher (with Chinese pinyin support via internal/pinyin)
internal/pinyin/      Hanzi-to-pinyin & initial lookup table
internal/fsutil/      Atomic file writes and missing-file helpers
internal/tex/         Pure-Go TeX math layout engine (paired with embedded KaTeX OFL fonts in internal/editor/fonts/)
internal/mermaid/     Pure-Go Mermaid diagram layout (flowchart / sequenceDiagram)
internal/pdf/         Pure-Go vector PDF writer (Type 3 glyph subsets, outlines, links, images)
internal/docx/        Pure-Go DOCX writer (paragraphs, styles, tables, OMML/PNG math, embedded images)
internal/i18n/        UI localization tables (zh-Hans, zh-Hant, en)
internal/uimenu/      Shared menu highlight styling
```

## Design Invariants

- **Domain/UI Boundary**: Domain packages (`document`, `vault`, `search`, `prefs`, `fuzzy`, `pinyin`, `fsutil`, `tex`, `mermaid`, `pdf`, `docx`, `i18n`) never import `mygo` or `mygo/ui`, keeping them fast to test without a window.
- **Headerless Pure-Paper Canvas**: The WYSIWYG canvas starts directly at the document body with no Notion-style icon, cover, or frontmatter card chrome. Existing `--- ... ---` YAML frontmatter in external `.md` files is parsed and preserved passively without loss, and can be edited in `Ctrl+/` source mode.
- **Outline-Only Sidebar & Invisible Project Context**: The collapsible left sidebar displays only the active document's heading Outline (no file tree or folder management UI). The open project folder provides seamless background context for the clickable title-bar note switcher, `Ctrl+P` quick switcher, `Ctrl+Shift+F` project search & replace, relative Markdown links, and dual-mode image management.
- **Zero Project Folder Pollution**: NonSenseLit never creates `.nonsenselit` or `.arcmd` folders inside a user's project directory. All configuration, search caches, recent projects, and per-project UI sessions live in `UserConfigDir/NonSenseLit` (overridable with `NONSENSELIT_HOME`).
- **Standard Markdown First**: Only `.md`, `.markdown`, and `.mdx` files are listed as project documents. Links use standard relative Markdown paths (`[text](./other.md#heading)`), and images follow the user's dual policy (`in-place` vs `assets`).
- **Cross-Platform Pure Go**: Every package must compile cleanly with `CGO_ENABLED=0` across macOS, Windows, and Linux.
