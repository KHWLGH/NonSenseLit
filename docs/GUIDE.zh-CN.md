← 返回 [README](../README.zh-CN.md) · [English](GUIDE.md) | **简体中文**

# 使用指南

本文档面向 NonSenseLit 日常写作者，涵盖启动方式与多窗口协同、书脊工作区与三种视图模式、富文本与公式/图表/手绘批注、相对链接与快速切换、双模式图片管理、外部修改三方合并、主题与 `style.json` 定制、纯 Go 导出及完整快捷键。

## 目录

- [启动方式、命令行参数与多窗口协同](#启动方式命令行参数与多窗口协同)
- [工作区界面与视图模式](#工作区界面与视图模式)
- [Markdown 写作、公式、Mermaid、代码与手绘批注](#markdown-写作公式mermaid代码与手绘批注)
- [相对链接、快速切换与同目录搜索](#相对链接快速切换与同目录搜索)
- [双模式图片管理与悬浮灯箱](#双模式图片管理与悬浮灯箱)
- [外部修改防护与三方合并](#外部修改防护与三方合并)
- [主题、style.json 与设置项](#主题stylejson-与设置项)
- [纯 Go 多格式导出（PDF / HTML / DOCX）](#纯-go-多格式导出pdf--html--docx)
- [快捷键速查表](#快捷键速查表)
- [数据路径与常见问题](#数据路径与常见问题)

---

## 启动方式、命令行参数与多窗口协同

NonSenseLit 采用 **Typora 风格的协同多窗口模型**：同一原生进程可同时管理多个独立文档窗口（各自拥有独立的编辑器状态、大纲、视图模式、滚动位置与文件监听），摆脱浏览器式多标签栏干扰。

### 命令行参数与环境变量

| 参数 / 环境变量 | 行为说明 |
| --- | --- |
| *(无参数)* | 默认打开全新的内存空白草稿（若在「设置 → 通用 → 启动行为」中设为「恢复上次文档」，则自动恢复 `lastFile`）。 |
| `<file.md> ...` | 打开一个或多个 `.md` / `.markdown` / `.mdx` 文件（兼容 `file://` URI）。多个文件各自以错位独立窗口打开；若目标文件已在某窗口打开，则直接聚焦该窗口而非重复打开。 |
| `<folder>` | 打开文件夹作为当前写作上下文（支持目录内快速切换、相对链接与搜索，不在侧栏堆砌文件树）。 |
| `--new-window` / `-n` | 强制新建一个空白草稿窗口，不恢复上次文档。 |
| `--new-process` | 跳过单实例互斥锁，以完全独立的操作系统进程启动。 |
| `NONSENSELIT_HOME=<dir>` | 覆写配置与缓存目录（默认 `UserConfigDir/NonSenseLit`），并与主实例隔离运行，适合多配置或测试隔离。 |

```sh
# 在协同多窗口中同时打开两篇 Markdown 文档
nonsenselit notes/draft.md notes/outline.md

# 向当前运行中的实例请求新建一个空白草稿窗口
nonsenselit --new-window

# 使用独立配置目录运行
NONSENSELIT_HOME=/tmp/nonsenselit-work nonsenselit
```

### 多窗口与内存草稿机制

- **内存空白草稿**：启动程序或按 `Ctrl+N` 新建文档时，草稿仅存在于内存中，在手动保存（`Ctrl+S`）前不会在磁盘生成任何临时文件。
- **空白窗口无缝复用**：若当前窗口是一个未输入任何内容的空白草稿，打开新文档时会自动复用该窗口，避免残留无用空窗。
- **跨窗口实时同步**：切换主题、界面语言、快捷键、偏好设置或编辑 `style.json` 后，改动会实时广播至全部已打开窗口，且不存在 `prefs.json` 并发写冲突。
- **文件关联与拖放**：各平台发行包已自动注册 `.md`/`.markdown`/`.mdx` 文件关联；在 Windows 上（同时支持安装版与便携 ZIP 版），还可直接在「设置 → 通用 → 文件关联」中一键写入当前用户的默认应用注册项并拉起系统「默认应用」设置。将 `.md`/`.markdown`/`.mdx` 文件拖入窗口可直接打开；拖入图片则按当前[双模式图片管理策略](#双模式图片管理与悬浮灯箱)自动插入。

---

## 工作区界面与视图模式

NonSenseLit 采用**书脊期刊式（Book-Spine Editorial）工作区**：左侧全高目次书脊搭配右侧无页眉纯纸画布、居中眉题、随滚动浮现的墨线与克制的底部页脚。

### 界面元素导览

- **无页眉纯纸画布**：正文直接从纸面开始，没有 Notion 式的封面、图标或属性悬停条。外部文档自带的 YAML Frontmatter（`--- ... ---`）会被被动无损保留，并可在源码模式直接编辑。
- **纯目次书脊侧栏（`Ctrl+Shift+L` / `Ctrl+\`）**：专注展示当前文档的实时标题大纲，支持当前章节高亮追踪、点击平滑跳转、拖拽标题重排整节内容，以及右边缘拖拽调宽（`180`–`480` DIP）。展开/收起全程零抖动，左上角侧栏与历史按钮保持静止不动。
- **居中眉题与同目录切换器**：点击顶栏居中文档标题即可弹出轻量菜单，快速切换同目录其他 Markdown 文档、最近文档，或执行重命名、在文件管理器中显示与移至回收站。
- **右上角快捷工具**：快速切换/搜索（`Ctrl+P`）、一键**浅色 / 深色模式柔和切换**（在 `Midnight` 与你偏好的浅色主题之间无缝往返）以及**更多操作（`···`）**菜单。
- **克制页脚状态栏（`Ctrl+Alt+B`）**：左侧提供**源码**、**分屏**与**左右互换**快捷芯片；右侧展示保存状态、字数与预计阅读时间、非 100% 缩放一键复位，以及源码模式下的换行符切换（`LF` / `CRLF`）。进入专注模式（`F8`）时自动平滑隐藏。

### 三种同步视图模式

| 视图模式 | 快捷键 | 说明 |
| --- | --- | --- |
| **所见即所得纯纸模式** | 默认 | 无干扰原生渲染画布，支持行内即时排版与未触及块字节级保真（`ImportSource`）。 |
| **源码模式** | `Ctrl+/` | 带行号栏与语法高亮的原生 Markdown 源码编辑器，支持源码内查找替换与换行符切换。 |
| **分屏实时预览** | `Ctrl+Alt+/` 或 `Ctrl+Shift+\` | 源码与渲染纸面并排显示，支持光标/滚动双向锚点同步、可拖拽分割线（`25%`–`75%`）及**左右互换分屏**（可从状态栏、更多菜单或命令面板触发）。 |

### 专注写作与阅读控制

- **专注模式（`F8` / `Ctrl+Shift+Enter`）**：自动收起侧栏与状态栏，并淡化非当前段落（可在 `prefs.json` 中通过 `noDim` 关闭淡化）。
- **打字机模式（`F9`）**：输入时始终将当前编辑行保持在屏幕垂直居中位置。
- **页面宽度与页面缩放**：支持 **窄（680）**、**适中（820）**、**宽（1040）** 与 **全宽（`Ctrl+Alt+P`）** 四档栏宽，以及 `50%`–`200%`（`10%` 步进）等比缩放（`Ctrl+=` / `Ctrl+-` / `Ctrl+0`）。

<table>
  <tr>
    <td width="50%" align="center">
      <img src="images/nonsenselit-split-preview.png" alt="分屏实时预览界面" /><br />
      <sub>分屏实时预览（源码语法高亮、可拖拽分割线与实时渲染同步）</sub>
    </td>
    <td width="50%" align="center">
      <img src="images/nonsenselit-settings-about-zh.png" alt="设置与关于页面" /><br />
      <sub>设置中心与内置「关于」页（版权信息与开源致谢）</sub>
    </td>
  </tr>
</table>

---

## Markdown 写作、公式、Mermaid、代码与手绘批注

NonSenseLit 直接读写标准 `.md`、`.markdown`、`.mdx` 文件，并通过 `ImportSource` 确保未经修改的块在保存时保持原样：

- **标准与 GFM Markdown**：1–6 级标题、段落、粗体/斜体/下划线/删除线/行内代码、引用块、有序/无序/任务清单、分割线、表格（支持对齐、单元格底色、行上移/下移与单元格内嵌图片）、脚注、折叠块与 GitHub Alerts（`> [!NOTE]`、`[!TIP]`、`[!IMPORTANT]`、`[!WARNING]`、`[!CAUTION]`）。
- **被动保留 YAML Frontmatter**：文件开头的 `--- ... ---` 元数据块在所见即所得编辑过程中全程无损保留，切至源码模式（`Ctrl+/`）即可自由修改。
- **原生 LaTeX 数学公式（`$...$` 与 `$$...$$`）**：由纯 Go 排版引擎 `internal/tex` 搭配六套内嵌 KaTeX TrueType 字体（`Main`、`Math`、`AMS`、`Size1`）本地渲染，无任何 JS 引擎依赖。
- **原生 Mermaid 图表**：由纯 Go 布局引擎 `internal/mermaid` 离线渲染 5 大类图表：
  - `flowchart` / `graph`（完整支持嵌套 `subgraph` 子图）
  - `sequenceDiagram`（时序图）
  - `stateDiagram` / `stateDiagram-v2`（状态图）
  - `timeline`（时间线）
  - `xychart-beta` / `xychart`（柱状/折线图）
- **多语言语法高亮代码块**：逐行增量词法分析器支持 20+ 种语言，包括 Go、Rust、Zig、C/C++/C#、Java、Kotlin、Swift、Dart、JavaScript/JSX、TypeScript/TSX、Python、Ruby、PHP、Lua、Shell（`sh`/`bash`/`zsh`）、Dockerfile、JSON/JSONC、YAML、TOML、Terraform/HCL、GraphQL、Protobuf、SQL、HTML/XML/SVG、CSS/SCSS/Less、Markdown 与 Mermaid；支持代码块自动换行开关与粘贴代码自动格式化。
- **12 种手绘文字批注**：通过 `<span data-mark="..." data-mark-color="...">` 提供自然手绘笔触渲染，涵盖：`wavy`（波浪线）、`circle`（圈出）、`highlight`（荧光笔）、`underline`（手绘下划线）、`line`（直线）、`dotted`（点状下划线）、`double`（双下划线）、`strike`（手绘删除线）、`cross`（打叉）、`arrow`（箭头）、`bracket`（括号）与 `box`（方框），可在「设置 → 外观与主题」中开关打开时的手绘动画。

---

## 相对链接、快速切换与同目录搜索

- **标准 Markdown 相对链接**（不使用私有 `[[双链]]` 语法）：
  - 文档内锚点跳转：`[小节](#heading-slug)`
  - 跨文档相对链接：`[指南](./other.md)` 或 `[小节](../sub/other.md#heading)`
  - 外部链接（`https://`、`mailto:` 等）自动交由系统默认程序打开。
  - 若目标文档已在另一个 NonSenseLit 窗口中打开，点击链接会直接聚焦该窗口并定位到指定标题锚点。
- **路径补全与自动维护**：输入 `](` 触发当前目录的模糊 + 中文拼音路径补全；重命名或移动文档时自动重算并更新相关相对链接。
- **前进 / 后退历史**：通过 `Alt+Left` / `Alt+Right`（或 `Ctrl+[` / `Ctrl+]`）以及左上角历史按钮在已访问的文档与标题锚点间往返。
- **快速切换文档 / 命令面板（`Ctrl+P` / `Ctrl+K`）**：
  - 在同一弹窗内以模糊与拼音匹配检索**已打开窗口**、**同目录 Markdown 文档**与**应用命令**。
  - 输入前缀 `>` 可仅检索命令。
- **同目录搜索和替换（`Ctrl+Shift+F`）**：基于增量 mtime 索引与磁盘缓存实现目录级全文检索（实时覆盖内存未保存修改），支持区分大小写与批量替换。

---

## 双模式图片管理与悬浮灯箱

在「设置 → 图片管理」中可按工作流选择图片策略：

| 策略 | 配置键（`imageInsertMode`） | 行为说明 |
| --- | --- | --- |
| **原位引用（默认）** | `in-place` | 直接以相对路径引用项目目录内已有图片而不复制文件；移动 `.md` 文档时自动重算相对路径，不动原图。可选开启「外部图片自动复制」（`imageCopyExternal`，默认开启），拖入目录外图片时自动拷入资源目录以防断链。 |
| **集中管理** | `assets` | 将插入的图片统一复制到指定资源目录，并基于 SHA-256 哈希自动去重。 |

### 资源目录与剪贴板设置

- **资源文件夹位置（`imageAssetsStyle`）**：
  - `./assets`（`assets`）— 文档同级 `assets` 目录
  - `${name}.assets`（`filename.assets`）— 按文档名独立的资源目录
  - `/assets`（`root-assets`）— 项目根目录 `assets`
- **剪贴板截图保存位置（`imageClipboardFallback`）**：原位模式下粘贴截图时，可选择存入资源目录（`assets`）或直接存放在文档同级目录（`same-dir`）。
- **未命名草稿图片暂存与自动迁移**：在未保存草稿中粘贴的图片会先暂存于 `ConfigDir/cache/untitled-images`，保存文档后自动迁移至本地资源目录并重写为干净的相对路径。
- **并排图片与表格内嵌图片**：纯多图行及 HTML flex/grid/div 图片容器自动水平并排展示（无尺寸照片等高对齐、显式宽度按比例排版，同时保留小徽章自然换行）；Markdown 与 HTML 表格内的图片支持准确列宽估算、悬停放大角标、双击看图与右键菜单。
- **SVG 徽章内嵌图标、Data URI 与在线资源刷新**：原生支持 Shields.io、Badgen、Satori/Awesome MyGo 等内嵌矢量/位图 `<image>` 的 SVG 徽章及直接 `data:image/...` 图片的编辑渲染、灯箱查看与导出；按 **重新加载**（`Ctrl+R` 或顶栏「更多 `···` → 重新加载」）可在重载磁盘文档的同时携带 `Cache-Control: no-cache`（支持系统代理）强制刷新文档内所有在线图片与动态徽章，离线时自动保留缓存画面避免闪烁。
- **悬浮编辑灯箱**：双击任意图片（或点击悬停放大按钮）即可在随主题融合的半透明纸墨灯箱中查看，支持 `5%`–`800%` 平滑缩放、拖拽漫游与最高 `2048px` 高清 SVG 栅格化。

---

## 外部修改防护与三方合并

NonSenseLit 针对与 AI 编程助手、Git 切换分支、云盘同步及其他外部编辑器并行工作的场景构建了多层数据保护：

1. **文件监听与无感自动重载**：当磁盘文件发生外部变动且当前编辑器无未保存修改时，自动静默重新加载（若正在使用中文 IME 组合输入，则延迟至上屏后再检查，绝不打断输入）。
2. **写盘前 CAS 校验**：每次写入磁盘前都会核对磁盘文件的 SHA-256 哈希是否仍与上次同步基线（`baseText` / `diskHash`）一致，彻底杜绝自动保存静默覆盖外部改动。
3. **纯 Go Myers/diff3 自动合并（`internal/merge`）**：若本地与外部同时修改了同一文件，先以 `baseText` 为共同祖先执行行级三方合并；只要改动行不重叠，便自动无损合并而不打断写作。
4. **逐块对比与合并弹窗**：仅当双方在同一区域产生真正冲突时，顶部浮现冲突提示条，提供三项安全操作：
   - **对比与合并…**：打开逐块合并弹窗，显示已自动合并的变更数，并允许对每处冲突独立选择**保留当前**、**采用磁盘**、**两者都保留（当前在前）**或**两者都保留（磁盘在前）**；应用保存前会再次校验磁盘未被二次改动。
   - **重新载入磁盘版本**：放弃本地未保存更改并采用磁盘文件。
   - **保留当前内容并保存**：明确以当前编辑器内容覆盖磁盘文件。

---

## 主题、`style.json` 与设置项

按 `Ctrl+,`（macOS：`Cmd+,`）打开设置中心，包含五个标签页：

1. **通用**：界面语言（`跟随系统` / `简体中文` / `繁體中文` / `English`）、启动行为（`新建空白文档` / `恢复上次文档`）、自动保存（`700ms` 防抖）、默认换行符（`自动` / `LF` / `CRLF`）、中英文自动加空格、括号与引号自动配对、底部状态栏显示、复制为纯文本，以及（Windows 专属）**文件关联**快捷入口（支持一键注册当前用户 `HKCU` 的 `.md` / `.markdown` / `.mdx` 关联并打开系统 `ms-settings:defaultapps` 默认应用设置，兼容安装版与便携版，并支持一键取消注册）。
2. **外观与主题**：
   - **四套内置主题（两浅两深，明暗切换分别记忆偏好的浅/深主题）**：
     - **Bungaku（冷白纸墨 · 默认浅色）**：冷白纸面（`#FAFBFC`）· 碳黑字色（`#101114`）· 钴蓝点缀（`#264BD9`）
     - **Midnight（反色暗幕 · 高对比深色）**：漆黑暗幕（`#0D0E11`）· 冷白字色（`#EFEFF3`）· 电光蓝（`#426AEF`）
     - **Newsprint（旧刊新闻纸 · 低眩光浅色，旧配置 `sepia` 自动迁移）**：干爽灰米报纸（`#EFECE3`）· 炭墨字色（`#1E1D1A`）· 校对红（`#B83428`）
     - **Graphite（石墨铅灰 · 零彩柔和深色，旧配置 `mono` 自动迁移）**：哑光石墨灰（`#1D1E22`）· 铅银字色（`#E2E4E9`）· 纯无彩色反选（`#E6E8EE`）
   - 正文字体（**无衬线 / 衬线 / 楷体 / 等宽**）、页面宽度（**窄 / 适中 / 宽 / 全宽**）、字号（设置内 `12`–`26` px，`prefs.json` 支持 `12`–`28` px）、手绘批注动画、代码块自动换行，以及 **`style.json` 打开 / 重载**。
3. **图片管理**：双模式插入策略、外部图片自动复制、剪贴板截图位置与资源文件夹位置。
4. **快捷键**：点击任意命令键帽录制新快捷键（按 `Esc` 取消），支持一键恢复全部默认绑定。
5. **关于**：版本信息、MIT 许可证标识、专属的**去 GitHub 给个 Star** 按钮（直达 `https://github.com/KHWLGH/NonSenseLit`）、一体化**软件更新**卡片（支持 MyGo 签名增量自动更新与启动异常自动回滚，并在未签名或包管理器安装环境下自动降级为 GitHub Releases 版本检测；内嵌更新日志预览、下载进度与取消、跳过/恢复版本、启动自动检查、Beta 预发布通道开关，以及可自定义的 **GitHub 加速**地址配置，支持 `gh-proxy` 前缀与 `{url}`/`{path}` 模板、一键连通性测速和失败自动回退直连，同时保持所有更新包强制校验 Ed25519 签名），以及可点击跳转的开源致谢清单。

### 自定义 `style.json`

在「设置 → 外观与主题」点击 `style.json` 旁的**打开**按钮（或直接编辑 `UserConfigDir/NonSenseLit/style.json`）。窗口处于活跃状态时，程序每 `1.5` 秒自动检测变更并热重载至所有窗口。

支持的顶层排版字段：`boldWeight`、`headingWeight`、`tableHeaderWeight`（`400`–`900`），`tableAlign`、`tableHeaderAlign`（`"left"` / `"center"` / `"right"`）。

`"light"` 与 `"dark"` 调色板支持的颜色字段（兼容 `#RGB`、`#RGBA`、`#RRGGBB`、`#RRGGBBAA`、`rgb(...)`、`rgba(...)`）：
`paper`、`text`、`muted`、`headingText`、`boldText`、`accent`、`tableHeader`、`tableHeaderText`、`tableLine`、`tableStripe`、`highlight`、`highlights`、`textColors`、`cellFills`、`codeFill`、`codeBorder`、`codeText`、`inlineCodeFill`、`inlineCodeText`、`inlineTexFill`、`texBlockFill`、`quoteBar`。

```json
{
  "boldWeight": 600,
  "headingWeight": 600,
  "tableAlign": "left",
  "light": {
    "paper": "#FAF8F4",
    "accent": "#C93B2B"
  },
  "dark": {
    "paper": "#16161A",
    "accent": "#E85645"
  }
}
```

---

## 纯 Go 多格式导出（PDF / HTML / DOCX）

可通过顶栏「更多（`···`）→ 导出文档」或命令面板（`Ctrl+P` → `>`）导出，全程不依赖外部命令行或无头浏览器：

| 格式 | 核心引擎 | 导出特性 |
| --- | --- | --- |
| **矢量 PDF**（`Ctrl+Shift+E`） | `internal/pdf` | A4 矢量排版、内嵌 Unicode 与 KaTeX Type 3 字形子集、分级目录书签、可点击文档内外链接以及栅格/SVG 图片嵌入。 |
| **独立 HTML** | `internal/editor/htmlexport.go` | 单文件自包含 HTML5，内置 Bungaku（浅色）与 Midnight（深色）双套 CSS（随 `prefers-color-scheme: dark` 自适应），以及内联 SVG Mermaid 图表与代码高亮。 |
| **Word（`.docx`）** | `internal/docx` | 标准 OOXML 文档，包含标题样式、行内富文本、表格、内嵌图片与原生 OMML 数学公式（必要时自动回退 PNG）。 |

---

## 快捷键速查表

在 macOS 上请将下表中的 `Ctrl` 替换为 `Cmd`（`⌘`）。所有快捷键均可在「设置 → 快捷键」中自定义，或在 `prefs.json` 的 `"keys"` 字段中配置（设为 `"none"` 可解绑）。

### 窗口、文件与导航

| 命令 | 默认快捷键 |
| --- | --- |
| 新建文档 | `Ctrl+N` |
| 新建窗口 | `Ctrl+Shift+N` |
| 打开文档… | `Ctrl+O` |
| 保存 | `Ctrl+S` |
| 另存为… | `Ctrl+Shift+S` |
| 关闭窗口 | `Ctrl+W` |
| 重新加载（磁盘文档与在线图片/徽章） | `Ctrl+R` |
| 快速切换文档 / 命令面板 | `Ctrl+P` / `Ctrl+K` |
| 同目录搜索和替换 | `Ctrl+Shift+F` |
| 后退 | `Alt+Left` / `Ctrl+[` |
| 前进 | `Alt+Right` / `Ctrl+]` |
| 导出 PDF | `Ctrl+Shift+E` |
| 设置 | `Ctrl+,` |

### 视图与布局

| 命令 | 默认快捷键 |
| --- | --- |
| 收起 / 展开大纲侧边栏 | `Ctrl+Shift+L` / `Ctrl+\` |
| 切换源码模式 | `Ctrl+/` |
| 切换分屏实时预览 | `Ctrl+Alt+/` / `Ctrl+Shift+\` |
| 专注模式 | `F8` / `Ctrl+Shift+Enter` |
| 打字机模式 | `F9` |
| 显示 / 隐藏状态栏 | `Ctrl+Alt+B` |
| 切换全宽显示 | `Ctrl+Alt+P` |
| 放大页面 | `Ctrl+=`（macOS 同时支持 `Cmd+Shift+=`） |
| 缩小页面 | `Ctrl+-` |
| 重置页面缩放（`100%`） | `Ctrl+0` |

### 编辑与排版

| 命令 | 默认快捷键 |
| --- | --- |
| 粗体 | `Ctrl+B` |
| 斜体 | `Ctrl+I` |
| 下划线 | `Ctrl+U` |
| 删除线 | `Ctrl+Shift+X` |
| 行内代码 | `Ctrl+E` |
| 清除样式 | `Ctrl+Shift+\` *（可自定义）* |
| 复制为纯文本 | `Ctrl+Shift+C` |
| 正文（`H0`） | `Ctrl+Alt+0` |
| 标题 1–6 | `Ctrl+1` – `Ctrl+6` |
| 查找 | `Ctrl+F` |
| 查找和替换 | `Ctrl+Shift+H` |
| 在下方新建段落 | `Ctrl+Enter` |
| 上移行 / 块 | `Alt+Up` |
| 下移行 / 块 | `Alt+Down` |

---

## 数据路径与常见问题

### 配置与缓存目录

NonSenseLit 绝不在用户项目文件夹内写入任何隐藏文件，所有应用状态均集中存放在 `ConfigDir`：

| 操作系统 | 默认 `ConfigDir` 路径 |
| --- | --- |
| **Windows** | `%APPDATA%\NonSenseLit` |
| **macOS** | `~/Library/Application Support/NonSenseLit` |
| **Linux** | `${XDG_CONFIG_HOME:-~/.config}/NonSenseLit` |

目录内容说明：
- `prefs.json` — 偏好设置、主题、双模式图片策略、最近文档/项目与按项目保存的会话状态（经 `internal/fsutil` 原子写盘）。
- `style.json` — 可选自定义排版与浅/深色配色覆盖。
- `cache/` — 磁盘持久化增量搜索索引缓存、远程图片缓存与未命名草稿暂存图片。
- `crash.log` — 自动捕获的运行时 panic 与启动致命错误日志（上限 `1 MiB`，不可写时自动回退至系统临时目录）。

### 常见问题

- **为什么左侧侧边栏只显示大纲，没有文件树？**
  NonSenseLit 有意将左侧书脊专注留给当前文档的实时**目次大纲**以减少写作分心。需要切换同目录文档时，可直接点击顶栏居中文档标题、按 `Ctrl+P`（支持模糊与拼音检索）或按 `Ctrl+Shift+F` 全目录搜索。
- **如何查看或编辑 YAML Frontmatter？**
  按 `Ctrl+/` 切换源码模式（或 `Ctrl+Alt+/` 进入分屏模式）即可直接编辑文档开头的 `--- ... ---` 元数据块；在所见即所得模式下已有 Frontmatter 会被静默且无损地保留。
- **如何在不干扰日常配置的前提下测试或使用独立工作配置？**
  通过环境变量指定 `NONSENSELIT_HOME=/path/to/temp-dir` 启动即可。这会完整隔离 `prefs.json`、`style.json` 与缓存，并自动跳过主实例单实例锁。

---

[技术架构 →](ARCHITECTURE.zh-CN.md) · [开发与构建 →](DEVELOPMENT.zh-CN.md) · [返回主页](../README.zh-CN.md)
