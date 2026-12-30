package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Python 专项安全静态分析（SAST），基于 PyCQA Bandit
//
// 对应 Go 侧的 gosec，为 Python 安全问题提供完整 CWE 编号与置信度评级，
// 并补充 ruff S 规则未涵盖的检查（如绑定全网卡 B104、不安全 tarfile 解压 B202、
// urllib URL 打开 B310、危险模块导入 B403-B415、paramiko 等）。
// 与 ruff S 规则重叠的常见规则已在 registry.go 的 ruleFamilies 中做了跨分析器去重。

// BanditAnalyzer 运行 bandit 扫描 Python 安全漏洞
type BanditAnalyzer struct{ pythonOnly }

// NewBanditAnalyzer 构造该分析器
func NewBanditAnalyzer() Analyzer { return &BanditAnalyzer{} }

func (a *BanditAnalyzer) Name() string { return "bandit" }

func (a *BanditAnalyzer) Description() string {
	return "Runs PyCQA Bandit against Python code: injection, unsafe deserialization, weak crypto, risky subprocess/network calls and CWE-tagged security checks."
}

func (a *BanditAnalyzer) Category() string   { return "security" }
func (a *BanditAnalyzer) Requires() []string { return []string{"bandit"} }

func (a *BanditAnalyzer) InstallHint() string {
	return "pip install bandit"
}

// Options 暴露测试文件扫描开关，默认排除测试目录，避免 assert 与测试夹具凭据刷屏
func (a *BanditAnalyzer) Options() []DescriptorOption {
	return []DescriptorOption{
		{
			Key:     "includeTests",
			Default: false,
			Description: "Also scan Python test directories and test_*.py files. " +
				"Off by default because test suites routinely use assert statements and dummy credentials.",
		},
	}
}

// banditReport 对应 `bandit -r . -f json -q -o <file>` 的输出
type banditReport struct {
	Results []banditResult `json:"results"`
	Errors  []struct {
		Filename string `json:"filename"`
		Reason   string `json:"reason"`
	} `json:"errors"`
}

type banditResult struct {
	Filename        string `json:"filename"`
	LineNumber      int    `json:"line_number"`
	ColOffset       int    `json:"col_offset"`
	EndColOffset    int    `json:"end_col_offset"`
	IssueSeverity   string `json:"issue_severity"`
	IssueConfidence string `json:"issue_confidence"`
	IssueText       string `json:"issue_text"`
	TestID          string `json:"test_id"`
	TestName        string `json:"test_name"`
	MoreInfo        string `json:"more_info"`
	IssueCWE        struct {
		ID   int    `json:"id"`
		Link string `json:"link"`
	} `json:"issue_cwe"`
}

// criticalBanditRules 标出远程代码执行、注入、反序列化等高危规则，与 ruff 和 gosec 保持同一评级标准
var criticalBanditRules = map[string]bool{
	"B102": true, // exec_used
	"B201": true, // flask_debug_true
	"B202": true, // tarfile_unsafe_members
	"B301": true, // pickle
	"B302": true, // marshal
	"B307": true, // eval
	"B501": true, // request_with_no_cert_validation
	"B506": true, // yaml_load
	"B602": true, // subprocess_popen_with_shell_equals_true
	"B605": true, // start_process_with_a_shell
	"B608": true, // hardcoded_sql_expressions
	"B609": true, // linux_commands_wildcard_injection
	"B610": true, // django_extra_used
	"B611": true, // django_rawsql_used
	"B701": true, // jinja2_autoescape_false
	"B702": true, // use_of_mako_templates
	"B703": true, // django_mark_safe
}

func banditExcludes(includeTests bool) string {
	dirs := []string{".git", ".venv", "venv", "env", "node_modules", "__pycache__", "build", "dist", ".tox", ".mypy_cache", ".ruff_cache"}
	if !includeTests {
		dirs = append(dirs, "tests", "test", "test_*.py", "*_test.py")
	}
	return strings.Join(dirs, ",")
}

func banditArgs(base []string, outputFile string, includeTests bool) []string {
	args := make([]string, 0, len(base)+9)
	args = append(args, base...)
	args = append(args,
		"-r", ".",
		"-f", "json",
		"-q",
		"-o", outputFile,
		"-x", banditExcludes(includeTests),
	)
	return args
}

func (a *BanditAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	inv, err := pythonModuleCommandIn(actx, "bandit", "bandit")
	if err != nil {
		return nil, err
	}

	if !hasPythonFiles(actx) {
		return nil, ErrNothingToCheck("no Python files found in repository")
	}

	tmpDir, err := os.MkdirTemp("", "fizzra-bandit-*")
	if err != nil {
		return nil, fmt.Errorf("create bandit temp dir: %w", err)
	}
	defer func(path string) {
		// 删不掉只是留个临时目录，不影响本次分析的结果
		if err := os.RemoveAll(path); err != nil {
			actx.Log.Warn("remove bandit temp dir", "path", path, "err", err)
		}
	}(tmpDir)

	reportPath := filepath.Join(tmpDir, "bandit-report.json")
	includeTests := !actx.IgnoreTests && actx.OptionBool(a.Name(), "includeTests", false)
	args := banditArgs(inv.args, reportPath, includeTests)

	out, runErr := actx.Runner.Run(actx.Context, actx.ProjectPath, inv.name, args...)
	if runErr != nil {
		if IsTimeout(runErr) {
			return nil, runErr
		}
		if inv.viaPyMod && isPythonModuleMissing(out, "bandit") {
			return nil, ErrToolUnavailable("bandit")
		}
		// bandit 退出码 1 表示发现安全问题，报告文件已产出时继续解析
		if _, ok := errors.AsType[*ExitError](runErr); !ok {
			return nil, fmt.Errorf("bandit failed: %w", runErr)
		}
		actx.Log.Debug("bandit exited non-zero", "err", runErr)
	}

	data, readErr := readFileInDir(tmpDir, "bandit-report.json")
	if readErr != nil {
		if runErr != nil {
			return nil, fmt.Errorf("bandit failed: %w", runErr)
		}
		return nil, fmt.Errorf("read bandit report: %w", readErr)
	}

	payload := jsonPayload(data)
	if payload == nil {
		if runErr != nil {
			return nil, fmt.Errorf("bandit produced no JSON report: %w", runErr)
		}
		return nil, nil
	}

	var report banditReport
	if err := json.Unmarshal(payload, &report); err != nil {
		return nil, fmt.Errorf("parse bandit output: %w", err)
	}

	for _, e := range report.Errors {
		if strings.TrimSpace(e.Reason) != "" {
			actx.Log.Debug("bandit skipped file", "file", e.Filename, "reason", e.Reason)
		}
	}

	return parseBanditReport(report, actx.ProjectPath, a.Name(), NewSnippetReader(actx.Files)), nil
}

func parseBanditReport(report banditReport, projectPath, analyzerName string, snippets *SnippetReader) []Issue {
	issues := make([]Issue, 0, len(report.Results))
	for _, r := range report.Results {
		rel := relToProject(r.Filename, projectPath)
		if rel == "" {
			rel = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(r.Filename)), "./")
		}
		rule := strings.ToUpper(strings.TrimSpace(r.TestID))
		if rule == "" {
			rule = strings.TrimSpace(r.TestName)
		}
		if rule == "" {
			rule = "bandit"
		}

		// Bandit 的 col_offset 为 0-based，统一转成 1-based 列号
		col := 0
		if r.ColOffset >= 0 && r.LineNumber > 0 {
			col = r.ColOffset + 1
		}
		code := ""
		if snippets != nil && rel != "" && r.LineNumber > 0 {
			code = snippets.Line(rel, r.LineNumber)
		}
		docURL := strings.TrimSpace(r.MoreInfo)
		if docURL == "" {
			docURL = strings.TrimSpace(r.IssueCWE.Link)
		}

		issues = append(issues, Issue{
			Analyzer: analyzerName,
			Rule:     rule,
			Severity: mapBanditSeverity(r.IssueSeverity, rule),
			Message:  strings.TrimSpace(r.IssueText),
			Advice:   banditAdvice(rule, r.IssueCWE.ID, r.IssueConfidence),
			File:     rel,
			Line:     r.LineNumber,
			Column:   col,
			Code:     code,
			DocURL:   docURL,
		})
	}
	return issues
}

func mapBanditSeverity(sev, ruleID string) string {
	upperRule := strings.ToUpper(strings.TrimSpace(ruleID))
	switch strings.ToUpper(strings.TrimSpace(sev)) {
	case "HIGH":
		if criticalBanditRules[upperRule] {
			return SeverityCritical
		}
		return SeverityError
	case "MEDIUM":
		if criticalBanditRules[upperRule] {
			return SeverityError
		}
		return SeverityWarning
	case "LOW":
		return SeverityInfo
	default:
		return SeverityWarning
	}
}

func banditAdvice(ruleID string, cweID int, confidence string) string {
	// 复用 ruff 针对相同规则族（B* 对应 S*）的建议
	var parts []string
	if strings.HasPrefix(ruleID, "B") {
		if tip := adviceForRuff("S" + ruleID[1:]); tip != "" {
			parts = append(parts, tip)
		}
	}
	var meta []string
	if cweID > 0 {
		meta = append(meta, fmt.Sprintf("CWE-%d", cweID))
	}
	if conf := strings.ToUpper(strings.TrimSpace(confidence)); conf != "" {
		meta = append(meta, "confidence: "+conf)
	}
	if len(meta) > 0 {
		parts = append(parts, "Bandit classification: "+strings.Join(meta, ", ")+".")
	}
	return strings.Join(parts, " ")
}
