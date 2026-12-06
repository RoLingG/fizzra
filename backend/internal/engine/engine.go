// Package engine 负责单次分析的完整执行流程与实时进度广播
//
// 从 internal/service 独立出来，使调度队列 task 可以单向回调 engine，
// 避免 service、task 与 engine 之间出现包级逻辑循环
package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/config"
	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/quality"
	"github.com/rolingg/fizzra/backend/internal/rule"
	"github.com/rolingg/fizzra/backend/internal/store"
)

// Engine 执行一次完整的分析，依次加载项目、准备源码、运行分析器、聚合发现、
// 评分、评估门禁并落库
//
// 单次调用是同步的，状态只属于这一次分析，任务队列可以并发跑多个实例而无需协调
type Engine struct {
	Data     store.Data
	Cfg      *config.Config
	Log      *slog.Logger
	Registry *analyzer.Registry

	// ruleMu 保护按语言缓存的规则引擎表
	//
	// 规则引擎的注释、字符串和循环作用域过滤器都依赖具体语言的语法，每种语言各需一个实例。
	// 按语言分别缓存可以避免多模块扫描或并发多语言扫描时反复重建规则引擎
	ruleMu      sync.RWMutex
	ruleEngines map[string]*rule.Engine

	// progress 和 stage 按分析 ID 记录进度与当前步骤，供界面在长时间扫描中轮询，
	// 避免反复读数据库
	progressMu sync.RWMutex
	progress   map[string]int
	stage      map[string]string

	// Events 广播扫描状态变化，界面据此实时更新
	Events *EventHub
}

// New 构建分析引擎
func New(data store.Data, cfg *config.Config, log *slog.Logger, registry *analyzer.Registry) *Engine {
	return &Engine{
		Data:        data,
		Cfg:         cfg,
		Log:         log,
		Registry:    registry,
		ruleEngines: map[string]*rule.Engine{},
		progress:    map[string]int{},
		stage:       map[string]string{},
		Events:      NewEventHub(),
	}
}

// ReloadRules 从数据库清空并重建规则引擎。启动时调用，规则增删改或启停后也要调用
//
// 预热 Go 语法的引擎，其余语言在首次扫描到时按需编译并缓存，见 ruleEngineForLanguage
func (e *Engine) ReloadRules() error {
	e.ruleMu.Lock()
	e.ruleEngines = map[string]*rule.Engine{}
	e.ruleMu.Unlock()
	return e.reloadRulesForLanguage(model.LanguageGo)
}

// reloadRulesForLanguage 用某语言的语法编译已启用的规则并写入语言缓存
func (e *Engine) reloadRulesForLanguage(language string) error {
	rules, err := e.Data.Rules().ListEnabled()
	if err != nil {
		return fmt.Errorf("load rules: %w", err)
	}

	compiled := rule.New(rules,
		rule.WithMinSeverity(model.SeverityInfo),
		rule.WithLanguage(language),
	)
	for _, skipped := range compiled.Skipped() {
		e.Log.Warn("rule skipped: invalid pattern", "err", skipped)
	}

	e.ruleMu.Lock()
	if e.ruleEngines == nil {
		e.ruleEngines = map[string]*rule.Engine{}
	}
	e.ruleEngines[language] = compiled
	e.ruleMu.Unlock()

	e.Log.Info("rule engine reloaded", "rules", compiled.Len(), "language", language)
	return nil
}

// ruleEngineForLanguage 返回适配该语言的规则引擎，缓存命中时直接复用
//
// 过滤器依赖具体语法，在 Python 项目上沿用 Go 编译的引擎会出错：Python 没有花括号，
// 循环嵌套永远不收敛，第一个 for 之后的每一行都会被判为循环体内
func (e *Engine) ruleEngineForLanguage(language string) (*rule.Engine, error) {
	if language == "" {
		language = model.LanguageGo
	}

	e.ruleMu.RLock()
	cached := e.ruleEngines[language]
	e.ruleMu.RUnlock()

	if cached != nil {
		return cached, nil
	}

	if err := e.reloadRulesForLanguage(language); err != nil {
		return nil, err
	}

	e.ruleMu.RLock()
	defer e.ruleMu.RUnlock()
	return e.ruleEngines[language], nil
}

// ruleAdapter 把 rule.Engine 适配成分析器的 RuleEvaluator，分析器包因此不必
// 依赖 rule 和 model
type ruleAdapter struct{ inner *rule.Engine }

func (a ruleAdapter) Evaluate(relPath string, content []byte) []analyzer.RuleMatch {
	matches := a.inner.Evaluate(relPath, content)
	out := make([]analyzer.RuleMatch, 0, len(matches))
	for _, m := range matches {
		out = append(out, analyzer.RuleMatch{
			Rule:     m.Rule,
			Severity: string(m.Severity),
			Message:  m.Message,
			Advice:   m.Advice,
			Fix: analyzer.FixExample{
				Before:   m.Fix.Before,
				After:    m.Fix.After,
				Note:     m.Fix.Note,
				Language: m.Fix.Language,
			},
			File:   m.File,
			Line:   m.Line,
			Column: m.Column,
			Code:   m.Code,
		})
	}
	return out
}

func (a ruleAdapter) Len() int { return a.inner.Len() }

func (a ruleAdapter) Skipped() []error { return a.inner.Skipped() }

func (a ruleAdapter) AppliesTo(relPath string) bool { return a.inner.AppliesTo(relPath) }

// Progress 返回某次分析当前的百分比和所处步骤
func (e *Engine) Progress(analysisID string) (int, string) {
	e.progressMu.RLock()
	defer e.progressMu.RUnlock()
	return e.progress[analysisID], e.stage[analysisID]
}

func (e *Engine) setProgress(analysisID, projectID string, percent int, stage string) {
	e.progressMu.Lock()
	e.progress[analysisID] = percent
	e.stage[analysisID] = stage
	e.progressMu.Unlock()

	e.Events.Publish(ScanEvent{
		Type:       "progress",
		AnalysisID: analysisID,
		ProjectID:  projectID,
		Status:     model.StatusRunning,
		Progress:   percent,
		Stage:      stage,
	})
}

func (e *Engine) clearProgress(analysisID string) {
	e.progressMu.Lock()
	delete(e.progress, analysisID)
	delete(e.stage, analysisID)
	e.progressMu.Unlock()
}

// RunAnalysis 实现任务队列的 Runner 接口，是对 Run 的薄包装，队列因此只依赖
// 单个方法
func (e *Engine) RunAnalysis(ctx context.Context, analysisID string) error {
	return e.Run(ctx, analysisID)
}

// Run 执行 analysisID 所指的那次分析
func (e *Engine) Run(ctx context.Context, analysisID string) error {
	analysis, err := e.Data.Analyses().Get(analysisID)
	if err != nil {
		return fmt.Errorf("load analysis %s: %w", analysisID, err)
	}
	project, err := e.Data.Projects().Get(analysis.ProjectID)
	if err != nil {
		return fmt.Errorf("load project %s: %w", analysis.ProjectID, err)
	}

	started := time.Now()
	if analysis.Status != model.StatusCanceling {
		analysis.Status = model.StatusRunning
	}
	analysis.StartedAt = started
	analysis.Progress = 0
	if err := e.Data.Analyses().Update(analysis); err != nil {
		return err
	}
	e.setProgress(analysisID, project.ID, 0, "starting")
	defer e.clearProgress(analysisID)

	log := e.Log.With("analysis", analysis.ID, "project", project.Name)

	finish := func(a *model.Analysis, runErr error) error {
		a.FinishedAt = new(time.Now())
		a.DurationMS = time.Since(started).Milliseconds()
		a.Progress = 100
		switch {
		case runErr == nil:
			a.Status = model.StatusSuccess
		case errors.Is(runErr, context.Canceled):
			// 用户主动停下的和出错的不是一回事，界面要分开显示
			a.Status = model.StatusCanceled
			a.Error = ""
		default:
			a.Status = model.StatusFailed
			a.Error = failureDetail(runErr)
		}
		e.setProgress(analysisID, project.ID, 100, "done")
		if err := e.Data.Analyses().Update(a); err != nil {
			log.Error("failed to persist analysis", "err", err)
		}
		// 广播完成事件，界面据此刷新项目状态
		e.Events.Publish(ScanEvent{
			Type:       "finished",
			AnalysisID: analysisID,
			ProjectID:  project.ID,
			Status:     a.Status,
			Progress:   100,
			Stage:      "done",
		})
		return runErr
	}

	// 整次运行只取一次配置与门禁快照，中途用户修改系统设置或项目设置时，
	// 本次扫描仍沿用启动时的口径，修改统一在下次扫描生效
	scan := e.Cfg.ScanSnapshot()
	gate, err := e.gateFor(project.ID)
	if err != nil {
		log.Warn("could not load quality gate, using defaults", "err", err)
		gate = quality.DefaultGate()
	}

	// 整次运行的预算，卡住的外部工具不能长期占用 worker
	runCtx, cancel := context.WithTimeout(ctx, scan.Timeout)
	defer cancel()

	e.setProgress(analysisID, project.ID, 5, "preparing sources")
	projectPath, err := e.prepareSources(runCtx, project, log)
	if err != nil {
		return finish(analysis, fmt.Errorf("prepare sources: %w", err))
	}
	analysis.Path = projectPath

	e.setProgress(analysisID, project.ID, 10, "indexing files")
	rootFileSet, err := analyzer.NewFileSetWithIgnores(projectPath, project.IgnorePaths)
	if err != nil {
		return finish(analysis, fmt.Errorf("index project files: %w", err))
	}
	log.Info("project indexed", "files", len(rootFileSet.All()))

	runner := analyzer.NewExecRunner(e.Log, scan.PerToolTimeout)
	modules := project.EffectiveModules()

	applicableNames, excluded, err := e.resolveModulesAnalyzers(scan, analysis, modules)
	if err != nil {
		// 记下为什么什么都没跑。只返回错误会把分析标为失败却丢掉细节，而没有原因的
		// 失败与崩溃无法区分。读者需要知道分析器存在，只是都不适用于当前项目的语言
		if skipped := e.skippedForModules(modules); len(skipped) > 0 {
			analysis.Incomplete = true
			analysis.NoAnalyzerRan = true
			analysis.SkippedAnalyzers = skipped
			reasons := make([]string, len(skipped))
			for i, name := range skipped {
				reasons[i] = name + ": " + err.Error()
			}
			analysis.SkipReasons = reasons
		}
		return finish(analysis, err)
	}

	tasks, multiModule, err := e.buildAnalyzerTasks(
		runCtx, project, projectPath, rootFileSet, runner, scan, modules, applicableNames, log,
	)
	if err != nil {
		return finish(analysis, err)
	}

	allLangs := uniqueModuleLanguages(modules)
	results, metrics, timings, droppedTests := e.runTasks(
		runCtx, projectPath, scan, tasks, multiModule, project.IgnoreTests, allLangs, analysisID, project.ID,
	)

	// 取消或超时后不再往下走。分析器把 ctx 错误记在自己身上，但那只是
	// 「这个分析器失败了」，整次运行还得自己认领，否则取消会被记成成功
	if err := runCtx.Err(); err != nil {
		return finish(analysis, err)
	}

	// 被语言过滤掉的名字并入 results，下面的跳过统计只需遍历一份列表。
	// 它们标记为 Skipped 且不携带发现，不影响评分和问题列表
	results = append(results, excluded...)

	e.setProgress(analysisID, project.ID, 80, "saving results")
	merged := analyzer.Aggregate(results)
	beforeIgnored := len(merged)
	merged = analyzer.FilterOutIgnoredIssues(rootFileSet, merged)
	if dropped := beforeIgnored - len(merged); dropped > 0 {
		log.Info("filtered issues in ignored paths", "dropped", dropped)
	}
	if droppedTests > 0 {
		log.Info("filtered issues in test files", "dropped", droppedTests)
	}

	// 落库前对照项目历史标记新增与既有
	baseline, err := e.Data.Issues().FingerprintsByProject(project.ID, 20)
	if err != nil {
		log.Warn("could not load issue baseline", "err", err)
		baseline = map[string]struct{}{}
	}

	// 非正的上限表示不限制，Engine 也可能被直接构造而不经过 config.Load
	maxIssues := scan.MaxIssues
	truncated := maxIssues > 0 && len(merged) > maxIssues
	if truncated {
		merged = merged[:maxIssues]
	}

	records := make([]model.Issue, 0, len(merged))
	for _, issue := range merged {
		records = append(records, e.toRecord(issue, analysis, project, baseline))
	}
	if err := e.Data.Issues().BatchCreate(records); err != nil {
		return finish(analysis, fmt.Errorf("save issues: %w", err))
	}

	e.setProgress(analysisID, project.ID, 92, "scoring")

	// 传递依赖的发现默认不计入评分，是否放行由各分析器的 scoredTransitive 决定。
	// 命令行走的是同一个函数，两条路径因此给出同一个分数
	scoredIssues := quality.ScoredIssues(records, func(name string) bool {
		flag, err := scan.ScanFlag(name, "scoredTransitive", false)
		return err == nil && flag
	})

	scoreInput := quality.Input{
		Issues:  scoredIssues,
		Metrics: metrics,
		Loc:     metrics.CodeLines,
	}
	scoreResult := quality.Score(scoreInput, quality.DefaultWeights(), quality.DefaultThresholds())

	gateResult := quality.Evaluate(gate, scoreResult, scoreInput)

	analysis.Metrics = metrics
	analysis.AnalyzerTimings = timings
	analysis.Score = scoreResult.Score
	analysis.GateStatus = gateResult.Status
	analysis.GateReason = gateResult.Reason
	analysis.TotalIssues = len(records)
	analysis.CriticalIssues = countSeverity(records, model.SeverityCritical)
	analysis.ErrorIssues = countSeverity(records, model.SeverityError)
	analysis.WarningIssues = countSeverity(records, model.SeverityWarning)
	analysis.InfoIssues = countSeverity(records, model.SeverityInfo)
	analysis.Analyzers = applicableNames

	// 运行本身成功时，Error 字段兼作诊断通道，记录被跳过的分析器
	if diag := summarizeDiagnostics(results); diag != "" {
		analysis.Error = diag
	}

	if err := e.Data.Projects().SetLastAnalysis(project.ID, analysis.ID); err != nil {
		log.Warn("could not update project last analysis", "err", err)
	}

	// 启动之后报错的分析器与没装工具不同，它的发现缺失，评分因证据不足而被抬高，
	// 这时报通过比不报更糟。已经开始失败的门禁保持原状态与原因，否决只作用于通过
	var failed []string
	var reasons []string
	var logParts []string
	for _, r := range results {
		if r.Err == nil {
			continue
		}
		failed = append(failed, r.Analyzer)
		reasons = append(reasons, r.Err.Error())
		logParts = append(logParts, fmt.Sprintf("%s: %v", r.Analyzer, r.Err))
	}
	if len(failed) > 0 {
		analysis.Incomplete = true
		analysis.FailedAnalyzers = failed
		analysis.FailureReasons = reasons
		log.Warn("some analyzers failed", "failures", strings.Join(logParts, "; "))

		if gateResult.Passed {
			gateResult.Passed = false
			gateResult.Status = model.GateFailed
			gateResult.Reason = fmt.Sprintf(
				"%d analyzer(s) failed, so this scan is incomplete and cannot be trusted to pass. %s",
				len(failed), firstFailureDetail(failed))
			analysis.GateStatus = gateResult.Status
			analysis.GateReason = gateResult.Reason
		}
	}

	// 把每个分析器的结局归成三类：失败、跳过、完成
	//
	// 失败说明分析器坏了，跳过说明它正确地退出了，完成才可能算作检查过代码。
	// 指标分析器度量规模与重复度，找不出缺陷，所以单独归到 measured
	var skipped []string
	var skipReasons []string
	inspected, measured := 0, 0
	completed := 0
	for _, r := range results {
		switch {
		case r.Err != nil:
			// 失败的不算检查过，它没有产生可信的结论
			continue
		case r.Skipped:
			skipped = append(skipped, r.Analyzer)
			if r.SkipReason != "" {
				skipReasons = append(skipReasons, fmt.Sprintf("%s: %s", r.Analyzer, r.SkipReason))
			}
		default:
			completed++
			if findsProblems(r.Analyzer) {
				inspected++
			} else {
				measured++
			}
		}
	}
	// 只数成功跑完的，CI 的 --allow-skipped 靠它区分「度量跑了、检查跳过了」和「一个都没跑」
	analysis.AnalyzersCompleted = completed

	// 每次扫描都记录跳过，否则漏掉半数检查的扫描与跑全了却没问题的无法区分
	if len(skipped) > 0 {
		analysis.SkippedAnalyzers = skipped
		analysis.SkipReasons = skipReasons
		analysis.SkippedTools = dedupeTools(results)
	}

	// 没有任何分析器去找过问题，评分就不可信
	//
	// 有分析器失败时走上面那段，那里说的是「哪个分析器坏了」，读者要做的准备不同
	if inspected == 0 && len(skipped) > 0 && len(failed) == 0 {
		analysis.Incomplete = true
		analysis.NoAnalyzerRan = true
		log.Warn("no analyzer inspected the code", "skipped", strings.Join(skipped, ", "), "measuring", measured)

		if gateResult.Passed && measured == 0 {
			// 什么都没跑，分数没有依据
			gateResult.Passed = false
			gateResult.Status = model.GateFailed
			gateResult.Reason = fmt.Sprintf(
				"no analyzer ran, so nothing was checked and the score means nothing. "+
					"%d analyzer(s) skipped: %s",
				len(skipped), firstFailureDetail(skipped))
			analysis.GateStatus = gateResult.Status
			analysis.GateReason = gateResult.Reason
		} else if gateResult.Passed {
			// 有度量没有检查，分数只反映规模，不构成通过结论
			gateResult.Passed = false
			gateResult.Status = model.GateFailed
			gateResult.Reason = fmt.Sprintf(
				"no analyzer inspected the code, so this score reflects size and duplication only — "+
					"no bug, security or style check ran. %d analyzer(s) skipped: %s",
				len(skipped), firstFailureDetail(skipped))
			analysis.GateStatus = gateResult.Status
			analysis.GateReason = gateResult.Reason
		}
	}

	log.Info("analysis complete",
		"score", scoreResult.Score,
		"grade", scoreResult.Grade,
		"issues", len(records),
		"gate", gateResult.Status,
		"incomplete", analysis.Incomplete,
		"skipped", len(skipped),
		"modules", len(modules),
		"duration", time.Since(started).Round(time.Millisecond),
		"truncated", truncated,
	)

	return finish(analysis, nil)
}

// buildAnalyzerTasks 按单模块或多模块布局构造本次扫描的全部执行单元
func (e *Engine) buildAnalyzerTasks(
	runCtx context.Context,
	project *model.Project,
	projectPath string,
	rootFileSet *analyzer.FileSet,
	runner analyzer.Runner,
	scan config.ScanConfig,
	modules []model.ProjectModule,
	applicableNames []string,
	log *slog.Logger,
) ([]analyzerTask, bool, error) {
	optionsFn := func(analyzerName, key string) (string, bool) {
		opts, ok := scan.AnalyzerOptions[analyzerName]
		if !ok {
			return "", false
		}
		value, ok := opts[key]
		return value, ok
	}

	// 单模块且指向根目录时沿用极简路径，零额外目录遍历
	if len(modules) == 1 && (modules[0].Path == "" || modules[0].Path == ".") {
		mod := modules[0]
		ruleEng, err := e.ruleEngineForLanguage(mod.Language)
		if err != nil {
			return nil, false, err
		}
		actx := &analyzer.Context{
			Context:         runCtx,
			ProjectPath:     projectPath,
			ProjectName:     project.Name,
			ProjectKind:     mod.Kind,
			ProjectLanguage: mod.Language,
			Root:            e.Cfg.Workspace.Root,
			Log:             log,
			ToolTimeout:     scan.PerToolTimeout,
			Runner:          runner,
			Files:           rootFileSet,
			Offline:         scan.Offline,
			IgnoreTests:     project.IgnoreTests,
			Options:         optionsFn,
		}
		if ruleEng != nil {
			actx.Rules = ruleAdapter{inner: ruleEng}
		}

		instances, err := e.Registry.New(applicableNames)
		if err != nil {
			return nil, false, fmt.Errorf("resolve analyzers: %w", err)
		}
		tasks := make([]analyzerTask, 0, len(instances))
		for _, a := range instances {
			tasks = append(tasks, analyzerTask{
				analyzer: a,
				actx:     actx,
				modPath:  ".",
				modLang:  mod.Language,
			})
		}
		return tasks, false, nil
	}

	// 多模块或单子目录模块：跨语言基础设施分析器在仓库根跑一次，各语言分析器、custom 与 metrics 按模块跑
	rootActx := &analyzer.Context{
		Context:         runCtx,
		ProjectPath:     projectPath,
		ProjectName:     project.Name,
		ProjectKind:     project.Kind,
		ProjectLanguage: project.Language,
		Root:            e.Cfg.Workspace.Root,
		Log:             log,
		ToolTimeout:     scan.PerToolTimeout,
		Runner:          runner,
		Files:           rootFileSet,
		Offline:         scan.Offline,
		IgnoreTests:     project.IgnoreTests,
		Options:         optionsFn,
	}

	var tasks []analyzerTask
	rootHandled := make(map[string]bool)

	probes, err := e.Registry.New(applicableNames)
	if err != nil {
		return nil, true, fmt.Errorf("resolve analyzers: %w", err)
	}
	for _, a := range probes {
		if isRootScopedAnalyzer(a) {
			rootHandled[a.Name()] = true
			tasks = append(tasks, analyzerTask{
				analyzer: a,
				actx:     rootActx,
				modPath:  ".",
				isRoot:   true,
			})
		}
	}

	for _, mod := range modules {
		modAbs := projectPath
		if mod.Path != "" && mod.Path != "." {
			modAbs = filepath.Join(projectPath, filepath.FromSlash(mod.Path))
		}
		excludes := excludeSubdirsFor(mod.Path, modules)
		var modFiles *analyzer.FileSet
		if (mod.Path == "" || mod.Path == ".") && len(excludes) == 0 {
			modFiles = rootFileSet
		} else {
			modFiles, err = analyzer.NewSubFileSet(projectPath, mod.Path, project.IgnorePaths, excludes)
			if err != nil {
				return nil, true, fmt.Errorf("index module %q: %w", mod.Path, err)
			}
		}

		ruleEng, err := e.ruleEngineForLanguage(mod.Language)
		if err != nil {
			return nil, true, err
		}

		modLog := log.With("module", mod.Path, "language", mod.Language)
		modActx := &analyzer.Context{
			Context:         runCtx,
			ProjectPath:     modAbs,
			ProjectName:     project.Name,
			ProjectKind:     mod.Kind,
			ProjectLanguage: mod.Language,
			Root:            e.Cfg.Workspace.Root,
			Log:             modLog,
			ToolTimeout:     scan.PerToolTimeout,
			Runner:          runner,
			Files:           modFiles,
			Offline:         scan.Offline,
			IgnoreTests:     project.IgnoreTests,
			Options:         optionsFn,
		}
		if ruleEng != nil {
			modActx.Rules = ruleAdapter{inner: ruleEng}
		}

		for _, name := range applicableNames {
			if rootHandled[name] {
				continue
			}
			// 每个模块必须拿到全新实例（例如 MetricsAnalyzer 内部持有单次运行快照）
			inst, err := e.Registry.New([]string{name})
			if err != nil || len(inst) == 0 {
				continue
			}
			if !analyzer.AppliesToProject(inst[0], mod.Language, mod.Kind) {
				continue
			}
			tasks = append(tasks, analyzerTask{
				analyzer: inst[0],
				actx:     modActx,
				modPath:  mod.Path,
				modLang:  mod.Language,
			})
		}
	}

	return tasks, len(modules) > 1, nil
}

// failureDetail 返回给用户看的失败说明
//
// 命令失败时把完整 stderr 带上，不截断也不挑行：详情页有位置放，用户能自己
// 看出是哪一步、哪个原因。摘要式的短文对排查没用，反而要人再去找一次
func failureDetail(err error) string {
	var exitErr *analyzer.ExitError
	if errors.As(err, &exitErr) && exitErr.Stderr != "" && !exitErr.TimedOut {
		return err.Error() + "\n\n" + exitErr.Stderr
	}
	return err.Error()
}

// runTasks 按预估耗时降序（LPT）和配置的并发度并行执行分析器任务，
// 返回规整后的结果、聚合指标、各分析器耗时明细和过滤掉的测试问题数
//
// 指标分析器通过访问器暴露输出而不是产出问题，所以在它跑完的那次调用里顺手取走并重映射路径
func (e *Engine) runTasks(
	runCtx context.Context,
	repoRoot string,
	scan config.ScanConfig,
	tasks []analyzerTask,
	multiModule bool,
	ignoreTests bool,
	allLangs []string,
	analysisID, projectID string,
) ([]analyzer.AnalysisResult, model.Metrics, model.AnalyzerTimings, int) {
	if len(tasks) == 0 {
		return nil, model.Metrics{}, nil, 0
	}
	concurrency := max(scan.Concurrency, 1)

	sem := make(chan struct{}, concurrency)
	rawResults := make([]taskResult, len(tasks))
	rawMetrics := make([]analyzer.MetricsSnapshot, len(tasks))
	rawTimings := make([]model.AnalyzerTiming, len(tasks))

	var wg sync.WaitGroup
	var done int
	var mu sync.Mutex
	var droppedTests atomic.Int64

	// advance 记录一个任务已经结束，跑完、跳过、取消都算；进度按已结束数推进
	advance := func(label string) {
		mu.Lock()
		done++
		percent := 10 + int(float64(done)/float64(len(tasks))*65)
		mu.Unlock()
		e.setProgress(analysisID, projectID, percent, label)
	}

	// 在主循环按 LPT 顺序先占信号量再起协程，确保最慢的分析器第一时间开跑
	for _, idx := range scheduleOrder(tasks) {
		task := tasks[idx]
		stageName := task.analyzer.Name()
		if multiModule && task.modPath != "" && task.modPath != "." {
			stageName = task.analyzer.Name() + " (" + task.modPath + ")"
		}

		select {
		case sem <- struct{}{}:
		case <-runCtx.Done():
			rawResults[idx] = taskResult{
				modPath: task.modPath,
				result: analyzer.AnalysisResult{
					Analyzer: task.analyzer.Name(),
					Err:      runCtx.Err(),
				},
			}
			advance(stageName)
			continue
		}

		wg.Add(1)
		go func(idx int, t analyzerTask, stageName string) {
			defer wg.Done()
			defer func() { <-sem }()

			start := time.Now()
			issues, err := analyzer.Invoke(t.analyzer, t.actx)
			elapsed := time.Since(start)

			if t.modPath != "" && t.modPath != "." {
				issues = rebaseIssues(repoRoot, t.modPath, issues)
			}
			if ignoreTests && len(issues) > 0 {
				before := len(issues)
				if t.modLang != "" {
					issues = analyzer.FilterOutTestIssues(t.modLang, issues)
				} else {
					for _, lang := range allLangs {
						issues = analyzer.FilterOutTestIssues(lang, issues)
					}
				}
				if d := before - len(issues); d > 0 {
					droppedTests.Add(int64(d))
				}
			}

			result := analyzer.AnalysisResult{Analyzer: t.analyzer.Name(), Issues: issues, Err: err}

			// 指标分析器通过访问器发布快照，不是通过问题列表
			if reporter, ok := t.analyzer.(analyzer.ResultReporter); ok && err == nil {
				snap := reporter.Metrics()
				if t.modPath != "" && t.modPath != "." {
					snap = rebaseMetricsSnapshot(repoRoot, t.modPath, snap)
				}
				rawMetrics[idx] = snap
			}

			// 工具缺失记为跳过，不计为失败，扫描其余部分仍然有效
			if analyzer.IsToolUnavailable(err) {
				result.Err = nil
				result.Skipped = true
				result.SkipReason = err.Error()
				if d, ok := t.analyzer.(analyzer.Describable); ok {
					result.SkippedTools = d.Requires()
				}
			}

			// 跑了却没有可检查的输入，同样是跳过而不是错误，但也不能算作覆盖，
			// 否则全部如此跳过的扫描会报出通过的评分
			if analyzer.IsNothingToCheck(err) {
				result.Err = nil
				result.Skipped = true
				result.SkipReason = err.Error()
			}

			status := "ok"
			if result.Err != nil {
				status = "failed"
			} else if result.Skipped {
				status = "skipped"
			}
			modLabel := ""
			if multiModule && !t.isRoot && t.modPath != "" {
				modLabel = t.modPath
			}
			rawTimings[idx] = model.AnalyzerTiming{
				Analyzer:   t.analyzer.Name(),
				Module:     modLabel,
				DurationMS: elapsed.Milliseconds(),
				Issues:     len(issues),
				Status:     status,
			}

			rawResults[idx] = taskResult{modPath: t.modPath, result: result}
			advance(stageName)

			t.actx.Log.Info("analyzer finished",
				"analyzer", t.analyzer.Name(),
				"issues", len(issues),
				"skipped", result.Skipped,
				"duration", elapsed.Round(time.Millisecond),
				"err", err,
			)
		}(idx, task, stageName)
	}
	wg.Wait()

	return collapseTaskResults(rawResults, multiModule), combineMetrics(rawMetrics), buildAnalyzerTimings(rawTimings), int(droppedTests.Load())
}

// toModelMetrics 把分析器的快照映射到持久化类型
func toModelMetrics(s analyzer.MetricsSnapshot) model.Metrics {
	out := model.Metrics{
		Files:               s.Files,
		Lines:               s.Lines,
		CodeLines:           s.CodeLines,
		CommentLines:        s.CommentLines,
		BlankLines:          s.BlankLines,
		Functions:           s.Functions,
		AvgComplexity:       s.AvgComplexity,
		MaxComplexity:       s.MaxComplexity,
		Duplication:         s.Duplication,
		DuplicateBlockTotal: s.DuplicateBlockTotal,
		Coverage:            s.Coverage,
		TestFiles:           s.TestFiles,
		TestFunctions:       s.TestFunctions,
		ComplexFunctions:    make([]model.ComplexFunction, 0, len(s.ComplexFunctions)),
		LongFunctions:       make([]model.ComplexFunction, 0, len(s.LongFunctions)),
		DuplicateBlocks:     make([]model.DuplicateBlock, 0, len(s.DuplicateBlocks)),
		LargestFiles:        make([]model.FileSize, 0, len(s.LargestFiles)),
	}
	for _, f := range s.ComplexFunctions {
		out.ComplexFunctions = append(out.ComplexFunctions, model.ComplexFunction(f))
	}
	for _, f := range s.LongFunctions {
		out.LongFunctions = append(out.LongFunctions, model.ComplexFunction(f))
	}
	for _, b := range s.DuplicateBlocks {
		out.DuplicateBlocks = append(out.DuplicateBlocks, model.DuplicateBlock{
			Lines:   b.Lines,
			Tokens:  b.Tokens,
			Files:   b.Files,
			Snippet: b.Snippet,
		})
	}
	for _, f := range s.LargestFiles {
		out.LargestFiles = append(out.LargestFiles, model.FileSize(f))
	}
	return out
}

// prepareSources 确保项目目录在本机可用，本地路径直接使用，仓库地址则克隆到工作区
// 并在后续扫描时拉取更新
func (e *Engine) prepareSources(ctx context.Context, project *model.Project, log *slog.Logger) (string, error) {
	if project.LocalPath != "" {
		if info, err := os.Stat(project.LocalPath); err == nil && info.IsDir() {
			return project.LocalPath, nil
		} else if err != nil {
			return "", fmt.Errorf("local path %s is not accessible: %w", project.LocalPath, err)
		}
	}

	if project.RepoURL == "" {
		return "", fmt.Errorf("project has neither a usable local path nor a repository URL")
	}

	dest := filepath.Join(e.Cfg.Workspace.Root, project.ID)
	if err := os.MkdirAll(e.Cfg.Workspace.Root, 0o750); err != nil {
		return "", fmt.Errorf("create workspace: %w", err)
	}

	runner := analyzer.NewExecRunner(log, 5*time.Minute)
	if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
		log.Info("updating existing checkout", "path", dest)
		if _, err := runner.Run(ctx, dest, "git", "fetch", "--all", "--prune"); err != nil {
			log.Warn("git fetch failed, using existing checkout", "err", err)
		} else if _, err := runner.Run(ctx, dest, "git", "checkout", project.Branch); err != nil {
			log.Warn("git checkout failed, using current revision", "err", err)
		}
		return dest, nil
	}

	log.Info("cloning repository", "url", project.RepoURL, "dest", dest)
	args := []string{"clone", "--depth", "1"}
	if project.Branch != "" {
		args = append(args, "--branch", project.Branch)
	}
	args = append(args, project.RepoURL, dest)

	if _, err := runner.Run(ctx, e.Cfg.Workspace.Root, "git", args...); err != nil {
		return "", fmt.Errorf("git clone: %w", err)
	}
	return dest, nil
}

// resolveModulesAnalyzers 解析出适用于项目任一模块的分析器名列表及因语种/框架不符被排除的项
func (e *Engine) resolveModulesAnalyzers(scan config.ScanConfig, analysis *model.Analysis, modules []model.ProjectModule) ([]string, []analyzer.AnalysisResult, error) {
	names := []string(analysis.Analyzers)
	if len(names) == 0 {
		names = scan.EnabledAnalyzers
	}
	all, err := e.Registry.New(names)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve analyzers: %w", err)
	}

	kept := make(map[string]bool, len(all))
	applicable := make([]string, 0, len(all))
	for _, a := range all {
		if analyzer.AppliesToModules(a, modules) {
			if !kept[a.Name()] {
				kept[a.Name()] = true
				applicable = append(applicable, a.Name())
			}
		}
	}

	langs := uniqueModuleLanguages(modules)
	var excluded []analyzer.AnalysisResult
	for _, name := range names {
		if kept[name] {
			continue
		}
		reason := fmt.Sprintf("does not apply to %s projects", strings.Join(langs, "/"))
		if inst, instErr := e.Registry.New([]string{name}); instErr == nil && len(inst) == 1 {
			// 语言匹配但框架不匹配时给出更精准的提示
			langMatched := false
			for _, m := range modules {
				if analyzer.AppliesToLanguage(inst[0], m.Language) {
					langMatched = true
					break
				}
			}
			if langMatched && len(analyzer.AnalyzerKinds(inst[0])) > 0 {
				reason = fmt.Sprintf("only applies to %s projects", strings.Join(analyzer.AnalyzerKinds(inst[0]), "/"))
			}
		}
		excluded = append(excluded, analyzer.AnalysisResult{
			Analyzer:   name,
			Skipped:    true,
			SkipReason: reason,
		})
	}

	if len(applicable) == 0 {
		skipped := e.skippedForModules(modules)
		if len(skipped) > 0 {
			return nil, nil, fmt.Errorf("no analyzers apply to language %q (registered: %v)", strings.Join(langs, ","), skipped)
		}
		return nil, nil, fmt.Errorf("no analyzers selected")
	}
	return applicable, excluded, nil
}

// skippedForModules 返回对项目所有模块均不适用的已注册分析器名
func (e *Engine) skippedForModules(modules []model.ProjectModule) []string {
	if len(modules) == 1 {
		return e.Registry.SkippedForProject(modules[0].Language, modules[0].Kind)
	}
	var out []string
	for _, name := range e.Registry.Names() {
		inst, err := e.Registry.New([]string{name})
		if err != nil || len(inst) == 0 {
			continue
		}
		if !analyzer.AppliesToModules(inst[0], modules) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// toRecord 把分析器的问题转成可持久化的 model.Issue
func (e *Engine) toRecord(issue analyzer.Issue, analysis *model.Analysis, project *model.Project, baseline map[string]struct{}) model.Issue {
	file := strings.TrimPrefix(filepath.ToSlash(issue.File), "./")
	fingerprint := model.Fingerprint(issue.Analyzer, issue.Rule, file, issue.Message)

	_, existedBefore := baseline[fingerprint]

	record := model.Issue{
		ID:       model.NewID("iss"),
		Analysis: analysis.ID,
		Project:  project.ID,
		Analyzer: issue.Analyzer,
		Rule:     issue.Rule,
		Severity: model.ParseSeverity(issue.Severity),
		Message:  issue.Message,
		Advice:   issue.Advice,
		Fix: model.FixExample{
			Before:   issue.Fix.Before,
			After:    issue.Fix.After,
			Note:     issue.Fix.Note,
			Language: issue.Fix.Language,
		},
		File:        file,
		Line:        issue.Line,
		Column:      issue.Column,
		Code:        issue.Code,
		DocURL:      issue.DocURL,
		Fingerprint: fingerprint,
		IsNew:       !existedBefore,
		Status:      model.IssueStatusOpen,
		CreatedAt:   time.Now(),
		// Origin 用的是分析器包里那份常量副本，分析器不导入持久层模型，两边靠映射
		// 保持一致，漂移会在这里失配而不是拖到查询时才暴露
		Origin:         issue.Origin,
		DependencyPath: model.MultiString(issue.DependencyPath),
	}
	if issue.Severity == analyzer.SeverityCritical {
		record.Severity = model.SeverityCritical
	}
	return record.Normalized()
}

func (e *Engine) gateFor(projectID string) (quality.Gate, error) {
	gate, err := e.Data.QualityGates().Get(projectID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return quality.Gate{
				MinScore:      e.Cfg.Quality.MinScore,
				MaxCritical:   e.Cfg.Quality.MaxCritical,
				MaxHigh:       e.Cfg.Quality.MaxHigh,
				MaxComplexity: e.Cfg.Quality.MaxComplexity,
				MinCoverage:   e.Cfg.Quality.MinCoverage,
				Enabled:       true,
			}, nil
		}
		return quality.Gate{}, err
	}
	return quality.Gate{
		MinScore:      gate.MinScore,
		MaxCritical:   gate.MaxCritical,
		MaxHigh:       gate.MaxHigh,
		MaxComplexity: gate.MaxComplexity,
		MinCoverage:   gate.MinCoverage,
		FailOnWarning: gate.FailOnWarning,
		Enabled:       gate.Enabled,
	}, nil
}

// summarizeDiagnostics 为界面与报告生成跳过分析器的单行摘要
func summarizeDiagnostics(results []analyzer.AnalysisResult) string {
	var missingTool, other []string
	for _, r := range results {
		if !r.Skipped {
			continue
		}
		if len(r.SkippedTools) > 0 {
			missingTool = append(missingTool, r.Analyzer)
		} else {
			other = append(other, r.Analyzer)
		}
	}
	switch {
	case len(missingTool) > 0 && len(other) > 0:
		return "skipped analyzers (tool not installed: " + strings.Join(missingTool, ", ") + "; other: " + strings.Join(other, ", ") + ")"
	case len(missingTool) > 0:
		return "skipped analyzers (tool not installed): " + strings.Join(missingTool, ", ")
	case len(other) > 0:
		return "skipped analyzers: " + strings.Join(other, ", ")
	default:
		return ""
	}
}

func countSeverity(issues []model.Issue, sev model.Severity) int {
	n := 0
	for _, i := range issues {
		if i.Severity == sev {
			n++
		}
	}
	return n
}

// findsProblems 报告某分析器能否找出缺陷
//
// 度量型分析器产出规模和重复度，评分要用，但它找不出缺陷，也不依赖外部工具，
// 从不跳过，算作覆盖会让检查全被跳过的项目照样报干净
//
// 按名字判断而不是靠分析器自报能力，是因为集合小而封闭，且这里判错就是门禁判错，
// 显式列表更容易审阅。新增度量型分析器必须加到这里，这正是重点
func findsProblems(analyzerName string) bool {
	switch analyzerName {
	case "metrics":
		return false
	default:
		return true
	}
}

// dedupeTools 汇总跳过原因里提到的缺失二进制
//
// 读者的下一步是安装它们，两个分析器缺同一个工具也只需装一次。顺序跟分析器列表，
// 不随 map 遍历顺序变化，多次运行结果稳定
func dedupeTools(results []analyzer.AnalysisResult) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range results {
		if !r.Skipped {
			continue
		}
		for _, tool := range r.SkippedTools {
			tool = strings.TrimSpace(tool)
			if tool == "" || seen[tool] {
				continue
			}
			seen[tool] = true
			out = append(out, tool)
		}
	}
	return out
}

// firstFailureDetail 只给出第一个阻塞项的名字
//
// 每个分析器的完整原因在 analysis.FailureReasons 和 SkipReasons 上，界面和命令行
// 已经逐条列出，门禁理由里再复述只会重复一遍而没有新信息
func firstFailureDetail(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("Blocking analyzer: %s.", names[0])
}
