package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/rolingg/fizzra/backend/internal/ai"
	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/quality"
	"github.com/rolingg/fizzra/backend/internal/store"
)

const (
	settingAIProviders   = "ai.providers"
	settingAIProjectPref = "ai.project."
	maxSummarySamples    = 40
	issueSnippetLines    = 20
)

// AIProviderView 下发给前端展示的模型配置视图，永不包含明文 API Key
type AIProviderView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Protocol   string `json:"protocol"`
	BaseURL    string `json:"baseUrl"`
	Model      string `json:"model"`
	TimeoutSec int    `json:"timeoutSec"`
	IsDefault  bool   `json:"isDefault"`
	HasKey     bool   `json:"hasKey"`
	KeyMask    string `json:"keyMask"`
	IsLocal    bool   `json:"isLocal"`
	Host       string `json:"host"`
}

// AIProviderListResult 模型配置列表与当前离线状态
type AIProviderListResult struct {
	Providers []AIProviderView `json:"providers"`
	Offline   bool             `json:"offline"`
}

// SaveAIProviderInput 创建或更新模型配置档的入参
type SaveAIProviderInput struct {
	Name       string `json:"name"`
	Protocol   string `json:"protocol"`
	BaseURL    string `json:"baseUrl"`
	APIKey     string `json:"apiKey"`
	ClearKey   bool   `json:"clearKey"`
	Model      string `json:"model"`
	TimeoutSec int    `json:"timeoutSec"`
	IsDefault  bool   `json:"isDefault"`
}

// AIProjectPrefs 项目的可选轻量 AI 上下文偏好（一段简短备注 + 是否只读附带 AGENTS.md/CLAUDE.md）
type AIProjectPrefs struct {
	Note             string `json:"note"`
	IncludeRepoGuide bool   `json:"includeRepoGuide"`
	RepoGuideFile    string `json:"repoGuideFile,omitempty"`
}

// AISendPreview 外发前呈现给用户的范围与隐私预览
type AISendPreview struct {
	HasProvider    bool   `json:"hasProvider"`
	ProviderID     string `json:"providerId,omitempty"`
	ProviderName   string `json:"providerName,omitempty"`
	Model          string `json:"model,omitempty"`
	Host           string `json:"host,omitempty"`
	IsLocal        bool   `json:"isLocal"`
	OfflineBlocked bool   `json:"offlineBlocked"`
	SampleCount    int    `json:"sampleCount,omitempty"`
	File           string `json:"file,omitempty"`
	RepoGuideFile  string `json:"repoGuideFile,omitempty"`
	HasProjectNote bool   `json:"hasProjectNote"`
}

// AIInsightEnvelope 汇总已有缓存解读、正在后台运行的任务快照与外发隐私预览
type AIInsightEnvelope struct {
	Insight   *model.AIInsight `json:"insight"`
	Preview   AISendPreview    `json:"preview"`
	ActiveJob *AIActiveJob     `json:"activeJob,omitempty"`
}

// AIStreamOptions 控制分析/问题 AI 流式生成与断点续传参数
type AIStreamOptions struct {
	ProviderID string
	Lang       string
	Mode       string
	AttachOnly bool
}

// ---------------------------------------------------------------------------
// 模型配置档管理（持久化于 settings 表，受 settingsMu 保护）
// ---------------------------------------------------------------------------

// ListAIProviders 返回所有已配置的模型档位（密钥已脱敏）
func (s *Service) ListAIProviders(ctx context.Context) (*AIProviderListResult, error) {
	s.settingsMu.Lock()
	providers, err := s.loadAIProvidersLocked()
	s.settingsMu.Unlock()
	if err != nil {
		return nil, err
	}

	views := make([]AIProviderView, 0, len(providers))
	for _, p := range providers {
		views = append(views, toAIProviderView(p))
	}
	return &AIProviderListResult{
		Providers: views,
		Offline:   s.Cfg.ScanSnapshot().Offline,
	}, nil
}

// SaveAIProvider 新增（id 为空）或更新（id 非空）一套 BYOK 模型配置
func (s *Service) SaveAIProvider(ctx context.Context, id string, in SaveAIProviderInput) (*AIProviderView, error) {
	normalized, err := validateAIProviderInput(in)
	if err != nil {
		return nil, err
	}

	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()

	providers, err := s.loadAIProvidersLocked()
	if err != nil {
		return nil, err
	}

	saved, updated, err := upsertAIProvider(providers, strings.TrimSpace(id), normalized, in.ClearKey)
	if err != nil {
		return nil, err
	}
	if err := s.saveAIProvidersLocked(updated); err != nil {
		return nil, err
	}

	view := toAIProviderView(saved)
	return &view, nil
}

// DeleteAIProvider 删除指定模型配置；若删除了默认项，自动将剩余首项设为默认
func (s *Service) DeleteAIProvider(ctx context.Context, id string) error {
	targetID := strings.TrimSpace(id)
	if targetID == "" {
		return fmt.Errorf("%w: provider id is required", ErrInvalid)
	}

	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()

	providers, err := s.loadAIProvidersLocked()
	if err != nil {
		return err
	}

	next := make([]ai.Provider, 0, len(providers))
	found := false
	for _, p := range providers {
		if p.ID == targetID {
			found = true
			continue
		}
		next = append(next, p)
	}
	if !found {
		return ErrNotFound
	}
	ensureSingleDefault(next, "")
	return s.saveAIProvidersLocked(next)
}

// TestAIProvider 用极简请求探测指定模型配置连通性
func (s *Service) TestAIProvider(ctx context.Context, id string) error {
	p, err := s.findAIProvider(id)
	if err != nil {
		return err
	}
	return ai.TestConnection(ctx, p, s.Cfg.ScanSnapshot().Offline)
}

// ListAIModelsInput 拉取远程或本机模型列表的入参
type ListAIModelsInput struct {
	ProviderID string `json:"providerId"`
	Protocol   string `json:"protocol"`
	BaseURL    string `json:"baseUrl"`
	APIKey     string `json:"apiKey"`
}

// ListAIModels 根据表单填写的连接参数拉取模型列表；编辑态留空 apiKey 时自动复用已保存密钥
func (s *Service) ListAIModels(ctx context.Context, in ListAIModelsInput) ([]string, error) {
	baseURL := strings.TrimSpace(in.BaseURL)
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: baseUrl must be a valid http(s) URL", ErrInvalid)
	}
	proto, err := ai.NormalizeProtocol(in.Protocol)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}

	apiKey := strings.TrimSpace(in.APIKey)
	if apiKey == "" && strings.TrimSpace(in.ProviderID) != "" {
		if existing, findErr := s.findAIProvider(in.ProviderID); findErr == nil {
			apiKey = existing.APIKey
		}
	}

	return ai.ListModels(ctx, ai.Provider{
		Protocol: proto,
		BaseURL:  baseURL,
		APIKey:   apiKey,
	}, s.Cfg.ScanSnapshot().Offline)
}

// ---------------------------------------------------------------------------
// 项目级轻量 AI 偏好
// ---------------------------------------------------------------------------

// GetProjectAIPrefs 读取项目备注与仓库约定文档（AGENTS.md/CLAUDE.md）读取开关
func (s *Service) GetProjectAIPrefs(ctx context.Context, projectID string) (*AIProjectPrefs, error) {
	project, err := s.Data.Projects().Get(projectID)
	if err != nil {
		return nil, err
	}
	prefs := s.loadProjectAIPrefs(project.ID)
	if root := s.projectRoot(project); root != "" {
		prefs.RepoGuideFile, _ = ai.ReadRepoGuide(root)
	}
	return &prefs, nil
}

// SaveProjectAIPrefs 保存项目备注与仓库约定文档开关
func (s *Service) SaveProjectAIPrefs(ctx context.Context, projectID string, in AIProjectPrefs) (*AIProjectPrefs, error) {
	project, err := s.Data.Projects().Get(projectID)
	if err != nil {
		return nil, err
	}

	stored := AIProjectPrefs{
		Note:             strings.TrimSpace(in.Note),
		IncludeRepoGuide: in.IncludeRepoGuide,
	}
	if len(stored.Note) > 2000 {
		return nil, fmt.Errorf("%w: project AI note cannot exceed 2000 characters", ErrInvalid)
	}

	raw, err := json.Marshal(stored)
	if err != nil {
		return nil, err
	}
	if err := s.Data.Settings().Set(settingAIProjectPref+project.ID, string(raw)); err != nil {
		return nil, err
	}
	if root := s.projectRoot(project); root != "" {
		stored.RepoGuideFile, _ = ai.ReadRepoGuide(root)
	}
	return &stored, nil
}

// ---------------------------------------------------------------------------
// 只读扫描总评与单问题解读（缓存查询 + SSE 流式生成）
// ---------------------------------------------------------------------------

// PromptPackOptions 控制零 Token 项目级修复提示词的筛选与压缩范围
type PromptPackOptions struct {
	Severities        []string
	NewOnly           bool
	IncludeTransitive bool
	Limit             int
	Lang              string
}

// GetAnalysisPromptPack 不调用大模型，基于本次确定性扫描结果实时打包精炼的项目级修复提示词
func (s *Service) GetAnalysisPromptPack(ctx context.Context, analysisID string, opts PromptPackOptions) (*ai.PromptPackResult, error) {
	analysis, err := s.Data.Analyses().Get(analysisID)
	if err != nil {
		return nil, err
	}
	project, err := s.Data.Projects().Get(analysis.ProjectID)
	if err != nil {
		return nil, err
	}

	var sevs []model.Severity
	for _, raw := range opts.Severities {
		sev, parseErr := model.ParseSeverityStrict(raw)
		if parseErr != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalid, parseErr.Error())
		}
		sevs = append(sevs, sev)
	}
	if len(sevs) == 0 {
		// 默认排除低噪音 info，让提示词聚焦真正需要修复的问题
		sevs = []model.Severity{model.SeverityCritical, model.SeverityError, model.SeverityWarning}
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 150 {
		limit = 150
	}

	filter := store.IssueFilter{
		Severities: sevs,
		Statuses:   []string{model.IssueStatusOpen},
		NewOnly:    opts.NewOnly,
		OrderBy:    "severity",
	}
	allMatched, err := s.Data.Issues().ListByAnalysis(analysis.ID, filter)
	if err != nil {
		return nil, err
	}

	filtered := make([]model.Issue, 0, len(allMatched))
	for _, iss := range allMatched {
		if !opts.IncludeTransitive && iss.Origin == model.OriginTransitive {
			continue
		}
		filtered = append(filtered, iss)
	}
	totalMatched := len(filtered)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}

	violations := s.collectGateViolations(ctx, project.ID, analysis)
	prefs, guideName, guideText := s.resolveProjectContext(project)

	res := ai.BuildDeterministicPromptPack(ai.PromptPackInput{
		Lang:        opts.Lang,
		ProjectName: project.Name,
		Language:    project.Language,
		Modules:     project.EffectiveModules(),
		Score:       analysis.Score,
		Grade:       quality.Grade(analysis.Score),
		GateStatus:  analysis.GateStatus,
		GateReason:  analysis.GateReason,
		Violations:  violations,
		Counts: ai.SeverityCounts{
			Total:    analysis.TotalIssues,
			Critical: analysis.CriticalIssues,
			Error:    analysis.ErrorIssues,
			Warning:  analysis.WarningIssues,
			Info:     analysis.InfoIssues,
		},
		Issues:        filtered,
		TotalMatched:  totalMatched,
		ProjectNote:   prefs.Note,
		RepoGuideName: guideName,
		RepoGuideText: guideText,
	})
	return &res, nil
}

func (s *Service) collectGateViolations(ctx context.Context, projectID string, analysis *model.Analysis) []string {
	gateModel, err := s.GetGate(ctx, projectID)
	if err != nil {
		return nil
	}
	openIssues, err := s.Data.Issues().ListByAnalysis(analysis.ID, store.IssueFilter{
		Statuses: []string{model.IssueStatusOpen},
	})
	if err != nil {
		return nil
	}
	snap := s.Cfg.ScanSnapshot()
	scored := quality.ScoredIssues(openIssues, func(name string) bool {
		flag, flagErr := snap.ScanFlag(name, "scoredTransitive", false)
		return flagErr == nil && flag
	})
	qIn := quality.Input{Issues: scored, Metrics: analysis.Metrics, Loc: analysis.Metrics.CodeLines}
	scoreRes := quality.Score(qIn, quality.DefaultWeights(), quality.DefaultThresholds())
	evalRes := quality.Evaluate(GateFromModel(gateModel), scoreRes, qIn)

	var out []string
	for _, v := range evalRes.Violations {
		out = append(out, v.Message)
	}
	if analysis.NoAnalyzerRan {
		out = append(out, "no analyzer inspected any code")
	} else if analysis.Incomplete || len(analysis.FailedAnalyzers) > 0 {
		out = append(out, "scan incomplete: failed analyzers "+strings.Join(analysis.FailedAnalyzers, ", "))
	}
	return out
}

func normalizeAnalysisInsightKind(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case model.AIInsightKindFixPrompt, "fix", "prompt":
		return model.AIInsightKindFixPrompt
	default:
		return model.AIInsightKindScanSummary
	}
}

// GetAnalysisAISummary 返回本次扫描已缓存的 AI 总评或可执行修复提示词与外发隐私预览
func (s *Service) GetAnalysisAISummary(ctx context.Context, analysisID, mode string) (*AIInsightEnvelope, error) {
	analysis, err := s.Data.Analyses().Get(analysisID)
	if err != nil {
		return nil, err
	}
	project, err := s.Data.Projects().Get(analysis.ProjectID)
	if err != nil {
		return nil, err
	}

	kind := normalizeAnalysisInsightKind(mode)
	insight, err := s.Data.AIInsights().LatestForAnalysis(analysis.ID, kind)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	preview := s.buildPreview(project, "")
	preview.SampleCount = min(analysis.TotalIssues, maxSummarySamples)
	return &AIInsightEnvelope{
		Insight:   insight,
		Preview:   preview,
		ActiveJob: s.aiJobHub().Snapshot(analysisAIJobKey(analysis.ID, kind)),
	}, nil
}

// CancelAnalysisAISummary 显式中止指定分析与模式的后台 AI 生成任务
func (s *Service) CancelAnalysisAISummary(analysisID, mode string) bool {
	kind := normalizeAnalysisInsightKind(mode)
	return s.aiJobHub().Cancel(analysisAIJobKey(analysisID, kind))
}

// StreamAnalysisAISummary 异步流式生成「分步修复指令(fix_prompt)」或「诊断总评(scan_summary)」并自动落盘 ai_insights
func (s *Service) StreamAnalysisAISummary(
	ctx context.Context,
	analysisID string,
	opts AIStreamOptions,
	onDelta func(string) error,
) (*model.AIInsight, error) {
	kind := normalizeAnalysisInsightKind(opts.Mode)
	jobKey := analysisAIJobKey(analysisID, kind)

	if opts.AttachOnly {
		res, err := s.aiJobHub().StartOrAttach(ctx, jobKey, true, nil, onDelta)
		if err != nil || res != nil {
			return res, err
		}
		latest, getErr := s.Data.AIInsights().LatestForAnalysis(analysisID, kind)
		if getErr != nil && !errors.Is(getErr, store.ErrNotFound) {
			return nil, getErr
		}
		return latest, nil
	}

	analysis, err := s.Data.Analyses().Get(analysisID)
	if err != nil {
		return nil, err
	}
	project, err := s.Data.Projects().Get(analysis.ProjectID)
	if err != nil {
		return nil, err
	}
	provider, err := s.findAIProvider(opts.ProviderID)
	if err != nil {
		return nil, err
	}

	messages, maxTokens, err := s.buildAnalysisAIMessages(project, analysis, opts.Lang, kind)
	if err != nil {
		return nil, err
	}
	offline := s.Cfg.ScanSnapshot().Offline

	return s.aiJobHub().StartOrAttach(ctx, jobKey, false, func(jobCtx context.Context, emit func(string)) (*model.AIInsight, error) {
		resp, callErr := ai.ChatStream(jobCtx, provider, offline, ai.ChatRequest{
			Messages:    messages,
			MaxTokens:   maxTokens,
			Temperature: 0.2,
		}, func(delta string) error {
			emit(delta)
			return nil
		})
		if callErr != nil {
			return nil, callErr
		}
		record := &model.AIInsight{
			ID:               model.NewID("aii"),
			ProjectID:        project.ID,
			AnalysisID:       analysis.ID,
			Kind:             kind,
			ProviderName:     provider.Name,
			Model:            provider.Model,
			ContentMD:        resp.Content,
			PromptTokens:     resp.PromptTokens,
			CompletionTokens: resp.CompletionTokens,
			CreatedAt:        time.Now(),
		}
		if saveErr := s.Data.AIInsights().Create(record); saveErr != nil {
			return nil, saveErr
		}
		return record, nil
	}, onDelta)
}

func (s *Service) buildAnalysisAIMessages(
	project *model.Project,
	analysis *model.Analysis,
	lang, kind string,
) ([]ai.ChatMessage, int, error) {
	topRules, err := s.Data.Issues().CountByRule(analysis.ID, 12)
	if err != nil {
		return nil, 0, err
	}
	samples, err := s.Data.Issues().ListByAnalysis(analysis.ID, store.IssueFilter{
		Statuses: []string{model.IssueStatusOpen},
		Limit:    maxSummarySamples,
		OrderBy:  "severity",
	})
	if err != nil {
		return nil, 0, err
	}

	ruleCounts := make([]ai.RuleCount, 0, len(topRules))
	for _, r := range topRules {
		ruleCounts = append(ruleCounts, ai.RuleCount{
			Rule: r.Rule, Analyzer: r.Analyzer, Severity: r.Severity, Count: r.Count,
		})
	}

	prefs, guideName, guideText := s.resolveProjectContext(project)
	summaryIn := ai.ScanSummaryInput{
		Lang:        lang,
		ProjectName: project.Name,
		Language:    project.Language,
		Score:       analysis.Score,
		Grade:       quality.Grade(analysis.Score),
		GateStatus:  analysis.GateStatus,
		GateReason:  analysis.GateReason,
		Counts: ai.SeverityCounts{
			Total:    analysis.TotalIssues,
			Critical: analysis.CriticalIssues,
			Error:    analysis.ErrorIssues,
			Warning:  analysis.WarningIssues,
			Info:     analysis.InfoIssues,
		},
		TopRules:      ruleCounts,
		SampleIssues:  samples,
		ProjectNote:   prefs.Note,
		RepoGuideName: guideName,
		RepoGuideText: guideText,
	}

	if kind == model.AIInsightKindFixPrompt {
		// 分步修复指令按文件分组且包含复扫清单，适当放宽输出上限避免长项目尾部截断
		return ai.BuildFixPromptMessages(summaryIn), 4096, nil
	}
	return ai.BuildScanSummaryMessages(summaryIn), 2200, nil
}

// GetIssueAIExplain 返回单条问题已缓存的 AI 解读、后台运行快照与外发隐私预览
func (s *Service) GetIssueAIExplain(ctx context.Context, issueID string) (*AIInsightEnvelope, error) {
	issue, err := s.Data.Issues().Get(issueID)
	if err != nil {
		return nil, err
	}
	project, err := s.Data.Projects().Get(issue.Project)
	if err != nil {
		return nil, err
	}

	insight, err := s.Data.AIInsights().LatestForIssue(issue.ID, model.AIInsightKindIssueExplain)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	preview := s.buildPreview(project, issue.File)
	return &AIInsightEnvelope{
		Insight:   insight,
		Preview:   preview,
		ActiveJob: s.aiJobHub().Snapshot(issueAIJobKey(issue.ID)),
	}, nil
}

// CancelIssueAIExplain 显式中止单条问题的后台 AI 解读任务
func (s *Service) CancelIssueAIExplain(issueID string) bool {
	return s.aiJobHub().Cancel(issueAIJobKey(issueID))
}

// StreamIssueAIExplain 异步流式生成单条问题的只读成因解读与参考补丁并自动落入 ai_insights
func (s *Service) StreamIssueAIExplain(
	ctx context.Context,
	issueID string,
	opts AIStreamOptions,
	onDelta func(string) error,
) (*model.AIInsight, error) {
	jobKey := issueAIJobKey(issueID)
	if opts.AttachOnly {
		res, err := s.aiJobHub().StartOrAttach(ctx, jobKey, true, nil, onDelta)
		if err != nil || res != nil {
			return res, err
		}
		latest, getErr := s.Data.AIInsights().LatestForIssue(issueID, model.AIInsightKindIssueExplain)
		if getErr != nil && !errors.Is(getErr, store.ErrNotFound) {
			return nil, getErr
		}
		return latest, nil
	}

	issue, err := s.Data.Issues().Get(issueID)
	if err != nil {
		return nil, err
	}
	project, err := s.Data.Projects().Get(issue.Project)
	if err != nil {
		return nil, err
	}
	provider, err := s.findAIProvider(opts.ProviderID)
	if err != nil {
		return nil, err
	}

	messages := s.buildIssueExplainMessages(project, issue, opts.Lang)
	offline := s.Cfg.ScanSnapshot().Offline

	return s.aiJobHub().StartOrAttach(ctx, jobKey, false, func(jobCtx context.Context, emit func(string)) (*model.AIInsight, error) {
		resp, callErr := ai.ChatStream(jobCtx, provider, offline, ai.ChatRequest{
			Messages:    messages,
			MaxTokens:   1000,
			Temperature: 0.2,
		}, func(delta string) error {
			emit(delta)
			return nil
		})
		if callErr != nil {
			return nil, callErr
		}

		record := &model.AIInsight{
			ID:               model.NewID("aii"),
			ProjectID:        project.ID,
			AnalysisID:       issue.Analysis,
			IssueID:          issue.ID,
			Kind:             model.AIInsightKindIssueExplain,
			ProviderName:     provider.Name,
			Model:            provider.Model,
			ContentMD:        resp.Content,
			PromptTokens:     resp.PromptTokens,
			CompletionTokens: resp.CompletionTokens,
			CreatedAt:        time.Now(),
		}
		if saveErr := s.Data.AIInsights().Create(record); saveErr != nil {
			return nil, saveErr
		}
		return record, nil
	}, onDelta)
}

func (s *Service) buildIssueExplainMessages(project *model.Project, issue *model.Issue, lang string) []ai.ChatMessage {
	var snippet string
	if root := s.projectRoot(project); root != "" && issue.File != "" {
		snippet = ai.ReadSafeSnippet(root, issue.File, issue.Line, issueSnippetLines)
	}

	var siblings []model.Issue
	if issue.File != "" {
		rawSibs, sibErr := s.Data.Issues().ListByAnalysis(issue.Analysis, store.IssueFilter{
			File:     issue.File,
			Statuses: []string{model.IssueStatusOpen},
			Limit:    10,
			OrderBy:  "severity",
		})
		if sibErr == nil {
			for _, sib := range rawSibs {
				if sib.ID != issue.ID {
					siblings = append(siblings, sib)
				}
			}
		}
	}

	prefs, guideName, guideText := s.resolveProjectContext(project)
	return ai.BuildIssueExplainMessages(ai.IssueExplainInput{
		Lang:           lang,
		ProjectName:    project.Name,
		Language:       project.Language,
		Issue:          *issue,
		SourceSnippet:  snippet,
		SameFileIssues: siblings,
		ProjectNote:    prefs.Note,
		RepoGuideName:  guideName,
		RepoGuideText:  guideText,
	})
}

// ---------------------------------------------------------------------------
// 内部辅助函数
// ---------------------------------------------------------------------------

func (s *Service) loadAIProvidersLocked() ([]ai.Provider, error) {
	raw, err := s.Data.Settings().Get(settingAIProviders)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return []ai.Provider{}, nil
		}
		return nil, err
	}
	var out []ai.Provider
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, fmt.Errorf("decode ai providers: %w", err)
	}
	return out, nil
}

func (s *Service) saveAIProvidersLocked(providers []ai.Provider) error {
	raw, err := json.Marshal(providers)
	if err != nil {
		return err
	}
	return s.Data.Settings().Set(settingAIProviders, string(raw))
}

func (s *Service) findAIProvider(providerID string) (ai.Provider, error) {
	s.settingsMu.Lock()
	providers, err := s.loadAIProvidersLocked()
	s.settingsMu.Unlock()
	if err != nil {
		return ai.Provider{}, err
	}
	if len(providers) == 0 {
		return ai.Provider{}, fmt.Errorf("%w: no AI provider configured; add one in System settings", ErrInvalid)
	}

	target := strings.TrimSpace(providerID)
	if target != "" {
		for _, p := range providers {
			if p.ID == target {
				return p, nil
			}
		}
		return ai.Provider{}, ErrNotFound
	}
	for _, p := range providers {
		if p.IsDefault {
			return p, nil
		}
	}
	return providers[0], nil
}

func (s *Service) loadProjectAIPrefs(projectID string) AIProjectPrefs {
	raw, err := s.Data.Settings().Get(settingAIProjectPref + projectID)
	if err != nil {
		return AIProjectPrefs{}
	}
	var prefs AIProjectPrefs
	if json.Unmarshal([]byte(raw), &prefs) != nil {
		return AIProjectPrefs{}
	}
	return prefs
}

func (s *Service) resolveProjectContext(project *model.Project) (AIProjectPrefs, string, string) {
	prefs := s.loadProjectAIPrefs(project.ID)
	if !prefs.IncludeRepoGuide {
		return prefs, "", ""
	}
	root := s.projectRoot(project)
	if root == "" {
		return prefs, "", ""
	}
	name, text := ai.ReadRepoGuide(root)
	return prefs, name, text
}

func (s *Service) projectRoot(project *model.Project) string {
	if project == nil {
		return ""
	}
	if project.LocalPath != "" {
		return project.LocalPath
	}
	if s.Cfg != nil && s.Cfg.Workspace.Root != "" {
		return filepath.Join(s.Cfg.Workspace.Root, project.ID)
	}
	return ""
}

func (s *Service) buildPreview(project *model.Project, file string) AISendPreview {
	prefs := s.loadProjectAIPrefs(project.ID)
	out := AISendPreview{
		File:           file,
		HasProjectNote: strings.TrimSpace(prefs.Note) != "",
	}
	if prefs.IncludeRepoGuide {
		if root := s.projectRoot(project); root != "" {
			out.RepoGuideFile, _ = ai.ReadRepoGuide(root)
		}
	}

	p, err := s.findAIProvider("")
	if err != nil {
		return out
	}
	offline := s.Cfg.ScanSnapshot().Offline
	out.HasProvider = true
	out.ProviderID = p.ID
	out.ProviderName = p.Name
	out.Model = p.Model
	out.Host = ai.EndpointHost(p.BaseURL)
	out.IsLocal = ai.IsLocalEndpoint(p.BaseURL)
	out.OfflineBlocked = offline && !out.IsLocal
	return out
}

func validateAIProviderInput(in SaveAIProviderInput) (ai.Provider, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return ai.Provider{}, fmt.Errorf("%w: provider name is required", ErrInvalid)
	}
	proto, err := ai.NormalizeProtocol(in.Protocol)
	if err != nil {
		return ai.Provider{}, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}
	baseURL := strings.TrimSpace(in.BaseURL)
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ai.Provider{}, fmt.Errorf("%w: baseUrl must be a valid http(s) URL", ErrInvalid)
	}
	modelName := strings.TrimSpace(in.Model)
	if modelName == "" {
		return ai.Provider{}, fmt.Errorf("%w: model name is required", ErrInvalid)
	}
	timeout := in.TimeoutSec
	if timeout <= 0 {
		timeout = 120
	}
	if timeout > 600 {
		timeout = 600
	}
	return ai.Provider{
		Name:       name,
		Protocol:   proto,
		BaseURL:    baseURL,
		APIKey:     strings.TrimSpace(in.APIKey),
		Model:      modelName,
		TimeoutSec: timeout,
		IsDefault:  in.IsDefault,
	}, nil
}

func upsertAIProvider(existing []ai.Provider, id string, in ai.Provider, clearKey bool) (ai.Provider, []ai.Provider, error) {
	for _, p := range existing {
		if strings.EqualFold(p.Name, in.Name) && p.ID != id {
			return ai.Provider{}, nil, fmt.Errorf("%w: provider named %q already exists", ErrConflict, in.Name)
		}
	}

	next := make([]ai.Provider, len(existing))
	copy(next, existing)

	if id == "" {
		in.ID = model.NewID("aip")
		if len(next) == 0 {
			in.IsDefault = true
		}
		next = append(next, in)
		ensureSingleDefault(next, defaultWinnerID(in))
		return findByID(next, in.ID), next, nil
	}

	idx := -1
	for i := range next {
		if next[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ai.Provider{}, nil, ErrNotFound
	}

	in.ID = id
	// 更新时不填 apiKey 默认保留原密钥，避免用户改个模型名还得重粘 Token
	if in.APIKey == "" && !clearKey {
		in.APIKey = next[idx].APIKey
	}
	next[idx] = in
	ensureSingleDefault(next, defaultWinnerID(in))
	return next[idx], next, nil
}

func defaultWinnerID(p ai.Provider) string {
	if p.IsDefault {
		return p.ID
	}
	return ""
}

func ensureSingleDefault(list []ai.Provider, preferredID string) {
	if len(list) == 0 {
		return
	}
	if preferredID != "" {
		for i := range list {
			list[i].IsDefault = list[i].ID == preferredID
		}
		return
	}
	hasDefault := false
	for i := range list {
		if list[i].IsDefault {
			if hasDefault {
				list[i].IsDefault = false
			}
			hasDefault = true
		}
	}
	if !hasDefault {
		list[0].IsDefault = true
	}
}

func findByID(list []ai.Provider, id string) ai.Provider {
	for _, p := range list {
		if p.ID == id {
			return p
		}
	}
	return ai.Provider{}
}

func toAIProviderView(p ai.Provider) AIProviderView {
	return AIProviderView{
		ID:         p.ID,
		Name:       p.Name,
		Protocol:   p.Protocol,
		BaseURL:    p.BaseURL,
		Model:      p.Model,
		TimeoutSec: p.TimeoutSec,
		IsDefault:  p.IsDefault,
		HasKey:     strings.TrimSpace(p.APIKey) != "",
		KeyMask:    ai.MaskAPIKey(p.APIKey),
		IsLocal:    ai.IsLocalEndpoint(p.BaseURL),
		Host:       ai.EndpointHost(p.BaseURL),
	}
}
