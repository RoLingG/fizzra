# Fizzra in CI

Two ways to run Fizzra in GitHub Actions:

| Approach | Use when |
| --- | --- |
| **Composite action** (`action.yml`) | You want a drop-in step. Three lines in your existing workflow; deleting them removes Fizzra entirely. |
| **Template workflow** (`github-actions.yml`) | You want a complete reference workflow to copy and adapt. |

## The composite action

```yaml
permissions:
  contents: read
  security-events: write   # only needed for the SARIF upload

jobs:
  quality:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v6

      - uses: actions/setup-go@v6
        with:
          go-version-file: go.mod

      - uses: RoLingG/fizzra@v0.2.0
        with:
          fail-on: critical
```

That is the whole integration. Removing the `uses:` line removes Fizzra; it
writes nothing into your repository and does not change your workflow's
triggers.

Pin the action to a release tag rather than to a branch, so an upstream change
cannot alter your pipeline without you deciding to take it.

### Install the toolchains first

**Fizzra does not install anything.** It discovers tools from multiple channels
— `PATH`, `FIZZRA_TOOLS_DIR`, a `tools/` directory next to the binary,
language-specific defaults (such as `$GOPATH/bin`, `~/.cargo/bin`,
`~/.dotnet/tools`), and `FIZZRA_<TOOL>_HOME` — and skips any analyzer whose
tool cannot be found. Two separate things have to be in place before the scan:

1. The **language runtime**, from the official setup action — Go, Python,
   Node, the JDK and so on.
2. The **linter itself**, which the setup action does not provide. Installing
   Python does not install ruff.

Missing either one produces a `skipped analyzer` line rather than a failure,
so a scan with no setup still passes — it just checked less.

| Language | Setup step | Then install the linter |
| --- | --- | --- |
| Go | `actions/setup-go@v6` | `go install` the Go tools from the matrix below |
| Python | `actions/setup-python@v6` | `pip install ruff ty bandit` |
| JS / TS | `actions/setup-node@v6` + `npm ci` | `npm i -g oxlint @biomejs/biome knip dependency-cruiser jscpd`; `tsc` comes from the project |
| Rust | `dtolnay/rust-toolchain@stable` or rustup | `rustup component add clippy rustfmt`, `cargo install cargo-audit --locked` |
| Java | `actions/setup-java@v6` | download PMD and SpotBugs releases |
| C# | `actions/setup-dotnet@v4` | `dotnet tool install --global Roslynator.DotNet.Cli` |
| C / C++ | — | `sudo apt-get install cppcheck clang-tidy` |
| PHP | `shivammathur/setup-php@v2` | download `phpstan.phar` |
| Cross-language | — | install `gitleaks`, `shellcheck`, `hadolint`, `actionlint`, `trivy`, `osv-scanner` as needed |

A repository with several languages combines the rows it needs. The
[language matrix](#language-matrix) below has the exact commands, versions and
environment variables.

The Go toolchain version must satisfy the `go` directive in your `go.mod`.
Fizzra runs `go vet` against your module, and that command refuses to run when
the installed toolchain is older than the module declares.

To check what a runner actually has, run `fizzra analyzers` in a step placed
**after** this action — the action puts the binary on PATH for the rest of the
job. It lists every analyzer (all 34) as `ready` or `missing`, with the install
command for the missing ones:

```yaml
- uses: RoLingG/fizzra@v0.2.0
- run: fizzra analyzers
```

### What a skipped analyzer does

An analyzer whose tool is not installed is **skipped**, not failed. The scan
carries on with the analyzers that can run, and the summary lists the skipped
ones along with the missing tools:

```
Note  skipped analyzers (tool not installed): golangci, gosec, staticcheck
```

This does **not** fail the step. A repository with only the Go toolchain
installed still gets a score, just from fewer checks.

Two cases do fail, because in both the result cannot be trusted:

- **every** analyzer was skipped — nothing inspected the code, so the score
  means nothing
- an analyzer **crashed or timed out** — a broken run, not a missing tool

Set `allow-skipped: true` to relax the first case into a pass. It does not
relax the second: a crash stays a failure no matter what.

### Inputs

| Input | Default | Meaning |
| --- | --- | --- |
| `path` | `.` | Directory to scan, relative to the workspace |
| `analyzers` | (all applicable) | Comma separated analyzer names, e.g. `custom,metrics,wails` |
| `fail-on` | (from config) | Severities that fail the gate: `critical`, `error`, `warning`. Empty keeps the project's own thresholds |
| `min-score` | from config (70) | Override the minimum score. Below it the gate fails |
| `allow-skipped` | `false` | Pass when every analyzer was skipped for missing tools |
| `reports` | `sarif` | Comma separated formats to produce: `sarif`, `json`, `html` |
| `version` | `latest` | Release to download — pin a tag in CI |
| `upload-sarif` | `true` | Upload with codeql-action. Needs `sarif` in `reports` and `security-events: write` |

#### `fail-on` and `min-score`

Two independent ways to fail a build. `fail-on` counts findings by severity;
`min-score` compares the overall score. Either one can fail the step.

```yaml
# Fail on any critical or error finding, and also below 80 points.
- uses: RoLingG/fizzra@v0.2.0
  with:
    fail-on: critical,error
    min-score: '80'
```

Warnings never fail on their own. Raise `fail-on` to include them only if you
want style-level findings to block merges; the score already reflects them.

#### `reports`

One list of formats. Every file it names is written from the **same analysis**
— no second scan — and attached to a single artifact called `fizzra-reports`.

```yaml
# SARIF for code scanning plus JSON and HTML for humans.
- uses: RoLingG/fizzra@v0.2.0
  with:
    reports: sarif,json,html
```

| Value | File in the artifact |
| --- | --- |
| `sarif` | `fizzra.sarif` |
| `json` | `fizzra.json` |
| `html` | `fizzra-report.html` |

The artifact is uploaded even when the gate fails, so a red build still carries
the evidence. An empty `reports` writes nothing and only prints the summary
into the job log.

To download the artifact from another job:

```yaml
- uses: actions/download-artifact@v6
  with:
    name: fizzra-reports
```

`upload-sarif` is separate from `reports`: it decides whether the SARIF file is
pushed to code scanning, not whether it is produced. Asking for `sarif` in
`reports` while `upload-sarif: false` gives you the file without the annotations.

#### `analyzers`

Empty runs every analyzer applicable to the detected language and framework.
Naming a subset is how you trade coverage for speed:

```yaml
- uses: RoLingG/fizzra@v0.2.0
  with:
    analyzers: custom,metrics      # no external tools needed, runs in seconds
```

#### `path`

Scans a subdirectory instead of the repository root. Useful in a monorepo
where each package has its own workflow:

```yaml
- uses: RoLingG/fizzra@v0.2.0
  with:
    path: services/api
```

### Outputs

| Output | Meaning |
| --- | --- |
| `score` | Overall score, 0–100 |
| `gate` | `passed` or `failed` |
| `project` | The name the scanned directory was registered under |

Consume them in later steps:

```yaml
- uses: RoLingG/fizzra@v0.2.0
  id: scan

- run: echo "Scored ${{ steps.scan.outputs.score }} (${{ steps.scan.outputs.gate }})"
```

### Reading the result

The step's exit code is the gate. The summary in the log carries the score and
the per-file findings, and the SARIF report lands under **Security → Code
scanning**. Severity levels work like this:

| Level | Fails the gate by default | Meaning |
| --- | --- | --- |
| `critical` | yes | A definite vulnerability or crash |
| `error` | yes | A definite defect |
| `warning` | no | Suspicious code; affects the score |
| `info` | no | Advisory |

A warning-level finding lowers the score without failing the build. To see
lower scores enforced, set `min-score`; to make warnings fail, widen `fail-on`.

## The template workflow

`github-actions.yml` and `gitlab-ci.yml` drop into a repository. Copy the one you
need into `.github/workflows/` or use it as an `include:` target.

External analyzers are optional. An analyzer whose tool is not installed is
reported as **skipped**, not failed. Install the tools for the languages your
repository actually uses.

### Installing the tools

`github-actions.yml` is structured into self-contained, commented per-language
blocks (runtime setup + linter install), followed by the `RoLingG/fizzra`
composite action step. Copy the file into `.github/workflows/fizzra.yml`, keep
or uncomment the blocks for your repository's languages, delete the rest, and
pin `uses:` / `version:` to a release tag. You can also place standalone
binaries in a single directory and point `FIZZRA_TOOLS_DIR` at it instead of
editing `PATH`.

`gitlab-ci.yml` pins the `golang` image and installs only the Go tools. Adding
another language there means switching to a base image that carries that
toolchain, or installing it in `before_script`; the matrix below is what to
install either way.

## Language matrix

| Language | Analyzer | Tool | Ubuntu install | Notes |
| --- | --- | --- | --- | --- |
| Go | `golangci` | `golangci-lint` | `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest` | |
| Go | `staticcheck` | `staticcheck` | `go install honnef.co/go/tools/cmd/staticcheck@latest` | |
| Go | `gosec` | `gosec` | `go install github.com/securego/gosec/v2/cmd/gosec@latest` | |
| Go | `govulncheck` | `govulncheck` | `go install golang.org/x/vuln/cmd/govulncheck@latest` | Needs network unless `--offline`. |
| Go | `deadcode` | `deadcode` | `go install golang.org/x/tools/cmd/deadcode@latest` | Unreachable function detection. |
| Go | `gofmt`, `go-vet` | `gofmt`, `go` | part of the Go toolchain | |
| JS/TS | `oxlint` | `oxlint` | `npm i -g oxlint` | Or `npx` from the project's `node_modules`. |
| JS/TS | `biome` | `biome` | `npm i -g @biomejs/biome` | |
| JS/TS | `tsc` | `npx` (project's TypeScript) | `npm install --save-dev typescript` in the project | Also needs `vue-tsc` for `.vue` files. Installing globally has no effect: the analyzer runs the project's own compiler. |
| JS/TS | `knip` | `knip` | `npm i -g knip` | Unused files, exports and dependencies. Also checks project `node_modules`. |
| JS/TS | `depcruise` | `depcruise` | `npm i -g dependency-cruiser` | Circular dependencies & orphan modules. |
| JS/TS | `jscpd` | `jscpd` | `npm i -g jscpd` | Code clone / copy-paste detection. |
| Python | `ruff` | `ruff` | `pip install ruff` | Falls back to `python -m ruff`. |
| Python | `ty` | `ty` | `pip install ty` | Fast Python type checker (Astral). |
| Python | `bandit` | `bandit` | `pip install bandit` | Python security linter (deduped against `ruff` `S*`). |
| Rust | `clippy`, `rustfmt` | `cargo` | `rustup component add clippy rustfmt` | |
| Rust | `cargo-audit` | `cargo-audit` | `cargo install cargo-audit --locked` | Needs network unless `--offline`. |
| Java | `pmd` | `pmd` | download `pmd-dist-*-bin.zip` from https://github.com/pmd/pmd/releases, add `bin/` to PATH | Or set `FIZZRA_PMD_HOME`. |
| Java | `spotbugs` | `spotbugs` | download `spotbugs-*.tgz` from https://github.com/spotbugs/spotbugs/releases, add `bin/` to PATH | Or set `FIZZRA_SPOTBUGS_HOME`. Uses the launcher, not the jar. |
| C# | `roslynator` | `roslynator` | `dotnet tool install --global Roslynator.DotNet.Cli` | Add `~/.dotnet/tools` to PATH. |
| C/C++ | `cppcheck` | `cppcheck` | `sudo apt-get install cppcheck`, or download from https://github.com/cppcheck-opensource/cppcheck/releases | |
| C/C++ | `clang-tidy` | `clang-tidy` | `sudo apt-get install clang-tidy`, or `pip install clang-tidy` | Several hundred MB via apt; the most expensive tool to install. |
| PHP | `phpstan` | `phpstan`, `phpstan.phar` | download `phpstan.phar` from https://github.com/phpstan/phpstan/releases, plus `sudo apt-get install php-cli` | Or set `FIZZRA_PHPSTAN_HOME`. |
| Multi-lang | `osv-scanner` | `osv-scanner` | `go install github.com/google/osv-scanner/v2/cmd/osv-scanner@latest` | Dependency CVEs for JS/TS, Python, Java, PHP, C# (skips Go & Rust). Needs network unless `--offline`. |
| Cross-lang | `gitleaks` | `gitleaks` | download from https://github.com/gitleaks/gitleaks/releases | Secret & credential leak detection. |
| Cross-lang | `shellcheck` | `shellcheck` | `sudo apt-get install shellcheck` | Shell script static analysis (only runs when `.sh`/`.bash`/`.ksh` files exist). |
| Cross-lang | `hadolint` | `hadolint` | download from https://github.com/hadolint/hadolint/releases | Dockerfile linter (only runs when Dockerfiles exist). |
| Cross-lang | `actionlint` | `actionlint` | `go install github.com/rhysd/actionlint/cmd/actionlint@latest` | GitHub Actions workflow linter (only runs when `.github/workflows/` exists). |
| Cross-lang | `trivy` | `trivy` | download from https://github.com/aquasecurity/trivy/releases | Offline IaC misconfiguration check (`trivy config` for Terraform/K8s/Helm/Dockerfile). |

The repository links above are the same ones the app shows in its missing-tool
hints. Prefer the project's own GitHub Releases page over a package-manager copy
when both exist: it is the version the analyzer is tested against.

Built-in analyzers (`custom`, `metrics`, and `wails` for Wails projects) need
no installation.

## Checking what is available

Run `fizzra analyzers` on the runner to list each analyzer as `ready` or
`missing` along with the install hint for anything absent. A scan that skipped
an analyzer because its tool was missing records the skipped analyzers in the
summary; if **every** analyzer was skipped, the scan is marked incomplete and
the gate fails unless `allow-skipped: true` is set.
