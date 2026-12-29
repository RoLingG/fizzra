package engine

import (
	"cmp"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/model"
)

// analyzerTask 表示一次具体的分析器执行单元（可绑定到仓库根或某个子模块）
type analyzerTask struct {
	analyzer analyzer.Analyzer
	actx     *analyzer.Context
	// modPath 为相对仓库根的模块路径（"." 表示根）；非根模块的结果需重映射文件路径
	modPath string
	// modLang 为该任务对应的模块语言；跨语言根任务为空，过滤测试文件时覆盖全部模块语言
	modLang string
	// isRoot 标记该任务是在仓库根执行一次的跨语言分析器
	isRoot bool
}

// taskResult 记录单个执行单元的产出及来源模块，供多模块结果规整使用
type taskResult struct {
	modPath string
	result  analyzer.AnalysisResult
}

// analyzerScheduleWeight 返回分析器的预估耗时权重（越大越先抢占并发槽位）
//
// 采用 LPT（最长耗时优先）启发式调度，避免 golangci、osv-scanner、knip 等重型工具
// 排在队列末尾才启动，导致其它轻量工具全部结束后还长时间单核空等拖尾
func analyzerScheduleWeight(name string) int {
	switch name {
	case "golangci":
		return 100
	case "osv-scanner":
		return 90
	case "knip":
		return 85
	case "clippy", "pmd", "spotbugs", "roslynator", "clang-tidy":
		return 80
	case "govulncheck":
		return 75
	case "tsc":
		return 70
	case "depcruise":
		return 65
	case "staticcheck":
		return 60
	case "gitleaks":
		return 55
	case "deadcode":
		return 50
	case "gosec", "go-vet", "phpstan", "cppcheck":
		return 45
	case "cargo-audit", "trivy":
		return 40
	case "jscpd", "oxlint", "biome", "ruff", "ty", "bandit":
		return 30
	default:
		return 10
	}
}

// scheduleOrder 返回按预估耗时降序排列的任务下标，同权重保持原声明顺序
func scheduleOrder(tasks []analyzerTask) []int {
	order := make([]int, len(tasks))
	for i := range tasks {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(
			analyzerScheduleWeight(tasks[b].analyzer.Name()),
			analyzerScheduleWeight(tasks[a].analyzer.Name()),
		)
	})
	return order
}

// buildAnalyzerTimings 规整各任务的耗时明细并按耗时降序排列
func buildAnalyzerTimings(raw []model.AnalyzerTiming) model.AnalyzerTimings {
	out := make(model.AnalyzerTimings, 0, len(raw))
	for _, item := range raw {
		if item.Analyzer == "" {
			continue
		}
		out = append(out, item)
	}
	slices.SortStableFunc(out, func(a, b model.AnalyzerTiming) int {
		return cmp.Or(
			cmp.Compare(b.DurationMS, a.DurationMS),
			cmp.Compare(a.Analyzer, b.Analyzer),
			cmp.Compare(a.Module, b.Module),
		)
	})
	return out
}

// isRootScopedAnalyzer 报告分析器在多模块扫描中是否只需在仓库根执行一次
//
// 密钥扫描、Shell/Dockerfile/Actions/IaC 检查和 OSV 依赖漏洞扫描天然覆盖整棵仓库目录，
// 在仓库根执行一次即可避免重复扫描；custom 规则引擎与 metrics 指标分析依赖各模块语种语法，
// 必须按模块各自运行
func isRootScopedAnalyzer(a analyzer.Analyzer) bool {
	switch a.Name() {
	case "custom", "metrics":
		return false
	case "osv-scanner":
		return true
	}
	return len(analyzer.AnalyzerLanguages(a)) == 0 && len(analyzer.AnalyzerKinds(a)) == 0
}

// excludeSubdirsFor 返回模块 modPath 在构建 FileSet 时应剔除的嵌套子模块相对路径
//
// 例如模块列表为 [. (go), frontend (javascript)] 时，根模块 "." 需排除 "frontend"，
// 避免前端目录被根模块的 metrics 或 custom 重复遍历和统计
func excludeSubdirsFor(modPath string, modules []model.ProjectModule) []string {
	var excludes []string
	for _, other := range modules {
		if other.Path == modPath || other.Path == "" || other.Path == "." {
			continue
		}
		if modPath == "" || modPath == "." {
			excludes = append(excludes, other.Path)
			continue
		}
		prefix := modPath + "/"
		if strings.HasPrefix(other.Path, prefix) {
			excludes = append(excludes, strings.TrimPrefix(other.Path, prefix))
		}
	}
	return excludes
}

// uniqueModuleLanguages 提取模块列表中去重后的语言标识（保持声明顺序）
func uniqueModuleLanguages(modules []model.ProjectModule) []string {
	seen := make(map[string]bool, len(modules))
	out := make([]string, 0, len(modules))
	for _, m := range modules {
		if m.Language == "" || seen[m.Language] {
			continue
		}
		seen[m.Language] = true
		out = append(out, m.Language)
	}
	return out
}

// rebaseIssues 将子模块内相对路径重映射为相对仓库根的斜杠路径
func rebaseIssues(repoRoot, modPath string, issues []analyzer.Issue) []analyzer.Issue {
	if modPath == "" || modPath == "." || len(issues) == 0 {
		return issues
	}
	out := make([]analyzer.Issue, len(issues))
	copy(out, issues)
	for i := range out {
		if out[i].File != "" {
			out[i].File = rebaseRelPath(repoRoot, modPath, out[i].File)
		}
	}
	return out
}

// rebaseMetricsSnapshot 将子模块指标快照中的文件路径重映射为相对仓库根的路径
func rebaseMetricsSnapshot(repoRoot, modPath string, snap analyzer.MetricsSnapshot) analyzer.MetricsSnapshot {
	if modPath == "" || modPath == "." {
		return snap
	}
	if len(snap.ComplexFunctions) > 0 {
		cfs := make([]analyzer.ComplexFunction, len(snap.ComplexFunctions))
		copy(cfs, snap.ComplexFunctions)
		for i := range cfs {
			cfs[i].File = rebaseRelPath(repoRoot, modPath, cfs[i].File)
		}
		snap.ComplexFunctions = cfs
	}
	if len(snap.LongFunctions) > 0 {
		lfs := make([]analyzer.ComplexFunction, len(snap.LongFunctions))
		copy(lfs, snap.LongFunctions)
		for i := range lfs {
			lfs[i].File = rebaseRelPath(repoRoot, modPath, lfs[i].File)
		}
		snap.LongFunctions = lfs
	}
	if len(snap.LargestFiles) > 0 {
		files := make([]analyzer.FileSize, len(snap.LargestFiles))
		copy(files, snap.LargestFiles)
		for i := range files {
			files[i].File = rebaseRelPath(repoRoot, modPath, files[i].File)
		}
		snap.LargestFiles = files
	}
	if len(snap.DuplicateBlocks) > 0 {
		blocks := make([]analyzer.DuplicateBlock, len(snap.DuplicateBlocks))
		copy(blocks, snap.DuplicateBlocks)
		for i := range blocks {
			if len(blocks[i].Files) > 0 {
				rebased := make([]string, len(blocks[i].Files))
				for j, f := range blocks[i].Files {
					rebased[j] = rebaseRelPath(repoRoot, modPath, f)
				}
				blocks[i].Files = rebased
			}
		}
		snap.DuplicateBlocks = blocks
	}
	return snap
}

// rebaseRelPath 把子模块返回的路径统一转换为相对仓库根的斜杠路径
func rebaseRelPath(repoRoot, modPath, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if filepath.IsAbs(trimmed) && repoRoot != "" {
		if rel, err := filepath.Rel(repoRoot, trimmed); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	norm := strings.TrimPrefix(filepath.ToSlash(trimmed), "./")
	norm = strings.TrimPrefix(norm, "/")
	if modPath == "" || modPath == "." {
		return norm
	}
	if norm == modPath || strings.HasPrefix(norm, modPath+"/") {
		return norm
	}
	return path.Join(modPath, norm)
}

// combineMetrics 将来自多个模块的指标快照聚合为全项目统一指标
//
// 单份快照直接映射，行为与单语言扫描完全一致；多份快照按规模相加，
// 复杂度按函数数加权平均，重复度按代码行加权平均，各榜单合并排序后保留原有上限
func combineMetrics(snapshots []analyzer.MetricsSnapshot) model.Metrics {
	nonEmpty := make([]analyzer.MetricsSnapshot, 0, len(snapshots))
	for _, s := range snapshots {
		if s.Files > 0 || s.Lines > 0 {
			nonEmpty = append(nonEmpty, s)
		}
	}
	if len(nonEmpty) == 0 {
		return model.Metrics{}
	}
	if len(nonEmpty) == 1 {
		return toModelMetrics(nonEmpty[0])
	}

	out := model.Metrics{
		ComplexFunctions: []model.ComplexFunction{},
		LongFunctions:    []model.ComplexFunction{},
		DuplicateBlocks:  []model.DuplicateBlock{},
		LargestFiles:     []model.FileSize{},
	}
	var acc metricAccumulator
	for _, s := range nonEmpty {
		acc.add(&out, s)
	}
	acc.finalize(&out)
	sortAndTrimMetrics(&out)
	return out
}

type metricAccumulator struct {
	weightedComplexity float64
	weightedDupCode    float64
	weightedDupLines   float64
	weightedCov        float64
	covWeight          int
}

func (a *metricAccumulator) add(out *model.Metrics, s analyzer.MetricsSnapshot) {
	out.Files += s.Files
	out.Lines += s.Lines
	out.CodeLines += s.CodeLines
	out.CommentLines += s.CommentLines
	out.BlankLines += s.BlankLines
	out.Functions += s.Functions
	out.DuplicateBlockTotal += s.DuplicateBlockTotal
	out.TestFiles += s.TestFiles
	out.TestFunctions += s.TestFunctions

	if s.MaxComplexity > out.MaxComplexity {
		out.MaxComplexity = s.MaxComplexity
	}
	if s.Functions > 0 {
		a.weightedComplexity += s.AvgComplexity * float64(s.Functions)
	}
	if s.CodeLines > 0 {
		a.weightedDupCode += s.Duplication * float64(s.CodeLines)
	}
	if s.Lines > 0 {
		a.weightedDupLines += s.Duplication * float64(s.Lines)
	}
	if s.Coverage > 0 {
		w := max(s.CodeLines, 1)
		a.weightedCov += s.Coverage * float64(w)
		a.covWeight += w
	}

	for _, f := range s.ComplexFunctions {
		out.ComplexFunctions = append(out.ComplexFunctions, model.ComplexFunction(f))
	}
	for _, f := range s.LongFunctions {
		out.LongFunctions = append(out.LongFunctions, model.ComplexFunction(f))
	}
	for _, b := range s.DuplicateBlocks {
		out.DuplicateBlocks = append(out.DuplicateBlocks, model.DuplicateBlock{
			Lines: b.Lines, Tokens: b.Tokens, Files: b.Files, Snippet: b.Snippet,
		})
	}
	for _, f := range s.LargestFiles {
		out.LargestFiles = append(out.LargestFiles, model.FileSize(f))
	}
}

func (a *metricAccumulator) finalize(out *model.Metrics) {
	if out.Functions > 0 {
		out.AvgComplexity = round2(a.weightedComplexity / float64(out.Functions))
	}
	if out.CodeLines > 0 {
		out.Duplication = round2(a.weightedDupCode / float64(out.CodeLines))
	} else if out.Lines > 0 {
		out.Duplication = round2(a.weightedDupLines / float64(out.Lines))
	}
	if a.covWeight > 0 {
		out.Coverage = round2(a.weightedCov / float64(a.covWeight))
	}
}

func sortAndTrimMetrics(out *model.Metrics) {
	slices.SortStableFunc(out.ComplexFunctions, func(a, b model.ComplexFunction) int {
		return cmp.Or(cmp.Compare(b.Complexity, a.Complexity), cmp.Compare(b.Length, a.Length), cmp.Compare(a.File, b.File))
	})
	if len(out.ComplexFunctions) > 25 {
		out.ComplexFunctions = out.ComplexFunctions[:25]
	}

	slices.SortStableFunc(out.LongFunctions, func(a, b model.ComplexFunction) int {
		return cmp.Or(cmp.Compare(b.Length, a.Length), cmp.Compare(b.Complexity, a.Complexity), cmp.Compare(a.File, b.File))
	})
	if len(out.LongFunctions) > 25 {
		out.LongFunctions = out.LongFunctions[:25]
	}

	slices.SortStableFunc(out.DuplicateBlocks, func(a, b model.DuplicateBlock) int {
		return cmp.Or(cmp.Compare(len(b.Files)*b.Lines, len(a.Files)*a.Lines), cmp.Compare(b.Lines, a.Lines))
	})
	if len(out.DuplicateBlocks) > 20 {
		out.DuplicateBlocks = out.DuplicateBlocks[:20]
	}

	slices.SortStableFunc(out.LargestFiles, func(a, b model.FileSize) int {
		return cmp.Or(cmp.Compare(b.Code, a.Code), cmp.Compare(b.Lines, a.Lines), cmp.Compare(a.File, b.File))
	})
	if len(out.LargestFiles) > 20 {
		out.LargestFiles = out.LargestFiles[:20]
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// collapseTaskResults 将同一分析器在多个模块下的运行结果按分析器名规整为唯一一条状态记录
//
// 合并规则：
//   - 所有模块的 Issues 全部保留（此前已重映射为仓库根相对路径）
//   - 任一模块失败则该分析器记为失败，并在错误信息前标注子模块路径以便定位
//   - 无失败且至少一个模块成功完成，则该分析器记为已完成（不因另一模块无对应输入而误标跳过）
//   - 仅当全部模块均跳过时记为跳过，并去重合并跳过原因与缺失工具
type collapsedTaskGroup struct {
	name         string
	issues       []analyzer.Issue
	errParts     []string
	anyCompleted bool
	skipReasons  []string
	skippedTools []string
}

func (g *collapsedTaskGroup) absorb(tr taskResult) {
	r := tr.result
	if len(r.Issues) > 0 {
		g.issues = append(g.issues, r.Issues...)
	}
	switch {
	case r.Err != nil:
		g.errParts = append(g.errParts, prefixModuleText(tr.modPath, r.Err.Error()))
	case r.Skipped:
		g.absorbSkipped(tr.modPath, r.SkipReason, r.SkippedTools)
	default:
		g.anyCompleted = true
	}
}

func (g *collapsedTaskGroup) absorbSkipped(modPath, reason string, tools []string) {
	if reason != "" {
		tagged := prefixModuleText(modPath, reason)
		if !slices.Contains(g.skipReasons, tagged) {
			g.skipReasons = append(g.skipReasons, tagged)
		}
	}
	for _, tool := range tools {
		if tool != "" && !slices.Contains(g.skippedTools, tool) {
			g.skippedTools = append(g.skippedTools, tool)
		}
	}
}

func prefixModuleText(modPath, text string) string {
	if modPath != "" && modPath != "." {
		return fmt.Sprintf("[%s] %s", modPath, text)
	}
	return text
}

func collapseTaskResults(raw []taskResult, multiModule bool) []analyzer.AnalysisResult {
	if !multiModule {
		out := make([]analyzer.AnalysisResult, len(raw))
		for i, tr := range raw {
			out[i] = tr.result
		}
		return out
	}

	order := make([]string, 0, len(raw))
	byName := make(map[string]*collapsedTaskGroup, len(raw))
	for _, tr := range raw {
		name := tr.result.Analyzer
		g, ok := byName[name]
		if !ok {
			g = &collapsedTaskGroup{name: name}
			byName[name] = g
			order = append(order, name)
		}
		g.absorb(tr)
	}

	out := make([]analyzer.AnalysisResult, 0, len(order))
	for _, name := range order {
		g := byName[name]
		res := analyzer.AnalysisResult{
			Analyzer: g.name,
			Issues:   g.issues,
		}
		switch {
		case len(g.errParts) > 0:
			res.Err = fmt.Errorf("%s", strings.Join(g.errParts, "; "))
		case g.anyCompleted:
			// 至少一个模块正常跑完，保持完成状态
		default:
			res.Skipped = true
			res.SkipReason = strings.Join(g.skipReasons, "; ")
			res.SkippedTools = g.skippedTools
		}
		out = append(out, res)
	}
	return out
}
