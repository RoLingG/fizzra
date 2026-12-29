package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/store"
)

const (
	maxDiffChangedItems   = 500
	maxDiffPersistedItems = 200
)

// AnalysisDiffSummary 对比双方（基线 / 目标）的精简元数据快照
type AnalysisDiffSummary struct {
	ID               string    `json:"id"`
	CreatedAt        time.Time `json:"createdAt"`
	Trigger          string    `json:"trigger"`
	Branch           string    `json:"branch,omitempty"`
	Scope            string    `json:"scope,omitempty"`
	Score            float64   `json:"score"`
	GateStatus       string    `json:"gateStatus"`
	TotalIssues      int       `json:"totalIssues"`
	CriticalIssues   int       `json:"criticalIssues"`
	ErrorIssues      int       `json:"errorIssues"`
	WarningIssues    int       `json:"warningIssues"`
	InfoIssues       int       `json:"infoIssues"`
	SuppressedIssues int       `json:"suppressedIssues"`
	Analyzers        []string  `json:"analyzers"`
	Incomplete       bool      `json:"incomplete"`
}

// AnalysisDiffDelta 目标扫描相对基线扫描的数值变化（正值表示目标高于基线）
type AnalysisDiffDelta struct {
	Score            float64 `json:"score"`
	TotalIssues      int     `json:"totalIssues"`
	CriticalIssues   int     `json:"criticalIssues"`
	ErrorIssues      int     `json:"errorIssues"`
	WarningIssues    int     `json:"warningIssues"`
	InfoIssues       int     `json:"infoIssues"`
	SuppressedIssues int     `json:"suppressedIssues"`
	AvgComplexity    float64 `json:"avgComplexity"`
	MaxComplexity    int     `json:"maxComplexity"`
	Duplication      float64 `json:"duplication"`
	Coverage         float64 `json:"coverage"`
	CodeLines        int     `json:"codeLines"`
	DurationMS       int64   `json:"durationMs"`
}

// AnalysisDiff 描述同一项目两次已完成扫描之间的结构化增量对比
type AnalysisDiff struct {
	ProjectID         string              `json:"projectId"`
	Base              AnalysisDiffSummary `json:"base"`
	Target            AnalysisDiffSummary `json:"target"`
	Delta             AnalysisDiffDelta   `json:"delta"`
	GateChanged       bool                `json:"gateChanged"`
	AnalyzersMatch    bool                `json:"analyzersMatch"`
	AddedAnalyzers    []string            `json:"addedAnalyzers,omitempty"`
	RemovedAnalyzers  []string            `json:"removedAnalyzers,omitempty"`
	ComparableWarning string              `json:"comparableWarning,omitempty"`
	AddedCount        int                 `json:"addedCount"`
	ResolvedCount     int                 `json:"resolvedCount"`
	PersistedCount    int                 `json:"persistedCount"`
	Added             []model.Issue       `json:"added"`
	Resolved          []model.Issue       `json:"resolved"`
	Persisted         []model.Issue       `json:"persisted"`
}

// CompareAnalyses 对比同项目两次已完成分析的问题指纹增减与关键指标变化
//
// baseID 为空时自动选取同项目紧邻 target 之前最近一次成功扫描作为基线，两侧均只比对
// 活跃（open）问题，并在分析器范围不一致或任一扫描不完整时显式提示
func (s *Service) CompareAnalyses(ctx context.Context, baseID, targetID string) (*AnalysisDiff, error) {
	targetID = strings.TrimSpace(targetID)
	baseID = strings.TrimSpace(baseID)
	if targetID == "" {
		return nil, fmt.Errorf("%w: target analysis id is required", ErrInvalid)
	}

	target, err := s.Data.Analyses().Get(targetID)
	if err != nil {
		return nil, err
	}
	if target.Status != model.StatusSuccess {
		return nil, fmt.Errorf("%w: target analysis %s is %s, only completed analyses can be compared", ErrInvalid, target.ID, target.Status)
	}

	var base *model.Analysis
	if baseID == "" {
		base, err = s.findPreviousSuccessAnalysis(target)
		if err != nil {
			return nil, err
		}
	} else {
		if baseID == target.ID {
			return nil, fmt.Errorf("%w: cannot compare an analysis with itself", ErrInvalid)
		}
		base, err = s.Data.Analyses().Get(baseID)
		if err != nil {
			return nil, err
		}
		if base.ProjectID != target.ProjectID {
			return nil, fmt.Errorf("%w: analyses belong to different projects", ErrInvalid)
		}
		if base.Status != model.StatusSuccess {
			return nil, fmt.Errorf("%w: base analysis %s is %s, only completed analyses can be compared", ErrInvalid, base.ID, base.Status)
		}
	}

	openFilter := store.IssueFilter{
		Statuses: []string{model.IssueStatusOpen},
		OrderBy:  "severity",
	}
	baseIssues, err := s.Data.Issues().ListByAnalysis(base.ID, openFilter)
	if err != nil {
		return nil, err
	}
	targetIssues, err := s.Data.Issues().ListByAnalysis(target.ID, openFilter)
	if err != nil {
		return nil, err
	}

	added, resolved, persisted := diffIssuesByFingerprint(baseIssues, targetIssues)
	addedAn, removedAn := diffStringSets(base.Analyzers, target.Analyzers)
	analyzersMatch := len(addedAn) == 0 && len(removedAn) == 0

	var warnParts []string
	if !analyzersMatch {
		warnParts = append(warnParts, "analyzer sets differ between baseline and target scans")
	}
	if normalizedScope(base.Scope) != normalizedScope(target.Scope) {
		warnParts = append(warnParts, "scan scopes differ (full vs changed)")
	}
	if base.Incomplete || target.Incomplete {
		warnParts = append(warnParts, "one or both scans are incomplete")
	}

	diff := &AnalysisDiff{
		ProjectID:         target.ProjectID,
		Base:              toDiffSummary(base),
		Target:            toDiffSummary(target),
		Delta:             computeDiffDelta(base, target),
		GateChanged:       base.GateStatus != target.GateStatus,
		AnalyzersMatch:    analyzersMatch,
		AddedAnalyzers:    addedAn,
		RemovedAnalyzers:  removedAn,
		ComparableWarning: strings.Join(warnParts, "; "),
		AddedCount:        len(added),
		ResolvedCount:     len(resolved),
		PersistedCount:    len(persisted),
		Added:             capIssueSlice(added, maxDiffChangedItems),
		Resolved:          capIssueSlice(resolved, maxDiffChangedItems),
		Persisted:         capIssueSlice(persisted, maxDiffPersistedItems),
	}
	return diff, nil
}

func (s *Service) findPreviousSuccessAnalysis(target *model.Analysis) (*model.Analysis, error) {
	history, err := s.Data.Analyses().ListByProject(target.ProjectID, 100)
	if err != nil {
		return nil, err
	}
	seenTarget := false
	for i := range history {
		item := history[i]
		if item.ID == target.ID {
			seenTarget = true
			continue
		}
		if item.Status != model.StatusSuccess {
			continue
		}
		if normalizedScope(item.Scope) != model.ScopeFull {
			continue
		}
		if seenTarget || item.CreatedAt.Before(target.CreatedAt) {
			copyItem := item
			return &copyItem, nil
		}
	}
	return nil, fmt.Errorf("%w: no earlier completed analysis to compare against", ErrNotFound)
}

func toDiffSummary(a *model.Analysis) AnalysisDiffSummary {
	analyzers := append([]string(nil), a.Analyzers...)
	slices.Sort(analyzers)
	return AnalysisDiffSummary{
		ID:               a.ID,
		CreatedAt:        a.CreatedAt,
		Trigger:          a.Trigger,
		Branch:           a.Branch,
		Scope:            normalizedScope(a.Scope),
		Score:            a.Score,
		GateStatus:       a.GateStatus,
		TotalIssues:      a.TotalIssues,
		CriticalIssues:   a.CriticalIssues,
		ErrorIssues:      a.ErrorIssues,
		WarningIssues:    a.WarningIssues,
		InfoIssues:       a.InfoIssues,
		SuppressedIssues: a.SuppressedIssues,
		Analyzers:        analyzers,
		Incomplete:       a.Incomplete,
	}
}

func computeDiffDelta(base, target *model.Analysis) AnalysisDiffDelta {
	return AnalysisDiffDelta{
		Score:            roundOneDecimal(target.Score - base.Score),
		TotalIssues:      target.TotalIssues - base.TotalIssues,
		CriticalIssues:   target.CriticalIssues - base.CriticalIssues,
		ErrorIssues:      target.ErrorIssues - base.ErrorIssues,
		WarningIssues:    target.WarningIssues - base.WarningIssues,
		InfoIssues:       target.InfoIssues - base.InfoIssues,
		SuppressedIssues: target.SuppressedIssues - base.SuppressedIssues,
		AvgComplexity:    roundOneDecimal(target.Metrics.AvgComplexity - base.Metrics.AvgComplexity),
		MaxComplexity:    target.Metrics.MaxComplexity - base.Metrics.MaxComplexity,
		Duplication:      roundOneDecimal(target.Metrics.Duplication - base.Metrics.Duplication),
		Coverage:         roundOneDecimal(target.Metrics.Coverage - base.Metrics.Coverage),
		CodeLines:        target.Metrics.CodeLines - base.Metrics.CodeLines,
		DurationMS:       target.DurationMS - base.DurationMS,
	}
}

func normalizedScope(raw string) string {
	if raw == model.ScopeChanged {
		return model.ScopeChanged
	}
	return model.ScopeFull
}

func roundOneDecimal(v float64) float64 {
	return math.Round(v*10) / 10
}

// diffIssuesByFingerprint 按指纹多重集精确划分新增、已修复与持续存在三组问题
func diffIssuesByFingerprint(baseIssues, targetIssues []model.Issue) (added, resolved, persisted []model.Issue) {
	baseBuckets := make(map[string][]model.Issue, len(baseIssues))
	for _, iss := range baseIssues {
		key := issueDiffKey(iss)
		baseBuckets[key] = append(baseBuckets[key], iss)
	}

	for _, iss := range targetIssues {
		key := issueDiffKey(iss)
		if list := baseBuckets[key]; len(list) > 0 {
			persisted = append(persisted, iss)
			baseBuckets[key] = list[1:]
		} else {
			added = append(added, iss)
		}
	}

	for _, rest := range baseBuckets {
		resolved = append(resolved, rest...)
	}

	sortDiffIssues(added)
	sortDiffIssues(resolved)
	sortDiffIssues(persisted)
	return added, resolved, persisted
}

func issueDiffKey(iss model.Issue) string {
	if iss.Fingerprint != "" {
		return iss.Fingerprint
	}
	return iss.Analyzer + "\x00" + iss.Rule + "\x00" + iss.File + "\x00" + iss.Message
}

func sortDiffIssues(items []model.Issue) {
	slices.SortFunc(items, func(a, b model.Issue) int {
		if a.SeverityRank != b.SeverityRank {
			return a.SeverityRank - b.SeverityRank
		}
		if a.File != b.File {
			return strings.Compare(a.File, b.File)
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Rule, b.Rule)
	})
}

func capIssueSlice(in []model.Issue, limit int) []model.Issue {
	if len(in) == 0 {
		return []model.Issue{}
	}
	if limit > 0 && len(in) > limit {
		return in[:limit]
	}
	return in
}

func diffStringSets(base, target []string) (added, removed []string) {
	baseSet := make(map[string]struct{}, len(base))
	for _, s := range base {
		baseSet[s] = struct{}{}
	}
	targetSet := make(map[string]struct{}, len(target))
	for _, s := range target {
		targetSet[s] = struct{}{}
	}

	for s := range targetSet {
		if _, ok := baseSet[s]; !ok {
			added = append(added, s)
		}
	}
	for s := range baseSet {
		if _, ok := targetSet[s]; !ok {
			removed = append(removed, s)
		}
	}
	slices.Sort(added)
	slices.Sort(removed)
	return added, removed
}
