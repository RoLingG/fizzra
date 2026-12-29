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

// runSession 持有单次 Engine.Run 生命周期内的共享上下文，避免阶段辅助函数传递冗长参数列表
type runSession struct {
	engine          *Engine
	runCtx          context.Context
	analysis        *model.Analysis
	project         *model.Project
	projectPath     string
	scan            config.ScanConfig
	gate            quality.Gate
	runner          analyzer.Runner
	log             *slog.Logger
	rootFileSet     *analyzer.FileSet
	changedSet      map[string]struct{}
	modules         []model.ProjectModule
	applicableNames []string
	optionsFn       func(string, string) (string, bool)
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
	finish := func(runErr error) error {
		return e.finishAnalysis(analysis, project.ID, started, runErr, log)
	}

	scan := e.Cfg.ScanSnapshot()
	gate, err := e.gateFor(project.ID)
	if err != nil {
		log.Warn("could not load quality gate, using defaults", "err", err)
		gate = quality.DefaultGate()
	}

	runCtx, cancel := context.WithTimeout(ctx, scan.Timeout)
	defer cancel()

	sess := &runSession{
		engine:    e,
		runCtx:    runCtx,
		analysis:  analysis,
		project:   project,
		scan:      scan,
		gate:      gate,
		runner:    analyzer.NewExecRunner(e.Log, scan.PerToolTimeout),
		log:       log,
		modules:   project.EffectiveModules(),
		optionsFn: scanOptionsLookup(scan),
	}

	return finish(sess.execute(started))
}

func (rs *runSession) execute(started time.Time) error {
	e := rs.engine
	e.setProgress(rs.analysis.ID, rs.project.ID, 5, "preparing sources")
	projectPath, err := e.prepareSources(rs.runCtx, rs.project, rs.log)
	if err != nil {
		return fmt.Errorf("prepare sources: %w", err)
	}
	rs.projectPath = projectPath
	rs.analysis.Path = projectPath

	e.setProgress(rs.analysis.ID, rs.project.ID, 10, "indexing files")
	if err := rs.indexFiles(); err != nil {
		return err
	}

	applicableNames, excluded, err := e.resolveModulesAnalyzers(rs.scan, rs.analysis, rs.modules)
	if err != nil {
		e.markNoApplicableAnalyzers(rs.analysis, rs.modules, err)
		return err
	}
	rs.applicableNames = applicableNames

	tasks, multiModule, err := rs.buildTasks()
	if err != nil {
		return err
	}

	allLangs := uniqueModuleLanguages(rs.modules)
	results, metrics, timings, droppedTests := e.runTasks(
		rs.runCtx, rs.projectPath, rs.scan, tasks, multiModule, rs.project.IgnoreTests, allLangs, rs.analysis.ID, rs.project.ID,
	)
	if err := rs.runCtx.Err(); err != nil {
		return err
	}

	results = append(results, excluded...)
	e.setProgress(rs.analysis.ID, rs.project.ID, 80, "saving results")

	records, truncated, err := rs.persistIssues(results, droppedTests)
	if err != nil {
		return err
	}

	e.setProgress(rs.analysis.ID, rs.project.ID, 92, "scoring")
	scoreResult, gateResult := rs.scoreAndApplyGate(records, metrics, timings, results)
	skippedCount := e.applyAnalyzerOutcomes(rs.analysis, results, &gateResult, rs.log)

	rs.log.Info("analysis complete",
		"score", scoreResult.Score,
		"grade", scoreResult.Grade,
		"issues", len(records),
		"gate", gateResult.Status,
		"incomplete", rs.analysis.Incomplete,
		"skipped", skippedCount,
		"modules", len(rs.modules),
		"duration", time.Since(started).Round(time.Millisecond),
		"truncated", truncated,
	)
	return nil
}

func (e *Engine) finishAnalysis(a *model.Analysis, projectID string, started time.Time, runErr error, log *slog.Logger) error {
	a.FinishedAt = new(time.Now())
	a.DurationMS = time.Since(started).Milliseconds()
	a.Progress = 100
	switch {
	case runErr == nil:
		a.Status = model.StatusSuccess
	case errors.Is(runErr, context.Canceled):
		a.Status = model.StatusCanceled
		a.Error = ""
	default:
		a.Status = model.StatusFailed
		a.Error = failureDetail(runErr)
	}
	e.setProgress(a.ID, projectID, 100, "done")
	if err := e.Data.Analyses().Update(a); err != nil {
		log.Error("failed to persist analysis", "err", err)
	}
	e.Events.Publish(ScanEvent{
		Type:       "finished",
		AnalysisID: a.ID,
		ProjectID:  projectID,
		Status:     a.Status,
		Progress:   100,
		Stage:      "done",
	})
	return runErr
}

func (rs *runSession) indexFiles() error {
	rootFileSet, err := analyzer.NewFileSetWithIgnores(rs.projectPath, rs.project.IgnorePaths)
	if err != nil {
		return fmt.Errorf("index project files: %w", err)
	}
	if rs.analysis.Scope != model.ScopeChanged {
		rs.rootFileSet = rootFileSet
		rs.log.Info("project indexed", "files", len(rootFileSet.All()))
		return nil
	}

	changedFiles, gitErr := analyzer.CollectGitChangedFiles(rs.runCtx, rs.projectPath, rs.analysis.BaseRef, rs.runner)
	if gitErr != nil {
		return gitErr
	}
	rs.analysis.ChangedFiles = changedFiles
	changedSet := make(map[string]struct{}, len(changedFiles))
	for _, f := range changedFiles {
		changedSet[f] = struct{}{}
	}
	rs.changedSet = changedSet
	rs.rootFileSet = rootFileSet.FilterToPaths(changedSet)
	rs.log.Info("scoped to git changed files", "changed", len(changedFiles), "matched", len(rs.rootFileSet.All()))
	return nil
}

func (e *Engine) markNoApplicableAnalyzers(analysis *model.Analysis, modules []model.ProjectModule, err error) {
	skipped := e.skippedForModules(modules)
	if len(skipped) == 0 {
		return
	}
	analysis.Incomplete = true
	analysis.NoAnalyzerRan = true
	analysis.SkippedAnalyzers = skipped
	reasons := make([]string, len(skipped))
	for i, name := range skipped {
		reasons[i] = name + ": " + err.Error()
	}
	analysis.SkipReasons = reasons
}

func (rs *runSession) persistIssues(results []analyzer.AnalysisResult, droppedTests int) ([]model.Issue, bool, error) {
	e := rs.engine
	merged := analyzer.Aggregate(results)
	beforeIgnored := len(merged)
	merged = analyzer.FilterOutIgnoredIssues(rs.rootFileSet, merged)
	if dropped := beforeIgnored - len(merged); dropped > 0 {
		rs.log.Info("filtered issues in ignored paths", "dropped", dropped)
	}
	if len(rs.changedSet) > 0 {
		merged = analyzer.FilterToChangedIssues(merged, rs.changedSet)
	}
	if droppedTests > 0 {
		rs.log.Info("filtered issues in test files", "dropped", droppedTests)
	}

	baseline, err := e.Data.Issues().FingerprintsByProject(rs.project.ID, 20)
	if err != nil {
		rs.log.Warn("could not load issue baseline", "err", err)
		baseline = map[string]struct{}{}
	}
	triaged, err := e.Data.Issues().LatestTriagedByProject(rs.project.ID)
	if err != nil {
		rs.log.Warn("could not load triaged issue states", "err", err)
		triaged = map[string]store.TriagedState{}
	}

	maxIssues := rs.scan.MaxIssues
	truncated := maxIssues > 0 && len(merged) > maxIssues
	if truncated {
		merged = merged[:maxIssues]
	}

	records := make([]model.Issue, 0, len(merged))
	for _, issue := range merged {
		records = append(records, e.toRecord(issue, rs.analysis, rs.project, baseline, triaged))
	}
	if err := e.Data.Issues().BatchCreate(records); err != nil {
		return nil, false, fmt.Errorf("save issues: %w", err)
	}
	return records, truncated, nil
}

func (rs *runSession) scoreAndApplyGate(
	records []model.Issue,
	metrics model.Metrics,
	timings model.AnalyzerTimings,
	results []analyzer.AnalysisResult,
) (quality.Result, quality.GateResult) {
	e := rs.engine
	scoredIssues := quality.ScoredIssues(records, func(name string) bool {
		flag, err := rs.scan.ScanFlag(name, "scoredTransitive", false)
		return err == nil && flag
	})
	scoreInput := quality.Input{Issues: scoredIssues, Metrics: metrics, Loc: metrics.CodeLines}
	scoreResult := quality.Score(scoreInput, quality.DefaultWeights(), quality.DefaultThresholds())
	gateResult := quality.Evaluate(rs.gate, scoreResult, scoreInput)

	activeCount, suppressedCount := countByTriageState(records)
	rs.analysis.Metrics = metrics
	rs.analysis.AnalyzerTimings = timings
	rs.analysis.Score = scoreResult.Score
	rs.analysis.GateStatus = gateResult.Status
	rs.analysis.GateReason = gateResult.Reason
	rs.analysis.TotalIssues = activeCount
	rs.analysis.SuppressedIssues = suppressedCount
	rs.analysis.CriticalIssues = countOpenSeverity(records, model.SeverityCritical)
	rs.analysis.ErrorIssues = countOpenSeverity(records, model.SeverityError)
	rs.analysis.WarningIssues = countOpenSeverity(records, model.SeverityWarning)
	rs.analysis.InfoIssues = countOpenSeverity(records, model.SeverityInfo)
	rs.analysis.Analyzers = rs.applicableNames
	if diag := summarizeDiagnostics(results); diag != "" {
		rs.analysis.Error = diag
	}
	if rs.analysis.Scope != model.ScopeChanged {
		if err := e.Data.Projects().SetLastAnalysis(rs.project.ID, rs.analysis.ID); err != nil {
			rs.log.Warn("could not update project last analysis", "err", err)
		}
	}
	return scoreResult, gateResult
}

func (e *Engine) applyAnalyzerOutcomes(
	analysis *model.Analysis,
	results []analyzer.AnalysisResult,
	gateResult *quality.GateResult,
	log *slog.Logger,
) int {
	failed, reasons, logParts := collectFailedAnalyzers(results)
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

	skipped, skipReasons, inspected, measured, completed := classifyNonFailedAnalyzers(results)
	analysis.AnalyzersCompleted = completed
	if len(skipped) > 0 {
		analysis.SkippedAnalyzers = skipped
		analysis.SkipReasons = skipReasons
		analysis.SkippedTools = dedupeTools(results)
	}

	if inspected == 0 && len(skipped) > 0 && len(failed) == 0 {
		applyNoAnalyzerRanVeto(analysis, skipped, measured, gateResult, log)
	}
	return len(skipped)
}

func collectFailedAnalyzers(results []analyzer.AnalysisResult) (failed, reasons, logParts []string) {
	for _, r := range results {
		if r.Err == nil {
			continue
		}
		failed = append(failed, r.Analyzer)
		reasons = append(reasons, r.Err.Error())
		logParts = append(logParts, fmt.Sprintf("%s: %v", r.Analyzer, r.Err))
	}
	return failed, reasons, logParts
}

func classifyNonFailedAnalyzers(results []analyzer.AnalysisResult) (skipped, skipReasons []string, inspected, measured, completed int) {
	for _, r := range results {
		switch {
		case r.Err != nil:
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
	return skipped, skipReasons, inspected, measured, completed
}

func applyNoAnalyzerRanVeto(analysis *model.Analysis, skipped []string, measured int, gateResult *quality.GateResult, log *slog.Logger) {
	analysis.Incomplete = true
	analysis.NoAnalyzerRan = true
	log.Warn("no analyzer inspected the code", "skipped", strings.Join(skipped, ", "), "measuring", measured)
	if !gateResult.Passed {
		return
	}
	gateResult.Passed = false
	gateResult.Status = model.GateFailed
	if measured == 0 {
		gateResult.Reason = fmt.Sprintf(
			"no analyzer ran, so nothing was checked and the score means nothing. %d analyzer(s) skipped: %s",
			len(skipped), firstFailureDetail(skipped))
	} else {
		gateResult.Reason = fmt.Sprintf(
			"no analyzer inspected the code, so this score reflects size and duplication only — no bug, security or style check ran. %d analyzer(s) skipped: %s",
			len(skipped), firstFailureDetail(skipped))
	}
	analysis.GateStatus = gateResult.Status
	analysis.GateReason = gateResult.Reason
}

// buildTasks 按单模块或多模块布局构造本次扫描的全部执行单元
func (rs *runSession) buildTasks() ([]analyzerTask, bool, error) {
	if len(rs.modules) == 1 && (rs.modules[0].Path == "" || rs.modules[0].Path == ".") {
		tasks, err := rs.buildSingleModuleTasks(rs.modules[0])
		return tasks, false, err
	}
	tasks, err := rs.buildMultiModuleTasks()
	return tasks, len(rs.modules) > 1, err
}

func scanOptionsLookup(scan config.ScanConfig) func(string, string) (string, bool) {
	return func(analyzerName, key string) (string, bool) {
		opts, ok := scan.AnalyzerOptions[analyzerName]
		if !ok {
			return "", false
		}
		value, ok := opts[key]
		return value, ok
	}
}

func (rs *runSession) newAnalyzerContext(dir, lang, kind string, files *analyzer.FileSet, log *slog.Logger) (*analyzer.Context, error) {
	ruleEng, err := rs.engine.ruleEngineForLanguage(lang)
	if err != nil {
		return nil, err
	}
	actx := &analyzer.Context{
		Context:         rs.runCtx,
		ProjectPath:     dir,
		ProjectName:     rs.project.Name,
		ProjectKind:     kind,
		ProjectLanguage: lang,
		Root:            rs.engine.Cfg.Workspace.Root,
		Log:             log,
		ToolTimeout:     rs.scan.PerToolTimeout,
		Runner:          rs.runner,
		Files:           files,
		Offline:         rs.scan.Offline,
		IgnoreTests:     rs.project.IgnoreTests,
		Options:         rs.optionsFn,
	}
	if ruleEng != nil {
		actx.Rules = ruleAdapter{inner: ruleEng}
	}
	return actx, nil
}

func (rs *runSession) buildSingleModuleTasks(mod model.ProjectModule) ([]analyzerTask, error) {
	actx, err := rs.newAnalyzerContext(rs.projectPath, mod.Language, mod.Kind, rs.rootFileSet, rs.log)
	if err != nil {
		return nil, err
	}
	instances, err := rs.engine.Registry.New(rs.applicableNames)
	if err != nil {
		return nil, fmt.Errorf("resolve analyzers: %w", err)
	}
	tasks := make([]analyzerTask, 0, len(instances))
	for _, a := range instances {
		tasks = append(tasks, analyzerTask{analyzer: a, actx: actx, modPath: ".", modLang: mod.Language})
	}
	return tasks, nil
}

func (rs *runSession) buildMultiModuleTasks() ([]analyzerTask, error) {
	rootActx := &analyzer.Context{
		Context: rs.runCtx, ProjectPath: rs.projectPath, ProjectName: rs.project.Name,
		ProjectKind: rs.project.Kind, ProjectLanguage: rs.project.Language,
		Root: rs.engine.Cfg.Workspace.Root, Log: rs.log, ToolTimeout: rs.scan.PerToolTimeout,
		Runner: rs.runner, Files: rs.rootFileSet, Offline: rs.scan.Offline,
		IgnoreTests: rs.project.IgnoreTests, Options: rs.optionsFn,
	}

	probes, err := rs.engine.Registry.New(rs.applicableNames)
	if err != nil {
		return nil, fmt.Errorf("resolve analyzers: %w", err)
	}
	var tasks []analyzerTask
	rootHandled := make(map[string]bool)
	for _, a := range probes {
		if isRootScopedAnalyzer(a) {
			rootHandled[a.Name()] = true
			tasks = append(tasks, analyzerTask{analyzer: a, actx: rootActx, modPath: ".", isRoot: true})
		}
	}

	for _, mod := range rs.modules {
		modTasks, modErr := rs.buildOneModuleTasks(mod, rootHandled)
		if modErr != nil {
			return nil, modErr
		}
		tasks = append(tasks, modTasks...)
	}
	return tasks, nil
}

func (rs *runSession) buildOneModuleTasks(mod model.ProjectModule, rootHandled map[string]bool) ([]analyzerTask, error) {
	modAbs := rs.projectPath
	if mod.Path != "" && mod.Path != "." {
		modAbs = filepath.Join(rs.projectPath, filepath.FromSlash(mod.Path))
	}
	modFiles, err := rs.resolveModuleFileSet(mod.Path, excludeSubdirsFor(mod.Path, rs.modules))
	if err != nil {
		return nil, err
	}
	if len(rs.changedSet) > 0 && len(modFiles.All()) == 0 {
		return nil, nil
	}

	modLog := rs.log.With("module", mod.Path, "language", mod.Language)
	modActx, err := rs.newAnalyzerContext(modAbs, mod.Language, mod.Kind, modFiles, modLog)
	if err != nil {
		return nil, err
	}

	var tasks []analyzerTask
	for _, name := range rs.applicableNames {
		if rootHandled[name] {
			continue
		}
		inst, instErr := rs.engine.Registry.New([]string{name})
		if instErr != nil || len(inst) == 0 || !analyzer.AppliesToProject(inst[0], mod.Language, mod.Kind) {
			continue
		}
		tasks = append(tasks, analyzerTask{analyzer: inst[0], actx: modActx, modPath: mod.Path, modLang: mod.Language})
	}
	return tasks, nil
}

func (rs *runSession) resolveModuleFileSet(modPath string, excludes []string) (*analyzer.FileSet, error) {
	if (modPath == "" || modPath == ".") && len(excludes) == 0 {
		return rs.rootFileSet, nil
	}
	modFiles, err := analyzer.NewSubFileSet(rs.projectPath, modPath, rs.project.IgnorePaths, excludes)
	if err != nil {
		return nil, fmt.Errorf("index module %q: %w", modPath, err)
	}
	if len(rs.changedSet) > 0 {
		modFiles = modFiles.FilterToPaths(rs.changedSet)
	}
	return modFiles, nil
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

// runTasks 按预估耗时降序（LPT）、全局并发上限与资源组限流并行执行分析器任务，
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

	rawResults := make([]taskResult, len(tasks))
	rawMetrics := make([]analyzer.MetricsSnapshot, len(tasks))
	rawTimings := make([]model.AnalyzerTiming, len(tasks))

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

	taskStageLabel := func(t analyzerTask) string {
		if multiModule && t.modPath != "" && t.modPath != "." {
			return t.analyzer.Name() + " (" + t.modPath + ")"
		}
		return t.analyzer.Name()
	}

	sched := newTaskScheduler(
		runCtx,
		tasks,
		scan,
		func(idx int, t analyzerTask) {
			tr, snap, timing, dropped := executeAnalyzerTask(t, repoRoot, multiModule, ignoreTests, allLangs)
			if dropped > 0 {
				droppedTests.Add(int64(dropped))
			}
			rawMetrics[idx] = snap
			rawTimings[idx] = timing
			rawResults[idx] = tr
			advance(taskStageLabel(t))
		},
		func(idx int, t analyzerTask, err error) {
			rawResults[idx] = taskResult{
				modPath: t.modPath,
				result: analyzer.AnalysisResult{
					Analyzer: t.analyzer.Name(),
					Err:      err,
				},
			}
			advance(taskStageLabel(t))
		},
	)
	sched.run(detectGoWarmupTargets(tasks))

	return collapseTaskResults(rawResults, multiModule), combineMetrics(rawMetrics), buildAnalyzerTimings(rawTimings), int(droppedTests.Load())
}

func executeAnalyzerTask(
	t analyzerTask,
	repoRoot string,
	multiModule, ignoreTests bool,
	allLangs []string,
) (taskResult, analyzer.MetricsSnapshot, model.AnalyzerTiming, int) {
	start := time.Now()
	issues, err := analyzer.Invoke(t.analyzer, t.actx)
	elapsed := time.Since(start)

	if t.modPath != "" && t.modPath != "." {
		issues = rebaseIssues(repoRoot, t.modPath, issues)
	}
	dropped := 0
	if ignoreTests && len(issues) > 0 {
		issues, dropped = dropTestIssues(issues, t.modLang, allLangs)
	}

	result := normalizeTaskResult(t.analyzer, issues, err)
	snap := extractTaskMetrics(t, repoRoot, err)
	timing := buildTaskTiming(t, multiModule, elapsed, len(issues), result)

	t.actx.Log.Info("analyzer finished",
		"analyzer", t.analyzer.Name(),
		"issues", len(issues),
		"skipped", result.Skipped,
		"duration", elapsed.Round(time.Millisecond),
		"err", err,
	)
	return taskResult{modPath: t.modPath, result: result}, snap, timing, dropped
}

func dropTestIssues(issues []analyzer.Issue, modLang string, allLangs []string) ([]analyzer.Issue, int) {
	before := len(issues)
	if modLang != "" {
		issues = analyzer.FilterOutTestIssues(modLang, issues)
	} else {
		for _, lang := range allLangs {
			issues = analyzer.FilterOutTestIssues(lang, issues)
		}
	}
	return issues, before - len(issues)
}

func normalizeTaskResult(a analyzer.Analyzer, issues []analyzer.Issue, err error) analyzer.AnalysisResult {
	result := analyzer.AnalysisResult{Analyzer: a.Name(), Issues: issues, Err: err}
	if analyzer.IsToolUnavailable(err) {
		result.Err = nil
		result.Skipped = true
		result.SkipReason = err.Error()
		if d, ok := a.(analyzer.Describable); ok {
			result.SkippedTools = d.Requires()
		}
	}
	if analyzer.IsNothingToCheck(err) {
		result.Err = nil
		result.Skipped = true
		result.SkipReason = err.Error()
	}
	return result
}

func extractTaskMetrics(t analyzerTask, repoRoot string, err error) analyzer.MetricsSnapshot {
	reporter, ok := t.analyzer.(analyzer.ResultReporter)
	if !ok || err != nil {
		return analyzer.MetricsSnapshot{}
	}
	snap := reporter.Metrics()
	if t.modPath != "" && t.modPath != "." {
		snap = rebaseMetricsSnapshot(repoRoot, t.modPath, snap)
	}
	return snap
}

func buildTaskTiming(t analyzerTask, multiModule bool, elapsed time.Duration, issueCount int, result analyzer.AnalysisResult) model.AnalyzerTiming {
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
	return model.AnalyzerTiming{
		Analyzer:   t.analyzer.Name(),
		Module:     modLabel,
		DurationMS: elapsed.Milliseconds(),
		Issues:     issueCount,
		Status:     status,
	}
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

// toRecord 把分析器的问题转成可持久化的 model.Issue，并继承同指纹的既有分诊决定
func (e *Engine) toRecord(
	issue analyzer.Issue,
	analysis *model.Analysis,
	project *model.Project,
	baseline map[string]struct{},
	triaged map[string]store.TriagedState,
) model.Issue {
	file := strings.TrimPrefix(filepath.ToSlash(issue.File), "./")
	fingerprint := model.Fingerprint(issue.Analyzer, issue.Rule, file, issue.Message)

	_, existedBefore := baseline[fingerprint]
	status := model.IssueStatusOpen
	var triageNote string
	var triagedAt *time.Time
	if prev, ok := triaged[fingerprint]; ok {
		status = prev.Status
		triageNote = prev.Note
		triagedAt = prev.TriagedAt
	}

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
		Status:      status,
		TriageNote:  triageNote,
		TriagedAt:   triagedAt,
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

func countByTriageState(issues []model.Issue) (active, suppressed int) {
	for _, i := range issues {
		if i.Status == "" || i.Status == model.IssueStatusOpen {
			active++
		} else {
			suppressed++
		}
	}
	return active, suppressed
}

func countOpenSeverity(issues []model.Issue, sev model.Severity) int {
	n := 0
	for _, i := range issues {
		if (i.Status == "" || i.Status == model.IssueStatusOpen) && i.Severity == sev {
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
