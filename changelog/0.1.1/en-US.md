**English** | [简体中文](zh-CN.md)

# 0.1.1 - 2026-12-18

Maintenance and usability release for **NonSenseLit** featuring customizable GitHub update acceleration, full embedded-icon SVG badge rendering, and unified **Reload** support for disk files and online resources.

## Added

- **Customizable GitHub Mirror update acceleration**: Added **GitHub Mirror** configuration in **Settings → About → Software Updates** (`updateMirrorUrl` & `updateMirrorFallback` in `prefs.json`, [User Guide](../../docs/GUIDE.md#themes-stylejson--settings)):
  - Defaults to direct GitHub with automatic system proxy detection (`netproxy`), and accepts `gh-proxy` / self-hosted Cloudflare Worker HTTPS prefixes or `{url}` / `{path}` templates.
  - Applies uniformly to both MyGo signed delta self-updates (via `mygo.Updater.SetHTTPClient`, preserving mandatory Ed25519 signature verification) and GitHub Releases fallback checks.
  - Includes one-click **Test Connection** latency diagnostics, quick clear, optional automatic fallback to direct GitHub when a mirror fails, and strict canonical `github.com` pinning for fallback release page links.

## Changed

- **Unified "Reload" action with online resource refresh**: Renamed **Reload from Disk** to **Reload** (`Ctrl+R`, top-bar `···` menu including untitled drafts, Settings → Shortcuts, and Command Palette, keeping existing `"reload"` keybinding overrides intact). Triggering **Reload** (or the conflict banner reload) now also invalidates cached local images and force-refreshes all remote online images and dynamic badges (including `<picture>` dark-mode URLs and untitled drafts) with `Cache-Control: no-cache` and system proxy support, keeping previously cached visuals intact without flickering when offline.

## Fixed

- **Embedded icons inside SVG badges**: Fixed SVG badge icons failing to render (covering Shields.io, Badgen, and Satori/Awesome MyGo badges):
  - Embedded vector `<image>` elements (`data:image/svg+xml`) are expanded into isolated nested `<svg>` trees with scoped IDs and styles for crisp vector rendering.
  - Embedded raster `<image>` icons (`data:image/png`, JPEG, WebP, GIF, BMP) are composited at high DPI while preserving exact paint order, `clip-path`, `mask`, and opacity.
  - Direct `data:image/...` URIs are now supported consistently across editor rendering, lightbox preview, and exports.

## Performance & Maintenance

- Added unit and integration tests covering embedded SVG `<image>` vector/raster composition (`internal/imagecodec`, `internal/app`), customizable GitHub Mirror URL rewriting, host allowlisting, fallback routing, and connectivity checks (`internal/updatecheck`, `internal/prefs`, `internal/app`), and manual **Reload** remote badge refresh with offline fallback (`internal/app`).
