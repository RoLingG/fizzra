package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/quality"
	"github.com/rolingg/fizzra/backend/internal/store"
)

const maxTriageNoteRunes = 500

// ListIssues 返回某次分析的问题，并应用过滤条件
func (s *Service) ListIssues(ctx context.Context, analysisID string, filter store.IssueFilter) ([]model.Issue, int64, error) {
	total, err := s.Data.Issues().CountByAnalysis(analysisID, filter)
	if err != nil {
		return nil, 0, err
	}
	issues, err := s.Data.Issues().ListByAnalysis(analysisID, filter)
	if err != nil {
		return nil, 0, err
	}
	return issues, total, nil
}

// GetIssue 返回单条问题
func (s *Service) GetIssue(ctx context.Context, id string) (*model.Issue, error) {
	return s.Data.Issues().Get(id)
}

// SetIssueStatus 更新单条问题的处理状态（忽略、误报或重新打开）
// 同时在事务内重算所属分析的评分、计数与门禁结论
func (s *Service) SetIssueStatus(ctx context.Context, id, status, note string) (*model.Issue, error) {
	switch status {
	case model.IssueStatusOpen, model.IssueStatusIgnored, model.IssueStatusFalsePositive:
	default:
		return nil, fmt.Errorf("%w: status must be open, ignored or false_positive", ErrInvalid)
	}

	cleanNote := strings.TrimSpace(note)
	if len([]rune(cleanNote)) > maxTriageNoteRunes {
		return nil, fmt.Errorf("%w: triage note cannot exceed %d characters", ErrInvalid, maxTriageNoteRunes)
	}
	if status == model.IssueStatusOpen {
		// 重新打开后清掉旧备注，避免历史忽略说明误导后续排查
		cleanNote = ""
	}

	var updated *model.Issue
	err := s.Data.WithTx(func(tx store.Data) error {
		issue, err := tx.Issues().Get(id)
		if err != nil {
			return err
		}

		now := time.Now()
		issue.Status = status
		issue.TriageNote = cleanNote
		issue.TriagedAt = &now
		if err := tx.Issues().Update(issue); err != nil {
			return err
		}

		if err := s.recalculateAnalysisLocked(ctx, tx, issue.Analysis); err != nil {
			return err
		}
		updated = issue
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// recalculateAnalysisLocked 在问题状态变更后按与引擎一致的口径重算单次已完成分析的计数、评分与门禁
func (s *Service) recalculateAnalysisLocked(ctx context.Context, tx store.Data, analysisID string) error {
	analysis, err := tx.Analyses().Get(analysisID)
	if err != nil {
		return err
	}
	if analysis.Status != model.StatusSuccess {
		return nil
	}

	allIssues, err := tx.Issues().ListByAnalysis(analysis.ID, store.IssueFilter{})
	if err != nil {
		return err
	}

	active, suppressed := 0, 0
	var crit, errCnt, warn, info int
	for _, iss := range allIssues {
		if iss.Status != "" && iss.Status != model.IssueStatusOpen {
			suppressed++
			continue
		}
		active++
		switch iss.Severity {
		case model.SeverityCritical:
			crit++
		case model.SeverityError:
			errCnt++
		case model.SeverityWarning:
			warn++
		case model.SeverityInfo:
			info++
		}
	}

	snap := s.Cfg.ScanSnapshot()
	scored := quality.ScoredIssues(allIssues, func(name string) bool {
		flag, flagErr := snap.ScanFlag(name, "scoredTransitive", false)
		return flagErr == nil && flag
	})
	qIn := quality.Input{
		Issues:  scored,
		Metrics: analysis.Metrics,
		Loc:     analysis.Metrics.CodeLines,
	}
	scoreRes := quality.Score(qIn, quality.DefaultWeights(), quality.DefaultThresholds())

	gateModel, err := tx.QualityGates().Get(analysis.ProjectID)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		gateModel = &model.QualityGate{
			MinScore:      s.Cfg.Quality.MinScore,
			MaxCritical:   s.Cfg.Quality.MaxCritical,
			MaxHigh:       s.Cfg.Quality.MaxHigh,
			MaxComplexity: s.Cfg.Quality.MaxComplexity,
			MinCoverage:   s.Cfg.Quality.MinCoverage,
			Enabled:       true,
		}
	}
	gateRes := quality.Evaluate(GateFromModel(gateModel), scoreRes, qIn)

	// 保持与引擎一致的不完整否决语义
	// 不能因为人工忽略了几条问题，就把分析器失败的扫描改成通过
	if len(analysis.FailedAnalyzers) > 0 && gateRes.Passed {
		gateRes.Status = model.GateFailed
		gateRes.Reason = fmt.Sprintf(
			"%d analyzer(s) failed, so this scan is incomplete and cannot be trusted to pass. Blocking analyzer: %s.",
			len(analysis.FailedAnalyzers), analysis.FailedAnalyzers[0])
	} else if analysis.NoAnalyzerRan && analysis.AnalyzersCompleted == 0 && gateRes.Passed {
		gateRes.Status = model.GateFailed
		if analysis.GateReason != "" {
			gateRes.Reason = analysis.GateReason
		}
	}

	analysis.TotalIssues = active
	analysis.SuppressedIssues = suppressed
	analysis.CriticalIssues = crit
	analysis.ErrorIssues = errCnt
	analysis.WarningIssues = warn
	analysis.InfoIssues = info
	analysis.Score = scoreRes.Score
	analysis.GateStatus = gateRes.Status
	analysis.GateReason = gateRes.Reason

	return tx.Analyses().Update(analysis)
}

// IssueStats 汇总某次分析的问题分布
// 计数仅包含活跃（open）问题，另附已忽略与误报总数
type IssueStats struct {
	Total      int              `json:"total"`
	Suppressed int              `json:"suppressed"`
	BySeverity map[string]int   `json:"bySeverity"`
	ByAnalyzer map[string]int   `json:"byAnalyzer"`
	TopRules   []store.RuleStat `json:"topRules"`
}

// StatsForAnalysis 汇总某次分析的问题
func (s *Service) StatsForAnalysis(ctx context.Context, analysisID string) (IssueStats, error) {
	out := IssueStats{
		BySeverity: map[string]int{},
		ByAnalyzer: map[string]int{},
	}

	bySeverity, err := s.Data.Issues().CountBySeverity(analysisID)
	if err != nil {
		return out, err
	}
	for _, sev := range model.AllSeverities {
		out.BySeverity[string(sev)] = bySeverity[sev]
		out.Total += bySeverity[sev]
	}

	suppressed, err := s.Data.Issues().CountByAnalysis(analysisID, store.IssueFilter{
		Statuses: []string{model.IssueStatusIgnored, model.IssueStatusFalsePositive},
	})
	if err != nil {
		return out, err
	}
	out.Suppressed = int(suppressed)

	if out.ByAnalyzer, err = s.Data.Issues().CountByAnalyzer(analysisID); err != nil {
		return out, err
	}
	if out.TopRules, err = s.Data.Issues().CountByRule(analysisID, 15); err != nil {
		return out, err
	}
	return out, nil
}
