package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/rolingg/fizzra/backend/internal/model"
)

// 多语言依赖漏洞分析，基于 Google OSV-Scanner（v2）
//
// 它是 govulncheck（Go）和 cargo-audit（Rust）在其他主流生态的对应物：
// 单文件二进制、原生通吃 JS/TS（npm/pnpm/yarn/bun）、Python（requirements/poetry/pipenv/pdm/uv）、
// Java（Maven/Gradle）、PHP（Composer）与 C#（NuGet）锁文件及清单。
//
// 职责划分：刻意跳过 Go 与 crates.io 结果，避免在混合语言仓库里与 govulncheck、cargo-audit 重复报告。
// 依赖来源归类：对 npm 与 Packagist 读取同级 package.json / composer.json，把依赖区分为直接依赖
// （OriginDirect）与传递依赖（OriginTransitive），与 cargo-audit 保持一致的评分和展示口径。

// OsvScannerAnalyzer 运行 osv-scanner 扫描多语言锁文件与依赖清单中的已知漏洞
type OsvScannerAnalyzer struct{}

// NewOsvScannerAnalyzer 构造该分析器
func NewOsvScannerAnalyzer() Analyzer { return &OsvScannerAnalyzer{} }

func (a *OsvScannerAnalyzer) Name() string { return "osv-scanner" }

func (a *OsvScannerAnalyzer) Languages() []string {
	return []string{
		modelLanguageJavaScript,
		modelLanguagePython,
		modelLanguageJava,
		modelLanguagePHP,
		modelLanguageCSharp,
	}
}

func (a *OsvScannerAnalyzer) Description() string {
	return "Runs Google OSV-Scanner against JS/TS, Python, Java, PHP and C# lockfiles and manifests to find known dependency vulnerabilities (CVE / GHSA)."
}

func (a *OsvScannerAnalyzer) Category() string   { return "vulnerability" }
func (a *OsvScannerAnalyzer) Requires() []string { return []string{"osv-scanner"} }

func (a *OsvScannerAnalyzer) InstallHint() string {
	return "https://github.com/google/osv-scanner/releases"
}

// osvPlatformBinaryName 返回 GitHub Releases 原始平台二进制基名（如 osv-scanner_windows_amd64）
func osvPlatformBinaryName() string {
	return "osv-scanner_" + runtime.GOOS + "_" + runtime.GOARCH
}

// ProbeCommands 同时兼容重命名后的 osv-scanner 与 GitHub Releases 原始平台文件名，免手动重命名
func (a *OsvScannerAnalyzer) ProbeCommands() [][]string {
	return [][]string{{"osv-scanner"}, {osvPlatformBinaryName()}}
}

// Options 暴露离线模式与传递依赖计分开关，与 cargo-audit 保持统一体验
func (a *OsvScannerAnalyzer) Options() []DescriptorOption {
	return []DescriptorOption{
		{
			Key:     "offline",
			Default: false,
			Description: "Run osv-scanner with --offline using the local OSV database cache without making network requests. " +
				"The global `offline` setting has the same effect on every analyzer.",
		},
		{
			Key:     "scoredTransitive",
			Default: false,
			Description: "Count vulnerabilities in transitive dependencies against the quality score. " +
				"Off by default: the project does not declare those packages directly, so they are always reported " +
				"and still enforce critical/high gates, while this toggle controls whether they deduct from the score.",
		},
	}
}

// osvLockfileNames 列出 OSV-Scanner 覆盖的 JS/TS、Python、Java、PHP、C# 锁文件与依赖清单名
var osvLockfileNames = []string{
	// JS / TS (npm / pnpm / yarn / bun)
	"package-lock.json",
	"pnpm-lock.yaml",
	"yarn.lock",
	"bun.lock",
	"bun.lockb",
	"npm-shrinkwrap.json",
	// Python (PyPI)
	"requirements.txt",
	"poetry.lock",
	"pipfile.lock",
	"pdm.lock",
	"uv.lock",
	"pylock.toml",
	// Java (Maven / Gradle)
	"pom.xml",
	"gradle.lockfile",
	"buildscript-gradle.lockfile",
	"verification-metadata.xml",
	// PHP (Packagist)
	"composer.lock",
	// C# (NuGet)
	"packages.lock.json",
	"packages.config",
}

// isOSVLockfileName 判断文件名是否属于受支持的 OSV 依赖锁文件或清单
func isOSVLockfileName(base string) bool {
	lower := strings.ToLower(strings.TrimSpace(base))
	if lower == "" {
		return false
	}
	if slices.Contains(osvLockfileNames, lower) {
		return true
	}
	// Python 常见的分环境依赖文件（requirements-dev.txt、requirements_prod.txt 等）
	if (strings.HasPrefix(lower, "requirements") && strings.HasSuffix(lower, ".txt")) ||
		strings.HasSuffix(lower, "-requirements.txt") {
		return true
	}
	// .NET 构建产物依赖图（*.deps.json）
	if strings.HasSuffix(lower, ".deps.json") {
		return true
	}
	return false
}

// osvReport 对应 `osv-scanner scan source --format json` 的输出
type osvReport struct {
	Results []osvResult `json:"results"`
}

type osvResult struct {
	Source struct {
		Path string `json:"path"`
		Type string `json:"type"`
	} `json:"source"`
	Packages []osvPackageEntry `json:"packages"`
}

type osvPackageEntry struct {
	Package struct {
		Name      string `json:"name"`
		Version   string `json:"version"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	Vulnerabilities []osvVulnerability `json:"vulnerabilities"`
	Groups          []osvGroup         `json:"groups"`
}

type osvVulnerability struct {
	ID       string   `json:"id"`
	Aliases  []string `json:"aliases"`
	Summary  string   `json:"summary"`
	Details  string   `json:"details"`
	Affected []struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Ranges []struct {
			Type   string `json:"type"`
			Events []struct {
				Introduced string `json:"introduced"`
				Fixed      string `json:"fixed"`
			} `json:"events"`
		} `json:"ranges"`
	} `json:"affected"`
	Severity []struct {
		Type  string `json:"type"`
		Score string `json:"score"`
	} `json:"severity"`
	References []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"references"`
	DatabaseSpecific map[string]any `json:"database_specific"`
}

// osvGroup 把同一个包的别名通告（如 GHSA 与 CVE）合并为一个分组，避免同一漏洞重复报多条
type osvGroup struct {
	IDs         []string `json:"ids"`
	Aliases     []string `json:"aliases"`
	MaxSeverity string   `json:"max_severity"`
}

func osvScannerArgs(offline bool) []string {
	args := []string{"scan", "source", "--format", "json"}
	if offline {
		args = append(args, "--offline")
	}
	return append(args, "-r", ".")
}

func (a *OsvScannerAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	platformBin := osvPlatformBinaryName()
	bin, err := ResolveTool(actx, "osv-scanner", "osv-scanner.exe", platformBin, platformBin+".exe")
	if err != nil {
		return nil, ErrToolUnavailable("osv-scanner")
	}

	if !hasOSVLockfile(actx) {
		return nil, ErrNothingToCheck("no supported dependency lockfile or manifest found (JS/TS, Python, Java, PHP or C#)")
	}

	offline := actx.Offline || actx.OptionBool(a.Name(), "offline", false)
	args := osvScannerArgs(offline)

	out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, bin, args...)
	if err != nil {
		if IsTimeout(err) {
			return nil, fmt.Errorf("%w (osv-scanner may be querying OSV API; enable offline mode if air-gapped)", err)
		}
		var exit *ExitError
		if errors.As(err, &exit) {
			// OSV-Scanner v2 约定：1 表示发现漏洞，128 表示未找到任何可扫描包
			if exit.Code == 128 && jsonPayload(out) == nil {
				return nil, ErrNothingToCheck("osv-scanner found no lockfiles or packages to scan")
			}
		}
		if jsonPayload(out) == nil {
			return nil, fmt.Errorf("osv-scanner failed: %w", err)
		}
		actx.Log.Debug("osv-scanner exited non-zero with findings", "err", err)
	}

	payload := jsonPayload(out)
	if payload == nil {
		return nil, nil
	}

	var report osvReport
	if err := json.Unmarshal(payload, &report); err != nil {
		return nil, fmt.Errorf("parse osv-scanner output: %w", err)
	}

	return parseOSVReport(report, actx.ProjectPath, a.Name()), nil
}

// hasOSVLockfile 检查项目文件集里是否存在任意受支持生态的锁文件或依赖清单
func hasOSVLockfile(actx *Context) bool {
	if actx == nil || actx.Files == nil {
		return false
	}
	for _, fi := range actx.Files.All() {
		if isOSVLockfileName(filepath.Base(fi.Rel)) {
			return true
		}
	}
	return false
}

// parseOSVReport 把 OSV-Scanner JSON 报告转换为 Issue 列表
//
// 优先按 groups[] 聚合，因为同一条漏洞常同时存在 GHSA-* 与 CVE-* 两条记录；
// 若报告未附带 groups[]（兼容精简或旧版输出），则退回遍历 vulnerabilities[]。
// Go（go.mod）与 Rust（Cargo.lock）由 govulncheck / cargo-audit 专责扫描，此处自动跳过。
func parseOSVReport(report osvReport, projectPath, analyzerName string) []Issue {
	var issues []Issue
	npmDirectCache := map[string]map[string]bool{}
	composerDirectCache := map[string]map[string]bool{}

	for _, res := range report.Results {
		sourceRel := relToProject(res.Source.Path, projectPath)
		if sourceRel == "" {
			sourceRel = filepath.ToSlash(res.Source.Path)
		}
		if isSkippedOSVSource(sourceRel, res.Packages) {
			continue
		}

		for _, pkg := range res.Packages {
			if isSkippedOSVEcosystem(pkg.Package.Ecosystem) {
				continue
			}

			vulnByID := make(map[string]osvVulnerability, len(pkg.Vulnerabilities))
			for _, v := range pkg.Vulnerabilities {
				vulnByID[v.ID] = v
			}

			origin := classifyOSVOrigin(projectPath, sourceRel, pkg.Package.Ecosystem, pkg.Package.Name, npmDirectCache, composerDirectCache)

			if len(pkg.Groups) > 0 {
				for _, g := range pkg.Groups {
					primary := pickPrimaryOSVVuln(g, vulnByID)
					issues = append(issues, buildOSVIssue(analyzerName, sourceRel, pkg, primary, g.Aliases, g.MaxSeverity, origin))
				}
				continue
			}

			for _, v := range pkg.Vulnerabilities {
				issues = append(issues, buildOSVIssue(analyzerName, sourceRel, pkg, v, v.Aliases, "", origin))
			}
		}
	}

	return issues
}

// isSkippedOSVEcosystem 跳过已有专属漏洞分析器的生态（Go -> govulncheck、Rust -> cargo-audit）
func isSkippedOSVEcosystem(eco string) bool {
	switch strings.ToLower(strings.TrimSpace(eco)) {
	case "go", "crates.io":
		return true
	default:
		return false
	}
}

func isSkippedOSVSource(sourceRel string, pkgs []osvPackageEntry) bool {
	base := strings.ToLower(filepath.Base(sourceRel))
	if base == "go.mod" || base == "go.sum" || base == "cargo.lock" {
		return true
	}
	if len(pkgs) > 0 {
		allSkipped := true
		for _, p := range pkgs {
			if !isSkippedOSVEcosystem(p.Package.Ecosystem) {
				allSkipped = false
				break
			}
		}
		if allSkipped {
			return true
		}
	}
	return false
}

func pickPrimaryOSVVuln(g osvGroup, byID map[string]osvVulnerability) osvVulnerability {
	for _, id := range g.IDs {
		if v, ok := byID[id]; ok {
			return v
		}
	}
	for _, alias := range g.Aliases {
		if v, ok := byID[alias]; ok {
			return v
		}
	}
	id := ""
	if len(g.IDs) > 0 {
		id = g.IDs[0]
	}
	return osvVulnerability{ID: id, Aliases: g.Aliases}
}

func buildOSVIssue(analyzerName, sourceRel string, pkg osvPackageEntry, v osvVulnerability, aliases []string, maxSeverity, origin string) Issue {
	ruleID := v.ID
	if ruleID == "" && len(aliases) > 0 {
		ruleID = aliases[0]
	}

	summary := strings.TrimSpace(firstNonEmpty(v.Summary, firstSentence(v.Details), ruleID))
	pkgLabel := pkg.Package.Name
	if pkg.Package.Version != "" {
		pkgLabel = pkg.Package.Name + "@" + pkg.Package.Version
	}
	message := summary
	if pkgLabel != "" {
		message = fmt.Sprintf("%s: %s", pkgLabel, summary)
	}

	fixed := osvFixedVersions(v, pkg.Package.Name)
	advice := osvAdvice(pkg.Package.Name, pkg.Package.Ecosystem, ruleID, aliases, fixed, origin)
	docURL := osvDocURL(v, ruleID)

	return Issue{
		Analyzer: analyzerName,
		Rule:     ruleID,
		Severity: mapOSVSeverity(maxSeverity, v),
		Message:  message,
		Advice:   advice,
		File:     sourceRel,
		DocURL:   docURL,
		Origin:   origin,
	}
}

func osvFixedVersions(v osvVulnerability, pkgName string) []string {
	seen := map[string]bool{}
	var out []string
	for _, aff := range v.Affected {
		if pkgName != "" && aff.Package.Name != "" && !strings.EqualFold(aff.Package.Name, pkgName) {
			continue
		}
		for _, r := range aff.Ranges {
			for _, ev := range r.Events {
				if ev.Fixed != "" && !seen[ev.Fixed] {
					seen[ev.Fixed] = true
					out = append(out, ev.Fixed)
				}
			}
		}
	}
	return out
}

func osvAdvice(pkgName, ecosystem, ruleID string, aliases, fixed []string, origin string) string {
	var parts []string
	if len(fixed) > 0 {
		if origin == model.OriginTransitive {
			if strings.EqualFold(ecosystem, "npm") || ecosystem == "" {
				parts = append(parts, fmt.Sprintf("Transitive dependency %s is fixed in %s; update the parent dependency or add a package.json override/resolution.", pkgName, strings.Join(fixed, ", ")))
			} else {
				parts = append(parts, fmt.Sprintf("Transitive dependency %s is fixed in %s; update the parent dependency or pin a patched version in your lockfile.", pkgName, strings.Join(fixed, ", ")))
			}
		} else {
			parts = append(parts, fmt.Sprintf("Upgrade %s to a fixed version (%s).", pkgName, strings.Join(fixed, ", ")))
		}
	} else {
		parts = append(parts, fmt.Sprintf("Check the advisory for %s and upgrade or replace the affected package.", pkgName))
	}

	var extraAliases []string
	for _, a := range aliases {
		if a != "" && a != ruleID {
			extraAliases = append(extraAliases, a)
		}
	}
	if len(extraAliases) > 0 {
		parts = append(parts, "Also tracked as: "+strings.Join(extraAliases, ", ")+".")
	}
	return strings.Join(parts, " ")
}

func osvDocURL(v osvVulnerability, ruleID string) string {
	for _, ref := range v.References {
		if strings.EqualFold(ref.Type, "ADVISORY") && ref.URL != "" {
			return ref.URL
		}
	}
	for _, ref := range v.References {
		if ref.URL != "" {
			return ref.URL
		}
	}
	if ruleID != "" {
		return "https://osv.dev/vulnerability/" + ruleID
	}
	return ""
}

// mapOSVSeverity 将 OSV 的 CVSS 数值或 database_specific.severity 映射到 Fizzra 严重级别
func mapOSVSeverity(maxSeverity string, v osvVulnerability) string {
	if score, err := strconv.ParseFloat(strings.TrimSpace(maxSeverity), 64); err == nil && score > 0 {
		switch {
		case score >= 9.0:
			return SeverityCritical
		case score >= 7.0:
			return SeverityError
		case score >= 4.0:
			return SeverityWarning
		default:
			return SeverityInfo
		}
	}

	if v.DatabaseSpecific != nil {
		if raw, ok := v.DatabaseSpecific["severity"].(string); ok {
			switch strings.ToUpper(strings.TrimSpace(raw)) {
			case "CRITICAL":
				return SeverityCritical
			case "HIGH":
				return SeverityError
			case "MODERATE", "MEDIUM":
				return SeverityWarning
			case "LOW":
				return SeverityInfo
			}
		}
	}
	return SeverityError
}

func firstSentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if idx := strings.IndexByte(s, '\n'); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if len(s) > 180 {
		return s[:177] + "..."
	}
	return s
}

func classifyOSVOrigin(projectPath, sourceRel, ecosystem, pkgName string, npmCache, composerCache map[string]map[string]bool) string {
	if pkgName == "" {
		return ""
	}
	base := strings.ToLower(filepath.Base(sourceRel))
	eco := strings.ToLower(strings.TrimSpace(ecosystem))
	switch {
	case eco == "npm" || base == "package-lock.json" || base == "pnpm-lock.yaml" || base == "yarn.lock" || base == "bun.lock" || base == "bun.lockb" || base == "npm-shrinkwrap.json":
		directDeps := loadDirectNPMDeps(projectPath, sourceRel, npmCache)
		return classifyDirectOrigin(pkgName, directDeps, false)
	case eco == "packagist" || base == "composer.lock":
		directDeps := loadDirectComposerDeps(projectPath, sourceRel, composerCache)
		return classifyDirectOrigin(pkgName, directDeps, true)
	default:
		return ""
	}
}

// loadDirectNPMDeps 读取锁文件同级目录的 package.json，提取全部直接声明的依赖名
func loadDirectNPMDeps(projectPath, sourceRel string, cache map[string]map[string]bool) map[string]bool {
	if projectPath == "" {
		return nil
	}
	dir := filepath.Dir(filepath.FromSlash(sourceRel))
	if dir == "." {
		dir = ""
	}
	if deps, ok := cache[dir]; ok {
		return deps
	}

	manifestPath := filepath.Join(projectPath, dir, "package.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		cache[dir] = nil
		return nil
	}

	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		cache[dir] = nil
		return nil
	}

	deps := make(map[string]bool, len(pkg.Dependencies)+len(pkg.DevDependencies))
	for name := range pkg.Dependencies {
		deps[name] = true
	}
	for name := range pkg.DevDependencies {
		deps[name] = true
	}
	for name := range pkg.OptionalDependencies {
		deps[name] = true
	}
	for name := range pkg.PeerDependencies {
		deps[name] = true
	}
	cache[dir] = deps
	return deps
}

// loadDirectComposerDeps 读取 composer.lock 同级目录的 composer.json，提取直接依赖名（小写化）
func loadDirectComposerDeps(projectPath, sourceRel string, cache map[string]map[string]bool) map[string]bool {
	if projectPath == "" {
		return nil
	}
	dir := filepath.Dir(filepath.FromSlash(sourceRel))
	if dir == "." {
		dir = ""
	}
	if deps, ok := cache[dir]; ok {
		return deps
	}

	manifestPath := filepath.Join(projectPath, dir, "composer.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		cache[dir] = nil
		return nil
	}

	var manifest struct {
		Require    map[string]string `json:"require"`
		RequireDev map[string]string `json:"require-dev"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		cache[dir] = nil
		return nil
	}

	deps := make(map[string]bool, len(manifest.Require)+len(manifest.RequireDev))
	for name := range manifest.Require {
		deps[strings.ToLower(name)] = true
	}
	for name := range manifest.RequireDev {
		deps[strings.ToLower(name)] = true
	}
	cache[dir] = deps
	return deps
}

func classifyDirectOrigin(pkgName string, directDeps map[string]bool, caseInsensitive bool) string {
	if len(directDeps) == 0 || pkgName == "" {
		return ""
	}
	key := pkgName
	if caseInsensitive {
		key = strings.ToLower(pkgName)
	}
	if directDeps[key] {
		return model.OriginDirect
	}
	return model.OriginTransitive
}
