// 各语言 CI 集成配置：GitHub Actions 写进 steps，GitLab CI 写进 before_script，共用同一份来源

export type CiPlatform = 'github' | 'gitlab'

export type CiLanguage = 'go' | 'rust' | 'python' | 'javascript' | 'java' | 'csharp' | 'cpp' | 'php'

export const ciLanguages: CiLanguage[] = [
  'go',
  'rust',
  'python',
  'javascript',
  'java',
  'csharp',
  'cpp',
  'php',
]

export const ciSetup: Record<CiLanguage, { github: string; gitlab: string[]; image: string }> = {
  go: {
    github: `      - uses: actions/setup-go@v6
        with:
          go-version-file: go.mod

      - name: Install analyzers
        run: |
          go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
          go install github.com/securego/gosec/v2/cmd/gosec@latest
          go install golang.org/x/vuln/cmd/govulncheck@latest
          go install golang.org/x/tools/cmd/deadcode@latest
          echo "$(go env GOPATH)/bin" >> "$GITHUB_PATH"`,
    gitlab: [
      'go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest',
      'go install github.com/securego/gosec/v2/cmd/gosec@latest',
      'go install golang.org/x/vuln/cmd/govulncheck@latest',
      'go install golang.org/x/tools/cmd/deadcode@latest',
      'export PATH="$PATH:$(go env GOPATH)/bin"',
    ],
    image: 'golang:1.27',
  },
  rust: {
    github: `      - uses: dtolnay/rust-toolchain@stable
        with:
          components: clippy, rustfmt

      - name: Install analyzers
        run: cargo install cargo-audit --locked`,
    gitlab: ['rustup component add clippy rustfmt', 'cargo install cargo-audit --locked'],
    image: 'rust:1.83',
  },
  python: {
    github: `      - uses: actions/setup-python@v6
        with:
          python-version: '3.12'

      - name: Install analyzers
        run: pip install ruff ty bandit`,
    gitlab: ['pip install ruff ty bandit'],
    image: 'python:3.12',
  },
  javascript: {
    github: `      - uses: actions/setup-node@v6
        with:
          node-version: '22'

      - name: Install analyzers
        run: |
          npm i -g oxlint @biomejs/biome knip dependency-cruiser jscpd
          # tsc 用的是项目自己的 typescript，不要装全局
          npm ci`,
    gitlab: ['npm i -g oxlint @biomejs/biome knip dependency-cruiser jscpd', 'npm ci'],
    image: 'node:22',
  },
  java: {
    github: `      - uses: actions/setup-java@v6
        with:
          distribution: temurin
          java-version: '21'

      - name: Install analyzers
        run: |
          pmd_ver=$(curl -fsSL https://api.github.com/repos/pmd/pmd/releases/latest | jq -r '.tag_name | sub("pmd_releases/"; "")')
          curl -fsSL -o /tmp/pmd.zip "https://github.com/pmd/pmd/releases/download/pmd_releases%2F\${pmd_ver}/pmd-dist-\${pmd_ver}-bin.zip"
          unzip -q /tmp/pmd.zip -d /opt
          echo "/opt/pmd-bin-\${pmd_ver}/bin" >> "$GITHUB_PATH"

          sp_ver=$(curl -fsSL https://api.github.com/repos/spotbugs/spotbugs/releases/latest | jq -r '.tag_name')
          curl -fsSL -o /tmp/spotbugs.tgz "https://github.com/spotbugs/spotbugs/releases/download/\${sp_ver}/spotbugs-\${sp_ver}.tgz"
          tar xzf /tmp/spotbugs.tgz -C /opt
          echo "/opt/spotbugs-\${sp_ver}/bin" >> "$GITHUB_PATH"`,
    gitlab: [
      'apt-get update && apt-get install -y curl jq unzip',
      'curl -fsSL -o /tmp/pmd.zip https://github.com/pmd/pmd/releases/download/pmd_releases%2F7.8.0/pmd-dist-7.8.0-bin.zip',
      'unzip -q /tmp/pmd.zip -d /opt && export PATH="$PATH:/opt/pmd-bin-7.8.0/bin"',
    ],
    image: 'maven:3.9-eclipse-temurin-21',
  },
  csharp: {
    github: `      - uses: actions/setup-dotnet@v4
        with:
          dotnet-version: '8.0.x'

      - name: Install analyzers
        run: |
          dotnet tool install --global Roslynator.DotNet.Cli
          echo "$HOME/.dotnet/tools" >> "$GITHUB_PATH"`,
    gitlab: ['dotnet tool install --global Roslynator.DotNet.Cli', 'export PATH="$PATH:$HOME/.dotnet/tools"'],
    image: 'mcr.microsoft.com/dotnet/sdk:8.0',
  },
  cpp: {
    github: `      - name: Install analyzers
        run: sudo apt-get update && sudo apt-get install -y cppcheck clang-tidy`,
    gitlab: ['apt-get update && apt-get install -y cppcheck clang-tidy'],
    image: 'gcc:14',
  },
  php: {
    github: `      - uses: shivammathur/setup-php@v2
        with:
          php-version: '8.3'

      - name: Install analyzers
        run: |
          curl -fsSL -o /usr/local/bin/phpstan.phar https://github.com/phpstan/phpstan/releases/latest/download/phpstan.phar
          chmod +x /usr/local/bin/phpstan.phar`,
    gitlab: [
      'curl -fsSL -o /usr/local/bin/phpstan.phar https://github.com/phpstan/phpstan/releases/latest/download/phpstan.phar',
      'chmod +x /usr/local/bin/phpstan.phar',
    ],
    image: 'php:8.3-cli',
  },
}

export function buildCiSnippet(platform: CiPlatform, language: CiLanguage): string {
  const setup = ciSetup[language]

  if (platform === 'github') {
    return `# .github/workflows/fizzra.yml
name: Code quality
on: [push, pull_request]

permissions:
  contents: read
  security-events: write

jobs:
  fizzra:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v6

${setup.github}

      - uses: RoLingG/fizzra@v0.1.8
        with:
          fail-on: critical,error
          reports: sarif,json,html`
  }

  const before = setup.gitlab.map((line) => `    - ${line}`).join('\n')
  return `# .gitlab-ci.yml
fizzra:
  image: ${setup.image}
  stage: test
  before_script:
${before}
  script:
    - fizzra ci . --format sarif --output fizzra.sarif --fail-on critical,error
  artifacts:
    when: always
    reports:
      sarif: fizzra.sarif`
}
