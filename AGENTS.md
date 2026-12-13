# AGENTS.md

NonSenseLit is a pure-Go (`CGO_ENABLED=0`), native, Typora-style single-project-folder Markdown editor built with [MyGo](https://github.com/egoist/mygo) Native UI — no HTML, JavaScript, WebView, or Electron.

This file defines shared repository conventions for AI coding agents and human contributors; `CLAUDE.md` references this file.

## Tech Stack & Invariants

- **Go**: 1.27+ (`CGO_ENABLED=0` mandatory across all packages and platforms).
- **UI**: `github.com/egoist/mygo` (`mygo`, `ui`, `ui.ShapeRichText`, `ui.TextInputClient`). Always inspect the pinned MyGo source/docs (`go doc github.com/egoist/mygo/ui <Name>`) instead of guessing APIs.
- **Editor**: Custom WYSIWYG Markdown engine in `internal/document` + `internal/editor` (do not use MyGo's `ui/richtext` or `ui/editor`).
- **Platforms**: Windows, macOS, and Linux must all cross-compile cleanly with `CGO_ENABLED=0`.
- **Zero Project Pollution**: Never create hidden metadata directories inside user project folders. All app state (`prefs.json`, `style.json`, caches) lives under `UserConfigDir/NonSenseLit` (overridable via `NONSENSELIT_HOME`).
- **Domain Isolation**: Non-UI domain packages (`document`, `vault`, `search`, `prefs`, `fuzzy`, `pinyin`, `fsutil`, `tex`, `mermaid`, `pdf`, `docx`, `i18n`) must never import `mygo` or `mygo/ui`.
- **License & OFL Compliance**: Preserve MIT attribution for ArcMD and NonSenseLit in `LICENSE`, and retain `third_party/` notices (`katex/OFL.txt` + `katex/LICENSE`, `textus/LICENSE`, `opensourceui/LICENSE`) bundled via `mygo.json`.

## Verification Commands

Always run with `CGO_ENABLED=0`:

- Format check: `./tools/gofmt --check .` (format with `./tools/gofmt -w <files>`)
- Vet & test: `CGO_ENABLED=0 go vet ./...` and `CGO_ENABLED=0 go test ./...`
- Cross-compilation: `CGO_ENABLED=0 GOOS=linux go build ./...` and `CGO_ENABLED=0 GOOS=windows go build ./...`
- UI testing: Use `ui.NewTester` without sleeping; advance timers via `Tester.Advance`.
