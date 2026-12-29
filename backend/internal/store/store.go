package store

import (
	"fmt"
	"time"

	"github.com/rolingg/fizzra/backend/internal/model"
)

// Data  service 层使用的持久化契约
//
// 每个方法返回的都是 store 的错误而不是 GORM 的错误，service 因此永远不导入 ORM。
// 正是这一点让 SQLite 实现可以被替换（比如换成 PostgreSQL）而不必碰业务逻辑
type Data interface {
	Migrate() error

	// WithTx 在一个事务里执行 fn，fn 拿到的是绑定到该事务的 Data
	//
	// 跨表操作必须走它。删除一个项目要按顺序清掉问题、分析、门禁和项目本身，
	// 分四次独立删除时中途失败会留下「项目还在、分析没了」的脏数据
	WithTx(fn func(Data) error) error

	Projects() ProjectRepo
	Analyses() AnalysisRepo
	Issues() IssueRepo
	Rules() RuleRepo
	QualityGates() QualityGateRepo
	Settings() SettingRepo
	AIInsights() AIInsightRepo
}

// 各仓储接口

type ProjectRepo interface {
	Create(p *model.Project) error
	Update(p *model.Project) error
	Delete(id string) error
	Get(id string) (*model.Project, error)
	GetByName(name string) (*model.Project, error)
	List() ([]model.Project, error)
	SetLastAnalysis(projectID, analysisID string) error
	// Reorder 按传入 ID 顺序批量更新项目的自定义排序权重
	Reorder(ids []string) error
}

type AnalysisRepo interface {
	Create(a *model.Analysis) error
	Update(a *model.Analysis) error
	Get(id string) (*model.Analysis, error)
	ListByProject(projectID string, limit int) ([]model.Analysis, error)
	ListRecent(limit int) ([]model.Analysis, error)
	LatestForProject(projectID string) (*model.Analysis, error)
	// InFlightForProject 返回项目正在进行中的分析，没有时返回 ErrNotFound
	// 与 LatestForProject 不同，那个只要成功的分析，用来展示分数
	// 界面上的「扫描中」需要一个还在跑的，两者不是同一条记录
	InFlightForProject(projectID string) (*model.Analysis, error)
	// LastFailedForProject 返回最近一次失败的分析，没有时返回 ErrNotFound
	// 失败的分析不能混进 Latest，那样 0 分会冒充成真实得分
	// 但界面需要区分「上次扫描失败」和「从未扫描过」
	LastFailedForProject(projectID string) (*model.Analysis, error)
	DeleteByProject(projectID string) error
	// Trend 返回项目的评分历史，最早的在前
	Trend(projectID string, limit int) ([]model.Analysis, error)
	Stats(projectID string) (AnalysisStats, error)
}

type IssueRepo interface {
	BatchCreate(issues []model.Issue) error
	Get(id string) (*model.Issue, error)
	Update(i *model.Issue) error
	ListByAnalysis(analysisID string, filter IssueFilter) ([]model.Issue, error)
	CountByAnalysis(analysisID string, filter IssueFilter) (int64, error)
	CountBySeverity(analysisID string) (map[model.Severity]int, error)
	CountByAnalyzer(analysisID string) (map[string]int, error)
	CountByRule(analysisID string, limit int) ([]RuleStat, error)
	// Fingerprints 返回某次分析记录下来的问题指纹
	Fingerprints(analysisID string) (map[string]struct{}, error)
	// FingerprintsByProject 返回近期多次分析的指纹，用于把问题归类为新增还是既有
	FingerprintsByProject(projectID string, limit int) (map[string]struct{}, error)
	// LatestTriagedByProject 返回本项目各指纹最近一次有效的抑制分诊状态（忽略 / 误报）
	// 若同一指纹之后被人工重新打开，则不会出现在返回映射中
	LatestTriagedByProject(projectID string) (map[string]TriagedState, error)
	DeleteByProject(projectID string) error
}

type RuleRepo interface {
	Create(r *model.Rule) error
	Update(r *model.Rule) error
	Delete(id string) error
	Get(id string) (*model.Rule, error)
	GetByName(name string) (*model.Rule, error)
	List() ([]model.Rule, error)
	ListEnabled() ([]model.Rule, error)
	UpsertByName(r *model.Rule) error
	Count() (int64, error)
}

type QualityGateRepo interface {
	Get(projectID string) (*model.QualityGate, error)
	Save(g *model.QualityGate) error
	Delete(projectID string) error
}

type SettingRepo interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

type AIInsightRepo interface {
	Create(item *model.AIInsight) error
	LatestForAnalysis(analysisID, kind string) (*model.AIInsight, error)
	LatestForIssue(issueID, kind string) (*model.AIInsight, error)
	DeleteByProject(projectID string) error
}

// IssueFilter 收窄问题查询
type IssueFilter struct {
	Severities []model.Severity
	Analyzers  []string
	Rules      []string
	Statuses   []string
	File       string
	Search     string
	NewOnly    bool
	Limit      int
	Offset     int
	OrderBy    string
}

// TriagedState 描述某条指纹最近一次持久化的人工分诊状态
type TriagedState struct {
	Status    string
	Note      string
	TriagedAt *time.Time
}

// RuleStat 一条按规则聚合的行
type RuleStat struct {
	Rule     string `json:"rule"`
	Analyzer string `json:"analyzer"`
	Severity string `json:"severity"`
	Count    int    `json:"count"`
}

// AnalysisStats 汇总项目的扫描历史
type AnalysisStats struct {
	Runs       int     `json:"runs"`
	AvgScore   float64 `json:"avgScore"`
	BestScore  float64 `json:"bestScore"`
	WorstScore float64 `json:"worstScore"`
	PassedRuns int     `json:"passedRuns"`
	FailedRuns int     `json:"failedRuns"`
}

// ErrNotFound 由仓储在记录不存在时返回
var ErrNotFound = fmt.Errorf("record not found")

// ErrConflict 在唯一约束将被违反时返回
var ErrConflict = fmt.Errorf("record already exists")
