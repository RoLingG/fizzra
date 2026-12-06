package analyzer

import (
	"cmp"
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rolingg/fizzra/backend/internal/model"
)

// DefaultRegistry 构建含全部内置分析器的注册表
//
// 显式注册而不是用 init()，依赖关系集中在一处可见，测试也能只取一部分构建
// 注册表
func DefaultRegistry() *Registry {
	r := NewRegistry()
	r.Register(func() Analyzer { return NewCustomAnalyzer() })
	r.Register(func() Analyzer { return NewWailsAnalyzer() })
	r.Register(func() Analyzer { return NewMetricsAnalyzer() })
	r.Register(func() Analyzer { return NewGofmtAnalyzer() })
	r.Register(func() Analyzer { return NewGoVetAnalyzer() })
	r.Register(func() Analyzer { return NewGolangciAnalyzer() })
	r.Register(func() Analyzer { return NewStaticcheckAnalyzer() })
	r.Register(func() Analyzer { return NewGosecAnalyzer() })
	r.Register(func() Analyzer { return NewVulnerabilityAnalyzer() })
	r.Register(func() Analyzer { return NewDeadcodeAnalyzer() })
	r.Register(func() Analyzer { return NewRuffAnalyzer() })
	r.Register(func() Analyzer { return NewTyAnalyzer() })
	r.Register(func() Analyzer { return NewBanditAnalyzer() })
	r.Register(func() Analyzer { return NewOxlintAnalyzer() })
	r.Register(func() Analyzer { return NewTscAnalyzer() })
	r.Register(func() Analyzer { return NewBiomeAnalyzer() })
	r.Register(func() Analyzer { return NewKnipAnalyzer() })
	r.Register(func() Analyzer { return NewOsvScannerAnalyzer() })
	r.Register(func() Analyzer { return NewGitleaksAnalyzer() })
	r.Register(func() Analyzer { return NewShellcheckAnalyzer() })
	r.Register(func() Analyzer { return NewHadolintAnalyzer() })
	r.Register(func() Analyzer { return NewActionlintAnalyzer() })
	r.Register(func() Analyzer { return NewTrivyAnalyzer() })
	r.Register(func() Analyzer { return NewDepcruiseAnalyzer() })
	r.Register(func() Analyzer { return NewJscpdAnalyzer() })
	r.Register(func() Analyzer { return NewClippyAnalyzer() })
	r.Register(func() Analyzer { return NewRustfmtAnalyzer() })
	r.Register(func() Analyzer { return NewCargoAuditAnalyzer() })
	r.Register(func() Analyzer { return NewPmdAnalyzer() })
	r.Register(func() Analyzer { return NewSpotBugsAnalyzer() })
	r.Register(func() Analyzer { return NewRoslynatorAnalyzer() })
	r.Register(func() Analyzer { return NewCppcheckAnalyzer() })
	r.Register(func() Analyzer { return NewClangTidyAnalyzer() })
	r.Register(func() Analyzer { return NewPhpstanAnalyzer() })
	// 注册顺序不保留；每个分析器通过 Requires() 各自声明依赖
	return r
}

// Availability 探测装了哪些外部工具
//
// 界面用它解释某个分析器为什么没有结果，而不是让用户自己去猜是工具没装还是代码干净
type Availability struct {
	mu     sync.RWMutex
	runner Runner
	tools  map[string]ToolStatus
}

// ToolStatus 描述一个外部二进制
type ToolStatus struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
	Error     string `json:"error,omitempty"`
}

// NewAvailability 构建绑定到某个 runner 的探测器
func NewAvailability(runner Runner) *Availability {
	return &Availability{runner: runner, tools: map[string]ToolStatus{}}
}

// Probe 检查所有已注册分析器声明的每一个工具
func (a *Availability) Probe(registry *Registry) map[string]ToolStatus {
	a.mu.Lock()
	defer a.mu.Unlock()

	// 独立二进制与 npx 代理走 LookPath，形如 `python -m <module>` 的模块调用
	// 仅在直接二进制未命中时才做真实子进程校验，避免「装了 python 就误报 ruff 就绪」
	seen := map[string]bool{}
	a.tools = map[string]ToolStatus{}
	for _, factory := range registry.factoriesSnapshot() {
		an := factory()
		p, ok := an.(Probeable)
		if !ok {
			continue
		}
		cmds := p.ProbeCommands()
		directFound := false
		for _, cmd := range cmds {
			if len(cmd) == 0 || isModuleProbe(cmd) {
				continue
			}
			key := probeKey(cmd)
			if !seen[key] {
				seen[key] = true
				a.tools[key] = a.probeOne(cmd[0])
			}
			if !isNpxProxyProbe(cmd) && a.tools[key].Available {
				directFound = true
			}
		}
		if directFound {
			continue
		}
		for _, cmd := range cmds {
			if !isModuleProbe(cmd) {
				continue
			}
			key := probeKey(cmd)
			if seen[key] {
				continue
			}
			seen[key] = true
			a.tools[key] = a.probeModule(cmd)
			if a.tools[key].Available {
				break
			}
		}
	}

	for _, desc := range registry.Describe() {
		for _, tool := range desc.Requires {
			if seen[tool] {
				continue
			}
			seen[tool] = true
			a.tools[tool] = a.probeOne(tool)
		}
	}
	return a.snapshot()
}

// Reprobe 清空底层 runner 的路径缓存并重新探测全部工具（供运行时修改工具目录或手动刷新时调用）
func (a *Availability) Reprobe(registry *Registry) map[string]ToolStatus {
	if resetter, ok := a.runner.(interface{ ResetCache() }); ok {
		resetter.ResetCache()
	}
	return a.Probe(registry)
}

// factoriesSnapshot 返回已注册的构造函数，在锁内复制一份，这样探测器构建分析器时不必持锁
func (r *Registry) factoriesSnapshot() []Factory {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Factory, 0, len(r.order))
	for _, n := range r.order {
		out = append(out, r.factories[n])
	}
	return out
}

func (a *Availability) probeOne(tool string) ToolStatus {
	path, err := a.runner.LookPath(tool)
	if err != nil {
		return ToolStatus{Name: tool, Available: false, Error: err.Error()}
	}
	return ToolStatus{Name: tool, Available: true, Path: path}
}

const moduleProbeTimeout = 3 * time.Second

// probeModule 验证 `python -m <module>` 对应的模块是否真实可运行，而不只检查解释器是否在 PATH 上
func (a *Availability) probeModule(cmd []string) ToolStatus {
	key := probeKey(cmd)
	path, err := a.runner.LookPath(cmd[0])
	if err != nil {
		return ToolStatus{Name: key, Available: false, Error: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), moduleProbeTimeout)
	defer cancel()
	args := append(slices.Clone(cmd[1:]), "--version")
	if _, err := a.runner.Run(ctx, "", path, args...); err != nil {
		return ToolStatus{Name: key, Available: false, Error: err.Error()}
	}
	return ToolStatus{Name: key, Available: true, Path: path}
}

// probeKey 返回探测命令在 Availability.tools 中的缓存键
//
// 单参数命令与 npx 代理保持可执行文件名作键以兼容现有快照；
// 模块调用带完整命令作键，避免把解释器本身的存在等同于目标模块已安装
func probeKey(cmd []string) string {
	if len(cmd) == 0 {
		return ""
	}
	if isModuleProbe(cmd) {
		return strings.Join(cmd, " ")
	}
	return cmd[0]
}

// isModuleProbe 报告命令是否为语言解释器模块调用（如 python -m ruff）
func isModuleProbe(cmd []string) bool {
	return len(cmd) >= 3 && cmd[1] == "-m"
}

// isNpxProxyProbe 报告命令是否通过 npx 转发到被扫描项目的 node_modules/.bin
func isNpxProxyProbe(cmd []string) bool {
	return len(cmd) > 0 && cmd[0] == "npx"
}

// Snapshot 返回缓存的探测结果
func (a *Availability) Snapshot() map[string]ToolStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.snapshot()
}

func (a *Availability) snapshot() map[string]ToolStatus {
	out := make(map[string]ToolStatus, len(a.tools))
	maps.Copy(out, a.tools)
	return out
}

// probeAlternatives 返回分析器声明的备选命令，用默认的按名探测时返回 nil
func (r *Registry) probeAlternatives(name string) [][]string {
	r.mu.RLock()
	factory, ok := r.factories[name]
	r.mu.RUnlock()
	if !ok {
		return nil
	}
	if p, ok := factory().(Probeable); ok {
		return p.ProbeCommands()
	}
	return nil
}

// byName 返回以某名字注册的分析器，没有则返回 nil
//
// Readiness 用它去够那些不属于 Descriptor 的可选接口（Installable），Descriptor
// 是个纯数据结构，表达不了接口。返回 nil 是安全的，每个可选接口的辅助函数都
// 容忍它
func (r *Registry) byName(name string) Analyzer {
	r.mu.RLock()
	factory, ok := r.factories[name]
	r.mu.RUnlock()
	if !ok {
		return nil
	}
	return factory()
}

type probeOutcome int

const (
	probeUnavailable  probeOutcome = iota
	probeGlobalReady               // 独立二进制或已验证的语言模块可用
	probeProjectLocal              // 仅 npx 可用，实际运行依赖被扫描项目内的 node_modules
)

// evaluateProbes 区分全局真实可用、仅按项目可用与不可用三种探测结论
func evaluateProbes(alternatives [][]string, statuses map[string]ToolStatus) probeOutcome {
	hasNpxProxy := false
	for _, cmd := range alternatives {
		key := probeKey(cmd)
		if key == "" {
			continue
		}
		st, ok := statuses[key]
		if !ok || !st.Available {
			continue
		}
		if isNpxProxyProbe(cmd) {
			hasNpxProxy = true
			continue
		}
		return probeGlobalReady
	}
	if hasNpxProxy {
		return probeProjectLocal
	}
	return probeUnavailable
}

// allUnprobed 报告是否每个备选都从未被探测过，那是接线错误而不是工具缺失
func allUnprobed(alternatives [][]string, statuses map[string]ToolStatus) bool {
	for _, cmd := range alternatives {
		key := probeKey(cmd)
		if key == "" {
			continue
		}
		if _, ok := statuses[key]; ok {
			return false
		}
	}
	return true
}

// missingLabel 给出缺失项的名字，优先用用户会去搜的工具名，而不是碰巧运行它的
// 解释器
func missingLabel(desc Descriptor, alternatives [][]string) string {
	if len(desc.Requires) > 0 {
		return strings.Join(desc.Requires, ", ")
	}
	for _, cmd := range alternatives {
		if len(cmd) > 0 {
			return cmd[0]
		}
	}
	return desc.Name
}

// AnalyzerReadiness 描述某个分析器当前能不能跑
type AnalyzerReadiness struct {
	Descriptor
	// 所需工具缺失时 Ready 为 false
	Ready bool `json:"ready"`
	// ProjectLocal 表示全局未安装该工具，但可通过 npx 在目标项目的 node_modules 中按项目运行
	ProjectLocal bool `json:"projectLocal,omitempty"`
	// MissingTools 列出不可用的依赖项
	MissingTools []string `json:"missingTools"`
	// ProbeMissing 记录可用性从未被检查过
	ProbeMissing bool `json:"probeMissing,omitempty"`
	// InstallHint 是缺失工具的安装方法提示
	InstallHint string `json:"installHint,omitempty"`
	// Languages 列出该分析器适用的语言，空表示与语言无关
	Languages []string `json:"languages"`
}

// Readiness 把注册表的描述信息与可用性探测结果合到一起
//
// 没有探测结果的工具报告为不可用而不是可用。默认当成「就绪」时，探测缓存初始
// 为空，忘了先调 Probe 的调用点会让界面和 `fizzra analyzers` 声称所有分析器
// 就绪，而扫描静默跳过了其中四个。把「未知」报成「缺失」反而能让这个疏漏显形
//
// 声明了备选探测命令的分析器，只要任一备选能解析就算就绪，工具可能是作为
// 语言模块装的而不是独立二进制，报它缺失会与实际扫描行为相矛盾
func Readiness(registry *Registry, avail *Availability) []AnalyzerReadiness {
	statuses := avail.Snapshot()
	out := make([]AnalyzerReadiness, 0)

	for _, desc := range registry.Describe() {
		item := AnalyzerReadiness{Descriptor: desc, Ready: true, MissingTools: []string{}}

		// 界面据此只列出适用于当前语言的分析器
		if an := registry.byName(desc.Name); an != nil {
			item.Languages = AnalyzerLanguages(an)
			if item.Languages == nil {
				item.Languages = []string{}
			}
		}

		// 一旦确定分析器不可用就置位，末尾针对未探测的情况再置一次，
		// 因为从用户角度看那样同样是不可用，尽管并没有发现什么东西缺失
		hint := analyzerInstallHint(registry.byName(desc.Name))

		if alternatives := registry.probeAlternatives(desc.Name); len(alternatives) > 0 {
			switch evaluateProbes(alternatives, statuses) {
			case probeGlobalReady:
				// 保持 Ready=true, ProjectLocal=false
			case probeProjectLocal:
				item.ProjectLocal = true
			default:
				item.Ready = false
				item.MissingTools = append(item.MissingTools, missingLabel(desc, alternatives))
				item.ProbeMissing = allUnprobed(alternatives, statuses)
				item.InstallHint = hint
			}
			out = append(out, item)
			continue
		}

		for _, tool := range desc.Requires {
			st, probed := statuses[tool]
			switch {
			case !probed:
				// 从未探测过则如实说明原因
				item.Ready = false
				item.MissingTools = append(item.MissingTools, tool+" (not probed)")
				item.ProbeMissing = true
			case !st.Available:
				item.Ready = false
				item.MissingTools = append(item.MissingTools, tool)
			}
		}
		if !item.Ready {
			item.InstallHint = hint
		}
		out = append(out, item)
	}

	// 全局就绪在前，按项目可用其次，缺失在后；同组按名字排序
	slices.SortStableFunc(out, func(a, b AnalyzerReadiness) int {
		return cmp.Or(
			cmp.Compare(readinessSortRank(a), readinessSortRank(b)),
			cmp.Compare(a.Name, b.Name),
		)
	})
	return out
}

func readinessSortRank(a AnalyzerReadiness) int {
	if !a.Ready {
		return 2
	}
	if a.ProjectLocal {
		return 1
	}
	return 0
}

// ReadinessForLanguage 只返回对该语言有效的分析器的就绪情况
//
// Readiness 报的是「这台机器上装了哪些工具」，与项目无关。
// 而一次扫描真正要跑的只是其中一部分，其他语言的工具在非对应语言项目上会被正常跳过，
// 把两者混在一起，界面过多列出缺失工具，让真正缺的工具无法一眼看出
//
// 所以调用方在「扫描前这个项目缺什么」这个问题上应该用这个函数，而不是 Readiness
func ReadinessForLanguage(registry *Registry, avail *Availability, lang string) []AnalyzerReadiness {
	all := Readiness(registry, avail)
	out := make([]AnalyzerReadiness, 0, len(all))
	for _, item := range all {
		if AppliesToLanguage(registry.byName(item.Name), lang) {
			out = append(out, item)
		}
	}
	return out
}

// ReadinessForProject 只返回对指定语言与框架有效的分析器的就绪情况
func ReadinessForProject(registry *Registry, avail *Availability, lang, kind string) []AnalyzerReadiness {
	all := Readiness(registry, avail)
	out := make([]AnalyzerReadiness, 0, len(all))
	for _, item := range all {
		if AppliesToProject(registry.byName(item.Name), lang, kind) {
			out = append(out, item)
		}
	}
	return out
}

// ReadinessInProject 在按语言过滤之外，再让实现了 ProjectScoped 的分析器用项目
// 自身的条件重新判定一次可用性
//
// 这一层是必要的，因为 Availability 的探测是全局的，它看到 npx 在 PATH 上，便认为
// biome 与 tsc 就绪，而这两个真正要跑的东西只存在于项目自己的 node_modules 里。
// 不修正的话，预检会对一个没装 biome 的项目报告「一切就绪」，用户点下扫描才提示「工具缺失」
//
// 判定是双向的，ProjectScoped 说不可用就一定不可用，即使全局探测说就绪
func ReadinessInProject(registry *Registry, avail *Availability, lang, kind, projectPath string) []AnalyzerReadiness {
	out := ReadinessForProject(registry, avail, lang, kind)
	var runner Runner
	if avail != nil {
		runner = avail.runner
	}
	for i := range out {
		an := registry.byName(out[i].Name)
		ps, ok := an.(ProjectScoped)
		if !ok {
			// 非 ProjectScoped 分析器若全局未命中，再检查被扫描项目内是否自带了二进制
			// （<project>/tools/、<project>/bin/ 或 <project>/ 根目录）
			if !out[i].Ready && projectProvidesAnalyzer(an, out[i].Requires, projectPath) {
				out[i].Ready = true
				out[i].MissingTools = []string{}
				out[i].ProbeMissing = false
				out[i].InstallHint = ""
			}
			continue
		}
		if ps.AvailableIn(projectPath, runner) {
			// 项目里有它能用的东西，就覆盖全局探测的否定结论。
			// 例如 PHPStan 就需要这一条探测
			out[i].Ready = true
			out[i].ProjectLocal = false
			out[i].MissingTools = []string{}
			out[i].ProbeMissing = false
			out[i].InstallHint = ""
			continue
		}
		// 项目的判断更具体，工具没装就不可用，不管 PATH 上有什么
		out[i].Ready = false
		out[i].ProjectLocal = false
		out[i].ProbeMissing = false
		if len(out[i].MissingTools) == 0 {
			out[i].MissingTools = out[i].Requires
		}
		if out[i].InstallHint == "" {
			out[i].InstallHint = analyzerInstallHint(an)
		}
	}
	return out
}

// AppliesToModules 报告分析器是否适用于任一已配置的模块
func AppliesToModules(a Analyzer, modules []model.ProjectModule) bool {
	if len(modules) == 0 {
		return true
	}
	for _, m := range modules {
		if AppliesToProject(a, m.Language, m.Kind) {
			return true
		}
	}
	return false
}

// NewForModules 实例化指定的分析器中适用于任一模块的那些
//
// 未知名称即使会被过滤掉也仍然报错，避免配置里的拼写错误被模块筛选吞掉
func (r *Registry) NewForModules(names []string, modules []model.ProjectModule) ([]Analyzer, error) {
	all, err := r.New(names)
	if err != nil {
		return all, err
	}
	out := make([]Analyzer, 0, len(all))
	for _, a := range all {
		if AppliesToModules(a, modules) {
			out = append(out, a)
		}
	}
	return out, nil
}

// ReadinessInModules 返回多模块项目中所有适用分析器的合并就绪状态
//
// 每个模块在自身子目录下判定 ProjectScoped 工具（如 frontend/node_modules/.bin/tsc），
// 同一分析器在多个模块中出现时，只要任一模块具备运行条件即记为就绪
func ReadinessInModules(registry *Registry, avail *Availability, repoRoot string, modules []model.ProjectModule) []AnalyzerReadiness {
	if len(modules) == 0 {
		return ReadinessInProject(registry, avail, model.LanguageGo, "", repoRoot)
	}
	if len(modules) == 1 && (modules[0].Path == "" || modules[0].Path == ".") {
		return ReadinessInProject(registry, avail, modules[0].Language, modules[0].Kind, repoRoot)
	}

	byName := make(map[string]AnalyzerReadiness)
	for _, mod := range modules {
		modDir := repoRoot
		if repoRoot != "" && mod.Path != "" && mod.Path != "." {
			modDir = filepath.Join(repoRoot, filepath.FromSlash(mod.Path))
		}
		for _, item := range ReadinessInProject(registry, avail, mod.Language, mod.Kind, modDir) {
			existing, seen := byName[item.Name]
			if !seen {
				byName[item.Name] = item
				continue
			}
			// 任一模块可用即覆盖先前的不可用状态，避免跨语言分析器或同语言多模块误报缺失
			if readinessSortRank(item) < readinessSortRank(existing) {
				byName[item.Name] = item
			}
		}
	}

	out := make([]AnalyzerReadiness, 0, len(byName))
	for _, item := range byName {
		out = append(out, item)
	}
	slices.SortStableFunc(out, func(a, b AnalyzerReadiness) int {
		return cmp.Or(
			cmp.Compare(readinessSortRank(a), readinessSortRank(b)),
			cmp.Compare(a.Name, b.Name),
		)
	})
	return out
}

// ---------------------------------------------------------------------------
// 聚合
// ---------------------------------------------------------------------------

// Aggregate 合并各分析器的问题，做归一化和去重
//
// 去重很重要，因为内置规则集与外部 linter 是有意重叠的（见 rule/builtin.go）。
// 同一行以两个名字报两遍会让问题列表没法用，所以按（文件、行、规则族）取最高严重级别，并记下重叠的分析器
func Aggregate(results []AnalysisResult) []Issue {
	byFingerprint := map[string]int{} // key -> index into out
	var out []Issue

	for _, result := range results {
		for _, issue := range result.Issues {
			issue.Analyzer = firstNonEmptyStr(issue.Analyzer, result.Analyzer)
			if issue.Severity == "" {
				issue.Severity = SeverityWarning
			}
			issue.Message = trimMessage(issue.Message)

			key := dedupeKey(issue)
			if idx, seen := byFingerprint[key]; seen {
				// 取两者中更严重的，消息取更长的那个（通常也更具体）
				if severityRank(issue.Severity) < severityRank(out[idx].Severity) {
					out[idx].Severity = issue.Severity
				}
				if len(issue.Message) > len(out[idx].Message) && issue.Analyzer == "custom" {
					out[idx].Message = issue.Message
				}
				if out[idx].Advice == "" {
					out[idx].Advice = issue.Advice
				}
				continue
			}
			byFingerprint[key] = len(out)
			out = append(out, issue)
		}
	}

	// 先严重级别，再文件，再行号
	slices.SortStableFunc(out, func(a, b Issue) int {
		return cmp.Or(
			cmp.Compare(severityRank(a.Severity), severityRank(b.Severity)),
			cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line),
		)
	})
	return out
}

// dedupeKey 把指向同一行、同一规则的问题合并到一起
//
// 规则名要做归一化，因为不同工具对同一个检查的写法不同（比如 "errcheck" 和 "G104" 描述的都是未处理的错误）
func dedupeKey(i Issue) string {
	return i.File + ":" + itoa(i.Line) + ":" + normalizeRuleFamily(i.Rule)
}

// ruleFamilies 把各工具特有的规则标识映射到共享的家族，重叠的发现因此能合并
//
// 只列真正需要改名的。家族名本身不写进来——normalizeRuleFamily 找不到时原样
// 返回，写一条 a: a 是多余的，还会让 gosec 的 G101 把 key 当成凭据
var ruleFamilies = map[string]string{
	// 未处理的错误
	"errcheck":      "unchecked-error",
	"g104":          "unchecked-error",
	"ignored-error": "unchecked-error",
	// 硬编码凭据
	"g101": "hardcoded-credential",
	// 弱加密
	"g401": "weak-crypto",
	"g501": "weak-crypto",
	"g502": "weak-crypto",
	"g505": "weak-crypto",
	// 注入
	"g201":                   "sql-injection",
	"g202":                   "sql-injection",
	"sql-string-concat":      "sql-injection",
	"g204":                   "command-injection",
	"exec-command-injection": "command-injection",
	// 路径处理
	"g304": "path-traversal",
	// TLS
	"g402": "insecure-tls",
	// 格式
	"gofmt": "formatting",
	// Python ruff (S*) 与 bandit (B*) 重叠的核心安全规则去重
	"s102": "py-exec",
	"b102": "py-exec",
	"s301": "py-pickle",
	"b301": "py-pickle",
	"s302": "py-marshal",
	"b302": "py-marshal",
	"s307": "py-eval",
	"b307": "py-eval",
	"s501": "insecure-tls",
	"b501": "insecure-tls",
	"s506": "py-unsafe-yaml",
	"b506": "py-unsafe-yaml",
	"s602": "command-injection",
	"b602": "command-injection",
	"s605": "command-injection",
	"b605": "command-injection",
	"s608": "sql-injection",
	"b608": "sql-injection",
	"s701": "py-jinja-autoescape",
	"b701": "py-jinja-autoescape",
	"s702": "py-mako-templates",
	"b702": "py-mako-templates",
}

func normalizeRuleFamily(rule string) string {
	lower := lowerASCII(rule)
	if family, ok := ruleFamilies[lower]; ok {
		return family
	}
	return lower
}

func severityRank(s string) int {
	return model.ParseSeverity(s).Rank()
}

func trimMessage(s string) string {
	// 工具会在消息里塞换行和文件前缀，只保留第一行
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return trimSpace(s[:i])
		}
	}
	if len(s) > 500 {
		return trimSpace(s[:500]) + "..."
	}
	return trimSpace(s)
}

// 小工具函数保持本地，本文件因此除 model 和 sort 之外没有别的依赖

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func lowerASCII(s string) string {
	return strings.ToLower(s)
}

func trimSpace(s string) string {
	return strings.TrimSpace(s)
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
