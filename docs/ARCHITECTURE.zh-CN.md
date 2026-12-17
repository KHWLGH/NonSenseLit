← 返回 [README](../README.zh-CN.md) · [English](ARCHITECTURE.md) | **简体中文**

# 技术架构

本文档说明 NonSenseLit 的仓库包结构、严格的领域与界面隔离边界、核心设计不变量、单进程多窗口协同模型、自研所见即所得与源码同步引擎、外部修改三方合并管线，以及纯 Go 渲染与导出子系统。

## 目录

- [仓库布局与包职责](#仓库布局与包职责)
- [核心设计不变量](#核心设计不变量)
- [协同多窗口与响应式 UI 模型](#协同多窗口与响应式-ui-模型)
- [文档引擎、虚拟化编辑器与源码同步](#文档引擎虚拟化编辑器与源码同步)
- [外部修改防护与三方合并管线](#外部修改防护与三方合并管线)
- [检索索引、图片管线与纯 Go 导出栈](#检索索引图片管线与纯-go-导出栈)
- [平台集成与存储安全边界](#平台集成与存储安全边界)

---

## 仓库布局与包职责

NonSenseLit 编译为单一纯 Go 可执行文件（`CGO_ENABLED=0`），界面构建在 [MyGo](https://github.com/egoist/mygo)（`mygo`、`ui`、`style`、`plugins/glass`）之上，无任何 WebView、HTML/JS 引擎或外部运行时依赖。

```text
NonSenseLit/
├── cmd/nonsenselit/            # 桌面入口、单实例锁、crash.log 崩溃日志与启动错误弹窗
├── internal/
│   ├── app/                    # Typora 风格多窗口 Manager 与单窗 App 控制器及书脊界面外壳
│   ├── editor/                 # 自研 WYSIWYG Markdown 编辑器、UTF-16 IME、灯箱、源码映射与导出桥接
│   ├── document/               # 纯 Go 结构化文档模型、编辑事务、撤销栈与阅读统计
│   ├── merge/                  # 纯 Go 行级 Myers Diff 与 diff3 三方合并引擎
│   ├── vault/                  # 仅扫描 Markdown (.md/.markdown/.mdx) 项目树、安全符号链接边界与相对路径工具
│   ├── search/                 # 增量 mtime 全文索引、磁盘缓存与内存未保存实时覆盖层
│   ├── prefs/                  # prefs.json（主题、双模式图片策略、项目会话）与 style.json 解析合并器
│   ├── fuzzy/                  # 文件与命令模糊匹配器（通过 internal/pinyin 支持中文拼音）
│   ├── pinyin/                 # 离线汉字转拼音与首字母查表
│   ├── fsutil/                 # 原子写盘、跨平台安全重命名与硬链接工具
│   ├── imagecodec/             # 纯 Go WebP / 动图编解码辅助
│   ├── tex/                    # 纯 Go TeX 数学排版与 OMML 转换器（搭配内嵌 KaTeX OFL 字体）
│   ├── mermaid/                # 纯 Go Mermaid 图表布局（flowchart/子图、sequence、state、timeline、xychart）
│   ├── pdf/                    # 纯 Go 矢量 PDF 生成器（Type 3 字形子集、目录书签、链接、图片）
│   ├── docx/                   # 纯 Go OOXML DOCX 生成器（样式、表格、OMML/PNG 公式、内嵌图片）
│   ├── i18n/                   # 本地化文案表（zh-Hans、zh-Hant、en）
│   ├── updatecheck/            # 纯 Go 语义化版本比较、GitHub Releases 降级检测客户端与自定义 HTTPS 加速传输层
│   ├── canvasinput/            # MyGo 画布文本与指针输入适配层
│   ├── textlayout/             # 共享 MyGo 富文本测量与字形塑形辅助
│   ├── uimenu/                 # 共享弹出菜单面板材质与 IME 感知输入框样式
│   ├── uistate/                # 滚动位置与 UI 状态辅助
│   └── uitest/                 # 可复用的 MyGo ui.Tester 菜单与交互测试工具
├── tools/
│   ├── ci/                     # 版本一致性检查（mygo.json vs internal/app.Version）与多平台发行打包器
│   ├── dev/                    # 热重载开发启动器（mygo dev + 隔离 .mygo/data）
│   ├── internal/toolutil/      # tools 共享的 JSON / 哈希 / 子进程辅助
│   └── gofmt                   # 严格绑定 go.mod 版本的 gofmt 封装脚本
├── resources/                  # 应用图标（icon.png、icon.icns）
├── third_party/                # 随包分发的第三方许可声明（KaTeX OFL/MIT、Textus MIT、Opensource UI MIT）
├── packaging/                  # 本地打包封装（package.ps1、release-notes.ps1）与 Winget 清单（适配 MyGo 原生 NSIS）
├── docs/                       # 双语使用指南、技术架构、开发与构建指南及界面预览图
├── changelog/                  # 分版本双语更新日志正文（unreleased / <version>）
├── CHANGELOG.md                # 单索引版本变更目录
├── mygo.json                   # 打包元数据、文件关联与内置资源清单
└── .github/workflows/build.yml # CI 校验、五平台打包矩阵、Arch 打包与 GitHub Release 工作流
```

### 领域层与界面层划分

| 分层 | 包含包 | MyGo 依赖 |
| --- | --- | :---: |
| **纯领域核心** | `document`、`vault`、`search`、`prefs`、`merge`、`fuzzy`、`pinyin`、`fsutil`、`imagecodec`、`tex`、`mermaid`、`pdf`、`docx`、`i18n`、`updatecheck` | **无** |
| **UI 与渲染层** | `app`、`editor`、`canvasinput`、`textlayout`、`uimenu`、`uistate`、`uitest` | `egoist/mygo` |
| **入口与工具链** | `cmd/nonsenselit`、`tools/ci`、`tools/dev`、`tools/internal/toolutil` | 仅进程/CLI |

---

## 核心设计不变量

1. **严格的领域/UI 隔离**：15 个纯领域核心包绝不导入 `mygo`、`mygo/ui` 或 `mygo/style`。这保证文档事务、Markdown/YAML 互转、三方合并、目录安全边界、全文索引、公式/图表布局、版本更新检测以及 PDF/DOCX 导出均可脱离窗口以毫秒级速度确定性测试。
2. **全自研 Markdown 引擎**：所见即所得编辑器与结构化文档模型完全实现于 `internal/document` 与 `internal/editor`（不使用 MyGo 的 `ui/richtext` 或 `ui/editor`）。
3. **无页眉纯纸画布**：编辑画布直接从正文开始，杜绝 Notion 风格的图标、封面与悬浮属性条。外部文件的 YAML Frontmatter（`--- ... ---`）被被动解析并无损序列化，不强行渲染额外卡片。
4. **纯目次书脊与无感项目上下文**：左侧书脊仅展示当前文档实时标题大纲；所打开文件夹作为后台写作上下文，无缝支撑居中标题切换器、`Ctrl+P` 快速切换、`Ctrl+Shift+F` 全目录搜索替换、相对链接与双模式图片管理。
5. **零项目目录污染**：绝不在用户项目文件夹内创建任何隐藏目录。所有持久化文件（`prefs.json`、`style.json`、缓存、崩溃日志）严格落在 `UserConfigDir/NonSenseLit`（或 `NONSENSELIT_HOME`）。
6. **跨平台纯 Go（`CGO_ENABLED=0`）**：全仓库所有包必须在 macOS、Windows 与 Linux 上以 `CGO_ENABLED=0` 干净交叉编译。
7. **许可与 OFL 合规**：根目录 `LICENSE` 保留 NonSenseLit 与 ArcMD 的 MIT 版权声明，`third_party/` 下的全部声明（含 KaTeX SIL OFL 1.1 保留字体名要求）随 `mygo.json` 打包分发。

---

## 协同多窗口与响应式 UI 模型

### `Manager` 与单窗 `*App`

`internal/app/manager.go` 实现单进程多窗口协调器（`Manager`）：

- **单实例参数转发**：`cmd/nonsenselit` 启动时调用 `app.AcquireSingleInstance`（指定 `NONSENSELIT_HOME` 或 `--new-process` 时跳过）。二次启动通过 `mygo.App.OnSecondInstance` 将文件路径与参数转发给运行中的 `Manager`。
- **独立文档窗口**：每个原生窗口持有独立的 `*App` 实例（各自管理 `*document`、`*editor.Editor`、大纲状态、视图模式、滚动位置、文件监听、弹窗与撤销提示）。
- **去重聚焦与空窗复用**：`Manager.OpenPath` 对路径规范化去重（`canonicalFileKey`）；若文件已在某窗口打开则直接激活聚焦；若当前窗口为空白未修改草稿则就地复用，否则错位弹出新窗口。
- **跨窗口共享配置与广播**：`Manager` 统一持有 `prefs.Store` 与 `*prefs.Prefs`。主题、语言、快捷键、偏好及 `style.json` 热重载变更实时广播至所有窗口，彻底避免 `prefs.json` 并发写竞争。

### 响应式信号与零抖动过渡

- **信号细粒度隔离**：`App` 将高频侧栏宽度/显隐过渡（`sidebarRev`）与常规文档/外壳刷新（`modelRev`）、快捷键重建（`shortcutRevision`）彻底拆分。
- **零抖动侧栏动画**：侧栏展开/收起（`220ms` ease-out）期间，`wrap.Transitioning()` 联动 `sidebarTransitioning` 让编辑器进入 `Resizing` 状态，在绘制阶段实时零延迟水平居中、以 `s.Width(s.Fill)` 消除横向滚动条闪烁、延迟会话写盘，并将左上角侧栏与历史按钮固定挂载在 `root` 层确保指针下纹丝不动。
- **弹窗与明暗主题无闪切**：弹窗以 `ui.DynamicOn` 仅按 `(modalKind, lang)` 键控挂载，切换设置标签页或明暗主题时卡片平滑过渡而不重挂载闪烁。

---

## 文档引擎、虚拟化编辑器与源码同步

### `internal/document`

- 将 Markdown 文档建模为结构化块序列（`heading`、`paragraph`、`code`、`math`、`mermaid`、`table`、`blockquote`、`list`、`task`、`callout`、`toggle`、`hr`、`footnote` 等）与行内片段（样式、链接、行内代码、行内公式、支持 `WidthPercent` 的行内图片与手绘批注）。
- **未触及块字节保真（`ImportSource`）**：导入的块记录原始 Markdown 源码切片，编辑其他段落后保存时未触及块维持原始语法与排版原样。
- **事务编辑与撤销栈**：所有变更经由 `Engine` 事务提交，支持原子撤销/重做、行/块/章节整段移动与表格行上下移动。

### `internal/editor`

- **虚拟化视口排版**：结合空间索引（`spatial.go`）与树状数组前缀和（`fenwick.go`），在长文档中仅测量、命中测试并绘制可见区域内的块。
- **UTF-16 IME 与文本塑形**：实现 `ui.TextInputClient` 的完整 UTF-16 组合输入协议（`ime_darwin.go`、`ime_other.go`）并基于 `ui.ShapeRichText` 排版。
- **逐行增量语法高亮**：`highlight.go` 通过 `codeLexCache` 缓存 20+ 种语言的行级词法状态，修改单行时仅重算受影响行。
- **并排图片与表格内嵌图片**：纯多图行及 HTML flex/grid/div 图片容器自动计算等高或按比例水平排布（保留小徽章自动换行）；表格单元格精确估算图片列宽，并将双击、悬停缩放徽章与右键菜单准确路由至悬浮编辑灯箱（`lightbox.go`）。
- **双向源码锚点映射（`sourcemap.go`）**：`MarkdownSourceMap` 维护所见即所得块/字符锚点与原始 Markdown 源码偏移的双向映射，支撑源码模式（`Ctrl+/`）与分屏实时预览（`Ctrl+Alt+/`）下的精准定位与滚动同步。

---

## 外部修改防护与三方合并管线

```mermaid
flowchart TD
  EXT["外部磁盘改动<br/>（WatchFiles 监听 / 保存前校验）"] --> HASH{"磁盘 SHA-256 ==<br/>d.diskHash ?"}
  HASH -->|"一致"| NOOP["更新 mtime/size<br/>清除过期冲突标记"]
  HASH -->|"已变化"| IME{"正处于 IME 组合<br/>或写盘进行中？"}
  IME -->|"是"| DEFER["置 pendingDiskCheck<br/>取消自动保存计时器"]
  IME -->|"否"| DIRTY{"本地缓冲区<br/>有未保存修改？"}
  DIRTY -->|"无"| RELOAD["静默重载磁盘内容<br/>刷新 baseText 与 diskHash"]
  DIRTY -->|"有"| DIFF3["merge.ThreeWay(baseText, ours, disk)<br/>纯 Go 行级 Myers + diff3"]
  DIFF3 -->|"无重叠冲突块"| AUTOMERGE["自动无损合并入编辑器<br/>更新基线并安排保存"]
  DIFF3 -->|"存在重叠冲突"| BANNER["弹出顶部冲突提示条<br/>打开逐块对比合并弹窗"]
  BANNER -->|"应用合并"| CAS["二次校验磁盘未再变化<br/>规范换行符并原子写盘"]
```

- **写盘前 CAS 校验**：`saveCurrentSyncMode` 在非强制保存前会先读取磁盘字节比对 `d.diskHash`，只要外部已改动便拒绝静默覆盖。
- **纯 Go `internal/merge`**：比对前将三方文本统一归一为 LF，避免 CRLF/LF 差异诱发整文件伪冲突；基于共同祖先 `baseText` 分别计算双边 Myers 编辑脚本，自动合并非重叠区间，对重叠区间产出 `ChunkConflict` 并支持四种逐块策略（`ChoiceOurs`、`ChoiceTheirs`、`ChoiceBothOursFirst`、`ChoiceBothTheirsFirst`）。

---

## 检索索引、图片管线与纯 Go 导出栈

- **增量目录检索（`internal/search`）**：基于文件 `mtime` 维护增量全文索引并将索引缓存持久化至 `ConfigDir/cache/`，查询时叠加当前未保存内存缓冲区的实时结果；文件监听变更采用 `80ms` 防抖 / `400ms` 最大延迟触发增量刷新。
- **图片管线（`internal/app/images.go`、`internal/app/svgimage.go` 与 `internal/imagecodec`）**：
  - 经 `vault.ResolveRelative` 安全解析相对路径，使用有界并发信号量异步解码栅格/GIF/WebP/SVG/`data:` 图片，并对 SVG 内嵌 `<image>` 数据 URI 进行矢量展开或保留 `clip-path`/`mask` 的高分合成（支持各类徽章图标），远程 HTTP(S) 图片严格缓存在 `ConfigDir` 下。
  - 实现 `in-place` 与 `assets`（SHA-256 去重）双策略；未命名草稿图片暂存于 `ConfigDir/cache/untitled-images`，首次保存时自动迁移并改写为相对路径；文档重命名/移动时自动重算相对图片链接。
- **纯 Go 渲染与多格式导出**：
  - **数学公式（`internal/tex`）**：解析 LaTeX 命令、矩阵数组、伸缩定界符与标注，使用内嵌的六套 KaTeX TrueType 字体（`internal/editor/fonts/`）直接排版，并可转换为 Word OMML（`omml.go`）。
  - **Mermaid 图表（`internal/mermaid`）**：离线布局 `flowchart`/`graph`（含嵌套子图）、`sequenceDiagram`、`stateDiagram`/`stateDiagram-v2`、`timeline` 与 `xychart-beta`，直接输出原生矢量原语与 SVG。
  - **矢量 PDF（`internal/pdf`）**：克隆文档按 Bungaku 浅色排版分页，生成包含 Unicode 与 KaTeX Type 3 字形子集、分级目录书签、可点链接与同步加载图片的 A4 矢量 PDF。
  - **独立 HTML5 与 DOCX**：`ExportHTML` 输出内置 Bungaku/Midnight 自适应 CSS 与内联 SVG 的单文件页面；`internal/docx` 纯 Go 打包带样式、表格、内嵌图片与 OMML 公式的标准 `.docx` 归档。

---

## 平台集成与存储安全边界

- **跨平台原生窗口边框（`windowframe_*.go`）**：按 `darwin`、`windows`、`linux` 分别适配标题栏安全区与窗口控制按钮。
- **Windows 文件关联快捷入口（`fileassoc_*.go`）**：在「设置 → 通用」中提供纯 Go 用户级（`HKCU`，无需管理员权限）的 `OpenWithProgids` + `RegisteredApplications` / `Capabilities\FileAssociations` 注册、卸载与 `SHChangeNotify` 刷新，并一键打开 `ms-settings:defaultapps`，同时兼容安装版与便携 ZIP 版。
- **文件系统安全（`internal/vault` 与 `internal/fsutil`）**：
  - `vault` 仅索引 `.md`、`.markdown`、`.mdx`，在各平台严格校验符号链接与 Windows Junction 目录边界（`evalsymlinks_windows.go`、`junction_windows_test.go`），自动跳过隐藏目录（如 `.git`）与 `node_modules`。
  - `fsutil.WriteFileAtomic` 采用临时文件落盘 + 跨平台原子替换（`rename_windows.go`、`rename_other.go`），避免异常断电或中断导致 Markdown 文件或 `prefs.json` 损坏。
- **崩溃日志与启动诊断（`cmd/nonsenselit/crashlog.go`）**：通过 `debug.SetCrashOutput` 将运行时 panic 与致命异常追加至 `ConfigDir/crash.log`（超过 `1 MiB` 自动截断），确保无控制台的 GUI 构建仍保留完整堆栈；启动阶段失败时记录日志并弹出原生错误对话框（`fatal_windows.go`、`fatal_other.go`）。

---

[← 使用指南](GUIDE.zh-CN.md) · [开发与构建 →](DEVELOPMENT.zh-CN.md) · [返回主页](../README.zh-CN.md)
