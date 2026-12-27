// Package ai 实现 Fizzra 的轻量级只读 AI 辅助能力
//
// 仅使用 Go 标准库 net/http 适配 OpenAI 兼容与 Anthropic 原生流式协议，
// 附带分级离线拦截（离线模式放行 localhost 本机模型）与外发源码密钥脱敏守卫，
// 严禁写盘修改目标仓库源码或污染确定性评分门禁
package ai

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxRepoGuideBytes = 8 << 10 // 8 KiB
	maxSnippetBytes   = 2 << 20 // 2 MiB
)

// ErrOfflineBlocked 表示离线模式下拦截了公网模型 API 请求
var ErrOfflineBlocked = errors.New("offline mode blocks non-local AI endpoints; use a localhost model (e.g. Ollama) or disable offline mode")

// IsLocalEndpoint 报告模型 BaseURL 是否指向本机回环地址
func IsLocalEndpoint(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// CheckOffline 在离线模式下放行本机回环模型、拦截所有公网域名
func CheckOffline(baseURL string, offline bool) error {
	if !offline {
		return nil
	}
	if IsLocalEndpoint(baseURL) {
		return nil
	}
	return ErrOfflineBlocked
}

// EndpointHost 提取用于界面隐私确认展示的主机名（不含路径与凭据）
func EndpointHost(baseURL string) string {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Host == "" {
		return strings.TrimSpace(baseURL)
	}
	return u.Host
}

// ResolveAPIKey 展开 ${ENV_VAR} 占位符或返回已保存的字面密钥
func ResolveAPIKey(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(trimmed, "${") && strings.HasSuffix(trimmed, "}") && len(trimmed) > 3 {
		envName := strings.TrimSpace(trimmed[2 : len(trimmed)-1])
		val := strings.TrimSpace(os.Getenv(envName))
		if val == "" {
			return "", fmt.Errorf("environment variable %s is not set", envName)
		}
		return val, nil
	}
	return trimmed, nil
}

// MaskAPIKey 返回可安全下发给前端展示的密钥脱敏文本，绝不暴露明文
func MaskAPIKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "${") && strings.HasSuffix(trimmed, "}") {
		return trimmed
	}
	if len(trimmed) <= 8 {
		return "****"
	}
	return trimmed[:3] + "***" + trimmed[len(trimmed)-4:]
}

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-]{16,}`),
	regexp.MustCompile(`\b(sk-[A-Za-z0-9_\-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`),
	regexp.MustCompile(`(?i)((?:api[_-]?key|secret|token|password|passwd)\s*[:=]\s*["']?)[^\s"',;]{8,}(["']?)`),
}

// RedactSecrets 对准备发往外部模型的文本做基础凭据与私钥脱敏
func RedactSecrets(text string) string {
	out := text
	out = secretPatterns[0].ReplaceAllString(out, "[REDACTED_PRIVATE_KEY]")
	out = secretPatterns[1].ReplaceAllString(out, "${1}[REDACTED]")
	out = secretPatterns[2].ReplaceAllString(out, "[REDACTED]")
	out = secretPatterns[3].ReplaceAllString(out, "${1}[REDACTED]${2}")
	return out
}

// ReadRepoGuide 只读读取项目根目录已有的 AGENTS.md 或 CLAUDE.md（限 8 KiB 并脱敏）
// 不自造私有规则文件，直接兼容仓库既有约定
func ReadRepoGuide(projectRoot string) (string, string) {
	if strings.TrimSpace(projectRoot) == "" {
		return "", ""
	}
	for _, candidate := range []string{"AGENTS.md", "CLAUDE.md"} {
		realPath, ok := safeJoinInsideRoot(projectRoot, candidate)
		if !ok {
			continue
		}
		info, err := os.Stat(realPath)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		raw, err := os.ReadFile(realPath)
		if err != nil {
			continue
		}
		if len(raw) > maxRepoGuideBytes {
			raw = raw[:maxRepoGuideBytes]
		}
		return candidate, RedactSecrets(strings.TrimSpace(string(raw)))
	}
	return "", ""
}

// ReadSafeSnippet 在校验目录边界与敏感文件过滤后，读取并脱敏目标行前后的源码窗口
func ReadSafeSnippet(projectRoot, relFile string, targetLine, contextLines int) string {
	if strings.TrimSpace(projectRoot) == "" || strings.TrimSpace(relFile) == "" {
		return ""
	}
	if isSensitiveRelPath(relFile) {
		return ""
	}
	realPath, ok := safeJoinInsideRoot(projectRoot, relFile)
	if !ok {
		return ""
	}
	info, err := os.Stat(realPath)
	if err != nil || info.IsDir() || info.Size() > maxSnippetBytes {
		return ""
	}
	content, err := os.ReadFile(realPath)
	if err != nil {
		return ""
	}

	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	if len(lines) == 0 {
		return ""
	}
	center := min(max(targetLine, 1), len(lines))
	start := max(center-contextLines, 1)
	end := min(center+contextLines, len(lines))

	var b strings.Builder
	for ln := start; ln <= end; ln++ {
		marker := " "
		if ln == targetLine {
			marker = ">"
		}
		fmt.Fprintf(&b, "%s %4d | %s\n", marker, ln, lines[ln-1])
	}
	return RedactSecrets(strings.TrimRight(b.String(), "\n"))
}

func safeJoinInsideRoot(projectRoot, relFile string) (string, bool) {
	trimmed := strings.TrimSpace(relFile)
	if trimmed == "" || filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return "", false
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' {
		return "", false
	}
	cleaned := path.Clean(strings.ReplaceAll(trimmed, `\`, "/"))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned == ".git" || strings.HasPrefix(cleaned, ".git/") {
		return "", false
	}

	absRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return "", false
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", false
	}
	realFile, err := filepath.EvalSymlinks(filepath.Join(realRoot, filepath.FromSlash(cleaned)))
	if err != nil {
		return "", false
	}
	relCheck, err := filepath.Rel(realRoot, realFile)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) || filepath.IsAbs(relCheck) {
		return "", false
	}
	return realFile, true
}

func isSensitiveRelPath(relFile string) bool {
	base := strings.ToLower(path.Base(strings.ReplaceAll(relFile, `\`, "/")))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	switch base {
	case "id_rsa", "id_ed25519", "id_ecdsa", ".npmrc", ".pypirc":
		return true
	}
	ext := strings.ToLower(path.Ext(base))
	return ext == ".pem" || ext == ".key" || ext == ".p12" || ext == ".pfx"
}
