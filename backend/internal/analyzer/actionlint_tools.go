package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// 跨语言 GitHub Actions 工作流静态分析，基于 actionlint
//
// 不实现 LanguageScoped，因此适用于全部语言仓库。
// 仅在仓库存在 .github/workflows/*.yml 或 *.yaml 时运行，否则返回 ErrNothingToCheck。

// ActionlintAnalyzer 运行 actionlint 检查 GitHub Actions 工作流语法、表达式与安全隐患
type ActionlintAnalyzer struct{}

// NewActionlintAnalyzer 构造该分析器
func NewActionlintAnalyzer() Analyzer { return &ActionlintAnalyzer{} }

func (a *ActionlintAnalyzer) Name() string { return "actionlint" }

func (a *ActionlintAnalyzer) Description() string {
	return "Runs actionlint against .github/workflows/*.yml files to catch GitHub Actions syntax errors, invalid expressions, runner typos and script injection hazards."
}

func (a *ActionlintAnalyzer) Category() string   { return "lint" }
func (a *ActionlintAnalyzer) Requires() []string { return []string{"actionlint"} }

func (a *ActionlintAnalyzer) InstallHint() string {
	return "https://github.com/rhysd/actionlint/releases\n" +
		"      go install github.com/rhysd/actionlint/cmd/actionlint@latest"
}

// actionlintFinding 对应 `actionlint -format '{{json .}}'` 输出数组中的一条记录
type actionlintFinding struct {
	Message   string `json:"message"`
	Filepath  string `json:"filepath"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndColumn int    `json:"end_column"`
	Kind      string `json:"kind"`
	Snippet   string `json:"snippet"`
}

func actionlintArgs(files []string) []string {
	args := make([]string, 0, len(files)+3)
	args = append(args, "-format", "{{json .}}", "--")
	return append(args, files...)
}

func (a *ActionlintAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	bin, err := ResolveTool(actx, "actionlint", "actionlint.exe")
	if err != nil {
		return nil, ErrToolUnavailable("actionlint")
	}

	files := collectGitHubWorkflowFiles(actx)
	if len(files) == 0 {
		return nil, ErrNothingToCheck("no GitHub Actions workflows found under .github/workflows/")
	}

	args := actionlintArgs(files)
	out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, bin, args...)
	if err != nil {
		if IsTimeout(err) {
			return nil, err
		}
		var exit *ExitError
		// actionlint 退出码 1 表示发现工作流问题；2/3 为命令行或 IO 失败
		if !errors.As(err, &exit) || jsonArrayPayload(out) == nil {
			return nil, fmt.Errorf("actionlint failed: %w", err)
		}
		actx.Log.Debug("actionlint exited non-zero with findings", "err", err)
	}

	payload := jsonArrayPayload(out)
	if payload == nil {
		return nil, nil
	}

	var findings []actionlintFinding
	if err := json.Unmarshal(payload, &findings); err != nil {
		return nil, fmt.Errorf("parse actionlint output: %w", err)
	}

	return parseActionlintFindings(findings, actx.ProjectPath, a.Name(), NewSnippetReader(actx.Files)), nil
}

// isGitHubWorkflowFile 判断相对路径是否为 .github/workflows/ 直接子级 YAML 文件
func isGitHubWorkflowFile(rel string) bool {
	slash := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(rel)), "./")
	lower := strings.ToLower(slash)
	const prefix = ".github/workflows/"
	if !strings.HasPrefix(lower, prefix) {
		return false
	}
	rest := lower[len(prefix):]
	if rest == "" || strings.Contains(rest, "/") {
		return false
	}
	return strings.HasSuffix(rest, ".yml") || strings.HasSuffix(rest, ".yaml")
}

func collectGitHubWorkflowFiles(actx *Context) []string {
	if actx == nil || actx.Files == nil {
		return nil
	}
	var out []string
	for _, fi := range actx.Files.All() {
		if isGitHubWorkflowFile(fi.Rel) {
			out = append(out, filepath.ToSlash(fi.Rel))
		}
	}
	slices.Sort(out)
	return out
}

func parseActionlintFindings(findings []actionlintFinding, projectPath, analyzerName string, snippets *SnippetReader) []Issue {
	issues := make([]Issue, 0, len(findings))
	for _, f := range findings {
		rel := relToProject(f.Filepath, projectPath)
		if rel == "" {
			rel = filepath.ToSlash(strings.TrimSpace(f.Filepath))
		}
		kind := strings.TrimSpace(f.Kind)
		rule := "actionlint"
		if kind != "" {
			rule = "actionlint/" + kind
		}
		code := ""
		if snippets != nil && rel != "" && f.Line > 0 {
			code = snippets.Line(rel, f.Line)
		}
		issues = append(issues, Issue{
			Analyzer: analyzerName,
			Rule:     rule,
			Severity: mapActionlintSeverity(kind),
			Message:  strings.TrimSpace(f.Message),
			File:     rel,
			Line:     f.Line,
			Column:   f.Column,
			Code:     code,
			DocURL:   "https://github.com/rhysd/actionlint/blob/main/docs/checks.md",
		})
	}
	return issues
}

func mapActionlintSeverity(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "syntax-check", "expression", "action", "credentials", "runner-label", "workflow-call", "matrix", "events", "job-needs", "id":
		return SeverityError
	default:
		return SeverityWarning
	}
}
