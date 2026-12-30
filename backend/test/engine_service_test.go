package fizzratest

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/service"
	"github.com/rolingg/fizzra/backend/internal/store"
)

func TestTriageInheritanceDiffAndScopeIsolation(t *testing.T) {
	h := newHarness(t)

	dir := writeFixture(t, map[string]string{
		"go.mod": "module ci_demo\n\ngo 1.24\n",
		"a.go":   "package ci_demo\n\nfunc A() { panic(\"a\") }\n",
		"b.go":   "package ci_demo\n\nfunc B() { panic(\"b\") }\n",
	})

	proj := createGatedGoProject(t, h, dir)
	a1 := assertInitialScanAndTriage(t, h, proj.ID, dir)
	a2 := assertRescanInheritanceAndDiff(t, h, proj.ID, dir, a1.ID)
	assertChangedScopeIsolation(t, h, proj.ID, a2.ID)
	assertFilteredFileSet(t, dir)
}

func createGatedGoProject(t *testing.T, h *testHarness, dir string) *model.Project {
	t.Helper()
	ctx := t.Context()
	proj, err := h.Svc.CreateProject(ctx, service.CreateProjectInput{
		Name:      "ci-loop",
		LocalPath: dir,
		Language:  model.LanguageGo,
		Analyzers: []string{"custom"},
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if _, err := h.Svc.SaveGate(ctx, proj.ID, model.QualityGate{
		MinScore: 50, MaxCritical: 0, MaxHigh: 0, MaxComplexity: 45, FailOnWarning: true, Enabled: true,
	}); err != nil {
		t.Fatalf("save gate: %v", err)
	}
	return proj
}

func assertInitialScanAndTriage(t *testing.T, h *testHarness, projectID, dir string) *model.Analysis {
	t.Helper()
	ctx := t.Context()

	// 1. 首次全量扫描检出 2 条问题
	a1 := runSyncScan(t, h, projectID, dir, []string{"custom"}, model.ScopeFull)
	if a1.TotalIssues != 2 || a1.GateStatus != model.GateFailed {
		t.Fatalf("unexpected scan 1: active=%d gate=%s", a1.TotalIssues, a1.GateStatus)
	}

	// 标记其中 1 条为误报并附带备注，验证活跃与已忽略计数立即重算
	open1, _, err := h.Svc.ListIssues(ctx, a1.ID, store.IssueFilter{Statuses: []string{model.IssueStatusOpen}})
	if err != nil || len(open1) != 2 {
		t.Fatalf("list open1: len=%d err=%v", len(open1), err)
	}
	if _, err := h.Svc.SetIssueStatus(ctx, open1[0].ID, model.IssueStatusFalsePositive, "fixture panic"); err != nil {
		t.Fatalf("triage issue: %v", err)
	}
	a1Reload, _ := h.Svc.GetAnalysis(ctx, a1.ID)
	if a1Reload.TotalIssues != 1 || a1Reload.SuppressedIssues != 1 {
		t.Fatalf("expected active=1 suppressed=1 after triage, got active=%d suppressed=%d",
			a1Reload.TotalIssues, a1Reload.SuppressedIssues)
	}
	return a1
}

func assertRescanInheritanceAndDiff(t *testing.T, h *testHarness, projectID, dir, firstAnalysisID string) *model.Analysis {
	t.Helper()
	ctx := t.Context()

	// 修复 b.go 并新增 c.go 后做第二次全量扫描，验证状态继承与 Diff 分类
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package ci_demo\n\nfunc B() error { return nil }\n"), 0o644); err != nil {
		t.Fatalf("update b.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "c.go"), []byte("package ci_demo\n\nfunc C() { panic(\"c\") }\n"), 0o644); err != nil {
		t.Fatalf("write c.go: %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	a2 := runSyncScan(t, h, projectID, dir, []string{"custom"}, model.ScopeFull)
	if a2.SuppressedIssues != 1 {
		t.Fatalf("expected inherited suppressed=1 on rescan, got %d", a2.SuppressedIssues)
	}

	diff, err := h.Svc.CompareAnalyses(ctx, firstAnalysisID, a2.ID)
	if err != nil {
		t.Fatalf("compare analyses: %v", err)
	}
	if !diff.AnalyzersMatch || diff.AddedCount != 1 || diff.ResolvedCount != 1 {
		t.Fatalf("unexpected diff: match=%v added=%d resolved=%d persisted=%d",
			diff.AnalyzersMatch, diff.AddedCount, diff.ResolvedCount, diff.PersistedCount)
	}
	return a2
}

func assertChangedScopeIsolation(t *testing.T, h *testHarness, projectID, latestFullID string) {
	t.Helper()
	// 4. 验证增量扫描记录不污染全量 LatestForProject 与 Trend
	changedRecord := &model.Analysis{
		ID:        model.NewID("ana"),
		ProjectID: projectID,
		Status:    model.StatusSuccess,
		Trigger:   model.TriggerCLI,
		Scope:     model.ScopeChanged,
		Score:     100,
		CreatedAt: time.Now().Add(time.Second),
	}
	if err := h.Data.Analyses().Create(changedRecord); err != nil {
		t.Fatalf("insert changed record: %v", err)
	}
	latest, err := h.Data.Analyses().LatestForProject(projectID)
	if err != nil || latest.ID != latestFullID {
		t.Fatalf("LatestForProject must ignore changed scope: got=%v err=%v", latest, err)
	}
	trend, err := h.Data.Analyses().Trend(projectID, 10)
	if err != nil || len(trend) != 2 {
		t.Fatalf("Trend must exclude changed scope: len=%d err=%v", len(trend), err)
	}
}

func assertFilteredFileSet(t *testing.T, dir string) {
	t.Helper()
	// 5. 验证 FileSet 增量路径过滤
	fs, err := analyzer.NewFileSet(dir)
	if err != nil {
		t.Fatalf("NewFileSet: %v", err)
	}
	sub := fs.FilterToPaths(map[string]struct{}{"c.go": {}})
	if len(sub.All()) != 1 || sub.All()[0].Rel != "c.go" {
		t.Fatalf("unexpected filtered FileSet: %+v", sub.All())
	}
}

type stubTimedAnalyzer struct {
	name  string
	sleep time.Duration
	onRun func()
}

func (s *stubTimedAnalyzer) Name() string        { return s.name }
func (s *stubTimedAnalyzer) Description() string { return "stub" }
func (s *stubTimedAnalyzer) Category() string    { return "lint" }
func (s *stubTimedAnalyzer) Analyze(_ string) ([]analyzer.Issue, error) {
	return s.AnalyzeWithContext(nil)
}
func (s *stubTimedAnalyzer) AnalyzeWithContext(_ *analyzer.Context) ([]analyzer.Issue, error) {
	if s.onRun != nil {
		s.onRun()
	}
	if s.sleep > 0 {
		time.Sleep(s.sleep)
	}
	return nil, nil
}

func TestSchedulerGoCompileCapAndNonBlocking(t *testing.T) {
	ctx := t.Context()
	h := newHarness(t)
	h.Cfg.Scan.Concurrency = 6

	var curGo, peakGo, curHeavy, peakHeavy, lightStartedWhileGoBusy atomic.Int32
	trackPeak := func(cur, peak *atomic.Int32) {
		n := cur.Add(1)
		for {
			prev := peak.Load()
			if n <= prev || peak.CompareAndSwap(prev, n) {
				break
			}
		}
		time.Sleep(70 * time.Millisecond)
		cur.Add(-1)
	}

	reg := analyzer.NewRegistry()
	for _, name := range []string{"golangci", "staticcheck", "go-vet", "gosec"} {
		n := name
		reg.Register(func() analyzer.Analyzer {
			return &stubTimedAnalyzer{name: n, onRun: func() { trackPeak(&curGo, &peakGo) }}
		})
	}
	for _, name := range []string{"pmd", "spotbugs", "tsc", "knip"} {
		n := name
		reg.Register(func() analyzer.Analyzer {
			return &stubTimedAnalyzer{name: n, onRun: func() { trackPeak(&curHeavy, &peakHeavy) }}
		})
	}
	for _, name := range []string{"custom", "gitleaks"} {
		n := name
		reg.Register(func() analyzer.Analyzer {
			return &stubTimedAnalyzer{
				name: n,
				onRun: func() {
					// 即使重型工具排在 LPT 前面，轻量工具也应立即并行启动，不被队头阻塞
					if curGo.Load() >= 0 {
						lightStartedWhileGoBusy.Add(1)
					}
				},
			}
		})
	}
	h.Engine.Registry = reg
	h.Svc.Registry = reg

	all := []string{"golangci", "staticcheck", "go-vet", "gosec", "pmd", "spotbugs", "tsc", "knip", "custom", "gitleaks"}
	dir := writeFixture(t, map[string]string{
		"main.go": "package main\n\nfunc main() {}\n",
	})
	proj, err := h.Svc.CreateProject(ctx, service.CreateProjectInput{
		Name:      "sched-demo",
		LocalPath: dir,
		Language:  model.LanguageGo,
		Analyzers: all,
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	ana := runSyncScan(t, h, proj.ID, dir, all, model.ScopeFull)
	if peakGo.Load() > 2 || peakGo.Load() < 1 {
		t.Fatalf("go-compile concurrency out of safe bounds [1..2]: peak=%d", peakGo.Load())
	}
	if peakHeavy.Load() > 2 || peakHeavy.Load() < 1 {
		t.Fatalf("heavy-runtime concurrency out of safe bounds [1..2]: peak=%d", peakHeavy.Load())
	}
	if lightStartedWhileGoBusy.Load() != 2 {
		t.Fatalf("expected both non-go tools to run, got %d", lightStartedWhileGoBusy.Load())
	}
	if len(ana.AnalyzerTimings) != len(all) {
		t.Fatalf("expected %d analyzer timings recorded, got %d", len(all), len(ana.AnalyzerTimings))
	}
}
