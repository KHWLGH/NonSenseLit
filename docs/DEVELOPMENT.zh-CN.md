← 返回 [README](../README.zh-CN.md) · [English](DEVELOPMENT.md) | **简体中文**

# 开发与构建指南

本文档面向参与 NonSenseLit 开发、测试、界面快照生成、多平台打包与版本发布的贡献者。

## 目录

- [环境要求](#环境要求)
- [本地运行与热重载开发](#本地运行与热重载开发)
- [格式检查与质量验证门禁](#格式检查与质量验证门禁)
- [测试体系与无头界面快照](#测试体系与无头界面快照)
- [多平台打包与 CI/CD 流程](#多平台打包与-cicd-流程)
- [提交与协作规范](#提交与协作规范)
- [版本与更新日志流程](#版本与更新日志流程)
- [第三方组件与 OFL 合规维护](#第三方组件与-ofl-合规维护)

---

## 环境要求

| 组件 | 要求 | 说明 |
| --- | --- | --- |
| **Go 工具链** | Go 1.27+（`go.mod` 锁定 `go 1.27.3`） | 全仓库强制 `CGO_ENABLED=0`，无需 GCC、Clang 或 MSVC 工具链。 |
| **MyGo API 查阅** | `go.mod` 锁定 `v1.0.0-beta.13` | 编写 UI 代码前务必通过 `go doc github.com/egoist/mygo/ui <Symbol>` 核对锁定版本的精确接口。 |
| **支持的目标平台** | macOS（`amd64`、`arm64`）、Windows（`amd64`）、Linux（`amd64`、`arm64`） | 不打包 `windows/386`：当前锁定的 MyGo 版本在该目标下会回落至无 GUI 能力的 stub 后端。 |

---

## 本地运行与热重载开发

### 直接运行

```sh
# macOS / Linux
CGO_ENABLED=0 go run ./cmd/nonsenselit

# 使用隔离配置目录（不修改个人日常 prefs.json 与缓存）
NONSENSELIT_HOME=/tmp/nonsenselit-dev CGO_ENABLED=0 go run ./cmd/nonsenselit
```

```powershell
# Windows PowerShell
$env:CGO_ENABLED = "0"
$env:NONSENSELIT_HOME = "$env:TEMP\nonsenselit-dev"
go run ./cmd/nonsenselit
```

### 热重载开发启动器（`tools/dev`）

`tools/dev` 自动调用与 `go.mod` 版本一致的 `mygo dev` 运行器，强制 `CGO_ENABLED=0` 并将数据隔离至 `.mygo/data`（若已设置 `NONSENSELIT_HOME` 则优先使用之）：

```sh
go run ./tools/dev
```

---

## 格式检查与质量验证门禁

所有检查均在 `CGO_ENABLED=0` 下执行，与 [`.github/workflows/build.yml`](../.github/workflows/build.yml) 及 [`AGENTS.md`](../AGENTS.md) 保持一致：

```sh
# 1. 绑定 go.mod 工具链版本的格式检查（格式化使用 ./tools/gofmt -w <files>）
./tools/gofmt --check .

# 2. 校验 mygo.json 版本与 internal/app.Version 一致（CI 打标时同步校验 v* Tag）
CGO_ENABLED=0 go run ./tools/ci version

# 3. 静态分析与全量测试
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go test -timeout 15m ./...

# 4. 跨平台纯 Go 编译验证
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build ./...
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
```

在 Windows PowerShell 环境下：

```powershell
$env:CGO_ENABLED = "0"
gofmt -l .                    # 确认无未格式化文件（或在 Git Bash 中运行 sh ./tools/gofmt --check .）
go run ./tools/ci version
go vet ./...
go test ./...
$env:GOOS = "linux";   $env:GOARCH = "amd64"; go build ./...
$env:GOOS = "windows"; $env:GOARCH = "amd64"; go build ./...
$env:GOOS = "darwin";  $env:GOARCH = "arm64"; go build ./...
Remove-Item Env:GOOS, Env:GOARCH
```

### 可选预提交钩子与工作流校验

- 启用仓库内置预提交格式钩子：`git config core.hooksPath .githooks`（提交前自动对暂存区的 Go 文件运行 `./tools/gofmt --check .`）。
- 校验 GitHub Actions 工作流语法：`go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7 -color`。

---

## 测试体系与无头界面快照

### 确定性自动化测试

- **纯领域单元测试**：`internal/{document,vault,search,prefs,merge,fuzzy,pinyin,fsutil,imagecodec,tex,mermaid,pdf,docx,i18n,updatecheck}` 全程不依赖窗口或 GPU 上下文，运行迅速且稳定。
- **确定性 UI 测试**：`internal/app` 与 `internal/editor` 基于 `ui.NewTester` 驱动，禁止使用 `time.Sleep`，一律通过 `Tester.Advance(...)` 推进动画、防抖计时器与过渡状态。

### 无头导出文档界面截图

[`docs/images/`](images/) 中的 6 张界面截图由 [`TestVisualSnapshotsBungakuAndMidnight`](../internal/app/snapshot_test.go) 通过无头软件帧渲染自动生成。常规 `go test ./...` 未设置 `NONSENSELIT_SNAPSHOT_DIR` 时仅做非白屏与零污染断言，不会改写文档图片。

当界面样式、主题或文案调整后，可一键重新导出全部 6 张截图（`nonsenselit-bungaku-light.png`、`nonsenselit-midnight-dark.png`、`nonsenselit-split-preview.png`、`nonsenselit-settings-appearance.png`、`nonsenselit-settings-about-zh.png`、`nonsenselit-settings-about-dark-en.png`）：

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

### 需真机人工验收的边界

自动化测试覆盖纯逻辑、布局不变量与无头帧渲染，发版前建议在真实桌面复核以下交互：

- macOS、Windows 与 Linux 上的原生标题栏安全区、窗口最大化/贴靠以及高 DPI 缩放表现。
- 中文/日文/韩文系统 IME 在正文、表格、代码块、源码模式下的组合上屏，以及组合期间外部文件变动延迟重载表现。
- 系统文件关联（`.md` / `.markdown` / `.mdx`）、从系统文件管理器拖放文件/图片以及二次启动参数转发。
- 悬浮灯箱缩放漫游流畅度，以及与其他编辑器或 Git 切换并行时的外部冲突合并体验。

---

## 多平台打包与 CI/CD 流程

打包配置与脚本由 [`mygo.json`](../mygo.json)、[`packaging/`](../packaging/README.md) 与 [`tools/ci`](../tools/ci/main.go) 协同维护：

### 本地打包目录（`packaging/`）

[`packaging/`](../packaging/README.md) 直接封装 MyGo 原生打包管线（通过 `tools/ci build` 调用 Windows 下 MyGo 内置 NSIS 3.13 安装器），同步多文件 Winget 清单（`InstallerType: nullsoft`、`Scope: user`），并提供双语 GitHub Release 正文生成器（所有产物输出至已忽略的 `dist/`）：

```powershell
# Windows x64 原生构建（调用 tools/ci + MyGo 内置 NSIS 3.13，产出安装器、便携 ZIP、SHA256SUMS 与同步 Winget 清单）
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1

# 仅生成 Windows 便携版 ZIP（向 mygo build 传入 -skip-installer，不下载 NSIS）
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1 -SkipInstaller

# 通过 MyGo 原生打包器构建其他目标平台
powershell -ExecutionPolicy Bypass -File .\packaging\package.ps1 -Platform linux/amd64

# 从 changelog/ 生成双语发布说明至 dist/release/release-notes.md
powershell -ExecutionPolicy Bypass -File .\packaging\release-notes.ps1 -Version unreleased
```

### 多平台 CI 打包（`tools/ci`）

`tools/ci` 会先校验目标平台具备真实 MyGo 原生后端（拒绝引入 `mygo/internal/unsupported`），再调用 MyGo 打包器产出发行文件并汇总至 `dist/release/`，同时生成 LF 换行的 `SHA256SUMS-<target>.txt`：

```sh
CGO_ENABLED=0 go run ./tools/ci build darwin/arm64
CGO_ENABLED=0 go run ./tools/ci build darwin/amd64
CGO_ENABLED=0 go run ./tools/ci build windows/amd64
CGO_ENABLED=0 go run ./tools/ci build linux/amd64
CGO_ENABLED=0 go run ./tools/ci build linux/arm64
```

| 目标平台 | 收集的发行产物 |
| --- | --- |
| `darwin/amd64`、`darwin/arm64` | `nonsenselit-<version>-<arch>.dmg` |
| `windows/amd64` | `nonsenselit-setup-<version>-amd64.exe`、便携包 `nonsenselit-<version>-windows-amd64.zip` |
| `linux/amd64` | `nonsenselit_<version>_amd64.deb`、`nonsenselit-<version>-linux-amd64.tar.gz`、Arch `nonsenselit-*.pkg.tar.zst`（CI 中在离线 `archlinux:base-devel` 容器内构建） |
| `linux/arm64` | `nonsenselit_<version>_arm64.deb`、`nonsenselit-<version>-linux-arm64.tar.gz` |

在 [`.github/workflows/build.yml`](../.github/workflows/build.yml) 中，推送 `v*` 标签将自动执行：
1. `check` 作业（`go mod verify`、`tools/ci version`、`tools/gofmt --check`、`go vet`、`go test`、`actionlint`）。
2. 五平台 `package` 矩阵（并在 Linux 运行大小写敏感文件系统 `internal/vault` 测试，在 Windows 运行全量测试）。
3. `release` 作业：校验全部 5 份 `SHA256SUMS-*.txt` 并合并为 `SHA256SUMS.txt`，先以草稿方式创建 GitHub Release 并上传全部产物，确认完整后再正式公开。

### 启用签名增量自动更新（`mygo keygen`）

在 [`mygo.json`](../mygo.json) 尚未配置签名公钥时，应用会自动降级为通过 `internal/updatecheck` 查询 GitHub Releases 并提供「前往下载页」入口。如需开启 MyGo 原生签名增量更新、启动异常自动回滚及跨版本更新日志聚合：

1. 在本地受信任设备一次性生成密钥对（**私钥绝不提交至 Git**）：
   ```sh
   CGO_ENABLED=0 go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 keygen
   # 可选：同时生成混合抗量子密钥（如 ML-DSA-65）
   # CGO_ENABLED=0 go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 keygen -algorithm ml-dsa-65
   ```
2. 将公钥内容与更新日志桥接路径写入 [`mygo.json`](../mygo.json)：
   ```json
   "updates": {
     "publicKey": "<mygo-update.pub 的内容>",
     "github": "KHWLGH/NonSenseLit",
     "changelog": "dist/CHANGELOG.updates.md",
     "deltas": 3
   }
   ```
   执行 `tools/ci build` 时会自动汇总 `changelog/<version>/en-US.md`（预发布构建自动回退读取 `changelog/unreleased/en-US.md`）生成 `dist/CHANGELOG.updates.md`，在不改动根 [`CHANGELOG.md`](../CHANGELOG.md) 单索引结构的前提下，让 `mygo build` 自动内嵌跨版本发布说明。
3. 将私钥 `mygo-update.key` 的内容存入 GitHub 仓库 Secrets 的 `MYGO_UPDATER_PRIVATE_KEY`（如启用抗量子混合签名，另配 `MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65` / `MYGO_UPDATER_PRIVATE_KEY_SLH_DSA_SHA2_128S`）。[`.github/workflows/build.yml`](../.github/workflows/build.yml) 已将上述密钥与 `GH_TOKEN` 透传至 `tools/ci build`，自动产出并收集 `update-<target>.json`、签名 `.tar.gz` 归档与 `*.delta` 差量补丁。

---

## 提交与协作规范

- 严格守住 **领域/UI 隔离**（纯领域包禁止导入 `mygo`）与 **零项目目录污染** 两条红线。
- 交付前请运行格式检查、`go vet`、`go test` 与跨平台 `go build`，确认 `git status` 未混入临时配置目录或 `dist/` 产物。
- 行为、快捷键、设置项、存储契约或构建流程发生变更时，同步更新中英文 `docs/`（`GUIDE`、`ARCHITECTURE`、`DEVELOPMENT`）、`README.md` / `README.zh-CN.md` 以及 `changelog/unreleased/{en-US,zh-CN}.md`。

---

## 版本与更新日志流程

仓库采用「**单索引 + 分版本双语正文**」的更新日志组织方式：

- 根目录 [`CHANGELOG.md`](../CHANGELOG.md) 仅维护 `<!-- releases:start -->` 与 `<!-- releases:end -->` 之间的版本索引。
- 各版本完整正文分别存放在 `changelog/<version>/zh-CN.md` 与 `changelog/<version>/en-US.md`。
- 正文内的相对链接以该文件所在目录为基准（例如 `../../docs/GUIDE.zh-CN.md` 或 `../../docs/GUIDE.md`）。

### 日常开发

- 同步维护 [`changelog/unreleased/zh-CN.md`](../changelog/unreleased/zh-CN.md) 与 [`changelog/unreleased/en-US.md`](../changelog/unreleased/en-US.md)，统一按以下四个小节记录用户可感知的改动与关键边界调整：
  - `新增` / `Added`
  - `变更` / `Changed`
  - `修复` / `Fixed`
  - `性能与维护` / `Performance & Maintenance`

### 准备正式版本

1. 整理校对 `changelog/unreleased/{zh-CN,en-US}.md`，归档至 `changelog/<version>/zh-CN.md` 与 `changelog/<version>/en-US.md`（首行保留语言互链，一级标题使用 `# <version> - YYYY-MM-DD`）。
2. 在根目录 [`CHANGELOG.md`](../CHANGELOG.md) 的 `<!-- releases:start -->` 下方插入新的 `## [<version>] - YYYY-MM-DD` 条目，保留顶部的 `## [Unreleased]` 入口，并将两份 `changelog/unreleased/` 草稿重置为 `# Unreleased`。
3. 同步更新以下位置的版本号：
   - [`mygo.json`](../mygo.json)（`"version"`）
   - [`internal/app/app.go`](../internal/app/app.go)（`const Version = "..."`）
   - [`packaging/winget/*.yaml`](../packaging/winget/NonSenseLit.NonSenseLit.yaml)（`PackageVersion` 与下载链接）
   - [`README.md`](../README.md) 与 [`README.zh-CN.md`](../README.zh-CN.md) 中的版本徽章与更新日志链接
4. 依次通过 `CGO_ENABLED=0 go run ./tools/ci version`、`./tools/gofmt --check .`、`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`、跨平台编译验证与 `packaging/release-notes.ps1 -Version <version>` 预览后，再提交发布并推送 `v<version>` 标签。

> [!NOTE]
> 普通功能开发与文档维护**不自动升版、不归档历史日志、不自动打 Tag**，仅在明确准备发版时执行上述归档步骤。

---

## 第三方组件与 OFL 合规维护

- 根目录 [`LICENSE`](../LICENSE) 必须同时保留 NonSenseLit 与 ArcMD 的 MIT 版权与许可声明。
- 保留 [`third_party/README.md`](../third_party/README.md) 及全部随包许可文本（`third_party/katex/OFL.txt`、`third_party/katex/LICENSE`、`third_party/textus/LICENSE`、`third_party/opensourceui/LICENSE`），它们已通过 [`mygo.json`](../mygo.json) 中的 `"resources": ["LICENSE", "third_party"]` 自动纳入发行包。
- `internal/editor/fonts/` 下内嵌的六套 KaTeX TrueType 字体须保持未修改状态并遵循 SIL OFL 1.1 保留字体名要求，任何源码或二进制分发均需保留对应许可声明。
- 在 `go.mod` 中新增或升级第三方 Go 依赖时，核查许可证兼容性并酌情同步更新 `third_party/README.md` 与 [`internal/app/settings.go`](../internal/app/settings.go) 中的 `openSourceCredits`。

---

[← 使用指南](GUIDE.zh-CN.md) · [← 技术架构](ARCHITECTURE.zh-CN.md) · [返回主页](../README.zh-CN.md)
