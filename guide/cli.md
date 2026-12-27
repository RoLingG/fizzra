# 命令行参数参考

`scan`、`ci`、`report` 共享大部分参数，`ci` 额外提供门禁与 CI 集成开关，`serve` 提供服务监听参数。所有命令都支持 `--help` 查看即时说明。

## 全局参数（必须写在子命令之前）

```bash
fizzra -c ./custom.yaml scan .
fizzra --verbose serve
```

| 参数 | 说明 |
|---|---|
| `-c`, `--config <file>` | 指定配置文件（默认按 `./fizzra.yaml` → `~/.fizzra/config.yaml` 查找） |
| `-v`, `--verbose` | 开启 debug 级别日志 |
| `-h`, `--help` | 打印帮助信息 |

> 全局参数放在子命令之后会报错并提示正确位置，例如 `fizzra --config my.yaml scan .`。

## `serve` 专用参数

```bash
fizzra serve --port 9090
fizzra serve --host 0.0.0.0 --port 8080
```

| 参数 | 说明 |
|---|---|
| `--host` / `--addr` | 监听地址（默认 `127.0.0.1`） |
| `-p`, `--port` | 监听端口（默认 `8080`） |

## 目标（`scan` / `ci` / `report`）

```bash
fizzra scan                      # 当前目录
fizzra scan ./my-app             # 指定路径，自动注册成项目
fizzra scan --project my-app     # 已注册的项目，按名字或 ID
```

路径和 `--project` / `-p` 二选一。给本地路径时，若目录尚未注册会即时按清单文件自动探测语言与框架并注册；重复扫描同一路径复用原记录（同时沿用该项目在 Web 看板里保存的「忽略测试文件」与「自定义忽略路径」配置）。

同名目录会追加哈希后缀区分（如 `app-afdeef`），在 CI 流水线中对同一批扫描继续导出报告时，请使用 `--print-project` 输出的实际项目名而不是目录名。

## `--format` / `-f`

| 值 | 说明 |
|---|---|
| `text` | 终端摘要，`scan` 与 `ci` 的默认值 |
| `json` | 完整问题列表与度量，适合机器消费 |
| `html` | 单文件自包含报告，无网络依赖 |
| `sarif` | SARIF 2.1.0，GitHub / GitLab 代码扫描内联标注 |

`ci` 和 `scan` 默认 `text`，`report` 默认 `html`。

```bash
fizzra scan . --format json --output scan.json
fizzra ci . --format sarif --output fizzra.sarif
```

## `--output` / `-o`

不写则输出到 stdout，写了则写入目标文件（父目录会自动创建）。

```bash
fizzra report --project my-app --format html --output reports/index.html
```

配合 `--format text` 会报错拒绝——`text` 仅用于终端摘要输出。

## `--analyzers`

逗号分隔的分析器名，只跑指定的子集。省略时按项目配置（若有自定义默认分析器）或当前语言与框架适用的全部分析器运行。

```bash
fizzra scan . --analyzers custom,metrics                      # 仅跑内置规则与度量，零外部依赖
fizzra scan . --analyzers golangci,staticcheck,deadcode       # 只跑指定的 Go 分析器
fizzra ci . --analyzers custom,metrics --fail-on critical     # pre-commit 常用组合
```

拼错分析器名或指定了不适用于当前项目的分析器会明确报错并列出可用项，不会静默忽略。

## `--fail-on`（仅 `ci`）

逗号分隔的严重度，命中即失败。默认 `critical,error`。

```bash
fizzra ci . --fail-on critical                    # 最宽松，只要没有严重缺陷就通过
fizzra ci . --fail-on critical,error              # 默认
fizzra ci . --fail-on critical,error,warning      # 最严格，告警也会阻断
```

`info` 不能用于 `--fail-on`——它按定义是提示性的；拼写错误会被严格拒绝。

## `--min-score`（仅 `ci`）

覆盖配置文件与项目门禁里的最低分，低于它即失败。

```bash
fizzra ci . --min-score 80
fizzra ci . --fail-on critical --min-score 90     # 两条路径同时生效，任一不达标即失败
```

## `--timeout`

整次扫描的总时间预算，默认 `15m`。超时会把本次扫描标记为不完整并触发门禁失败。

```bash
fizzra ci . --timeout 5m
```

单个外部工具的预算由配置里的 `scan.perToolTimeout` 控制（默认 `3m`），两者取较小值。

## `--offline`

禁止分析器访问网络：

- `cargo-audit` 改用本地 RustSec 快照（`--no-fetch`）
- `osv-scanner` 改用本地 OSV 缓存（`--offline`）
- `govulncheck` 直接跳过并写明跳过原因（无本地库模式）
- `trivy` 本身始终离线运行

```bash
fizzra scan . --offline
```

在无外网出口的环境下建议默认开启，避免漏洞扫描器卡到 socket 超时。

## `--quiet` / `-q`

只打印摘要行，不输出逐文件的问题列表。

```bash
fizzra scan . --quiet
```

## `--lang`（`ci` / `report`）

控制 HTML 报告的界面文案语言，取值 `en`（默认）或 `zh`。JSON、SARIF、text 不受影响。

```bash
fizzra report --project my-app --lang zh --output 报告.html
```

## `--no-gate`（仅 `ci`）

无论门禁是否通过都退出 `0`，适合初次接入观察基线。

```bash
fizzra ci . --no-gate
```

## `--allow-skipped`（仅 `ci`）

仅放宽「分析器因外部工具未安装而被跳过」这一种不完整情形。以下两种情况**仍然失败**：

- 某个分析器崩溃或超时——那是运行异常，不是缺工具
- 整次扫描没有任何分析器实际跑起来——什么都没检查

```bash
fizzra ci . --allow-skipped
```

## `--print-project`（仅 `ci`）

在输出中附带固定格式的 `fizzra-summary: score=... gate=... project=...` 契约行，供 CI 脚本或 GitHub Composite Action（[`action.yml`](../action.yml)）可靠提取评分、门禁状态与实际注册项目名。

## 环境变量

环境变量优先级高于 `fizzra.yaml`，低于显式命令行参数：

| 变量 | 作用 |
|---|---|
| `FIZZRA_HOST` | 覆盖 `server.host` |
| `FIZZRA_PORT` | 覆盖 `server.port`（`1–65535`） |
| `FIZZRA_MODE` | 覆盖 `server.mode`（`debug` / `release` / `test`） |
| `FIZZRA_DB_DSN` | 覆盖 `database.dsn` |
| `FIZZRA_WORKSPACE` | 覆盖 `workspace.root` |
| `FIZZRA_CONCURRENCY` | 覆盖 `scan.concurrency` |
| `FIZZRA_TOOLS_DIR` | 额外外部工具目录，支持按系统路径分隔符写多个目录（目录内查 3 层子目录） |
| `FIZZRA_<TOOL>_HOME` | 指定单个工具的安装目录（如 `FIZZRA_PMD_HOME`、`FIZZRA_SPOTBUGS_HOME`、`FIZZRA_PHPSTAN_HOME`、`FIZZRA_OSV_SCANNER_HOME`） |

## 退出码

| 码 | 含义 |
|---|---|
| `0` | 成功，`ci` 表示门禁通过 |
| `1` | `ci` 门禁失败，或扫描本身无法完成 |
| `2` | 用法错误：未知命令、未知参数、未知格式或非法严重度 |

`scan` 不因发现问题而返回 `1`，可直接放在「只报告不阻断」的流水线步骤里。

## 组合示例

```bash
# CI：产出 SARIF 给代码扫描，严格门禁
fizzra ci . --format sarif --output fizzra.sarif --fail-on critical,error --min-score 80

# 本地快速检查：只跑零外部依赖的内置分析器
fizzra scan . --analyzers custom,metrics --quiet

# 离线机器上扫描并生成中文 HTML 报告
fizzra scan . --offline --format html --output report.html
fizzra report --project my-app --lang zh --output 报告.html

# monorepo：分别扫描子目录，各自产出报告
fizzra ci services/api --format json --output api.json
fizzra ci services/web --format json --output web.json
```

## `fizzra mcp`（AI 编程代理 MCP Server）

将 Fizzra 作为标准 stdio MCP Server 接入 Claude Code、Codex、Cursor、GoLand AI 等编码代理，提供确定性扫描、结构化问题查询、源码上下文读取与定向复扫裁判（日志固定写 `stderr`，不污染 `stdout` JSON-RPC 协议流）：

```bash
fizzra mcp              # 启动 stdio MCP Server
fizzra mcp --offline    # 离线模式启动（禁止分析器联网）
```

在 MCP 客户端配置中只需注册单二进制路径即可：

```json
{
  "mcpServers": {
    "fizzra": {
      "command": "fizzra",
      "args": ["mcp"]
    }
  }
}
```

暴露的 5 个核心工具与 1 条内置工作流 Prompt（`fizzra_fix_workflow`）：

| 名称 | 作用 |
|---|---|
| `fizzra_scan` | 对本地目录或已注册项目执行确定性扫描，返回评分、门禁与跳过/失败明细 |
| `fizzra_list_issues` | 按严重度、分析器、规则、文件、状态与 `newOnly` 精确筛选问题 |
| `fizzra_get_issue` | 获取单条问题的完整诊断上下文、带行号安全源码窗口（防越界与 `.env`/密钥过滤）及同文件关联问题 |
| `fizzra_verify` | 改码后仅重跑受影响的分析器做客观复扫裁判，不覆盖看板完整扫描基线，坚持不假通过 |
| `fizzra_gate_status` | 返回质量门禁各项阈值与当前实际违例清单 |
