package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/quality"
	"github.com/rolingg/fizzra/backend/internal/service"
	"github.com/rolingg/fizzra/backend/internal/store"
)

const (
	defaultMCPScanTimeout = 5 * time.Minute
	maxMCPScanTimeout     = 30 * time.Minute
	defaultListLimit      = 50
	maxListLimit          = 200
	defaultContextLines   = 25
	maxContextLines       = 120
	maxContextFileBytes   = 2 << 20 // 2 MiB
	maxVerifyItems        = 30
)

// toolDefinitions 返回对外暴露的 5 个精炼确定性质量工具
func toolDefinitions() []ToolDef {
	return []ToolDef{
		{
			Name:        "fizzra_scan",
			Description: "Run a deterministic Fizzra code quality scan on a local directory or registered project. Returns the quality score, grade, quality gate verdict, issue counts, and any skipped or failed analyzers.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Local repository directory path to scan. Defaults to '.' when both path and project are omitted.",
					},
					"project": map[string]any{
						"type":        "string",
						"description": "Registered Fizzra project ID or name. Takes precedence over path when set.",
					},
					"analyzers": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Optional subset of analyzer names to run (e.g. ['golangci', 'gosec']). Omit to run the project's configured default set.",
					},
					"changedOnly": map[string]any{
						"type":        "boolean",
						"description": "Optional: restrict scan to Git changed/untracked files (full scan remains the default and authoritative gate).",
					},
					"baseRef": map[string]any{
						"type":        "string",
						"description": "Optional Git base ref (e.g. 'origin/main') to scope changed-file scanning; implies changedOnly=true.",
					},
					"timeoutSeconds": map[string]any{
						"type":        "integer",
						"description": "Optional timeout budget in seconds (default 300, max 1800).",
					},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: true},
		},
		{
			Name:        "fizzra_list_issues",
			Description: "Query structured issues from a Fizzra analysis with exact filters (severity, analyzer, rule, file, status, newOnly). Defaults to open issues sorted by severity.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"analysisId": map[string]any{
						"type":        "string",
						"description": "Specific analysis ID to query. If omitted, uses the latest completed analysis for the project.",
					},
					"project": map[string]any{
						"type":        "string",
						"description": "Project ID, name, or local directory path. Defaults to '.' when both analysisId and project are omitted.",
					},
					"severities": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": []string{"critical", "error", "warning", "info"}},
						"description": "Filter by severity levels.",
					},
					"analyzers": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Filter by analyzer names.",
					},
					"rules": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Filter by rule identifiers.",
					},
					"statuses": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": []string{"open", "ignored", "false_positive"}},
						"description": "Filter by triage status. Defaults to ['open'].",
					},
					"file": map[string]any{
						"type":        "string",
						"description": "Filter by file path substring.",
					},
					"search": map[string]any{
						"type":        "string",
						"description": "Free-text substring match on message, rule, or file.",
					},
					"newOnly": map[string]any{
						"type":        "boolean",
						"description": "Only return issues newly introduced compared to recent scan baselines.",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "Maximum issues to return (default 50, max 200).",
					},
					"offset": map[string]any{
						"type":        "integer",
						"description": "Pagination offset (default 0).",
					},
					"orderBy": map[string]any{
						"type":        "string",
						"enum":        []string{"severity", "file", "analyzer", "recent"},
						"description": "Sort order (default 'severity').",
					},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true},
		},
		{
			Name:        "fizzra_get_issue",
			Description: "Fetch full diagnostic context for a single issue: metadata, rule advice, built-in fix example, dependency chain, numbered source context window from the repository, and other open issues in the same file.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"issueId"},
				"properties": map[string]any{
					"issueId": map[string]any{
						"type":        "string",
						"description": "Issue ID returned by fizzra_list_issues.",
					},
					"contextLines": map[string]any{
						"type":        "integer",
						"description": "Number of source lines to include before and after the flagged line (default 25, max 120).",
					},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true},
		},
		{
			Name:        "fizzra_verify",
			Description: "Re-run only the affected analyzer(s) after code edits to objectively verify whether target issues were resolved and whether any new issues were introduced. Preserves the dashboard's full-scan baseline when running a subset.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"issueIds": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Issue IDs to verify. Automatically resolves the project, baseline analysis, and required analyzers.",
					},
					"path": map[string]any{
						"type":        "string",
						"description": "Local repository directory path (optional when issueIds or project is provided).",
					},
					"project": map[string]any{
						"type":        "string",
						"description": "Registered project ID or name (optional when issueIds or path is provided).",
					},
					"analyzers": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Explicit analyzer names to re-run (merged with analyzers inferred from issueIds).",
					},
					"baselineAnalysisId": map[string]any{
						"type":        "string",
						"description": "Baseline analysis ID to diff against. Defaults to the analysis of issueIds or the project's latest analysis.",
					},
					"timeoutSeconds": map[string]any{
						"type":        "integer",
						"description": "Optional timeout budget in seconds (default 300, max 1800).",
					},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: true},
		},
		{
			Name:        "fizzra_gate_status",
			Description: "Inspect the project's quality gate thresholds versus the latest (or specified) analysis, returning every failing condition so you know exactly what remains to pass the gate.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project": map[string]any{
						"type":        "string",
						"description": "Project ID, name, or local directory path. Defaults to '.' when omitted.",
					},
					"analysisId": map[string]any{
						"type":        "string",
						"description": "Optional specific analysis ID to evaluate.",
					},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true},
		},
	}
}

// ---------------------------------------------------------------------------
// 1. fizzra_scan
// ---------------------------------------------------------------------------

type scanArgs struct {
	Path           string   `json:"path"`
	Project        string   `json:"project"`
	Analyzers      []string `json:"analyzers"`
	ChangedOnly    bool     `json:"changedOnly"`
	BaseRef        string   `json:"baseRef"`
	TimeoutSeconds int      `json:"timeoutSeconds"`
}

type issueCounts struct {
	Total      int `json:"total"`
	Critical   int `json:"critical"`
	Error      int `json:"error"`
	Warning    int `json:"warning"`
	Info       int `json:"info"`
	Suppressed int `json:"suppressed,omitempty"`
}

type scanToolOutput struct {
	ProjectID        string                `json:"projectId"`
	ProjectName      string                `json:"projectName"`
	LocalPath        string                `json:"localPath,omitempty"`
	Language         string                `json:"language"`
	Modules          []model.ProjectModule `json:"modules,omitempty"`
	AnalysisID       string                `json:"analysisId"`
	Status           string                `json:"status"`
	Scope            string                `json:"scope,omitempty"`
	BaseRef          string                `json:"baseRef,omitempty"`
	ChangedFiles     []string              `json:"changedFiles,omitempty"`
	ScopeNote        string                `json:"scopeNote,omitempty"`
	Score            float64               `json:"score"`
	Grade            string                `json:"grade"`
	GateStatus       string                `json:"gateStatus"`
	GateReason       string                `json:"gateReason"`
	Counts           issueCounts           `json:"counts"`
	Incomplete       bool                  `json:"incomplete"`
	NoAnalyzerRan    bool                  `json:"noAnalyzerRan"`
	FailedAnalyzers  []string              `json:"failedAnalyzers,omitempty"`
	FailureReasons   []string              `json:"failureReasons,omitempty"`
	SkippedAnalyzers []string              `json:"skippedAnalyzers,omitempty"`
	SkippedTools     []string              `json:"skippedTools,omitempty"`
	DurationMS       int64                 `json:"durationMs"`
}

func (s *Server) toolScan(ctx context.Context, raw json.RawMessage) (*scanToolOutput, error) {
	var args scanArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}

	project, err := s.resolveOrRegisterProject(ctx, args.Path, args.Project)
	if err != nil {
		return nil, err
	}

	cleanAnalyzers := cleanStringSlice(args.Analyzers)
	if len(cleanAnalyzers) > 0 && s.Svc != nil && s.Svc.Registry != nil {
		if _, err := s.Svc.Registry.New(cleanAnalyzers); err != nil {
			return nil, fmt.Errorf("invalid analyzers: %w", err)
		}
	}

	scope := model.ScopeFull
	baseRef := strings.TrimSpace(args.BaseRef)
	if args.ChangedOnly || baseRef != "" {
		scope = model.ScopeChanged
	}

	analysis, err := s.runSyncAnalysisWithScope(ctx, project, cleanAnalyzers, scope, baseRef, parseTimeout(args.TimeoutSeconds))
	if err != nil {
		return nil, err
	}

	scopeNote := ""
	if analysis.Scope == model.ScopeChanged {
		scopeNote = "Optional changed-file scan only covers modified Git files and does not replace a full-repository gate scan."
	}

	return &scanToolOutput{
		ProjectID:        project.ID,
		ProjectName:      project.Name,
		LocalPath:        project.LocalPath,
		Language:         project.Language,
		Modules:          project.EffectiveModules(),
		AnalysisID:       analysis.ID,
		Status:           analysis.Status,
		Scope:            analysis.Scope,
		BaseRef:          analysis.BaseRef,
		ChangedFiles:     analysis.ChangedFiles,
		ScopeNote:        scopeNote,
		Score:            analysis.Score,
		Grade:            quality.Grade(analysis.Score),
		GateStatus:       analysis.GateStatus,
		GateReason:       analysis.GateReason,
		Counts:           countsFromAnalysis(analysis),
		Incomplete:       analysis.Incomplete,
		NoAnalyzerRan:    analysis.NoAnalyzerRan,
		FailedAnalyzers:  analysis.FailedAnalyzers,
		FailureReasons:   analysis.FailureReasons,
		SkippedAnalyzers: analysis.SkippedAnalyzers,
		SkippedTools:     analysis.SkippedTools,
		DurationMS:       analysis.DurationMS,
	}, nil
}

// ---------------------------------------------------------------------------
// 2. fizzra_list_issues
// ---------------------------------------------------------------------------

type listIssuesArgs struct {
	AnalysisID string   `json:"analysisId"`
	Project    string   `json:"project"`
	Severities []string `json:"severities"`
	Analyzers  []string `json:"analyzers"`
	Rules      []string `json:"rules"`
	Statuses   []string `json:"statuses"`
	File       string   `json:"file"`
	Search     string   `json:"search"`
	NewOnly    bool     `json:"newOnly"`
	Limit      int      `json:"limit"`
	Offset     int      `json:"offset"`
	OrderBy    string   `json:"orderBy"`
}

type issueSummaryItem struct {
	ID          string         `json:"id"`
	Severity    model.Severity `json:"severity"`
	Analyzer    string         `json:"analyzer"`
	Rule        string         `json:"rule"`
	Message     string         `json:"message"`
	File        string         `json:"file"`
	Line        int            `json:"line"`
	Column      int            `json:"column,omitempty"`
	Status      string         `json:"status"`
	TriageNote  string         `json:"triageNote,omitempty"`
	IsNew       bool           `json:"isNew"`
	Origin      string         `json:"origin,omitempty"`
	HasFix      bool           `json:"hasFix"`
	Fingerprint string         `json:"fingerprint"`
}

type listIssuesOutput struct {
	AnalysisID      string             `json:"analysisId"`
	ProjectID       string             `json:"projectId"`
	ProjectName     string             `json:"projectName"`
	Total           int64              `json:"total"`
	SuppressedCount int                `json:"suppressedCount,omitempty"`
	Limit           int                `json:"limit"`
	Offset          int                `json:"offset"`
	Issues          []issueSummaryItem `json:"issues"`
}

func (s *Server) toolListIssues(ctx context.Context, raw json.RawMessage) (*listIssuesOutput, error) {
	var args listIssuesArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}

	project, analysis, err := s.resolveProjectAndAnalysis(ctx, args.Project, args.AnalysisID)
	if err != nil {
		return nil, err
	}

	var sevs []model.Severity
	for _, rawSev := range args.Severities {
		sev, err := model.ParseSeverityStrict(rawSev)
		if err != nil {
			return nil, err
		}
		sevs = append(sevs, sev)
	}

	statuses := cleanStringSlice(args.Statuses)
	if len(statuses) == 0 {
		statuses = []string{model.IssueStatusOpen}
	}
	for _, st := range statuses {
		switch st {
		case model.IssueStatusOpen, model.IssueStatusIgnored, model.IssueStatusFalsePositive:
		default:
			return nil, fmt.Errorf("unknown status %q (valid: open, ignored, false_positive)", st)
		}
	}

	limit := args.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	offset := max(args.Offset, 0)

	orderBy := strings.TrimSpace(args.OrderBy)
	if orderBy == "" {
		orderBy = "severity"
	}

	filter := store.IssueFilter{
		Severities: sevs,
		Analyzers:  cleanStringSlice(args.Analyzers),
		Rules:      cleanStringSlice(args.Rules),
		Statuses:   statuses,
		File:       strings.TrimSpace(args.File),
		Search:     strings.TrimSpace(args.Search),
		NewOnly:    args.NewOnly,
		Limit:      limit,
		Offset:     offset,
		OrderBy:    orderBy,
	}

	issues, total, err := s.Svc.ListIssues(ctx, analysis.ID, filter)
	if err != nil {
		return nil, err
	}

	items := make([]issueSummaryItem, 0, len(issues))
	for _, iss := range issues {
		items = append(items, toIssueSummary(iss))
	}

	return &listIssuesOutput{
		AnalysisID:      analysis.ID,
		ProjectID:       project.ID,
		ProjectName:     project.Name,
		Total:           total,
		SuppressedCount: analysis.SuppressedIssues,
		Limit:           limit,
		Offset:          offset,
		Issues:          items,
	}, nil
}

// ---------------------------------------------------------------------------
// 3. fizzra_get_issue
// ---------------------------------------------------------------------------

type getIssueArgs struct {
	IssueID      string `json:"issueId"`
	ContextLines int    `json:"contextLines"`
}

type sourceContext struct {
	StartLine  int    `json:"startLine"`
	EndLine    int    `json:"endLine"`
	TargetLine int    `json:"targetLine"`
	Snippet    string `json:"snippet"`
	Truncated  bool   `json:"truncated,omitempty"`
	Notice     string `json:"notice,omitempty"`
}

type verifyHint struct {
	IssueIDs  []string `json:"issueIds"`
	Analyzers []string `json:"analyzers"`
}

type getIssueOutput struct {
	Issue          model.Issue           `json:"issue"`
	ProjectName    string                `json:"projectName"`
	LocalPath      string                `json:"localPath,omitempty"`
	Language       string                `json:"language"`
	Modules        []model.ProjectModule `json:"modules,omitempty"`
	SourceContext  *sourceContext        `json:"sourceContext,omitempty"`
	SameFileIssues []issueSummaryItem    `json:"sameFileIssues,omitempty"`
	VerifyHint     verifyHint            `json:"verifyHint"`
}

func (s *Server) toolGetIssue(ctx context.Context, raw json.RawMessage) (*getIssueOutput, error) {
	var args getIssueArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	issueID := strings.TrimSpace(args.IssueID)
	if issueID == "" {
		return nil, fmt.Errorf("issueId is required")
	}

	issue, err := s.Data.Issues().Get(issueID)
	if err != nil {
		return nil, err
	}
	project, err := s.Data.Projects().Get(issue.Project)
	if err != nil {
		return nil, err
	}

	ctxLines := args.ContextLines
	if ctxLines <= 0 {
		ctxLines = defaultContextLines
	}
	if ctxLines > maxContextLines {
		ctxLines = maxContextLines
	}

	out := &getIssueOutput{
		Issue:       *issue,
		ProjectName: project.Name,
		LocalPath:   project.LocalPath,
		Language:    project.Language,
		Modules:     project.EffectiveModules(),
		VerifyHint: verifyHint{
			IssueIDs:  []string{issue.ID},
			Analyzers: []string{issue.Analyzer},
		},
	}

	if issue.File != "" {
		root := s.projectSourceRoot(project)
		if root != "" {
			out.SourceContext = readSafeSourceContext(root, issue.File, issue.Line, ctxLines, project.IgnorePaths)
		}

		// 拉取同文件其余未关闭问题，方便代理在同一轮修改里一并处理
		siblings, _, err := s.Svc.ListIssues(ctx, issue.Analysis, store.IssueFilter{
			File:     issue.File,
			Statuses: []string{model.IssueStatusOpen},
			Limit:    20,
			OrderBy:  "severity",
		})
		if err == nil {
			for _, sib := range siblings {
				if sib.ID == issue.ID || !sameRelPath(sib.File, issue.File) {
					continue
				}
				out.SameFileIssues = append(out.SameFileIssues, toIssueSummary(sib))
			}
		}
	}

	return out, nil
}

// ---------------------------------------------------------------------------
// 4. fizzra_verify
// ---------------------------------------------------------------------------

type verifyArgs struct {
	IssueIDs           []string `json:"issueIds"`
	Path               string   `json:"path"`
	Project            string   `json:"project"`
	Analyzers          []string `json:"analyzers"`
	BaselineAnalysisID string   `json:"baselineAnalysisId"`
	TimeoutSeconds     int      `json:"timeoutSeconds"`
}

type verifiedTargetIssue struct {
	IssueID     string         `json:"issueId"`
	Analyzer    string         `json:"analyzer"`
	Rule        string         `json:"rule"`
	Severity    model.Severity `json:"severity"`
	File        string         `json:"file"`
	Line        int            `json:"line"`
	Fingerprint string         `json:"fingerprint"`
	Resolved    bool           `json:"resolved"`
}

type verifyOutput struct {
	Verdict            string                `json:"verdict"`
	ProjectID          string                `json:"projectId"`
	ProjectName        string                `json:"projectName"`
	BaselineAnalysisID string                `json:"baselineAnalysisId,omitempty"`
	VerifyAnalysisID   string                `json:"verifyAnalysisId"`
	AnalyzersRun       []string              `json:"analyzersRun"`
	TargetIssues       []verifiedTargetIssue `json:"targetIssues,omitempty"`
	ResolvedCount      int                   `json:"resolvedCount"`
	RemainingCount     int                   `json:"remainingCount"`
	IntroducedCount    int                   `json:"introducedCount"`
	RemainingIssues    []issueSummaryItem    `json:"remainingIssues,omitempty"`
	IntroducedIssues   []issueSummaryItem    `json:"introducedIssues,omitempty"`
	Incomplete         bool                  `json:"incomplete"`
	NoAnalyzerRan      bool                  `json:"noAnalyzerRan"`
	FailedAnalyzers    []string              `json:"failedAnalyzers,omitempty"`
	FailureReasons     []string              `json:"failureReasons,omitempty"`
	SkippedAnalyzers   []string              `json:"skippedAnalyzers,omitempty"`
	SkippedTools       []string              `json:"skippedTools,omitempty"`
	DurationMS         int64                 `json:"durationMs"`
}

func (s *Server) toolVerify(ctx context.Context, raw json.RawMessage) (*verifyOutput, error) {
	var args verifyArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}

	plan, err := s.resolveVerifyPlan(ctx, args)
	if err != nil {
		return nil, err
	}

	baselineByFP, err := s.loadBaselineByFingerprint(plan.baselineID, plan.analyzers)
	if err != nil {
		return nil, err
	}

	// 定向子集复扫完成后恢复原 LastAnalysisID，避免 1 个分析器的微验证覆盖看板完整扫描基线
	prevLastAnalysisID := plan.project.LastAnalysisID

	verifyAnalysis, err := s.runSyncAnalysis(ctx, plan.project, plan.analyzers, parseTimeout(args.TimeoutSeconds))
	if err != nil {
		return nil, err
	}
	if prevLastAnalysisID != "" && prevLastAnalysisID != verifyAnalysis.ID {
		if restoreErr := s.Data.Projects().SetLastAnalysis(plan.project.ID, prevLastAnalysisID); restoreErr != nil {
			s.Log.Warn("restore project last analysis after verify failed", "project", plan.project.ID, "err", restoreErr)
		}
	}

	newIssues, err := s.Data.Issues().ListByAnalysis(verifyAnalysis.ID, store.IssueFilter{
		Statuses: []string{model.IssueStatusOpen},
		OrderBy:  "severity",
	})
	if err != nil {
		return nil, fmt.Errorf("load verify issues: %w", err)
	}

	return buildVerifyOutput(plan, verifyAnalysis, baselineByFP, newIssues), nil
}

type verifyPlan struct {
	project       *model.Project
	baselineID    string
	analyzers     []string
	targetRecords []model.Issue
}

func (s *Server) resolveVerifyPlan(ctx context.Context, args verifyArgs) (*verifyPlan, error) {
	plan := &verifyPlan{
		baselineID: strings.TrimSpace(args.BaselineAnalysisID),
		analyzers:  cleanStringSlice(args.Analyzers),
	}

	if err := s.fillVerifyTargets(plan, cleanStringSlice(args.IssueIDs)); err != nil {
		return nil, err
	}

	if plan.project == nil {
		project, err := s.resolveOrRegisterProject(ctx, args.Path, args.Project)
		if err != nil {
			return nil, err
		}
		plan.project = project
	}

	if plan.baselineID == "" {
		if latest, err := s.Data.Analyses().LatestForProject(plan.project.ID); err == nil {
			plan.baselineID = latest.ID
		}
	}

	if len(plan.analyzers) == 0 {
		return nil, fmt.Errorf("analyzers or issueIds is required for fizzra_verify")
	}
	if s.Svc != nil && s.Svc.Registry != nil {
		if _, err := s.Svc.Registry.New(plan.analyzers); err != nil {
			return nil, fmt.Errorf("invalid analyzers: %w", err)
		}
	}
	return plan, nil
}

func (s *Server) fillVerifyTargets(plan *verifyPlan, targetIDs []string) error {
	if len(targetIDs) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(plan.analyzers))
	for _, a := range plan.analyzers {
		seen[a] = true
	}

	for _, id := range targetIDs {
		iss, err := s.Data.Issues().Get(id)
		if err != nil {
			return fmt.Errorf("load issue %s: %w", id, err)
		}
		if plan.project == nil {
			project, err := s.Data.Projects().Get(iss.Project)
			if err != nil {
				return fmt.Errorf("load project %s: %w", iss.Project, err)
			}
			plan.project = project
		} else if iss.Project != plan.project.ID {
			return fmt.Errorf("issue %s belongs to a different project than %s", id, plan.project.ID)
		}
		if plan.baselineID == "" {
			plan.baselineID = iss.Analysis
		}
		if iss.Analyzer != "" && !seen[iss.Analyzer] {
			seen[iss.Analyzer] = true
			plan.analyzers = append(plan.analyzers, iss.Analyzer)
		}
		plan.targetRecords = append(plan.targetRecords, *iss)
	}
	return nil
}

func (s *Server) loadBaselineByFingerprint(baselineID string, analyzers []string) (map[string]model.Issue, error) {
	out := map[string]model.Issue{}
	if baselineID == "" {
		return out, nil
	}
	baseIssues, err := s.Data.Issues().ListByAnalysis(baselineID, store.IssueFilter{
		Analyzers: analyzers,
		Statuses:  []string{model.IssueStatusOpen},
	})
	if err != nil {
		return nil, fmt.Errorf("load baseline issues: %w", err)
	}
	for _, iss := range baseIssues {
		out[iss.Fingerprint] = iss
	}
	return out, nil
}

func buildVerifyOutput(
	plan *verifyPlan,
	verifyAnalysis *model.Analysis,
	baselineByFP map[string]model.Issue,
	newIssues []model.Issue,
) *verifyOutput {
	newByFP := make(map[string]model.Issue, len(newIssues))
	for _, iss := range newIssues {
		newByFP[iss.Fingerprint] = iss
	}

	out := &verifyOutput{
		ProjectID:          plan.project.ID,
		ProjectName:        plan.project.Name,
		BaselineAnalysisID: plan.baselineID,
		VerifyAnalysisID:   verifyAnalysis.ID,
		AnalyzersRun:       plan.analyzers,
		Incomplete:         verifyAnalysis.Incomplete,
		NoAnalyzerRan:      verifyAnalysis.NoAnalyzerRan,
		FailedAnalyzers:    verifyAnalysis.FailedAnalyzers,
		FailureReasons:     verifyAnalysis.FailureReasons,
		SkippedAnalyzers:   verifyAnalysis.SkippedAnalyzers,
		SkippedTools:       verifyAnalysis.SkippedTools,
		DurationMS:         verifyAnalysis.DurationMS,
	}

	allTargetsResolved := true
	for _, target := range plan.targetRecords {
		_, stillPresent := newByFP[target.Fingerprint]
		resolved := !stillPresent
		if !resolved {
			allTargetsResolved = false
		}
		out.TargetIssues = append(out.TargetIssues, verifiedTargetIssue{
			IssueID:     target.ID,
			Analyzer:    target.Analyzer,
			Rule:        target.Rule,
			Severity:    target.Severity,
			File:        target.File,
			Line:        target.Line,
			Fingerprint: target.Fingerprint,
			Resolved:    resolved,
		})
	}

	for fp := range baselineByFP {
		if _, stillPresent := newByFP[fp]; !stillPresent {
			out.ResolvedCount++
		}
	}

	classifyVerifyIssues(out, plan.baselineID, baselineByFP, newIssues)
	out.Verdict = decideVerifyVerdict(verifyAnalysis, len(plan.targetRecords) > 0, allTargetsResolved, out)
	return out
}

func classifyVerifyIssues(out *verifyOutput, baselineID string, baselineByFP map[string]model.Issue, newIssues []model.Issue) {
	for _, iss := range newIssues {
		_, existed := baselineByFP[iss.Fingerprint]
		if existed || baselineID == "" {
			out.RemainingCount++
			if len(out.RemainingIssues) < maxVerifyItems {
				out.RemainingIssues = append(out.RemainingIssues, toIssueSummary(iss))
			}
			continue
		}
		out.IntroducedCount++
		if len(out.IntroducedIssues) < maxVerifyItems {
			out.IntroducedIssues = append(out.IntroducedIssues, toIssueSummary(iss))
		}
	}
}

// decideVerifyVerdict 坚持不假通过：只要目标分析器失败、全部跳过或未完整执行，一律返回 incomplete
func decideVerifyVerdict(a *model.Analysis, hasTargets, allTargetsResolved bool, out *verifyOutput) string {
	if a.Status != model.StatusSuccess || a.Incomplete || a.NoAnalyzerRan || len(a.FailedAnalyzers) > 0 {
		return "incomplete"
	}
	if hasTargets {
		if allTargetsResolved && out.IntroducedCount == 0 {
			return "verified"
		}
		return "still_failing"
	}
	if out.RemainingCount == 0 && out.IntroducedCount == 0 {
		return "verified"
	}
	return "still_failing"
}

// ---------------------------------------------------------------------------
// 5. fizzra_gate_status
// ---------------------------------------------------------------------------

type gateStatusArgs struct {
	Project    string `json:"project"`
	AnalysisID string `json:"analysisId"`
}

type gateStatusOutput struct {
	ProjectID       string              `json:"projectId"`
	ProjectName     string              `json:"projectName"`
	AnalysisID      string              `json:"analysisId"`
	Score           float64             `json:"score"`
	Grade           string              `json:"grade"`
	GateEnabled     bool                `json:"gateEnabled"`
	Passed          bool                `json:"passed"`
	Status          string              `json:"status"`
	Reason          string              `json:"reason"`
	Violations      []quality.Violation `json:"violations"`
	Incomplete      bool                `json:"incomplete"`
	NoAnalyzerRan   bool                `json:"noAnalyzerRan"`
	FailedAnalyzers []string            `json:"failedAnalyzers,omitempty"`
	SkippedTools    []string            `json:"skippedTools,omitempty"`
	Counts          issueCounts         `json:"counts"`
}

func (s *Server) toolGateStatus(ctx context.Context, raw json.RawMessage) (*gateStatusOutput, error) {
	var args gateStatusArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}

	project, analysis, err := s.resolveProjectAndAnalysis(ctx, args.Project, args.AnalysisID)
	if err != nil {
		return nil, err
	}

	gateModel, err := s.Svc.GetGate(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	issues, err := s.Data.Issues().ListByAnalysis(analysis.ID, store.IssueFilter{
		Statuses: []string{model.IssueStatusOpen},
	})
	if err != nil {
		return nil, err
	}

	snap := s.Cfg.ScanSnapshot()
	scored := quality.ScoredIssues(issues, func(name string) bool {
		flag, err := snap.ScanFlag(name, "scoredTransitive", false)
		return err == nil && flag
	})
	qIn := quality.Input{
		Issues:  scored,
		Metrics: analysis.Metrics,
		Loc:     analysis.Metrics.CodeLines,
	}
	scoreRes := quality.Score(qIn, quality.DefaultWeights(), quality.DefaultThresholds())
	evalRes := quality.Evaluate(service.GateFromModel(gateModel), scoreRes, qIn)

	violations := evalRes.Violations
	if violations == nil {
		violations = []quality.Violation{}
	}

	passed := evalRes.Passed
	status := evalRes.Status
	reason := evalRes.Reason

	if analysis.NoAnalyzerRan {
		passed = false
		status = model.GateFailed
		violations = append(violations, quality.Violation{
			Rule:     "noAnalyzerRan",
			Expected: ">= 1 analyzer inspected code",
			Actual:   "0",
			Message:  "no analyzer inspected any code (all skipped or unavailable)",
		})
		reason = analysis.GateReason
	} else if analysis.Incomplete || len(analysis.FailedAnalyzers) > 0 {
		passed = false
		status = model.GateFailed
		violations = append(violations, quality.Violation{
			Rule:     "incomplete",
			Expected: "0 failed analyzers",
			Actual:   fmt.Sprintf("%d failed (%s)", len(analysis.FailedAnalyzers), strings.Join(analysis.FailedAnalyzers, ", ")),
			Message:  "scan incomplete due to analyzer failure or timeout",
		})
		if analysis.GateReason != "" {
			reason = analysis.GateReason
		}
	}

	return &gateStatusOutput{
		ProjectID:       project.ID,
		ProjectName:     project.Name,
		AnalysisID:      analysis.ID,
		Score:           analysis.Score,
		Grade:           quality.Grade(analysis.Score),
		GateEnabled:     gateModel.Enabled,
		Passed:          passed,
		Status:          status,
		Reason:          reason,
		Violations:      violations,
		Incomplete:      analysis.Incomplete,
		NoAnalyzerRan:   analysis.NoAnalyzerRan,
		FailedAnalyzers: analysis.FailedAnalyzers,
		SkippedTools:    analysis.SkippedTools,
		Counts:          countsFromAnalysis(analysis),
	}, nil
}

// ---------------------------------------------------------------------------
// 公共辅助：项目/分析解析、同步执行与安全上下文读取
// ---------------------------------------------------------------------------

func (s *Server) runSyncAnalysis(ctx context.Context, project *model.Project, analyzers []string, timeout time.Duration) (*model.Analysis, error) {
	return s.runSyncAnalysisWithScope(ctx, project, analyzers, model.ScopeFull, "", timeout)
}

func (s *Server) runSyncAnalysisWithScope(ctx context.Context, project *model.Project, analyzers []string, scope, baseRef string, timeout time.Duration) (*model.Analysis, error) {
	if scope == "" {
		scope = model.ScopeFull
	}
	analysis := &model.Analysis{
		ID:        model.NewID("ana"),
		ProjectID: project.ID,
		Status:    model.StatusPending,
		Trigger:   "mcp",
		Branch:    project.Branch,
		Scope:     scope,
		BaseRef:   baseRef,
		Path:      project.LocalPath,
		Analyzers: analyzers,
		StartedAt: time.Now(),
		CreatedAt: time.Now(),
	}
	if err := s.Data.Analyses().Create(analysis); err != nil {
		return nil, err
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := s.Engine.Run(runCtx, analysis.ID); err != nil {
		return nil, err
	}
	return s.Data.Analyses().Get(analysis.ID)
}

func (s *Server) resolveProjectAndAnalysis(ctx context.Context, projectRef, analysisID string) (*model.Project, *model.Analysis, error) {
	if id := strings.TrimSpace(analysisID); id != "" {
		analysis, err := s.Data.Analyses().Get(id)
		if err != nil {
			return nil, nil, err
		}
		project, err := s.Data.Projects().Get(analysis.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		return project, analysis, nil
	}

	project, err := s.resolveExistingProject(ctx, projectRef)
	if err != nil {
		return nil, nil, err
	}
	analysis, err := s.Data.Analyses().LatestForProject(project.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, fmt.Errorf("project %q has no completed analysis yet; run fizzra_scan first", project.Name)
		}
		return nil, nil, err
	}
	return project, analysis, nil
}

// resolveExistingProject 查找已有项目（支持项目 ID、名字或本地目录路径）
func (s *Server) resolveExistingProject(ctx context.Context, ref string) (*model.Project, error) {
	target := strings.TrimSpace(ref)
	if target == "" {
		target = "."
	}

	if p, err := s.Svc.ResolveProject(ctx, target); err == nil {
		return p, nil
	}

	abs, err := filepath.Abs(target)
	if err == nil {
		projects, listErr := s.Svc.ListProjects(ctx)
		if listErr != nil {
			return nil, listErr
		}
		for _, p := range projects {
			if p.LocalPath != "" && sameAbsPath(p.LocalPath, abs) {
				return &p.Project, nil
			}
		}
	}
	return nil, fmt.Errorf("no registered project found for %q; run fizzra_scan first", target)
}

// resolveOrRegisterProject 解析目标项目；若为未注册本地目录则按与 CLI 一致的规则自动注册
func (s *Server) resolveOrRegisterProject(ctx context.Context, rawPath, projectRef string) (*model.Project, error) {
	if ref := strings.TrimSpace(projectRef); ref != "" {
		return s.Svc.ResolveProject(ctx, ref)
	}

	target := strings.TrimSpace(rawPath)
	if target == "" {
		target = "."
	}

	info, statErr := os.Stat(target)
	if statErr != nil {
		if p, err := s.Svc.ResolveProject(ctx, target); err == nil {
			return p, nil
		}
		return nil, fmt.Errorf("no such project or directory: %s", target)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("scan target %q is not a directory", target)
	}

	abs, err := filepath.Abs(target)
	if err != nil {
		return nil, fmt.Errorf("resolve path %s: %w", target, err)
	}

	language, kind, detectedModules := analyzer.DetectProjectModules(abs)
	var autoModules []model.ProjectModule
	if len(detectedModules) > 1 || (len(detectedModules) == 1 && detectedModules[0].Path != ".") {
		autoModules = detectedModules
	}

	matched, err := s.matchExistingLocalProject(ctx, abs, language, kind, autoModules)
	if err != nil || matched != nil {
		return matched, err
	}
	return s.createAutoProject(ctx, abs, language, kind, autoModules)
}

func (s *Server) matchExistingLocalProject(ctx context.Context, abs, language, kind string, autoModules []model.ProjectModule) (*model.Project, error) {
	projects, err := s.Svc.ListProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	for _, p := range projects {
		if p.LocalPath == "" || !sameAbsPath(p.LocalPath, abs) {
			continue
		}
		if len(p.Modules) > 0 || (p.Language == language && p.Kind == kind && len(autoModules) == 0) {
			return &p.Project, nil
		}
		in := service.UpdateProjectInput{Language: &language, Kind: &kind}
		if len(autoModules) > 0 {
			mods := autoModules
			in.Modules = &mods
		}
		return s.Svc.UpdateProject(ctx, p.ID, in)
	}
	return nil, nil
}

func (s *Server) createAutoProject(ctx context.Context, abs, language, kind string, autoModules []model.ProjectModule) (*model.Project, error) {
	name := filepath.Base(abs)
	project, err := s.Svc.CreateProject(ctx, service.CreateProjectInput{
		Name:        name,
		Description: "Registered automatically via MCP",
		LocalPath:   abs,
		Language:    language,
		Kind:        kind,
		Modules:     autoModules,
	})
	if err == nil {
		return project, nil
	}
	return s.Svc.CreateProject(ctx, service.CreateProjectInput{
		Name:      name + "-" + shortPathHash(abs),
		LocalPath: abs,
		Language:  language,
		Kind:      kind,
		Modules:   autoModules,
	})
}

func (s *Server) projectSourceRoot(project *model.Project) string {
	if project == nil {
		return ""
	}
	if project.LocalPath != "" {
		return project.LocalPath
	}
	if s.Cfg != nil && s.Cfg.Workspace.Root != "" && project.ID != "" {
		return filepath.Join(s.Cfg.Workspace.Root, project.ID)
	}
	return ""
}

// readSafeSourceContext 在严格校验目录边界与敏感文件过滤后，读取目标行前后的源码窗口
//
// 防御三类越界：相对路径穿越（..）、符号链接逃逸项目根目录、读取 .env/私钥或项目显式忽略文件
func readSafeSourceContext(projectRoot, relFile string, targetLine, contextLines int, extraIgnores []string) *sourceContext {
	realRoot, relOS, notice := resolveSafeSourceFile(projectRoot, relFile, extraIgnores)
	if notice != "" {
		return &sourceContext{TargetLine: targetLine, Notice: notice}
	}

	root, err := os.OpenRoot(realRoot)
	if err != nil {
		return &sourceContext{TargetLine: targetLine, Notice: "project root is not accessible"}
	}
	defer func() { _ = root.Close() }()

	info, err := root.Stat(relOS)
	if err != nil || info.IsDir() {
		return &sourceContext{TargetLine: targetLine, Notice: "source path is not a regular file"}
	}
	if info.Size() > maxContextFileBytes {
		return &sourceContext{TargetLine: targetLine, Truncated: true, Notice: "file exceeds 2 MiB context limit"}
	}

	content, err := root.ReadFile(relOS)
	if err != nil {
		return &sourceContext{TargetLine: targetLine, Notice: "failed to read source file"}
	}
	return formatSourceWindow(string(content), targetLine, contextLines)
}

func resolveSafeSourceFile(projectRoot, relFile string, extraIgnores []string) (string, string, string) {
	normRel, ok := sanitizeRelPath(relFile)
	if !ok {
		return "", "", "file path rejected: must stay within project root"
	}
	if isSensitiveFile(normRel) {
		return "", "", "source context omitted for sensitive secret/env file"
	}
	if isExplicitlyIgnored(normRel, extraIgnores) {
		return "", "", "source context omitted: file matches project ignorePaths"
	}

	absRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return "", "", "could not resolve project root"
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", "", "project root is not accessible"
	}

	candidate := filepath.Join(realRoot, filepath.FromSlash(normRel))
	realFile, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", "", "source file not found on disk"
	}
	relCheck, err := filepath.Rel(realRoot, realFile)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) || filepath.IsAbs(relCheck) {
		return "", "", "file path rejected: symlink escapes project root"
	}
	return realRoot, relCheck, ""
}

func formatSourceWindow(content string, targetLine, contextLines int) *sourceContext {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if len(lines) == 0 {
		return &sourceContext{TargetLine: targetLine}
	}

	center := min(max(targetLine, 1), len(lines))
	start := max(center-contextLines, 1)
	end := min(center+contextLines, len(lines))

	var b strings.Builder
	for ln := start; ln <= end; ln++ {
		marker := " "
		if ln == targetLine {
			marker = ">"
		}
		fmt.Fprintf(&b, "%s %4d | %s\n", marker, ln, lines[ln-1])
	}

	return &sourceContext{
		StartLine:  start,
		EndLine:    end,
		TargetLine: targetLine,
		Snippet:    strings.TrimRight(b.String(), "\n"),
		Truncated:  start > 1 || end < len(lines),
	}
}

func sanitizeRelPath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return "", false
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' {
		return "", false
	}
	slashed := strings.ReplaceAll(trimmed, `\`, "/")
	cleaned := path.Clean(slashed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	if cleaned == ".git" || strings.HasPrefix(cleaned, ".git/") {
		return "", false
	}
	return cleaned, true
}

func isSensitiveFile(normRel string) bool {
	base := strings.ToLower(path.Base(normRel))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	switch base {
	case "id_rsa", "id_ed25519", "id_ecdsa", ".npmrc", ".pypirc":
		return true
	}
	ext := strings.ToLower(path.Ext(base))
	return ext == ".pem" || ext == ".key" || ext == ".p12" || ext == ".pfx"
}

func isExplicitlyIgnored(normRel string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	for _, raw := range patterns {
		p := strings.TrimSpace(strings.ReplaceAll(raw, `\`, "/"))
		if p == "" || strings.HasPrefix(p, "#") || strings.HasPrefix(p, "!") {
			continue
		}
		p = strings.TrimPrefix(p, "/")
		if strings.HasSuffix(p, "/") {
			dir := strings.TrimSuffix(p, "/")
			if normRel == dir || strings.HasPrefix(normRel, dir+"/") {
				return true
			}
			continue
		}
		if strings.HasSuffix(p, "/**") {
			prefix := strings.TrimSuffix(p, "/**")
			if normRel == prefix || strings.HasPrefix(normRel, prefix+"/") {
				return true
			}
			continue
		}
		if matched, err := path.Match(p, normRel); err == nil && matched {
			return true
		}
		if matched, err := path.Match(p, path.Base(normRel)); err == nil && matched {
			return true
		}
	}
	return false
}

func decodeArgs(raw json.RawMessage, dst any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("invalid tool arguments: %w", err)
	}
	return nil
}

func cleanStringSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, item := range in {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" && !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseTimeout(seconds int) time.Duration {
	if seconds <= 0 {
		return defaultMCPScanTimeout
	}
	d := time.Duration(seconds) * time.Second
	if d > maxMCPScanTimeout {
		return maxMCPScanTimeout
	}
	return d
}

func countsFromAnalysis(a *model.Analysis) issueCounts {
	return issueCounts{
		Total:      a.TotalIssues,
		Critical:   a.CriticalIssues,
		Error:      a.ErrorIssues,
		Warning:    a.WarningIssues,
		Info:       a.InfoIssues,
		Suppressed: a.SuppressedIssues,
	}
}

func toIssueSummary(iss model.Issue) issueSummaryItem {
	return issueSummaryItem{
		ID:          iss.ID,
		Severity:    iss.Severity,
		Analyzer:    iss.Analyzer,
		Rule:        iss.Rule,
		Message:     iss.Message,
		File:        iss.File,
		Line:        iss.Line,
		Column:      iss.Column,
		Status:      iss.Status,
		TriageNote:  iss.TriageNote,
		IsNew:       iss.IsNew,
		Origin:      iss.Origin,
		HasFix:      iss.Fix.Before != "" || iss.Fix.After != "",
		Fingerprint: iss.Fingerprint,
	}
}

func sameAbsPath(a, b string) bool {
	ca, errA := filepath.Abs(a)
	cb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return strings.EqualFold(filepath.Clean(ca), filepath.Clean(cb))
}

func sameRelPath(a, b string) bool {
	na := path.Clean(strings.ReplaceAll(strings.TrimSpace(a), `\`, "/"))
	nb := path.Clean(strings.ReplaceAll(strings.TrimSpace(b), `\`, "/"))
	return na == nb
}

func shortPathHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:4])
}
