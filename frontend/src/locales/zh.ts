import type en from './en'

// 只约束键、放开值，直接标 typeof en 会要求值相等
type Catalogue<T> = {
  [K in keyof T]: T[K] extends string ? string : Catalogue<T[K]>
}

// 按 en.ts 的形状标注，漏翻的键会在 typecheck 报错
const zh: Catalogue<typeof en> = {
  nav: {
    dashboard: '总览',
    projects: '项目',
    rules: '规则',
    system: '系统',
  },

  app: {
    brandSub: '代码质量审查',
    sections: '导航',
    // vue-i18n 两段式复数会把 count=1 映射到第 0 段，含 0 态必须写满三段（0 | 1 | 2+）
    analyzersUnavailable: '没有不可用的分析器 | {count} 个分析器不可用 | {count} 个分析器不可用',
    tasksRunning: '没有运行中的任务 | {count} 个任务运行中 | {count} 个任务运行中',
    footerCounts: '{projects} 个项目 · {rules} 条规则',
  },

  common: {
    cancel: '取消',
    save: '保存',
    delete: '删除',
    close: '关闭',
    copy: '复制',
    copied: '已复制',
    refresh: '刷新',
    back: '返回',
    edit: '编辑',
    scan: '扫描',
    reset: '重置',
    never: '从未',
    justNow: '刚刚',
    notAvailable: '不适用',
    none: '—',
    all: '全部',
    projectWide: '整个项目',
    loading: '加载中…',
  },

  theme: {
    label: '主题',
    light: '浅色',
    dark: '深色',
    auto: '跟随系统',
  },

  language: {
    label: '语言',
    en: 'English',
    zh: '中文',
  },

  severity: {
    critical: '严重',
    error: '错误',
    warning: '警告',
    info: '提示',
  },

  status: {
    open: '待处理',
    ignored: '已忽略',
    falsePositive: '误报',
    pending: '等待中',
    running: '运行中',
    canceling: '正在取消',
    success: '成功',
    failed: '失败',
    canceled: '已取消',
  },

  gate: {
    passed: '通过',
    failed: '未通过',
    skipped: '已跳过',
    violation: {
      minScore: '分数低于下限',
      maxCritical: '严重问题过多',
      maxHigh: '高危问题过多',
      maxComplexity: '复杂度超出上限',
      minCoverage: '覆盖率低于下限',
      default: '质量门禁条件未满足',
    },
  },

  quality: {
    security: '安全性',
    bugs: '缺陷风险',
    maintainability: '可维护性',
    complexity: '复杂度',
    coverage: '覆盖率',
    notMeasured: '未测量',
  },

  analyzer: {
    custom: {
      name: '内置规则',
      summary: '内置规则集，含 Go/Wails 专项检查',
      description:
        '运行 Fizzra 自带的规则集：正确性、安全卫生，以及定义在 fizzra.yaml 或 Web 界面中的 Go/Wails 专项模式。',
    },
    wails: {
      name: 'Wails',
      summary: 'Wails 项目结构与绑定检查',
      description:
        '检查 Wails 项目结构、运行时 API 用法（EventsEmit、Window、Dialog、BrowserOpenURL）以及绑定接口设计。',
    },
    metrics: {
      name: '度量',
      summary: '代码规模、复杂度与重复度度量',
      description:
        '统计代码规模、圈复杂度、函数长度、参数个数与重复度，并产出质量评分所依赖的各项度量。',
    },
    gofmt: {
      name: 'gofmt',
      summary: 'Go 代码格式检查',
      description: '报告未经 gofmt 格式化的 Go 文件。使用本地 Go 工具链。',
    },
    'go-vet': {
      name: 'go vet',
      summary: 'Go 可疑写法检查（Printf 占位符、cancel 函数、不可达代码）',
      description:
        '运行 go vet：找出编译器能通过但可疑的写法，例如错误的 Printf 占位符、丢失的 cancel 函数与不可达代码。',
    },
    golangci: {
      name: 'golangci-lint',
      summary: 'Go 综合静态检查（未使用代码、错误处理、风格）',
      description:
        '运行 golangci-lint：一次执行即可覆盖未使用代码、错误处理、风格，以及大量静态分析检查。',
    },
    staticcheck: {
      name: 'staticcheck',
      summary: 'Go 深度静态分析，排查缺陷与可疑写法',
      description: '独立运行 staticcheck：针对缺陷、可简化写法与可疑代码的深度静态分析。',
    },
    gosec: {
      name: 'gosec',
      summary: 'Go 安全扫描（注入、加密、硬编码凭据、文件权限）',
      description:
        '运行 gosec：检查 SQL/命令注入、不安全的加密用法、硬编码凭据、过于宽松的文件权限，以及其他与 OWASP 相关的 Go 写法。',
    },
    govulncheck: {
      name: 'govulncheck',
      summary: 'Go 依赖漏洞检查（对照官方漏洞库）',
      description:
        '运行 govulncheck，比对 Go 官方漏洞库，找出模块依赖中可被实际触达的 CVE。',
      option: {
        offline: {
          description:
            '跳过本次检查，因为 govulncheck 必须联网访问 Go 漏洞库。它没有可用的本地数据库模式，所以离线时是跳过而不是降级——对着一份过时的数据库报 Go 漏洞，比不报更危险。',
        },
      },
    },
    deadcode: {
      name: 'deadcode',
      summary: 'Go 跨包不可达死代码分析（官方 RTA 调用图）',
      description:
        '运行 golang.org/x/tools/cmd/deadcode：从 main 包入口构建全程序调用图，找出整个模块内从未被触达的死函数。',
      option: {
        includeTests: {
          description:
            '向 deadcode 传入 -test，将测试函数也视作入口。默认关闭：仅被单测调用但生产 main 入口从未触达的函数也会被识别为死代码。',
        },
        includeGenerated: {
          description:
            '向 deadcode 传入 -generated，同时报告生成文件里的不可达函数。默认关闭，因为 protobuf/mock 等生成代码常包含未使用的辅助函数。',
        },
      },
    },
    ruff: {
      name: 'ruff',
      summary: 'Python 代码检查与安全规则',
      description:
        '运行 ruff：Python 的正确性、导入、风格、复杂度，以及来自 bandit 的安全规则族。',
      // 与后端 ruffRuleGroups 的 Key 一致
      option: {
        style: {
          description:
            '行长度、空白、空行等 pycodestyle 格式问题。这属于格式化工具的职责；默认关闭，因为它在实际项目里会淹没问题列表。',
        },
        docstrings: {
          description:
            '缺失或格式错误的文档字符串（pydocstyle）。这是文档规范而非代码缺陷，也是实际项目中最主要的噪音来源。',
        },
        annotations: {
          description:
            '缺失类型标注（flake8-annotations）。对新代码做增量约束很有用；对历史项目会很吵。',
        },
        copyright: {
          description: '文件头缺少版权声明。这是组织规范，不是代码质量的信号。',
        },
        naming: {
          description: 'PEP 8 命名规范（pep8-naming）。',
        },
        pandas: {
          description: 'Pandas 专用反模式（pandas-vet）。数据科学类代码建议开启。',
        },
        quotes: {
          description: '引号风格一致性（flake8-quotes）。',
        },
        todo: {
          description: 'TODO 注释的格式规范（flake8-todos）。',
        },
      },
    },
    ty: {
      name: 'ty',
      summary: 'Python 静态类型检查（Astral ty）',
      description:
        '运行 Astral ty：极速 Python 静态类型检查，覆盖未解析导入、参数类型不符、属性错误与不可达分支。',
    },
    bandit: {
      name: 'bandit',
      summary: 'Python 专项安全 SAST（带 CWE 编号与置信度）',
      description:
        '运行 PyCQA Bandit 检查 Python 安全漏洞：代码注入、不安全反序列化、弱加密、高危子进程/网络调用及完整 CWE 分类。',
      option: {
        includeTests: {
          description:
            '同时扫描 Python 测试目录与 test_*.py 文件。默认关闭，避免测试代码里的 assert 与占位凭据产生噪音。',
        },
      },
    },
    oxlint: {
      name: 'oxlint',
      summary: 'JS/TS 代码检查（含 React、可访问性、导入）',
      description:
        '运行 oxlint：JavaScript 与 TypeScript 的正确性、可疑写法、TypeScript、React、可访问性与导入检查。',
      option: {
        vuePlugin: {
          description:
            '启用 oxlint 的 Vue 插件（--vue-plugin），覆盖 .vue 模板相关规则。默认开启：它加的是 oxlint 自带的 31 条 Vue 规则（实测规则总数 111 → 142），不增加噪声。关闭它就等于放弃这 31 条检查；.vue 的 <script> 块两种情况下都会检查。',
        },
        suspicious: {
          description:
            '启用 oxlint 的 suspicious 规则类（-W suspicious），捕获高概率有缺陷或易出错的可疑写法。',
        },
        perf: {
          description:
            '启用 oxlint 的 perf 规则类（-W perf），提示可避免的运行时开销与低效写法。',
        },
        promise: {
          description:
            '启用 oxlint 的 Promise 插件（--promise-plugin），检查异步与 Promise 链中的漏返回和错误处理问题。',
        },
        import: {
          description:
            '启用 oxlint 的 import 插件（--import-plugin），检查 ES 模块导入正确性与导出一致性。',
        },
        react: {
          description:
            '启用 oxlint 的 React 插件（--react-plugin），覆盖 JSX 与 React Hooks 正确性规则。',
        },
        a11y: {
          description:
            '启用 oxlint 的 JSX 无障碍插件（--jsx-a11y-plugin），检查 JSX/TSX 中的 ARIA 属性与语义化 HTML。',
        },
        node: {
          description:
            '启用 oxlint 的 Node.js 插件（--node-plugin），检查 Node 运行时 API 用法与最佳实践。',
        },
      },
    },
    tsc: {
      name: 'tsc',
      summary: 'TypeScript 类型检查',
      description:
        '以仅检查模式运行项目自带的 TypeScript 编译器：类型错误、不可能的值、不安全的 null 处理与契约违反。需要 tsconfig.json。',
    },
    biome: {
      name: 'biome',
      summary: 'JS/TS 的 lint 与格式检查',
      description:
        '运行 Biome 的 linter：JavaScript、TypeScript、JSX/TSX、JSON 与 CSS 的正确性、可疑写法与风格。它启用了 oxlint 默认规则集未启用的几条错误规则。',
      option: {
        css: {
          description:
            '同时检查 .css：属性名拼写错误、重复声明、空规则块、!important。注意 Biome 读不了 .scss 和 .less——不是配置问题，是它没有那些解析器。',
        },
      },
    },
    knip: {
      name: 'knip',
      summary: 'JS/TS 死文件、僵尸依赖与未声明依赖检查',
      description:
        '运行 knip：基于全项目模块依赖图找出未被引用的死文件、package.json 中未使用的依赖、未声明的幽灵依赖、无法解析的导入，并可按需检查未使用的导出与类型。',
      option: {
        unusedExports: {
          description:
            '报告项目中未在任何地方导入的函数、变量导出以及重复导出。默认关闭，避免在组件库或含动态入口的项目里产生噪音。',
        },
        unusedTypes: {
          description:
            '报告未被引用的 TypeScript 导出类型、接口、枚举成员与命名空间成员。默认关闭，聚焦死文件与依赖卫生。',
        },
      },
    },
    'osv-scanner': {
      name: 'osv-scanner',
      summary: '多语言依赖漏洞检查（JS/TS、Python、Java、PHP、C#）',
      description:
        '运行 Google OSV-Scanner，统一扫描 JS/TS、Python、Java、PHP 与 C# 锁文件及依赖清单中的已知漏洞（CVE / GHSA）。',
      option: {
        offline: {
          description:
            '以 --offline 运行 osv-scanner，仅使用本地 OSV 漏洞库缓存而不发起网络请求。全局的 `offline` 设置对所有分析器效果相同。',
        },
        scoredTransitive: {
          description:
            '把传递依赖中的漏洞计入质量评分。默认关闭：项目没有直接声明这些包，相关漏洞始终会报出，此开关仅控制是否参与评分扣分。',
        },
      },
    },
    gitleaks: {
      name: 'gitleaks',
      summary: '硬编码凭据、API 密钥与私钥泄露检测',
      description:
        '在工作区运行 gitleaks：通过规则与信息熵检测硬编码的 API Key、Token、密码和私钥，支持所有语言仓库。',
      option: {
        redact: {
          description:
            '为 gitleaks 传递 --redact，在落库或导出报告前对命中的密钥做脱敏遮罩。默认开启以保障安全；仅在本地确需查看原始匹配值时关闭。',
        },
      },
    },
    shellcheck: {
      name: 'ShellCheck',
      summary: 'Shell 脚本静态分析（.sh / .bash / .ksh）',
      description:
        '对仓库中的 .sh、.bash 与 .ksh 脚本运行 ShellCheck，捕获未引号变量、命令注入隐患、语法陷阱与可移植性问题。',
    },
    hadolint: {
      name: 'Hadolint',
      summary: 'Dockerfile 安全、最佳实践与 RUN 脚本检查',
      description:
        '对 Dockerfile 运行 Hadolint，检查镜像安全风险、未锁版本标签、缓存失效层级以及 RUN 指令中的 Shell 缺陷。',
    },
    actionlint: {
      name: 'actionlint',
      summary: 'GitHub Actions 工作流静态检查（.github/workflows/*.yml）',
      description:
        '对 .github/workflows/*.yml 运行 actionlint，捕获工作流语法错误、表达式拼写、runner 名称错误与脚本注入隐患。',
    },
    trivy: {
      name: 'Trivy IaC',
      summary: '离线 IaC 安全配置审计（Dockerfile、Compose、K8s、Terraform）',
      description:
        '以离线 IaC config 模式运行 Trivy，审计 Dockerfile、Docker Compose、Kubernetes 清单、Helm Chart 与 Terraform 的安全误配。',
      option: {
        includeDockerfile: {
          description:
            '同时包含 Trivy 的 Dockerfile 安全误配检查。默认开启；若已启用 Hadolint 并希望避免 Dockerfile 规则重叠，可关闭此项让 Trivy 专注 Compose/K8s/Terraform。',
        },
      },
    },
    depcruise: {
      name: 'depcruise',
      summary: 'JS/TS 循环依赖与模块依赖图架构检查',
      description:
        '以零配置模式运行 dependency-cruiser，检测 JS/TS 项目中的模块循环导入，并可按需报告孤儿模块。',
      option: {
        orphans: {
          description:
            '报告既没有被导入也不导入其他模块的孤儿文件。默认关闭，避免对独立入口脚本和配置文件产生噪音。',
        },
        typeOnlyCycles: {
          description:
            '将仅由 TypeScript `import type` 构成的循环导入也纳入报告。默认关闭，因为纯类型导入会在编译期擦除，不会引发运行时初始化异常。',
        },
      },
    },
    jscpd: {
      name: 'jscpd',
      summary: '词法级复制粘贴与重复代码块检测',
      description:
        '运行 jscpd：在词法 Token 层面检测 JavaScript、TypeScript、JSX/TSX、Vue 与样式文件中的重复代码块。',
      option: {
        includeTests: {
          description:
            '同时检查测试与用例文件（*.test.*、*.spec.*、__tests__/**）中的重复代码块。默认关闭，因为测试夹具与前置准备代码通常会自然重复。',
        },
      },
    },
    clippy: {
      name: 'clippy',
      summary: 'Rust 代码检查（正确性、性能、惯用法）',
      description:
        '运行 cargo clippy：来自 Rust 官方工具链的正确性、可疑写法、性能与惯用写法检查。',
    },
    pmd: {
      name: 'PMD',
      summary: 'Java 代码检查（错误倾向、性能、并发、设计、安全）',
      description:
        '运行 PMD：错误倾向、最佳实践、性能、并发、设计与安全六个规则类别，共三百余条规则。默认只查其中六类——风格类会把真实缺陷淹掉。',
    },
    spotbugs: {
      name: 'SpotBugs',
      summary: 'Java 字节码缺陷检查（硬编码凭据、SQL 注入、资源泄漏、空指针）',
      description:
        '对编译后的字节码运行 SpotBugs：硬编码凭据、由用户输入拼接的 SQL、未关闭的资源、确定的空指针解引用。需要先构建项目。',
    },
    rustfmt: {
      name: 'rustfmt',
      summary: 'Rust 代码格式检查',
      description: '报告未按 rustfmt 格式化的 Rust 文件。使用本机的 Rust 工具链。',
    },
    cppcheck: {
      name: 'cppcheck',
      summary: 'C/C++ 缺陷检查（内存泄漏、缓冲区越界、悬垂指针）',
      description:
        '运行 cppcheck：内存泄漏、缓冲区越界、返回栈地址等缺陷。不需要构建，也不需要编译数据库。',
    },
    'clang-tidy': {
      name: 'clang-tidy',
      summary: 'C/C++ 深度检查（命令注入、悬垂指针、CERT C 规则）',
      description:
        '运行 clang-tidy：命令注入、悬垂指针、内存泄漏与 CERT C 规则。需要机器上有 Python 和 C/C++ 标准库。',
    },
    roslynator: {
      name: 'Roslynator',
      summary: 'C# 代码检查（编译器诊断、.NET 内置分析器、代码质量规则）',
      description:
        '对 .csproj 运行 Roslynator：编译器诊断、.NET 内置分析器与代码质量规则。不需要往项目里加任何包，也不会改动工程文件。',
    },
    phpstan: {
      name: 'PHPStan',
      summary: 'PHP 类型检查（未定义方法、传参类型不符、不可达分支）',
      description:
        '运行 PHPStan：未定义的方法与属性、传参类型不符、不可达分支等类型错误。需要机器上已有 PHP 解释器。',
    },
    'cargo-audit': {
      name: 'cargo-audit',
      summary: 'Rust 依赖漏洞检查（对照 RustSec 漏洞库）',
      description:
        '运行 cargo audit：比对 Cargo.lock 中锁定的依赖与 RustSec 漏洞库（CVE/RUSTSEC 编号）。它检查的是依赖包，不是本项目代码。',
      option: {
        offline: {
          description:
            '以 --no-fetch 运行 cargo-audit，使用本地已有的漏洞库快照。与 govulncheck 不同，它仍然会工作——依据一份可能过时的数据库报问题，而不是跳过。全局的 `offline` 设置对所有分析器效果相同。',
        },
        scoredTransitive: {
          description:
            '把传递依赖中的漏洞计入质量评分。默认关闭：项目无法直接升级这些包，它们的告警反映的是上游的发版节奏，而不是本项目代码的质量。这类问题始终会被报告，此开关只影响是否计入评分。',
        },
      },
    },
  },

  progress: {
    starting: '开始…',
    preparingSources: '准备源码…',
    indexingFiles: '索引文件…',
    savingResults: '保存结果…',
    scoring: '评分…',
    done: '完成',
  },

  errors: {
    network: '请求失败。',
    timeout: '请求超时。大项目扫描较慢，请重试或查看服务端日志。',
    generic: '出错了。',
    scanEventMalformed: '扫描进度事件格式异常，进度可能不会实时更新。',
    scanEventsLost: '实时进度连接已断开，扫描进度停止更新。刷新页面可恢复查看。',
    notFound: '未找到。',
    conflict: '操作冲突：该资源已存在，或这个项目已有扫描在进行。',
    invalidInput: '输入不合法。',
    internalError: '服务端内部错误。',
    queueFull: '扫描队列已满，请稍后重试。',
    exportReport: '报告导出失败。',
    loadSystem: '无法加载服务端信息。',
    loadProjects: '无法加载项目列表。',
    loadProject: '无法加载该项目。',
    loadIssues: '无法加载问题列表。',
    loadIssue: '无法加载该问题。',
    loadRules: '无法加载规则列表。',
    detectProject: '无法识别项目目录结构。',
    saveProject: '保存项目失败。',
    deleteProject: '删除项目失败。',
    reorderProjects: '保存项目排序失败。',
    saveRule: '保存规则失败。',
    deleteRule: '删除规则失败。',
    toggleRule: '切换规则状态失败。',
    saveScanSettings: '保存扫描范围设置失败。',
    saveFramework: '更新项目框架失败。',
    saveModules: '保存扫描模块失败。',
    saveAnalyzers: '保存分析器设置失败。',
    saveIgnorePaths: '保存自定义忽略路径失败。',
    saveGate: '保存质量门禁失败。',
    updateIssue: '更新问题失败。',
    startScan: '启动扫描失败。',
    cancelScan: '取消扫描失败。',
    copyFailed: '请手动选中文本后复制。',
  },

  issue: {
    searchPlaceholder: '按描述、文件或规则筛选…',
    severityPlaceholder: '等级',
    analyzerPlaceholder: '分析器',
    statusPlaceholder: '状态',
    newOnly: '仅新增',
    sortBySeverity: '按等级',
    sortByFile: '按文件',
    sortByAnalyzer: '按分析器',
    sortNewest: '最新优先',
    summary: '没有符合当前筛选条件的问题 | {count} 条问题符合当前筛选条件 | {count} 条问题符合当前筛选条件',
    empty: '没有符合当前筛选条件的问题。',
    colSeverity: '等级',
    colAnalyzer: '分析器',
    colRule: '规则',
    colMessage: '描述',
    colLocation: '位置',
    colActions: '操作',
    badgeNew: '新增',
    badgeNewHint: '上一次成功扫描中不存在',
    badgeFix: '含修复建议',
    badgeFixHint: '有对应的修改前后代码对比',

    origin_direct: '直接依赖',
    origin_transitive: '传递依赖',
    originHint_direct: '这是项目在 Cargo.toml 中直接声明的依赖，可以直接升级它。',
    originTransitiveHint: '项目并未直接依赖此包，它由 {path} 引入。直接升级它无法生效，需要升级链路上游的那个依赖。',
    dependencyChain: '依赖链路',
    dependencyNoteTitle: '本次扫描有 {count} 个问题来自第三方依赖',
    dependencyNoteBody:
      '这些不是本项目代码中的问题，而是 Cargo.lock 里锁定的依赖包命中了 RustSec 漏洞库。项目并未直接依赖它们，而是通过其他依赖间接引入。',
    dependencyNoteUnscored:
      '其中 {count} 个是传递依赖，已从质量评分中排除——它们的修复权不在本项目手中，计入评分会让分数随上游发版而波动。可在系统页的 cargo-audit 设置中改为计入。',

    whyThisMatters: '为什么重要',
    location: '位置',
    source: '源码',
    details: '详情',
    toolOutput: '分析器输出',
    detected: '发现时间',
    statusLabel: '状态',
    fingerprint: '指纹',
    fingerprintNote: '指纹在多次扫描间保持稳定，因此即使行号变动，同一个问题仍能被识别。',
    related: '关联',
    sameRule: '规则 {rule} 另有 {count} 条',
    sameFile: '这个文件的其他问题',
    activeFilters: '当前筛选：',
    ruleDocs: '规则文档 ↗',
    openIssuePage: '打开问题详情页',
    issueActions: '问题操作',
    ignore: '忽略',
    falsePositive: '标记误报',
    reopen: '重新打开',
    ignoreConfirmTitle: '忽略这个问题？',
    ignoreConfirmBody: '该问题将从默认视图中隐藏，但仍保留在数据库中以备审计。',
    copiedLabel: '已复制{label}',
    markedAs: '已标记为{status}。',
    reopened: '问题已重新打开。',
    copyLocation: '位置',
    copyFingerprint: '指纹',
    copyFixPrompt: '复制修复指令',
    copiedFixPrompt: '已复制修复指令，可直接粘贴给 IDE 或 AI 编程代理使用。',
    drawerWiden: '宽屏展开',
    drawerNarrow: '恢复标准',
  },

  dashboard: {
    emptyTitle: '还没有项目',
    emptyBody: '注册一个仓库即可开始审查。也可以用命令行自动添加：',
    addProject: '添加项目',
    overallQuality: '整体质量',
    headlineGood: '整体状况良好',
    headlineFair: '整体尚可，仍有提升空间',
    headlinePoor: '整体需要关注',
    headlineNone: '还没有可评价的数据',
    sideGateTitle: '门禁通过',
    sideLowest: '得分最低',
    sideAll: '全部',
    gradeLabel: '评级',
    scoreUnavailable: '评分已不可用',
    grade: {
      a: '优秀',
      b: '良好',
      c: '一般',
      d: '及格',
      e: '较差',
      f: '危险',
    },
    noAnalyses: '还没有完成的扫描。运行一次扫描即可获得评分。',
    heroSummary: '{count} 个已分析项目的平均分。{passing} / {count} 通过质量门禁。',
    gaugeWorst: '最差',
    gaugeNow: '当前',
    gaugeLine: '门禁线',
    gaugeBest: '最好',
    bandRuns: '累计扫描',
    bandPassed: '门禁通过',
    bandFailed: '门禁失败',
    affectedProjects: '涉及项目',
    criticalAlertTitle: '严重问题需要处理',
    security: {
      highLabel: '高风险',
      highHeadline: '{count} 个严重',
      highDetail: '有 {count} 个严重问题和 {errors} 个高危问题需要在下次发布前处理。',
      elevatedLabel: '偏高',
      elevatedHeadline: '{count} 个高危',
      elevatedDetail: '没有严重问题，但报告了 {count} 个高危问题。',
      unknownLabel: '未知',
      unknownHeadline: '尚未扫描',
      unknownDetail: '运行一次扫描以获得安全评估。',
      lowLabel: '低风险',
      lowHeadline: '无严重问题',
      lowDetail: '最近的分析中没有严重或高危问题。',
    },
    coverageNotAvailable: '不适用',
    coverageHint: '没有覆盖率文件 —— 请先生成 profile',
    coverageMeasured: '{total} 个项目中有 {measured} 个已测量',
    criticalSummary: '{count} 个严重问题，分布于：{projects}。',
    statOpenIssues: '待处理问题',
    statCritical: '严重',
    statHigh: '高危',
    statProjects: '项目',
    statCoverage: '覆盖率',
    statAcross: '共 {count} 个项目',
    statRequiresAction: '需要处理',
    statErrorLevel: '错误等级',
    statAnalysed: '已分析 {count} 个',
    sectionIssueMix: '问题构成',
    sectionIssueMixSub: '各项目最近一次分析的合并结果。',
    sectionScoreHistory: '评分趋势',
    sectionScoreHistorySub: '每次分析的平均分，由旧到新。',
    sectionNeedsAttention: '需要关注',
    sectionNeedsAttentionSub: '分数最低的项目排在前面。',
    sectionRecent: '最近活动',
    sectionRecentSub: '最近完成的几次分析。',
    issuesCount: '{count} 条问题',
  },

  projectsView: {
    intro: '项目指向一个本地目录或 Git 仓库。重复注册同一目录会被自动识别。',
    addProject: '添加项目',
    empty: '还没有注册任何项目。',
    colName: '名称',
    // 这里显示语言，kind 只有 wails 一个值
    colLanguage: '语言',
    // 缩写只用于这列，表单下拉框有宽度放全称
    languageShort_javascript: 'JS / TS',
    colSource: '来源',
    colScore: '评分',
    colGate: '门禁',
    colIssues: '问题',
    colLastScan: '上次扫描',
    scanning: '扫描中',
    scanProgressTip: '{percent}% · {stage}',
    scanStageStarting: '启动中',
    scanStagePreparing: '准备源码',
    scanStageIndexing: '索引文件',
    scanStageSaving: '保存结果',
    scanStageScoring: '计算分数',
    scanFailed: '扫描失败',
    scanQueued: '已为 {name} 排队扫描。',
    scanCanceled: '已取消 {name} 的扫描。',
    editTitle: '编辑项目',
    addTitle: '添加项目',
    formName: '名称',
    formDescription: '描述',
    formLocalPath: '本地路径',
    formRepoUrl: '仓库地址',
    sourceLocal: '本地目录',
    sourceRepo: 'Git 仓库',
    formBranch: '分支',
    formBranchOptional: '分支（选填）',
    formKind: '框架',
    formLanguage: '语言',
    language_go: 'Go',
    language_rust: 'Rust',
    language_python: 'Python',
    language_javascript: 'JavaScript / TypeScript',
    language_java: 'Java',
    language_csharp: 'C#',
    language_cpp: 'C / C++',
    language_php: 'PHP',
    formAnalyzers: '分析器',
    formAccentLabel: '强调色',
    stepSource: '代码位置',
    stepStack: '检查范围',
    nextStep: '下一步',
    prevStep: '上一步',
    sectionBasic: '基本信息',
    sectionBasicNote: '需扫描项目的基本信息。',
    sectionLanguageNote: '决定运行哪些分析器。尚未支持的语言会报告「没有执行任何检查」。',
    sectionModulesNote: '可自动识别或手动配置多个子模块与语言；各模块只运行对应语言的分析器并合并为同一份报告。',
    sectionSourceNote: '本地目录原地扫描；填仓库地址会先克隆一份。',
    detectModulesBtn: '自动识别',
    detectedModulesSummary: '已识别到 {count} 个模块，可直接在下方增删或调整语言。',
    detectedSingleSummary: '已识别为单模块 {language} 项目，如需额外扫描子目录可在下方手动添加。',
    phName: 'my-wails-app',
    phOptional: '选填',
    phLocalPath: 'D:\\code\\my-wails-app 或 /home/me/my-app',
    phRepoUrl: 'https://github.com/you/my-wails-app.git',
    phBranch: 'main',
    phBranchOptional: '留空则使用仓库默认分支',
    phAnalyzers: '全部可用项',
    hintLocalPath: '就地扫描。若改用仓库地址，此项留空。',
    hintRepoUrl: '首次扫描时克隆到工作区，之后扫描会拉取更新。',
    hintAnalyzers: '留空表示运行所有可用的分析器。',
    kindGo: 'Go',
    kindGoNote: '标准 Go 项目',
    kindWails: 'Wails',
    wailsNote: 'Wails 项目会额外运行运行时 API 与绑定检查。',
    needsTools: '需要 {tools}',
    updated: '项目已更新。',
    registered: '项目已注册。',
    deleted: '项目已删除。',
    deleteTitle: '删除这个项目？',
    deleteWarning: '此操作不可撤销，分析历史与问题记录会一并删除。',
    deleteBody: '将删除「{name}」及其分析历史与问题记录。仓库本身不受影响。',
    selectedCount: '已选 {count} 个项目',
    clearSelection: '取消选择',
    deleteSelected: '删除所选',
    deleteManyTitle: '删除这 {count} 个项目？',
    deleteManyBody: '将删除「{names}」及其分析历史与问题记录。仓库本身不受影响。',
    deleteManyBodyMore: '将删除「{names}」等共 {count} 个项目及其分析历史与问题记录。仓库本身不受影响。',
    deleteManyConfirmError: '请输入 {word} 以确认',
    deletedMany: '已删除 {count} 个项目。',
    deletedManyPartial: '删除了 {done} 个，共请求 {total} 个；其余的可能已被删除。',
    validateNameRequired: '请填写名称。',
    validateNameLength: '至少 2 个字符。',
    validateSource: '请填写本地路径或仓库地址。',
    modeSingle: '单语言项目',
    modeMulti: '多模块仓库',
    multiEmptyHint: '添加子目录模块时会自动保留根目录，也可以点右侧「自动识别」。',
    analyzersDefaultSummary: '全部可用项（自动）',
    analyzersSelectedSummary: '已固定 {count} 项',
    bulkManage: '批量管理',
    bulkDone: '完成管理',
    dragHandleTip: '拖动调整顺序（也可长按整行）',
    dragDisabledSorted: '按列排序时不可拖拽',
    sortedByNotice: '当前正按「{column}」排序，自定义拖拽顺序已暂挂。',
    restoreCustomOrder: '恢复自定义顺序',
    orderSaved: '项目顺序已保存。',
    selectAll: '全选项目',
    selectProject: '选择项目 {name}',
  },

  project: {
    scanning: '扫描中…',
    backToProjects: '返回项目列表',
    branch: '分支',
    scannedAt: '{when}扫描',
    queuing: '排队中…',
    scanNow: '立即扫描',
    cancelScan: '取消扫描',
    canceling: '正在取消…',
    scanCanceled: '已取消本次扫描。',
    gateFailed: '质量门禁未通过',
    notScanned: '尚未扫描',

    incompleteTag: '不完整',
    scanFailedTitle: '上次扫描失败',
    scanFailedHint: '修好上面的问题后，重新点「立即扫描」即可。',
    incomplete: '本次扫描不完整（{count} 个分析器未完成）',
    incompleteSub:
      '以下分析器未能运行到结束，它们没有产生任何结果。由于检查得比正常情况少，本次评分会偏高，不能当作有效结果看待。',
    incompleteTooltip: '未完成的分析器：{analyzers}',
    noAnalyzerRan: '本次扫描没有运行任何分析器',
    noAnalyzerRanSub: '所有选中的分析器都被跳过，没有任何代码被检查。评分和问题数在此情况下没有意义。',
    skipped: '本次扫描跳过了 {count} 个分析器',
    skippedSub:
      '以下分析器本次未运行，因此未产出结果。跳过通常表示仓库不含对应类型文件（如无 Dockerfile 或 Shell 脚本）、缺少工具或缺少项目配置，属于正常现象，不影响评分与门禁。',
    skippedTools: '缺失的工具：{tools}',
    skipsShow: '查看跳过的分析器',
    skipsHide: '收起',
    statScore: '评分',
    statIssues: '问题',
    statCode: '代码',
    statComplexity: '复杂度',
    statDuplication: '重复度',
    statCoverage: '覆盖率',
    unitOutOfHundred: '/100',
    hintGate: '门禁 {status}',
    hintCriticalError: '{critical} 严重 · {errors} 错误',
    hintFilesFunctions: '{files} 个文件 · {functions} 个函数',
    hintWorst: '最差 {value}',
    hintCloneGroups: '{count} 组重复块',
    hintNoClones: '未发现重复块',
    hintTestFiles: '{count} 个测试文件',
    tabIssues: '问题',
    tabOverview: '概览',
    tabMetrics: '度量',
    tabHistory: '历史',
    tabAi: 'AI 诊断',
    tabSettings: '设置',
    runScanToSeeIssues: '运行一次扫描即可查看问题。',
    scoreContribution: '分数构成',
    scoreContributionSub: '总分是各维度的加权和。下表列出每个维度贡献了多少。',
    colDimension: '维度',
    colWeight: '权重',
    colDetail: '说明',
    issueDistribution: '问题分布',
    byAnalyzer: '按分析器',
    mostFrequentRules: '高频规则',
    colCount: '数量',
    noMetrics: '还没有度量数据。',
    size: '规模',
    mFiles: '文件数',
    mTotalLines: '总行数',
    mCodeLines: '代码行',
    mCommentLines: '注释行',
    mBlankLines: '空行',
    mFunctions: '函数数',
    mTestFiles: '测试文件',
    mTestFunctions: '测试函数',
    mComplexity: '复杂度',
    mAverage: '平均',
    mWorst: '最差',
    mDuplication: '重复度',
    mCoverage: '覆盖率',
    coverageNote:
      'Fizzra 不会运行你的测试。请先用 go test -coverprofile=coverage.out ./... 自行生成覆盖率文件，然后重新扫描。',
    largestFiles: '最大的文件',
    largestFilesSub: '按代码行数排序的最大文件。',
    colFile: '文件',
    colLines: '行数',
    colCode: '代码',
    colKind: '类型',
    kindTest: '测试',
    kindSource: '源码',
    mostComplex: '最复杂的函数',
    colFunction: '函数',
    colLocation: '位置',
    colComplexity: '复杂度',
    colParams: '参数',
    longestFunctions: '最长的函数',
    duplicatedBlocks: '重复代码块',
    duplicatedBlocksSub: '同一段代码在多个位置重复出现，已按连续范围合并。',
    duplicatedBlocksMore: '另有 {count} 个重复块未列出，可导出 JSON 报告查看完整结果。',
    linesCount: '{count} 行',
    historyEmpty: '还没有分析记录。',
    colStarted: '开始时间',
    colStatus: '状态',
    colTrigger: '触发方式',
    colScore: '评分',
    colIssues: '问题',
    colGate: '门禁',
    colDuration: '耗时',
    colAnalyzers: '分析器',
    scanDurationHeading: '扫描耗时与分析器性能',
    scanDurationSub: '按耗时降序展示本次各分析器的执行时间，并与上一次成功扫描对比增减。',
    scanDurationTotal: '总耗时',
    scanDurationBaseline: '首次基准',
    scanDurationDeltaHint: '对比上次成功扫描（{prev}）',
    scanDurationSame: '基本持平',
    scanDurationEmpty:
      '当前分析记录尚未包含单分析器耗时明细，重新扫描后即可查看各分析器耗时与历史对比。',
    scanDurationStatusSkipped: '跳过',
    scanDurationStatusFailed: '失败',
    scanDurationShowSkipped: '查看跳过的分析器（{count}）',
    scanDurationHideSkipped: '收起跳过的分析器（{count}）',
    scanDurationNew: '新增',
    scanDurationIssues: '{count} 个问题',
    colExport: '导出',
    exportReport: '导出',
    exportRunning: '扫描还在进行，跑完才能导出报告。',
    exportHtml: 'HTML 报告（阅读用）',
    exportJson: 'JSON 数据（进一步处理）',
    exportSarif: 'SARIF（代码扫描平台）',
    analyzersNone: '无分析器',
    scanScopeHeading: '扫描范围与项目类型',
    scanScopeSub: '控制哪些文件与框架专项检查作用于本项目。修改后将在下一次扫描生效。',
    modulesCardHeading: '扫描模块与项目类型',
    modulesCardSub: '配置语言模块与框架检查，下次扫描生效。',
    modulesSingleShort: '当前单模块扫描整个仓库（{language}），添加子目录即可切换多语言模式。',
    scanFilterHeading: '扫描过滤',
    scanFilterSub: '控制扫描时跳过的测试文件与路径，下次扫描生效。',
    ignoreTestsLabel: '忽略测试文件',
    ignoreTestsShort: '跳过测试文件的问题与复杂度告警，保留覆盖率统计。',
    ignoreTestsHint:
      '开启后，扫描时剔除项目内的测试文件（如 *_test.go、*.test.*、*.spec.*、test_*.py 及 __tests__/tests/test/testdata 等测试目录）产生的问题与复杂度告警；测试文件数量与覆盖率统计仍会保留。',
    ignoreTestsEnabled: '已开启「忽略测试文件」，下次扫描生效。',
    ignoreTestsDisabled: '已关闭「忽略测试文件」，下次扫描生效。',
    ignoreTestsBadge: '已忽略测试文件',
    frameworkLabel: '项目框架',
    frameworkHint: '「纯 Go」不触发 Wails 专项检查；「Go + Wails」会额外运行 Wails 结构、运行时 API 与绑定面审查。',
    frameworkPlainGo: '纯 Go',
    frameworkWails: 'Go + Wails',
    frameworkSavedPlainGo: '项目框架已切换为「纯 Go」，下次扫描生效。',
    frameworkSavedWails: '项目框架已切换为「Go + Wails」，下次扫描生效。',
    modulesLabel: '扫描模块',
    modulesHint:
      '为多语言或前后端混合仓库指定各个子目录及其语言；留空则按项目主语言扫描整个根目录。',
    modulesDetect: '自动识别',
    modulesUseSingle: '切回单模块',
    modulesSingleNote:
      '当前按单模块扫描整个仓库（{language}）。如需同时扫描多个子目录与语言，可点击「自动识别」或在下方手动添加子模块。',
    modulesOptionalLabel: '子模块（多语言项目可选）',
    modulesOptionalHint:
      '如仓库同时包含前后端或多个服务子目录，可在此添加对应路径与语言。',
    modulesRootLabel: '根目录',
    modulesRemove: '移除',
    modulesPathPlaceholder: '子目录相对路径，如 frontend、services/api',
    modulesAdd: '添加模块',
    modulesBrowseTitle: '选择模块子目录',
    modulesSave: '保存模块',
    modulesSaved: '已保存 {count} 个扫描模块，下次扫描生效。',
    modulesSavedSingle: '已切换为单模块扫描，下次扫描生效。',
    modulesDetectedDraft: '已识别到 {count} 个模块，请确认后点击「保存模块」。',
    modulesDetectedSingle: '目录识别结果为单模块（{language}）。',
    modulesErrInvalidPath: '请输入有效的相对目录路径（不能包含 .. 或以 / 开头）。',
    modulesErrOutside: '所选目录不在当前项目目录内，请选择项目下的子目录。',
    modulesErrDuplicate: '该路径已在模块列表中。',
    ignorePathsLabel: '自定义忽略路径',
    ignorePathsShort: '按 .gitignore 语法排除目录或文件，同时过滤外部分析器结果。',
    ignorePathsHint:
      '按条目添加不想扫描的目录或通配模式（遵循 .gitignore 语法），与 .gitignore 和「忽略测试文件」协同生效，并同时过滤外部分析器结果。',
    ignorePathsPlaceholder: '输入相对路径或模式，如 demo/**、*.pb.go，或点右侧「浏览目录」',
    ignorePathsAdd: '添加路径',
    ignorePathsBrowse: '浏览目录',
    ignorePathsBrowseTitle: '选择要忽略的项目子目录',
    ignorePathsRemove: '移除',
    ignorePathsClear: '清空全部',
    ignorePathsExamples:
      '支持写法：目录 `demo/` · 多段通配 `generated/**` · 后缀 `*.pb.go` · 否定放行 `!demo/keep.go`（直接粘贴本机子目录路径会自动转为相对路径）。',
    ignorePathsEmpty: '尚未添加自定义忽略路径（当前仅按 .gitignore 与默认跳过目录过滤）。',
    ignorePathsErrInvalid: '请输入有效的相对路径或通配模式（不能为纯空白或 # 注释）。',
    ignorePathsErrDuplicate: '该忽略路径已存在。',
    ignorePathsErrRoot: '不能忽略整个项目根目录，请进入需要忽略的子目录后再选择。',
    ignorePathsErrOutside: '所选目录不在当前项目目录内，请选择项目下的子目录。',
    ignorePathsSaved: '已保存 {count} 条自定义忽略路径，下次扫描生效。',
    ignorePathsCleared: '已清空自定义忽略路径，下次扫描生效。',
    analyzersHeading: '启用的分析器',
    analyzersSub: '选择跟随当前语言与框架的推荐默认集合，或为本项目单独勾选需要运行的分析器。',
    analyzersModeDefault: '跟随默认（推荐）',
    analyzersModeCustom: '自定义选择',
    analyzersDefaultSummary: '当前将自动运行本机已就绪的 {ready} / {total} 个适用分析器。',
    analyzersCustomCount: '已选 {selected} / {total} 个分析器',
    analyzersSelectReady: '全选已就绪',
    analyzersResetDefault: '恢复默认',
    analyzersNeedAtLeastOne: '请至少选择一个分析器，或切换回「跟随默认」。',
    analyzersSave: '保存分析器',
    analyzersSavedDefault: '已恢复为跟随默认分析器集合，下次扫描生效。',
    analyzersSavedCustom: '已保存 {count} 个启用的分析器，下次扫描生效。',
    analyzersSystemHint: '各分析器的细项开关与自定义工具目录请前往',
    analyzersSystemLink: '系统设置',
    analyzersFrameworkBadge: 'Wails',
    analyzersMissingTools: '缺失：{tools}',
    analyzerGroup: {
      lint: '静态检查',
      correctness: '缺陷与类型检查',
      security: '安全与漏洞',
      architecture: '架构与依赖',
      maintainability: '可维护性',
      metrics: '代码度量',
      wails: '框架专项',
      custom: '自定义规则',
      other: '其他',
    },
    scanningSettingsNotice: '扫描进行中：此时修改设置不会影响正在运行的本次扫描，保存后将在下次扫描生效。',
    gateHeading: '质量门禁',
    gateSub: '任一项已启用的条件被触及时，门禁判定为失败。所有未满足的条件都会列出，而不只是第一条。',
    gateEnabled: '启用',
    gateMinScore: '最低分',
    gateMaxCritical: '严重问题上限',
    gateMaxHigh: '高危问题上限',
    gateMaxComplexity: '圈复杂度上限',
    gateMinCoverage: '最低覆盖率 (%)',
    gateFailOnWarnings: '警告即失败',
    gateHintMinScore: '评分低于此值时门禁失败。',
    gateHintZeroDisables: '填 0 表示关闭该项检查。',
    gateHintCoverage: '仅在存在覆盖率文件时生效。填 0 表示关闭该项检查。',
    gateHintFailOnWarnings: '严格模式：任何警告都会导致门禁失败。适合成熟的代码库。',
    gateSave: '保存门禁',
    gateSaved: '质量门禁已保存。',
    scanQueued: '已排队扫描，完成后结果会显示在这里。',
    preflightTitle: '扫描前确认',
    preflightLead: '{count} 个分析器无法运行，它们负责的检查会被跳过，本次评分可能偏高。',
    preflightChannelsNote:
      '所有外部工具均支持免配 PATH：下载单文件二进制或解压目录后，直接放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/` 即可识别。',
    preflightChannelsLink: '查看完整多渠道安装说明',
    preflightScanAnyway: '仍然扫描',
    preflightCancel: '取消',
    notFound: '未找到该项目。',
    triggerManual: '手动',
    triggerCli: '命令行',
    triggerCi: 'CI',
    triggerSchedule: '定时',
  },

  rulesView: {
    intro:
      '规则是逐行匹配源码的 Go 正则表达式。注释与字符串字面量永不参与匹配，因此规则不会在自身的定义上触发。',
    counts: '{total} 条规则 · {builtin} 条内置 · {custom} 条自定义 · {disabled} 条已停用',
    searchPlaceholder: '按名称、描述或表达式搜索…',
    severityPlaceholder: '等级',
    filterAll: '全部',
    filterBuiltin: '内置',
    filterCustom: '自定义',
    newRule: '新建规则',
    empty: '没有符合筛选条件的规则。',
    colOn: '启用',
    colRule: '规则',
    colSeverity: '等级',
    colPatterns: '表达式',
    colScope: '作用范围',
    tagBuiltin: '内置',
    tagLoopsOnly: '仅循环内',
    morePatterns: '还有 {count} 条',
    editRule: '编辑规则',
    deleteRule: '删除规则',
    editTitle: '编辑规则',
    newTitle: '新建规则',
    sectionBasic: '基本信息',
    sectionBasicNote: '名称与等级，在问题列表中按这两项标识规则。',
    sectionMatch: '匹配范围',
    sectionMatchNote: '表达式决定命中什么，下面两栏决定在哪些文件里生效。',
    sectionAdviceNote: '会显示在问题抽屉与报告中。',
    formName: '名称',
    formSeverity: '等级',
    formMessage: '描述',
    formPatterns: '表达式',
    formAdvice: '修复建议',
    formPaths: '适用范围',
    formExclude: '排除路径',
    formEnabled: '启用',
    phName: 'no-unsafe-html',
    phMessage: '显示在问题列表中。',
    phPatterns: '^\\s*fmt\\.Print(ln|f)\\s*\\(',
    phAdvice: '说明如何修复。会显示在问题抽屉与报告中。',
    hintPatterns:
      '每行一个正则表达式。注释与字符串字面量永不参与匹配，因此无需排除规则定义或文档。',
    hintPaths: '每行一个 glob。** 可跨目录匹配。',
    hintExclude: '跳过匹配的文件，例如测试或生成代码。',
    updated: '规则已更新，下次扫描生效。',
    created: '规则已创建，下次扫描生效。',
    deleted: '规则已删除。',
    toggled: '{name} 已{state}。',
    enabled: '启用',
    disabled: '停用',
    deleteTitle: '删除规则',
    deleteWarning: '规则删除后，之后的分析不再按它检查。已有的问题记录保留。',
    deleteBody: '确定删除「{name}」？此操作无法撤销。',
    validateName: '请填写规则名称。',
    validateSeverity: '请选择等级。',
    validatePatterns: '至少需要一条表达式。',
    validatePatternInvalid: '正则表达式「{pattern}」无效：{message}',
  },

  system: {
    server: '服务端',
    intro: '服务端运行状态、分析器与工具链。',
    analyzersHeading: '分析器',
    unlockMore: '解锁更多检查',
    ciIntegration: 'CI 集成',
    version: '版本',
    mode: '模式',
    database: '数据库',
    workspace: '工作区',
    configFile: '配置文件',
    projects: '项目数',
    rules: '规则数',
    runningTasks: '运行中任务',
    networkHeading: '网络',
    offlineLabel: '离线模式',
    offlineHint:
      '禁止分析器访问网络。在无法访问外网的机器上建议开启：漏洞扫描器需要拉取漏洞数据库，网络不通时它不是快速失败，而是会一直等到连接超时。',
    offlineShort: '禁止漏洞扫描器与远程 AI 访问外网；本机回环模型仍可正常使用。',
    offlineAffects: '影响的分析器：{analyzers}。',
    offlineAffectsLabel: '影响的分析器：',
    offlineSaved: '网络设置已保存。',

    cacheHeading: '扫描缓存',
    cacheShort: '各工具原生缓存控制能力一览；两次分数有差异时优先对比问题明细。',
    cacheHelp: '部分分析器内置结果缓存；除 ruff 外工具本身无跳过参数，故不提供无效开关以免误导。',
    cacheIntro:
      '部分分析器会把结果缓存起来，下次扫描直接复用。缓存命中时更快，但也意味着「同样的代码、同样的配置」可能给出与上次略有差异的结果——分数不一致时，这是首先要排除的原因。下表列出各工具实际支持的缓存控制能力。',
    cacheColTool: '工具',
    cacheColState: '缓存',
    cacheColEffect: '对本次扫描的影响',
    cacheDisabled: '已禁用',
    cacheActive: '启用中',
    cacheBuildOnly: '仅构建缓存',
    cacheRuff: 'Fizzra 每次扫描都传入 --no-cache，因此结果不受缓存影响。',
    cacheGolangci:
      '使用内置结果缓存（默认位于用户目录）。golangci-lint v2 已移除单次运行跳过缓存的参数，无法从扫描中关闭；如需强制重算，需手动执行 golangci-lint cache clean。',
    cacheStaticcheck:
      '复用 Go 构建缓存加速分析。该工具没有提供任何缓存开关，无法从扫描中禁用。',
    cacheGovulncheck:
      '复用 Go 构建缓存。可用 -db 指定漏洞数据库地址，但没有跳过缓存的选项。',
    cacheGovet: '本身不缓存结果，但依赖 Go 构建缓存，仅影响速度，不影响结论。',
    cacheFootnote:
      '说明：此处不提供开关，是因为除 ruff 之外的工具都未提供关闭缓存的参数——给出一个点了不生效的开关，比不给更容易让人误解结果的可靠性。若两次扫描分数不同，建议先对比两次的问题明细，而非只看总分。',

    optionsHeading: '检查组',
    optionDefaultOn: '默认开启',
    optionSaved: '设置已保存。',
    configure: '配置检查项',
    optionCount: '已启用 {count} / {total} 个检查组',
    optionsIntro:
      '这些组默认关闭，因为「检查结果算不算问题」是团队规定而非客观事实。打开后只会增加问题条目，不影响质量门禁——它们按 info 级别报告。',
    optionsFootnote: '修改在下次扫描时生效。',
    builtinDefaults: '内置默认值',
    readyOf: '{total} 个中 {ready} 个就绪',
    readyOfWithProjectLocal: '{total} 个中 {ready} 个全局就绪 · {projectLocal} 个按项目',
    ready: '就绪',
    projectLocal: '按项目',
    projectLocalHint:
      '本机未全局安装该工具，扫描时将通过 npx 调用目标项目 node_modules 中的本地版本；也可全局安装以供所有项目直接使用。',
    unavailable: '不可用',
    needs: '需要 {tools}',
    notProbed: '（未探测）',
    missingToolsShort: '安装或将工具放入 tools/ 目录后，点击「重新探测」即可解锁对应检查。',
    missingToolsHelp:
      'Fizzra 会统一探测系统 PATH、同级 tools/、FIZZRA_TOOLS_DIR 与语言包管理器目录。这里展示全局探测结果；放在单个项目内（如 tools/、bin/ 或 node_modules/.bin/）的工具会在扫描该项目时自动识别。',
    detectsTools:
      'Fizzra 启动时会统一从系统 PATH、自身同级 tools/ 目录、FIZZRA_TOOLS_DIR 以及语言包管理器用户目录探测这些工具 —— 放入或安装后重启 Fizzra 即可生效。',
    globalOnlyNote:
      '这里是全局探测结果。直接放在某个被扫描项目里的工具（`<project>/tools/`、`<project>/bin/`、`<project>/` 根目录，或 `<project>/node_modules/.bin/`）不会出现在此列表，打开该项目并点击扫描时会自动识别并启用。',
    channelsHeading: '外部工具发现',
    channelsShort: '所有外部工具按优先级多渠道自动发现，放入 tools/ 目录即可免配 PATH。',
    channelsHelp:
      '在 fizzra 同级或启动目录建一个 tools/（或 _tools/）文件夹，或添加到下方自定义工具目录，放入 .exe、.phar 或解压后的 pmd-bin-* / spotbugs-* 目录后点「重新探测」即可立即生效。',
    channelsIntro:
      '所有外部检查器共用同一套多渠道查找顺序：既可以用包管理器安装，也可以直接从 GitHub Releases 下载单文件二进制或压缩包放进 tools/ 目录，全程无需修改系统 PATH。',
    channelsColChannel: '查找渠道（按优先级）',
    channelsColScope: '生效范围',
    channelsColLocations: '支持的路径与目录形态',
    channelScopeGlobal: '全局生效',
    channelScopeProject: '单项目生效',
    channelPathTitle: '1. 系统 PATH 与包管理器目录',
    channelPathLocations:
      '系统 `PATH`，并自动兜底探测 `GOBIN` / `GOPATH/bin` / `~/go/bin`、`~/.cargo/bin`、`~/.dotnet/tools`、`%APPDATA%\\npm`、Windows Python `Scripts/` 与 `~/.local/bin`（执行 `go install` / `pip install` 等命令即使忘了加 PATH 也能自动找到）。',
    channelToolsDirTitle: '2. 自定义与 Fizzra 工具目录（免配 PATH）',
    channelToolsDirLocations:
      '下方「自定义工具目录」/ `fizzra.yaml` 的 `scan.toolDirs`、`FIZZRA_TOOLS_DIR` 环境变量，以及 `fizzra` 所在目录和启动工作目录 2 层内名为 `tools/`、`_tools/`、`.tools/` 的文件夹（如 `demo/_tools/`）与 `bin/`。工具目录内支持单文件二进制（`gitleaks.exe`、`osv-scanner.exe`、`phpstan.phar`）及最多 3 层解压子目录（如 `pmd-bin-*/bin/`、`spotbugs-*/bin/`）。',
    channelEnvHomeTitle: '3. 单工具环境变量',
    channelEnvHomeLocations:
      '所有工具均统一支持 `FIZZRA_<TOOL>_HOME`（如 `FIZZRA_PMD_HOME`、`FIZZRA_SPOTBUGS_HOME`、`FIZZRA_OSV_SCANNER_HOME`、`FIZZRA_GITLEAKS_HOME`、`FIZZRA_CPPCHECK_HOME`、`FIZZRA_PHPSTAN_HOME`）。',
    channelProjectTitle: '4. 被扫描项目本地目录',
    channelProjectLocations:
      '被扫描仓库 2 层内名为 `tools/`、`_tools/`、`.tools/` 的目录（如 `<project>/tools/`、`<project>/demo/_tools/`，内部支持最多 3 层解压子目录）、`<project>/bin/`、`<project>/` 根目录，以及 npm 工具的 `<project>/node_modules/.bin/`。',
    channelsFootnote:
      '最省心的免 PATH 用法：在 `fizzra` 同级或启动目录建一个 `tools/`（或 `_tools/`）文件夹，或直接把现有工具目录添加到下方「自定义工具目录」，放入 `.exe`、`.phar` 或解压后的 `pmd-bin-*` / `spotbugs-*` 目录后点「重新探测」即可立即生效。',
    toolDirsHeading: '自定义工具目录',
    toolDirsHelp:
      '支持绝对路径（D:\\tools）、相对路径（./demo/_tools）或 ~/tools（可直接粘贴带引号路径或单个 .exe 路径）。保存后持久化到数据库并立即重新探测，重启不丢失。',
    toolDirsIntro:
      '添加存放外部工具的本机目录（支持绝对路径、相对路径或 `~`），保存后会持久化到数据库并立即重新探测，重启 Fizzra 也不会丢失。',
    toolDirsPlaceholder: '输入或粘贴工具目录路径，如 D:\\tools、./demo/_tools，或点右侧「浏览目录」',
    toolDirsAdd: '添加目录',
    toolDirsBrowse: '浏览目录',
    toolDirsReprobe: '重新探测',
    toolDirsWorkDir: '当前启动目录（相对路径基准）：',
    toolDirsExamples:
      '支持写法：绝对路径 `D:\\tools` · 相对路径 `./demo/_tools` · 用户目录 `~/tools`（也支持直接粘贴 Windows 复制的带引号路径，或单个 `.exe` 路径自动取其所在目录）。',
    toolDirsErrNotFound: '找不到目录「{path}」—— 请检查路径是否存在，或点「浏览目录」直接选择。',
    toolDirsErrFallback: '无法添加该目录：{reason}',
    toolDirsEmpty: '尚未添加自定义目录（系统仍会自动探测 PATH、tools/、_tools/ 等默认渠道）。',
    toolDirsSaved: '自定义工具目录已更新并完成重新探测。',
    toolDirsReprobed: '已完成外部工具重新探测。',
    toolDirsRemove: '移除',
    dirBrowserTitle: '选择工具目录',
    dirBrowserCurrent: '当前目录',
    dirBrowserUp: '上级目录',
    dirBrowserEmpty: '该目录下没有子文件夹，可直接点击下方「选择当前目录」。',
    dirBrowserSelect: '选择当前目录',
    dirBrowserCancel: '取消',
    dirBrowserToolTag: '工具目录',
    usedBy: '供 {analyzers} 使用',
    installPickOne: '以下 {count} 种方式任选其一',
    installOr: '或',
    installAdditive: '核心 + 可选补充',
    installOptionalAddOn: '补充（可选）',
    toolHints: {
      actionlint: {
        release:
          '直接下载单文件 `actionlint.exe`（< 10MB）放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或自定义工具目录，无需改 PATH，点击上方「重新探测」生效。',
        goInstall: '通过 Go 工具链安装（即使 `~/go/bin` 未加入 PATH 也会自动探测）。',
        note: '仓库不含 `.github/workflows/*.yml` 文件时会自动跳过。',
      },
      bandit: {
        pip: '通过 pip 安装（自动探测 `~/.local/bin` 与 Windows Python `Scripts/`，无需手动改 PATH）。',
        uv: '使用 `uv` 隔离安装为全局命令，同样自动探测 `~/.local/bin`。',
        note: '与 `ruff` 重叠的 Python 安全规则会按文件与行号自动去重，不重复扣分。',
      },
      biome: {
        npmGlobal:
          "全局安装（自动探测 `PATH` 与 `%APPDATA%\\npm`）；注意包名必须带作用域 `{'@'}biomejs/biome`（无作用域的 `biome` 是废弃的 0.3.x）。",
        npmLocal: '在单个项目内安装，扫描该项目时自动从 `node_modules/.bin` 运行。',
        release:
          '下载独立 `biome` 二进制直接放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH。',
      },
      cargo: {
        rustup: '未安装 Rust 工具链时，先通过 rustup 安装 `cargo` 与 `rustc`（默认同时附带 `clippy` 与 `rustfmt`）。',
        components:
          '已有 Rust 工具链但缺少组件时，一条命令同时补齐 `clippy` 与 `rustfmt`；安装后点击上方「重新探测」或重启 Fizzra 生效。',
      },
      'cargo-audit': {
        cargoInstall: '通过 Cargo 安装（即使 `~/.cargo/bin` 未加入 PATH 也会自动探测）。',
        release:
          '下载预编译 `cargo-audit` 二进制放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH。',
      },
      'clang-tidy': {
        pip: '通过 pip 快速获取独立 `clang-tidy`（自动探测 `~/.local/bin` 与 Windows Python `Scripts/`）。',
        release:
          '从 LLVM 官方发行包安装，或将 `clang-tidy` 二进制放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`。',
        note: '分析 C++ 还需要机器上有 C/C++ 标准库（装过 Visual Studio 或 MinGW 即可）；纯 C 项目不受此限。',
      },
      cppcheck: {
        release:
          '下载 `.msi` 安装（自动写入 `PATH`），或将绿色版目录/可执行文件放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR`、`FIZZRA_CPPCHECK_HOME` 或 `<project>/tools/`。',
        note: '不需要 `compile_commands.json` 编译数据库，也不需要先构建项目。',
      },
      deadcode: {
        goInstall:
          '通过 Go 官方工具链安装（即使 `~/go/bin` 未加入 PATH 也会自动探测），也可把 `deadcode.exe` 放入 `<fizzra>/tools/` 或 `FIZZRA_TOOLS_DIR`。',
      },
      depcruise: {
        npmGlobal: '全局安装（自动探测 `PATH` 与 `%APPDATA%\\npm`，安装后点击「重新探测」或重启生效）。',
        npmLocal: '在单个项目内安装，扫描该项目时自动从 `node_modules/.bin` 运行。',
        note: 'Fizzra 以 `--no-config` 运行，即使仓库没有 `.dependency-cruiser.js` 也能检测循环导入。',
      },
      gitleaks: {
        release:
          '下载压缩包并将 `gitleaks.exe`（或整个解压目录）放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需 Go 环境、无需改 PATH。',
        goInstall: '通过 Go 工具链安装（自动探测 `~/go/bin`；macOS 也可用 `brew install gitleaks`）。',
        note: '默认开启 `--redact` 脱敏模式扫描工作区，不会把真实明文密钥写入数据库。',
      },
      go: {
        download:
          '`go vet` 随官方 Go 工具链一起分发。下载安装 Go 并确保 `go` 在系统 `PATH` 上，安装后点击上方「重新探测」或重启 Fizzra 生效。',
      },
      gofmt: {
        download:
          '`gofmt` 随官方 Go 工具链一起分发，不需要单独安装。安装 Go 并确保其 `bin/` 目录在系统 `PATH` 上，即可同时解锁 `gofmt` 与 `go-vet`。',
      },
      'golangci-lint': {
        goInstall: '通过 Go 安装 v2 版本（即使 `~/go/bin` 未加入 PATH 也会自动探测）。',
        release:
          '下载预编译二进制放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH。',
      },
      gosec: {
        goInstall: '通过 Go 安装（自动探测 `GOPATH/bin` 与 `~/go/bin`）。',
        release:
          '下载预编译 `gosec` 二进制放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH。',
      },
      govulncheck: {
        goInstall:
          '通过 Go 安装（自动探测 `GOPATH/bin` 与 `~/go/bin`），也可把二进制放入 `<fizzra>/tools/` 或 `FIZZRA_TOOLS_DIR`。',
      },
      hadolint: {
        release:
          '下载 `hadolint-windows-x86_64.exe` 直接放入 `<fizzra>/tools/` 即可识别（无需重命名，也可改名为 `hadolint.exe`），点击上方「重新探测」生效。',
        winget: 'Windows 命令行安装（也支持 `scoop install hadolint` 或 macOS `brew install hadolint`）。',
        note: '仓库不含 Dockerfile 时会自动跳过。',
      },
      jscpd: {
        npmGlobal: '全局安装（自动探测 `PATH` 与 `%APPDATA%\\npm`，安装后点击「重新探测」或重启生效）。',
        npmLocal: '在单个项目内安装，扫描该项目时自动从 `node_modules/.bin` 运行。',
        note: 'JSON 报告会输出到隔离的临时目录并在读取后自动清理，不会污染被扫描仓库。',
      },
      knip: {
        npmGlobal: '全局安装（自动探测 `PATH` 与 `%APPDATA%\\npm`，安装后点击「重新探测」或重启生效）。',
        npmLocal: '在单个项目内安装，扫描该项目时自动从 `node_modules/.bin` 运行。',
        note: '标准 JS/TS/Vite/Vue/React 项目无需额外配置 `knip.json` 即可开箱运行。',
      },
      'osv-scanner': {
        release:
          '下载对应平台单文件二进制（重命名为 `osv-scanner.exe` 或保留原名）放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需 Go 环境、无需改 PATH。',
        goInstall: '通过 Go 工具链安装（自动探测 `~/go/bin`；macOS 也可用 `brew install osv-scanner`）。',
        note: '一次通吃 JS/TS、Python、Java、PHP 与 C# 锁文件；Go 与 Rust 自动跳过，避免与 `govulncheck` / `cargo-audit` 重复。',
      },
      oxlint: {
        npmGlobal: '全局安装（自动探测 `PATH` 与 `%APPDATA%\\npm`，安装后点击「重新探测」或重启生效）。',
        npmLocal: '在单个项目内安装，扫描该项目时自动从 `node_modules/.bin` 运行。',
        release:
          '下载独立 `oxlint` 二进制放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH。',
        note: '零配置开箱即用，不需要项目里有任何配置文件。',
      },
      phpstan: {
        release:
          '下载 `phpstan.phar` 直接放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR`、`FIZZRA_PHPSTAN_HOME` 或 `<project>/tools/`，无需配置 PATH。',
        composer: '通过 Composer 全局安装（需确保 Composer 全局 `bin` 目录在系统 `PATH` 上）。',
        note: '需要本机 `PATH` 上有 PHP 7.4 或更高版本（可用 `php -v` 确认）。',
      },
      pmd: {
        release:
          '下载 `pmd-dist-*.zip`，把解压后的 `pmd-bin-*` 文件夹直接放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`（也可设置 `FIZZRA_PMD_HOME` 或加入 `PATH`）。',
        note: '需要本机 `PATH` 上有 JDK 17 或更高版本。',
      },
      roslynator: {
        dotnetTool:
          '通过 .NET 全局工具安装（即使 `~/.dotnet/tools` 未加入 PATH 也会自动探测；也可把二进制放入 `<fizzra>/tools/`）。',
        note: '需要先装 .NET SDK 8 或更高版本；不会往项目添加 NuGet 包，也不改动 `.csproj`。',
      },
      ruff: {
        pip: '通过 pip 安装（自动探测 Windows `Scripts/` 与 `~/.local/bin`，且会自动回退 `python -m ruff`）。',
        release:
          '下载独立单文件 `ruff` 二进制放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需 Python 环境。',
      },
      shellcheck: {
        release:
          '下载单文件 `shellcheck.exe`（或解压目录）放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH，点击上方「重新探测」生效。',
        winget: 'Windows 命令行安装（也支持 `scoop install shellcheck` 或 macOS `brew install shellcheck`）。',
        note: '仓库不含 `.sh` / `.bash` / `.ksh` 脚本时会自动跳过。',
      },
      spotbugs: {
        release:
          '下载 `spotbugs-*.zip`，把解压后的 `spotbugs-*` 文件夹直接放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`（也可设置 `FIZZRA_SPOTBUGS_HOME` 或加入 `PATH`）。',
        note: '需要本机 `PATH` 上有 JDK 17 或更高版本；SpotBugs 分析的是编译产物，扫描前需先构建项目。',
      },
      staticcheck: {
        goInstall: '通过 Go 安装（自动探测 `GOPATH/bin` 与 `~/go/bin`）。',
        release:
          '下载预编译 `staticcheck` 二进制放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH。',
      },
      trivy: {
        release:
          '下载单文件 `trivy.exe` 放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH，点击上方「重新探测」生效。',
        winget: 'Windows 命令行安装（也支持 `scoop install trivy` 或 macOS `brew install trivy`）。',
        note: 'IaC config 模式使用内嵌 Rego 规则 100% 离线运行（无需下载漏洞库），覆盖 Dockerfile、Docker Compose、Kubernetes YAML、Helm Chart 与 Terraform；无 IaC 清单时自动跳过。',
      },
      tsc: {
        typescript:
          '在被扫描项目内安装 TypeScript（本分析器刻意运行项目自己的编译器，而非全局版本，确保与构建结果一致）。',
        vueTsc: '若被扫描项目包含 `.vue` 文件，同时安装 `vue-tsc` 以检查模板与组件类型。',
        note: '项目内需有 `tsconfig.json`（或 `jsconfig.json`），类型检查遵循其严格度配置。',
      },
      ty: {
        pip: '通过 pip 安装（自动探测 `~/.local/bin` 与 Windows Python `Scripts/`；也可使用 `uv tool install ty`）。',
        release:
          'Astral 出品的 Rust 单文件二进制，直接下载 `ty.exe` 放入 `<fizzra>/tools/`、`FIZZRA_TOOLS_DIR` 或 `<project>/tools/`，无需改 PATH。',
      },
    },
    allAvailable: '全局外部工具均已就绪',
    allAvailableSub: '这不代表每个项目都能跑全部检查：装在各项目里的工具由项目自己提供。',
    ciBody: 'CI 命令与本地共用同一套分析器和质量门禁，本地绿与流水线绿含义一致。',
    ciHelp:
      '选择语言并复制配置：GitHub 存为 .github/workflows/fizzra.yml，GitLab 合并进 .gitlab-ci.yml。缺失工具的分析器会自动跳过；门禁未通过时构建失败并保留报告产物，可通过 fail-on 或 min-score 调整松紧。',
    ciLang_go: 'Go',
    ciLang_rust: 'Rust',
    ciLang_python: 'Python',
    ciLang_javascript: 'JS / TS',
    ciLang_java: 'Java',
    ciLang_csharp: 'C#',
    ciLang_cpp: 'C / C++',
    ciLang_php: 'PHP',
    ciStep1: '选一个语言，复制下面的文件内容。',
    ciStep2: 'GitHub 存成 .github/workflows/fizzra.yml；GitLab 合并进 .gitlab-ci.yml。',
    ciStep3: '推一次提交，流水线就会跑起来。缺哪个工具，对应的检查会被跳过，不影响构建。',
    ciNote: '门禁不过时构建失败，报告仍作为产物保留。想调松紧，改 fail-on 或加 min-score。',
  },

  issueDetail: {
    backToProject: '返回项目',
    projectNav: '项目',
    whyThisMatters: '为什么重要',
    location: '位置',
    source: '源码',
    details: '详情',
    toolOutput: '分析器输出',
    detected: '发现时间',
    firstSeen: '首次出现',
    analyzer: '分析器',
    rule: '规则',
    fingerprint: '指纹',
    newInScan: '本次扫描新增',
    knownFromBefore: '上次扫描中已存在',
    fingerprintNote: '指纹在多次扫描间保持稳定，因此即使行号变动，同一个问题仍能被识别。',
    ruleDocs: '规则文档 ↗',
    ignore: '忽略',
    falsePositive: '标记误报',
    reopen: '重新打开',
    notFound: '未找到该问题。',
    copyLocation: '位置',
    copyFingerprint: '指纹',
    copyFixPrompt: '复制修复指令',
    copiedFixPrompt: '已复制修复指令，可直接粘贴给 IDE 或 AI 编程代理使用。',
    drawerWiden: '宽屏展开',
    drawerNarrow: '恢复标准',
    copiedLabel: '已复制{label}',
    markedAs: '已标记为{status}。',
    reopened: '问题已重新打开。',
  },

  fix: {
    heading: '建议修改',
    exampleHeading: '修改示例',
    genericTag: '通用规则示例',
    before: '修改前',
    after: '修改后',
  },

  ai: {
    providersHeading: 'AI 模型配置',
    providersSub:
      '可选配置 OpenAI 兼容或 Anthropic 模型，用于扫描中文总评与单问题解读。绝不修改用户源码，也不影响确定性评分与门禁。',
    providersSubShort:
      '可选接入 OpenAI 兼容或 Anthropic 模型，仅只读提炼与解读，不改源码也不影响评分门禁。',
    addProvider: '添加模型',
    addProviderTitle: '添加 AI 模型配置',
    editProviderTitle: '编辑 AI 模型配置',
    providersEmpty:
      '尚未配置模型。无需配置任何 Key，即可离线使用「复制修复指令」与 `fizzra mcp`。',
    offlineNoteActive:
      '当前已开启离线模式：公网模型域名将被自动拦截，本机回环模型（如 Ollama / LM Studio）仍可正常调用。',
    offlineNoteIdle:
      "API Key 永不以明文回传浏览器；也支持填写环境变量占位符（例如 {'${OPENAI_API_KEY}'}）。",
    colName: '名称',
    colProtocol: '协议',
    colModel: '模型',
    colEndpoint: '地址',
    colKey: 'API Key',
    colActions: '操作',
    defaultTag: '默认',
    localTag: '本机',
    cloudTag: '远程',
    noKey: '（未填）',
    testBtn: '测连通',
    testSuccess: '模型「{name}」连通测试成功。',
    testFailed: '模型连通测试失败。',
    formName: '配置名称',
    phName: '如 DeepSeek、本机 Ollama',
    sectionConnection: '连接与鉴权',
    sectionModelParams: '模型与参数',
    sectionPrefsNote: '背景与审查偏好',
    sectionPrefsGuide: '仓库约定文档',
    prefsGuideFoundBadge: '已发现 {file}',
    prefsGuideNoneBadge: '未检测到',
    formProtocol: '接口协议',
    protoOpenAI: 'OpenAI 兼容（/chat/completions）',
    protoAnthropic: 'Anthropic 原生（/v1/messages）',
    protoOpenAIShort: 'OpenAI 兼容',
    protoAnthropicShort: 'Anthropic 原生',
    fetchModels: '获取模型',
    fetchModelsSuccess: '已获取 {count} 个可用模型。',
    fetchModelsEmpty: '接口未返回模型列表，请手动输入模型名称。',
    fetchModelsError: '获取模型列表失败。',
    needBaseUrlForModels: '请先填写 Base URL 再获取模型列表。',
    formBaseUrl: 'Base URL',
    phBaseUrl: 'https://api.openai.com/v1 或 http://127.0.0.1:11434/v1',
    hintBaseUrl: '通用兼容 OpenAI、DeepSeek、通义/Gemini 中转站、OpenRouter、本机 Ollama 与 LM Studio。',
    formModel: '模型名称',
    phModel: '如 deepseek-chat、gpt-4.1-mini、qwen2.5-coder:14b',
    formApiKey: 'API Key',
    phApiKey: "sk-... 或 {'${OPENAI_API_KEY}'}",
    phApiKeyEdit: '留空则保留当前已保存的密钥',
    hintApiKey: "保存在本地 SQLite 或按 {'${ENV_VAR}'} 运行时读取环境变量，界面仅展示脱敏状态。",
    formTimeout: '超时（秒）',
    formDefault: '设为默认模型',
    validateRequired: '名称、Base URL 与模型名称均不能为空。',
    providerCreated: 'AI 模型配置已添加。',
    providerUpdated: 'AI 模型配置已更新。',
    providerDeleted: 'AI 模型配置已删除。',
    deleteConfirmTitle: '删除 AI 模型配置？',
    deleteConfirmBody: '确认删除「{name}」？',
    loadProvidersError: '加载 AI 模型配置失败。',
    saveProviderError: '保存 AI 模型配置失败。',
    deleteProviderError: '删除 AI 模型配置失败。',

    promptPackHeading: '项目修复提示词',
    promptPackSub:
      '无需模型与 API Key，自动提取门禁缺口与去噪后的高优问题并按文件分组，附带 fizzra_verify 验收步骤，复制即可直接发给任意 AI 编程工具。',
    promptPackStats: '{included} 条问题 · {files} 个文件 · 约 {tokens} tokens',
    promptPackStatsTruncated: '{included}/{total} 条问题 · {files} 个文件 · 约 {tokens} tokens',
    promptPackStatsZero: '0 条待修问题 · 约 {tokens} tokens',
    promptPackCopy: '复制修复提示词',
    promptPackCopied: '已复制项目级修复提示词，可直接粘贴给 IDE 或 AI 代理执行。',
    promptPackSelectSeverity: '请至少勾选一个严重度等级以生成修复提示词。',
    filterNewOnly: '仅本次新增',
    filterIncludeTransitive: '含传递依赖',

    refineHeading: 'AI 深度提炼',
    modeFixPrompt: '分步修复指令',
    modeScanSummary: '诊断报告',
    modeLocalPack: '本地提示词',
    focusRead: '专注阅读',
    runningBadge: '生成中',
    generateFixPrompt: 'AI 提炼修复指令',
    fixPromptHint:
      '调用已配置模型，把本次扫描告警按根因去重并提炼成按文件分组、可直接复制给 AI 编程代理执行的分步修复指令。',
    copiedFixPrompt: '已复制 AI 提炼的修复指令。',

    summaryHeading: 'AI 诊断报告',
    summaryHint:
      '严格基于本次确定性扫描结果，生成健康度一句话结论、Top 3 根因聚类与修复先后建议。',
    generateSummary: 'AI 生成诊断报告',
    regenerateSummary: '重新生成',
    copiedSummary: '已复制 AI 诊断报告。',
    prefsBtn: '项目背景',
    prefsTitle: '项目 AI 上下文',
    prefsNoteLabel: '项目背景与审查偏好备注',
    prefsNotePlaceholder: '例如：内网 Go + Wails 桌面工具，保持最小改动且不引入重型第三方依赖。',
    prefsGuideLabel: '只读附带仓库约定文档（AGENTS.md / CLAUDE.md 摘录）',
    prefsGuideFound: '已在项目根目录发现：{file}（只读、自动脱敏，上限 8 KiB）。',
    prefsGuideNotFound: '项目根目录未检测到 AGENTS.md 或 CLAUDE.md。',
    prefsSaved: '项目 AI 偏好已保存。',
    loadPrefsError: '加载项目 AI 偏好失败。',
    savePrefsError: '保存项目 AI 偏好失败。',

    explainHeading: 'AI 问题解读',
    explainBtn: 'AI 解读',
    regenerateExplain: '重新解读',
    explainHint: '结合脱敏后的本地源码上下文，解读成因、真实风险与只读参考修复思路。',
    explainNoProviderHint:
      '在系统设置配置模型后即可在抽屉内直接解读；不配模型也可直接点下方「复制修复指令」。',
    explainCollapsedHint: '已生成 AI 问题解读',
    explainClickExpand: '点击展开',
    copiedExplain: '已复制 AI 问题解读。',
    configureInSystem: '去配置模型',
    stopBtn: '停止',
    expand: '展开',
    collapse: '收起',
    noProviderWarn: '尚未配置 AI 模型，请先前往系统设置添加。',
    offlineBlockedWarn: '当前处于离线模式，已拦截远程模型请求；请改用本机模型或关闭离线模式。',
    confirmSendTitle: '确认发送至远程模型',
    confirmLeadSummary: '即将调用远程模型生成本次扫描的诊断报告：',
    confirmLeadFixPrompt: '即将调用远程模型提炼面向 AI 代理的分步修复指令：',
    confirmLeadExplain: '即将调用远程模型解读该问题及脱敏源码片段：',
    confirmFactHost: '目标端点',
    confirmFactModel: '使用模型',
    confirmFactScope: '发送范围',
    confirmFactScopeSummary: '扫描指标 + 最多 {count} 条脱敏问题',
    confirmFactScopeExplain: '{file} 脱敏片段',
    confirmPrivacyNote: '已知密钥、私钥与 .env 文件已自动排除或脱敏，绝不改写本地源码。',
    confirmSummaryBody:
      '将发送本次扫描指标及最多 {count} 条脱敏问题摘要至 {host}（模型：{model}），生成中文诊断报告。已知密钥与 .env 文件已自动排除/脱敏，是否继续？',
    confirmFixPromptBody:
      '将发送本次扫描指标及最多 {count} 条脱敏问题摘要至 {host}（模型：{model}），提炼面向 AI 代理的分步修复指令。已知密钥与 .env 文件已自动排除/脱敏，是否继续？',
    confirmExplainBody:
      '将发送该问题及来自 {file} 的脱敏源码片段至 {host}（模型：{model}）。密钥与 .env 文件已自动排除/脱敏，是否继续？',
    confirmProceed: '确认发送并生成',
    streamFailed: 'AI 流式响应中断。',
  },

  chart: {
    scoreHistory: '评分趋势',
    completedAnalyses: '{count} 次已完成的分析，由旧到新。',
    issueMix: '问题构成变化',
    issueMixSub: '每次分析的堆叠数量。',
    noAnalyses: '还没有完成的分析。运行一次扫描即可查看趋势。',
    seriesScore: '评分',
    tooltipScore: '评分：<strong>{score}</strong> / 100',
    tooltipIssues: '问题：{total}（{critical} 严重，{errors} 错误）',
    tooltipGate: '门禁：{status}',
    gateMarkLine: '门禁 {score}',
    severityByIssues: '按等级统计的问题',
    noIssues: '无问题',
    countBySeverity: '{count} 个{severity}',
  },

  // 内置规则文案按 model.Rule.Name 索引，不能放 Go 侧：Message 参与指纹计算，改语言会破坏新旧问题对比
  // 未收录的规则回退服务端英文
  rule: {
    'no-panic': {
      message: '在初始化之外调用了 panic()',
      advice: '应返回 error 而非 panic；库没有权力让整个进程崩溃。',
      fixNote: '由调用方决定如何处理失败；panic 剥夺了这个选择。',
    },
    'defer-in-loop': {
      message: '在循环体内使用 defer',
      advice: 'defer 在所在函数返回时才执行，而不是每次迭代。把循环体抽成函数，或显式关闭。',
      fixNote: '把循环体移入独立函数后，defer 每次调用只执行一次。',
    },
    'context-background-in-request-path': {
      message: '在请求路径上使用了 context.Background()',
      advice: '应基于传入的请求派生 context，让取消信号和超时能够传递下去。',
      fixNote: '请求自带的 context 会携带客户端超时，并随连接断开而取消。',
    },
    'goroutine-captures-loopvar': {
      message: 'goroutine 闭包捕获了循环变量',
      advice: '把值作为参数传入，或在循环内遮蔽它；否则所有 goroutine 可能读到最终值。',
      fixNote: '参数在每次迭代时求值，因此每个 goroutine 拿到各自的值。',
    },
    'mutex-by-value': {
      message: '按值复制了 sync.Mutex',
      advice: '应传递指针。复制互斥锁会静默复制其状态，锁将不再保护任何东西。',
      fixNote: '使用指针只保留一个互斥锁；复制出的版本锁的是另一个锁。',
    },
    'sleep-in-loop': {
      message: '在循环中使用 time.Sleep',
      advice: '改用 ticker，或使用可响应 context 的退避定时器，让循环能够被取消。',
      fixNote: '配合 context select 的 ticker 可以被中断，Sleep 不能。',
    },
    'discarded-error': {
      message: '丢弃了 error 返回值',
      advice: '应处理、向上返回，或带上上下文记录日志。静默失败是最难排查的一类问题。',
      fixNote: '包装错误既保留了错误链，又让失败可见。',
    },
    'error-shadowed-by-nil': {
      message: 'error 变量被 nil 遮蔽',
      advice: '在外层作用域声明 error，用 = 而非 := 赋值，否则外层的 error 始终是零值。',
      fixNote: '外层 `err` 被赋值而非遮蔽，因此判断读到的是真实的错误。',
    },
    'command-injection': {
      message: '用户输入被拼入了 shell 命令',
      advice: '应传递独立的参数，绝不要把输入交给 sh -c。',
      fixNote: '参数以列表形式传入，不经过 shell，因此元字符不起作用。',
    },
    'weak-random': {
      message: '安全敏感场景使用了 math/rand',
      advice: '应使用 crypto/rand。math/rand 的种子可预测，不适合生成令牌、密钥或随机数。',
      fixNote: 'crypto/rand 从操作系统的熵源读取。',
    },
    'broken-hash': {
      message: '使用了已被攻破的哈希算法',
      advice: '完整性校验应使用 SHA-256 或更强算法；口令应使用 bcrypt/argon2。',
      fixNote: 'SHA-256 具备抗碰撞性，MD5 与 SHA-1 不具备。',
    },
    'insecure-tls': {
      message: '关闭了 TLS 校验',
      advice: '应移除 InsecureSkipVerify。若原因是自签证书，改为固定信任的 CA。',
      fixNote: '针对固定的 CA 池校验，既保留检查又不必信任所有证书。',
    },
    'hardcoded-credential': {
      message: '源码中硬编码了凭据或密钥',
      advice: '应从环境变量或密钥管理服务读取；已提交的密钥必须轮换。',
      fixNote: '取值来自环境变量，仓库中不再包含密钥。',
    },
    'sql-injection': {
      message: '以字符串拼接构造 SQL',
      advice: '应使用参数化查询，绝不把值插进 SQL 文本。',
      fixNote: '占位符让值完全不进入 SQL 语法。',
    },
    'unsafe-file-permissions': {
      message: '写入文件时权限过于宽松',
      advice: '可能含敏感数据的文件应使用 0600，目录应使用 0750 或更严格。',
      fixNote: '0600 表示仅所有者可读。',
    },
    'unsafe-pointer': {
      message: '使用了 unsafe.Pointer',
      advice: '除非别无选择，否则应避免 unsafe；并记录使该转换成立的前提条件。',
      fixNote: '带类型的转换避免绕过类型系统。',
    },
    'wails-events-emit-in-loop': {
      message: '在循环中调用 EventsEmit',
      advice: '应批量收集后一次性发送；逐次发送会淹没 JS 桥，导致界面卡死。',
      fixNote: '一次发送整个切片，桥的通信量保持恒定。',
    },
    'wails-dialog-unchecked': {
      message: '丢弃了 dialog 的返回值',
      advice: 'dialog 返回 (result, error)。把用户取消当成确认，会删除用户本想保留的数据。',
      fixNote: '检查返回值后，用户取消时不会执行任何操作。',
    },
    'wails-browser-open-url': {
      message: 'BrowserOpenURL 使用了未校验的 URL',
      advice: '应按白名单校验 scheme。file:// 与自定义 scheme 会触达本地处理器，攻击者可控的链接等于本地代码执行。',
      fixNote: '拒绝任何非 http(s) 的 URL，使其无法触达本地处理器。',
    },
    'wails-frontend-hardcoded-path': {
      message: 'Go 源码中硬编码了前端路径',
      advice: '应相对于可执行文件或内嵌资源解析路径，以便打包后仍然有效。',
      fixNote: '资源已内嵌，因此打包后的二进制中路径同样有效。',
    },
    'wails-wailsjson-legacy-fields': {
      message: 'wails.json 中包含旧格式字段',
      advice: '应移除废弃字段并改用 v2 schema；陈旧字段会在构建时被静默忽略。',
      fixNote: 'v2 schema 才是工具链真正读取的那一份。',
    },
    'unresolved-marker': {
      message: '源码中遗留了未处理的标记',
      advice: '应处理该标记或将其转为可跟踪的 issue；无人认领的标记会无限期堆积。',
      fixNote: '引用真实的 issue 编号，让后续处理保持可见。',
    },
    'commented-out-code': {
      message: '被注释掉的代码',
      advice: '应直接删除。版本控制记录了旧版本，而注释掉的代码会静默失效。',
      fixNote: '历史留在仓库里，文件保持可读。',
    },
    'debug-output-left': {
      message: '库代码中遗留了调试输出',
      advice: '应改用项目日志组件以便按等级过滤，或直接删除该调用。',
      fixNote: '分级日志在不写标准输出的前提下保留了诊断能力。',
    },
  },
}

export default zh
