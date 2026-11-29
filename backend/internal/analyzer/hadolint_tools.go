package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// 跨语言 Dockerfile 静态分析，基于 Hadolint
//
// 不实现 LanguageScoped，因此适用于全部语言仓库。
// 仅在项目文件集中实际存在 Dockerfile* / *.dockerfile 文件时才运行，否则直接跳过。
// Hadolint 内置了 ShellCheck 对 RUN 指令的检查，因此同时处理 DL* 与 SC* 两类规则链接。

const hadolintBatchSize = 50

// HadolintAnalyzer 运行 hadolint 检查 Dockerfile 安全与最佳实践
type HadolintAnalyzer struct{}

// NewHadolintAnalyzer 构造该分析器
func NewHadolintAnalyzer() Analyzer { return &HadolintAnalyzer{} }

func (a *HadolintAnalyzer) Name() string { return "hadolint" }

func (a *HadolintAnalyzer) Description() string {
	return "Runs Hadolint against Dockerfile files to catch image security hazards, unpinned versions, cache-busting layers and RUN shell issues."
}

func (a *HadolintAnalyzer) Category() string   { return "lint" }
func (a *HadolintAnalyzer) Requires() []string { return []string{"hadolint"} }

func (a *HadolintAnalyzer) InstallHint() string {
	return "https://github.com/hadolint/hadolint/releases"
}

// ProbeCommands 同时兼容重命名后的 hadolint 与 GitHub Releases 原始 Windows 文件名
func (a *HadolintAnalyzer) ProbeCommands() [][]string {
	return [][]string{{"hadolint"}, {"hadolint-windows-x86_64"}}
}

// hadolintFinding 对应 `hadolint --format json` 输出数组中的一条记录
type hadolintFinding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Level   string `json:"level"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func hadolintArgs(files []string) []string {
	args := make([]string, 0, len(files)+4)
	args = append(args, "--format", "json", "--no-fail", "--")
	return append(args, files...)
}

func (a *HadolintAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	bin, err := ResolveTool(actx, "hadolint", "hadolint.exe", "hadolint-windows-x86_64.exe")
	if err != nil {
		return nil, ErrToolUnavailable("hadolint")
	}

	files := collectDockerfiles(actx)
	if len(files) == 0 {
		return nil, ErrNothingToCheck("no Dockerfile found in repository")
	}

	snippets := NewSnippetReader(actx.Files)
	var issues []Issue

	for start := 0; start < len(files); start += hadolintBatchSize {
		end := min(start+hadolintBatchSize, len(files))
		args := hadolintArgs(files[start:end])

		out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, bin, args...)
		if err != nil {
			if IsTimeout(err) {
				return nil, err
			}
			var exit *ExitError
			if !errors.As(err, &exit) || jsonArrayPayload(out) == nil {
				return nil, fmt.Errorf("hadolint failed: %w", err)
			}
			actx.Log.Debug("hadolint exited non-zero with findings", "err", err)
		}

		payload := jsonArrayPayload(out)
		if payload == nil {
			continue
		}

		var findings []hadolintFinding
		if err := json.Unmarshal(payload, &findings); err != nil {
			return nil, fmt.Errorf("parse hadolint output: %w", err)
		}
		issues = append(issues, parseHadolintFindings(findings, actx.ProjectPath, a.Name(), snippets)...)
	}

	return issues, nil
}

// isDockerfileName 判断文件名是否为常见 Dockerfile 命名
func isDockerfileName(base string) bool {
	lower := strings.ToLower(strings.TrimSpace(base))
	if lower == "" {
		return false
	}
	return lower == "dockerfile" ||
		strings.HasPrefix(lower, "dockerfile.") ||
		strings.HasSuffix(lower, ".dockerfile")
}

func collectDockerfiles(actx *Context) []string {
	if actx == nil || actx.Files == nil {
		return nil
	}
	var out []string
	for _, fi := range actx.Files.All() {
		if isDockerfileName(filepath.Base(fi.Rel)) {
			out = append(out, filepath.ToSlash(fi.Rel))
		}
	}
	slices.Sort(out)
	return out
}

func parseHadolintFindings(findings []hadolintFinding, projectPath, analyzerName string, snippets *SnippetReader) []Issue {
	issues := make([]Issue, 0, len(findings))
	for _, f := range findings {
		rel := relToProject(f.File, projectPath)
		if rel == "" {
			rel = filepath.ToSlash(strings.TrimSpace(f.File))
		}
		rule := strings.TrimSpace(f.Code)
		if rule == "" {
			rule = "hadolint"
		}
		code := ""
		if snippets != nil && rel != "" && f.Line > 0 {
			code = snippets.Line(rel, f.Line)
		}
		issues = append(issues, Issue{
			Analyzer: analyzerName,
			Rule:     rule,
			Severity: mapHadolintSeverity(f.Level),
			Message:  strings.TrimSpace(f.Message),
			File:     rel,
			Line:     f.Line,
			Column:   f.Column,
			Code:     code,
			DocURL:   hadolintDocURL(rule),
		})
	}
	return issues
}

func mapHadolintSeverity(level string) string {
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

func hadolintDocURL(code string) string {
	upper := strings.ToUpper(strings.TrimSpace(code))
	switch {
	case strings.HasPrefix(upper, "DL"):
		return "https://github.com/hadolint/hadolint/wiki/" + upper
	case strings.HasPrefix(upper, "SC"):
		return "https://www.shellcheck.net/wiki/" + upper
	default:
		return ""
	}
}
