# AGENTS.md

NonSenseLit is a pure-Go (`CGO_ENABLED=0`), native, Typora-style single-project-folder Markdown editor built with [MyGo](https://github.com/egoist/mygo) Native UI — no HTML, JavaScript, WebView, or Electron.

This file defines shared repository conventions for AI coding agents and human contributors; `CLAUDE.md` references this file.

## Tech Stack & Invariants

- **Go**: 1.27+ (`CGO_ENABLED=0` mandatory across all packages and platforms).
- **UI**: `github.com/egoist/mygo` (`mygo`, `ui`, `ui.ShapeRichText`, `ui.TextInputClient`). Always inspect the pinned MyGo source/docs (`go doc github.com/egoist/mygo/ui <Name>`) instead of guessing APIs.
- **Editor**: Custom WYSIWYG Markdown engine in `internal/document` + `internal/editor` (do not use MyGo's `ui/richtext` or `ui/editor`).
- **Platforms**: Windows, macOS, and Linux must all cross-compile cleanly with `CGO_ENABLED=0`.
- **Zero Project Pollution**: Never create hidden metadata directories inside user project folders. All app state (`prefs.json`, `style.json`, caches) lives under `UserConfigDir/NonSenseLit` (overridable via `NONSENSELIT_HOME`).
- **Domain Isolation**: Non-UI domain packages (`document`, `vault`, `search`, `prefs`, `merge`, `fuzzy`, `pinyin`, `fsutil`, `imagecodec`, `tex`, `mermaid`, `pdf`, `docx`, `i18n`, `updatecheck`) must never import `mygo` or `mygo/ui`.
- **License & OFL Compliance**: Preserve MIT attribution for ArcMD and NonSenseLit in `LICENSE`, and retain `third_party/` notices (`katex/OFL.txt` + `katex/LICENSE`, `textus/LICENSE`, `opensourceui/LICENSE`) bundled via `mygo.json`.

## Documentation & Changelog Maintenance

- **Docs Entry Points**: [`docs/GUIDE.md`](docs/GUIDE.md) / [`docs/GUIDE.zh-CN.md`](docs/GUIDE.zh-CN.md) (usage, shortcuts, settings), [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) / [`docs/ARCHITECTURE.zh-CN.md`](docs/ARCHITECTURE.zh-CN.md) (packages, invariants, merge/render pipelines), [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) / [`docs/DEVELOPMENT.zh-CN.md`](docs/DEVELOPMENT.zh-CN.md) (build, snapshots, CI, release workflow), [`packaging/README.md`](packaging/README.md) (MyGo native packaging wrapper, Winget NSIS manifests, release-notes generator), and [`CHANGELOG.md`](CHANGELOG.md).
- **Bilingual Sync**: When behavior, shortcuts, settings, storage contracts, or build flows change, update both English and Simplified Chinese docs (`README.md` / `README.zh-CN.md`, `docs/*`) and append to both [`changelog/unreleased/en-US.md`](changelog/unreleased/en-US.md) and [`changelog/unreleased/zh-CN.md`](changelog/unreleased/zh-CN.md) under `Added`/`新增`, `Changed`/`变更`, `Fixed`/`修复`, `Performance & Maintenance`/`性能与维护`.
- **Release Discipline**: Ordinary feature work and documentation edits do **not** bump versions (`mygo.json` / `internal/app/app.go`), archive changelog drafts into `changelog/<version>/`, or create Git tags unless explicitly asked to prepare a release.

## Verification Commands

Always run with `CGO_ENABLED=0`:

- Format check: `./tools/gofmt --check .` (format with `./tools/gofmt -w <files>`)
- Version check: `CGO_ENABLED=0 go run ./tools/ci version`
- Vet & test: `CGO_ENABLED=0 go vet ./...` and `CGO_ENABLED=0 go test ./...`
- Cross-compilation: `CGO_ENABLED=0 GOOS=linux go build ./...` and `CGO_ENABLED=0 GOOS=windows go build ./...`
- UI testing: Use `ui.NewTester` without sleeping; advance timers via `Tester.Advance`.
