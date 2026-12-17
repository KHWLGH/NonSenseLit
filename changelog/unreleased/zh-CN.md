[English](en-US.md) | **简体中文**

# Unreleased

## 新增

- 在「设置 → 关于 → 软件更新」新增可自定义的 **GitHub 加速**配置（`prefs.json` 中的 `updateMirrorUrl` 与 `updateMirrorFallback`）：默认直连 GitHub 并自动跟随系统代理，支持填入 `gh-proxy` / 自建 Cloudflare Worker 等 HTTPS 前缀或 `{url}`/`{path}` 模板；通过 `mygo.Updater.SetHTTPClient` 统一作用于签名增量自更新（完整保留 Ed25519 签名校验与断点/超时保护）与 GitHub Releases 降级检测，提供「测试连接」延迟测速、一键清除及加速失败自动回退直连开关，并校验降级发布页链接防钓鱼跳转。

## 变更

## 修复

- 修复 SVG 徽章内嵌图标加载不出的问题（覆盖 Shields.io、Badgen 与 Satori/Awesome MyGo 等徽章）：将内嵌矢量 `<image>`（`data:image/svg+xml`）展开为带样式与 ID 隔离的嵌套 `<svg>` 保持纯矢量清晰渲染，将内嵌位图 `<image>`（`data:image/png`、JPEG、WebP、GIF、BMP 等）按原始绘制层级与 `clip-path`/`mask`/透明度高分合成，并同步支持文档内直接引用 `data:image/...` 图片与导出渲染。

## 性能与维护
