**English** | [简体中文](zh-CN.md)

# Unreleased

Active pre-release draft for the upcoming initial `0.1.0` release of **NonSenseLit** — a pure-Go (`CGO_ENABLED=0`), native, Typora-style Markdown editor built with [MyGo](https://github.com/egoist/mygo) Native UI on top of the MIT-licensed [ArcMD](https://github.com/Ciao1019/ArcMD) foundation.

## Added

### Editorial Shell, Multi-Window & View Modes

- **Typora-style pure-paper rewrite & book-spine shell**: Rebuilt the application into **NonSenseLit** with a crisp monochrome paper-and-ink aesthetic accented by cobalt blue (2 light + 2 dark themes: `Bungaku`, `Midnight`, `Newsprint`, and `Graphite`, with pair-remembering top-bar Light/Dark crossfade toggle), a minimal geometric `N` app icon & matching About emblem, a centered running title with clickable note switcher, restrained motion curves, and a quiet folio status bar ([User Guide](../../docs/GUIDE.md#workspace-chrome-and-view-modes)).
- **Coordinated multi-window & in-memory untitled drafts**: Added single-process multi-window coordination (`Manager` in `internal/app/manager.go`) with Typora-style in-memory untitled drafts, automatic window deduplication when opening already-open files, seamless reuse of clean empty untitled windows, live cross-window sync for preferences/themes/language/`style.json`, and `--new-window` / `--new-process` launch flags ([User Guide](../../docs/GUIDE.md#launch-modes-cli-arguments--multi-window-coordination)).
- **Quick split-mode switching & pane controls**: Added one-click WYSIWYG / Source (`Ctrl+/`) / Split Live Preview (`Ctrl+Alt+/` or `Ctrl+Shift+\`) status-bar controls, a draggable split divider (`25%`–`75%`), **Swap Split Panes**, and bidirectional scroll/anchor synchronization via `MarkdownSourceMap`.
- **Integrated Settings & About colophon with Star button and Software Updates**: Unified configuration into five tabs (**General**, **Appearance**, **Images**, **Shortcuts**, and **About** featuring a dedicated **Star on GitHub** button, an integrated **Software Updates** card supporting MyGo signed `bsdiff` delta auto-updates with crash rollback plus a pure-Go GitHub Releases fallback in `internal/updatecheck`, inline release notes, download progress/cancel, skip/restore version, automatic launch checks, Beta prerelease toggle, and complete clickable open-source acknowledgments with SIL OFL 1.1 notices), plus live `style.json` hot-reload overrides ([User Guide](../../docs/GUIDE.md#themes-stylejson--settings)).

### Links, Dual Image Policy, Authoring & Exports

- **Standard Markdown relative links & folder navigation**: Replaced proprietary wikilinks with standard relative links (`[text](./other.md#heading)`), `](` fuzzy + Pinyin path completion, automatic relative-link updates on document rename/move, `Alt+Left`/`Alt+Right` navigation history, `Ctrl+P`/`Ctrl+K` quick switcher & command palette (including open windows), and `Ctrl+Shift+F` folder-wide search & replace.
- **Dual image management policy & floating editorial lightbox**: Introduced configurable `in-place` (direct relative references with optional external image auto-copy and move-time path rebasing) and `assets` (`./assets`, `${name}.assets`, `/assets` with SHA-256 deduplication) policies, untitled-draft image staging migration, and an overhauled theme-matched floating editorial lightbox (`5%`–`800%` zoom, drag pan, crisp SVG rendering) ([User Guide](../../docs/GUIDE.md#dual-image-management-policy--floating-lightbox)).
- **External-edit protection & pure-Go three-way merge**: Added pre-write SHA-256 compare-and-swap (CAS) protection, pure-Go line-level Myers/diff3 auto-merging (`internal/merge`) for non-overlapping concurrent edits, and a per-hunk **Compare & Merge** modal supporting four resolution choices with pre-apply disk re-verification ([Architecture](../../docs/ARCHITECTURE.md#external-edit-protection--three-way-merge-pipeline)).
- **Pure-Go authoring & zero-dependency exports**: Retained and integrated native LaTeX math (with six embedded KaTeX OFL fonts), native Mermaid diagrams (`flowchart`/`graph` with subgraphs, `sequenceDiagram`, `stateDiagram-v2`, `timeline`, `xychart-beta`), 20+ language syntax-highlighted code blocks, 12 hand-drawn text annotations, and pure-Go vector PDF, standalone adaptive light/dark HTML5, and Word `.docx` exports.

### Documentation, Packaging & Changelog System

- **Structured bilingual documentation & changelog architecture**: Reorganized repository documentation into bilingual landing pages ([`README.md`](../../README.md) · [`README.zh-CN.md`](../../README.zh-CN.md)), split technical guides ([User Guide](../../docs/GUIDE.md), [Architecture](../../docs/ARCHITECTURE.md), [Development & Build](../../docs/DEVELOPMENT.md) and their `zh-CN` mirrors), headless showcase snapshots (`docs/images/`), and the single-index [`CHANGELOG.md`](../../CHANGELOG.md) + `changelog/<version>/{en-US,zh-CN}.md` workflow.
- **Dedicated `packaging/` directory**: Added [`packaging/package.ps1`](../../packaging/package.ps1) (wrapping MyGo's native packager via `tools/ci` with NSIS 3.13 installer, portable ZIP, and `-SkipInstaller` option), [`packaging/release-notes.ps1`](../../packaging/release-notes.ps1), and multi-file Winget NSIS manifest templates under [`packaging/winget/`](../../packaging/winget/NonSenseLit.NonSenseLit.yaml).

## Changed

- **Headerless pure-paper canvas**: Removed Notion-style page header chrome (cover, icon, and property cards); existing external YAML frontmatter (`--- ... ---`) is preserved passively and losslessly on save and remains directly editable in Source mode.
- **Outline-only left book spine**: Dedicated the collapsible left sidebar strictly to the live document **Outline** (active tracking, click-to-jump, section drag reorder), replacing sidebar file-tree clutter with document-first opening and invisible folder context.
- **Zero project folder pollution**: Moved all persistent preferences (`prefs.json`), custom palettes (`style.json`), search caches, remote image caches, and crash logs strictly under `UserConfigDir/NonSenseLit` (overridable via `NONSENSELIT_HOME`).

## Fixed

- **Zero-jitter sidebar open/close transitions**: Eliminated layout jitter and horizontal scrollbar flicker during sidebar animation via live zero-lag horizontal centering in editor paint, `s.Width(s.Fill)`, dedicated `sidebarRev` signal isolation with `Resizing` mode, deferred session persistence, stationary top-left controls, and restored Outline jump accuracy; removed the redundant footer sidebar toggle.
- **Images inside Markdown & HTML tables**: Fixed lightbox opening (double-click, hover zoom badge, read-only single-click, and right-click menu with scrolled origin), table image column width estimation, cache invalidation, `EvictBitmaps` recovery, and inline Obsidian image embeds.
- **Side-by-side multi-image rows**: Added `InlineImage.WidthPercent`, horizontal fitting for pure multi-image rows (equal-height justified photos and proportional explicit-width rows while keeping small badges wrapping), and HTML flex/grid/div image container support.
- **Real-world Markdown, Mermaid & source-mode polish**: Fixed real-world Markdown and Mermaid rendering edge cases, subscript inline-code clipping, source-mode gutter and scrollbar alignment, and untracked reactive signal reads in `internal/editor`.

## Performance & Maintenance

- Upgraded pinned `github.com/egoist/mygo` to `v1.0.0-beta.13` (enabling automatic failed-update crash rollback, skipped-version aggregated release notes, and hybrid post-quantum signature support), wired `MYGO_UPDATER_PRIVATE_KEY*` / `GH_TOKEN` in [`.github/workflows/build.yml`](../../.github/workflows/build.yml), and added automatic `dist/CHANGELOG.updates.md` synthesis in [`tools/ci/main.go`](../../tools/ci/main.go).
- Added comprehensive regression tests across `internal/merge` (Myers/diff3 merge and conflict hunks), `internal/updatecheck` (SemVer & GitHub Releases fallback), `internal/editor` (untracked signal reads, table images, side-by-side multi-image layout, real-world rendering), and `internal/app` (multi-window coordination, split switching, CAS/conflict modal, zero-jitter sidebar transitions, About Star & dual-track update flows, and deterministic headless visual snapshots via `ui.NewTester`).
- Configured pure-Go (`CGO_ENABLED=0`) CI checks, version validation (`tools/ci version`), and 5-target native packaging (`darwin/amd64`, `darwin/arm64`, `windows/amd64`, `linux/amd64`, `linux/arm64`) in [`.github/workflows/build.yml`](../../.github/workflows/build.yml).
