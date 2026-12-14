[English](en-US.md) | **简体中文**

# 0.1.0 - 2026-12-14

**NonSenseLit** 首个正式版本 `0.1.0`——基于 MIT 协议的 [ArcMD](https://github.com/Ciao1019/ArcMD) 基础架构重构而成的纯 Go（`CGO_ENABLED=0`）+ [MyGo](https://github.com/egoist/mygo) 原生 Typora 风格 Markdown 编辑器。

## 新增

### 书脊期刊外壳、协同多窗口与视图模式

- **Typora 风格纯纸重构与书脊外壳**：将项目全面重构为 **NonSenseLit**，采用克制的冷调黑白纸墨与钴蓝点缀视觉体系（内置两浅两深四套主题：`Bungaku`、`Midnight`、`Newsprint`、`Graphite`，顶栏明暗切换自动记忆偏好的浅/深组合）、极简三笔几何 `N` 应用图标与同源「关于」徽章、带同目录文档切换器的居中眉题、克制过渡动效与底部页脚状态栏（[使用指南](../../docs/GUIDE.zh-CN.md#工作区界面与视图模式)）。
- **单进程协同多窗口与内存空白草稿**：新增多窗口协调器 `Manager`（[`internal/app/manager.go`](../../internal/app/manager.go)），采用 Typora 风格内存空白草稿（保存前零落盘）、重复打开同文件自动聚焦去重、空白未修改草稿窗口就地复用、跨窗口实时同步主题/语言/快捷键/`style.json`，以及 `--new-window` / `--new-process` 启动参数（[使用指南](../../docs/GUIDE.zh-CN.md#启动方式命令行参数与多窗口协同)）。
- **快捷分屏切换与窗格控制**：在状态栏、更多菜单与命令面板中提供所见即所得 / 源码（`Ctrl+/`）/ 分屏实时预览（`Ctrl+Alt+/` 或 `Ctrl+Shift+\`）快捷切换、可拖拽分屏分割线（`25%`–`75%`）、**左右互换分屏**，以及基于 `MarkdownSourceMap` 的双向滚动与光标锚点同步。
- **一体化设置中心（含 Windows 默认应用快捷入口、Star 按钮与软件更新）**：整合「通用（Windows 下新增支持安装版与便携版的**文件关联 / 设为默认应用**快捷入口，写入当前用户 `HKCU` 注册项并直达 `ms-settings:defaultapps`，支持一键取消注册）/ 外观与主题 / 图片管理 / 快捷键 / 关于」五栏设置弹窗，并在「关于」页集成专属的**去 GitHub 给个 Star** 按钮、基于 MyGo 签名增量自动更新（含异常自动回滚）与纯 Go `internal/updatecheck` GitHub Releases 降级检测的一体化**软件更新**卡片（支持内嵌更新日志预览、下载进度与取消、跳过/恢复版本、启动自动检查及 Beta 预发布通道），以及完整可点击开源致谢与 KaTeX SIL OFL 1.1 声明，并支持 `style.json` 配色与字重覆盖热重载（[使用指南](../../docs/GUIDE.zh-CN.md#主题stylejson-与设置项)）。

### 相对链接、双模式图片、原生排版与导出

- **标准 Markdown 相对链接与目录检索**：以标准相对链接（`[文本](./other.md#标题)`）取代私有双链语法，提供 `](` 模糊与拼音路径补全、重命名/移动文档自动更新相对链接、`Alt+Left`/`Alt+Right` 历史导航、`Ctrl+P`/`Ctrl+K` 快速切换与命令面板（支持检索已打开窗口），以及 `Ctrl+Shift+F` 同目录全文搜索替换。
- **双模式图片管理与悬浮编辑灯箱**：支持 `in-place` 原位引用（可选自动复制外部图片，移动文档自动重算相对路径）与 `assets` 集中管理（`./assets`、`${name}.assets`、`/assets` 与 SHA-256 去重）、未命名草稿图片暂存及保存时自动迁移，并全面重构与主题融合的悬浮编辑灯箱（`5%`–`800%` 缩放、拖拽漫游、高清 SVG 渲染）（[使用指南](../../docs/GUIDE.zh-CN.md#双模式图片管理与悬浮灯箱)）。
- **外部修改防护与纯 Go 三方合并**：引入写盘前 SHA-256 比较交换（CAS）防覆盖校验、基于纯 Go 行级 Myers/diff3（[`internal/merge`](../../internal/merge)）的非重叠外部修改自动无损合并，以及支持逐块四种策略选择与写前二次磁盘核验的**对比与合并**弹窗（[技术架构](../../docs/ARCHITECTURE.zh-CN.md#外部修改防护与三方合并管线)）。
- **纯 Go 原生排版与零依赖多格式导出**：整合原生 LaTeX 数学公式（内嵌六套 KaTeX OFL 字体）、5 类原生 Mermaid 图表（含子图的 `flowchart`/`graph`、`sequenceDiagram`、`stateDiagram-v2`、`timeline`、`xychart-beta`）、20+ 语言语法高亮代码块、12 种手绘文字批注，以及纯 Go 矢量 PDF、自适应明暗独立 HTML5 与 Word `.docx` 导出。

### 结构化文档、打包目录与更新日志体系

- **双语结构化文档与单索引更新日志**：参照系列项目规范重建双语主页（[`README.md`](../../README.md) · [`README.zh-CN.md`](../../README.zh-CN.md)）、专题文档（[使用指南](../../docs/GUIDE.zh-CN.md)、[技术架构](../../docs/ARCHITECTURE.zh-CN.md)、[开发与构建指南](../../docs/DEVELOPMENT.zh-CN.md) 及其英文版）、无头导出界面展示图（`docs/images/`）以及单索引 [`CHANGELOG.md`](../../CHANGELOG.md) + `changelog/<version>/{zh-CN,en-US}.md` 变更维护流程。
- **新增独立 `packaging/` 打包目录**：提供基于 MyGo 原生打包管线（`tools/ci` + 内置 NSIS 3.13 与便携 ZIP，支持 `-SkipInstaller`）的本地封装脚本 [`packaging/package.ps1`](../../packaging/package.ps1)、双语发布说明生成器 [`packaging/release-notes.ps1`](../../packaging/release-notes.ps1) 以及适配原生 NSIS 安装器的 [`packaging/winget/`](../../packaging/winget/NonSenseLit.NonSenseLit.yaml) 多文件清单模板。

## 变更

- **无页眉纯纸画布**：移除 Notion 风格的页面封面、图标与属性悬停条；外部文件自带的 YAML Frontmatter（`--- ... ---`）改为被动无损保留，并可在源码模式直接编辑。
- **纯目次书脊侧栏**：将左侧可收起侧栏专注留给当前文档的实时**目次大纲**（活跃追踪、点击跳转、拖拽章节重排），以文档优先打开流与无感文件夹上下文取代冗杂文件树。
- **零项目目录污染**：全部配置（`prefs.json`）、自定义样式（`style.json`）、搜索缓存、远程图片缓存与崩溃日志严格隔离于 `UserConfigDir/NonSenseLit`（支持 `NONSENSELIT_HOME` 覆写）。

## 修复

- **彻底消除侧栏展开/收起抖动**：通过在编辑器绘制阶段实时零延迟水平居中、使用 `s.Width(s.Fill)` 消除横向滚动条闪烁、拆分专用 `sidebarRev` 信号并在过渡期置 `Resizing` 标志、延迟会话写盘以及将左上角控制按钮固定在顶层，消除侧栏开关抖动并修复大纲跳转，同时移除底部冗余的侧栏开关按钮。
- **修复 Markdown 与 HTML 表格内嵌图片查看与布局**：修复双击、悬停缩放徽章、只读单击及右键菜单在滚动偏移下的坐标定位与灯箱呼出，修复表格图片列宽估算、缓存失效、`EvictBitmaps` 恢复与行内 Obsidian 图片嵌入。
- **修复多张并排图片错误纵向堆叠的问题**：新增 `InlineImage.WidthPercent` 支持，实现纯多图行的水平排版（无显式尺寸照片等高对齐、显式宽度按比例排布，同时保留小徽章自然换行），并支持 HTML flex/grid/普通 `div` 图片容器。
- **真实文档渲染、源码模式与响应式信号修复**：修复真实 Markdown 与 Mermaid 文档渲染边界、下标与行内代码裁切、源码模式行号栏与滚动条对齐，以及 `internal/editor` 中多处未追踪信号读取问题。
- **文件打开时序、更新器磁盘探测与便携包清理修复**：修复 `OnReady` 前到达的 `OnOpenFile` 队列接管与 `Manager.OpenPath` 对 `file://` URI 的解码；缓存 `mygo.Updater.Enabled()` 探测结果避免每次重绘「设置 → 关于」反复在安装目录创建临时目录；在签名更新清单返回 HTTP 404 时平滑降级至 GitHub Releases 检测；在 `dist/CHANGELOG.updates.md` 汇总时降级正文内二级标题避免 MyGo 截断更新说明；并在 Windows 便携版 ZIP 中排除 `.mygo-files` 与 `install.ps1`。
- **修复危险/强调色悬停下的文字与图标对比度问题**：移除 `zineDangerBtn`（「不保存」）、窗口右上角 `X` 关闭按钮及各类图标/主按钮子节点上覆盖父级 `s.Hover(s.TextColor(...))` 的显式前景色，拆分高对比 `dangerFill`/`dangerText`（深浅主题均达 WCAG AA ≥ 4.5:1），同步微调 `Midnight` 强调蓝（`#426AEF`）与 `style.json` 自定义强调色/`Graphite` 菜单自适应前景色计算。

## 性能与维护

- 将锁定依赖 `github.com/egoist/mygo` 升级至 `v1.0.0-beta.13`（引入更新失败自动回滚、跨版本更新日志聚合与混合抗量子签名能力），在 [`mygo.json`](../../mygo.json) 完成 Ed25519 `updates` 公钥与增量配置，在 [`.github/workflows/build.yml`](../../.github/workflows/build.yml) 透传 `MYGO_UPDATER_PRIVATE_KEY*` 与 `GH_TOKEN`，并在 [`tools/ci/main.go`](../../tools/ci/main.go) 新增 `dist/CHANGELOG.updates.md` 自动汇总桥接。
- 大幅补充回归单元测试，覆盖 `internal/merge`（Myers/diff3 合并与冲突块）、`internal/updatecheck`（SemVer 比较与 GitHub Releases 降级检测）、`internal/editor`（信号追踪、表格图片、并排图片排版、真实文档渲染）与 `internal/app`（多窗口协同、分屏切换、CAS 与冲突弹窗、侧栏零抖动过渡、关于页 Star 与双轨更新流程、四主题像素级对比度验收，以及基于 `ui.NewTester` 的无头界面视觉快照）。
- 在 [`.github/workflows/build.yml`](../../.github/workflows/build.yml) 中配置全量纯 Go（`CGO_ENABLED=0`）CI 校验、版本一致性门禁（`tools/ci version`）及五平台原生打包矩阵（`darwin/amd64`、`darwin/arm64`、`windows/amd64`、`linux/amd64`、`linux/arm64`）。
