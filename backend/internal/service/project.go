package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/store"
)

// CreateProjectInput 创建项目的入参
type CreateProjectInput struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
	RepoURL     string `json:"repoUrl"`
	Branch      string `json:"branch"`
	LocalPath   string `json:"localPath"`
	// Language 是生态，决定运行哪些分析器，默认为 Go
	Language string `json:"language"`
	// Kind 是框架（"wails"）或空，与 Language 正交
	Kind string `json:"kind"`
	// Modules 多语言或 Monorepo 项目的子模块配置；为空时按单语言项目扫描根目录
	Modules   []model.ProjectModule `json:"modules"`
	Color     string                `json:"color"`
	Analyzers []string              `json:"analyzers"`
	// IgnoreTests 为 true 时，扫描跳过项目内的测试文件
	IgnoreTests bool `json:"ignoreTests"`
	// IgnorePaths 项目级自定义忽略路径模式，与 .gitignore 协同生效
	IgnorePaths []string `json:"ignorePaths"`
}

// DetectedProject 是目录自动识别的结果，供新建项目表单和设置页回填使用
type DetectedProject struct {
	Path     string                `json:"path"`
	Language string                `json:"language"`
	Kind     string                `json:"kind"`
	Modules  []model.ProjectModule `json:"modules"`
}

// DetectProject 扫描给定本地目录，返回自动识别出的主语言、框架与多模块列表
func (s *Service) DetectProject(ctx context.Context, rawPath string) (*DetectedProject, error) {
	cleaned := cleanPathInput(rawPath)
	if cleaned == "" {
		return nil, fmt.Errorf("%w: localPath is required", ErrInvalid)
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid localPath: %s", ErrInvalid, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("%w: localPath %s does not exist", ErrInvalid, abs)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: localPath %s is not a directory", ErrInvalid, abs)
	}

	lang, kind, modules := analyzer.DetectProjectModules(abs)
	if modules == nil {
		modules = []model.ProjectModule{}
	}
	return &DetectedProject{
		Path:     abs,
		Language: lang,
		Kind:     kind,
		Modules:  modules,
	}, nil
}

// normalizeLanguageKind 校验语言与框架的组合并补默认值
//
// 空语言按 Go 处理，与字段默认值对已有数据行的效果一致。空 kind 对任何语言都合法，
// 多数项目没有框架专项检查
func normalizeLanguageKind(language, kind string) (string, string, error) {
	if language == "" {
		language = model.LanguageGo
	}
	if !slices.Contains(model.AllLanguages, language) {
		return "", "", fmt.Errorf(
			"%w: language %q is not supported (valid: %v)",
			ErrInvalid, language, model.AllLanguages)
	}
	if !model.KindIsValidFor(language, kind) {
		return "", "", fmt.Errorf(
			"%w: kind %q is not valid for language %q", ErrInvalid, kind, language)
	}
	return language, kind, nil
}

// validateModuleDirs 在本地路径已知时检查每个子模块目录是否存在，避免拼错路径到扫描时才报错
func validateModuleDirs(localPath string, modules []model.ProjectModule) error {
	if localPath == "" || len(modules) == 0 {
		return nil
	}
	for _, m := range modules {
		if m.Path == "" || m.Path == "." {
			continue
		}
		full := filepath.Join(localPath, filepath.FromSlash(m.Path))
		info, err := os.Stat(full)
		if err != nil {
			return fmt.Errorf("%w: module path %q does not exist under %s", ErrInvalid, m.Path, localPath)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: module path %q is not a directory", ErrInvalid, m.Path)
		}
	}
	return nil
}

// analyzersApplyToModules 报告给定分析器是否都适用于项目的至少一个模块
//
// 用于拒绝把项目固定到无法运行的分析器上，否则每次扫描都是静默的零发现
func (s *Service) analyzersApplyToModules(names []string, modules []model.ProjectModule) bool {
	if s.Registry == nil {
		return true
	}
	for _, n := range names {
		for _, a := range mustNew(s.Registry, n) {
			if !analyzer.AppliesToModules(a, modules) {
				return false
			}
		}
	}
	return true
}

// filterAnalyzersForModules 从已固定分析器中剔除不再适用于新语言或模块集合的项
func (s *Service) filterAnalyzersForModules(names []string, modules []model.ProjectModule) []string {
	if s.Registry == nil || len(names) == 0 {
		return names
	}
	kept := make([]string, 0, len(names))
	for _, n := range names {
		instances := mustNew(s.Registry, n)
		if len(instances) == 0 || analyzer.AppliesToModules(instances[0], modules) {
			kept = append(kept, n)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

// mustNew 按名实例化分析器，未知名字返回 nil
//
// 名字已由调用方校验，返回 nil 说明它被语言过滤掉了而不是拼错，拼错由调用方另行报告
func mustNew(r *analyzer.Registry, name string) []analyzer.Analyzer {
	out, err := r.New([]string{name})
	if err != nil {
		return nil
	}
	return out
}

// SetLanguage 更新项目的语言与框架
//
// 用于存储值与实际不符时，例如项目注册时还没有语言识别，或仓库后来才加上清单文件
// 不更新的话过期值会一直生效，之后每次扫描都跑错分析器，或者一个都不跑
func (s *Service) SetLanguage(ctx context.Context, id, language, kind string) (*model.Project, error) {
	language, kind, err := normalizeLanguageKind(language, kind)
	if err != nil {
		return nil, err
	}

	project, err := s.Data.Projects().Get(id)
	if err != nil {
		return nil, err
	}
	if project.Language == language && project.Kind == kind {
		return project, nil
	}

	// 固定到不适用于新语言的分析器会让扫描静默地什么都不做，所以清掉它，改用
	// 默认集合
	project.DefaultAnalyzers = nil
	project.Language = language
	project.Kind = kind
	project.UpdatedAt = time.Now()

	if err := s.Data.Projects().Update(project); err != nil {
		return nil, err
	}
	return project, nil
}

// CreateProject 注册一个项目
//
// 项目需要一个代码来源，已存在的本地路径或仓库地址，后者在首次扫描时克隆到工作区
func (s *Service) CreateProject(ctx context.Context, in CreateProjectInput) (*model.Project, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name is required", ErrInvalid)
	}
	if in.LocalPath == "" && in.RepoURL == "" {
		return nil, fmt.Errorf("%w: either localPath or repoUrl is required", ErrInvalid)
	}
	if err := s.ensureUniqueProjectName(name, ""); err != nil {
		return nil, err
	}

	modules, language, kind, err := resolveProjectModulesAndLang(in.Modules, in.Language, in.Kind)
	if err != nil {
		return nil, err
	}

	effectiveModules := modules
	if len(effectiveModules) == 0 {
		effectiveModules = []model.ProjectModule{{Path: ".", Language: language, Kind: kind}}
	}
	if err := s.validatePinnedAnalyzers(in.Analyzers, effectiveModules, language, kind); err != nil {
		return nil, err
	}

	localPath, err := resolveLocalProjectDir(in.LocalPath, true)
	if err != nil {
		return nil, err
	}
	if err := validateModuleDirs(localPath, modules); err != nil {
		return nil, err
	}

	// 只有仓库项目才需要分支；本地路径留空，界面据此不显示分支
	branch := in.Branch
	if branch == "" && in.RepoURL != "" {
		branch = "main"
	}

	project := &model.Project{
		ID:               model.NewID("prj"),
		Name:             name,
		Description:      in.Description,
		RepoURL:          in.RepoURL,
		Branch:           branch,
		LocalPath:        localPath,
		Language:         language,
		Kind:             kind,
		Modules:          model.ProjectModules(modules),
		Color:            defaultColor(in.Color),
		DefaultAnalyzers: in.Analyzers,
		IgnoreTests:      in.IgnoreTests,
		IgnorePaths:      cleanIgnorePaths(in.IgnorePaths),
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}

	if err := s.Data.Projects().Create(project); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return nil, fmt.Errorf("%w: a project named %q already exists", ErrConflict, name)
		}
		return nil, err
	}
	s.createDefaultGate(project.ID)

	s.Log.Info("project created", "id", project.ID, "name", project.Name, "path", project.LocalPath, "modules", len(project.Modules))
	return project, nil
}

func (s *Service) ensureUniqueProjectName(name, selfID string) error {
	existing, err := s.Data.Projects().GetByName(name)
	if err == nil && existing.ID != selfID {
		return fmt.Errorf("%w: a project named %q already exists", ErrConflict, name)
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil
}

func resolveProjectModulesAndLang(rawMods []model.ProjectModule, rawLang, rawKind string) ([]model.ProjectModule, string, string, error) {
	modules, err := model.NormalizeModules(rawMods)
	if err != nil {
		return nil, "", "", fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}
	// 若未显式指定主语言但传入了多模块，自动取首个模块作为主语言与主框架
	if rawLang == "" && len(modules) > 0 {
		rawLang = modules[0].Language
		if rawKind == "" {
			rawKind = modules[0].Kind
		}
	}
	language, kind, err := normalizeLanguageKind(rawLang, rawKind)
	if err != nil {
		return nil, "", "", err
	}
	return modules, language, kind, nil
}

func (s *Service) validatePinnedAnalyzers(analyzers []string, modules []model.ProjectModule, language, kind string) error {
	if len(analyzers) == 0 {
		return nil
	}
	if _, err := s.Registry.New(analyzers); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}
	if !s.analyzersApplyToModules(analyzers, modules) {
		return fmt.Errorf("%w: analyzers %v do not apply to language %q (kind %q)", ErrInvalid, analyzers, language, kind)
	}
	return nil
}

func resolveLocalProjectDir(raw string, requireDir bool) (string, error) {
	cleaned := cleanPathInput(raw)
	if cleaned == "" {
		return "", nil
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", fmt.Errorf("%w: invalid localPath: %s", ErrInvalid, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("%w: localPath %s does not exist", ErrInvalid, abs)
	}
	if requireDir && !info.IsDir() {
		return "", fmt.Errorf("%w: localPath %s is not a directory", ErrInvalid, abs)
	}
	return abs, nil
}

func (s *Service) createDefaultGate(projectID string) {
	gate := &model.QualityGate{
		ID:            model.NewID("gat"),
		ProjectID:     projectID,
		MinScore:      s.Cfg.Quality.MinScore,
		MaxCritical:   s.Cfg.Quality.MaxCritical,
		MaxHigh:       s.Cfg.Quality.MaxHigh,
		MaxComplexity: s.Cfg.Quality.MaxComplexity,
		MinCoverage:   s.Cfg.Quality.MinCoverage,
		Enabled:       true,
	}
	if err := s.Data.QualityGates().Save(gate); err != nil {
		s.Log.Warn("failed to create default quality gate", "project", projectID, "err", err)
	}
}

// UpdateProjectInput 携带项目可变的字段
type UpdateProjectInput struct {
	Name        *string                `json:"name"`
	Description *string                `json:"description"`
	RepoURL     *string                `json:"repoUrl"`
	Branch      *string                `json:"branch"`
	LocalPath   *string                `json:"localPath"`
	Language    *string                `json:"language"`
	Kind        *string                `json:"kind"`
	Modules     *[]model.ProjectModule `json:"modules"`
	Color       *string                `json:"color"`
	Analyzers   *[]string              `json:"analyzers"`
	IgnoreTests *bool                  `json:"ignoreTests"`
	IgnorePaths *[]string              `json:"ignorePaths"`
}

// UpdateProject 应用一次部分更新
func (s *Service) UpdateProject(ctx context.Context, id string, in UpdateProjectInput) (*model.Project, error) {
	project, err := s.Data.Projects().Get(id)
	if err != nil {
		return nil, err
	}

	if err := s.applyProjectBasicUpdate(project, id, in); err != nil {
		return nil, err
	}
	if err := applyProjectLanguageUpdate(project, in); err != nil {
		return nil, err
	}
	if err := applyProjectPathAndModulesUpdate(project, in); err != nil {
		return nil, err
	}
	if err := s.applyProjectAnalyzersUpdate(project, in); err != nil {
		return nil, err
	}

	if in.IgnoreTests != nil {
		project.IgnoreTests = *in.IgnoreTests
	}
	if in.IgnorePaths != nil {
		project.IgnorePaths = cleanIgnorePaths(*in.IgnorePaths)
	}

	project.UpdatedAt = time.Now()
	if err := s.Data.Projects().Update(project); err != nil {
		return nil, err
	}
	return project, nil
}

func (s *Service) applyProjectBasicUpdate(project *model.Project, id string, in UpdateProjectInput) error {
	if in.Name != nil && *in.Name != project.Name {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return fmt.Errorf("%w: name cannot be empty", ErrInvalid)
		}
		if err := s.ensureUniqueProjectName(name, id); err != nil {
			return err
		}
		project.Name = name
	}
	if in.Description != nil {
		project.Description = *in.Description
	}
	if in.RepoURL != nil {
		project.RepoURL = *in.RepoURL
		// 换成本地来源时分支一并清掉，否则会留下一个没有仓库的分支名
		if project.RepoURL == "" && in.Branch == nil {
			project.Branch = ""
		}
	}
	if in.Branch != nil {
		project.Branch = *in.Branch
	}
	if in.Color != nil {
		project.Color = defaultColor(*in.Color)
	}
	return nil
}

func applyProjectLanguageUpdate(project *model.Project, in UpdateProjectInput) error {
	if in.Language != nil && *in.Language != project.Language {
		language := *in.Language
		if !slices.Contains(model.AllLanguages, language) {
			return fmt.Errorf("%w: language %q is not supported (valid: %v)", ErrInvalid, language, model.AllLanguages)
		}
		if in.Kind == nil && !model.KindIsValidFor(language, project.Kind) {
			project.Kind = ""
		}
		project.Language = language
	}
	if in.Kind != nil {
		if !model.KindIsValidFor(project.Language, *in.Kind) {
			return fmt.Errorf("%w: kind %q is not valid for language %q", ErrInvalid, *in.Kind, project.Language)
		}
		project.Kind = *in.Kind
	}
	return nil
}

func applyProjectPathAndModulesUpdate(project *model.Project, in UpdateProjectInput) error {
	if in.LocalPath != nil {
		abs, err := resolveLocalProjectDir(*in.LocalPath, false)
		if err != nil {
			return err
		}
		project.LocalPath = abs
	}
	if in.Modules == nil {
		return nil
	}
	normalized, err := model.NormalizeModules(*in.Modules)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}
	if err := validateModuleDirs(project.LocalPath, normalized); err != nil {
		return err
	}
	project.Modules = model.ProjectModules(normalized)
	if len(normalized) > 0 && in.Language == nil {
		alignPrimaryLanguageToModules(project, normalized, in.Kind == nil)
	}
	return nil
}

func alignPrimaryLanguageToModules(project *model.Project, modules []model.ProjectModule, updateKind bool) {
	for _, m := range modules {
		if m.Language == project.Language {
			return
		}
	}
	project.Language = modules[0].Language
	if updateKind {
		project.Kind = modules[0].Kind
	}
}

func (s *Service) applyProjectAnalyzersUpdate(project *model.Project, in UpdateProjectInput) error {
	effectiveModules := project.EffectiveModules()
	if in.Analyzers != nil {
		if err := s.validatePinnedAnalyzers(*in.Analyzers, effectiveModules, project.Language, project.Kind); err != nil {
			return err
		}
		project.DefaultAnalyzers = *in.Analyzers
		return nil
	}
	if (in.Language != nil || in.Kind != nil || in.Modules != nil) && len(project.DefaultAnalyzers) > 0 {
		project.DefaultAnalyzers = s.filterAnalyzersForModules(project.DefaultAnalyzers, effectiveModules)
	}
	return nil
}

// DeleteProject 删除项目以及由它派生的一切
func (s *Service) DeleteProject(ctx context.Context, id string) error {
	if _, err := s.Data.Projects().Get(id); err != nil {
		return err
	}

	// 表结构里没配级联，所以显式清理
	if err := s.deleteProjectRows(id); err != nil {
		return err
	}

	s.Log.Info("project deleted", "id", id)
	return nil
}

// deleteProjectRows 按正确顺序抹掉一个项目及其派生数据
//
// 顺序很重要，问题引用分析，分析引用项目，所以从叶子往根删。整组删除放在一个
// 事务里，中途失败不会留下「项目还在、分析没了」这种删了一半的状态
func (s *Service) deleteProjectRows(id string) error {
	return s.Data.WithTx(func(tx store.Data) error {
		if err := tx.AIInsights().DeleteByProject(id); err != nil {
			return fmt.Errorf("delete ai insights: %w", err)
		}
		if err := tx.Issues().DeleteByProject(id); err != nil {
			return fmt.Errorf("delete issues: %w", err)
		}
		if err := tx.Analyses().DeleteByProject(id); err != nil {
			return fmt.Errorf("delete analyses: %w", err)
		}
		if err := tx.QualityGates().Delete(id); err != nil {
			return fmt.Errorf("delete quality gate: %w", err)
		}
		if err := tx.Projects().Delete(id); err != nil {
			return fmt.Errorf("delete project: %w", err)
		}
		return nil
	})
}

// DeleteProjects 删除多个项目及其派生数据，返回实际删掉的 ID
//
// 逐个删而不是一条 SQL 批量删，因为清理跨四张表（问题、分析、门禁、项目），单条
// 语句表达不了这个顺序。数量由调用方限制，界面也不可能一次选中几万个
//
// 不存在的 ID 跳过而不是报错，并发下一个标签页可能刚把它删掉，用户「这些项目不要了」
// 的本意已经达成，报错只会让人误以为删除失败。数据库错误会中断并返回，此时前面已经
// 删掉的部分如实带回，返回值里的 ID 列表就是已删的那些
func (s *Service) DeleteProjects(ctx context.Context, ids []string) ([]string, error) {
	deleted := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))

	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true

		if _, err := s.Data.Projects().Get(id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			return deleted, err
		}
		if err := s.deleteProjectRows(id); err != nil {
			return deleted, err
		}
		deleted = append(deleted, id)
	}

	s.Log.Info("projects deleted", "count", len(deleted))
	return deleted, nil
}

// ReorderProjects 持久化项目列表的自定义显示顺序，忽略空白与重复 ID
func (s *Service) ReorderProjects(ctx context.Context, ids []string) error {
	clean := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return fmt.Errorf("%w: ids is required and must not be empty", ErrInvalid)
	}
	if err := s.Data.Projects().Reorder(clean); err != nil {
		return err
	}
	s.Log.Info("projects reordered", "count", len(clean))
	return nil
}

// GetProject 按 ID 返回项目
func (s *Service) GetProject(ctx context.Context, id string) (*model.Project, error) {
	return s.Data.Projects().Get(id)
}

// ListProjects 返回所有项目，并附上各自最近一次分析的摘要
func (s *Service) ListProjects(ctx context.Context) ([]ProjectSummary, error) {
	projects, err := s.Data.Projects().List()
	if err != nil {
		return nil, err
	}

	out := make([]ProjectSummary, 0, len(projects))
	for _, p := range projects {
		summary := ProjectSummary{Project: p}

		// 最近一次成功的分析，用来展示分数
		if latest, err := s.Data.Analyses().LatestForProject(p.ID); err == nil {
			summary.Latest = latest
		} else if !errors.Is(err, store.ErrNotFound) {
			s.Log.Warn("failed to load latest analysis", "project", p.ID, "err", err)
		}

		// 正在跑的项目分析，列表据此显示「扫描中」而不是上次时间
		if inFlight, err := s.Data.Analyses().InFlightForProject(p.ID); err == nil {
			summary.InFlight = inFlight
		} else if !errors.Is(err, store.ErrNotFound) {
			s.Log.Warn("failed to load in-flight analysis", "project", p.ID, "err", err)
		}

		// 最近一次失败的分析，用来区分「上次失败了」和「从没扫过」
		if failed, err := s.Data.Analyses().LastFailedForProject(p.ID); err == nil {
			summary.LastFailed = failed
		} else if !errors.Is(err, store.ErrNotFound) {
			s.Log.Warn("failed to load last failed analysis", "project", p.ID, "err", err)
		}

		// 聚合统计，没有历史时返回零值而不是 ErrNotFound
		if stats, err := s.Data.Analyses().Stats(p.ID); err == nil {
			summary.Stats = stats
		} else {
			s.Log.Warn("failed to load analysis stats", "project", p.ID, "err", err)
		}
		out = append(out, summary)
	}
	return out, nil
}

// ProjectSummary 项目加上它最近的结果
type ProjectSummary struct {
	model.Project
	// Latest 最近一次成功的分析，用来显示分数和问题数
	Latest *model.Analysis `json:"latest,omitempty"`
	// InFlight 正在进行中的分析，界面据此显示「扫描中」
	// 与 Latest 分开是因为首次扫描时 Latest 为空，此时仍要能显示正在跑
	InFlight *model.Analysis `json:"inFlight,omitempty"`
	// LastFailed 最近一次失败的分析，界面据此显示「扫描失败」而不是「从未」
	// 不并进 Latest 是因为失败记录没有分数，合并进去计算会让 0 分影响真实得分
	LastFailed *model.Analysis     `json:"lastFailed,omitempty"`
	Stats      store.AnalysisStats `json:"stats"`
}

// ProjectOverview 汇总项目详情页所需的全部内容
type ProjectOverview struct {
	Project    *model.Project       `json:"project"`
	Latest     *model.Analysis      `json:"latest,omitempty"`
	IssueStats *IssueStats          `json:"issueStats,omitempty"`
	LastFailed *model.Analysis      `json:"lastFailed,omitempty"`
	History    []model.Analysis     `json:"history"`
	Trend      []TrendPoint         `json:"trend"`
	Gate       *model.QualityGate   `json:"gate,omitempty"`
	Stats      *store.AnalysisStats `json:"stats,omitempty"`
}

// GetProjectOverview 一次聚合项目详情页所需的全部数据，避免接口层直接访问仓储
func (s *Service) GetProjectOverview(ctx context.Context, idOrName string) (*ProjectOverview, error) {
	project, err := s.ResolveProject(ctx, idOrName)
	if err != nil {
		return nil, err
	}

	overview := &ProjectOverview{
		Project: project,
		History: []model.Analysis{},
		Trend:   []TrendPoint{},
	}

	latest, err := s.Data.Analyses().LatestForProject(project.ID)
	if err == nil {
		overview.Latest = latest
		if stats, err := s.StatsForAnalysis(ctx, latest.ID); err == nil {
			overview.IssueStats = &stats
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	// 失败没有分数，但用户需要知道上次为什么没成，详情页据此展示完整原因
	if failed, err := s.Data.Analyses().LastFailedForProject(project.ID); err == nil {
		overview.LastFailed = failed
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	if history, err := s.ListAnalyses(ctx, project.ID, 20); err == nil && history != nil {
		overview.History = history
	}
	if trend, err := s.Trend(ctx, project.ID, 30); err == nil && trend != nil {
		overview.Trend = trend
	}
	if gate, err := s.GetGate(ctx, project.ID); err == nil {
		overview.Gate = gate
	}
	if stats, err := s.Data.Analyses().Stats(project.ID); err == nil {
		overview.Stats = &stats
	}

	return overview, nil
}

// ResolveProject 按 ID 或名字查找项目，命令行因此可以混用路径和名字
func (s *Service) ResolveProject(ctx context.Context, idOrName string) (*model.Project, error) {
	if p, err := s.Data.Projects().Get(idOrName); err == nil {
		return p, nil
	}
	p, err := s.Data.Projects().GetByName(idOrName)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// AnalyzersFor 解析出某个项目要用的分析器集合
func (s *Service) AnalyzersFor(p *model.Project) ([]analyzer.Analyzer, error) {
	names := []string(p.DefaultAnalyzers)
	if len(names) == 0 {
		names = s.Cfg.ScanSnapshot().EnabledAnalyzers
	}
	return s.Registry.New(names)
}

// cleanIgnorePaths 规范化项目级自定义忽略路径：去首尾空白、统一斜杠、过滤空行与注释并保序去重
func cleanIgnorePaths(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		line := strings.TrimSpace(item)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.ReplaceAll(line, "\\", "/")
		if seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
