package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// JavaScript 与 TypeScript 死代码与依赖卫生分析，基于 Knip
//
// oxlint 与 Biome 都是单文件级静态分析，无法判断一个文件、导出或 package.json 依赖
// 在整个项目里有没有被引用。Knip 构建全项目模块依赖图并内置 100+ 框架与构建工具
// 插件（Vite、Vue、React、Next、Vitest 等），零配置即可识别死文件、僵尸依赖与未声明依赖。
//
// Knip v5 将未使用文件放在顶层 `files` 数组，v6 起统一移入 `issues[].files`。
// 本分析器同时兼容两种 JSON 结构，避免升级 Knip 后静默漏报。

// KnipAnalyzer 运行 knip 检查未使用的文件、依赖与导出
type KnipAnalyzer struct{ javascriptOnly }

// NewKnipAnalyzer 构造该分析器
func NewKnipAnalyzer() Analyzer { return &KnipAnalyzer{} }

func (a *KnipAnalyzer) Name() string { return "knip" }

func (a *KnipAnalyzer) Description() string {
	return "Runs knip: unused files, unused or unlisted package.json dependencies, unresolved imports, and optionally unused exports and types across JS/TS projects."
}

func (a *KnipAnalyzer) Category() string   { return "maintainability" }
func (a *KnipAnalyzer) Requires() []string { return []string{"knip"} }

func (a *KnipAnalyzer) InstallHint() string {
	return "npm install -g knip"
}

// ProbeCommands 同时认全局二进制和通过 npx 调用的项目本地安装
func (a *KnipAnalyzer) ProbeCommands() [][]string {
	return [][]string{{"knip"}, {"npx", "--no-install", "knip"}}
}

// AvailableIn 报告给定项目能否运行 knip，检查全局 PATH 与项目 node_modules/.bin
func (a *KnipAnalyzer) AvailableIn(projectPath string, runner Runner) bool {
	return analyzerAvailableIn(projectPath, runner, "knip")
}

// Options 将容易产生噪音的细粒度检查做成面板开关
//
// 未使用文件、未使用依赖和未声明依赖信噪比极高，默认始终报告
// 未使用的导出与类型在组件库、公共工具包和非标准入口项目里误报偏多，默认关闭，按需开启
func (a *KnipAnalyzer) Options() []DescriptorOption {
	return []DescriptorOption{
		{
			Key:     "unusedExports",
			Default: false,
			Description: "Report exported functions, variables and duplicate exports that are not imported anywhere in the project. " +
				"Off by default to avoid noise in libraries or apps with dynamic entry points.",
		},
		{
			Key:     "unusedTypes",
			Default: false,
			Description: "Report exported TypeScript types, interfaces, enums and namespace members that are not referenced anywhere. " +
				"Off by default to keep findings focused on dead files and dependency hygiene.",
		},
	}
}

// knipReport 同时兼容 Knip v5（顶层 files）和 v6+（全部归入 issues）的 JSON 输出
type knipReport struct {
	// Files 仅出现在 Knip v5 输出中，值为相对项目根的路径列表
	Files  []string         `json:"files"`
	Issues []knipFileReport `json:"issues"`
}

// knipFileReport 表示单个文件上的所有 Knip 发现
type knipFileReport struct {
	File                     string            `json:"file"`
	Files                    []knipIssueItem   `json:"files"`
	Subpaths                 []knipIssueItem   `json:"subpaths"`
	Dependencies             []knipIssueItem   `json:"dependencies"`
	DevDependencies          []knipIssueItem   `json:"devDependencies"`
	OptionalPeerDependencies []knipIssueItem   `json:"optionalPeerDependencies"`
	Unlisted                 []knipIssueItem   `json:"unlisted"`
	Binaries                 []knipIssueItem   `json:"binaries"`
	Unresolved               []knipIssueItem   `json:"unresolved"`
	Exports                  []knipIssueItem   `json:"exports"`
	Types                    []knipIssueItem   `json:"types"`
	NSExports                []knipIssueItem   `json:"nsExports"`
	NSTypes                  []knipIssueItem   `json:"nsTypes"`
	EnumMembers              []knipIssueItem   `json:"enumMembers"`
	NamespaceMembers         []knipIssueItem   `json:"namespaceMembers"`
	Duplicates               [][]knipIssueItem `json:"duplicates"`
}

// knipIssueItem 表示一条具体的 Knip 发现项
type knipIssueItem struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Line      int    `json:"line"`
	Col       int    `json:"col"`
}

type knipInvocation struct {
	name string
	args []string
}

func knipCommand(actx *Context) (knipInvocation, error) {
	if path, err := ResolveTool(actx, "knip", "knip.cmd"); err == nil {
		return knipInvocation{name: path}, nil
	}
	if hasLocalBin(actx, "knip") {
		return knipInvocation{name: "npx", args: []string{"--no-install", "knip"}}, nil
	}
	return knipInvocation{}, ErrToolUnavailable("knip")
}

func knipArgs(base []string) []string {
	args := append([]string{}, base...)
	return append(args, "--reporter", "json", "--no-progress")
}

func (a *KnipAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	invocation, err := knipCommand(actx)
	if err != nil {
		return nil, err
	}

	if !actx.Files.Exists("package.json") {
		return nil, ErrNothingToCheck("no package.json found in project root")
	}

	args := knipArgs(invocation.args)
	out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, invocation.name, args...)
	if err != nil {
		if IsTimeout(err) {
			return nil, err
		}
		var exit *ExitError
		if !errors.As(err, &exit) || jsonPayload(out) == nil {
			return nil, fmt.Errorf("knip failed: %w", err)
		}
		actx.Log.Debug("knip exited non-zero with report", "err", err)
	}

	payload := jsonPayload(out)
	if payload == nil {
		return nil, nil
	}

	var report knipReport
	if err := json.Unmarshal(payload, &report); err != nil {
		return nil, fmt.Errorf("parse knip output: %w", err)
	}

	includeExports := actx.OptionBool(a.Name(), "unusedExports", false)
	includeTypes := actx.OptionBool(a.Name(), "unusedTypes", false)
	return parseKnipReport(report, actx, a.Name(), includeExports, includeTypes), nil
}

type knipIssueBuilder struct {
	analyzerName string
	projectPath  string
	snippets     *SnippetReader
	seenFiles    map[string]bool
	issues       []Issue
}

type knipIssueSpec struct {
	rule     string
	severity string
	message  string
	advice   string
	docURL   string
}

func (b *knipIssueBuilder) addUnusedFile(rawPath string) {
	rel := normalizeKnipPath(rawPath, b.projectPath)
	if rel == "" || b.seenFiles[rel] {
		return
	}
	b.seenFiles[rel] = true
	b.issues = append(b.issues, Issue{
		Analyzer: b.analyzerName,
		Rule:     "knip/unused-file",
		Severity: SeverityWarning,
		Message:  fmt.Sprintf("unused file %s is not imported from any entry point", rel),
		Advice:   "Remove this file if it is obsolete, or wire it into an entry point / knip config if it is loaded dynamically.",
		File:     rel,
		Line:     1,
		DocURL:   "https://knip.dev/reference/issue-types#files",
	})
}

func (b *knipIssueBuilder) addItem(file string, item knipIssueItem, spec knipIssueSpec) {
	code := ""
	if b.snippets != nil && item.Line > 0 && file != "" {
		code = b.snippets.Line(file, item.Line)
	}
	b.issues = append(b.issues, Issue{
		Analyzer: b.analyzerName,
		Rule:     spec.rule,
		Severity: spec.severity,
		Message:  spec.message,
		Advice:   spec.advice,
		File:     file,
		Line:     item.Line,
		Column:   item.Col,
		Code:     code,
		DocURL:   spec.docURL,
	})
}

func (b *knipIssueBuilder) addDependencyEntries(file string, entry knipFileReport) {
	for _, item := range entry.Dependencies {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-dependency", severity: SeverityWarning,
			message: fmt.Sprintf("unused dependency %q in %s", item.Name, file),
			advice:  fmt.Sprintf("Remove %q from dependencies if it is no longer needed.", item.Name),
			docURL:  "https://knip.dev/reference/issue-types#dependencies",
		})
	}
	for _, item := range entry.DevDependencies {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-dev-dependency", severity: SeverityInfo,
			message: fmt.Sprintf("unused devDependency %q in %s", item.Name, file),
			advice:  fmt.Sprintf("Remove %q from devDependencies if it is no longer used by build or test tooling.", item.Name),
			docURL:  "https://knip.dev/reference/issue-types#dependencies",
		})
	}
	for _, item := range entry.OptionalPeerDependencies {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/optional-peer-dependency", severity: SeverityInfo,
			message: fmt.Sprintf("referenced optional peerDependency %q in %s", item.Name, file),
			advice:  fmt.Sprintf("Verify whether %q should be listed as a regular dependency.", item.Name),
			docURL:  "https://knip.dev/reference/issue-types#dependencies",
		})
	}
	for _, item := range entry.Unlisted {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unlisted-dependency", severity: SeverityError,
			message: fmt.Sprintf("unlisted dependency %q is imported in %s without being declared in package.json", item.Name, file),
			advice:  fmt.Sprintf("Add %q to package.json dependencies so installs do not rely on phantom hoisting.", item.Name),
			docURL:  "https://knip.dev/reference/issue-types#unlisted",
		})
	}
	for _, item := range entry.Binaries {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unlisted-binary", severity: SeverityWarning,
			message: fmt.Sprintf("unlisted binary %q is invoked in %s without a matching package.json dependency", item.Name, file),
			advice:  fmt.Sprintf("Declare the package providing %q in devDependencies so builds are reproducible.", item.Name),
			docURL:  "https://knip.dev/reference/issue-types#binaries",
		})
	}
	for _, item := range entry.Unresolved {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unresolved-import", severity: SeverityError,
			message: fmt.Sprintf("unresolved import %q in %s", item.Name, file),
			advice:  "Fix the import specifier or install the missing module.",
			docURL:  "https://knip.dev/reference/issue-types#unresolved",
		})
	}
	for _, item := range entry.Subpaths {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-subpath", severity: SeverityInfo,
			message: fmt.Sprintf("unused package export subpath %q in %s", item.Name, file),
			advice:  "Remove obsolete export subpaths from package.json if they are not part of the public API.",
			docURL:  "https://knip.dev/reference/issue-types#subpaths",
		})
	}
}

func (b *knipIssueBuilder) addExportEntries(file string, entry knipFileReport) {
	for _, item := range entry.Exports {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-export", severity: SeverityInfo,
			message: fmt.Sprintf("unused export %q", knipSymbolLabel(item)),
			advice:  "Remove the `export` keyword or delete the dead symbol if nothing outside this file consumes it.",
			docURL:  "https://knip.dev/reference/issue-types#exports",
		})
	}
	for _, item := range entry.NSExports {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-ns-export", severity: SeverityInfo,
			message: fmt.Sprintf("unused namespace export %q", knipSymbolLabel(item)),
			advice:  "Remove the unused member from the exported namespace.",
			docURL:  "https://knip.dev/reference/issue-types#nsexports",
		})
	}
	for _, group := range entry.Duplicates {
		if len(group) == 0 {
			continue
		}
		names := make([]string, 0, len(group))
		for _, g := range group {
			if g.Name != "" {
				names = append(names, g.Name)
			}
		}
		b.addItem(file, group[0], knipIssueSpec{
			rule: "knip/duplicate-export", severity: SeverityInfo,
			message: fmt.Sprintf("duplicate exports pointing to the same symbol: %s", strings.Join(names, ", ")),
			advice:  "Keep a single canonical export name to avoid redundant API surface.",
			docURL:  "https://knip.dev/reference/issue-types#duplicates",
		})
	}
}

func (b *knipIssueBuilder) addTypeEntries(file string, entry knipFileReport) {
	for _, item := range entry.Types {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-type", severity: SeverityInfo,
			message: fmt.Sprintf("unused exported type %q", knipSymbolLabel(item)),
			advice:  "Remove the `export` modifier or delete the unused type declaration.",
			docURL:  "https://knip.dev/reference/issue-types#types",
		})
	}
	for _, item := range entry.NSTypes {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-ns-type", severity: SeverityInfo,
			message: fmt.Sprintf("unused exported namespace type %q", knipSymbolLabel(item)),
			advice:  "Remove the unused type from the exported namespace.",
			docURL:  "https://knip.dev/reference/issue-types#nstypes",
		})
	}
	for _, item := range entry.EnumMembers {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-enum-member", severity: SeverityInfo,
			message: fmt.Sprintf("unused enum member %q", knipSymbolLabel(item)),
			advice:  "Remove the unused enum member if it is not part of a serialized external protocol.",
			docURL:  "https://knip.dev/reference/issue-types#enummembers",
		})
	}
	for _, item := range entry.NamespaceMembers {
		b.addItem(file, item, knipIssueSpec{
			rule: "knip/unused-namespace-member", severity: SeverityInfo,
			message: fmt.Sprintf("unused namespace member %q", knipSymbolLabel(item)),
			advice:  "Remove the unused member from the exported namespace.",
			docURL:  "https://knip.dev/reference/issue-types#namespacemembers",
		})
	}
}

// parseKnipReport 将 Knip v5 与 v6 报告转换成统一 Issue 切片
func parseKnipReport(report knipReport, actx *Context, analyzerName string, includeExports, includeTypes bool) []Issue {
	b := &knipIssueBuilder{analyzerName: analyzerName, seenFiles: map[string]bool{}}
	if actx != nil {
		b.projectPath = actx.ProjectPath
		if actx.Files != nil {
			b.snippets = NewSnippetReader(actx.Files)
		}
	}

	for _, f := range report.Files {
		b.addUnusedFile(f)
	}
	for _, entry := range report.Issues {
		file := normalizeKnipPath(entry.File, b.projectPath)
		for _, item := range entry.Files {
			target := item.Name
			if target == "" {
				target = entry.File
			}
			b.addUnusedFile(target)
		}
		b.addDependencyEntries(file, entry)
		if includeExports {
			b.addExportEntries(file, entry)
		}
		if includeTypes {
			b.addTypeEntries(file, entry)
		}
	}
	return b.issues
}

func knipSymbolLabel(item knipIssueItem) string {
	if item.Namespace != "" {
		return item.Namespace + "." + item.Name
	}
	return item.Name
}

func normalizeKnipPath(path, projectPath string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if projectPath != "" && filepath.IsAbs(path) {
		return relToProject(path, projectPath)
	}
	return strings.TrimPrefix(filepath.ToSlash(path), "./")
}
