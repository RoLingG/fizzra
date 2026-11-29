package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// 跨语言 Shell 脚本静态分析，基于 ShellCheck
//
// 不实现 LanguageScoped，因此适用于全部语言仓库（构建脚本、发布脚本、CI 辅助脚本等）。
// 仅在项目文件集中实际存在 .sh / .bash / .ksh 文件时才调用，否则直接返回 ErrNothingToCheck。

const shellcheckBatchSize = 50

// ShellcheckAnalyzer 运行 shellcheck 检查 Shell 脚本缺陷与注入风险
type ShellcheckAnalyzer struct{}

// NewShellcheckAnalyzer 构造该分析器
func NewShellcheckAnalyzer() Analyzer { return &ShellcheckAnalyzer{} }

func (a *ShellcheckAnalyzer) Name() string { return "shellcheck" }

func (a *ShellcheckAnalyzer) Description() string {
	return "Runs ShellCheck against .sh, .bash and .ksh scripts to catch quoting bugs, command injection hazards, syntax pitfalls and portability issues."
}

func (a *ShellcheckAnalyzer) Category() string   { return "lint" }
func (a *ShellcheckAnalyzer) Requires() []string { return []string{"shellcheck"} }

func (a *ShellcheckAnalyzer) InstallHint() string {
	return "https://github.com/koalaman/shellcheck/releases"
}

// shellcheckReport 对应 `shellcheck --format=json1` 的输出结构
type shellcheckReport struct {
	Comments []shellcheckComment `json:"comments"`
}

type shellcheckComment struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	EndLine   int    `json:"endLine"`
	Column    int    `json:"column"`
	EndColumn int    `json:"endColumn"`
	Level     string `json:"level"`
	Code      int    `json:"code"`
	Message   string `json:"message"`
}

func shellcheckArgs(files []string) []string {
	args := make([]string, 0, len(files)+2)
	args = append(args, "--format=json1", "--")
	return append(args, files...)
}

func (a *ShellcheckAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	bin, err := ResolveTool(actx, "shellcheck", "shellcheck.exe")
	if err != nil {
		return nil, ErrToolUnavailable("shellcheck")
	}

	files := collectShellScriptFiles(actx)
	if len(files) == 0 {
		return nil, ErrNothingToCheck("no shell scripts (.sh, .bash, .ksh) found in repository")
	}

	snippets := NewSnippetReader(actx.Files)
	var issues []Issue

	for start := 0; start < len(files); start += shellcheckBatchSize {
		end := min(start+shellcheckBatchSize, len(files))
		args := shellcheckArgs(files[start:end])

		out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, bin, args...)
		if err != nil {
			if IsTimeout(err) {
				return nil, err
			}
			var exit *ExitError
			// ShellCheck 退出码 1 表示发现问题；2/3/4 为运行错误（若没有合法 JSON 则按失败处理）
			if !errors.As(err, &exit) || jsonPayload(out) == nil {
				return nil, fmt.Errorf("shellcheck failed: %w", err)
			}
			actx.Log.Debug("shellcheck exited non-zero with findings", "err", err)
		}

		payload := jsonPayload(out)
		if payload == nil {
			continue
		}

		var report shellcheckReport
		if err := json.Unmarshal(payload, &report); err != nil {
			return nil, fmt.Errorf("parse shellcheck output: %w", err)
		}
		issues = append(issues, parseShellcheckReport(report, actx.ProjectPath, a.Name(), snippets)...)
	}

	return issues, nil
}

// collectShellScriptFiles 从已索引的项目文件集中收集全部 Shell 脚本相对路径
func collectShellScriptFiles(actx *Context) []string {
	if actx == nil || actx.Files == nil {
		return nil
	}
	var out []string
	for _, fi := range actx.Files.All() {
		ext := strings.ToLower(filepath.Ext(fi.Rel))
		if ext == ".sh" || ext == ".bash" || ext == ".ksh" {
			out = append(out, filepath.ToSlash(fi.Rel))
		}
	}
	slices.Sort(out)
	return out
}

func parseShellcheckReport(report shellcheckReport, projectPath, analyzerName string, snippets *SnippetReader) []Issue {
	issues := make([]Issue, 0, len(report.Comments))
	for _, c := range report.Comments {
		rel := relToProject(c.File, projectPath)
		if rel == "" {
			rel = filepath.ToSlash(strings.TrimSpace(c.File))
		}
		rule := fmt.Sprintf("SC%d", c.Code)
		docURL := ""
		if c.Code > 0 {
			docURL = fmt.Sprintf("https://www.shellcheck.net/wiki/%s", rule)
		}
		code := ""
		if snippets != nil && rel != "" && c.Line > 0 {
			code = snippets.Line(rel, c.Line)
		}
		issues = append(issues, Issue{
			Analyzer: analyzerName,
			Rule:     rule,
			Severity: mapShellcheckSeverity(c.Level),
			Message:  strings.TrimSpace(c.Message),
			File:     rel,
			Line:     c.Line,
			Column:   c.Column,
			Code:     code,
			DocURL:   docURL,
		})
	}
	return issues
}

func mapShellcheckSeverity(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "error":
		return SeverityError
	case "warning":
		return SeverityWarning
	case "info", "style":
		return SeverityInfo
	default:
		return SeverityWarning
	}
}
