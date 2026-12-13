# NonSenseLit

A native, Typora-style, single-project-folder Markdown editor written in pure Go with [MyGo](https://github.com/egoist/mygo) Native UI — zero HTML, JavaScript, WebView, Electron, or cgo.

Inspired by Eve's song *Nonsense Bungaku* (ナンセンス文学): monochrome paper-ink Zine aesthetics, sharp typographic restraint, and calm, distraction-free writing directly on standard `.md` files.

## Highlights

- **Pure Native & Fast (`CGO_ENABLED=0`)**: Custom structured document model (`internal/document`) and native GPU-rendered WYSIWYG editor (`internal/editor`) with instant Markdown compilation, untouched-block fidelity (`ImportSource`), and `Ctrl+/` live synced Markdown source mode.
- **Headerless Pure-Paper Canvas**: Writing begins directly on clean paper with zero Notion-style icon, cover, or metadata hover chrome. Existing YAML frontmatter (`--- ... ---`) in external `.md` files is preserved passively and losslessly on save and remains editable in `Ctrl+/` source mode.
- **Outline-Only Sidebar & Invisible Project Context**: Collapsible left sidebar (`Ctrl+Shift+L`) dedicated solely to the live document **Outline** (active heading tracking, click-to-jump, section drag reorder) with no file-tree or folder-management clutter. The single project folder acts as an effortless writing context via the clickable title-bar note switcher, `Ctrl+P` quick switcher (fuzzy + pinyin), and `Ctrl+Shift+F` project-wide search & replace — alongside a full-bleed centered canvas, minimal bottom status bar (auto-hidden in focus mode), and four Zine themes (`Bungaku`, `Midnight`, `Sepia`, `Mono`) plus `style.json` customization.
- **Zero Folder Pollution**: Open a single project folder, a standalone `.md` file, or an untitled buffer. NonSenseLit never writes hidden metadata folders into your project; preferences, recent projects, and sessions live exclusively in your OS config directory (`UserConfigDir/NonSenseLit`).
- **Standard Markdown Relative Links**: Click `[text](./other.md)` or `[text](./other.md#heading)` to navigate within the project with `Alt+Left`/`Alt+Right` history, `](` path completion, and automatic relative-link updates when notes are renamed or moved.
- **Dual Image Management Policy**:
  - `in-place`: Reference project-internal images via relative paths without copying (auto-copying external images into assets when enabled, and rebasing relative paths when `.md` files move without touching your original image files).
  - `assets`: Copy inserted images into `./assets`, `${filename}.assets`, or project-root `/assets`.
- **Rich Native Authoring & Zero-Dependency Exports**: Hand-drawn text annotations, native LaTeX math with embedded KaTeX fonts, native Mermaid diagrams, tables, 17-language syntax-highlighted code blocks, footnotes, GitHub Alerts, and pure-Go export to vector PDF, standalone HTML, and DOCX.

## Running from Source

Requires Go 1.27+ (`CGO_ENABLED=0`):

```sh
CGO_ENABLED=0 go run ./cmd/nonsenselit
```

To run with an isolated config directory during development:

```sh
NONSENSELIT_HOME=/tmp/nonsenselit-dev CGO_ENABLED=0 go run ./cmd/nonsenselit
```

## Testing & Verification

```sh
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go vet ./...
```

## License & Attribution

NonSenseLit is licensed under the [MIT License](LICENSE). It builds on the MIT-licensed [ArcMD](https://github.com/Ciao1019/ArcMD) editor foundation and includes third-party attributions and font licenses (including SIL OFL 1.1 for KaTeX math fonts) in [`third_party/README.md`](third_party/README.md).
