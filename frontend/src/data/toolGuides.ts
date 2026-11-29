// 外部工具的安装指引清单：每个工具拆成若干条「可直接复制的命令/链接 + 对应分步说明」
//
// 命令/链接与语言无关，集中维护在此处，避免在 zh.ts / en.ts 中重复抄写或遗漏同步；
// 每条命令对应的说明文字与工具级备注保存在 locales 的 system.toolHints.<tool> 下。

export interface ToolMethodSpec {
  /** 对应 system.toolHints.<tool>.<key> 的方法说明键 */
  key: string
  /** 单行可直接复制的命令或下载地址 */
  command: string
}

/** 多条安装命令之间的关系：any = 任选其一（默认），additive = 核心命令 + 可选补充 */
export type ToolInstallMode = 'any' | 'additive'

export interface ToolGuideSpec {
  methods: ToolMethodSpec[]
  /** 存在多条命令时的关系，默认 'any'（任选其一） */
  mode?: ToolInstallMode
  /** 存在时读取 system.toolHints.<tool>.note 作为跨渠道公共备注 */
  hasNote?: boolean
}

export interface ResolvedToolMethod {
  command: string
  hint: string
}

export interface ResolvedToolGuide {
  methods: ResolvedToolMethod[]
  mode: ToolInstallMode
  note: string
}

export const TOOL_GUIDE_SPECS: Record<string, ToolGuideSpec> = {
  actionlint: {
    methods: [
      { key: 'release', command: 'https://github.com/rhysd/actionlint/releases' },
      { key: 'goInstall', command: 'go install github.com/rhysd/actionlint/cmd/actionlint@latest' },
    ],
    hasNote: true,
  },
  bandit: {
    methods: [
      { key: 'pip', command: 'pip install bandit' },
      { key: 'uv', command: 'uv tool install bandit' },
    ],
    hasNote: true,
  },
  biome: {
    methods: [
      { key: 'npmGlobal', command: 'npm install -g @biomejs/biome' },
      { key: 'npmLocal', command: 'npm install --save-dev @biomejs/biome' },
      { key: 'release', command: 'https://github.com/biomejs/biome/releases' },
    ],
  },
  cargo: {
    methods: [
      { key: 'rustup', command: 'https://rustup.rs/' },
      { key: 'components', command: 'rustup component add clippy rustfmt' },
    ],
  },
  'cargo-audit': {
    methods: [
      { key: 'cargoInstall', command: 'cargo install cargo-audit --locked' },
      { key: 'release', command: 'https://github.com/rustsec/rustsec/releases' },
    ],
  },
  'clang-tidy': {
    methods: [
      { key: 'pip', command: 'pip install clang-tidy' },
      { key: 'release', command: 'https://github.com/llvm/llvm-project/releases' },
    ],
    hasNote: true,
  },
  cppcheck: {
    methods: [{ key: 'release', command: 'https://github.com/cppcheck-opensource/cppcheck/releases' }],
    hasNote: true,
  },
  deadcode: {
    methods: [{ key: 'goInstall', command: 'go install golang.org/x/tools/cmd/deadcode@latest' }],
  },
  depcruise: {
    methods: [
      { key: 'npmGlobal', command: 'npm install -g dependency-cruiser' },
      { key: 'npmLocal', command: 'npm install --save-dev dependency-cruiser' },
    ],
    hasNote: true,
  },
  gitleaks: {
    methods: [
      { key: 'release', command: 'https://github.com/gitleaks/gitleaks/releases' },
      { key: 'goInstall', command: 'go install github.com/zricethezav/gitleaks/v8@latest' },
    ],
    hasNote: true,
  },
  go: {
    methods: [{ key: 'download', command: 'https://go.dev/dl/' }],
  },
  gofmt: {
    methods: [{ key: 'download', command: 'https://go.dev/dl/' }],
  },
  'golangci-lint': {
    methods: [
      {
        key: 'goInstall',
        command: 'go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest',
      },
      { key: 'release', command: 'https://github.com/golangci/golangci-lint/releases' },
    ],
  },
  gosec: {
    methods: [
      { key: 'goInstall', command: 'go install github.com/securego/gosec/v2/cmd/gosec@latest' },
      { key: 'release', command: 'https://github.com/securego/gosec/releases' },
    ],
  },
  govulncheck: {
    methods: [{ key: 'goInstall', command: 'go install golang.org/x/vuln/cmd/govulncheck@latest' }],
  },
  hadolint: {
    methods: [
      { key: 'release', command: 'https://github.com/hadolint/hadolint/releases' },
      { key: 'winget', command: 'winget install hadolint.hadolint' },
    ],
    hasNote: true,
  },
  jscpd: {
    methods: [
      { key: 'npmGlobal', command: 'npm install -g jscpd' },
      { key: 'npmLocal', command: 'npm install --save-dev jscpd' },
    ],
    hasNote: true,
  },
  knip: {
    methods: [
      { key: 'npmGlobal', command: 'npm install -g knip' },
      { key: 'npmLocal', command: 'npm install --save-dev knip' },
    ],
    hasNote: true,
  },
  'osv-scanner': {
    methods: [
      { key: 'release', command: 'https://github.com/google/osv-scanner/releases' },
      {
        key: 'goInstall',
        command: 'go install github.com/google/osv-scanner/v2/cmd/osv-scanner@latest',
      },
    ],
    hasNote: true,
  },
  oxlint: {
    methods: [
      { key: 'npmGlobal', command: 'npm install -g oxlint' },
      { key: 'npmLocal', command: 'npm install --save-dev oxlint' },
      { key: 'release', command: 'https://github.com/oxc-project/oxc/releases' },
    ],
    hasNote: true,
  },
  phpstan: {
    methods: [
      { key: 'release', command: 'https://github.com/phpstan/phpstan/releases' },
      { key: 'composer', command: 'composer global require phpstan/phpstan' },
    ],
    hasNote: true,
  },
  pmd: {
    methods: [{ key: 'release', command: 'https://github.com/pmd/pmd/releases' }],
    hasNote: true,
  },
  roslynator: {
    methods: [{ key: 'dotnetTool', command: 'dotnet tool install --global Roslynator.DotNet.Cli' }],
    hasNote: true,
  },
  ruff: {
    methods: [
      { key: 'pip', command: 'pip install ruff' },
      { key: 'release', command: 'https://github.com/astral-sh/ruff/releases' },
    ],
  },
  shellcheck: {
    methods: [
      { key: 'release', command: 'https://github.com/koalaman/shellcheck/releases' },
      { key: 'winget', command: 'winget install koalaman.shellcheck' },
    ],
    hasNote: true,
  },
  spotbugs: {
    methods: [{ key: 'release', command: 'https://github.com/spotbugs/spotbugs/releases' }],
    hasNote: true,
  },
  staticcheck: {
    methods: [
      { key: 'goInstall', command: 'go install honnef.co/go/tools/cmd/staticcheck@latest' },
      { key: 'release', command: 'https://github.com/dominikh/go-tools/releases' },
    ],
  },
  trivy: {
    methods: [
      { key: 'release', command: 'https://github.com/aquasecurity/trivy/releases' },
      { key: 'winget', command: 'winget install AquaSecurity.Trivy' },
    ],
    hasNote: true,
  },
  tsc: {
    methods: [
      { key: 'typescript', command: 'npm install --save-dev typescript' },
      { key: 'vueTsc', command: 'npm install --save-dev vue-tsc' },
    ],
    mode: 'additive',
    hasNote: true,
  },
  ty: {
    methods: [
      { key: 'pip', command: 'pip install ty' },
      { key: 'release', command: 'https://github.com/astral-sh/ty/releases' },
    ],
  },
}

function findGuideKey(candidates: string[]): string | undefined {
  for (const name of candidates) {
    if (name && TOOL_GUIDE_SPECS[name]) return name
  }
  return undefined
}

/**
 * 解析一个缺失工具（或分析器）的「命令块 + 对应说明」列表与公共备注。
 *
 * 优先按 `candidates`（通常是工具名 + 依赖它的分析器名，如 `['npx', 'tsc']`）匹配结构化指引；
 * 未知工具则优雅回退到后端返回的 `fallbackHint`（按换行拆行，不丢命令）。
 */
export function resolveToolInstallGuide(
  candidates: string[],
  fallbackHint: string | undefined,
  t: (key: string) => string,
  te: (key: string) => boolean,
): ResolvedToolGuide {
  const guideKey = findGuideKey(candidates)
  if (guideKey) {
    const spec = TOOL_GUIDE_SPECS[guideKey]
    const methods: ResolvedToolMethod[] = spec.methods.map((m) => {
      const hintKey = `system.toolHints.${guideKey}.${m.key}`
      return {
        command: m.command,
        hint: te(hintKey) ? t(hintKey) : '',
      }
    })
    const noteKey = `system.toolHints.${guideKey}.note`
    const note = spec.hasNote && te(noteKey) ? t(noteKey) : ''
    return {
      methods,
      mode: spec.mode ?? 'any',
      note,
    }
  }

  const lines = (fallbackHint ?? '')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
  return {
    methods: lines.map((command) => ({ command, hint: '' })),
    mode: 'any',
    note: '',
  }
}
