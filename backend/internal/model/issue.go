package model

import (
	"fmt"
	"strings"
	"time"
)

// Severity 所有分析器共用的统一问题等级
// 外部工具用词各异，由各分析器负责映射到这四个等级，
// 规则引擎、评分和门禁因此只需处理一套刻度
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityError    Severity = "error"
	SeverityWarning  Severity = "warning"
	SeverityInfo     Severity = "info"
)

// AllSeverities 是规范顺序，最严重的在前
var AllSeverities = []Severity{SeverityCritical, SeverityError, SeverityWarning, SeverityInfo}

// Valid 报告 s 是否为已知等级
func (s Severity) Valid() bool {
	switch s {
	case SeverityCritical, SeverityError, SeverityWarning, SeverityInfo:
		return true
	}
	return false
}

// Rank 返回可排序的权重，critical 为 0，info 为 3，未知取 4
//
// 调整 AllSeverities 的顺序时，store.backfillSeverityRank 里的 SQL 要同步
func (s Severity) Rank() int {
	for i, v := range AllSeverities {
		if v == s {
			return i
		}
	}
	return len(AllSeverities)
}

// ParseSeverity 把任意工具输出归一成 Severity，未知取值回退到 warning 而不是丢弃
// 这种宽容适用于工具输出，每个 linter 都自造一套用词
// 用户输入要用 ParseSeverityStrict，`--fail-on errors`（带 s）会被静默变成按警告失败，
// 存成 `severity: banana` 的规则也会悄悄变成 warning
func ParseSeverity(raw string) Severity {
	switch normalizeSeverity(raw) {
	case "critical", "fatal", "blocker":
		return SeverityCritical
	case "error", "high", "err":
		return SeverityError
	case "warning", "warn", "medium", "moderate":
		return SeverityWarning
	case "info", "note", "low", "hint", "style", "minor":
		return SeverityInfo
	}
	return SeverityWarning
}

// ParseSeverityStrict 解析用户提供的等级，其余一律报错，让拼写错误立刻暴露
// 静默归成 warning 会随使用场景朝相反方向出错，用在 --fail-on 上收紧门禁，
// 用在规则定义里则放松规则
func ParseSeverityStrict(raw string) (Severity, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("severity is required")
	}

	s := normalizeSeverity(trimmed)
	// 接受带尾部的 s，让 `--fail-on errors` 按原样可用。
	// 把等级名写成复数是很自然的笔误，而且没有歧义，不像自造的单词
	s = strings.TrimSuffix(s, "s")

	switch s {
	case "critical", "fatal", "blocker", "crit":
		return SeverityCritical, nil
	case "error", "err", "high":
		return SeverityError, nil
	case "warning", "warn", "medium", "moderate":
		return SeverityWarning, nil
	case "info", "note", "low", "hint", "style", "minor":
		return SeverityInfo, nil
	}

	return "", fmt.Errorf("unknown severity %q (valid: critical, error, warning, info)", trimmed)
}

func normalizeSeverity(raw string) string {
	return strings.ToLower(raw)
}

// Issue 每个分析器都必须产出的唯一输出格式
type Issue struct {
	ID       string   `json:"id" gorm:"primaryKey;size:64"`
	Analysis string   `json:"analysisId" gorm:"index;index:idx_issues_analysis_status_rank,priority:1;size:64"`
	Project  string   `json:"projectId" gorm:"index;size:64"`
	Analyzer string   `json:"analyzer" gorm:"index;size:64"`
	Rule     string   `json:"rule" gorm:"index;size:128"`
	Severity Severity `json:"severity" gorm:"index;size:16"`
	// SeverityRank severity 的数值形式，供 ORDER BY 使用
	// 字符串排序按字母序，会把 info 排在 warning 前面
	SeverityRank int    `json:"-" gorm:"index;index:idx_issues_analysis_status_rank,priority:3"`
	Message      string `json:"message" gorm:"type:text"`
	// Advice 可选的修复提示，来自工具或匹配到的自定义规则
	Advice string `json:"advice" gorm:"type:text"`
	// Fix 修改前后对照示例，从产生该问题时的规则复制而来
	// 存在这里而不是关联到规则上，历史发现因此保留它当时被报出来时的指导，
	// 即便规则之后被改过或删掉
	Fix    FixExample `json:"fix" gorm:"type:text"`
	File   string     `json:"file" gorm:"index:idx_issues_analysis_status_rank,priority:4;size:512"`
	Line   int        `json:"line" gorm:"index:idx_issues_analysis_status_rank,priority:5"`
	Column int        `json:"column"`
	// Code 出问题的源码片段，分析器能提供时才有
	Code string `json:"code" gorm:"type:text"`
	// DocURL 在已知时指向上游规则文档
	DocURL string `json:"docUrl" gorm:"size:512"`
	// Fingerprint 是跨分析匹配问题时用的稳定哈希，界面因此能区分新发现和已有的
	Fingerprint string `json:"fingerprint" gorm:"index;size:64"`
	// IsNew 表示该项目最近的成功分析里都没有同一指纹
	// 是「最近」而不是「上一次」，基线覆盖项目近期的分析历史，所以一个修好后又复现的
	// 问题会被告知为已知而不是新增。落库是为了让「只看新增」成为一次带索引的比较
	IsNew bool `json:"isNew" gorm:"index"`
	// Status 默认为 open，用户可以把问题标为已忽略或误报
	Status string `json:"status" gorm:"index;index:idx_issues_analysis_status_rank,priority:2;size:24;default:open"`
	// TriageNote 记录人工标记忽略或误报时填写的简短说明，跨扫描按指纹继承
	TriageNote string `json:"triageNote,omitempty" gorm:"type:text"`
	// TriagedAt 记录最近一次状态处理（含重新打开）的时间，用于跨扫描判定最新有效决策
	TriagedAt *time.Time `json:"triagedAt,omitempty" gorm:"index"`

	// Origin 说明问题在哪，项目自己的代码里，还是它没写过的依赖里
	// 两者可采取的行动不同，源码里的缺陷该由作者修，传递依赖的通告通常只能靠升级
	// 引入它的那个东西消化。一视同仁会让一长串 CVE 通告看起来像读者做错的事
	// 为空表示项目自己的代码
	Origin string `json:"origin" gorm:"index;size:24"`
	// DependencyPath 给出引入第三方发现的那条依赖链，最外层在前
	// 项目自身代码和直接依赖里的发现都为空，此时链路就是那个包本身
	DependencyPath MultiString `json:"dependencyPath" gorm:"type:text"`

	CreatedAt time.Time `json:"createdAt"`
}

// 问题来源取值
// 空字符串表示项目自己代码里的发现，即默认情况，不需要常量
const (
	// OriginDirect 是项目自己声明的依赖，读者改动自己的清单文件就能处理
	OriginDirect = "direct"
	// OriginTransitive 只能经由另一个依赖到达的依赖，读者无法直接修好它，解决办法在依赖上游维护者手里
	OriginTransitive = "transitive"
)

// 问题状态取值
const (
	IssueStatusOpen          = "open"
	IssueStatusIgnored       = "ignored"
	IssueStatusFalsePositive = "false_positive"
)

// Normalized 返回一份副本，把等级和状态收敛到合法取值范围内
func (i Issue) Normalized() Issue {
	if !i.Severity.Valid() {
		i.Severity = SeverityWarning
	}
	i.SeverityRank = i.Severity.Rank()
	if i.Status == "" {
		i.Status = IssueStatusOpen
	}
	if i.Line < 0 {
		i.Line = 0
	}
	if i.Column < 0 {
		i.Column = 0
	}
	return i
}
