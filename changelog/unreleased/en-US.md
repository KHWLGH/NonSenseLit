**English** | [简体中文](zh-CN.md)

# Unreleased

## Added

- Added customizable **GitHub Mirror** acceleration for software updates in **Settings → About** (`updateMirrorUrl` & `updateMirrorFallback` in `prefs.json`): supports `gh-proxy` / Cloudflare Worker HTTPS prefixes and `{url}`/`{path}` templates, applies to both MyGo signed delta self-updates (via `mygo.Updater.SetHTTPClient` while preserving Ed25519 signature verification and system proxy support) and GitHub Releases fallback checks, includes one-click connectivity latency testing and optional automatic fallback to direct GitHub on mirror failure, and pins fallback release links strictly to canonical `github.com` repository URLs.

## Changed

## Fixed

- Fixed badge icons failing to render inside SVG images (including Shields.io, Badgen, and Satori/Awesome MyGo badges): embedded `<image>` vector SVGs (`data:image/svg+xml`) are now expanded into isolated nested `<svg>` elements with scoped IDs/styles, embedded raster `<image>` icons (`data:image/png`, JPEG, WebP, GIF, BMP) are composited at high DPI with exact paint order, `clip-path`, `mask`, and opacity, and direct `data:image/...` URIs are supported across editor rendering and export.

## Performance & Maintenance
