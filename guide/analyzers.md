# 分析器与外部工具

Fizzra 内置 **34 个分析器**，其中 31 个编排各生态外部工具，其余 3 个（`custom`、`metrics`、`wails`）是零依赖内置实现。**缺失的工具会被跳过，不会导致扫描失败**——但装上它们能显著扩大检测面。

查看当前就绪状态：

```bash
fizzra analyzers
```

`STATUS` 有三种状态：`ready` 表示工具已在全局探测渠道就绪（独立二进制或已验证可运行的 Python 模块），`project` 表示全局未安装但可通过 `npx` 按项目调用目标仓库 `node_modules/.bin` 里的本地版本，`missing` 表示未找到。`REQUIRES` 是它依赖的工具，`—` 表示无需外部工具。

```text
  ANALYZER       CATEGORY           STATUS     REQUIRES
  ────────────────────────────────────────────────────────────
  actionlint     lint               ready      actionlint
  bandit         security           ready      bandit
  cargo-audit    vulnerability      ready      cargo-audit
  clang-tidy     bugrisk            ready      clang-tidy
  clippy         lint               ready      cargo
  cppcheck       bugrisk            ready      cppcheck
  custom         custom             ready      —
  deadcode       maintainability    ready      deadcode
  depcruise      architecture       ready      depcruise
  gitleaks       security           ready      gitleaks
  go-vet         lint               ready      go
  gofmt          lint               ready      gofmt
  golangci       lint               ready      golangci-lint
  gosec          security           ready      gosec
  govulncheck    vulnerability      ready      govulncheck
  hadolint       lint               ready      hadolint
  jscpd          maintainability    ready      jscpd
  knip           maintainability    ready      knip
  metrics        metrics            ready      —
  osv-scanner    vulnerability      ready      osv-scanner
  oxlint         lint               ready      oxlint
  phpstan        bugrisk            ready      phpstan
  pmd            lint               ready      pmd
  roslynator     lint               ready      roslynator
  ruff           lint               ready      ruff
  rustfmt        lint               ready      cargo
  shellcheck     lint               ready      shellcheck
  spotbugs       security           ready      spotbugs
  staticcheck    lint               ready      staticcheck
  trivy          security           ready      trivy
  ty             correctness        ready      ty
  wails          wails              ready      —
  biome          lint               project    biome (via npx)
  tsc            correctness        project    npx (project)
```

列表之后会逐个打印分析器说明，最后汇总缺失工具及安装提示。

---

## 免 PATH 多渠道工具发现与热重探

不同生态的外部工具分发形态各异：有的走包管理器（`go install`、`pip`、`npm`、`cargo`、`dotnet`），有的直接从 GitHub Releases 下载单文件二进制（`gitleaks`、`osv-scanner`、`shellcheck`、`hadolint`、`actionlint`、`trivy`、`phpstan.phar`）或解压即用的发行目录（`pmd-bin-*`、`spotbugs-*`）。

Fizzra 将所有外部工具的查找收口到统一的多渠道顺序（见 `backend/internal/analyzer/tool_discovery.go`），**无需修改系统 `PATH` 也能直接识别**：

### 全局渠道（按顺序查找）

1. 系统 `PATH`
2. 自定义工具目录：来自 `fizzra.yaml` 的 `scan.toolDirs` 或 Web **System 页面 → 自定义工具目录**（支持绝对路径、相对路径、`~` 与目录浏览器选择），目录内最多向下查 **3 层**解压子目录（如 `pmd-bin-7.x/bin/`）
3. 环境变量 `FIZZRA_TOOLS_DIR`（支持用系统路径分隔符拼多个目录，同样支持 3 层子目录）
4. `fizzra` 可执行文件所在目录及当前工作目录的自身目录、`bin/`，以及 2 层内名为 `tools/`、`_tools/`、`.tools/` 的目录
5. 单工具目录环境变量 `FIZZRA_<TOOL>_HOME`（将工具名转大写并把 `-` 替换为 `_`，例如 `FIZZRA_PMD_HOME`、`FIZZRA_SPOTBUGS_HOME`、`FIZZRA_PHPSTAN_HOME`、`FIZZRA_OSV_SCANNER_HOME`）
6. 常见包管理器用户 bin 目录自动回退：`GOBIN`、`GOPATH/bin`、`~/go/bin`、`~/.cargo/bin`、`~/.dotnet/tools`、Windows `%APPDATA%\npm`、Python `Scripts`、`~/.local/bin`

### 项目级渠道（单项目预检与扫描时追加）

- `<project>/` 下 2 层内名为 `tools/`、`_tools/`、`.tools/` 的目录（内部同样支持 3 层解压子目录）
- `<project>/bin/` 与 `<project>/` 根目录下的单文件二进制
- `<project>/node_modules/.bin/`

> **装完工具无需重启 Fizzra。** 如果 Web 看板正在运行，把二进制放到 `tools/` 或在 **System 页面**添完自定义工具目录后，直接点「重新探测」即可清空路径缓存并刷新全部 34 个分析器的就绪状态（系统页改动会自动持久化到 SQLite）。

> **免改名直放**：`osv-scanner` 与 `hadolint` 在探测时同时兼容 GitHub Releases 原始平台文件名（如 `osv-scanner_windows_amd64.exe`、`hadolint-windows-x86_64.exe`），下载后放进工具目录即可使用，不必手动重命名。

---

## 安装缺失的工具

```bash
# Go（go vet 和 gofmt 随工具链提供）
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
go install honnef.co/go/tools/cmd/staticcheck@latest
go install github.com/securego/gosec/v2/cmd/gosec@latest
go install golang.org/x/vuln/cmd/govulncheck@latest
go install golang.org/x/tools/cmd/deadcode@latest

# Python
pip install ruff ty bandit

# JavaScript / TypeScript（tsc 必须装在项目内，其余支持全局或项目本地）
npm install --save-dev typescript vue-tsc
npm install -g oxlint @biomejs/biome knip dependency-cruiser jscpd

# Rust（clippy 和 rustfmt 随工具链，用 rustup 添加）
rustup component add clippy rustfmt
cargo install cargo-audit --locked

# Java（PMD 和 SpotBugs 是解压即用的发行包）
# 从 GitHub Releases 解压后放入 <fizzra>/tools/，或设 FIZZRA_PMD_HOME / FIZZRA_SPOTBUGS_HOME

# C#（.NET 全局工具，会自动探测 ~/.dotnet/tools）
dotnet tool install --global Roslynator.DotNet.Cli

# C / C++
apt install cppcheck clang-tidy        # Debian / Ubuntu（clang-tidy 也可 pip install clang-tidy）

# PHP（下载 phpstan.phar 放入工具目录，或设 FIZZRA_PHPSTAN_HOME，需 PHP 7.4+）

# 跨语言安全与基础设施（均可直接从 GitHub Releases 下载单文件放入 <fizzra>/tools/）
# osv-scanner : https://github.com/google/osv-scanner/releases
# gitleaks    : https://github.com/gitleaks/gitleaks/releases
# shellcheck  : https://github.com/koalaman/shellcheck/releases
# hadolint    : https://github.com/hadolint/hadolint/releases
# actionlint  : https://github.com/rhysd/actionlint/releases   （也支持 go install github.com/rhysd/actionlint/cmd/actionlint@latest）
# trivy       : https://github.com/aquasecurity/trivy/releases
```

> **`tsc` 必须装在被扫描项目里，而不是全局。** `tsc` 分析器通过 `npx --no-install` 调用被扫描项目自己 `node_modules` 中的编译器（`.vue` 项目会自动识别 `vue-tsc`），确保检查的是项目真实依赖的 TypeScript 版本。Biome 的 npm 包名是 **`@biomejs/biome`**（不带作用域的 `biome` 是废弃的 0.3.x 旧包）。

> **`pip install` 安装的 Python 工具常常不在 PATH 上**（Windows 上常落到 `%APPDATA%\Python\Python3xx\Scripts`）。Fizzra 一方面会自动扫描 Python `Scripts` 目录，另一方面会对 `ruff` / `ty` / `bandit` 回退调用 `python -m <module>`，因此开箱即可显示 `ready`。

---

## 需要联网的分析器与离线模式

以下三个依赖漏洞扫描器默认需要访问远程通告库：**网络不通时它们不是快速失败，而是会一直等到连接超时**，把两秒的扫描拖成一分钟。

Fizzra 提供**离线模式**，三处都能配置：

```bash
fizzra scan ./my-project --offline          # 单次扫描
```

```yaml
# fizzra.yaml
scan:
  offline: true                             # 全局
  analyzerOptions:
    cargo-audit:
      offline: "true"                       # 也可只针对某个分析器
    osv-scanner:
      offline: "true"
```

Web 界面在 **System 页面**提供运行时离线开关，切换后即时生效并持久化到 SQLite，无需重启。

不同分析器在离线模式下的行为有所区别：

| 分析器 | 离线时的行为 | 结果 |
|---|---|---|
| `cargo-audit` | 继续运行，使用本地通告快照（`--no-fetch`） | **仍报问题**，依据本地快照（首次需联网跑一次建立缓存）；实测耗时从 ~3.0s 降到 ~0.9s |
| `osv-scanner` | 继续运行，使用本地 OSV 缓存（`--offline`） | **仍报问题**，无网络请求（同样依赖本地已有缓存） |
| `govulncheck` | 完全跳过，并写明跳过原因 | **不报问题**，计入「跳过」；因其无本地库模式，对着过期库报 Go 漏洞反而更危险 |
| `trivy` | **始终离线运行**（使用内嵌 Rego 规则库，附带 `--skip-check-update` / `--disable-telemetry`） | 无需联网即可审计 IaC 配置 |

---

## 分析器检查项开关

部分检查属于团队风格约定或高噪音扩展规则，因此以**逐分析器开关**暴露。所有开关都可在 Web **System 页面**直接切换（自动写入 SQLite），也可以写在 `fizzra.yaml` 的 `scan.analyzerOptions` 下（未知键或拼写错误会在启动时被拒绝并提示最接近的正确拼写）。

### Python：`ruff`（8 组，默认全部关闭）与 `bandit`

| 分析器 | 开关 | 默认 | 覆盖内容 |
|---|---|---|---|
| `ruff` | `style` | 关闭 | 行长度、空白、空行等格式（映射为 `info`，不影响默认门禁） |
| `ruff` | `docstrings` | 关闭 | 缺失或格式不符的 docstring |
| `ruff` | `annotations` | 关闭 | 缺失类型标注 |
| `ruff` | `copyright` | 关闭 | 缺失版权头声明 |
| `ruff` | `naming` | 关闭 | PEP 8 命名规范 |
| `ruff` | `pandas` | 关闭 | pandas 反模式 |
| `ruff` | `quotes` | 关闭 | 引号风格一致性 |
| `ruff` | `todo` | 关闭 | TODO 注释格式 |
| `bandit` | `includeTests` | 关闭 | 是否一并扫描测试目录与 `test_*.py`（受项目级「忽略测试文件」覆盖） |

> 实测（真实 Python 项目，只开 `ruff.style`）：问题数从 129 增至 356，多出的 227 条格式发现均映射为 `info`，不阻断默认质量门禁。
>
> **跨分析器去重**：`ruff`（`S*` 规则）与 `bandit`（`B*` 规则）在 `exec`、`eval`、`pickle`、`marshal`、不安全 TLS / YAML、命令注入、SQL 注入、Jinja / Mako 模板等核心规则上有重叠。Fizzra 在 `registry.go` 中按同一规则族自动合并同一行发现，保留较高严重级，不会双重刷屏。

### JS / TS：`oxlint`、`biome`、`knip`、`depcruise`、`jscpd`

| 分析器 | 开关 | 默认 | 覆盖内容 |
|---|---|---|---|
| `oxlint` | `vuePlugin` | **开启** | 启用 `--vue-plugin`（额外 31 条 `.vue` 模板规则；`<script>` 块无论开关都会检查） |
| `oxlint` | `suspicious` | 关闭 | `-W suspicious`，捕获高概率缺陷或可疑写法 |
| `oxlint` | `perf` | 关闭 | `-W perf`，捕获可避免的运行时分配与低效写法 |
| `oxlint` | `promise` | 关闭 | `--promise-plugin`，检查 async / Promise 漏返回与反模式 |
| `oxlint` | `import` | 关闭 | `--import-plugin`，检查 ES 模块导入正确性与导出一致性 |
| `oxlint` | `react` | 关闭 | `--react-plugin`，检查 JSX 与 React Hooks 规则 |
| `oxlint` | `a11y` | 关闭 | `--jsx-a11y-plugin`，检查 JSX/TSX 的 ARIA 与语义化可访问性 |
| `oxlint` | `node` | 关闭 | `--node-plugin`，检查 Node.js 运行时最佳实践 |
| `biome` | `css` | **开启** | 检查 `.css` 样式表（不支持 `.scss`/`.less`，详见下方边界说明） |
| `knip` | `unusedExports` | 关闭 | 报告全项目未被引用的导出函数 / 变量（组件库与动态入口项目误报较多，按需开启） |
| `knip` | `unusedTypes` | 关闭 | 报告未被引用的 TypeScript 导出类型 / 接口 / 枚举 |
| `depcruise` | `orphans` | 关闭 | 报告既不导入也不被导入的孤儿模块 |
| `depcruise` | `typeOnlyCycles` | 关闭 | 是否将纯 `import type` 组成的循环依赖也纳入报告（编译期擦除，默认忽略） |
| `jscpd` | `includeTests` | 关闭 | 是否检测 `*.test.*`、`*.spec.*`、`__tests__/**` 中的重复代码块（受项目级「忽略测试文件」覆盖） |

### Go 与跨语言：`deadcode`、`gitleaks`、`trivy`、漏洞扫描器

| 分析器 | 开关 | 默认 | 覆盖内容 |
|---|---|---|---|
| `deadcode` | `includeTests` | 关闭 | 传入 `-test`，把测试函数也计入调用图入口（受项目级「忽略测试文件」覆盖） |
| `deadcode` | `includeGenerated` | 关闭 | 传入 `-generated`，连同自动生成文件中的不可达函数一并报告 |
| `gitleaks` | `redact` | **开启** | 传入 `--redact`，入库与导出报告前自动脱敏真实密钥片段 |
| `trivy` | `includeDockerfile` | **开启** | 包含 Dockerfile 规则；若已启用 `hadolint` 并希望避免规则重叠，可关闭此项让 Trivy 专注 Compose / K8s / Terraform |
| `cargo-audit` / `osv-scanner` | `offline` | 关闭 | 仅针对该分析器启用离线缓存模式 |
| `cargo-audit` / `osv-scanner` | `scoredTransitive` | 关闭 | 是否将**传递依赖**漏洞计入加权质量分（见下方说明） |
| `govulncheck` | `offline` | 关闭 | 仅跳过 `govulncheck` 而不影响其他分析器 |

配置文件写法示例（全部合法键另见 [`configs/fizzra.example.yaml`](../configs/fizzra.example.yaml)）：

```yaml
scan:
  analyzerOptions:
    ruff:
      style: "true"
      docstrings: "true"
    oxlint:
      vuePlugin: "true"
      suspicious: "true"
      promise: "true"
    trivy:
      includeDockerfile: "false"
```

---

## 34 个分析器一览

| 分析器 | 适用语言 / 范围 | 分类 | 检查内容 | 外部依赖 |
|---|---|---|---|---|
| `custom` | **全部语言** | `custom` | Web UI 或 `fizzra.yaml` 定义的 24 条内置与自定义正则规则（自动跳过注释与字符串） | 无 |
| `metrics` | **全部语言** | `metrics` | 代码规模、文件体积排行、圈复杂度、重复率、测试面与覆盖率解析 | 无 |
| `gitleaks` | **全部语言** | `security` | 规则 + 熵值检测硬编码密钥、API Token 与私钥；自动尊重 `.gitignore`、项目自定义忽略路径并跳过二进制归档 | `gitleaks` |
| `shellcheck` | **全部语言**（有 `.sh`/`.bash`/`.ksh` 时运行） | `lint` | Shell 脚本未引号变量、命令注入、语法陷阱与可移植性 | `shellcheck` |
| `hadolint` | **全部语言**（有 `Dockerfile*` 时运行） | `lint` | Dockerfile 安全隐患、未锁版本标签、缓存层级与 `RUN` Shell 检查 | `hadolint` |
| `actionlint` | **全部语言**（有 `.github/workflows/*.yml` 时运行） | `lint` | GitHub Actions 语法、表达式、runner 名称与脚本注入隐患 | `actionlint` |
| `trivy` | **全部语言**（有 IaC 清单时运行） | `security` | 离线 `trivy config` 审计 Dockerfile、Compose、Kubernetes、Helm、Terraform、Bicep 安全误配 | `trivy` |
| `wails` | Go（**仅 `kind == "wails"`**） | `wails` | Wails 项目结构、运行时 API 误用与绑定面设计（纯 Go 项目自动隔离；通过 `go.mod` 与 AST `import` 精确判断） | 无 |
| `gofmt` | Go | `lint` | 标准格式化检查 | `gofmt` |
| `go-vet` | Go | `lint` | 编译器接受的可疑写法（Printf 动词、遗漏 cancel、不可达代码等） | `go` |
| `golangci` | Go | `lint` | 综合静态分析聚合（未使用代码、错误处理、风格等） | `golangci-lint` |
| `staticcheck` | Go | `lint` | 深度缺陷分析、API 弃用与代码简化建议 | `staticcheck` |
| `gosec` | Go | `security` | 注入、弱加密、硬编码凭据、不安全权限等 OWASP 规则 | `gosec` |
| `govulncheck` | Go | `vulnerability` | 依赖中按调用图可达的 Go CVE | `govulncheck` |
| `deadcode` | Go | `maintainability` | 从 `main` 包出发的全程序 RTA 可达性分析，找出跨包死函数（纯库模块零误报） | `deadcode` |
| `ruff` | Python | `lint` | 正确性、导入、复杂度、安全（`S*` 规则族）与 8 组可选规范 | `ruff` |
| `ty` | Python | `correctness` | Astral 出品的高速 Python 静态类型检查（未解析导入、参数类型、属性错误等） | `ty` |
| `bandit` | Python | `security` | PyCQA Bandit 专项 SAST（含 CWE 编号与置信度评级，与 `ruff` 重叠规则自动去重） | `bandit` |
| `osv-scanner` | JS/TS、Python、Java、PHP、C# | `vulnerability` | 扫描多语言锁文件与依赖清单中的 CVE / GHSA；支持 npm 与 Composer 直接/传递依赖区分 | `osv-scanner` |
| `oxlint` | JS/TS | `lint` | 正确性、Vue 插件及可选 suspicious/perf/promise/import/react/a11y/node 插件 | `oxlint` |
| `tsc` | JS/TS | `correctness` | 项目本地 TypeScript / `vue-tsc` 静态类型检查（需 `tsconfig.json`） | `npx` |
| `biome` | JS/TS / **CSS** | `lint` | 正确性、可疑写法与 `.css` 样式表检查，补足 oxlint 默认未启用的规则 | `biome` |
| `knip` | JS/TS | `maintainability` | 全项目死文件、未使用或未声明的 `package.json` 依赖、未解析导入（兼容 Knip v5/v6） | `knip` |
| `depcruise` | JS/TS | `architecture` | 零配置模块依赖图与循环依赖检测（规范化去重 `A→B→A`，兼容 v15/v16+） | `depcruise` |
| `jscpd` | JS/TS / Vue / 样式 | `maintainability` | 词法 Token 级复制粘贴与代码克隆检测（独立临时目录输出，不污染被扫仓库） | `jscpd` |
| `clippy` | Rust | `lint` | 官方工具链正确性、可疑写法、性能与惯用法检查 | `cargo` |
| `rustfmt` | Rust | `lint` | 官方格式化检查 | `cargo` |
| `cargo-audit` | Rust | `vulnerability` | `Cargo.lock` 依赖漏洞（RustSec / CVE），附直接/传递依赖链 | `cargo-audit` |
| `pmd` | Java | `lint` | 错漏倾向、最佳实践、性能、并发、设计与安全六大类（含 CWE） | `pmd` |
| `spotbugs` | Java | `security` | 字节码数据流缺陷（空指针、资源泄漏、硬编码凭据等，需先构建） | `spotbugs` |
| `roslynator` | C# | `lint` | 编译器诊断、.NET 内置分析器与代码质量规则 | `roslynator` |
| `cppcheck` | C/C++ | `bugrisk` | 内存泄漏、越界、悬垂指针等缺陷（无需构建） | `cppcheck` |
| `clang-tidy` | C/C++ | `bugrisk` | 命令注入、悬垂指针、内存泄漏与 CERT C 规则 | `clang-tidy` |
| `phpstan` | PHP | `bugrisk` | 未定义方法与属性、传参类型不符、不可达分支 | `phpstan` |

> **传递依赖漏洞默认不计入加权分（`cargo-audit` 与 `osv-scanner` 同口径）。** 间接依赖常被上游版本锁死，强行扣分会让团队无论怎么改自己的业务代码都无法达标。排除的只是**加权分**：问题照常展示、带**直接 / 传递依赖**来源徽标（悬停查看依赖链），也照常受 `maxCritical` / `maxHigh` 门禁约束。需要纳入评分时，可打开 `cargo-audit.scoredTransitive` 或 `osv-scanner.scoredTransitive`。

> **忽略路径的双层过滤。** 无论是项目根目录的 `.gitignore`、默认跳过目录（`.git`、`.idea`、`node_modules`、`vendor`、`dist`、`build` 等）、还是项目详情「设置」页配置的**自定义忽略路径（`ignorePaths`）**与**忽略测试文件（`ignoreTests`）**，都会先在 `FileSet` 构建阶段跳过，并在引擎汇总全部外部分析器结果时再做一遍统一兜底过滤——即使外部工具自行遍历了整个目录，命中忽略规则的发现也会被剔除，不会污染问题列表、评分与门禁。

> **检查深度与修复示例。** 每条问题都会展示所在行的源码片段（底层工具不在 JSON 中提供源码文本时由 Fizzra 回读补齐）。**before/after 修复对比**只在工具自身输出机器可读替换文本时提供（目前为 `ruff`、`clippy` 与内置规则），其余工具只显示源码和原始建议，不会替工具猜测补丁。

> **自定义规则适用于全部 8 种语言。** 规则引擎会按项目语言匹配对应的注释符、字符串字面量与块作用域词法（涵盖 Go、Python、JS/TS、Rust、Java、C#、C/C++、PHP），因此 `paths: ['**/*.py']`、`paths: ['**/*.java']` 等自定义规则都能避开注释与字符串误报。

---

## 样式检查的边界

**CSS 有检测，Sass/Less 没有。** Biome 只解析 `.css`，不支持预处理器方言。当前覆盖情况：

| 文件 | 负责分析器 | 覆盖内容 |
|---|---|---|
| `.css` | `biome` + `jscpd` | 属性名拼写、重复声明、`!important`、空规则块、选择器特异性、重复样式块 |
| `.scss` / `.less` / `.sass` | `jscpd`（仅克隆） | 无 lint 规则覆盖 |
| `.vue` 内的 `<style>` 块 | `jscpd`（仅克隆） | Biome 整体跳过 `.vue` 路径（见下） |

> **为什么 Biome 跳过 `.vue` 文件：** Biome 没有 Vue SFC 解析器，会把 `<script setup>` 里仅在 `<template>` 中使用的绑定全部误报为未使用（实测本项目前端 123 条诊断中 106 条来自 `.vue`，其中 99 条是此类误报）。`.vue` 的模板 lint 由 `oxlint --vue-plugin` 覆盖，类型检查由 `vue-tsc` 覆盖，重复块由 `jscpd` 覆盖。

---

## 覆盖率文件

Fizzra **从不运行你的测试**，而是自动识别流水线已生成的覆盖率报告：

| 格式 | 常见生成方式 |
|---|---|
| Go profile | `go test -coverprofile=coverage.out ./...` |
| lcov | `cargo llvm-cov`、Istanbul、`cargo tarpaulin` |
| Cobertura XML | `coverage.py`、`cargo tarpaulin` |
| Istanbul JSON | Jest、Vitest、nyc |

---

## 跨语言评分的边界

| 维度 | 覆盖情况 |
|---|---|
| 安全性 / 缺陷风险 / 可维护性 | **全部语言**（基于问题计数与文本度量） |
| 覆盖率 | **全部语言**（多格式自动识别） |
| 复杂度 | **Go**：基于 `go/ast` 精确计算；**Java / C# / C++ / PHP**：剥离注释与字符串后的词法近似估算（界面标注为估算值）；**Rust / Python / JS**：显示 `not measured` |

> **未测量的维度不会被算成满分。** 当某个维度未测量时，该维度权重置零、其余维度重新归一，避免项目因信息更少而反而拿高分。
