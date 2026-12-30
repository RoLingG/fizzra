// 英文文案是键的事实来源，`as const` 保证加 key 漏翻译会编译报错
// 插值一律写具名占位符，复数写 `单数 | 复数 | 复数`
const en = {
  nav: {
    dashboard: 'Dashboard',
    projects: 'Projects',
    rules: 'Rules',
    system: 'System',
  },

  app: {
    brandSub: 'Code quality review',
    sections: 'Sections',
    analyzersUnavailable: 'no analyzers unavailable | {count} analyzer unavailable | {count} analyzers unavailable',
    tasksRunning: 'no tasks running | {count} task running | {count} tasks running',
    footerCounts: '{projects} projects · {rules} rules',
  },

  common: {
    cancel: 'Cancel',
    save: 'Save',
    delete: 'Delete',
    close: 'Close',
    copy: 'Copy',
    copied: 'Copied',
    refresh: 'Refresh',
    back: 'Back',
    edit: 'Edit',
    scan: 'Scan',
    reset: 'Reset',
    never: 'never',
    justNow: 'just now',
    notAvailable: 'n/a',
    none: '—',
    all: 'All',
    projectWide: 'project-wide',
    loading: 'Loading…',
  },

  theme: {
    label: 'Theme',
    light: 'Light',
    dark: 'Dark',
    auto: 'System',
  },

  language: {
    label: 'Language',
    en: 'English',
    zh: '中文',
  },

  severity: {
    critical: 'Critical',
    error: 'Error',
    warning: 'Warning',
    info: 'Info',
  },

  status: {
    open: 'Open',
    ignored: 'Ignored',
    falsePositive: 'False positive',
    pending: 'Pending',
    running: 'Running',
    canceling: 'Canceling',
    success: 'Success',
    failed: 'Failed',
    canceled: 'Canceled',
  },

  gate: {
    passed: 'Passed',
    failed: 'Failed',
    skipped: 'Skipped',
    violation: {
      minScore: 'Score is below the minimum',
      maxCritical: 'Too many critical issues',
      maxHigh: 'Too many high-severity issues',
      maxComplexity: 'Complexity exceeds the limit',
      minCoverage: 'Coverage is below the minimum',
      default: 'Quality gate condition failed',
    },
  },

  quality: {
    security: 'Security',
    bugs: 'Bug risk',
    maintainability: 'Maintainability',
    complexity: 'Complexity',
    coverage: 'Coverage',
    notMeasured: 'not measured',
  },

  // description 逐字抄自 Go 侧 Description()，缺译文回退时与这里一致
  analyzer: {
    custom: {
      name: 'Custom rules',
      summary: 'Built-in rules, including Go/Wails checks',
      description:
        "Evaluates Fizzra's own rule set: correctness, security hygiene and Go/Wails specific patterns defined in fizzra.yaml or the web UI.",
    },
    wails: {
      name: 'Wails',
      summary: 'Wails project structure and binding checks',
      description:
        'Wails project structure, runtime API usage (EventsEmit, Window, Dialog, BrowserOpenURL) and binding surface review.',
    },
    metrics: {
      name: 'Metrics',
      summary: 'Size, complexity and duplication metrics',
      description:
        'Computes code size, cyclomatic complexity, function length, parameter counts and duplication. Produces the metrics behind the quality score.',
    },
    gofmt: {
      name: 'gofmt',
      summary: 'Go formatting check',
      description: 'Reports Go files that are not gofmt-formatted. Uses the local Go toolchain.',
    },
    'go-vet': {
      name: 'go vet',
      summary: 'Go vet: bad Printf verbs, lost cancels, unreachable code',
      description:
        'Runs go vet: suspicious constructs the compiler accepts, such as bad Printf verbs, lost cancel funcs and unreachable code.',
    },
    golangci: {
      name: 'golangci-lint',
      summary: 'Broad Go static analysis: unused code, errors, style',
      description:
        'Runs golangci-lint: unused code, error handling, style and a broad set of static analysis linters in one pass.',
    },
    staticcheck: {
      name: 'staticcheck',
      summary: 'Deep Go static analysis for bugs and suspicious code',
      description:
        'Runs staticcheck standalone: deep static analysis for bugs, simplifications and questionable code.',
    },
    gosec: {
      name: 'gosec',
      summary: 'Go security scan: injection, crypto, credentials, file modes',
      description:
        'Runs gosec: SQL/command injection, insecure crypto, hard-coded credentials, permissive file permissions and other OWASP-relevant Go patterns.',
    },
    govulncheck: {
      name: 'govulncheck',
      summary: 'Go dependency vulnerabilities, checked against the official database',
      description:
        'Runs govulncheck against the Go vulnerability database to find reachable CVEs in module dependencies.',
      option: {
        offline: {
          description:
            'Skip this check, because govulncheck must reach the Go vulnerability database. It has no usable local-database mode, so offline means skipping rather than degrading — reporting Go vulnerabilities from a stale database is more dangerous than reporting none.',
        },
      },
    },
    deadcode: {
      name: 'deadcode',
      summary: 'Go unreachable function analysis (whole-program RTA)',
      description:
        'Runs golang.org/x/tools/cmd/deadcode: whole-program reachability analysis from main packages to report unreachable Go functions across the module.',
      option: {
        includeTests: {
          description:
            'Pass -test to deadcode so test functions also count as entry points. Off by default: functions only reached by unit tests but never by production main packages are flagged as dead.',
        },
        includeGenerated: {
          description:
            'Pass -generated to deadcode to also report unreachable functions inside generated Go files. Off by default because generated code (protobuf, mocks, etc.) routinely emits unused helpers.',
        },
      },
    },
    ruff: {
      name: 'ruff',
      summary: 'Python lint and security rules',
      description:
        'Runs ruff: correctness, imports, style, complexity and the bandit-derived security rules for Python.',
      // 与后端 ruffRuleGroups 的 Key 一致
      option: {
        style: {
          description:
            "Line length, whitespace, blank lines and other pycodestyle formatting. A formatter's job; off by default because it dominates the issue list.",
        },
        docstrings: {
          description:
            'Missing or malformed docstrings (pydocstyle). A documentation policy rather than a defect, and the single largest source of noise on a real project.',
        },
        annotations: {
          description:
            'Missing type annotations (flake8-annotations). Useful as a ratchet on new code; noisy on a codebase that predates it.',
        },
        copyright: {
          description:
            'Missing copyright notice at the top of each file. An organisation policy, not a code quality signal.',
        },
        naming: {
          description: 'PEP 8 naming conventions (pep8-naming).',
        },
        pandas: {
          description: 'Pandas-specific anti-patterns (pandas-vet). Enable for data-science code.',
        },
        quotes: {
          description: 'Quote style consistency (flake8-quotes).',
        },
        todo: {
          description: 'Formatting of TODO comments (flake8-todos).',
        },
      },
    },
    ty: {
      name: 'ty',
      summary: 'Python static type checking (Astral ty)',
      description:
        'Runs Astral ty: fast static type checking for Python covering unresolved imports, invalid argument types, attribute errors and unreachable branches.',
    },
    bandit: {
      name: 'bandit',
      summary: 'Python security SAST with CWE tags (PyCQA Bandit)',
      description:
        'Runs PyCQA Bandit against Python code: injection, unsafe deserialization, weak crypto, risky subprocess/network calls and CWE-tagged security checks.',
      option: {
        includeTests: {
          description:
            'Also scan Python test directories and test_*.py files. Off by default because test suites routinely use assert statements and dummy credentials.',
        },
      },
    },
    oxlint: {
      name: 'oxlint',
      summary: 'JS/TS lint, including React, a11y and import checks',
      description:
        'Runs oxlint: correctness, suspicious patterns, TypeScript, React, accessibility and import checks for JavaScript and TypeScript.',
      option: {
        vuePlugin: {
          description:
            "Enable oxlint's Vue plugin (--vue-plugin), which adds the template-aware rules for .vue files. On by default: it adds the 31 Vue rules oxlint ships (measured: 111 → 142 rules) and no noise. Turning it off gives up those 31 checks; a .vue file's <script> block is linted either way.",
        },
        suspicious: {
          description:
            "Enable oxlint's suspicious category (-W suspicious) to flag code that is likely wrong or bug-prone beyond strict correctness checks.",
        },
        perf: {
          description:
            "Enable oxlint's perf category (-W perf) to catch avoidable runtime allocations and slow idioms.",
        },
        promise: {
          description:
            "Enable oxlint's promise plugin (--promise-plugin) to check async/Promise handling patterns and missing returns.",
        },
        import: {
          description:
            "Enable oxlint's import plugin (--import-plugin) for ES module import correctness and export consistency checks.",
        },
        react: {
          description:
            "Enable oxlint's React plugin (--react-plugin) for JSX and React Hooks correctness rules.",
        },
        a11y: {
          description:
            "Enable oxlint's JSX accessibility plugin (--jsx-a11y-plugin) for ARIA and semantic HTML checks in JSX/TSX.",
        },
        node: {
          description:
            "Enable oxlint's Node.js plugin (--node-plugin) for Node runtime best practices and API checks.",
        },
      },
    },
    tsc: {
      name: 'tsc',
      summary: 'TypeScript type checking',
      description:
        "Runs the project's own TypeScript compiler in check-only mode: type errors, impossible values, unsafe null handling and contract violations. Requires a tsconfig.json.",
    },
    biome: {
      name: 'biome',
      summary: 'JS/TS lint and formatting',
      description:
        "Runs Biome's linter: correctness, suspicious patterns and style for JavaScript, TypeScript, JSX/TSX, JSON and CSS. It enables several correctness rules oxlint's default set leaves off.",
      option: {
        css: {
          description:
            'Also check .css: unknown properties, duplicate declarations, empty blocks and !important. Note that Biome cannot read .scss or .less — not a configuration problem, it simply has no parser for them.',
        },
      },
    },
    knip: {
      name: 'knip',
      summary: 'JS/TS dead files, unused & unlisted dependencies',
      description:
        'Runs knip: unused files, unused or unlisted package.json dependencies, unresolved imports, and optionally unused exports and types across JS/TS projects.',
      option: {
        unusedExports: {
          description:
            'Report exported functions, variables and duplicate exports that are not imported anywhere in the project. Off by default to avoid noise in libraries or apps with dynamic entry points.',
        },
        unusedTypes: {
          description:
            'Report exported TypeScript types, interfaces, enums and namespace members that are not referenced anywhere. Off by default to keep findings focused on dead files and dependency hygiene.',
        },
      },
    },
    'osv-scanner': {
      name: 'osv-scanner',
      summary: 'Multi-language dependency vulnerabilities (JS/TS, Python, Java, PHP, C#)',
      description:
        'Runs Google OSV-Scanner against JS/TS, Python, Java, PHP and C# lockfiles and manifests to find known dependency vulnerabilities (CVE / GHSA).',
      option: {
        offline: {
          description:
            'Run osv-scanner with --offline using the local OSV database cache without making network requests. The global `offline` setting has the same effect on every analyzer.',
        },
        scoredTransitive: {
          description:
            'Count vulnerabilities in transitive dependencies against the quality score. Off by default: the project does not declare those packages directly, so they are always reported while this toggle controls whether they deduct from the score.',
        },
      },
    },
    gitleaks: {
      name: 'gitleaks',
      summary: 'Hardcoded secrets, API keys and private key detection',
      description:
        'Runs gitleaks across the workspace to detect hardcoded API keys, tokens, passwords and private keys using rules and entropy checks.',
      option: {
        redact: {
          description:
            'Pass --redact to gitleaks so matched secret values are masked before saving to the database or exporting reports. On by default for safety; turn off only when you need raw matched tokens locally.',
        },
      },
    },
    shellcheck: {
      name: 'ShellCheck',
      summary: 'Shell script static analysis (.sh / .bash / .ksh)',
      description:
        'Runs ShellCheck against .sh, .bash and .ksh scripts to catch quoting bugs, command injection hazards, syntax pitfalls and portability issues.',
    },
    hadolint: {
      name: 'Hadolint',
      summary: 'Dockerfile security, best practices and RUN shell checks',
      description:
        'Runs Hadolint against Dockerfile files to catch image security hazards, unpinned versions, cache-busting layers and RUN shell issues.',
    },
    actionlint: {
      name: 'actionlint',
      summary: 'GitHub Actions workflow static analysis (.github/workflows/*.yml)',
      description:
        'Runs actionlint against .github/workflows/*.yml files to catch GitHub Actions syntax errors, invalid expressions, runner typos and script injection hazards.',
    },
    trivy: {
      name: 'Trivy IaC',
      summary: 'Offline IaC misconfiguration audit (Dockerfile, Compose, K8s, Terraform)',
      description:
        'Runs Trivy in offline IaC config mode against Dockerfiles, Docker Compose, Kubernetes manifests, Helm charts and Terraform files to catch security misconfigurations.',
      option: {
        includeDockerfile: {
          description:
            'Include Dockerfile misconfiguration findings from Trivy. On by default; turn off if you already run Hadolint and want Trivy focused on Compose, Kubernetes and Terraform.',
        },
      },
    },
    depcruise: {
      name: 'depcruise',
      summary: 'JS/TS circular dependency and module graph checks',
      description:
        'Runs dependency-cruiser in zero-config mode to detect circular module imports and optionally orphan modules across JS/TS projects.',
      option: {
        orphans: {
          description:
            'Report orphan modules that have neither incoming nor outgoing imports. Off by default to avoid noise on standalone entry scripts or config files.',
        },
        typeOnlyCycles: {
          description:
            'Include circular imports that consist solely of TypeScript `import type` edges. Off by default because type-only cycles are erased at compile time and cannot cause runtime initialization bugs.',
        },
      },
    },
    jscpd: {
      name: 'jscpd',
      summary: 'Token-based copy-paste and code clone detection',
      description:
        'Runs jscpd: token-based copy-paste and code clone detection across JavaScript, TypeScript, JSX/TSX, Vue and stylesheets.',
      option: {
        includeTests: {
          description:
            'Also check test and spec files (*.test.*, *.spec.*, __tests__/**) for duplicated code blocks. Off by default because test fixtures and setup code naturally repeat across cases.',
        },
      },
    },
    clippy: {
      name: 'clippy',
      summary: 'Rust lint: correctness, performance, idioms',
      description:
        'Runs cargo clippy: correctness, suspicious patterns, performance and idiomatic-Rust lints from the official Rust toolchain.',
    },
    pmd: {
      name: 'PMD',
      summary: 'Java lint: error-prone, performance, concurrency, design, security',
      description:
        'Runs PMD across its error-prone, best-practices, performance, concurrency, design and security categories — over three hundred rules. Style is excluded by default because it buries the real findings.',
    },
    spotbugs: {
      name: 'SpotBugs',
      summary: 'Java bytecode defects: credentials, SQL injection, resource leaks, null',
      description:
        'Runs SpotBugs against compiled bytecode: hard-coded credentials, SQL built from user input, unclosed resources and definite null dereferences. Requires a build output.',
    },
    rustfmt: {
      name: 'rustfmt',
      summary: 'Rust formatting check',
      description:
        'Reports Rust files that are not rustfmt-formatted. Uses the local Rust toolchain.',
    },
    cppcheck: {
      name: 'cppcheck',
      summary: 'C/C++ defect analysis (memory leaks, buffer overflows, dangling pointers)',
      description:
        'Runs cppcheck: memory leaks, buffer overflows, dangling pointers and similar defects. Needs no build and no compilation database.',
    },
    'clang-tidy': {
      name: 'clang-tidy',
      summary: 'Deep C/C++ analysis (command injection, dangling pointers, CERT C)',
      description:
        'Runs clang-tidy: command injection, dangling pointers, memory leaks and CERT C rules. Needs Python and a C/C++ standard library on the machine.',
    },
    roslynator: {
      name: 'Roslynator',
      summary: 'C# analysis (compiler diagnostics, .NET analyzers, code-quality rules)',
      description:
        'Runs Roslynator on the .csproj: compiler diagnostics, .NET built-in analyzers and code-quality rules. Adds no package to the project and does not touch the project file.',
    },
    phpstan: {
      name: 'PHPStan',
      summary: 'PHP type analysis (undefined methods, wrong argument types, unreachable branches)',
      description:
        'Runs PHPStan: undefined methods and properties, wrong argument types, unreachable branches and other type errors. Needs a PHP interpreter on the machine.',
    },
    'cargo-audit': {
      name: 'cargo-audit',
      summary: 'Rust dependency vulnerabilities, checked against RustSec',
      description:
        'Runs cargo audit: checks the packages locked in Cargo.lock against the RustSec advisory database (CVE/RUSTSEC ids). It examines dependencies, not this project’s code.',
      option: {
        offline: {
          description:
            'Run cargo-audit with --no-fetch, using the advisory snapshot already on disk. Unlike govulncheck this keeps working — it reports against a possibly stale database rather than skipping. The global `offline` setting has the same effect on every analyzer.',
        },
        scoredTransitive: {
          description:
            'Count vulnerabilities in transitive dependencies against the quality score. Off by default: the project cannot upgrade those directly, so their advisories track upstream release timing rather than the quality of this code. They are always reported; this only controls whether they affect the score.',
        },
      },
    },
  },

  progress: {
    starting: 'Starting…',
    preparingSources: 'Preparing sources…',
    indexingFiles: 'Indexing files…',
    savingResults: 'Saving results…',
    scoring: 'Scoring…',
    done: 'Done',
  },

  errors: {
    network: 'The request failed.',
    timeout: 'The request timed out. A large scan can take a while — try again or check the server logs.',
    generic: 'Something went wrong.',
    scanEventMalformed: 'Scan progress events are malformed; progress may not update live.',
    scanEventsLost: 'Live progress disconnected; scan progress has stopped updating. Reload the page to catch up.',
    notFound: 'Not found.',
    conflict: 'Conflict: that already exists, or this project is already being scanned.',
    invalidInput: 'The input was rejected.',
    internalError: 'The server hit an internal error.',
    queueFull: 'The scan queue is full. Try again shortly.',
    exportReport: 'Could not export the report.',
    loadSystem: 'Could not load server information.',
    loadProjects: 'Could not load projects.',
    loadProject: 'Could not load the project.',
    loadIssues: 'Could not load issues.',
    loadIssue: 'Could not load the issue.',
    loadDiff: 'Could not load scan comparison.',
    loadRules: 'Could not load rules.',
    detectProject: 'Could not detect project modules.',
    saveProject: 'Could not save the project.',
    deleteProject: 'Could not delete the project.',
    reorderProjects: 'Could not save the project order.',
    saveRule: 'Could not save the rule.',
    deleteRule: 'Could not delete the rule.',
    toggleRule: 'Could not change the rule state.',
    saveScanSettings: 'Could not save scan scope settings.',
    saveFramework: 'Could not update the project framework.',
    saveModules: 'Could not save scan modules.',
    saveAnalyzers: 'Could not save enabled analyzers.',
    saveIgnorePaths: 'Could not save custom ignore paths.',
    saveGate: 'Could not save the quality gate.',
    updateIssue: 'Could not update the issue.',
    startScan: 'Could not start the scan.',
    cancelScan: 'Could not cancel the scan.',
    copyFailed: 'Select the text and copy it manually.',
  },

  issue: {
    searchPlaceholder: 'Filter by message, file or rule…',
    severityPlaceholder: 'Severity',
    analyzerPlaceholder: 'Analyzer',
    statusPlaceholder: 'Status',
    newOnly: 'New only',
    sortBySeverity: 'By severity',
    sortByFile: 'By file',
    sortByAnalyzer: 'By analyzer',
    sortNewest: 'Newest first',
    summary: 'no issues matching the current filters | {count} issue matching the current filters | {count} issues matching the current filters',
    empty: 'No issues match the current filters.',
    colSeverity: 'Severity',
    colAnalyzer: 'Analyzer',
    colRule: 'Rule',
    colMessage: 'Message',
    colLocation: 'Location',
    colActions: 'Actions',
    badgeNew: 'new',
    badgeNewHint: 'Not present in the previous successful scan',
    badgeFix: 'fix available',
    badgeFixHint: 'A worked before/after example is available',

    origin_direct: 'direct dep',
    origin_transitive: 'transitive',
    originHint_direct:
      'This package is declared in Cargo.toml, so the project can upgrade it directly.',
    originTransitiveHint:
      'The project does not depend on this package directly; {path} pulled it in. Upgrading it here will not work — the dependency above it in the chain needs to move.',
    dependencyChain: 'Dependency chain',
    dependencyNoteTitle: '{count} findings come from third-party dependencies',
    dependencyNoteBody:
      'These are not problems in this project’s code. They are packages locked in Cargo.lock that match an advisory in the RustSec database. The project does not depend on them directly — they arrive through something else.',
    dependencyNoteUnscored:
      '{count} of them are transitive and are excluded from the quality score: this project cannot upgrade them, so counting them would make the score track upstream release timing rather than the quality of this code. Change this under cargo-audit settings on the System page.',

    whyThisMatters: 'Why this matters',
    location: 'Location',
    source: 'Source',
    details: 'Details',
    toolOutput: 'Analyzer output',
    detected: 'Detected',
    statusLabel: 'Status',
    fingerprint: 'Fingerprint',
    fingerprintNote:
      'The fingerprint is stable across scans, so an unchanged finding is recognised even when its line number moves.',
    related: 'Related',
    sameRule: 'Rule {rule} has {count} more',
    sameFile: 'Other issues in this file',
    activeFilters: 'Filtered by:',
    ruleDocs: 'Rule documentation ↗',
    openIssuePage: 'Open the issue page',
    issueActions: 'Issue actions',
    ignore: 'Ignore',
    falsePositive: 'False positive',
    reopen: 'Reopen',
    ignoreConfirmTitle: 'Ignore this issue?',
    ignoreConfirmBody: 'The issue will be hidden from the default view but kept in the database for audit.',
    triageIgnoreTitle: 'Ignore this issue',
    triageFalsePositiveTitle: 'Mark as false positive',
    triageInheritHint: 'Carries forward automatically across future scans by fingerprint and is excluded from score and gate. You can reopen it anytime under "Ignored & false positives".',
    triageNoteLabel: 'Note (optional)',
    triageNoteTitle: 'Note',
    triageNotePlaceholder: 'e.g. Intentional fixture code, or verified framework convention with no runtime risk…',
    triageNoteInline: 'Note: {note}',
    triagedAtLabel: 'Updated',
    viewOpen: 'Open',
    viewHidden: 'Ignored & FP',
    viewHiddenCount: 'Ignored & FP ({count})',
    viewAll: 'All',
    suppressedPill: '{count} ignored / FP · View',
    backToOpen: 'Back to open',
    copiedLabel: 'Copied {label}',
    markedAs: 'Marked as {status}.',
    reopened: 'Issue reopened.',
    copyLocation: 'location',
    copyFingerprint: 'fingerprint',
    copyFixPrompt: 'Copy Fix Prompt',
    copiedFixPrompt: 'Fix prompt copied — paste it into your IDE or AI coding agent.',
    drawerWiden: 'Widen',
    drawerNarrow: 'Standard',
  },

  dashboard: {
    emptyTitle: 'No projects yet',
    emptyBody: 'Register a repository to start reviewing it. The CLI can also add one automatically:',
    addProject: 'Add a project',
    overallQuality: 'Overall quality',
    headlineGood: 'In good shape overall',
    headlineFair: 'Reasonable, with room to improve',
    headlinePoor: 'Needs attention',
    headlineNone: 'Nothing to grade yet',
    sideGateTitle: 'Gates passing',
    sideLowest: 'Lowest scores',
    sideAll: 'All',
    gradeLabel: 'Grade',
    scoreUnavailable: 'Score unavailable',
    grade: {
      a: 'Excellent',
      b: 'Good',
      c: 'Fair',
      d: 'Pass',
      e: 'Weak',
      f: 'At risk',
    },
    noAnalyses: 'No completed analyses yet. Run a scan to get a score.',
    heroSummary:
      'Mean across {count} analysed project. {passing} of {count} passing the quality gate. | Mean across {count} analysed projects. {passing} of {count} passing the quality gate.',
    gaugeWorst: 'Worst',
    gaugeNow: 'Now',
    gaugeLine: 'Gate',
    gaugeBest: 'Best',
    bandRuns: 'Scans',
    bandPassed: 'Gate passed',
    bandFailed: 'Gate failed',
    affectedProjects: 'Projects',
    criticalAlertTitle: 'Critical findings need attention',
    security: {
      highLabel: 'High risk',
      highHeadline: '{count} critical',
      highDetail:
        '{count} critical and {errors} high-severity finding need attention before the next release. | {count} critical and {errors} high-severity findings need attention before the next release.',
      elevatedLabel: 'Elevated',
      elevatedHeadline: '{count} high-severity',
      elevatedDetail:
        'No critical findings, but {count} high-severity issue was reported. | No critical findings, but {count} high-severity issues were reported.',
      unknownLabel: 'Unknown',
      unknownHeadline: 'Not scanned',
      unknownDetail: 'Run a scan to get a security verdict.',
      lowLabel: 'Low risk',
      lowHeadline: 'No critical findings',
      lowDetail: 'No critical or high-severity issues in the latest analyses.',
    },
    coverageNotAvailable: 'n/a',
    coverageHint: 'No coverage profile — run go test -coverprofile',
    coverageMeasured: '{measured} of {total} project measured | {measured} of {total} projects measured',
    criticalSummary: '{count} critical issue across: {projects}. | {count} critical issues across: {projects}.',
    statOpenIssues: 'Open issues',
    statCritical: 'Critical',
    statHigh: 'High severity',
    statProjects: 'Projects',
    statCoverage: 'Coverage',
    statAcross: 'across {count} projects',
    statRequiresAction: 'Requires action',
    statErrorLevel: 'Error level',
    statAnalysed: '{count} analysed',
    sectionIssueMix: 'Issue mix',
    sectionIssueMixSub: 'Latest analysis of each project, combined.',
    sectionScoreHistory: 'Score history',
    sectionScoreHistorySub: 'Mean score per analysis run, oldest to newest.',
    sectionNeedsAttention: 'Needs attention',
    sectionNeedsAttentionSub: 'Lowest scoring projects first.',
    sectionRecent: 'Recent activity',
    sectionRecentSub: 'Most recent completed analyses.',
    issuesCount: '{count} issue | {count} issues',
  },

  projectsView: {
    intro:
      'A project points at a local directory or a Git repository. Registering the same directory twice is detected automatically.',
    addProject: 'Add project',
    empty: 'No projects registered yet.',
    colName: 'Name',
    colLanguage: 'Language',
    languageShort_javascript: 'JS / TS',
    colSource: 'Source',
    colScore: 'Score',
    colGate: 'Gate',
    colIssues: 'Issues',
    colLastScan: 'Last scan',
    scanning: 'Scanning',
    scanProgressTip: '{percent}% · {stage}',
    scanStageStarting: 'starting',
    scanStagePreparing: 'preparing sources',
    scanStageIndexing: 'indexing files',
    scanStageSaving: 'saving results',
    scanStageScoring: 'scoring',
    scanFailed: 'Scan failed',
    scanQueued: 'Scan queued for {name}.',
    scanCanceled: 'Canceled the scan for {name}.',
    editTitle: 'Edit project',
    addTitle: 'Add project',
    formName: 'Name',
    formDescription: 'Description',
    formLocalPath: 'Local path',
    formRepoUrl: 'Repository URL',
    sourceLocal: 'Local directory',
    sourceRepo: 'Git repository',
    formBranch: 'Branch',
    formBranchOptional: 'Branch (optional)',
    formKind: 'Framework',
    formLanguage: 'Language',
    language_go: 'Go',
    language_rust: 'Rust',
    language_python: 'Python',
    language_javascript: 'JavaScript / TypeScript',
    language_java: 'Java',
    language_csharp: 'C#',
    language_cpp: 'C / C++',
    language_php: 'PHP',
    formAnalyzers: 'Analyzers',
    formAccentLabel: 'Accent colour',
    stepSource: 'Code location',
    stepStack: 'What to check',
    nextStep: 'Next',
    prevStep: 'Back',
    sectionBasic: 'Basics',
    sectionBasicNote: 'Basic details of the project being scanned.',
    sectionLanguageNote: 'Selects which analyzers run. A language with no analyzers yet reports that nothing was checked rather than passing.',
    sectionModulesNote: 'Auto-detect or manually configure sub-modules and languages. Each module runs only its matching analyzers and merges into one report.',
    sectionSourceNote: 'A local directory is scanned in place; a repository is checked out first.',
    detectModulesBtn: 'Auto-detect',
    detectedModulesSummary: 'Detected {count} modules — review, edit, or add more below.',
    detectedSingleSummary: 'Detected a single-module {language} project. You can still add sub-modules below if needed.',
    phName: 'my-wails-app',
    phOptional: 'Optional',
    phLocalPath: 'D:\\code\\my-wails-app or /home/me/my-app',
    phRepoUrl: 'https://github.com/you/my-wails-app.git',
    phBranch: 'main',
    phBranchOptional: 'Leave empty to use the default branch',
    phAnalyzers: 'All available',
    hintLocalPath: 'Scanned in place. Leave empty when using a repository URL instead.',
    hintRepoUrl: 'Cloned into the workspace on first scan and fetched on later ones.',
    hintAnalyzers: 'Leave empty to run every available analyzer.',
    kindGo: 'Go',
    kindGoNote: 'Standard Go project',
    kindWails: 'Wails',
    wailsNote: 'Wails projects additionally run the runtime API and binding checks.',
    needsTools: 'needs {tools}',
    updated: 'Project updated.',
    registered: 'Project registered.',
    deleted: 'Project deleted.',
    deleteTitle: 'Delete this project?',
    deleteWarning: 'This cannot be undone. Analysis history and issue records are deleted with it.',
    deleteBody:
      'This deletes "{name}" along with its analysis history and issues. The repository itself is not touched.',
    selectedCount: '{count} projects selected',
    clearSelection: 'Clear selection',
    deleteSelected: 'Delete selected',
    deleteManyTitle: 'Delete these {count} projects?',
    deleteManyBody:
      'This deletes "{names}" along with their analysis history and issues. The repositories themselves are not touched.',
    deleteManyBodyMore:
      'This deletes "{names}" and {count} projects in total, along with their analysis history and issues. The repositories themselves are not touched.',
    deleteManyConfirmError: 'Type {word} to confirm',
    deletedMany: 'Deleted {count} projects.',
    deletedManyPartial: 'Deleted {done} of {total} — the rest may already have been removed.',
    validateNameRequired: 'A name is required.',
    validateNameLength: 'Use at least 2 characters.',
    validateSource: 'Provide either a local path or a repository URL.',
    modeSingle: 'Single language',
    modeMulti: 'Multi-module repo',
    multiEmptyHint: 'Adding a sub-module keeps the root automatically, or click Auto-detect.',
    analyzersDefaultSummary: 'All available (auto)',
    analyzersSelectedSummary: '{count} pinned',
    bulkManage: 'Bulk manage',
    bulkDone: 'Done',
    dragHandleTip: 'Drag to reorder (or long-press row)',
    dragDisabledSorted: 'Dragging paused while sorted by column',
    sortedByNotice: 'Sorted by "{column}" — custom drag order is paused.',
    restoreCustomOrder: 'Restore custom order',
    orderSaved: 'Project order saved.',
    selectAll: 'Select all projects',
    selectProject: 'Select project {name}',
  },

  project: {
    scanning: 'scanning…',
    backToProjects: 'Back to projects',
    branch: 'branch',
    scannedAt: 'scanned {when}',
    queuing: 'Queuing…',
    scanNow: 'Scan now',
    cancelScan: 'Cancel scan',
    canceling: 'Canceling…',
    scanCanceled: 'Scan canceled.',
    gateFailed: 'Quality gate failed',
    notScanned: 'not scanned',

    incompleteTag: 'Incomplete',
    scanFailedTitle: 'The last scan failed',
    scanFailedHint: 'Resolve the problem above, then press Scan now to try again.',
    incomplete: 'This scan was incomplete ({count} analyzers did not finish)',
    incompleteSub:
      'The analyzers below did not run to completion, so they contributed no findings. Fewer checks than normal means the score is inflated — treat it as unreliable rather than as a result.',
    incompleteTooltip: 'Did not finish: {analyzers}',
    noAnalyzerRan: 'No analyzer ran on this scan',
    noAnalyzerRanSub:
      'Every selected analyzer skipped, so no code was examined at all. The score and the issue counts are meaningless in this state.',
    skipped: 'This scan skipped {count} analyzers',
    skippedSub:
      'The analyzers below did not run, so they contributed no results. A skip usually means the repository has no matching files (such as Dockerfiles or shell scripts), a missing tool, or missing project config — it does not penalize the score or gate.',
    skippedTools: 'Missing tools: {tools}',
    skipsShow: 'Show skipped analyzers',
    skipsHide: 'Hide',
    statScore: 'Score',
    statIssues: 'Issues',
    statCode: 'Code',
    statComplexity: 'Complexity',
    statDuplication: 'Duplication',
    statCoverage: 'Coverage',
    unitOutOfHundred: '/100',
    hintGate: 'gate {status}',
    hintCriticalError: '{critical} critical · {errors} error',
    hintCriticalErrorSuppressed: '{critical} critical · {errors} error · {suppressed} ignored/FP',
    hintFilesFunctions: '{files} files · {functions} functions',
    hintWorst: 'worst {value}',
    hintCloneGroups: '{count} duplicate blocks',
    hintNoClones: 'no clones found',
    hintTestFiles: '{count} test files',
    tabIssues: 'Issues',
    tabOverview: 'Overview',
    tabMetrics: 'Metrics',
    tabHistory: 'History',
    tabAi: 'AI insights',
    tabSettings: 'Settings',
    runScanToSeeIssues: 'Run a scan to see issues.',
    scoreContribution: 'Score contribution',
    scoreContributionSub:
      'The total score is a weighted sum. Each dimension below shows what it contributed.',
    colDimension: 'Dimension',
    colWeight: 'Weight',
    colDetail: 'Detail',
    issueDistribution: 'Issue distribution',
    byAnalyzer: 'By analyzer',
    mostFrequentRules: 'Most frequent rules',
    colCount: 'Count',
    noMetrics: 'No metrics recorded yet.',
    size: 'Size',
    mFiles: 'Files',
    mTotalLines: 'Total lines',
    mCodeLines: 'Code lines',
    mCommentLines: 'Comment lines',
    mBlankLines: 'Blank lines',
    mFunctions: 'Functions',
    mTestFiles: 'Test files',
    mTestFunctions: 'Test functions',
    mComplexity: 'Complexity',
    mAverage: 'Average',
    mWorst: 'Worst',
    mDuplication: 'Duplication',
    mCoverage: 'Coverage',
    coverageNote:
      'Fizzra never runs your tests. Generate the profile yourself with go test -coverprofile=coverage.out ./... and scan again.',
    largestFiles: 'Largest files',
    largestFilesSub: 'The biggest files by code line count.',
    colFile: 'File',
    colLines: 'Lines',
    colCode: 'Code',
    colKind: 'Kind',
    kindTest: 'test',
    kindSource: 'source',
    mostComplex: 'Most complex functions',
    colFunction: 'Function',
    colLocation: 'Location',
    colComplexity: 'Complexity',
    colParams: 'Params',
    longestFunctions: 'Longest functions',
    duplicatedBlocks: 'Duplicated blocks',
    duplicatedBlocksSub: 'The same code appearing in more than one place, merged into contiguous ranges.',
    duplicatedBlocksMore: '{count} more duplicate blocks are not listed here; export the JSON report for the full set.',
    linesCount: '{count} lines',
    historyEmpty: 'No analyses yet.',
    colStarted: 'Started',
    colStatus: 'Status',
    colTrigger: 'Trigger',
    colScore: 'Score',
    colIssues: 'Issues',
    colGate: 'Gate',
    colDuration: 'Duration',
    colAnalyzers: 'Analyzers',
    scanDurationHeading: 'Scan duration & analyzer timings',
    scanDurationSub:
      'Per-analyzer execution times sorted slowest first, compared against the previous successful scan.',
    scanDurationTotal: 'Total',
    scanDurationBaseline: 'Baseline',
    scanDurationDeltaHint: 'Compared to previous successful scan ({prev})',
    scanDurationSame: 'Unchanged',
    scanDurationEmpty:
      'Per-analyzer timing breakdown is not recorded for this run. Run a new scan to see per-analyzer timings and historical deltas.',
    scanDurationStatusSkipped: 'Skipped',
    scanDurationStatusFailed: 'Failed',
    scanDurationShowSkipped: 'Show skipped analyzers ({count})',
    scanDurationHideSkipped: 'Hide skipped analyzers ({count})',
    scanDurationNew: 'New',
    scanDurationIssues: '{count} issues',
    scanDurationClickHint: 'Click to view per-analyzer timings',
    scanDurationDialogTitle: 'Analyzer timings',
    scanDurationSum: 'Cumulative',
    scanDurationSpeedup: '{ratio}× parallel speedup',
    scanDurationSlowest: 'Slowest',
    scanDurationAnalyzerCount: '{count} analyzers',
    scanDurationBottleneck: 'Bottleneck',
    scanDurationBottleneckHint: 'Hover to highlight the slowest analyzer',
    scanDurationWallShare: '{pct}% of wall time',
    scanDurationConcurrency: 'Parallelism',
    scanDurationParallelTag: 'speedup',
    scanDurationCumulative: 'Cumulative {sum}',
    scanDurationPrevShort: 'Prev {prev}',
    scanDurationLegendCurrent: 'Current',
    scanDurationLegendPrev: 'Previous',
    scanDurationHoverHint: 'Hover a row for markers and percentages',
    scanDurationShowDelta: 'Delta',
    scanDurationShowFast: 'Show {count} fast analyzers (under 2.5s, {sum} total)',
    scanDurationHideFast: 'Hide {count} fast analyzers (under 2.5s, {sum} total)',
    scanDurationTipCurrent: 'Current',
    scanDurationTipPrev: 'Previous',
    scanDurationTipDelta: 'Delta',
    scanDurationTipShare: 'Share of total',
    scanDurationTipIssues: 'Issues',
    colExport: 'Export',
    colActions: 'Actions',
    exportReport: 'Export',
    exportRunning: 'This scan is still running. Wait for it to finish to export.',
    exportHtml: 'HTML report (to read)',
    exportJson: 'JSON data (to process)',
    exportSarif: 'SARIF (code scanning platforms)',
    analyzersNone: 'No analyzers',
    scanScopeHeading: 'Scan scope & project type',
    scanScopeSub: 'Control which files and framework checks apply to this project. Changes take effect on the next scan.',
    modulesCardHeading: 'Scan modules & project type',
    modulesCardSub: 'Configure language modules and framework checks for future scans.',
    modulesSingleShort: 'Scanning the full repository as a single {language} module; add a subdirectory for multi-language mode.',
    scanFilterHeading: 'Scan filters',
    scanFilterSub: 'Choose which test files and paths to skip on future scans.',
    ignoreTestsLabel: 'Ignore test files',
    ignoreTestsShort: 'Exclude test-file issues and complexity warnings while keeping coverage stats.',
    ignoreTestsHint:
      'Exclude issues and complexity warnings from test files (*_test.go, *.test.*, *.spec.*, test_*.py, and __tests__/tests/test/testdata directories). Test file counts and coverage metrics remain reported.',
    ignoreTestsEnabled: 'Ignoring test files enabled. Takes effect on the next scan.',
    ignoreTestsDisabled: 'Ignoring test files disabled. Takes effect on the next scan.',
    ignoreTestsBadge: 'Tests ignored',
    frameworkLabel: 'Project framework',
    frameworkHint: 'Plain Go skips Wails-specific checks; Go + Wails enables Wails structure, runtime API, and binding reviews.',
    frameworkPlainGo: 'Plain Go',
    frameworkWails: 'Go + Wails',
    frameworkSavedPlainGo: 'Switched project framework to Plain Go. Takes effect on the next scan.',
    frameworkSavedWails: 'Switched project framework to Go + Wails. Takes effect on the next scan.',
    modulesLabel: 'Scan modules',
    modulesHint:
      'Specify subdirectories and their languages for mixed or multi-module repositories. Leave empty to scan the root with the primary language.',
    modulesDetect: 'Auto-detect',
    modulesUseSingle: 'Use single module',
    modulesSingleNote:
      'Currently scanning the entire repository as a single {language} module. Click Auto-detect or add a subdirectory below for multi-module scans.',
    modulesOptionalLabel: 'Sub-modules (optional for multi-language repos)',
    modulesOptionalHint:
      'If this repository contains separate frontend/backend or service folders, add their paths and languages here.',
    modulesRootLabel: 'root',
    modulesRemove: 'Remove',
    modulesPathPlaceholder: 'Relative subdir, e.g. frontend, services/api',
    modulesAdd: 'Add module',
    modulesBrowseTitle: 'Select module subdirectory',
    modulesSave: 'Save modules',
    modulesSaved: 'Saved {count} scan module(s). Takes effect on the next scan.',
    modulesSavedSingle: 'Switched back to single-module scan. Takes effect on the next scan.',
    modulesDetectedDraft: 'Detected {count} modules. Review and click Save modules to apply.',
    modulesDetectedSingle: 'Detected a single {language} module.',
    modulesErrInvalidPath: 'Enter a valid relative directory path (cannot contain .. or start with /).',
    modulesErrOutside: 'Selected directory is outside this project; choose a subdirectory inside the project.',
    modulesErrDuplicate: 'This path is already in the module list.',
    ignorePathsLabel: 'Custom ignore paths',
    ignorePathsShort: 'Exclude paths using .gitignore syntax; filters external analyzer findings too.',
    ignorePathsHint:
      'Add directories or glob patterns to skip (.gitignore syntax). Combines with .gitignore and "Ignore test files", and filters external linter findings too.',
    ignorePathsPlaceholder: 'Enter a relative path or glob, e.g. demo/**, *.pb.go, or click Browse',
    ignorePathsAdd: 'Add path',
    ignorePathsBrowse: 'Browse',
    ignorePathsBrowseTitle: 'Select project subdirectory to ignore',
    ignorePathsRemove: 'Remove',
    ignorePathsClear: 'Clear all',
    ignorePathsExamples:
      'Supported syntax: directory `demo/` · glob `generated/**` · suffix `*.pb.go` · negation `!demo/keep.go` (pasting a local subdirectory path auto-converts to a relative path).',
    ignorePathsEmpty: 'No custom ignore paths configured (only .gitignore and default skip directories apply).',
    ignorePathsErrInvalid: 'Enter a valid relative path or glob pattern (cannot be empty or a # comment).',
    ignorePathsErrDuplicate: 'This ignore path already exists.',
    ignorePathsErrRoot: 'Cannot ignore the project root itself; open a subdirectory first.',
    ignorePathsErrOutside: 'Selected directory is outside this project; choose a subdirectory inside the project.',
    ignorePathsSaved: 'Saved {count} custom ignore path(s). Takes effect on the next scan.',
    ignorePathsCleared: 'Cleared custom ignore paths. Takes effect on the next scan.',
    analyzersHeading: 'Enabled analyzers',
    analyzersSub: 'Choose whether to follow the automatic default set for this language and framework, or pick specific analyzers for this project.',
    analyzersModeDefault: 'Follow defaults (recommended)',
    analyzersModeCustom: 'Custom selection',
    analyzersDefaultSummary: 'Will automatically run {ready} of {total} applicable analyzers that are ready on this machine.',
    analyzersCustomCount: '{selected} of {total} selected',
    analyzersSelectReady: 'Select all ready',
    analyzersResetDefault: 'Restore defaults',
    analyzersNeedAtLeastOne: 'Select at least one analyzer, or switch back to "Follow defaults".',
    analyzersSave: 'Save analyzers',
    analyzersSavedDefault: 'Switched to default analyzer set. Takes effect on the next scan.',
    analyzersSavedCustom: 'Saved {count} enabled analyzer(s). Takes effect on the next scan.',
    analyzersSystemHint: 'Per-analyzer options and custom tool directories are managed globally in',
    analyzersSystemLink: 'System settings',
    analyzersFrameworkBadge: 'Wails',
    analyzersMissingTools: 'Missing: {tools}',
    analyzerGroup: {
      lint: 'Static analysis & linting',
      correctness: 'Correctness & bug risk',
      security: 'Security & vulnerabilities',
      architecture: 'Architecture & dependencies',
      maintainability: 'Maintainability',
      metrics: 'Metrics',
      wails: 'Framework checks',
      custom: 'Custom rules',
      other: 'Other',
    },
    scanningSettingsNotice: 'Scan in progress: changes saved here will not affect the running scan and will take effect on the next scan.',
    gateHeading: 'Quality gate',
    gateSub:
      'The gate fails a scan when any enabled condition below is breached. Every failing condition is listed, not just the first.',
    gateEnabled: 'Enabled',
    gateMinScore: 'Minimum score',
    gateMaxCritical: 'Maximum critical issues',
    gateMaxHigh: 'Maximum high-severity issues',
    gateMaxComplexity: 'Maximum cyclomatic complexity',
    gateMinCoverage: 'Minimum coverage (%)',
    gateFailOnWarnings: 'Fail on warnings',
    gateFailOnWarningsOff: 'Off',
    gateFailOnWarningsOn: 'On',
    gateHintMinScore: 'Fail the gate when the score is below this.',
    gateHintZeroDisables: 'Zero disables the check.',
    gateHintCoverage: 'Only applies when a coverage profile is available. Zero disables the check.',
    gateHintFailOnWarnings: 'Strict mode: any warning fails the gate. Useful for a mature codebase.',
    gateSave: 'Save gate',
    gateSaved: 'Quality gate saved.',
    scanQueued: 'Scan queued. Results appear here as soon as it finishes.',
    scanChangedQueued: 'Git changed-file scan queued (modified files only; full baseline stays untouched).',
    scanFullTitle: 'Full scan',
    scanDefaultTag: 'Default',
    scanFullDesc: 'Inspect whole project & update score',
    scanChangedTitle: 'Git changed only',
    scanChangedDesc: 'Modified files only, keeps full baseline',
    scopeChangedBadge: 'Changed',
    scopeChangedTooltip: 'Optional Git changed-file scan ({count} modified file(s)); does not overwrite the full-scan baseline. Run a full scan before merging.',
    preflightTitle: 'Before scanning',
    preflightLead:
      '{count} analyzer(s) cannot run. What they check will be skipped, so the score may read higher than it should.',
    preflightChannelsNote:
      'All external tools work without editing PATH: drop standalone binaries or unzipped release folders into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/`.',
    preflightChannelsLink: 'View full install channels',
    preflightScanAnyway: 'Scan anyway',
    preflightCancel: 'Cancel',
    notFound: 'Project not found.',
    triggerManual: 'manual',
    triggerCli: 'cli',
    triggerCi: 'ci',
    triggerSchedule: 'schedule',
  },

  rulesView: {
    intro:
      'Rules are Go regular expressions matched against source lines. Comments and string literals are never matched, so a rule cannot fire on its own definition.',
    counts: '{total} rules · {builtin} built-in · {custom} custom · {disabled} disabled',
    searchPlaceholder: 'Search by name, message or pattern…',
    severityPlaceholder: 'Severity',
    filterAll: 'All',
    filterBuiltin: 'Built-in',
    filterCustom: 'Custom',
    newRule: 'New rule',
    empty: 'No rules match the filter.',
    colOn: 'On',
    colRule: 'Rule',
    colSeverity: 'Severity',
    colPatterns: 'Patterns',
    colScope: 'Scope',
    tagBuiltin: 'built-in',
    tagLoopsOnly: 'loops only',
    morePatterns: '+{count} more',
    editRule: 'Edit rule',
    deleteRule: 'Delete rule',
    editTitle: 'Edit rule',
    newTitle: 'New rule',
    sectionBasic: 'Basics',
    sectionBasicNote: 'The name and severity this rule is listed under.',
    sectionMatch: 'Where it matches',
    sectionMatchNote: 'The patterns decide what is flagged; the two fields below decide which files.',
    sectionAdviceNote: 'Shown in the issue drawer and in reports.',
    formName: 'Name',
    formSeverity: 'Severity',
    formMessage: 'Message',
    formPatterns: 'Patterns',
    formAdvice: 'Remediation advice',
    formPaths: 'Applies to',
    formExclude: 'Exclude',
    formEnabled: 'Enabled',
    phName: 'no-unsafe-html',
    phMessage: 'Shown in the issue list.',
    phPatterns: '^\\s*fmt\\.Print(ln|f)\\s*\\(',
    phAdvice: 'Explain the fix. Shown in the issue drawer and in reports.',
    hintPatterns:
      'One regular expression per line. Comments and string literals are never matched, so you do not need to exclude rule definitions or documentation.',
    hintPaths: 'One glob per line. ** crosses directories.',
    hintExclude: 'Skip matching files, e.g. tests or generated code.',
    updated: 'Rule updated. The next scan will use it.',
    created: 'Rule created. The next scan will use it.',
    deleted: 'Rule deleted.',
    toggled: '{name} {state}.',
    enabled: 'enabled',
    disabled: 'disabled',
    deleteTitle: 'Delete rule',
    deleteWarning: 'The rule stops running in later analyses. Issues already recorded stay.',
    deleteBody: 'Delete "{name}"? This cannot be undone.',
    validateName: 'A rule name is required.',
    validateSeverity: 'Pick a severity.',
    validatePatterns: 'At least one pattern is required.',
    validatePatternInvalid: 'Invalid regular expression "{pattern}": {message}',
  },

  system: {
    server: 'Server',
    intro: 'Server status, analyzers and toolchain.',
    analyzersHeading: 'Analyzers',
    unlockMore: 'Unlock more checks',
    ciIntegration: 'CI integration',
    version: 'Version',
    mode: 'Mode',
    database: 'Database',
    workspace: 'Workspace',
    configFile: 'Config file',
    projects: 'Projects',
    rules: 'Rules',
    runningTasks: 'Running tasks',
    serverStatProjects: 'Registered projects',
    serverStatRules: 'Built-in & custom rules',
    serverStatAnalyzers: 'Ready analyzers',
    serverStatTasksIdle: 'Running tasks (idle)',
    serverStatTasksActive: 'Scan tasks running',
    serverScanConfig: 'Scan profile',
    serverScanConfigSummary: '{concurrency} workers ({cpu} threads) · gate ≥ {minScore}',
    serverScanConfigSummaryNoCpu: '{concurrency} workers · gate ≥ {minScore}',
    copyPath: 'Copy',
    copiedPath: 'Copied',
    networkHeading: 'Network',
    offlineLabel: 'Offline mode',
    offlineHint:
      'Stops analyzers from reaching the network. Enable it on a machine without outbound access: the vulnerability scanners fetch an advisory database, and on a blocked network that fetch hangs until the socket times out rather than failing quickly.',
    offlineShort: 'Blocks outbound network access for vulnerability scanners and remote AI; localhost models stay available.',
    offlineAffects: 'Affects: {analyzers}.',
    offlineAffectsLabel: 'Affects:',
    offlineSaved: 'Network setting saved.',

    cacheHeading: 'Scan caching',
    cacheShort: 'Native caching behavior per tool; compare findings first when two scores differ.',
    cacheHelp: 'Some analyzers reuse built-in caches; only ruff exposes a disable flag, so no misleading no-op toggle is shown.',
    cacheIntro:
      'Some analyzers cache their results and reuse them on the next run. A cache hit is faster, but it also means the same code and the same configuration can produce a slightly different result than last time — when two scores disagree, this is the first thing to rule out. The table below states what each tool actually supports.',
    cacheColTool: 'Tool',
    cacheColState: 'Cache',
    cacheColEffect: 'Effect on this scan',
    cacheDisabled: 'Disabled',
    cacheActive: 'Active',
    cacheBuildOnly: 'Build only',
    cacheRuff:
      'Fizzra passes --no-cache on every scan, so results are not affected by cache state.',
    cacheGolangci:
      'Uses a built-in result cache (in your user directory by default). golangci-lint v2 removed the per-run flag that skips it, so a scan cannot opt out; run golangci-lint cache clean by hand to force a full recompute.',
    cacheStaticcheck:
      'Reuses the Go build cache to speed up analysis. The tool exposes no cache flag, so it cannot be disabled from a scan.',
    cacheGovulncheck:
      'Reuses the Go build cache. -db can point at a different advisory database, but there is no option to skip the cache.',
    cacheGovet:
      'Caches no results of its own, though it relies on the Go build cache. That affects speed only, not the findings.',
    cacheFootnote:
      'Note: there are no switches here because no tool other than ruff offers a way to turn caching off — a switch that does nothing when flipped is more misleading about reliability than no switch at all. If two scans disagree, compare their findings rather than only the totals.',

    optionsHeading: 'Check groups',
    optionDefaultOn: 'on by default',
    optionSaved: 'Setting saved.',
    configure: 'Configure checks',
    optionCount: '{count} of {total} check groups enabled',
    optionsIntro:
      'These groups are off by default because whether their findings count as problems is a team decision, not a fact. Turning one on adds findings without changing the quality gate: they are reported at info level.',
    optionsFootnote:
      'Changes apply to the next scan.',
    concurrencyHeading: 'Scan concurrency & resource usage',
    concurrencyShort: 'Tune CPU and memory load during scans, or switch to Low-load mode for quiet background runs.',
    concurrencyHelp:
      'Low-load limits parallelism to keep fans quiet and memory low; Balanced adapts automatically to host threads (2–8 overall, 1–2 heavy group); Custom sets exact caps. Persisted in SQLite across restarts.',
    concurrencyCpuBadge: '{count} threads',
    concurrencyModeEco: 'Low-load',
    concurrencyModeBalanced: 'Balanced',
    concurrencyModeCustom: 'Custom',
    concurrencyCurrentLabel: 'Active limits:',
    concurrencyGlobalBadge: 'Up to {count} analyzers',
    concurrencyHeavyBadge: 'Heavy group cap {count}',
    concurrencyGlobalLabel: 'Max concurrent analyzers',
    concurrencyGlobalHelp: 'Total analyzers allowed to run in parallel per scan (1–16; auto default {def} on this machine).',
    concurrencyHeavyLabel: 'Heavy compiler group cap',
    concurrencyHeavyHelp:
      'Limits Go compile/SSA tools (golangci, govulncheck, staticcheck, deadcode, gosec, go-vet) and JVM/V8/whole-program compilers (pmd, spotbugs, tsc, knip, clippy, clang-tidy, roslynator) to prevent cache stampedes and OOM (1–4; default {def}).',
    concurrencyApply: 'Save limits',
    concurrencyReset: 'Reset to Balanced',
    concurrencySaved: 'Concurrency settings saved for future scans.',
    builtinDefaults: 'built-in defaults',
    readyOf: '{ready} of {total} ready',
    readyOfWithProjectLocal: '{ready} of {total} ready globally · {projectLocal} project-local',
    ready: 'ready',
    projectLocal: 'project-local',
    projectLocalHint:
      'Not installed globally; runs from the target project’s node_modules via npx during scans, or install globally for all projects.',
    unavailable: 'unavailable',
    needs: 'needs {tools}',
    notProbed: '(not probed)',
    missingToolsShort: 'Install or drop tools into tools/, then click Re-probe to unlock these analyzers.',
    missingToolsHelp:
      'Fizzra probes PATH, tools/, FIZZRA_TOOLS_DIR, and user package-manager bin folders. This list shows global discovery; project-local tools (in tools/, bin/, or node_modules/.bin/) are detected automatically when scanning that project.',
    detectsTools:
      'Fizzra discovers these tools across PATH, its own tools/ folder, FIZZRA_TOOLS_DIR, and user package-manager bin folders at startup — restart Fizzra after adding a tool.',
    globalOnlyNote:
      'This list reflects global discovery. Tools placed inside a specific project (`<project>/tools/`, `<project>/bin/`, `<project>/`, or `<project>/node_modules/.bin/`) are detected automatically when you open and scan that project.',
    channelsHeading: 'Tool discovery',
    channelsShort: 'External tools are auto-discovered in priority order; drop binaries into tools/ with zero PATH edits.',
    channelsHelp:
      'Drop downloaded executables or unzipped PMD/SpotBugs folders into tools/ (or _tools/) next to fizzra or your working dir, or add any folder under Custom tool directories below and click Re-probe.',
    channelsIntro:
      'All external analyzers share the same multi-channel discovery order. You can install via package managers, or download standalone binaries / archives from GitHub Releases and drop them into a tools/ folder — no system PATH edits required.',
    channelsColChannel: 'Channel (priority)',
    channelsColScope: 'Scope',
    channelsColLocations: 'Supported locations',
    channelScopeGlobal: 'Global',
    channelScopeProject: 'Per-project',
    channelPathTitle: '1. System PATH & user bin',
    channelPathLocations:
      'System `PATH`, plus automatic fallback to `GOBIN` / `GOPATH/bin` / `~/go/bin`, `~/.cargo/bin`, `~/.dotnet/tools`, `%APPDATA%\\npm`, Windows Python `Scripts/`, and `~/.local/bin`.',
    channelToolsDirTitle: '2. Custom & Fizzra tool dirs',
    channelToolsDirLocations:
      'Custom tool directories below / `scan.toolDirs` in `fizzra.yaml`, `FIZZRA_TOOLS_DIR`, and `tools/`, `_tools/`, `.tools/` folders (up to 2 levels under the `fizzra` binary dir or working dir, e.g. `demo/_tools/`) plus `bin/`. Supports standalone executables (`gitleaks.exe`, `osv-scanner.exe`, `phpstan.phar`) and up to 3 levels of unzipped release subfolders (`pmd-bin-*/bin/`, `spotbugs-*/bin/`).',
    channelEnvHomeTitle: '3. Per-tool env var',
    channelEnvHomeLocations:
      'Uniform `FIZZRA_<TOOL>_HOME` for any tool (e.g. `FIZZRA_PMD_HOME`, `FIZZRA_SPOTBUGS_HOME`, `FIZZRA_OSV_SCANNER_HOME`, `FIZZRA_GITLEAKS_HOME`, `FIZZRA_CPPCHECK_HOME`, `FIZZRA_PHPSTAN_HOME`).',
    channelProjectTitle: '4. Project-local folder',
    channelProjectLocations:
      'Named `tools/`, `_tools/`, or `.tools/` folders up to 2 levels inside the scanned repo (e.g. `<project>/tools/`, `<project>/demo/_tools/`, with up to 3 levels of unzipped subfolders), `<project>/bin/`, `<project>/` root, and `<project>/node_modules/.bin/` for npm devDependencies.',
    channelsFootnote:
      'Zero-PATH recommendation: drop downloaded executables or unzipped PMD/SpotBugs folders into `tools/` (or `_tools/`) next to `fizzra` / your working dir, or add any folder under Custom tool directories below and click Re-probe.',
    toolDirsHeading: 'Custom tool directories',
    toolDirsHelp:
      'Accepts absolute paths (D:\\tools), relative paths (./demo/_tools), or ~/tools (quoted paths or single .exe paths auto-normalize to their folder). Persisted in SQLite and re-probed immediately.',
    toolDirsIntro:
      'Add local directories containing external tools (absolute, relative, or `~`). Changes are persisted in SQLite and re-probed immediately without restarting Fizzra.',
    toolDirsPlaceholder: 'Enter or paste a folder path (e.g. D:\\tools, ./demo/_tools), or click Browse',
    toolDirsAdd: 'Add directory',
    toolDirsBrowse: 'Browse…',
    toolDirsReprobe: 'Re-probe',
    toolDirsWorkDir: 'Working directory (base for relative paths):',
    toolDirsExamples:
      'Accepted formats: absolute path `D:\\tools` · relative `./demo/_tools` · home `~/tools` (quoted paths from Explorer "Copy as path" or a file path like `gitleaks.exe` are auto-normalized to its folder).',
    toolDirsErrNotFound: 'Directory not found: "{path}" — check the path or click Browse to pick an existing folder.',
    toolDirsErrFallback: 'Could not add directory: {reason}',
    toolDirsEmpty: 'No custom directories configured yet (PATH, tools/, _tools/, and other default channels are still probed automatically).',
    toolDirsSaved: 'Custom tool directories updated and re-probed.',
    toolDirsReprobed: 'External tools re-probed.',
    toolDirsRemove: 'Remove',
    dirBrowserTitle: 'Select tool directory',
    dirBrowserCurrent: 'Current folder',
    dirBrowserUp: 'Up',
    dirBrowserEmpty: 'No subfolders here — click "Use current folder" below to select it.',
    dirBrowserSelect: 'Use current folder',
    dirBrowserCancel: 'Cancel',
    dirBrowserToolTag: 'tool dir',
    usedBy: 'used by {analyzers}',
    installPickOne: 'Pick 1 of {count}',
    installOr: 'OR',
    installAdditive: 'Core + optional',
    installOptionalAddOn: 'Optional add-on',
    toolHints: {
      actionlint: {
        release:
          'Download the standalone `actionlint.exe` (< 10 MB) into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or a custom tool directory — no PATH edit needed; click Re-probe above.',
        goInstall: 'Install with Go (`~/go/bin` is auto-detected even if not on PATH).',
        note: 'Automatically skipped on repositories without `.github/workflows/*.yml` files.',
      },
      bandit: {
        pip: 'Install via pip (`~/.local/bin` and Windows Python `Scripts/` are auto-detected without PATH edits).',
        uv: 'Install as an isolated global tool with `uv` (`~/.local/bin` is auto-detected).',
        note: 'Overlapping Python security rules with `ruff` are automatically deduplicated by file and line.',
      },
      biome: {
        npmGlobal:
          "Install globally (`PATH` and Windows `%APPDATA%\\npm` are auto-detected); note the scoped name `{'@'}biomejs/biome` (unscoped `biome` on npm is an abandoned 0.3.x package).",
        npmLocal: 'Install per-project; automatically invoked from `node_modules/.bin` on scan.',
        release:
          'Download the standalone `biome` binary into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` with zero PATH setup.',
      },
      cargo: {
        rustup:
          'If Rust is not installed yet, install `cargo` and `rustc` via rustup (which ships with `clippy` and `rustfmt` by default).',
        components:
          'If Rust is already installed without these components, add both `clippy` and `rustfmt` in one command, then click Re-probe or restart Fizzra.',
      },
      'cargo-audit': {
        cargoInstall: 'Install via Cargo (`~/.cargo/bin` is auto-detected even if not on PATH).',
        release:
          'Download a prebuilt `cargo-audit` binary into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` with no PATH setup.',
      },
      'clang-tidy': {
        pip: 'Quickly install a standalone `clang-tidy` via pip (`~/.local/bin` and Windows Python `Scripts/` are auto-detected).',
        release:
          'Install from the official LLVM release, or drop the `clang-tidy` binary into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/`.',
        note: 'Analysing C++ also requires a C/C++ standard library on the machine (Visual Studio or MinGW provides one); plain C does not.',
      },
      cppcheck: {
        release:
          'Install via the `.msi` installer (adds `PATH`), or place a portable `cppcheck` folder/binary in `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, `FIZZRA_CPPCHECK_HOME`, or `<project>/tools/`.',
        note: 'Needs no `compile_commands.json` compilation database and no prior build step.',
      },
      deadcode: {
        goInstall:
          'Install via the official Go toolchain (`~/go/bin` is auto-detected even if not on PATH), or drop `deadcode.exe` into `<fizzra>/tools/` or `FIZZRA_TOOLS_DIR`.',
      },
      depcruise: {
        npmGlobal: 'Install globally (`PATH` and `%APPDATA%\\npm` are auto-detected; click Re-probe or restart afterwards).',
        npmLocal: 'Install per-project; automatically invoked from `node_modules/.bin` on scan.',
        note: 'Fizzra runs it with `--no-config` so circular imports are detected even without a `.dependency-cruiser.js`.',
      },
      gitleaks: {
        release:
          'Download the release archive and drop `gitleaks.exe` (or the unzipped folder) into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` — no Go toolchain or PATH edit needed.',
        goInstall: 'Install via Go (`~/go/bin` is auto-detected; macOS also supports `brew install gitleaks`).',
        note: 'Scans working tree files with `--redact` enabled by default so raw secrets are never persisted.',
      },
      go: {
        download:
          '`go vet` ships with the official Go toolchain. Install Go and ensure `go` is on `PATH`, then click Re-probe or restart Fizzra.',
      },
      gofmt: {
        download:
          '`gofmt` ships with the official Go toolchain — no separate install needed. Installing Go on `PATH` unlocks both `gofmt` and `go-vet`.',
      },
      'golangci-lint': {
        goInstall: 'Install v2 via Go (`~/go/bin` is auto-detected even if not on PATH).',
        release:
          'Download a prebuilt binary into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` with no PATH edit.',
      },
      gosec: {
        goInstall: 'Install via Go (`GOPATH/bin` and `~/go/bin` are auto-detected).',
        release:
          'Download a prebuilt `gosec` binary into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` with no PATH edit.',
      },
      govulncheck: {
        goInstall:
          'Install via Go (`GOPATH/bin` and `~/go/bin` are auto-detected), or place the binary in `<fizzra>/tools/` or `FIZZRA_TOOLS_DIR`.',
      },
      hadolint: {
        release:
          'Download `hadolint-windows-x86_64.exe` directly into `<fizzra>/tools/` (no rename required, or rename to `hadolint.exe`) and click Re-probe above.',
        winget: 'Install on Windows via winget (`scoop install hadolint` and macOS `brew install hadolint` also work).',
        note: 'Automatically skipped on repositories without a Dockerfile.',
      },
      jscpd: {
        npmGlobal: 'Install globally (`PATH` and `%APPDATA%\\npm` are auto-detected; click Re-probe or restart afterwards).',
        npmLocal: 'Install per-project; automatically invoked from `node_modules/.bin` on scan.',
        note: 'JSON reports are written to an isolated temporary directory and cleaned up automatically.',
      },
      knip: {
        npmGlobal: 'Install globally (`PATH` and `%APPDATA%\\npm` are auto-detected; click Re-probe or restart afterwards).',
        npmLocal: 'Install per-project; automatically invoked from `node_modules/.bin` on scan.',
        note: 'Works out of the box on standard JS/TS/Vite/Vue/React repositories without a `knip.json`.',
      },
      'osv-scanner': {
        release:
          'Download the standalone binary (rename to `osv-scanner.exe` or keep the release filename) into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` — no Go toolchain or PATH edit needed.',
        goInstall: 'Install via Go (`~/go/bin` is auto-detected; macOS also supports `brew install osv-scanner`).',
        note: 'Covers JS/TS, Python, Java, PHP, and C# lockfiles in one pass; Go and Rust are skipped to avoid duplicating `govulncheck` and `cargo-audit`.',
      },
      oxlint: {
        npmGlobal: 'Install globally (`PATH` and `%APPDATA%\\npm` are auto-detected; click Re-probe or restart afterwards).',
        npmLocal: 'Install per-project; automatically invoked from `node_modules/.bin` on scan.',
        release:
          'Download a standalone `oxlint` binary into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` with no PATH edit.',
        note: 'Checks out of the box with zero project config.',
      },
      phpstan: {
        release:
          'Download `phpstan.phar` directly into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, `FIZZRA_PHPSTAN_HOME`, or `<project>/tools/` with no PATH edit.',
        composer: 'Install globally via Composer (make sure Composer global `bin` is on `PATH`).',
        note: 'Requires PHP 7.4 or newer on `PATH` (check with `php -v`).',
      },
      pmd: {
        release:
          'Download `pmd-dist-*.zip` and unzip the `pmd-bin-*` folder into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` (or set `FIZZRA_PMD_HOME` / add to `PATH`).',
        note: 'Requires a JDK 17 or newer on `PATH`.',
      },
      roslynator: {
        dotnetTool:
          'Install as a .NET global tool (`~/.dotnet/tools` is auto-detected even if not on PATH; or drop the binary into `<fizzra>/tools/`).',
        note: 'Needs .NET SDK 8 or newer; adds no NuGet package to the project and does not modify `.csproj`.',
      },
      ruff: {
        pip: 'Install via pip (Windows `Scripts/` and `~/.local/bin` are auto-detected, and `python -m ruff` works as fallback).',
        release:
          'Download the standalone `ruff` binary into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` — no Python required.',
      },
      shellcheck: {
        release:
          'Download `shellcheck.exe` (or unzip the release archive) into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` — no PATH edit needed; click Re-probe above.',
        winget: 'Install on Windows via winget (`scoop install shellcheck` and macOS `brew install shellcheck` also work).',
        note: 'Automatically skipped on repositories without `.sh`, `.bash`, or `.ksh` files.',
      },
      spotbugs: {
        release:
          'Download `spotbugs-*.zip` and unzip the `spotbugs-*` folder into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` (or set `FIZZRA_SPOTBUGS_HOME` / add to `PATH`).',
        note: 'Requires JDK 17 or newer on `PATH`. SpotBugs analyses compiled bytecode, so build the project before scanning.',
      },
      staticcheck: {
        goInstall: 'Install via Go (`GOPATH/bin` and `~/go/bin` are auto-detected).',
        release:
          'Download a prebuilt `staticcheck` binary into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` with no PATH edit.',
      },
      trivy: {
        release:
          'Download `trivy.exe` into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` — no PATH edit needed; click Re-probe above.',
        winget: 'Install on Windows via winget (`scoop install trivy` and macOS `brew install trivy` also work).',
        note: 'IaC config mode runs 100% offline with embedded Rego checks (no DB download), covering Dockerfile, Docker Compose, Kubernetes YAML, Helm Chart, and Terraform; skips automatically when no IaC manifests exist.',
      },
      tsc: {
        typescript:
          'Install TypeScript inside the scanned project (this analyzer deliberately runs the project’s own compiler so results match its build).',
        vueTsc: 'If the scanned project contains `.vue` files, also install `vue-tsc` for template and component type checks.',
        note: 'Requires a `tsconfig.json` (or `jsconfig.json`) in the project; type checking follows its strictness settings.',
      },
      ty: {
        pip: 'Install via pip (`~/.local/bin` and Windows Python `Scripts/` are auto-detected; `uv tool install ty` also works).',
        release:
          'Standalone Rust binary by Astral — download `ty.exe` directly into `<fizzra>/tools/`, `FIZZRA_TOOLS_DIR`, or `<project>/tools/` with no PATH edit.',
      },
    },
    allAvailable: 'Global external tools are ready',
    allAvailableSub:
      'That does not mean every project can run every check: tools installed per project are supplied by the project.',
    ciBody: 'Runs the same analyzers and quality gate as local scans so green locally means green in CI.',
    ciHelp:
      'Pick a language and copy: save to .github/workflows/fizzra.yml on GitHub or merge into .gitlab-ci.yml on GitLab. Missing tools skip cleanly; a failed gate fails the build while keeping reports as artifacts. Tune strictness with fail-on or min-score.',
    ciLang_go: 'Go',
    ciLang_rust: 'Rust',
    ciLang_python: 'Python',
    ciLang_javascript: 'JS / TS',
    ciLang_java: 'Java',
    ciLang_csharp: 'C#',
    ciLang_cpp: 'C / C++',
    ciLang_php: 'PHP',
    ciStep1: 'Pick a language and copy the file below.',
    ciStep2: 'On GitHub save it as .github/workflows/fizzra.yml; on GitLab merge it into .gitlab-ci.yml.',
    ciStep3: 'Push a commit and the pipeline runs. A missing tool skips that analyzer instead of failing the build.',
    ciNote:
      'A failed gate turns the build red; the reports are kept as artifacts either way. Loosen or tighten it with fail-on, or gate on the score with min-score.',
  },

  issueDetail: {
    backToProject: 'Back to project',
    projectNav: 'Project',
    whyThisMatters: 'Why this matters',
    location: 'Location',
    source: 'Source',
    details: 'Details',
    toolOutput: 'Analyzer output',
    detected: 'Detected',
    firstSeen: 'First seen',
    analyzer: 'Analyzer',
    rule: 'Rule',
    fingerprint: 'Fingerprint',
    newInScan: 'new in this scan',
    knownFromBefore: 'present in the previous scan too',
    fingerprintNote:
      'The fingerprint is stable across scans, so an unchanged finding is recognised even when its line number moves.',
    ruleDocs: 'Rule documentation ↗',
    ignore: 'Ignore',
    falsePositive: 'False positive',
    reopen: 'Reopen',
    notFound: 'Issue not found.',
    copyLocation: 'location',
    copyFingerprint: 'fingerprint',
    copyFixPrompt: 'Copy Fix Prompt',
    copiedFixPrompt: 'Fix prompt copied — paste it into your IDE or AI coding agent.',
    drawerWiden: 'Widen',
    drawerNarrow: 'Standard',
    copiedLabel: 'Copied {label}',
    markedAs: 'Marked as {status}.',
    reopened: 'Issue reopened.',
  },

  fix: {
    heading: 'Suggested change',
    exampleHeading: 'Example fix',
    genericTag: 'Rule example',
    before: 'Before',
    after: 'After',
  },

  diff: {
    title: 'Scan comparison',
    selectHint: 'Select any 2 completed scans to compare, or click "vs prev" on a row.',
    selectedCount: '{count} of 2 scans selected',
    selectRow: 'Select scan for comparison',
    clearSelection: 'Clear',
    compareSelected: 'Compare selected',
    comparePrev: 'vs prev',
    baselineLabel: 'Baseline',
    targetLabel: 'Target',
    warningTitle: 'Comparability notice',
    warningAnalyzers: 'Baseline and target scans ran different analyzer sets; added/resolved counts are informational only:',
    warningScope: 'Scan scopes differ (full vs Git changed-file); changed-file scans only cover modified files.',
    warningIncomplete: 'One or both scans were incomplete (failed analyzers), so findings may be missing.',
    activeIssues: 'Active issues',
    shortAdded: 'added',
    shortResolved: 'resolved',
    suppressedDelta: 'ignored/FP {delta}',
    metricsLabel: 'Key metric deltas',
    tabAdded: 'Added ({count})',
    tabResolved: 'Resolved ({count})',
    tabPersisted: 'Persisted ({count})',
    truncatedNote: 'Showing first {shown} of {total}',
    emptyAdded: 'No new issues were introduced in this scan.',
    emptyResolved: 'No baseline issues were resolved.',
    emptyPersisted: 'No issues persisted unchanged between these two scans.',
    openDetail: 'Details',
    noData: 'No comparison data available.',
  },

  ai: {
    providersHeading: 'AI models',
    providersSub:
      'Optional OpenAI-compatible or Anthropic model presets for scan summaries and single-issue explanations. Never edits source code or changes deterministic quality gates.',
    providersSubShort:
      'Optional OpenAI-compatible or Anthropic presets for read-only insights; never edits code or alters gates.',
    addProvider: 'Add model',
    addProviderTitle: 'Add AI model preset',
    editProviderTitle: 'Edit AI model preset',
    providersEmpty:
      'No model configured yet. Zero-config "Copy Fix Prompt" and `fizzra mcp` work without any API key.',
    offlineNoteActive:
      'Offline mode is ON: public model domains are blocked; localhost endpoints (e.g. Ollama / LM Studio) remain allowed.',
    offlineNoteIdle: `API keys are never sent back to the browser in plain text. You can also reference an environment variable such as {'\${OPENAI_API_KEY}'}.`,
    colName: 'Name',
    colProtocol: 'Protocol',
    colModel: 'Model',
    colEndpoint: 'Endpoint',
    colKey: 'API Key',
    colActions: 'Actions',
    defaultTag: 'default',
    localTag: 'local',
    cloudTag: 'remote',
    noKey: '(none)',
    testBtn: 'Test',
    testSuccess: 'Connection succeeded for {name}.',
    testFailed: 'Model connection test failed.',
    formName: 'Preset name',
    phName: 'e.g. DeepSeek, Local Ollama',
    sectionConnection: 'Connection & auth',
    sectionModelParams: 'Model & parameters',
    sectionPrefsNote: 'Context & preferences',
    sectionPrefsGuide: 'Repository guide',
    prefsGuideFoundBadge: 'Found {file}',
    prefsGuideNoneBadge: 'Not found',
    formProtocol: 'Protocol',
    protoOpenAI: 'OpenAI-compatible (/chat/completions)',
    protoAnthropic: 'Anthropic native (/v1/messages)',
    protoOpenAIShort: 'OpenAI-compatible',
    protoAnthropicShort: 'Anthropic native',
    fetchModels: 'Fetch models',
    fetchModelsSuccess: 'Loaded {count} model(s) from endpoint.',
    fetchModelsEmpty: 'Endpoint returned no models; enter a model ID manually.',
    fetchModelsError: 'Could not fetch model list from endpoint.',
    needBaseUrlForModels: 'Enter Base URL first before fetching models.',
    formBaseUrl: 'Base URL',
    phBaseUrl: 'https://api.openai.com/v1 or http://127.0.0.1:11434/v1',
    hintBaseUrl: 'Works with OpenAI, DeepSeek, Gemini/Qwen relays, OpenRouter, Ollama, and LM Studio.',
    formModel: 'Model ID',
    phModel: 'e.g. deepseek-chat, gpt-4.1-mini, qwen2.5-coder:14b',
    formApiKey: 'API Key',
    phApiKey: `sk-... or {'\${OPENAI_API_KEY}'}`,
    phApiKeyEdit: 'Leave blank to keep the existing saved key',
    hintApiKey: `Stored locally in SQLite or expanded from {'\${ENV_VAR}'} at request time; never returned in plain text.`,
    formTimeout: 'Timeout (sec)',
    formDefault: 'Default preset',
    validateRequired: 'Name, Base URL, and Model ID are required.',
    providerCreated: 'AI model preset added.',
    providerUpdated: 'AI model preset updated.',
    providerDeleted: 'AI model preset deleted.',
    deleteConfirmTitle: 'Delete AI model preset?',
    deleteConfirmBody: 'Remove "{name}" from Fizzra?',
    loadProvidersError: 'Could not load AI model presets.',
    saveProviderError: 'Could not save AI model preset.',
    deleteProviderError: 'Could not delete AI model preset.',

    promptPackHeading: 'Project fix prompt',
    promptPackSub:
      'Works 100% offline with no API key: packs failing gate gaps and deduplicated high-priority findings grouped by file with mandatory fizzra_verify steps, ready to paste into any coding AI.',
    promptPackStats: '{included} issues · {files} files · ~{tokens} tokens',
    promptPackStatsTruncated: '{included}/{total} issues · {files} files · ~{tokens} tokens',
    promptPackStatsZero: '0 issues to fix · ~{tokens} tokens',
    promptPackCopy: 'Copy Fix Prompt',
    promptPackCopied: 'Project fix prompt copied — paste it into your IDE or AI coding agent.',
    promptPackSelectSeverity: 'Select at least one severity level to build a fix prompt.',
    filterNewOnly: 'New only',
    filterIncludeTransitive: 'Include transitive',

    refineHeading: 'AI refinement',
    modeFixPrompt: 'Fix instructions',
    modeScanSummary: 'Diagnostic report',
    modeLocalPack: 'Local prompt',
    focusRead: 'Focus view',
    runningBadge: 'Running',
    generateFixPrompt: 'Refine fix instructions',
    fixPromptHint:
      'Use your configured model to cluster findings by root cause and distill an executable, file-grouped fix prompt for coding agents.',
    copiedFixPrompt: 'Refined AI fix instructions copied.',

    summaryHeading: 'AI diagnostic report',
    summaryHint:
      'Generate a concise health verdict, top root-cause clusters, and fix priority order strictly from this scan’s deterministic findings.',
    generateSummary: 'Generate report',
    regenerateSummary: 'Regenerate',
    copiedSummary: 'AI diagnostic report copied.',
    prefsBtn: 'Context',
    prefsTitle: 'Project AI context',
    prefsNoteLabel: 'Project note & review preferences',
    prefsNotePlaceholder: 'e.g. Internal Go + Wails desktop tool; keep error handling minimal and avoid new dependencies.',
    prefsGuideLabel: 'Attach repository guide (AGENTS.md / CLAUDE.md, read-only excerpt)',
    prefsGuideFound: 'Detected in project root: {file} (read-only, redacted, max 8 KiB).',
    prefsGuideNotFound: 'No AGENTS.md or CLAUDE.md found in project root.',
    prefsSaved: 'Project AI context saved.',
    loadPrefsError: 'Could not load project AI preferences.',
    savePrefsError: 'Could not save project AI preferences.',

    explainHeading: 'AI explanation',
    explainBtn: 'Explain with AI',
    regenerateExplain: 'Re-explain',
    explainHint:
      'Explain root cause, real risk, and read-only fix guidance using the redacted local source context.',
    explainNoProviderHint:
      'Configure an optional model in System settings to enable in-drawer explanations, or use "Copy Fix Prompt" below without any API key.',
    explainCollapsedHint: 'AI explanation ready',
    explainClickExpand: 'Click to expand',
    copiedExplain: 'AI explanation copied.',
    configureInSystem: 'Configure model',
    stopBtn: 'Stop',
    expand: 'Expand',
    collapse: 'Collapse',
    noProviderWarn: 'No AI model configured yet. Add one in System settings first.',
    offlineBlockedWarn: 'Offline mode blocks remote AI endpoints. Switch to a localhost model or turn off offline mode.',
    confirmSendTitle: 'Confirm sending to remote model',
    confirmLeadSummary: 'Send this scan to a remote model to generate a diagnostic report:',
    confirmLeadFixPrompt: 'Send this scan to a remote model to distill fix instructions:',
    confirmLeadExplain: 'Send this issue and redacted context to a remote model:',
    confirmFactHost: 'Endpoint',
    confirmFactModel: 'Model',
    confirmFactScope: 'Payload',
    confirmFactScopeSummary: 'Scan metrics + up to {count} redacted issues',
    confirmFactScopeExplain: 'Redacted snippet from {file}',
    confirmPrivacyNote: 'Detected secrets, private keys, and .env files are automatically excluded or redacted. Source files are never modified.',
    confirmSummaryBody:
      'Send scan metrics and up to {count} redacted issue summaries to {host} (model: {model}) to generate a diagnostic report? Detected secrets and .env files are automatically excluded/redacted.',
    confirmFixPromptBody:
      'Send scan metrics and up to {count} redacted issue summaries to {host} (model: {model}) to distill step-by-step fix instructions for coding agents? Detected secrets and .env files are automatically excluded/redacted.',
    confirmExplainBody:
      'Send this issue and a redacted source snippet from {file} to {host} (model: {model})? Secrets and .env files are automatically excluded/redacted.',
    confirmProceed: 'Send & generate',
    streamFailed: 'AI stream interrupted.',
  },

  chart: {
    scoreHistory: 'Score history',
    completedAnalyses: '{count} completed analysis, oldest to newest. | {count} completed analyses, oldest to newest.',
    issueMix: 'Issue mix over time',
    issueMixSub: 'Stacked counts per analysis.',
    noAnalyses: 'No completed analyses yet. Run a scan to see the trend.',
    seriesScore: 'Score',
    tooltipScore: 'Score: <strong>{score}</strong> / 100',
    tooltipIssues: 'Issues: {total} ({critical} critical, {errors} high)',
    tooltipGate: 'Gate: {status}',
    gateMarkLine: 'gate {score}',
    severityByIssues: 'Issues by severity',
    noIssues: 'No issues',
    countBySeverity: '{count} {severity}',
  },

  // 内置规则文案按 model.Rule.Name 索引，不能放 Go 侧：Message 参与指纹计算，改语言会破坏新旧问题对比
  // 未收录的规则回退服务端英文。fix 代码示例保持英文
  rule: {
    'no-panic': {
      message: 'panic() called outside initialisation',
      advice: 'Return an error instead of panicking; a library has no right to take the process down.',
      fixNote: 'The caller decides how to handle the failure; panicking removes that choice.',
    },
    'defer-in-loop': {
      message: 'defer inside a loop body',
      advice: 'The deferred call runs when the enclosing function returns, not each iteration. Extract the body into a function, or close explicitly.',
      fixNote: 'Moving the body into its own function makes the defer run once per call.',
    },
    'context-background-in-request-path': {
      message: 'context.Background() used on a request path',
      advice: 'Derive the context from the incoming request so cancellation and deadlines propagate.',
      fixNote: 'The request context carries the client deadline and cancels with the connection.',
    },
    'goroutine-captures-loopvar': {
      message: 'goroutine closes over a loop variable',
      advice: 'Pass the value as an argument or shadow it inside the loop; otherwise every goroutine may read the final value.',
      fixNote: 'The parameter is evaluated per iteration, so each goroutine sees its own value.',
    },
    'mutex-by-value': {
      message: 'sync.Mutex copied by value',
      advice: 'Pass a pointer. Copying a mutex silently duplicates its state and the lock stops protecting anything.',
      fixNote: 'Taking a pointer keeps one mutex; the copied version locks an independent lock.',
    },
    'sleep-in-loop': {
      message: 'time.Sleep inside a loop',
      advice: 'Use a ticker or back off with a context-aware timer so the loop can be cancelled.',
      fixNote: 'A ticker with a context select remains interruptible; Sleep does not.',
    },
    'discarded-error': {
      message: 'error return value discarded',
      advice: 'Handle the error, return it, or log it with context. Silent failure is the hardest kind to debug.',
      fixNote: 'Wrapping the error preserves the chain while making the failure visible.',
    },
    'error-shadowed-by-nil': {
      message: 'error variable shadowed by nil',
      advice: 'Declare the error in the outer scope and assign with =, not :=, or the outer error stays unset.',
      fixNote: 'The outer `err` is assigned rather than shadowed, so the check sees the real error.',
    },
    'command-injection': {
      message: 'user input passed into a shell command',
      advice: 'Pass discrete arguments and never route input through sh -c.',
      fixNote: 'Arguments are passed as a list; no shell is involved, so metacharacters are inert.',
    },
    'weak-random': {
      message: 'math/rand used for a security-sensitive value',
      advice: 'Use crypto/rand. math/rand is seeded predictably and is unsuitable for tokens, keys or nonces.',
      fixNote: 'crypto/rand reads from the OS entropy source.',
    },
    'broken-hash': {
      message: 'cryptographically broken hash function',
      advice: 'Use SHA-256 or stronger for integrity, and bcrypt/argon2 for passwords.',
      fixNote: 'SHA-256 is collision-resistant; MD5 and SHA-1 are not.',
    },
    'insecure-tls': {
      message: 'TLS verification disabled',
      advice: 'Remove InsecureSkipVerify. If a self-signed certificate is the reason, pin the CA instead.',
      fixNote: 'Verifying against a pinned CA pool keeps the check without trusting everything.',
    },
    'hardcoded-credential': {
      message: 'credential or secret hard-coded in source',
      advice: 'Read secrets from the environment or a secret manager; a committed secret must be rotated.',
      fixNote: 'The value comes from the environment, so the repository holds no secret.',
    },
    'sql-injection': {
      message: 'SQL built by string concatenation',
      advice: 'Use a parameterised query; never interpolate values into SQL text.',
      fixNote: 'The placeholder keeps the value out of the SQL grammar entirely.',
    },
    'unsafe-file-permissions': {
      message: 'file written with overly permissive mode',
      advice: 'Use 0600 for files that may hold sensitive data, and 0750 or tighter for directories.',
      fixNote: '0600 is readable only by the owner.',
    },
    'unsafe-pointer': {
      message: 'use of unsafe.Pointer',
      advice: 'Avoid unsafe unless there is no alternative; document the invariant that makes the conversion sound.',
      fixNote: 'A typed conversion avoids bypassing the type system.',
    },
    'wails-events-emit-in-loop': {
      message: 'EventsEmit called inside a loop',
      advice: 'Batch the payloads and emit once; per-iteration emits flood the JS bridge and stall the UI.',
      fixNote: 'One emit with the whole slice keeps the bridge traffic constant.',
    },
    'wails-dialog-unchecked': {
      message: 'dialog result discarded',
      advice: 'dialog returns (result, error). Treating a cancelled dialog as confirmation deletes data the user meant to keep.',
      fixNote: 'The result is checked, so a cancelled dialog does nothing.',
    },
    'wails-browser-open-url': {
      message: 'BrowserOpenURL called with an unvalidated URL',
      advice: 'Validate the scheme against an allow-list. file:// and custom schemes reach local handlers, so an attacker-controlled link is local code execution.',
      fixNote: 'Rejecting anything that is not http(s) keeps the URL out of local handlers.',
    },
    'wails-frontend-hardcoded-path': {
      message: 'frontend path hard-coded in Go source',
      advice: 'Resolve the path relative to the executable or the embedded assets so it survives packaging.',
      fixNote: 'The asset is embedded, so the path is valid in the packaged binary too.',
    },
    'wails-wailsjson-legacy-fields': {
      message: 'wails.json contains fields from an older format',
      advice: 'Remove the deprecated keys and use the v2 schema; stale fields are ignored silently at build time.',
      fixNote: 'The v2 schema is the one the toolchain actually reads.',
    },
    'unresolved-marker': {
      message: 'unresolved marker left in source',
      advice: 'Resolve the marker or turn it into a tracked issue; unowned markers accumulate indefinitely.',
      fixNote: 'A reference to a real issue keeps the follow-up visible.',
    },
    'commented-out-code': {
      message: 'commented-out code',
      advice: 'Delete it. Version control remembers the old version, and commented code drifts out of date silently.',
      fixNote: 'The history is in the repository; the file stays readable.',
    },
    'debug-output-left': {
      message: 'debug output left in library code',
      advice: 'Use the project logger so output can be filtered by level, or remove the call.',
      fixNote: 'A leveled logger keeps diagnostics available without writing to stdout.',
    },
  },
} as const

export default en
