← Back to [README](../README.md) · **English** | [简体中文](DEVELOPMENT.zh-CN.md)

# Development & Build Guide

This guide is for contributors building, testing, visually verifying, packaging, and releasing NonSenseLit.

## Table of Contents

- [Prerequisites](#prerequisites)
- [Running & Hot-Reload Development](#running--hot-reload-development)
- [Quality Checks & Verification Gates](#quality-checks--verification-gates)
- [Testing Strategy & Headless Visual Snapshots](#testing-strategy--headless-visual-snapshots)
- [Packaging & CI/CD Pipeline](#packaging--cicd-pipeline)
- [Commit & Contribution Conventions](#commit--contribution-conventions)
- [Versioning & Changelog Workflow](#versioning--changelog-workflow)
- [Third-Party Notices & OFL Compliance](#third-party-notices--ofl-compliance)

---

## Prerequisites

| Requirement | Version / Rule | Notes |
| --- | --- | --- |
| **Go Toolchain** | Go 1.27+ (`go.mod` pins `go 1.27.3`) | Mandatory `CGO_ENABLED=0` across all packages and platforms — no GCC, Clang, or MSVC required. |
| **MyGo API Lookup** | Pinned in `go.mod` (`v1.0.0-beta.13`) | Always inspect pinned APIs with `go doc github.com/egoist/mygo/ui <Symbol>` instead of guessing. |
| **Supported Targets** | macOS (`amd64`, `arm64`), Windows (`amd64`), Linux (`amd64`, `arm64`) | `windows/386` is intentionally not packaged because the pinned MyGo revision selects its unsupported stub backend for `windows/386`. |

---

## Running & Hot-Reload Development

### Direct Run

```sh
# macOS / Linux
CGO_ENABLED=0 go run ./cmd/nonsenselit

# Isolated development profile (keeps personal prefs.json and caches untouched)
NONSENSELIT_HOME=/tmp/nonsenselit-dev CGO_ENABLED=0 go run ./cmd/nonsenselit
```

```powershell
# Windows PowerShell
$env:CGO_ENABLED = "0"
$env:NONSENSELIT_HOME = "$env:TEMP\nonsenselit-dev"
go run ./cmd/nonsenselit
```

### Hot-Reload Runner (`tools/dev`)

`tools/dev` invokes the pinned `mygo dev` CLI with `CGO_ENABLED=0` and automatically isolates data inside `.mygo/data` (unless `NONSENSELIT_HOME` is already set):

```sh
go run ./tools/dev
```

---

## Quality Checks & Verification Gates

Always run verification with `CGO_ENABLED=0`. These commands match [`.github/workflows/build.yml`](../.github/workflows/build.yml) and [`AGENTS.md`](../AGENTS.md):

```sh
# 1. Toolchain-pinned formatting check (format with: ./tools/gofmt -w <files>)
./tools/gofmt --check .

# 2. Verify mygo.json version matches internal/app.Version (and v* tag in CI)
CGO_ENABLED=0 go run ./tools/ci version

# 3. Static analysis & full unit/UI test suite
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go test -timeout 15m ./...

# 4. Cross-compilation check across platforms
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build ./...
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
```

On Windows PowerShell (where POSIX `sh` may not be default for `./tools/gofmt`):

```powershell
$env:CGO_ENABLED = "0"
gofmt -l .                    # Ensure empty output (or run via Git Bash: sh ./tools/gofmt --check .)
go run ./tools/ci version
go vet ./...
go test ./...
$env:GOOS = "linux";   $env:GOARCH = "amd64"; go build ./...
$env:GOOS = "windows"; $env:GOARCH = "amd64"; go build ./...
$env:GOOS = "darwin";  $env:GOARCH = "arm64"; go build ./...
Remove-Item Env:GOOS, Env:GOARCH
```

### Optional Pre-Commit Hook & Workflow Linting

- Enable the bundled pre-commit formatting hook: `git config core.hooksPath .githooks` (runs `./tools/gofmt --check .` on staged Go files).
- Validate GitHub Actions workflow syntax: `go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7 -color`.

---

## Testing Strategy & Headless Visual Snapshots

### Deterministic Automated Tests

- **Pure-Domain Tests**: Packages under `internal/{document,vault,search,prefs,merge,fuzzy,pinyin,fsutil,imagecodec,tex,mermaid,pdf,docx,i18n,updatecheck}` run without creating any window or GPU context.
- **Deterministic UI Tests**: Tests in `internal/app` and `internal/editor` use `ui.NewTester` — never `time.Sleep`; always advance animations, debounce timers, and transitions via `Tester.Advance(...)`.

### Exporting Visual Showcase Snapshots

The screenshots in [`docs/images/`](images/) are rendered headlessly via [`TestVisualSnapshotsBungakuAndMidnight`](../internal/app/snapshot_test.go). During regular `go test ./...`, `NONSENSELIT_SNAPSHOT_DIR` is unset so the test validates non-blank rendering and zero folder pollution without writing PNGs.

To regenerate all six showcase PNGs (`nonsenselit-bungaku-light.png`, `nonsenselit-midnight-dark.png`, `nonsenselit-split-preview.png`, `nonsenselit-settings-appearance.png`, `nonsenselit-settings-about-zh.png`, `nonsenselit-settings-about-dark-en.png`):

```powershell
$env:CGO_ENABLED = "0"
$env:NONSENSELIT_SNAPSHOT_DIR = (Join-Path (Get-Location).Path "docs\images")
go test -v -count=1 -run "^TestVisualSnapshotsBungakuAndMidnight$" ./internal/app
Remove-Item Env:NONSENSELIT_SNAPSHOT_DIR
```

```sh
CGO_ENABLED=0 NONSENSELIT_SNAPSHOT_DIR="$PWD/docs/images" \
  go test -v -count=1 -run '^TestVisualSnapshotsBungakuAndMidnight$' ./internal/app
```

### Manual Desktop Verification Checklist

Automated tests cover logic, layout invariants, and headless frames; visually verify on a live desktop before major releases:

- Native OS titlebar chrome, maximize/snap behavior, and HiDPI scaling across macOS, Windows, and Linux.
- CJK IME composition (Pinyin / Japanese / Korean) inside WYSIWYG, tables, code blocks, source mode, and while external file edits arrive.
- Native file associations (`.md`, `.markdown`, `.mdx`), drag-and-drop from OS file managers, and second-instance window forwarding.
- Lightbox zoom/pan smoothness and external-edit conflict resolution alongside another editor or Git checkout.

---

## Packaging & CI/CD Pipeline

Packaging assets are organized across [`mygo.json`](../mygo.json), [`packaging/`](../packaging/README.md), and [`tools/ci`](../tools/ci/main.go):

### Local Packaging (`packaging/`)

[`packaging/`](../packaging/README.md) wraps MyGo's native packager (`tools/ci build`, which uses MyGo's built-in NSIS 3.13 installer on Windows), syncs multi-file Winget manifests (`InstallerType: nullsoft`, `Scope: user`), and generates bilingual GitHub Release notes (all outputs write into gitignored `dist/`):

```powershell
# Native Windows x64 build via MyGo + tools/ci
# (produces NSIS installer, portable ZIP, SHA256SUMS, and synced dist/release/winget/*.yaml)
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1

# Fast local Windows portable ZIP only (mygo build -skip-installer)
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1 -SkipInstaller

# Build any other CI target via MyGo native packagers
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1 -Platform linux/amd64

# Generate bilingual release notes into dist/release/release-notes.md
powershell -ExecutionPolicy Bypass -File .\packaging\release-notes.ps1 -Version unreleased
```

### Multi-Platform CI Packaging (`tools/ci`)

`tools/ci` validates that the target has a real MyGo native backend (refusing `mygo/internal/unsupported`), builds via MyGo's packager, collects release artifacts into `dist/release/`, and writes LF-terminated `SHA256SUMS-<target>.txt`:

```sh
CGO_ENABLED=0 go run ./tools/ci build darwin/arm64
CGO_ENABLED=0 go run ./tools/ci build darwin/amd64
CGO_ENABLED=0 go run ./tools/ci build windows/amd64
CGO_ENABLED=0 go run ./tools/ci build linux/amd64
CGO_ENABLED=0 go run ./tools/ci build linux/arm64
```

| Target | Release Artifacts Collected |
| --- | --- |
| `darwin/amd64`, `darwin/arm64` | `nonsenselit-<version>-<arch>.dmg` |
| `windows/amd64` | `nonsenselit-setup-<version>-amd64.exe`, portable `nonsenselit-<version>-windows-amd64.zip` |
| `linux/amd64` | `nonsenselit_<version>_amd64.deb`, `nonsenselit-<version>-linux-amd64.tar.gz`, Arch `nonsenselit-*.pkg.tar.zst` (built in isolated `archlinux:base-devel` container in CI) |
| `linux/arm64` | `nonsenselit_<version>_arm64.deb`, `nonsenselit-<version>-linux-arm64.tar.gz` |

In [`.github/workflows/build.yml`](../.github/workflows/build.yml), pushing a `v*` tag triggers:
1. `check` job (`go mod verify`, `tools/ci version`, `tools/gofmt --check`, `go vet`, `go test`, `actionlint`).
2. 5-target `package` matrix (plus Linux case-sensitive `internal/vault` test and Windows full test run).
3. `release` job that verifies all five `SHA256SUMS-*.txt` manifests, merges them into `SHA256SUMS.txt`, uploads to a draft GitHub Release, and publishes only after every upload succeeds.

### Enabling Signed Delta Auto-Updates (`mygo keygen`)

Without a signing key configured in [`mygo.json`](../mygo.json), the app automatically falls back to checking GitHub Releases via `internal/updatecheck` and opening the download page. To enable MyGo's signed in-app delta updates, automatic crash rollback, and multi-version aggregated release notes:

1. Generate an update key pair once on a trusted machine (never commit the private key):
   ```sh
   CGO_ENABLED=0 go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 keygen
   # Optional post-quantum hybrid key (e.g. ML-DSA-65):
   # CGO_ENABLED=0 go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 keygen -algorithm ml-dsa-65
   ```
2. Add the public key and changelog bridge to [`mygo.json`](../mygo.json):
   ```json
   "updates": {
     "publicKey": "<contents of mygo-update.pub>",
     "github": "KHWLGH/NonSenseLit",
     "changelog": "dist/CHANGELOG.updates.md",
     "deltas": 3
   }
   ```
   `tools/ci build` automatically synthesizes `dist/CHANGELOG.updates.md` from `changelog/<version>/en-US.md` (falling back to `changelog/unreleased/en-US.md` for pre-release builds), so `mygo build` embeds full release history without modifying root [`CHANGELOG.md`](../CHANGELOG.md).
3. Store the private key (`mygo-update.key`) in GitHub repository Secrets as `MYGO_UPDATER_PRIVATE_KEY` (and optional `MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65` / `MYGO_UPDATER_PRIVATE_KEY_SLH_DSA_SHA2_128S`). [`.github/workflows/build.yml`](../.github/workflows/build.yml) passes these secrets and `GH_TOKEN` directly to `tools/ci build`, which collects `update-<target>.json`, signed `.tar.gz` archives, and `*.delta` patches automatically.

---

## Commit & Contribution Conventions

- Keep changes focused and preserve the strict **Domain/UI Boundary** (never import `mygo` from pure-domain packages) and **Zero Project Pollution** invariant.
- Run formatting, `go vet`, `go test`, and cross-platform `go build` before submitting changes; never commit temporary profiles or `dist/` artifacts.
- Whenever behavior, shortcuts, settings, storage contracts, or build flows change, update the matching sections in `docs/` (`GUIDE`, `ARCHITECTURE`, `DEVELOPMENT` in both English and `zh-CN`), `README.md` / `README.zh-CN.md`, and `changelog/unreleased/{en-US,zh-CN}.md`.

---

## Versioning & Changelog Workflow

This repository follows a **single-index + per-version bilingual body** changelog architecture:

- Root [`CHANGELOG.md`](../CHANGELOG.md) contains **only the version index** between `<!-- releases:start -->` and `<!-- releases:end -->`.
- Full release notes live under `changelog/<version>/en-US.md` and `changelog/<version>/zh-CN.md`.
- Relative links inside release notes resolve from that file's directory (for example `../../docs/GUIDE.md` or `../../docs/GUIDE.zh-CN.md`).

### Daily Development

- Append user-visible changes and significant architectural boundaries to both [`changelog/unreleased/en-US.md`](../changelog/unreleased/en-US.md) and [`changelog/unreleased/zh-CN.md`](../changelog/unreleased/zh-CN.md), grouped under:
  - `Added` / `新增`
  - `Changed` / `变更`
  - `Fixed` / `修复`
  - `Performance & Maintenance` / `性能与维护`

### Cutting a Release

1. Review and finalize `changelog/unreleased/{en-US,zh-CN}.md`, then archive them to `changelog/<version>/en-US.md` and `changelog/<version>/zh-CN.md` (with language cross-links on line 1 and H1 heading `# <version> - YYYY-MM-DD`).
2. Insert the new `## [<version>] - YYYY-MM-DD` entry directly under `<!-- releases:start -->` in [`CHANGELOG.md`](../CHANGELOG.md), keeping `## [Unreleased]` at the top, and reset both `changelog/unreleased/{en-US,zh-CN}.md` drafts to `# Unreleased`.
3. Synchronize the version string across:
   - [`mygo.json`](../mygo.json) (`"version"`)
   - [`internal/app/app.go`](../internal/app/app.go) (`const Version = "..."`)
   - [`packaging/winget/*.yaml`](../packaging/winget/NonSenseLit.NonSenseLit.yaml) (`PackageVersion`, release URLs)
   - Version badges and links in [`README.md`](../README.md) and [`README.zh-CN.md`](../README.zh-CN.md)
4. Verify with `CGO_ENABLED=0 go run ./tools/ci version`, `./tools/gofmt --check .`, `CGO_ENABLED=0 go vet ./...`, `CGO_ENABLED=0 go test ./...`, cross-compilation builds, and `packaging/release-notes.ps1 -Version <version>` before committing and pushing the `v<version>` tag.

> [!NOTE]
> Ordinary feature work and documentation updates do **not** bump versions, archive changelogs, or create tags — only perform the release archive steps when explicitly preparing a release.

---

## Third-Party Notices & OFL Compliance

- Preserve both NonSenseLit and ArcMD MIT copyright notices in root [`LICENSE`](../LICENSE).
- Retain [`third_party/README.md`](../third_party/README.md) and all bundled license texts (`third_party/katex/OFL.txt`, `third_party/katex/LICENSE`, `third_party/textus/LICENSE`, `third_party/opensourceui/LICENSE`), which are packaged automatically via `"resources": ["LICENSE", "third_party"]` in [`mygo.json`](../mygo.json).
- The six embedded KaTeX TrueType fonts under `internal/editor/fonts/` remain unmodified and carry SIL OFL 1.1 Reserved Font Names; keep their licenses intact in every source and binary distribution.
- When adding or upgrading Go module dependencies in `go.mod`, verify license compatibility and update `third_party/README.md` as well as `openSourceCredits` in [`internal/app/settings.go`](../internal/app/settings.go) when appropriate.

---

[← User Guide](GUIDE.md) · [← Technical Architecture](ARCHITECTURE.md) · [Back to Home](../README.md)
