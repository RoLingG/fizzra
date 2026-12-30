# Fizzra

[![Go Version](https://img.shields.io/badge/Go-1.27.3-00ADD8.svg)](https://go.dev) [![License](https://img.shields.io/badge/License-GPL--3.0-blue.svg)](LICENSE) ![Release](https://img.shields.io/github/v/release/RoLingG/fizzra?style=flat&color=orange)

面向多语言项目的轻量级代码质量审查工具。编排各语言成熟的 linter 与安全扫描器，统一解析结果并汇总成可解释的质量分，通过 Web 看板、命令行、CI 与 MCP（AI 编程助手协议）四种方式呈现。内置 **34 个分析器**，覆盖 Go / Wails、Python、JavaScript / TypeScript、Rust、Java、C#、C / C++、PHP 八种生态，外加跨语言的密钥检测、Shell / Dockerfile / GitHub Actions 与离线 IaC 配置审计。面向个人与小团队，**没有集群、没有多租户、没有权限系统——一个二进制、一个 SQLite 文件、不需要任何外部服务**。

## 特性

- **多语言与 Monorepo 多模块** —— 34 个内置分析器覆盖 8 种编程语言生态与跨语言安全 / 基础设施检查，支持单项目多子目录多语言自动识别与模块分区扫描
- **问题质量闭环与基线对比** —— 支持为问题标记「忽略 / 误报」并附带处理备注（跨复扫按指纹自动继承、评分与门禁实时重算），以及任意两次历史扫描的增量 Diff（新增 / 已修复 / 持续存在）
- **全量权威 + 可选 Git 变更增量扫描** —— 全量扫描始终为默认权威门禁；支持 CLI（`--changed` / `--base`）、MCP 与 Web 一键只扫 Git 改动文件，结果独立隔离不污染全量主趋势
- **AI 时代确定性质量裁判（MCP + 只读助手）** —— 内置纯 Go `fizzra mcp`（stdio）供 Claude Code / Codex / Cursor / GoLand AI 扫描与 `fizzra_verify` 闭环复验；Web 端提供**零 Token 离线项目级修复提示词（Prompt Pack）**与可选 BYOK 只读 AI 诊断（自动密钥脱敏、离线放行本机模型）
- **分层并发防踩踏与热调资源占用** —— 单所有者调度器自动对 Go 编译类与 JVM/V8/整仓编译器分组限流并做 Go 模块单次 `GOCACHE` 预热，避免冷扫抢核踩踏与弱机 OOM；系统页支持「低占用 / 均衡 / 自定义」三档运行时热切换，历史页点击耗时可看逐分析器性能明细
- **免 PATH 工具发现** —— 支持 `PATH`、`FIZZRA_TOOLS_DIR`、`fizzra` 同级 `tools/`、系统页自定义目录与项目本地目录多渠道自动发现，放好二进制点「重新探测」即时生效
- **项目级扫描治理与不假通过** —— 统一尊重 `.gitignore`、支持忽略测试文件与自定义忽略路径；分析器异常或未真正检查代码时强制标为不完整并否决门禁，绝不假通过
- **单二进制与精简 CLI 双轨构建** —— 默认完整单二进制内嵌 Vue 看板；另提供 `-tags noweb` 精简 CLI 二进制（`fizzra-cli-*`）供 CI 与纯命令行 / MCP 场景使用
- **Wails 专项** —— 基于 Go AST 检查生命周期钩子滥用、事件风暴与绑定面设计，且对纯 Go 项目严格隔离零误报

## 快速开始

克隆下来后**不能只跑 `go build`**：仪表盘的构建产物不入库，必须先构建前端。

```bash
# 需要 Go 1.27.3+；构建看板另需 Node 22+
go generate ./backend/internal/web/...              # 1. 构建前端，产物写进 backend/internal/web/dist/
go build -o fizzra.exe ./backend/cmd/fizzra         # 2. 编译，前端产物被 go:embed 打进去
./fizzra.exe serve                                  # 3. 启动，打开 http://127.0.0.1:8080
```

顺序不能反，`go:embed` 在编译时快照文件。跳过第一步直接编译，得到的是没有 Web UI 的纯命令行二进制。

编译后的纯命令行二进制也可以直接扫描任意支持语言的项目：

```bash
./fizzra.exe scan /path/to/your/project             # 打印分数与问题摘要
./fizzra.exe analyzers                              # 查看 34 个分析器的就绪状态与缺失安装提示
```

---

## 安全须知

Fizzra 调用各语言已有的 linter，而**部分分析器在类型检查或调用图分析阶段会构建、甚至执行被扫描项目的代码**。对来源不可信的代码库，这一点必须先想清楚。

| 分析器 | 是否执行项目代码 |
|---|---|
| `clippy` | **会**。`cargo clippy` 完整构建 crate，`build.rs` 与 proc-macro 在此阶段运行 |
| `golangci`、`go-vet`、`deadcode` | **可能**。类型检查与全程序可达性分析会加载并可能编译依赖包 |
| `roslynator` | **可能**。基于 MSBuild 加载工程文件时可能执行自定义构建目标 |
| `cargo-audit`、`osv-scanner` | 不会，只读锁文件与依赖清单 |
| `rustfmt`、`gofmt`、`staticcheck`、`gosec`、`govulncheck` | 不会，只读源码或编译缓存 |
| `ruff`、`ty`、`bandit` | 不会，只读 Python 源码 |
| `oxlint`、`biome`、`tsc`、`knip`、`depcruise`、`jscpd` | 不会，只做静态解析、类型或依赖图分析 |
| `pmd`、`spotbugs`、`phpstan`、`cppcheck`、`clang-tidy` | 不会，只读源码或已编译的字节码 |
| `gitleaks`、`shellcheck`、`hadolint`、`actionlint`、`trivy` | 不会，只读源码与配置文件 |

**扫描你信任的代码没有问题**，这些工具本来就是给开发者日常使用的。扫描**陌生来源的仓库**时请留意：

- 在容器或隔离环境里跑，不要在存有凭据的宿主机上直接扫
- 先用 `--analyzers` 只启用不执行代码的分析器：

```bash
fizzra scan ./untrusted --analyzers custom,metrics,ruff,oxlint,gitleaks
```

`--offline` 只禁止联网，**不阻止代码执行**，两者不能互相替代。

---

## 环境要求与安装

| 组件 | 版本 | 何时需要 |
|---|---|---|
| **Go** | 1.27.3 或更高 | 总是，需与 `go.mod` 的声明一致 |
| **Node.js** | 22 或更高 | 仅在构建 Web 看板时 |

**Node 只在构建看板时需要。** 只用 CLI 和 API 可以不装，二进制编译只依赖于 Go 环境本身，`serve` 会显示一个提示如何构建看板的页面。

### 构建方式

| 方式 | 产物 | 命令 |
|---|---|---|
| 完整版 | 带 Web UI 的单一二进制 | `go generate ./backend/internal/web/...` 后 `go build -o fizzra.exe ./backend/cmd/fizzra` |
| 精简 CLI（推荐 CI / MCP） | `-tags noweb` 零前端嵌入，体积更小 | `go build -tags noweb -o fizzra-cli.exe ./backend/cmd/fizzra` |
| 普通无看板编译 | 跳过 `go generate` 直接编译 | `go build -o fizzra.exe ./backend/cmd/fizzra` |

因为 `go:embed` 快照的需求，`go generate` 必须优先执行，生成前端产物以满足后端编译要求。指令写在 [`backend/internal/web/embed.go`](backend/internal/web/embed.go) 里，也可以手动分步执行：

```bash
cd frontend && npm install && npm run build   # 产物输出到 backend/internal/web/dist/
cd .. && go build -o fizzra.exe ./backend/cmd/fizzra
```

### 用 `go install` 安装

```bash
go install github.com/RoLingG/fizzra/backend/cmd/fizzra@latest
```

**这样装出来的是无看板的 CLI-only 版本。** `go install` 在模块缓存里编译，没有 `dist` 目录，`go:embed` 因此嵌不进去。没有 Node 的环境也能装、也能在 CI 里跑门禁。需要完整 Web UI 看板时请用发布产物，或按上面的方式本地构建。

### 启动服务

```bash
fizzra serve                    # 默认 127.0.0.1:8080
fizzra serve --port 9090        # 指定端口
fizzra --config my.yaml serve   # 指定配置文件
```

### 数据位置

全部在 `~/.fizzra/`（Windows 下是 `%USERPROFILE%\.fizzra\`）：

```
~/.fizzra/
├── fizzra.db        # SQLite：项目、分析记录、问题、规则、质量门禁、运行配置
└── workspace/       # 通过仓库地址注册的项目，克隆到这里
```

**本地路径注册的项目原地扫描，不复制文件。** 只有填了仓库地址的项目才需要克隆，目录名是项目 ID（`prj_xxxxxxxx`）。

克隆是 `--depth 1` 的浅克隆，只取最新一次提交。再次扫描用的是 `git fetch` 加 `git checkout`，不会重新克隆；fetch 失败时会在日志里警告并继续用已有代码扫描，所以网络不通时看到的可能是上次的代码。

工作区的位置可以用配置项 `workspace.root` 或环境变量 `FIZZRA_WORKSPACE` 改到别处。

> **删除项目不会清理 `workspace/` 下的代码。** 需要释放磁盘空间时手动删掉对应目录，或者整个删掉 `workspace/`——下次扫描会重新克隆。

删掉 `~/.fizzra/` 即完全重置。

---

## 五种使用方式

### 1. Web UI 看板（主要方式）

```bash
fizzra serve
```

| 页面 | 内容 |
|---|---|
| **Dashboard** | 总评分、问题分布、安全风险、覆盖率、评分趋势 |
| **Projects** | 项目列表，注册 / 编辑 / 拖拽排序 / 批量删除，触发与取消扫描，实时 SSE 进度 |
| **Project Detail** | 六个标签页：**问题**（待处理 / 忽略与误报分段切换、筛选排序、右侧详情抽屉、一键复制修复指令）、**概览**（含各分析器耗时条与较上次增减）、**度量**、**历史记录**（点击耗时看明细弹窗、对比上次或任选 2 条做基线 Diff、按行导出报告）、**AI 诊断**（零 Token 项目级修复提示词 + 可选 BYOK 异步深度提炼）、**设置**（多语言模块与框架切换 / 扫描过滤 / 质量门禁 / 按分类自选分析器） |
| **Rules** | 宽屏双栏规则工作台，支持开关、改等级、编写与校验自定义规则 |
| **System** | 34 个分析器就绪态与选项抽屉、**扫描并发与资源占用（低占用 / 均衡 / 自定义三档热切换）**、**AI 模型配置（BYOK，密钥不回传明文）**、多渠道免 PATH 发现说明、可视化自定义工具目录与热重探、离线模式、CI 配置模板（运行期改动均持久化到 SQLite） |

点击任意问题行（含历史 Diff 弹窗内）均可在右侧滑出详情抽屉，查看源码片段、依赖链来源（直接 / 传递依赖）、AI 单问题解读、**修复建议 before/after 对照**，并直接填写备注标记「忽略 / 误报」或「重新打开」。

### 2. 命令行扫描

```bash
fizzra scan                              # 全量扫描当前目录（默认权威模式）
fizzra scan ./my-project                 # 扫描指定目录
fizzra scan --project my-app             # 扫描已注册的项目
fizzra scan . --changed                  # 可选：仅扫当前 Git 工作区改动文件（不影响全量主评分）
fizzra scan . --changed --base main      # 可选：仅扫相对 main 分支的改动文件
fizzra scan ./app --analyzers custom,metrics,wails   # 只跑指定分析器
```

示例输出（以某个真实项目为例，数字随项目而异）：

```text
  example-project
  ────────────

  Score          87.4/100  (B+)
  Gate           passed
  Issues         50 total
                 0 critical · 1 error · 10 warning · 39 info
  Code           44 files · 16647 lines (12786 code)
  Complexity     avg 4.2 · worst 43
  Duplication    1.5%
  Duration       191ms
  Note           skipped analyzers (tool not installed): gosec, govulncheck, staticcheck
```

注意 `--config` / 配置查找：Fizzra 按 `--config` → `./fizzra.yaml` → `~/.fizzra/config.yaml` 的顺序查找，其中 `./` 指**当前终端所在工作目录**。所以在子目录里运行会静默退回内置默认值——内置默认值不含你在 `fizzra.yaml` 里写的项目专属豁免，分数和门禁结果都会不同。想复现仓库自己的基线，请在仓库根目录运行。

**扫描一个本地目录时会自动将其注册成项目**，重复扫描同一路径会复用记录（同时自动同步项目里保存的忽略测试文件与自定义忽略路径设置）。

### 3. CI 门禁

```bash
fizzra ci . --fail-on critical,error
```

退出码：**0** 通过 · **1** 门禁失败或扫描失败 · **2** 用法错误

### 4. 生成报告

```bash
fizzra report --project my-app --format html  --output report.html
fizzra report --project my-app --format json  --output report.json
fizzra report --project my-app --format sarif --output fizzra.sarif
```

| 格式 | 用途 |
|---|---|
| `text` | 终端输出（`scan` 默认） |
| `json` | 机器消费，完整问题列表 |
| `html` | **单文件自包含**，无 CDN、无网络依赖，可直接打印或作为 CI 制品 |
| `sarif` | SARIF 2.1.0，GitHub / GitLab 代码扫描内联标注 |

### 5. MCP 协议接入 AI 编程助手（确定性质量裁判）

```bash
fizzra mcp    # stdio JSON-RPC 2.0 MCP Server（可直接接入 Claude Code / Codex / Cursor / GoLand）
```

暴露 5 个只读/确定性工具与 1 条标准修复闭环 Prompt，让外部 Coding Agent 负责改代码、Fizzra 负责客观裁判与复验：

| 工具 | 作用 |
|---|---|
| `fizzra_scan` | 触发全量或可选 Git 变更（`changedOnly` / `baseRef`）扫描并返回评分与门禁摘要 |
| `fizzra_list_issues` | 按严重度、分析器、文件与状态（含忽略/误报备注）分页检索问题 |
| `fizzra_get_issue` | 获取单条问题详情、脱敏后的源码上下文与修复建议 |
| `fizzra_verify` | AI 改完代码后复扫，核验目标指纹是否消除且未引入新问题 |
| `fizzra_gate_status` | 查询最新全量扫描评分、门禁缺口与未通过条件 |

### 全部命令

```bash
fizzra help
```

```text
serve                 启动 Web 看板和 API
scan [路径|项目]       扫描并打印摘要（支持 --changed / --base 可选增量）
ci [路径|项目]         扫描，门禁失败时返回非 0
mcp                   启动 stdio MCP Server 供 AI 编程助手调用
report [路径|项目]     生成 JSON / HTML / SARIF 报告
rules                 规则列表 / 导出 / 校验
projects              项目列表
analyzers             分析器可用性
version               版本
```

通用参数：`--project` `--format` `--output` `--analyzers` `--changed` `--base` `--min-score` `--fail-on` `--timeout` `--offline` `--quiet` `--lang`

每个参数的作用、适用命令、环境变量与组合示例见 **[guide/cli.md](guide/cli.md)**。

---

## 支持的语言与分析器（共 34 个）

Fizzra 是**编排器**：除 `custom`、`metrics`、`wails` 三个内置分析器外，其余 31 个分析器调用各生态成熟工具、解析其结构化输出并汇总成统一评分。

| 生态 / 领域 | 分析器 | 说明 |
|---|---|---|
| **通用内置** | `custom`、`metrics` | 24 条内置 + 自定义正则规则（自动跳过注释与字符串）、代码规模 / 复杂度 / 重复度 / 覆盖率 |
| **跨语言安全与基础设施** | `gitleaks`、`shellcheck`、`hadolint`、`actionlint`、`trivy` | 硬编码密钥检测（尊重 `.gitignore` 与项目忽略路径）、Shell 脚本、Dockerfile、GitHub Actions、离线 IaC 配置审计（Compose / K8s / Terraform 等） |
| **Go / Wails** | `golangci`、`staticcheck`、`go-vet`、`gofmt`、`gosec`、`govulncheck`、`deadcode`、`wails` | 完整工具链 + 全程序不可达函数检测 + Wails 专项检查（纯 Go 项目自动隔离 `wails`） |
| **Python** | `ruff`、`ty`、`bandit`、`osv-scanner` | ruff 覆盖综合 lint 与安全；ty 提供高速静态类型检查；bandit 补齐 CWE 专项 SAST（已与 ruff 去重）；osv-scanner 扫描锁文件 CVE |
| **JavaScript / TypeScript** | `oxlint`、`tsc`、`biome`、`knip`、`depcruise`、`jscpd`、`osv-scanner` | oxlint（含 Vue 与可选插件）+ tsc/vue-tsc + biome（兼查 CSS）+ knip（死文件/僵尸依赖）+ depcruise（循环依赖）+ jscpd（词法级克隆）+ osv-scanner |
| **Rust** | `clippy`、`rustfmt`、`cargo-audit` | clippy 与 rustfmt 随官方工具链，cargo-audit 查 `Cargo.lock` 漏洞（含直接/传递依赖链） |
| **Java** | `pmd`、`spotbugs`、`osv-scanner` | PMD 静态审查（含 CWE）+ SpotBugs 字节码数据流缺陷 + Maven/Gradle 锁文件漏洞 |
| **C#** | `roslynator`、`osv-scanner` | 编译器诊断、.NET 内置分析器、代码质量规则 + NuGet 锁文件漏洞 |
| **C / C++** | `cppcheck`、`clang-tidy` | cppcheck 无需构建，clang-tidy 补上命令注入、内存与 CERT C 规则 |
| **PHP** | `phpstan`、`osv-scanner` | 静态类型与不可达分支检查 + Composer 锁文件漏洞 |

**按项目选择语言与框架**：新建项目或随时在项目详情「设置」页切换语言框架（如纯 Go ↔ Go + Wails）。CLI 扫描本地目录时也会按清单文件自动识别语言与框架（支持 `go.mod`、`wails.json`、`Cargo.toml`、`pyproject.toml`、`package.json`、`pom.xml`、`*.csproj`、`CMakeLists.txt`、`composer.json` 等）。

支持 **Tauri 布局**（`Cargo.toml` 在 `src-tauri/`）——自动检测会向下查一层，cargo 也在正确的目录里执行。

> **语言不支持或工具全缺失时不会假通过。** 如果一次扫描没有任何分析器真正检查过代码，扫描会明确报告 **INCOMPLETE** 并让门禁失败。

---

## 安装与免 PATH 发现外部工具

缺失的工具会被**跳过**而不是报错；装好之后能显著扩大检测面。你可以随时运行：

```bash
fizzra analyzers        # 查看 34 个分析器的就绪状态与单行安装提示
```

Fizzra 内置**统一多渠道免 PATH 工具发现**，不改系统环境变量也能直接识别工具。把单文件二进制（如 `gitleaks.exe`、`osv-scanner`、`phpstan.phar`）或解压后的发行包目录（如 `pmd-bin-*`、`spotbugs-*`）放到以下任一位置即可：

1. 系统 `PATH`
2. 自定义工具目录：在 **System 页面 → 自定义工具目录**（带可视化目录浏览器）或 `fizzra.yaml` 的 `scan.toolDirs` 中添加，目录内最多向下查 3 层子目录
3. 环境变量 `FIZZRA_TOOLS_DIR`（支持用系统路径分隔符写多个目录）
4. `fizzra` 可执行文件同级或启动目录的 `tools/`、`_tools/`、`.tools/`、`bin/`
5. 单工具环境变量 `FIZZRA_<TOOL>_HOME`（如 `FIZZRA_PMD_HOME`、`FIZZRA_SPOTBUGS_HOME`、`FIZZRA_PHPSTAN_HOME`、`FIZZRA_OSV_SCANNER_HOME`）
6. 常见包管理器用户 bin 目录自动回退（`GOBIN`、`GOPATH/bin`、`~/go/bin`、`~/.cargo/bin`、`~/.dotnet/tools`、`%APPDATA%\npm`、Python `Scripts`、`~/.local/bin`）
7. 项目本地目录（`<project>/tools/`、`_tools/`、`bin/`、`node_modules/.bin/`）

放好工具后**无需重启 Fizzra**，在 Web 看板 **System 页面**点「重新探测」即可立即刷新全部工具状态。

各语言工具安装命令、检查项开关、离线行为与检查边界，详见 **[guide/analyzers.md](guide/analyzers.md)**。

---

## 测试

- 核心黑盒 CI 套件（覆盖存储事务、评分门禁、忽略继承、Diff、增量隔离、分层并发调度器、API 脱敏/并发契约、MCP 全链路与 AI 离线守卫）：`go test -race ./backend/test/...`
- 本地全量 Go 竞态测试：`go test -race ./backend/...`
- 前端校验（双语键对齐、TypeScript、构建、挂载冒烟与主题覆盖）：`npm --prefix frontend run verify`

完整的验收流程、自扫描验证与「假通过」回归检查见 **[guide/development.md](guide/development.md)**。

---

## 配置

Fizzra 会按顺序查找：`./fizzra.yaml` → `~/.fizzra/config.yaml`。

完整带注释的示例见 [`configs/fizzra.example.yaml`](configs/fizzra.example.yaml)。仓库根目录的 `fizzra.yaml` 是本地配置，不入库。在 Web **System 页面**修改的离线开关、扫描并发档位、自定义工具目录、AI 模型配置与分析器选项会自动持久化到 SQLite，重启后保留。

```yaml
server:
  host: 127.0.0.1     # 无鉴权，默认只监听本机
  port: 8080
  mode: release       # debug | release | test

database:
  dsn: ~/.fizzra/fizzra.db

scan:
  concurrency: 0      # 0 = 按宿主机线程数自适应（clamp(NumCPU/2, 2, 8)）；也可在系统页热切换
  heavyConcurrency: 0 # 0 = 重型编译/JVM/V8 资源组自适应（≤4 线程=1，>4 线程=2）
  timeout: 10m        # 单次分析总预算
  perToolTimeout: 3m  # 单个外部工具的预算
  offline: false      # true = 禁止分析器联网（AI 助手放行 localhost），见 guide/analyzers.md
  # 额外的本地工具目录（支持 ~ 与最多 3 层解压子目录）
  # toolDirs:
  #   - ~/fizzra-tools
  # 单个分析器的设置，可选（全部合法键见 configs/fizzra.example.yaml）
  # analyzerOptions:
  #   cargo-audit:
  #     offline: "true"
  #   osv-scanner:
  #     offline: "true"
  #   ruff:
  #     style: "true"
  #     docstrings: "true"

quality:
  minScore: 70
  maxCritical: 0
  maxHigh: 0
  maxComplexity: 20
  minCoverage: 0      # 0 = 关闭覆盖度检查
```

环境变量可覆盖：
- 服务与运行：`FIZZRA_HOST`、`FIZZRA_PORT`、`FIZZRA_MODE`、`FIZZRA_DB_DSN`、`FIZZRA_WORKSPACE`、`FIZZRA_CONCURRENCY`
- 工具发现：`FIZZRA_TOOLS_DIR`、`FIZZRA_<TOOL>_HOME`（如 `FIZZRA_PMD_HOME`、`FIZZRA_SPOTBUGS_HOME`）

---

## 规则与修复建议

内置 24 条规则，零依赖开箱可用。

```bash
fizzra rules list      # 规则列表（等级、开关状态）
fizzra rules export    # 导出成 YAML 供编辑
fizzra rules check     # 校验所有正则能否编译
```

### 修复建议：每条规则都带 before/after 代码

**只报告问题不给修改方向的审查工具是半成品。** 示例会出现在**看板抽屉、独立 issue 页面、HTML 报告**里，并且**存在 issue 上而非规则上**——所以历史问题永远保留它被报出时的建议，即使规则后来改了。

在 issue 列表里带示例的行会显示绿色的 `fix available` 标记。

### 自定义规则

```yaml
rules:
  - name: no-fmt-println
    severity: warning
    message: fmt.Println left in library code
    advice: Use the project logger so output can be filtered by level.
    patterns:
      - '^\s*fmt\.Print(ln|f)\s*\('
    paths:
      - '**/*.go'
    exclude:
      - '**/*_test.go'
      - '**/cmd/**'
    enabled: true
```

也可以在 Web UI 的 **Rules** 页面创建和编辑。等级：`critical`、`error`、`warning`、`info`。

### 规则引擎的三个过滤器

正则匹配源码行本身误报率极高，所以引擎会自动处理：

1. **注释永不匹配** —— 规则不该在描述这个反模式的文档上触发（已覆盖 Go、Python、JS/TS、Rust、Java、C#、C/C++、PHP 词法）
2. **字符串字面量永不匹配** —— 否则规则会匹配到它自己的模式文本
3. **循环作用域** —— 规则可声明 `requireLoop: true`，只在循环体内报告。这让 `defer` 在循环里能报出真问题，而不会误报循环外的 `defer wg.Done()`

---

## Wails 专项检查

`wails` 分析器是这个工具相对于普通 linter 包装器的特色能力。它基于 Go AST 而非正则，因为关键问题是**调用出现在哪里**。

- **框架隔离** —— 通过 `KindScoped` 严格限定仅在 `Go + Wails` 项目启用，纯 Go 项目自动跳过，不会产生噪音；判断项目是否导入 Wails 时直接解析 `go.mod` 与 Go AST `import` 声明，避免源码注释或字符串字面量触发误判。
- **项目结构** —— `wails.json`、`frontend/`、`main.go`、`go.mod`、`.gitignore` 完整性、v1/v2 配置漂移。
- **运行时 API**：

| 检查 | 为什么重要 |
|---|---|
| 循环里调用 `EventsEmit` | 每次迭代都发事件会淹没 JS bridge，大数据量下界面直接卡死。批量发送的正确写法不会被报 |
| 未同步的 goroutine 里调用 `EventsEmit` | `OnDomReady` 之前发的事件会被静默丢弃 |
| `OnShutdown` 里调用 `EventsEmit` | 运行时正在拆除，可能 panic |
| 生命周期钩子外调用 `Window*` | 窗口 API 只在 `OnStartup` 和 `OnShutdown` 之间有效 |
| 丢弃 dialog 返回值 | dialog 返回 `(result, error)`。把用户取消当成确认是真实 bug |
| `BrowserOpenURL` 未校验 URL | `file://` 和自定义 scheme 会触达本地处理器，攻击者可控的链接等于本地代码执行。字面量的非 http URL 报 **critical** |
| 匿名 struct 作为事件载荷 | 含非导出字段的载荷在 JS 侧序列化成空对象 |

- **绑定设计** —— 统计暴露给 JavaScript 的方法数量、标记过大的接口面、标记无 nil 保护的解引用（前端可能在 `OnStartup` 前调用）、标记做了 I/O 却不返回 error 的方法。

---

## 评分与质量门禁

### 分数构成

```text
Score = 0.30·Security + 0.30·Bug risk + 0.20·Maintainability + 0.12·Complexity + 0.08·Coverage
```

每个维度都可单独解释，看板上会显示各自贡献了多少、为什么被扣分。

- **Security** —— 每个 critical 扣 22%，另加对数项，所以数量持续起作用（5 个和 500 个 critical 分数明显不同）
- **Bug risk** —— 每千行 warning 密度，参照点刻意宽松（25/千行才见底）。基于规则的工具总会报出些东西，把几条建议当严重缺陷对待，只会让人关掉工具
- **Maintainability** —— 重复度对标 25% 上限，外加对完全无注释的小幅扣分
- **Complexity** —— 平均圈复杂度，加上对最差函数的封顶扣分（Go 走 AST 精确计算，Java / C# / C++ / PHP 为词法估算值，其余未测量语言不按满分计而是自动重新归一）
- **Coverage** —— 读取 `coverage.out` / `lcov` / Cobertura / Istanbul 覆盖率报告。**Fizzra 从不运行你的测试**：扫描时执行任意项目代码是安全和可靠性问题

等级：`A+ ≥95`、`A ≥90`、`B+ ≥85`、`B ≥80`、`C ≥70`、`D ≥60`、`F`

### 质量门禁

```yaml
quality:
  minScore: 70
  maxCritical: 0
  maxHigh: 0
  maxComplexity: 20
  minCoverage: 0
```

每个项目可以在 Web UI 的「设置」页单独覆盖全局配置，并支持开启「忽略测试文件」与填写「自定义忽略路径」（双层过滤内置与外部分析器结果）。**所有失败条件都会列出，不只是第一条**，方便一次改完。

门禁失败的三种表现：Web 显示失败 · CLI 返回非 `0` · CI 阻断。

门禁还有一道**否决**：如果这次扫描没有任何分析器真正检查过代码（全部跳过或失败），或者有分析器崩溃 / 超时，即使各项指标都通过，门禁也**强制失败**。一个什么都没查的扫描报高分，比报错危险得多。

---

## CI 集成

```bash
fizzra ci . --format sarif --output fizzra.sarif --fail-on critical,error
```

现成模板与 Composite Action 都在仓库中：

- [`action.yml`](action.yml) —— 3 行接入 GitHub Actions，自动优先下载轻量 `fizzra-cli-*`（兼容旧 tag 自动回退完整包）、跑扫描、打包 SARIF / JSON / HTML 制品并上传代码扫描标注
- [`deploy/github-actions.yml`](deploy/github-actions.yml) —— 开箱可复制的完整工作流模板，按语言分成独立区块，保留自己需要的语言、删掉其余即可
- [`deploy/gitlab-ci.yml`](deploy/gitlab-ci.yml) —— GitLab CI 模板，含一个不阻断的 MR 咨询任务

两个模板都会**先上传报告再让构建失败**，SARIF 恰恰在门禁失败时最有用。

### 最小的 GitHub Actions 用法（Composite Action）

```yaml
- uses: actions/setup-go@v6
  with:
    go-version-file: go.mod

- name: Install Go linters
  run: |
    go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
    go install github.com/securego/gosec/v2/cmd/gosec@latest
    go install golang.org/x/vuln/cmd/govulncheck@latest
    echo "$(go env GOPATH)/bin" >> "$GITHUB_PATH"

- uses: RoLingG/fizzra@v0.5.0
  with:
    fail-on: critical,error
    reports: sarif,html
```

各语言在 Ubuntu Runner 上的完整安装命令与 Composite Action 参数说明，见 [`deploy/README.md`](deploy/README.md)。

### 本地 pre-commit

```sh
#!/bin/sh
# .git/hooks/pre-commit
fizzra scan . --quiet --analyzers custom,metrics --fail-on critical || {
  echo "存在 critical 问题。运行 'fizzra scan .' 查看详情。"
  exit 1
}
```

只跑始终可用的内置分析器，不依赖任何外部工具。

---

## 开发与贡献

项目结构、日常开发命令、测试方式、如何新增分析器或规则，见 **[guide/development.md](guide/development.md)**。

---

## 更多文档

| 文档 | 内容 |
|---|---|
| [guide/cli.md](guide/cli.md) | 全部命令行参数、环境变量、组合用法与退出码 |
| [guide/analyzers.md](guide/analyzers.md) | 34 个分析器一览、免 PATH 发现、工具安装、检查项开关与边界 |
| [guide/faq.md](guide/faq.md) | 常见问题：跳过、误报与忽略路径、覆盖率、配置写法 |
| [guide/design.md](guide/design.md) | 设计取舍：为什么用 SQLite 而不是 PostgreSQL |
| [guide/development.md](guide/development.md) | 开发、测试、验收清单与扩展方式 |
| [deploy/README.md](deploy/README.md) | GitHub Actions Composite Action 与 CI 语言工具矩阵 |

---

## 许可证

GNU General Public License v3.0。全文见 [`LICENSE`](LICENSE)。
