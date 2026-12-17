[English](en-US.md) | **简体中文**

# 0.1.1 - 2026-12-18

**NonSenseLit** `0.1.1` 功能与体验优化版本，带来可自定义 GitHub 更新加速、SVG 徽章内嵌图标完整渲染以及支持刷新在线资源的统一「重新加载」操作。

## 新增

- **可自定义 GitHub 更新加速**：在「设置 → 关于 → 软件更新」中新增 **GitHub 加速**配置（对应 `prefs.json` 的 `updateMirrorUrl` 与 `updateMirrorFallback`，[使用指南](../../docs/GUIDE.zh-CN.md#主题stylejson-与设置项)）：
  - 默认直连 GitHub 并自动跟随系统代理（`netproxy`），支持填入 `gh-proxy` / 自建 Cloudflare Worker 等 HTTPS 前缀或 `{url}` / `{path}` 模板。
  - 通过 `mygo.Updater.SetHTTPClient` 统一作用于 MyGo 签名增量自更新（完整保留 Ed25519 签名强制校验）与 GitHub Releases 降级检测。
  - 提供「测试连接」延迟测速、一键清除与加速失败自动回退直连开关，并严格校验降级发布页链接防止跳转异常站点。

## 变更

- **统一为「重新加载」并同步刷新在线图片/徽章**：将「从磁盘重新载入」更名为通用的「**重新加载**」（覆盖 `Ctrl+R`、顶栏 `···` 更多菜单并向未命名草稿开放、命令面板及「设置 → 快捷键」，完整兼容已有 `"reload"` 快捷键绑定）。触发手动重新加载（含冲突横幅）时，现在会同步失效本地图片缓存并携带 `Cache-Control: no-cache`（支持系统代理）后台强制刷新文档内所有在线图片与动态徽章（含 `<picture>` 暗色源与未命名草稿），离线或请求失败时自动保留已有缓存画面避免闪烁。

## 修复

- **修复 SVG 徽章内嵌图标加载不出的问题**（覆盖 Shields.io、Badgen 与 Satori/Awesome MyGo 等常见徽章）：
  - 将内嵌矢量 `<image>`（`data:image/svg+xml`）展开为带样式与 ID 隔离的嵌套 `<svg>`，保持纯矢量清晰渲染。
  - 将内嵌位图 `<image>`（`data:image/png`、JPEG、WebP、GIF、BMP 等）按原始绘制层级与 `clip-path` / `mask` / 透明度高分合成。
  - 同步支持文档内直接引用 `data:image/...` 图片的编辑渲染、灯箱查看与多格式导出。

## 性能与维护

- 补充回归单元测试，覆盖 SVG 内嵌矢量/位图 `<image>` 合成渲染（`internal/imagecodec`、`internal/app`）、GitHub 加速地址重写/域名白名单/失败回退与测速逻辑（`internal/updatecheck`、`internal/prefs`、`internal/app`），以及手动「重新加载」强制刷新在线徽章与离线保底逻辑（`internal/app`）。
