package analyzer

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Go 跨包不可达死代码分析，基于官方 golang.org/x/tools/cmd/deadcode
//
// 对应 JS/TS 侧的 knip，通过全程序 RTA（Rapid Type Analysis）调用图从 main 包入口出发，
// 找出整个模块内从未被任何路径触达的函数，即使这些函数是导出的或仅被其他未用函数调用。
// 纯库模块没有 main 入口时，deadcode 正常退出 0 且输出空数组，不会产生误报。

// DeadcodeAnalyzer 运行 deadcode 检查 Go 不可达函数
type DeadcodeAnalyzer struct{ goOnly }

// NewDeadcodeAnalyzer 构造该分析器
func NewDeadcodeAnalyzer() Analyzer { return &DeadcodeAnalyzer{} }

func (a *DeadcodeAnalyzer) Name() string { return "deadcode" }

func (a *DeadcodeAnalyzer) Description() string {
	return "Runs golang.org/x/tools/cmd/deadcode: whole-program reachability analysis from main packages to report unreachable Go functions across the module."
}

func (a *DeadcodeAnalyzer) Category() string   { return "maintainability" }
func (a *DeadcodeAnalyzer) Requires() []string { return []string{"deadcode"} }

func (a *DeadcodeAnalyzer) InstallHint() string {
	return "go install golang.org/x/tools/cmd/deadcode@latest"
}

// Options 暴露测试入口和生成代码开关，默认保持高信噪比
func (a *DeadcodeAnalyzer) Options() []DescriptorOption {
	return []DescriptorOption{
		{
			Key:     "includeTests",
			Default: false,
			Description: "Pass -test to deadcode so test functions also count as entry points. " +
				"Off by default: functions only reached by unit tests but never by production main packages are flagged as dead.",
		},
		{
			Key:     "includeGenerated",
			Default: false,
			Description: "Pass -generated to deadcode to also report unreachable functions inside generated Go files. " +
				"Off by default because generated code (protobuf, mocks, etc.) routinely emits unused helpers.",
		},
	}
}

// deadcodePackage 对应 `deadcode -json ./...` 输出数组中的包条目
type deadcodePackage struct {
	Name  string         `json:"Name"`
	Path  string         `json:"Path"`
	Funcs []deadcodeFunc `json:"Funcs"`
}

type deadcodeFunc struct {
	Name      string `json:"Name"`
	Generated bool   `json:"Generated"`
	// Marker 为 true 表示该函数仅作为接口标记方法，对应 deadcode -json 输出的布尔字段
	Marker   bool `json:"Marker"`
	Position struct {
		File string `json:"File"`
		Line int    `json:"Line"`
		Col  int    `json:"Col"`
	} `json:"Position"`
}

func deadcodeArgs(includeTests, includeGenerated bool) []string {
	args := []string{"-json"}
	if includeTests {
		args = append(args, "-test")
	}
	if includeGenerated {
		args = append(args, "-generated")
	}
	return append(args, "./...")
}

func (a *DeadcodeAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	bin, err := ResolveTool(actx, "deadcode", "deadcode.exe")
	if err != nil {
		return nil, ErrToolUnavailable("deadcode")
	}

	if !actx.Files.Exists("go.mod") {
		return nil, ErrNothingToCheck("no go.mod found in project root")
	}

	includeTests := !actx.IgnoreTests && actx.OptionBool(a.Name(), "includeTests", false)
	includeGenerated := actx.OptionBool(a.Name(), "includeGenerated", false)
	args := deadcodeArgs(includeTests, includeGenerated)

	out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, bin, args...)
	if err != nil {
		if IsTimeout(err) {
			return nil, err
		}
		if jsonArrayPayload(out) == nil {
			return nil, fmt.Errorf("deadcode failed: %w", err)
		}
		actx.Log.Debug("deadcode exited non-zero with output", "err", err)
	}

	payload := jsonArrayPayload(out)
	if payload == nil {
		return nil, nil
	}

	var pkgs []deadcodePackage
	if err := json.Unmarshal(payload, &pkgs); err != nil {
		return nil, fmt.Errorf("parse deadcode output: %w", err)
	}

	return parseDeadcodeReport(pkgs, actx.ProjectPath, a.Name(), includeGenerated, NewSnippetReader(actx.Files)), nil
}

func parseDeadcodeReport(pkgs []deadcodePackage, projectPath, analyzerName string, includeGenerated bool, snippets *SnippetReader) []Issue {
	var issues []Issue
	for _, pkg := range pkgs {
		for _, fn := range pkg.Funcs {
			if fn.Generated && !includeGenerated {
				continue
			}
			rel := relToProject(fn.Position.File, projectPath)
			if rel == "" {
				rel = filepath.ToSlash(strings.TrimSpace(fn.Position.File))
			}
			// 跳过落在模块外（如标准库或模块 cache）的符号，避免误报第三方代码
			if rel == "" || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
				continue
			}
			code := ""
			if snippets != nil && fn.Position.Line > 0 {
				code = snippets.Line(rel, fn.Position.Line)
			}
			funcLabel := strings.TrimSpace(fn.Name)
			if funcLabel == "" {
				funcLabel = "anonymous function"
			}
			msg := fmt.Sprintf("unreachable function %s in package %s", funcLabel, firstNonEmpty(pkg.Name, pkg.Path, "main"))
			issues = append(issues, Issue{
				Analyzer: analyzerName,
				Rule:     "deadcode/unreachable-func",
				Severity: SeverityWarning,
				Message:  msg,
				Advice:   "Remove this unreachable function if it is obsolete, or verify whether it is invoked dynamically or part of a library API.",
				File:     rel,
				Line:     fn.Position.Line,
				Column:   fn.Position.Col,
				Code:     code,
				DocURL:   "https://pkg.go.dev/golang.org/x/tools/cmd/deadcode",
			})
		}
	}
	return issues
}
