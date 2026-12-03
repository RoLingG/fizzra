package analyzer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
)

// 跨语言硬编码凭据与密钥扫描，基于 Gitleaks v8
//
// 不实现 LanguageScoped，适用于全部语言（包括 JS/TS、Python、Rust、Go、Java 等）。
// 使用 `gitleaks dir` 扫描工作目录而不是 git 历史：
//
//   - 与 Fizzra 审查当前源码快照的定位一致，不依赖 .git 目录也能在压缩包或 CI 检出里运行
//   - 默认启用 `--redact`，防止把真实 API Key、私钥或 Token 明文写入 SQLite 或导出进 CI 报告

// GitleaksAnalyzer 运行 gitleaks 扫描工作区中的硬编码凭据与密钥
type GitleaksAnalyzer struct{}

// NewGitleaksAnalyzer 构造该分析器
func NewGitleaksAnalyzer() Analyzer { return &GitleaksAnalyzer{} }

func (a *GitleaksAnalyzer) Name() string { return "gitleaks" }

func (a *GitleaksAnalyzer) Description() string {
	return "Runs gitleaks across the workspace to detect hardcoded API keys, tokens, passwords and private keys using rules and entropy checks."
}

func (a *GitleaksAnalyzer) Category() string   { return "security" }
func (a *GitleaksAnalyzer) Requires() []string { return []string{"gitleaks"} }

func (a *GitleaksAnalyzer) InstallHint() string {
	return "https://github.com/gitleaks/gitleaks/releases"
}

// Options 暴露脱敏开关，默认开启，避免把真实密钥存进数据库或报告
func (a *GitleaksAnalyzer) Options() []DescriptorOption {
	return []DescriptorOption{
		{
			Key:     "redact",
			Default: true,
			Description: "Pass --redact to gitleaks so matched secret values are masked before saving to the database or exporting reports. " +
				"On by default for safety; turn off only when you need raw matched tokens locally.",
		},
	}
}

// gitleaksFinding 对应 `gitleaks dir --report-format json --report-path -` 输出数组中的一条记录
type gitleaksFinding struct {
	RuleID      string   `json:"RuleID"`
	Description string   `json:"Description"`
	StartLine   int      `json:"StartLine"`
	EndLine     int      `json:"EndLine"`
	StartColumn int      `json:"StartColumn"`
	EndColumn   int      `json:"EndColumn"`
	Match       string   `json:"Match"`
	Secret      string   `json:"Secret"`
	File        string   `json:"File"`
	Entropy     float64  `json:"Entropy"`
	Tags        []string `json:"Tags"`
	Fingerprint string   `json:"Fingerprint"`
}

func gitleaksArgs(redact bool) []string {
	args := []string{
		"dir", ".",
		"--no-banner",
		"--report-format", "json",
		"--report-path", "-",
	}
	if redact {
		args = append(args, "--redact")
	}
	return args
}

func (a *GitleaksAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	bin, err := ResolveTool(actx, "gitleaks", "gitleaks.exe")
	if err != nil {
		return nil, ErrToolUnavailable("gitleaks")
	}

	redact := actx.OptionBool(a.Name(), "redact", true)
	args := gitleaksArgs(redact)

	out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, bin, args...)
	if err != nil {
		if IsTimeout(err) {
			return nil, err
		}
		var exit *ExitError
		if !errors.As(err, &exit) || jsonArrayPayload(out) == nil {
			return nil, fmt.Errorf("gitleaks failed: %w", err)
		}
		// gitleaks 发现凭据时退出码为 1，属于预期行为
		actx.Log.Debug("gitleaks exited non-zero with findings", "err", err)
	}

	payload := jsonArrayPayload(out)
	if payload == nil {
		return nil, nil
	}

	var findings []gitleaksFinding
	if err := json.Unmarshal(payload, &findings); err != nil {
		return nil, fmt.Errorf("parse gitleaks output: %w", err)
	}

	return parseGitleaksFindings(findings, actx.ProjectPath, a.Name(), redact, actx.Files), nil
}

func parseGitleaksFindings(findings []gitleaksFinding, projectPath, analyzerName string, redact bool, files *FileSet) []Issue {
	issues := make([]Issue, 0, len(findings))
	for _, f := range findings {
		rel := relToProject(f.File, projectPath)
		if rel == "" {
			rel = strings.ReplaceAll(strings.TrimSpace(f.File), "\\", "/")
		}
		if (files != nil && files.IsIgnored(rel)) || shouldSkipGitleaksPath(rel) {
			continue
		}

		msg := strings.TrimSpace(f.Description)
		if msg == "" {
			msg = fmt.Sprintf("potential secret detected (%s)", f.RuleID)
		}

		// 开启 redact 时绝不从源码文件回读未脱敏原行，直接使用 Gitleaks 已脱敏的 Match
		code := strings.TrimSpace(f.Match)
		if redact && code == "" {
			code = "REDACTED"
		}

		issues = append(issues, Issue{
			Analyzer: analyzerName,
			Rule:     f.RuleID,
			Severity: mapGitleaksSeverity(f.RuleID),
			Message:  msg,
			Advice:   "Revoke or rotate the exposed credential immediately, move it to environment variables or a secret manager, and keep sensitive files in .gitignore.",
			File:     rel,
			Line:     f.StartLine,
			Column:   f.StartColumn,
			Code:     code,
			DocURL:   "https://github.com/gitleaks/gitleaks",
		})
	}
	return issues
}

// gitleaksSkipExts 绝不应被当作源码密钥扫描的二进制、归档与媒体后缀
var gitleaksSkipExts = map[string]bool{
	".phar": true, ".exe": true, ".dll": true, ".so": true, ".dylib": true,
	".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".bz2": true,
	".xz": true, ".7z": true, ".rar": true, ".jar": true, ".war": true,
	".ear": true, ".class": true, ".pyc": true, ".pyo": true, ".wasm": true,
	".pdf": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".bmp": true, ".ico": true, ".webp": true, ".woff": true, ".woff2": true,
	".ttf": true, ".eot": true, ".otf": true, ".db": true, ".sqlite": true,
	".sqlite3": true, ".pdb": true, ".a": true, ".o": true, ".lib": true,
}

// shouldSkipGitleaksPath 兜底跳过默认构建/工具目录及二进制归档文件，即使未传 FileSet 也能过滤
func shouldSkipGitleaksPath(rel string) bool {
	norm, isDir := normalizeRelPath(rel)
	if norm == "" {
		return false
	}
	if hasDefaultSkipDir(strings.ToLower(norm), isDir) {
		return true
	}
	ext := strings.ToLower(path.Ext(norm))
	return gitleaksSkipExts[ext]
}

// mapGitleaksSeverity 将高置信度云平台凭据和私钥归为 critical，其余密钥归为 error
func mapGitleaksSeverity(ruleID string) string {
	lower := strings.ToLower(ruleID)
	switch {
	case strings.Contains(lower, "private-key"),
		strings.Contains(lower, "aws-"),
		strings.Contains(lower, "gcp-"),
		strings.Contains(lower, "azure-"),
		strings.Contains(lower, "github-pat"),
		strings.Contains(lower, "github-fine-grained"),
		strings.Contains(lower, "gitlab-pat"),
		strings.Contains(lower, "stripe-"),
		strings.Contains(lower, "openai-"),
		strings.Contains(lower, "anthropic-"),
		strings.Contains(lower, "jwt"):
		return SeverityCritical
	default:
		return SeverityError
	}
}

// jsonArrayPayload 从可能带前置日志或尾随汇总的输出中提取完整的顶层 JSON 数组 `[...]`
func jsonArrayPayload(out []byte) []byte {
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 {
		return nil
	}

	start := bytes.IndexByte(trimmed, '[')
	if start < 0 {
		return nil
	}

	depth := 0
	inString := false
	escaped := false

	for i := start; i < len(trimmed); i++ {
		c := trimmed[i]
		if escaped {
			escaped = false
			continue
		}
		if inString {
			switch c {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return trimmed[start : i+1]
			}
		}
	}
	return nil
}
