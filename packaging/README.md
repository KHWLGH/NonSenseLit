# Packaging (`packaging/`)

This directory holds local release packaging wrappers, Winget manifests, and bilingual GitHub release-note tooling for **NonSenseLit**, built directly on **MyGo's native packager** (`mygo.json` + `tools/ci`).

本目录集中维护 **NonSenseLit** 的本地发行打包封装脚本、Winget 多文件清单模板与双语发布说明生成工具，完全沿用 **MyGo 原生打包管线**（`mygo.json` + `tools/ci`）；所有产物输出到已纳入 `.gitignore` 的 `dist/` 目录，不污染源码树。

## Contents / 目录结构

| File / 文件 | Purpose / 用途 |
| --- | --- |
| [`package.ps1`](package.ps1) | One-command local packager: validates `tools/ci version`, runs `go run ./tools/ci build <platform>` (MyGo native NSIS 3.13 on Windows, `.dmg` on macOS, `.deb`/`.tar.gz`/`PKGBUILD` on Linux, plus portable ZIP & `SHA256SUMS-<target>.txt`), and syncs `dist/release/winget/*.yaml` on Windows. Supports `-SkipInstaller` for quick portable-only Windows builds. |
| [`release-notes.ps1`](release-notes.ps1) | Generates bilingual GitHub Release notes (`dist/release/release-notes.md`) from `changelog/<version>/{en-US,zh-CN}.md` (or `unreleased` for local preview), rewriting relative doc links to GitHub blob URLs while leaving inline code untouched. |
| [`winget/`](winget/) | Multi-file Winget manifest templates (`v1.6.0` schema, `InstallerType: nullsoft`, `Scope: user`, `ProductCode: io.github.khwlgh.nonsenselit`) matching MyGo's native NSIS installer. |

## Usage / 常用命令

```powershell
# 1. Native Windows x64 build via MyGo + tools/ci (NSIS 3.13 installer + portable ZIP + SHA256SUMS + synced Winget manifests)
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1

# 2. Fast local Windows portable ZIP only (passes -skip-installer to mygo build, no NSIS download)
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1 -SkipInstaller

# 3. Build any other MyGo CI target (darwin/arm64, darwin/amd64, linux/amd64, linux/arm64)
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1 -Platform linux/amd64

# 4. Preview bilingual release notes from changelog/unreleased/ (or a released version like 0.1.0)
powershell -ExecutionPolicy Bypass -File .\packaging\release-notes.ps1 -Version unreleased
```

> Full CI packaging (`darwin/amd64`, `darwin/arm64`, `windows/amd64`, `linux/amd64`, `linux/arm64`, plus Arch Linux `.pkg.tar.zst`) runs via [`mygo.json`](../mygo.json), [`tools/ci`](../tools/ci/main.go), and [`.github/workflows/build.yml`](../.github/workflows/build.yml). See [Development & Build Guide](../docs/DEVELOPMENT.md#packaging--cicd-pipeline) / [开发与构建指南](../docs/DEVELOPMENT.zh-CN.md#多平台打包与-cicd-流程).
