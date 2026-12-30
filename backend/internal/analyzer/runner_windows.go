//go:build windows

package analyzer

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// buildCommand 构造可执行命令，并在目标为 Windows 批处理脚本（.cmd/.bat）时做安全引用
//
// Go 标准库在 Windows 上仅对含空格或制表符的参数加双引号。像 depcruise 的
// `--exclude (^|/)node_modules/|...` 这样不含空格但包含 ^、|、(、) 的正则参数，
// 传给 npm 生成的 .cmd 垫片时会被 cmd.exe 在展开 %* 阶段当成批处理操作符解析并直接报语法错。
// 改用 `cmd.exe /d /s /c "..."` 显式启动，并对含批处理元字符的参数统一加双引号，
// 既避免首尾引号剥离歧义，也能保证原始参数完整透传给底层 node/java 等真实程序。
func buildCommand(ctx context.Context, resolved string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, resolved, args...)
	target := cmd.Path
	if target == "" {
		target = resolved
	}
	if !isBatchScript(target) {
		return cmd
	}

	// 固定使用系统 cmd.exe，避免受不可信 ComSpec 环境变量劫持
	batchCmd := exec.CommandContext(ctx, "cmd.exe")
	comspec := batchCmd.Path
	if comspec == "" {
		comspec = "cmd.exe"
	}
	batchCmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: buildBatchCmdLine(comspec, target, args),
	}
	return batchCmd
}

func isBatchScript(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	return ext == ".cmd" || ext == ".bat"
}

// buildBatchCmdLine 拼出供 cmd.exe /d /s /c 执行的完整命令行
//
// /d 禁用注册表 AutoRun，防止用户环境钩子污染 stdout
// /s 始终剥离最外层一对双引号，确保脚本路径与末尾参数同时带引号时不被误拆
func buildBatchCmdLine(comspec, scriptPath string, args []string) string {
	var inner strings.Builder
	inner.WriteString(quoteWindowsArg(scriptPath))
	for _, arg := range args {
		inner.WriteByte(' ')
		inner.WriteString(escapeBatchArg(arg))
	}
	return quoteWindowsArg(comspec) + ` /d /s /c "` + inner.String() + `"`
}

// escapeBatchArg 按 Windows 批处理与 MSVC argv 规则转义单个参数
//
// 不含空白与 cmd.exe 元字符的常规参数保持原样，避免影响用 `if "%1"=="..."` 比较的脚本
func escapeBatchArg(arg string) string {
	if arg == "" || needsBatchQuote(arg) {
		return quoteWindowsArg(arg)
	}
	return arg
}

func needsBatchQuote(arg string) bool {
	return strings.ContainsAny(arg, " \t\"&|<>()^!")
}

// quoteWindowsArg 用双引号包裹参数并按 Windows CommandLineToArgvW 规则转义反斜杠与双引号
func quoteWindowsArg(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	slashes := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			slashes++
		case '"':
			for range slashes*2 + 1 {
				b.WriteByte('\\')
			}
			slashes = 0
			b.WriteByte('"')
		default:
			for range slashes {
				b.WriteByte('\\')
			}
			slashes = 0
			b.WriteByte(s[i])
		}
	}
	for range slashes * 2 {
		b.WriteByte('\\')
	}
	b.WriteByte('"')
	return b.String()
}
