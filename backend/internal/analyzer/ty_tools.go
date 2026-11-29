package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Python 静态类型检查，基于 Astral ty
//
// ty 是 Ruff 同厂（Astral）推出的 Rust 单文件 Python 类型检查器，对应 JS/TS 侧的 tsc：
// 零配置开箱即用，支持独立二进制（放进 tools/ 即可）以及 `pip install ty`。
// 使用 `--output-format gitlab` 输出结构化 GitLab Code Quality JSON，包含规则码、位置、严重级别与描述。

// TyAnalyzer 运行 ty 对 Python 代码执行静态类型检查
type TyAnalyzer struct{ pythonOnly }

// NewTyAnalyzer 构造该分析器
func NewTyAnalyzer() Analyzer { return &TyAnalyzer{} }

func (a *TyAnalyzer) Name() string { return "ty" }

func (a *TyAnalyzer) Description() string {
	return "Runs Astral ty: fast static type checking for Python covering unresolved imports, invalid argument types, attribute errors and unreachable branches."
}

func (a *TyAnalyzer) Category() string   { return "correctness" }
func (a *TyAnalyzer) Requires() []string { return []string{"ty"} }

// InstallHint 给出可直接复制的安装命令，GitHub Releases 渠道与分步说明在前端 toolHints 词条里
func (a *TyAnalyzer) InstallHint() string {
	return "pip install ty"
}

// tyGitLabDiagnostic 对应 `ty check --output-format gitlab` 输出数组中的一条诊断
type tyGitLabDiagnostic struct {
	CheckName   string `json:"check_name"`
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Fingerprint string `json:"fingerprint"`
	Location    struct {
		Path  string `json:"path"`
		Lines struct {
			Begin int `json:"begin"`
		} `json:"lines"`
		Positions struct {
			Begin struct {
				Line   int `json:"line"`
				Column int `json:"column"`
			} `json:"begin"`
			End struct {
				Line   int `json:"line"`
				Column int `json:"column"`
			} `json:"end"`
		} `json:"positions"`
	} `json:"location"`
}

// pythonToolInvocation 描述如何调用可能作为独立二进制或 Python 模块安装的工具
type pythonToolInvocation struct {
	name     string
	args     []string
	viaPyMod bool
}

// pythonModuleCommandIn 优先通过 ResolveTool 找独立二进制，未找到时回退到 python -m <module>
func pythonModuleCommandIn(actx *Context, binName, module string) (pythonToolInvocation, error) {
	if path, err := ResolveTool(actx, binName, binName+".exe"); err == nil {
		return pythonToolInvocation{name: path}, nil
	}
	if actx != nil && actx.Runner != nil {
		for _, py := range []string{"python", "python3"} {
			if path, err := actx.Runner.LookPath(py); err == nil {
				return pythonToolInvocation{
					name:     path,
					args:     []string{"-m", module},
					viaPyMod: true,
				}, nil
			}
		}
	}
	return pythonToolInvocation{}, ErrToolUnavailable(binName)
}

func isPythonModuleMissing(out []byte, module string) bool {
	lower := strings.ToLower(string(out))
	return strings.Contains(lower, "no module named "+strings.ToLower(module)) ||
		strings.Contains(lower, "no module named '"+strings.ToLower(module)+"'")
}

func tyArgs(base []string) []string {
	args := make([]string, 0, len(base)+4)
	args = append(args, base...)
	return append(args, "check", "--output-format", "gitlab", ".")
}

func hasPythonFiles(actx *Context) bool {
	if actx == nil || actx.Files == nil {
		return false
	}
	for _, fi := range actx.Files.All() {
		ext := strings.ToLower(filepath.Ext(fi.Rel))
		if ext == ".py" || ext == ".pyi" {
			return true
		}
	}
	return false
}

func (a *TyAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	inv, err := pythonModuleCommandIn(actx, "ty", "ty")
	if err != nil {
		return nil, err
	}

	if !hasPythonFiles(actx) {
		return nil, ErrNothingToCheck("no Python files (.py / .pyi) found in repository")
	}

	args := tyArgs(inv.args)
	out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, inv.name, args...)
	if err != nil {
		if IsTimeout(err) {
			return nil, err
		}
		if inv.viaPyMod && isPythonModuleMissing(out, "ty") {
			return nil, ErrToolUnavailable("ty")
		}
		var exit *ExitError
		// ty 退出码 1 表示发现类型诊断；2/101 表示配置或内部错误
		if !errors.As(err, &exit) || jsonArrayPayload(out) == nil {
			return nil, fmt.Errorf("ty failed: %w", err)
		}
		actx.Log.Debug("ty exited non-zero with diagnostics", "err", err)
	}

	payload := jsonArrayPayload(out)
	if payload == nil {
		return nil, nil
	}

	var diags []tyGitLabDiagnostic
	if err := json.Unmarshal(payload, &diags); err != nil {
		return nil, fmt.Errorf("parse ty output: %w", err)
	}

	return parseTyDiagnostics(diags, actx.ProjectPath, a.Name(), NewSnippetReader(actx.Files)), nil
}

func parseTyDiagnostics(diags []tyGitLabDiagnostic, projectPath, analyzerName string, snippets *SnippetReader) []Issue {
	issues := make([]Issue, 0, len(diags))
	for _, d := range diags {
		rel := relToProject(d.Location.Path, projectPath)
		if rel == "" {
			rel = filepath.ToSlash(strings.TrimSpace(d.Location.Path))
		}
		line := d.Location.Positions.Begin.Line
		if line <= 0 {
			line = d.Location.Lines.Begin
		}
		col := d.Location.Positions.Begin.Column
		rule := strings.TrimSpace(d.CheckName)
		if rule == "" {
			rule = "ty"
		}
		docURL := ""
		if d.CheckName != "" {
			docURL = "https://docs.astral.sh/ty/rules/#" + strings.TrimSpace(d.CheckName)
		}
		code := ""
		if snippets != nil && rel != "" && line > 0 {
			code = snippets.Line(rel, line)
		}
		issues = append(issues, Issue{
			Analyzer: analyzerName,
			Rule:     rule,
			Severity: mapTySeverity(d.Severity),
			Message:  strings.TrimSpace(d.Description),
			File:     rel,
			Line:     line,
			Column:   col,
			Code:     code,
			DocURL:   docURL,
		})
	}
	return issues
}

func mapTySeverity(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "blocker", "critical", "major":
		return SeverityError
	case "minor":
		return SeverityWarning
	case "info":
		return SeverityInfo
	default:
		return SeverityError
	}
}
