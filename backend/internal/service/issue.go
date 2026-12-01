package service

import (
	"context"
	"fmt"

	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/store"
)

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

// SetIssueStatus 记录一次分诊决定（忽略 / 误报）
func (s *Service) SetIssueStatus(ctx context.Context, id, status string) (*model.Issue, error) {
	switch status {
	case model.IssueStatusOpen, model.IssueStatusIgnored, model.IssueStatusFalsePositive:
	default:
		return nil, fmt.Errorf("%w: status must be open, ignored or false_positive", ErrInvalid)
	}

	issue, err := s.Data.Issues().Get(id)
	if err != nil {
		return nil, err
	}
	issue.Status = status
	if err := s.Data.Issues().Update(issue); err != nil {
		return nil, err
	}
	return issue, nil
}

// IssueStats 某次分析的问题汇总
type IssueStats struct {
	Total      int              `json:"total"`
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

	if out.ByAnalyzer, err = s.Data.Issues().CountByAnalyzer(analysisID); err != nil {
		return out, err
	}
	if out.TopRules, err = s.Data.Issues().CountByRule(analysisID, 15); err != nil {
		return out, err
	}
	return out, nil
}
