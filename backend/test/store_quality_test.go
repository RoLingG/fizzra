package fizzratest

import (
	"errors"
	"testing"
	"time"

	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/quality"
	"github.com/rolingg/fizzra/backend/internal/store"
)

func TestStoreTransactionAndAIInsights(t *testing.T) {
	h := newHarness(t)

	proj := &model.Project{
		ID:        model.NewID("prj"),
		Name:      "tx-demo",
		LocalPath: t.TempDir(),
		Language:  model.LanguageGo,
	}
	if err := h.Data.Projects().Create(proj); err != nil {
		t.Fatalf("create project: %v", err)
	}

	// 事务中途报错应完整回滚
	boom := errors.New("rollback sentinel")
	err := h.Data.WithTx(func(tx store.Data) error {
		if err := tx.Settings().Set("tx.key", "temp"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("expected rollback sentinel, got %v", err)
	}
	if _, err := h.Data.Settings().Get("tx.key"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected rolled back key not found, got %v", err)
	}

	// AIInsight 缓存写入与读取
	rec := &model.AIInsight{
		ID:           model.NewID("aii"),
		ProjectID:    proj.ID,
		AnalysisID:   "ana_demo",
		Kind:         model.AIInsightKindScanSummary,
		ProviderName: "local",
		Model:        "test-model",
		ContentMD:    "summary body",
		CreatedAt:    time.Now(),
	}
	if err := h.Data.AIInsights().Create(rec); err != nil {
		t.Fatalf("create ai insight: %v", err)
	}
	got, err := h.Data.AIInsights().LatestForAnalysis("ana_demo", model.AIInsightKindScanSummary)
	if err != nil || got.ContentMD != "summary body" {
		t.Fatalf("load ai insight: got=%+v err=%v", got, err)
	}
}

func TestQualityScoredIssuesExcludesSuppressedAndTransitive(t *testing.T) {
	issues := []model.Issue{
		{ID: "1", Analyzer: "custom", Severity: model.SeverityCritical, Status: model.IssueStatusOpen},
		{ID: "2", Analyzer: "custom", Severity: model.SeverityCritical, Status: model.IssueStatusFalsePositive},
		{ID: "3", Analyzer: "custom", Severity: model.SeverityError, Status: model.IssueStatusIgnored},
		{ID: "4", Analyzer: "govulncheck", Severity: model.SeverityError, Status: model.IssueStatusOpen, Origin: model.OriginTransitive},
		{ID: "5", Analyzer: "osv-scanner", Severity: model.SeverityError, Status: model.IssueStatusOpen, Origin: model.OriginTransitive},
	}

	scored := quality.ScoredIssues(issues, func(name string) bool {
		return name == "osv-scanner"
	})
	if len(scored) != 2 || scored[0].ID != "1" || scored[1].ID != "5" {
		t.Fatalf("unexpected scored issues: %+v", scored)
	}

	// 仅有已忽略与误报项时不应触发门禁失败
	onlySuppressed := quality.ScoredIssues(issues[1:3], nil)
	in := quality.Input{
		Issues:  onlySuppressed,
		Metrics: model.Metrics{Files: 4, CodeLines: 400, Functions: 10, AvgComplexity: 3, MaxComplexity: 6},
		Loc:     400,
	}
	scoreRes := quality.Score(in, quality.DefaultWeights(), quality.DefaultThresholds())
	gateRes := quality.Evaluate(quality.DefaultGate(), scoreRes, in)
	if !gateRes.Passed || scoreRes.Score < 90 || quality.Grade(scoreRes.Score) != "A" {
		t.Fatalf("expected clean A grade pass, got score=%.1f grade=%s passed=%v (%s)",
			scoreRes.Score, quality.Grade(scoreRes.Score), gateRes.Passed, gateRes.Reason)
	}
}
