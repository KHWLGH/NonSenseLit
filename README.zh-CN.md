<div align="center">
  <img src="resources/icon.png" width="84" alt="NonSenseLit 图标" />

  <h1>NonSenseLit</h1>

  <p>
    零 WebView、零 Electron、零 JavaScript 的纯 Go 原生 Typora 风格 Markdown 编辑器
  </p>

  <p>
    <a href="docs/DEVELOPMENT.zh-CN.md"><img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&labelColor=1E293B&logo=go&logoColor=white" alt="Go 1.27+" /></a>
    <a href="https://github.com/egoist/mygo"><img src="https://img.shields.io/badge/MyGo-Native%20UI-0EA5E9?style=flat-square&labelColor=1E293B" alt="MyGo 原生界面" /></a>
    <a href="docs/ARCHITECTURE.zh-CN.md"><img src="https://img.shields.io/badge/Pure%20Go-CGO__ENABLED%3D0-0284C7?style=flat-square&labelColor=1E293B" alt="纯 Go（CGO_ENABLED=0）" /></a>
    <a href="#核心功能"><img src="https://img.shields.io/badge/Markdown-Custom%20WYSIWYG-0F766E?style=flat-square&labelColor=1E293B&logo=markdown&logoColor=white" alt="自研所见即所得 Markdown 引擎" /></a>
    <br />
    <a href="https://github.com/ebitengine/purego"><img src="https://img.shields.io/badge/PureGo-Zero--cgo%20FFI-475569?style=flat-square&labelColor=1E293B" alt="PureGo 零 cgo 系统调用" /></a>
    <a href="https://github.com/go-text/typesetting"><img src="https://img.shields.io/badge/go--text-typesetting-475569?style=flat-square&labelColor=1E293B" alt="go-text/typesetting 文本排版" /></a>
    <a href="third_party/README.md"><img src="https://img.shields.io/badge/LaTeX-KaTeX%20OFL-475569?style=flat-square&labelColor=1E293B&logo=latex&logoColor=white" alt="原生 LaTeX 公式与 KaTeX OFL 字体" /></a>
    <a href="#核心功能"><img src="https://img.shields.io/badge/Mermaid-5%20Diagrams-475569?style=flat-square&labelColor=1E293B&logo=mermaid&logoColor=white" alt="原生 5 类 Mermaid 图表" /></a>
  </p>

  <p>
    <a href="https://github.com/KHWLGH/NonSenseLit/releases"><img src="https://img.shields.io/github/downloads/KHWLGH/NonSenseLit/total?style=flat-square&label=Downloads&labelColor=1E293B&color=059669&logo=github&logoColor=white" alt="GitHub 总下载量" /></a>
    <a href="https://github.com/KHWLGH/NonSenseLit/stargazers"><img src="https://img.shields.io/github/stars/KHWLGH/NonSenseLit?style=flat-square&label=Stars&labelColor=1E293B&color=D97706&logo=github&logoColor=white" alt="GitHub Star 数" /></a>
    <a href="https://github.com/KHWLGH/NonSenseLit/issues"><img src="https://img.shields.io/github/issues/KHWLGH/NonSenseLit?style=flat-square&label=Issues&labelColor=1E293B&color=C93B2B&logo=github&logoColor=white" alt="GitHub Issues" /></a>
    <a href="https://github.com/KHWLGH/NonSenseLit/forks"><img src="https://img.shields.io/github/forks/KHWLGH/NonSenseLit?style=flat-square&label=Forks&labelColor=1E293B&color=64748B&logo=github&logoColor=white" alt="GitHub Forks" /></a>
    <br />
    <a href="#快速开始"><img src="https://img.shields.io/badge/Platform-macOS%20%C2%B7%20Windows%20%C2%B7%20Linux-0F172A?style=flat-square&labelColor=1E293B" alt="支持平台：macOS / Windows / Linux" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/KHWLGH/NonSenseLit?style=flat-square&label=License&labelColor=1E293B&color=334155" alt="MIT 许可证" /></a>
    <a href="CHANGELOG.md"><img src="https://img.shields.io/badge/Version-v0.1.0--dev-C93B2B?style=flat-square&labelColor=1E293B" alt="版本 v0.1.0-dev" /></a>
  </p>

  <p>
    <a href="README.md">English</a> · <strong>简体中文</strong> &nbsp;|&nbsp;
    <a href="#界面预览">界面预览</a> ·
    <a href="#核心功能">核心功能</a> ·
    <a href="#技术栈与架构概览">架构概览</a> ·
    <a href="#快速开始">快速开始</a> ·
    <a href="#文档导航">文档导航</a> ·
    <a href="CHANGELOG.md">更新日志</a>
  </p>
</div>

---

## 项目简介

**NonSenseLit** 是一款跨平台纯原生 Markdown 编辑器，使用纯 **Go（`CGO_ENABLED=0`）** 与 [`egoist/mygo`](https://github.com/egoist/mygo) Native UI 构建，完全不依赖 HTML、JavaScript、WebView 或 Electron 运行时。

它采用克制的单色纸墨期刊美学与朱红点缀，让你直接在标准 `.md` 文件上开始无干扰写作——没有 Notion 式的封面、图标与属性悬停条，没有侵入目录的隐藏元数据文件夹，提供 Typora 风格的独立多窗口协同、源码与分屏实时预览，以及面向并发外部修改的三方自动合并与冲突解决保护。

> [!NOTE]
> - **零项目目录污染**：绝不在用户项目文件夹内创建 `.nonsenselit` 或 `.arcmd` 等隐藏目录。全部偏好配置（`prefs.json`）、自定义配色覆盖（`style.json`）、检索缓存与远程图片缓存均保存在系统配置目录 `UserConfigDir/NonSenseLit`（可通过环境变量 `NONSENSELIT_HOME` 覆写隔离）。
> - **多语言界面**：内置 **简体中文**、**繁體中文** 与 **English** 三语界面（首次启动自动跟随系统语言，可在「设置 → 通用」实时热切换）。

## 界面预览

> 以下截图由项目内置的 MyGo `ui.NewTester` 无头渲染快照用例（[`internal/app/snapshot_test.go`](internal/app/snapshot_test.go)）导出。

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/nonsenselit-bungaku-light.png" alt="NonSenseLit Bungaku 浅色主题" /><br />
      <sub><strong>Bungaku（暖纸墨韵）</strong> · 纯纸画布、纯目次书脊侧栏、原生 KaTeX 公式、手绘批注与表格</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/nonsenselit-midnight-dark.png" alt="NonSenseLit Midnight 深色主题" /><br />
      <sub><strong>Midnight（深夜墨黑）</strong> · 墨黑纸面、羊皮纸字色与朱红焦点指示</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/nonsenselit-split-preview.png" alt="NonSenseLit 分屏实时预览" /><br />
      <sub><strong>分屏实时预览（<code>Ctrl+Alt+/</code>）</strong> · 语法高亮 Markdown 源码与渲染纸面双向实时同步</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/images/nonsenselit-settings-appearance.png" alt="NonSenseLit 外观与主题设置" /><br />
      <sub><strong>外观与四套 Zine 主题</strong> · Bungaku / Midnight / Sepia / Mono 纸面预览与 <code>style.json</code> 覆写</sub>
    </td>
  </tr>
</table>

> 更多界面截图（包括「设置 → 关于」与完整操作导览）见 [使用指南](docs/GUIDE.zh-CN.md#工作区界面与视图模式)。

## 核心功能

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>📄 纯纸所见即所得、源码与分屏实时预览</strong><br />
      <sub><code>WYSIWYG · SOURCE · SPLIT</code></sub><br /><br />
      自研结构化文档引擎（<code>internal/document</code> + <code>internal/editor</code>），具备未触及块无损保真（<code>ImportSource</code>）与外部 YAML Frontmatter 被动无损保留；支持 <code>Ctrl+/</code> 语法高亮源码模式与 <code>Ctrl+Alt+/</code> 分屏实时预览（可拖拽分割线、左右互换与锚点同步）。
    </td>
    <td width="50%" valign="top">
      <strong>📚 纯目次书脊侧栏与协同多窗口</strong><br />
      <sub><code>OUTLINE · MULTI-WINDOW</code></sub><br /><br />
      可收起左侧书脊侧栏专注实时<strong>目次大纲</strong>（零抖动平滑展开/收起、当前标题追踪、点击跳转与拖拽章节重排），剔除臃肿文件树；采用 Typora 风格多窗口协同与内存空白草稿，配合顶栏文档切换器、<code>Ctrl+P</code> 快速切换（模糊 + 拼音）与 <code>Ctrl+Shift+F</code> 同目录搜索替换。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>🔗 标准相对链接与双模式图片管理</strong><br />
      <sub><code>RELATIVE LINKS · IN-PLACE / ASSETS</code></sub><br /><br />
      原生支持 <code>[文本](./other.md#标题)</code> 跳转、<code>Alt+Left</code>/<code>Alt+Right</code> 历史导航、<code>](</code> 路径补全与重命名/移动时自动重写相对链接；图片支持 <code>in-place</code> 原位引用（可选自动复制外部图片）与 <code>assets</code> 集中管理（<code>./assets</code>、<code>${name}.assets</code> 或 <code>/assets</code>，SHA-256 去重），并内置并排图片排版与悬浮编辑灯箱。
    </td>
    <td width="50%" valign="top">
      <strong>📐 原生公式、Mermaid、代码与手绘批注</strong><br />
      <sub><code>KATEX · MERMAID · ANNOTATIONS</code></sub><br /><br />
      纯 Go TeX 数学排版引擎搭配六套内嵌 KaTeX OFL 字体，原生渲染 5 类 Mermaid 图表（含子图的 <code>flowchart</code>/<code>graph</code>、<code>sequenceDiagram</code>、<code>stateDiagram-v2</code>、<code>timeline</code>、<code>xychart-beta</code>）、20+ 语言语法高亮代码块、表格内嵌图片、GitHub Alerts、脚注与 12 种手绘文字批注。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>🛡️ 外部修改防护与三方合并</strong><br />
      <sub><code>CAS · MYERS / DIFF3</code></sub><br /><br />
      与 AI 编程助手、Git 或外部编辑器协作无忧：写盘前执行 SHA-256 比较交换（CAS）校验杜绝静默覆盖；非重叠外部改动由纯 Go Myers/diff3（<code>internal/merge</code>）自动无损合并，重叠冲突弹出逐块对比合并弹窗安全解决。
    </td>
    <td width="50%" valign="top">
      <strong>📦 纯 Go 多格式导出与高度可定制外观</strong><br />
      <sub><code>PDF · HTML · DOCX · STYLE.JSON</code></sub><br /><br />
      零外部依赖导出矢量 PDF（Type 3 字形子集、目录书签与可点链接）、自适应浅深色的独立 HTML5（内联 SVG）与 Word <code>.docx</code>（表格与原生 OMML 公式）；内置四套 Zine 主题（<code>Bungaku</code>、<code>Midnight</code>、<code>Sepia</code>、<code>Mono</code>）、一键明暗切换与热重载 <code>style.json</code>。
    </td>
  </tr>
</table>

## 技术栈与架构概览

```mermaid
flowchart LR
  ENTRY["cmd/nonsenselit<br/>单实例互斥 · 崩溃日志"] --> MGR["internal/app Manager 与 App<br/>协同多窗口 · 书脊外壳 · 设置中心"]
  MGR <--> ED["internal/editor<br/>虚拟化所见即所得 · IME · 灯箱 · SourceMap"]
  ED <--> DOC["internal/document<br/>结构化块模型 · 事务 · 撤销栈"]
  MGR <--> IO["vault · search · prefs · merge<br/>零污染配置 · 模糊/拼音检索 · diff3 合并"]
  ED --> RENDER["tex · mermaid · imagecodec<br/>KaTeX OFL · 5 类 Mermaid 图 · WebP/SVG"]
  MGR --> EXP["pdf · docx · htmlexport<br/>纯 Go 矢量 PDF · HTML5 · DOCX"]
  MGR & ED --> MYGO["egoist/mygo Native UI<br/>macOS Metal · Windows D3D11 · Linux OpenGL"]
```

| 技术层 | 选型 | 说明 |
| --- | --- | --- |
| 语言与编译 | Go 1.27+（`CGO_ENABLED=0`） | 零 C/C++ 工具链依赖，纯 Go 单文件跨 macOS / Windows / Linux 干净交叉编译 |
| 原生界面与渲染 | [`egoist/mygo`](https://github.com/egoist/mygo) `v1.0.0-beta.9` | 原生 GPU 渲染、跨平台字形塑形（`go-text/typesetting`）、文件监听、系统对话框与原生窗口边框 |
| 编辑器与文档核心 | 自研 `internal/document` + `internal/editor` | 完整掌控 Markdown 未改块无损保真（`ImportSource`）、被动 YAML Frontmatter、UTF-16 IME 与源码双向锚点同步 |
| 外部并发合并 | 纯 Go `internal/merge` | 行级 Myers Diff + diff3 三方合并，自动归一 LF 换行并配合写盘前 CAS 哈希校验 |
| 排版与导出管线 | `internal/tex`、`mermaid`、`pdf`、`docx` | 无需无头浏览器或外部命令行，纯 Go 完成公式、图表、矢量 PDF、独立 HTML5 与 Word `.docx` 生成 |

完整 25 个包的职责划分、设计不变量、多窗口协调机制与存储边界见 [技术架构](docs/ARCHITECTURE.zh-CN.md)。

## 快速开始

### 从源码运行

**环境要求：** Go 1.27+（强制 `CGO_ENABLED=0`，无需 C/C++ 编译器）。

```powershell
# 直接运行（默认打开全新内存空白草稿）
$env:CGO_ENABLED = "0"
go run ./cmd/nonsenselit

# 打开单个或多个 Markdown 文件（或打开项目文件夹作为写作上下文）
go run ./cmd/nonsenselit path/to/note.md
go run ./cmd/nonsenselit note1.md note2.md

# 使用隔离配置目录运行（不影响日常个人配置）
$env:NONSENSELIT_HOME = "$env:TEMP\nonsenselit-dev"
go run ./cmd/nonsenselit
```

在 macOS / Linux 终端中：

```sh
CGO_ENABLED=0 go run ./cmd/nonsenselit
NONSENSELIT_HOME=/tmp/nonsenselit-dev CGO_ENABLED=0 go run ./cmd/nonsenselit
```

使用 MyGo 热重载开发运行器（默认将数据隔离在 `.mygo/data`）：

```sh
go run ./tools/dev
```

### 本地验证与打包

```sh
./tools/gofmt --check .
CGO_ENABLED=0 go run ./tools/ci version
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go test ./...
```

原生平台发行包（macOS amd64/arm64 `.dmg`、Windows amd64 MyGo 原生 NSIS 安装包与便携 `.zip`、Linux amd64/arm64 `.deb` / `.tar.gz` / Arch `.pkg.tar.zst`）可通过 [`packaging/`](packaging/README.md)（`packaging/package.ps1`、`packaging/winget/`、`packaging/release-notes.ps1`）、`go run ./tools/ci build <platform>` 与 [`.github/workflows/build.yml`](.github/workflows/build.yml) 构建。详见 [开发与构建指南](docs/DEVELOPMENT.zh-CN.md#多平台打包与-cicd-流程)。

## 文档导航

| 文档 | 内容覆盖 |
| --- | --- |
| [使用指南](docs/GUIDE.zh-CN.md)（[English](docs/GUIDE.md)） | 启动参数与多窗口协同、视图模式、公式/图表/批注、双模式图片管理、三方冲突合并、`style.json`、导出与完整快捷键 |
| [技术架构](docs/ARCHITECTURE.zh-CN.md)（[English](docs/ARCHITECTURE.md)） | 完整包目录与职责、核心设计不变量、`Manager`/`App` 多窗口模型、文档引擎与源码同步、CAS/diff3 合并与存储边界 |
| [开发与构建指南](docs/DEVELOPMENT.zh-CN.md)（[English](docs/DEVELOPMENT.md)） | 环境要求、`tools/dev` 与 `tools/gofmt`、校验门禁、无头 `ui.NewTester` 截图、CI 打包矩阵及版本与更新日志流程 |
| [更新日志](CHANGELOG.md) | 版本索引与双语变更记录（[简体中文草稿](changelog/unreleased/zh-CN.md) · [English Draft](changelog/unreleased/en-US.md)） |
| [许可证 (MIT)](LICENSE) · [第三方组件说明](third_party/README.md) | MIT 协议全文、ArcMD 上游归属声明、内嵌 KaTeX SIL OFL 1.1 字体许可及开源组件致谢 |

## 开源协议与致谢

- **开源协议**：基于 [MIT License](LICENSE) 发布（`Copyright (c) 2026 NonSenseLit contributors; Copyright (c) 2026 ArcMD contributors`）。
- **上游基础**：衍生自采用 MIT 协议的 [ArcMD](https://github.com/Ciao1019/ArcMD) 编辑器基础架构。
- **命名**：源自 Eve 的《ナンセンス文学》。
- **主要开源组件**：[`egoist/mygo`](https://github.com/egoist/mygo)（MIT）· [KaTeX Fonts](https://github.com/KaTeX/KaTeX)（SIL OFL 1.1 & MIT）· [Textus](https://github.com/CatVinci-Studio/Textus)（MIT）· [Opensource UI](https://github.com/bidyut10/opensourceui)（MIT）· [Lucide Icons](https://lucide.dev)（ISC）· [PureGo](https://github.com/ebitengine/purego)（Apache-2.0）· [`go-text/typesetting`](https://github.com/go-text/typesetting)（Unlicense / BSD-3）。完整归属与字体许可证保留于 [`third_party/README.md`](third_party/README.md)。
