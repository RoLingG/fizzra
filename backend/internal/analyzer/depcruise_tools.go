package analyzer

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// JavaScript 与 TypeScript 模块依赖图与循环依赖分析，基于 dependency-cruiser（depcruise）
//
// 即使在 `--no-config` 零配置模式下，depcruise 仍会完整计算每个模块的 `circular`、
// `cycle` 链路和 `orphan` 状态。相比依赖项目自带规则配置，这种方式可以在任意 JS/TS
// 仓库上开箱捕获循环导入问题，防止 TDZ 初始化异常与 Tree-shaking 失效。
//
// depcruise v16 之前 `cycle` 是 `[]string`，v16+ 变为 `[]{name, dependencyTypes}`。
// 本文件通过自定义 UnmarshalJSON 同时兼容两种格式，并对环路做规范化去重（A→B→A 只报一条）。

// DepcruiseAnalyzer 运行 depcruise 检查模块循环依赖与孤儿模块
type DepcruiseAnalyzer struct{ javascriptOnly }

// NewDepcruiseAnalyzer 构造该分析器
func NewDepcruiseAnalyzer() Analyzer { return &DepcruiseAnalyzer{} }

func (a *DepcruiseAnalyzer) Name() string { return "depcruise" }

func (a *DepcruiseAnalyzer) Description() string {
	return "Runs dependency-cruiser in zero-config mode to detect circular module imports and optionally orphan modules across JS/TS projects."
}

func (a *DepcruiseAnalyzer) Category() string   { return "architecture" }
func (a *DepcruiseAnalyzer) Requires() []string { return []string{"depcruise"} }

func (a *DepcruiseAnalyzer) InstallHint() string {
	return "npm install -g dependency-cruiser"
}

func (a *DepcruiseAnalyzer) ProbeCommands() [][]string {
	return [][]string{{"depcruise"}, {"npx", "--no-install", "depcruise"}}
}

func (a *DepcruiseAnalyzer) AvailableIn(projectPath string, runner Runner) bool {
	return analyzerAvailableIn(projectPath, runner, "depcruise")
}

// Options 暴露孤儿模块与纯类型循环开关
func (a *DepcruiseAnalyzer) Options() []DescriptorOption {
	return []DescriptorOption{
		{
			Key:     "orphans",
			Default: false,
			Description: "Report orphan modules that have neither incoming nor outgoing imports. " +
				"Off by default to avoid noise on standalone entry scripts or config files.",
		},
		{
			Key:     "typeOnlyCycles",
			Default: false,
			Description: "Include circular imports that consist solely of TypeScript `import type` edges. " +
				"Off by default because type-only cycles are erased at compile time and cannot cause runtime initialization bugs.",
		},
	}
}

type depcruiseReport struct {
	Modules []depcruiseModule `json:"modules"`
}

type depcruiseModule struct {
	Source       string                `json:"source"`
	Orphan       bool                  `json:"orphan"`
	Dependencies []depcruiseDependency `json:"dependencies"`
}

type depcruiseDependency struct {
	Resolved        string               `json:"resolved"`
	Module          string               `json:"module"`
	DependencyTypes []string             `json:"dependencyTypes"`
	Circular        bool                 `json:"circular"`
	Cycle           []depcruiseCycleNode `json:"cycle"`
}

// depcruiseCycleNode 同时兼容 depcruise v15（字符串）与 v16+（对象）的 cycle 元素
type depcruiseCycleNode struct {
	Name            string   `json:"name"`
	DependencyTypes []string `json:"dependencyTypes"`
}

func (n *depcruiseCycleNode) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		n.Name = s
		return nil
	}
	type alias depcruiseCycleNode
	var obj alias
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	*n = depcruiseCycleNode(obj)
	return nil
}

type depcruiseInvocation struct {
	name string
	args []string
}

func depcruiseCommand(actx *Context) (depcruiseInvocation, error) {
	if path, err := ResolveTool(actx, "depcruise", "depcruise.cmd"); err == nil {
		return depcruiseInvocation{name: path}, nil
	}
	if hasLocalBin(actx, "depcruise") {
		return depcruiseInvocation{name: "npx", args: []string{"--no-install", "depcruise"}}, nil
	}
	return depcruiseInvocation{}, ErrToolUnavailable("depcruise (dependency-cruiser)")
}

func depcruiseArgs(base []string, hasTSConfig bool, targets []string) []string {
	args := append([]string{}, base...)
	args = append(args,
		"--no-config",
		"--exclude", `(^|/)node_modules/|(^|/)dist/|(^|/)build/|(^|/)coverage/|\.(d\.ts|spec\.|test\.)`,
		"--output-type", "json",
	)
	if hasTSConfig {
		args = append(args, "--ts-config", "tsconfig.json", "--ts-pre-compilation-deps")
	}
	args = append(args, "--")
	return append(args, targets...)
}

// depcruiseTargets 选择要扫描的源码目录，优先常见源码根目录，避免扫到仓库根下的杂项脚本
func depcruiseTargets(actx *Context) []string {
	if actx == nil || actx.Files == nil {
		return []string{"."}
	}
	preferred := []string{"src", "app", "lib", "packages"}
	found := map[string]bool{}
	for _, fi := range actx.Files.WithExt(".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".vue") {
		top, _, hasSlash := strings.Cut(fi.Rel, "/")
		if hasSlash && slices.Contains(preferred, top) {
			found[top] = true
		}
	}
	var targets []string
	for _, dir := range preferred {
		if found[dir] {
			targets = append(targets, dir)
		}
	}
	if len(targets) > 0 {
		return targets
	}
	return []string{"."}
}

func (a *DepcruiseAnalyzer) AnalyzeWithContext(actx *Context) ([]Issue, error) {
	invocation, err := depcruiseCommand(actx)
	if err != nil {
		return nil, err
	}

	if len(oxlintFiles(actx)) == 0 {
		return nil, ErrNothingToCheck("no JavaScript or TypeScript source files")
	}

	hasTSConfig := actx.Files.Exists("tsconfig.json")
	targets := depcruiseTargets(actx)
	args := depcruiseArgs(invocation.args, hasTSConfig, targets)

	out, err := actx.Runner.Run(actx.Context, actx.ProjectPath, invocation.name, args...)
	if err != nil {
		if IsTimeout(err) {
			return nil, err
		}
		var exit *ExitError
		if !errors.As(err, &exit) || jsonPayload(out) == nil {
			return nil, fmt.Errorf("depcruise failed: %w", err)
		}
		actx.Log.Debug("depcruise exited non-zero with report", "err", err)
	}

	payload := jsonPayload(out)
	if payload == nil {
		return nil, nil
	}

	var report depcruiseReport
	if err := json.Unmarshal(payload, &report); err != nil {
		return nil, fmt.Errorf("parse depcruise output: %w", err)
	}

	includeOrphans := actx.OptionBool(a.Name(), "orphans", false)
	includeTypeOnly := actx.OptionBool(a.Name(), "typeOnlyCycles", false)
	return parseDepcruiseReport(report, actx.ProjectPath, a.Name(), includeOrphans, includeTypeOnly), nil
}

func parseDepcruiseReport(report depcruiseReport, projectPath, analyzerName string, includeOrphans, includeTypeOnly bool) []Issue {
	var issues []Issue
	seenCycles := map[string]bool{}

	for _, mod := range report.Modules {
		src := normalizeKnipPath(mod.Source, projectPath)
		if src == "" {
			continue
		}

		for _, dep := range mod.Dependencies {
			if !dep.Circular {
				continue
			}
			if !includeTypeOnly && isTypeOnlyCycle(dep) {
				continue
			}

			chain := buildCycleChain(src, dep, projectPath)
			key := canonicalCycleKey(chain)
			if key == "" || seenCycles[key] {
				continue
			}
			seenCycles[key] = true

			display := append(append([]string{}, chain...), chain[0])
			issues = append(issues, Issue{
				Analyzer: analyzerName,
				Rule:     "depcruise/no-circular",
				Severity: SeverityWarning,
				Message:  fmt.Sprintf("circular dependency detected: %s", strings.Join(display, " -> ")),
				Advice:   "Break the cycle by extracting shared types/helpers into a lower-level module or inverting the dependency.",
				File:     chain[0],
				Line:     1,
				DocURL:   "https://github.com/sverweij/dependency-cruiser",
			})
		}

		if includeOrphans && mod.Orphan && !isExpectedStandaloneFile(src) {
			issues = append(issues, Issue{
				Analyzer: analyzerName,
				Rule:     "depcruise/no-orphans",
				Severity: SeverityInfo,
				Message:  fmt.Sprintf("orphan module %s has no incoming or outgoing dependencies", src),
				Advice:   "Remove this module if unused, or connect it to the application entry graph.",
				File:     src,
				Line:     1,
				DocURL:   "https://github.com/sverweij/dependency-cruiser",
			})
		}
	}

	return issues
}

func isTypeOnlyCycle(dep depcruiseDependency) bool {
	if isTypeOnlyEdge(dep.DependencyTypes) {
		return true
	}
	if len(dep.Cycle) == 0 {
		return false
	}
	for _, node := range dep.Cycle {
		if len(node.DependencyTypes) == 0 {
			continue
		}
		if isTypeOnlyEdge(node.DependencyTypes) {
			return true
		}
	}
	return false
}

func isTypeOnlyEdge(types []string) bool {
	return slices.Contains(types, "type-only")
}

// buildCycleChain 构造不含重复首尾节点的有序环路切片 [A, B, C]
func buildCycleChain(source string, dep depcruiseDependency, projectPath string) []string {
	var chain []string
	chain = append(chain, source)
	for _, node := range dep.Cycle {
		p := normalizeKnipPath(node.Name, projectPath)
		if p == "" {
			continue
		}
		if p == source && len(chain) > 1 {
			break
		}
		if len(chain) > 0 && chain[len(chain)-1] == p {
			continue
		}
		chain = append(chain, p)
	}
	if len(chain) == 1 && dep.Resolved != "" {
		if target := normalizeKnipPath(dep.Resolved, projectPath); target != "" && target != source {
			chain = append(chain, target)
		}
	}
	return chain
}

// canonicalCycleKey 将环路旋转到字典序最小节点开头，使 A→B→C→A 与 B→C→A→B 折叠为同一条发现
func canonicalCycleKey(chain []string) string {
	if len(chain) == 0 {
		return ""
	}
	minIdx := 0
	for i := 1; i < len(chain); i++ {
		if chain[i] < chain[minIdx] {
			minIdx = i
		}
	}
	rotated := make([]string, 0, len(chain))
	rotated = append(rotated, chain[minIdx:]...)
	rotated = append(rotated, chain[:minIdx]...)
	return strings.Join(rotated, "->")
}

func isExpectedStandaloneFile(rel string) bool {
	base := strings.ToLower(filepath.Base(rel))
	if strings.HasPrefix(base, ".") || strings.HasSuffix(base, ".d.ts") || strings.HasSuffix(base, ".json") {
		return true
	}
	for _, suffix := range []string{".config.js", ".config.ts", ".config.mjs", ".config.cjs"} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	return false
}
