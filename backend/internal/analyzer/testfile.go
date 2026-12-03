package analyzer

import (
	"path/filepath"
	"strings"
)

// commonTestDirs 存放测试代码或测试夹具的常见目录段名（按完整路径段匹配，不误伤含子串的业务目录）
var commonTestDirs = map[string]bool{
	"__tests__":    true,
	"__mocks__":    true,
	"__fixtures__": true,
	"tests":        true,
	"test":         true,
	"spec":         true,
	"specs":        true,
	"e2e":          true,
	"testdata":     true,
}

// lowerTestSuffixes 不区分大小写匹配的测试文件后缀（覆盖 Go、JS/TS/Vue、Python、Rust、C/C++）
var lowerTestSuffixes = []string{
	"_test.go",
	"_test.rs",
	"_test.py",
	"_test.c",
	"_test.cc",
	"_test.cpp",
	"_test.cxx",
	"_tests.c",
	"_tests.cc",
	"_tests.cpp",
	"_tests.cxx",
	".test.js",
	".test.jsx",
	".test.ts",
	".test.tsx",
	".test.mjs",
	".test.cjs",
	".test.vue",
	".spec.js",
	".spec.jsx",
	".spec.ts",
	".spec.tsx",
	".spec.mjs",
	".spec.cjs",
	".spec.vue",
	".e2e.js",
	".e2e.ts",
	".cy.js",
	".cy.ts",
}

// camelTestSuffixes 依赖驼峰命名约定的测试文件后缀（Java、C#、PHP）
var camelTestSuffixes = []string{
	"Test.java",
	"Tests.java",
	"IT.java",
	"Spec.java",
	"Test.cs",
	"Tests.cs",
	"Test.php",
	"Tests.php",
}

// testPrefixExts 以 test_ 前缀标识测试文件的扩展名（Python、Rust、C/C++）
var testPrefixExts = map[string]bool{
	".py":  true,
	".rs":  true,
	".c":   true,
	".cc":  true,
	".cpp": true,
	".cxx": true,
}

// IsTestPath 判断给定相对路径是否为项目内的测试文件
//
// 同时覆盖 8 门语言的命名规范与常见测试目录，用于项目开启「忽略测试文件」时在分析器与
// 引擎两处统一剔除测试文件。空路径表示项目级发现（如锁文件或目录结构问题），始终返回 false
func IsTestPath(language, relPath string) bool {
	cleaned := strings.TrimSpace(relPath)
	if cleaned == "" {
		return false
	}
	cleaned = strings.ReplaceAll(cleaned, "\\", "/")
	for strings.HasPrefix(cleaned, "./") {
		cleaned = strings.TrimPrefix(cleaned, "./")
	}
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" {
		return false
	}

	parts := strings.Split(cleaned, "/")
	// 检查所有父目录段，避免把文件名本身误当目录段
	for _, seg := range parts[:len(parts)-1] {
		if commonTestDirs[strings.ToLower(seg)] {
			return true
		}
	}

	base := parts[len(parts)-1]
	lowerBase := strings.ToLower(base)
	if lowerBase == "conftest.py" {
		return true
	}

	for _, suffix := range lowerTestSuffixes {
		if strings.HasSuffix(lowerBase, suffix) {
			return true
		}
	}
	for _, suffix := range camelTestSuffixes {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}

	if strings.HasPrefix(lowerBase, "test_") {
		ext := strings.ToLower(filepath.Ext(lowerBase))
		if testPrefixExts[ext] {
			return true
		}
	}

	// 兜底复用各语言度量语法定义，确保与 metrics 已有识别保持兼容
	if language != "" && metricsSyntaxFor(language).isTestFile(cleaned) {
		return true
	}
	return false
}

// FilterOutTestIssues 剔除指向测试文件的问题，保留业务代码与项目级发现
func FilterOutTestIssues(language string, issues []Issue) []Issue {
	if len(issues) == 0 {
		return issues
	}
	out := make([]Issue, 0, len(issues))
	for _, issue := range issues {
		if IsTestPath(language, issue.File) {
			continue
		}
		out = append(out, issue)
	}
	return out
}
