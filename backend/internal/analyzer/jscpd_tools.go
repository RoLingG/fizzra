package analyzer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// JavaScript 与 TypeScript 词法级重复代码分析，基于 jscpd
//
// 内置 metrics 分析器使用固定窗口行哈希来统计全项目重复率，对空格、换行与变量重命名敏感。
// jscpd 在词法 Token 层面识别克隆代码块，能更准确地捕获 JS/TS/JSX/TSX/Vue/CSS 中的复制粘贴。
//
// `jscpd --reporters json` 默认把报告写入 `./report/jscpd-report.json` 而不是 stdout，
// 这里始终创建临时目录并通过 `--output` 指向它，读完后自动清理，不在被扫描仓库里留下残留目录。

// JscpdAnalyzer 运行 jscpd 检测 JS/TS/Vue/样式中的词法级代码克隆
type JscpdAnalyzer struct{ javascriptOnly }

// NewJscpdAnalyzer 构造该分析器
func NewJscpdAnalyzer() Analyzer { return &JscpdAnalyzer{} }

func (a *JscpdAnalyzer) Name() string { return "jscpd" }

func (a *JscpdAnalyzer) Description() string {
	return "Runs jscpd: token-based copy-paste and code clone detection across JavaScript, TypeScript, JSX/TSX, Vue and stylesheets."
}

func (a *JscpdAnalyzer) Category() string   { return "maintainability" }
func (a *JscpdAnalyzer) Requires() []string { return []string{"jscpd"} }

func (a *JscpdAnalyzer) InstallHint() string {
	return "npm install -g jscpd"
}

func (a *JscpdAnalyzer) ProbeCommands() [][]string {
	return [][]string{{"jscpd"}, {"npx", "--no-install", "jscpd"}}
}

func (a *JscpdAnalyzer) AvailableIn(projectPath string, runner Runner) bool {
	return analyzerAvailableIn(projectPath, runner, "jscpd")
}

// Options 暴露测试文件开关
func (a *JscpdAnalyzer) Options() []DescriptorOption {
	return []DescriptorOption{
		{
			Key:     "includeTests",
			Default: false,
			Description: "Also check test and spec files (*.test.*, *.spec.*, __tests__/**) for duplicated code blocks. " +
				"Off by default because test fixtures and setup code naturally repeat across cases.",
		},
	}
}

type jscpdReport struct {
	Duplicates []jscpdDuplicate `json:"duplicates"`
}

type jscpdDuplicate struct {
	Format     string        `json:"format"`
	Lines      int           `json:"lines"`
	Tokens     int           `json:"tokens"`
	Fragment   string        `json:"fragment"`
	FirstFile  jscpdLocation `json:"firstFile"`
	SecondFile jscpdLocation `json:"secondFile"`
}

type jscpdLocation struct {
	Name     string `json:"name"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
	StartLoc struct {
		Line   int `json:"line"`
		Column int `json:"column"`
	} `json:"startLoc"`
}

type jscpdInvocation struct {
	name string
	args []string
}

func jscpdCommand(actx *Context) (jscpdInvocation, error) {
	if path, err := ResolveTool(actx, "jscpd", "jscpd.cmd"); err == nil {
		return jscpdInvocation{name: path}, nil
	}
	if hasLocalBin(actx, "jscpd") {
		return jscpdInvocation{name: "npx", args: []string{"--no-install", "jscpd"}}, nil
	}
	return jscpdInvocation{}, ErrToolUnavailable("jscpd")
}

func jscpdArgs(base []string, outputDir string, includeTests bool) []string {
	ignores := []string{
		"**/node_modules/**",
		"**/dist/**",
		"**/build/**",
		"**/.git/**",
		"**/coverage/**",
		"**/*.min.js",
		"**/*.d.ts",
	}
	if !includeTests {
		ignores = append(ignores, "**/*.test.*", "**/*.spec.*", "**/__tests__/**")
	}

	args := append([]string{}, base...)
	return append(args,
		"--reporters", "json",
		"--output", outputDir,
		"--silent",
		"--min-lines", "10",
		"--min-tokens", "70",
		"--format", "javascript,typescript,jsx,tsx,vue,css,scss,less",
		"--ignore", strings.Join(ignores, ","),
		".",
	)
}

func (a *JscpdAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	invocation, err := jscpdCommand(actx)
	if err != nil {
		return nil, err
	}

	if len(oxlintFiles(actx)) == 0 {
		return nil, ErrNothingToCheck("no JavaScript or TypeScript source files")
	}

	tmpDir, err := os.MkdirTemp("", "fizzra-jscpd-*")
	if err != nil {
		return nil, fmt.Errorf("create jscpd temp dir: %w", err)
	}
	defer func(path string) {
		// 删不掉只是留个临时目录，不影响本次分析的结果
		if err := os.RemoveAll(path); err != nil {
			actx.Log.Warn("remove jscpd temp dir", "path", path, "err", err)
		}
	}(tmpDir)

	includeTests := !actx.IgnoreTests && actx.OptionBool(a.Name(), "includeTests", false)
	args := jscpdArgs(invocation.args, tmpDir, includeTests)

	_, runErr := actx.Runner.Run(actx.Context, actx.ProjectPath, invocation.name, args...)
	if runErr != nil && IsTimeout(runErr) {
		return nil, runErr
	}

	reportPath := filepath.Join(tmpDir, "jscpd-report.json")
	data, readErr := os.ReadFile(reportPath)
	if readErr != nil {
		if runErr != nil {
			return nil, fmt.Errorf("jscpd failed: %w", runErr)
		}
		// 没有生成报告且退出码为 0，视作无克隆发现
		return nil, nil
	}

	var report jscpdReport
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("parse jscpd output: %w", err)
	}

	return parseJscpdReport(report, actx, a.Name()), nil
}

func parseJscpdReport(report jscpdReport, actx *Context, analyzerName string) []Issue {
	projectPath := ""
	var snippets *SnippetReader
	if actx != nil {
		projectPath = actx.ProjectPath
		if actx.Files != nil {
			snippets = NewSnippetReader(actx.Files)
		}
	}

	issues := make([]Issue, 0, len(report.Duplicates))
	seen := map[string]bool{}

	for _, dup := range report.Duplicates {
		first := normalizeKnipPath(dup.FirstFile.Name, projectPath)
		second := normalizeKnipPath(dup.SecondFile.Name, projectPath)
		if first == "" || second == "" {
			continue
		}

		firstLine := dup.FirstFile.Start
		if firstLine == 0 {
			firstLine = dup.FirstFile.StartLoc.Line
		}
		secondLine := dup.SecondFile.Start
		if secondLine == 0 {
			secondLine = dup.SecondFile.StartLoc.Line
		}

		key := fmt.Sprintf("%s:%d|%s:%d|%d", first, firstLine, second, secondLine, dup.Lines)
		if seen[key] {
			continue
		}
		seen[key] = true

		severity := SeverityInfo
		if dup.Lines >= 30 {
			severity = SeverityWarning
		}

		code := firstFragmentLine(dup.Fragment)
		if code == "" && snippets != nil && firstLine > 0 {
			code = snippets.Line(first, firstLine)
		}

		issues = append(issues, Issue{
			Analyzer: analyzerName,
			Rule:     "jscpd/code-duplication",
			Severity: severity,
			Message: fmt.Sprintf("duplicated block (%d lines, %d tokens) also found at %s:%d-%d",
				dup.Lines, dup.Tokens, second, secondLine, dup.SecondFile.End),
			Advice: fmt.Sprintf("Extract the shared logic duplicated between %s:%d and %s:%d into a reusable helper or component.",
				first, firstLine, second, secondLine),
			File:   first,
			Line:   firstLine,
			Column: dup.FirstFile.StartLoc.Column,
			Code:   code,
			DocURL: "https://github.com/kucherenko/jscpd",
		})
	}
	return issues
}

func firstFragmentLine(fragment string) string {
	for _, line := range splitLines(fragment) {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
