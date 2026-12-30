package analyzer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 跨语言基础设施即代码（IaC）安全配置审计，基于 Aqua Trivy 的 config 模式
//
// 不实现 LanguageScoped，适用于全部语言仓库。这里只启用 `trivy config` 检查
// Dockerfile、Docker Compose、Kubernetes YAML、Helm Chart、Terraform 和 Bicep
// 中的配置误配：
//
//   - 使用 Trivy 内嵌 Rego 规则库，配合 --skip-check-update、--skip-version-check 与 --disable-telemetry 可完全离线、零数据库下载运行
//   - 不重复 Trivy 的依赖漏洞（fs）或密钥（secret）扫描，与 osv-scanner、gitleaks 职责正交

// TrivyAnalyzer 运行 `trivy config` 检查 IaC 安全误配
type TrivyAnalyzer struct{}

// NewTrivyAnalyzer 构造该分析器
func NewTrivyAnalyzer() Analyzer { return &TrivyAnalyzer{} }

func (a *TrivyAnalyzer) Name() string { return "trivy" }

func (a *TrivyAnalyzer) Description() string {
	return "Runs Trivy in offline IaC config mode against Dockerfiles, Docker Compose, Kubernetes manifests, Helm charts and Terraform files to catch security misconfigurations."
}

func (a *TrivyAnalyzer) Category() string   { return "security" }
func (a *TrivyAnalyzer) Requires() []string { return []string{"trivy"} }

func (a *TrivyAnalyzer) InstallHint() string {
	return "https://github.com/aquasecurity/trivy/releases"
}

// Options 允许在已使用 hadolint 时关闭 Trivy 的 Dockerfile 规则，避免重复报告
func (a *TrivyAnalyzer) Options() []DescriptorOption {
	return []DescriptorOption{
		{
			Key:     "includeDockerfile",
			Default: true,
			Description: "Include Dockerfile misconfiguration findings from Trivy. " +
				"On by default; turn off if you already run Hadolint and want Trivy focused on Compose, Kubernetes and Terraform.",
		},
	}
}

// trivyConfigReport 对应 `trivy config --format json` 的输出
type trivyConfigReport struct {
	Results []trivyResult `json:"Results"`
}

type trivyResult struct {
	Target            string                `json:"Target"`
	Class             string                `json:"Class"`
	Type              string                `json:"Type"`
	Misconfigurations []trivyMisconfigEntry `json:"Misconfigurations"`
}

type trivyMisconfigEntry struct {
	ID            string `json:"ID"`
	AVDID         string `json:"AVDID"`
	Title         string `json:"Title"`
	Description   string `json:"Description"`
	Message       string `json:"Message"`
	Resolution    string `json:"Resolution"`
	Severity      string `json:"Severity"`
	Status        string `json:"Status"`
	PrimaryURL    string `json:"PrimaryURL"`
	CauseMetadata struct {
		Resource  string `json:"Resource"`
		StartLine int    `json:"StartLine"`
		EndLine   int    `json:"EndLine"`
	} `json:"CauseMetadata"`
}

func trivyConfigArgs(outputFile string) []string {
	return []string{
		"config",
		"--format", "json",
		"--output", outputFile,
		"--skip-check-update",
		"--skip-version-check",
		"--disable-telemetry",
		"--quiet",
		".",
	}
}

func (a *TrivyAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	bin, err := ResolveTool(actx, "trivy", "trivy.exe")
	if err != nil {
		return nil, ErrToolUnavailable("trivy")
	}

	includeDockerfile := actx.OptionBool(a.Name(), "includeDockerfile", true)
	if !hasIaCFiles(actx, includeDockerfile) {
		return nil, ErrNothingToCheck("no IaC manifests found (Dockerfile, Docker Compose, Kubernetes, Helm or Terraform)")
	}

	tmpDir, err := os.MkdirTemp("", "fizzra-trivy-*")
	if err != nil {
		return nil, fmt.Errorf("create trivy temp dir: %w", err)
	}
	defer func(path string) {
		// 删不掉只是留个临时目录，不影响本次分析的结果
		if err := os.RemoveAll(path); err != nil {
			actx.Log.Warn("remove trivy temp dir", "path", path, "err", err)
		}
	}(tmpDir)

	reportPath := filepath.Join(tmpDir, "trivy-config.json")
	args := trivyConfigArgs(reportPath)

	_, runErr := actx.Runner.Run(actx.Context, actx.ProjectPath, bin, args...)
	if runErr != nil {
		if IsTimeout(runErr) {
			return nil, runErr
		}
		if _, ok := errors.AsType[*ExitError](runErr); !ok {
			return nil, fmt.Errorf("trivy failed: %w", runErr)
		}
		actx.Log.Debug("trivy config exited non-zero", "err", runErr)
	}

	data, readErr := readFileInDir(tmpDir, "trivy-config.json")
	if readErr != nil {
		if runErr != nil {
			return nil, fmt.Errorf("trivy failed: %w", runErr)
		}
		return nil, fmt.Errorf("read trivy report: %w", readErr)
	}

	payload := jsonPayload(data)
	if payload == nil {
		if runErr != nil {
			return nil, fmt.Errorf("trivy produced no JSON report: %w", runErr)
		}
		return nil, nil
	}

	var report trivyConfigReport
	if err := json.Unmarshal(payload, &report); err != nil {
		return nil, fmt.Errorf("parse trivy output: %w", err)
	}

	return parseTrivyConfigReport(report, actx.ProjectPath, a.Name(), includeDockerfile, NewSnippetReader(actx.Files)), nil
}

// hasIaCFiles 检查项目文件集是否存在 Trivy config 能审计的 IaC 清单文件
func hasIaCFiles(actx *Context, includeDockerfile bool) bool {
	if actx == nil || actx.Files == nil {
		return false
	}
	for _, fi := range actx.Files.All() {
		base := strings.ToLower(filepath.Base(fi.Rel))
		ext := strings.ToLower(filepath.Ext(base))

		if includeDockerfile && isDockerfileName(base) {
			return true
		}
		switch ext {
		case ".tf", ".tfvars", ".bicep":
			return true
		}
		if base == "chart.yaml" ||
			strings.HasPrefix(base, "docker-compose") ||
			base == "compose.yml" || base == "compose.yaml" ||
			strings.HasPrefix(base, "compose.") && (ext == ".yml" || ext == ".yaml") {
			return true
		}
		// 识别 Kubernetes YAML，排除 .github/workflows/，通过文件头探测 apiVersion 与 kind
		if (ext == ".yml" || ext == ".yaml") && !isGitHubWorkflowFile(fi.Rel) {
			if looksLikeKubernetesManifest(fi.Abs) {
				return true
			}
		}
	}
	return false
}

// looksLikeKubernetesManifest 读取文件前 4KB，同时含 apiVersion: 与 kind: 时视为 Kubernetes 清单
func looksLikeKubernetesManifest(absPath string) bool {
	if absPath == "" {
		return false
	}
	f, err := openResolvedFile(absPath)
	if err != nil {
		return false
	}
	// 只读文件，关闭失败不影响已经读出的内容
	defer func() { _ = f.Close() }()

	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	if n <= 0 {
		return false
	}
	head := buf[:n]
	return bytes.Contains(head, []byte("apiVersion:")) && bytes.Contains(head, []byte("kind:"))
}

func parseTrivyConfigReport(report trivyConfigReport, projectPath, analyzerName string, includeDockerfile bool, snippets *SnippetReader) []Issue {
	var issues []Issue
	for _, res := range report.Results {
		if !includeDockerfile && strings.EqualFold(strings.TrimSpace(res.Type), "dockerfile") {
			continue
		}
		rel := relToProject(res.Target, projectPath)
		if rel == "" {
			rel = filepath.ToSlash(strings.TrimSpace(res.Target))
		}
		for _, m := range res.Misconfigurations {
			// 只上报未通过的规则，忽略 PASS 与 EXCEPTION
			status := strings.ToUpper(strings.TrimSpace(m.Status))
			if status != "" && status != "FAIL" {
				continue
			}
			rule := firstNonEmpty(strings.TrimSpace(m.AVDID), strings.TrimSpace(m.ID), "trivy")
			msg := strings.TrimSpace(firstNonEmpty(m.Message, m.Title, m.Description, rule))
			if title := strings.TrimSpace(m.Title); title != "" && msg != title && !strings.HasPrefix(msg, title) {
				msg = title + ": " + msg
			}
			line := m.CauseMetadata.StartLine
			code := ""
			if snippets != nil && rel != "" && line > 0 {
				code = snippets.Line(rel, line)
			}
			issues = append(issues, Issue{
				Analyzer: analyzerName,
				Rule:     rule,
				Severity: mapTrivySeverity(m.Severity),
				Message:  msg,
				Advice:   strings.TrimSpace(m.Resolution),
				File:     rel,
				Line:     line,
				Code:     code,
				DocURL:   strings.TrimSpace(m.PrimaryURL),
			})
		}
	}
	return issues
}

func mapTrivySeverity(sev string) string {
	switch strings.ToUpper(strings.TrimSpace(sev)) {
	case "CRITICAL":
		return SeverityCritical
	case "HIGH":
		return SeverityError
	case "MEDIUM":
		return SeverityWarning
	case "LOW", "UNKNOWN":
		return SeverityInfo
	default:
		return SeverityWarning
	}
}
