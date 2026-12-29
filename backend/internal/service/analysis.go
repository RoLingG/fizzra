package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rolingg/fizzra/backend/internal/engine"
	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/report"
	"github.com/rolingg/fizzra/backend/internal/store"
	"github.com/rolingg/fizzra/backend/internal/task"
)

// StartAnalysisInput 描述一次请求的扫描
type StartAnalysisInput struct {
	ProjectID string   `json:"projectId" binding:"required"`
	Trigger   string   `json:"trigger"`
	Branch    string   `json:"branch"`
	Analyzers []string `json:"analyzers"`
	// Scope 可选 "full"（默认）或 "changed"（仅扫 Git 变更文件）
	Scope string `json:"scope"`
	// BaseRef 当 Scope 为 "changed" 时可选指定对比基线（如 origin/main）
	BaseRef string `json:"baseRef"`
}

// StartAnalysis 创建分析记录并把它排入队列
//
// 记录在入队之前创建，接口因此能立刻返回 ID，界面也能轮询进度，即使 worker
// 还没取走它
func (s *Service) StartAnalysis(ctx context.Context, in StartAnalysisInput) (*model.Analysis, error) {
	project, err := s.Data.Projects().Get(in.ProjectID)
	if err != nil {
		return nil, err
	}

	// 现在就解析分析器集合，非法的名字因此在请求时就失败
	// 跟随默认集（picked 为空）时按项目全部生效模块筛选，避免多语言项目漏掉子模块分析器，
	// 同时也避免把无关语言或框架专项分析器写入 analysis.Analyzers 并在扫描结束后误报为「已跳过」
	picked := pickAnalyzers(in.Analyzers, project.DefaultAnalyzers, s.Cfg.ScanSnapshot().EnabledAnalyzers)
	var names []string
	if len(picked) > 0 {
		analyzers, err := s.Registry.New(picked)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
		}
		names = make([]string, 0, len(analyzers))
		for _, a := range analyzers {
			names = append(names, a.Name())
		}
	} else {
		analyzers, err := s.Registry.NewForModules(nil, project.EffectiveModules())
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
		}
		names = make([]string, 0, len(analyzers))
		for _, a := range analyzers {
			names = append(names, a.Name())
		}
	}

	trigger := in.Trigger
	if trigger == "" {
		trigger = model.TriggerManual
	}
	branch := in.Branch
	if branch == "" {
		branch = project.Branch
	}

	scope := in.Scope
	if scope == "" {
		if in.BaseRef != "" {
			scope = model.ScopeChanged
		} else {
			scope = model.ScopeFull
		}
	}
	if scope != model.ScopeFull && scope != model.ScopeChanged {
		return nil, fmt.Errorf("%w: scope must be full or changed", ErrInvalid)
	}

	analysis := &model.Analysis{
		ID:        model.NewID("ana"),
		ProjectID: project.ID,
		Status:    model.StatusPending,
		Trigger:   trigger,
		Branch:    branch,
		Scope:     scope,
		BaseRef:   in.BaseRef,
		Path:      project.LocalPath,
		Analyzers: names,
		Progress:  0,
		StartedAt: time.Now(),
		CreatedAt: time.Now(),
	}
	if err := s.Data.Analyses().Create(analysis); err != nil {
		return nil, err
	}

	if s.Enqueuer == nil {
		return nil, fmt.Errorf("no task queue configured")
	}
	if err := s.Enqueuer.Enqueue(analysis.ID, project.ID); err != nil {
		// 把记录标为失败，而不是让它永远停在待处理
		analysis.Status = model.StatusFailed
		analysis.Error = "failed to enqueue: " + err.Error()
		_ = s.Data.Analyses().Update(analysis)
		// 同一项目已有扫描属于状态冲突，映射成 409
		if errors.Is(err, task.ErrProjectBusy) {
			return nil, fmt.Errorf("%w: %s", ErrConflict, err.Error())
		}
		return nil, fmt.Errorf("enqueue analysis: %w", err)
	}

	s.Log.Info("analysis queued", "id", analysis.ID, "project", project.Name, "analyzers", names)
	return analysis, nil
}

// RunAnalysis 同步执行一次分析，worker、命令行和测试使用，HTTP 接口一律走 StartAnalysis
func (s *Service) RunAnalysis(ctx context.Context, analysisID string) error {
	if s.Engine == nil {
		return fmt.Errorf("analysis engine is not configured")
	}
	return s.Engine.Run(ctx, analysisID)
}

// CancelAnalysis 中止一次正在执行的分析
//
// 只有已经跑起来的才能停。排队中的任务取消不了，因为它的执行上下文还没建出来，
// 这种情况返回 ErrInvalid 让调用方知道状态没变
//
// 取消信号发出后状态先落库成 canceling，分析器真正退出时引擎再改成 canceled
func (s *Service) CancelAnalysis(ctx context.Context, id string) error {
	// 调用方已经断开时不必再取消，省一次查询
	if err := ctx.Err(); err != nil {
		return err
	}

	analysis, err := s.Data.Analyses().Get(id)
	if err != nil {
		return err
	}
	if analysis.Status == model.StatusCanceling {
		// 已经取消过，重复请求视为成功，前端不必因此报错
		return nil
	}
	if analysis.Status != model.StatusRunning && analysis.Status != model.StatusPending {
		return fmt.Errorf("%w: analysis is %s, nothing to cancel", ErrInvalid, analysis.Status)
	}

	if s.Enqueuer == nil || !s.Enqueuer.Cancel(id) {
		return fmt.Errorf("%w: analysis %s is queued but not running yet", ErrInvalid, id)
	}

	analysis.Status = model.StatusCanceling
	if err := s.Data.Analyses().Update(analysis); err != nil {
		s.Log.Warn("could not persist canceling state", "id", id, "err", err)
	}
	s.Log.Info("analysis canceled", "id", id)
	return nil
}

// GetAnalysis 按 ID 返回分析
func (s *Service) GetAnalysis(ctx context.Context, id string) (*model.Analysis, error) {
	return s.Data.Analyses().Get(id)
}

// EngineProgress 报告运行中分析的实时进度
//
// 进度放在内存而不是数据库，为每个分析器写一行会造成写竞争，而这些信息在运行
// 结束后不再有用
func (s *Service) EngineProgress(analysisID string) Progress {
	if s.Engine == nil {
		return Progress{}
	}
	percent, stage := s.Engine.Progress(analysisID)
	return Progress{Percent: percent, Stage: stage}
}

// SubscribeScanEvents 订阅扫描状态事件流，供 SSE 接口使用，未配置引擎时返回 ok=false
func (s *Service) SubscribeScanEvents() (<-chan engine.ScanEvent, func(), bool) {
	if s.Engine == nil || s.Engine.Events == nil {
		return nil, nil, false
	}
	ch, cancel := s.Engine.Events.Subscribe()
	return ch, cancel, true
}

// Progress 运行中分析的实时状态
type Progress struct {
	Percent int    `json:"percent"`
	Stage   string `json:"stage"`
}

// ListAnalyses 返回项目的历史记录，最新的在前
func (s *Service) ListAnalyses(ctx context.Context, projectID string, limit int) ([]model.Analysis, error) {
	if limit <= 0 {
		limit = 50
	}
	return s.Data.Analyses().ListByProject(projectID, limit)
}

// Trend 返回用于绘图的评分历史
func (s *Service) Trend(ctx context.Context, projectID string, limit int) ([]TrendPoint, error) {
	if limit <= 0 {
		limit = 30
	}
	analyses, err := s.Data.Analyses().Trend(projectID, limit)
	if err != nil {
		return nil, err
	}

	out := make([]TrendPoint, 0, len(analyses))
	for _, a := range analyses {
		out = append(out, TrendPoint{
			AnalysisID: a.ID,
			At:         a.CreatedAt.Format(time.RFC3339),
			Score:      a.Score,
			Total:      a.TotalIssues,
			Critical:   a.CriticalIssues,
			Errors:     a.ErrorIssues,
			Warnings:   a.WarningIssues,
			GateStatus: a.GateStatus,
		})
	}
	return out, nil
}

// TrendPoint 评分历史图上的一个点
type TrendPoint struct {
	AnalysisID string  `json:"analysisId"`
	At         string  `json:"at"`
	Score      float64 `json:"score"`
	Total      int     `json:"total"`
	Critical   int     `json:"critical"`
	Errors     int     `json:"errors"`
	Warnings   int     `json:"warnings"`
	GateStatus string  `json:"gateStatus"`
}

// BuildReport 汇总一次分析的全部内容，供导出使用
//
// 放在 service 而不是命令行里，是因为导出有命令行和面板两条入口，内容必须一致，
// 同一次扫描从哪边导出都得到同一份文件。问题不设分页，报告要的是全貌
func (s *Service) BuildReport(ctx context.Context, projectID, analysisID string) (*report.Report, error) {
	project, err := s.ResolveProject(ctx, projectID)
	if err != nil {
		return nil, err
	}

	analysis, err := s.Data.Analyses().Get(analysisID)
	if err != nil {
		return nil, err
	}
	// 一次分析只能属于一个项目，跨项目取等于给了个不存在的组合
	if analysis.ProjectID != project.ID {
		return nil, fmt.Errorf("%w: analysis %s does not belong to project %s", ErrInvalid, analysisID, project.ID)
	}

	issues, err := s.Data.Issues().ListByAnalysis(analysisID, store.IssueFilter{})
	if err != nil {
		return nil, err
	}

	out := &report.Report{
		Project:     *project,
		Analysis:    *analysis,
		Issues:      issues,
		Stats:       report.BuildStats(issues),
		GeneratedAt: time.Now(),
		Version:     Version,
	}

	// 趋势是报告里的次要内容，取不到就不带，不该让整份导出失败
	if trend, err := s.Trend(ctx, project.ID, 30); err == nil {
		for _, t := range trend {
			out.Trend = append(out.Trend, report.TrendPoint{
				At:         t.At,
				Score:      t.Score,
				Total:      t.Total,
				GateStatus: t.GateStatus,
			})
		}
	}

	return out, nil
}
