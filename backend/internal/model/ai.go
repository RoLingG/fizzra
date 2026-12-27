package model

import "time"

// AIInsightKind 区分只读 AI 解读缓存的类别
const (
	AIInsightKindScanSummary  = "scan_summary"
	AIInsightKindFixPrompt    = "fix_prompt"
	AIInsightKindIssueExplain = "issue_explain"
)

// AIInsight 缓存基于确定性扫描结果生成的只读 AI 诊断总评或单问题解读
//
// 独立成表，绝不写入 issues 或修改 Analysis.Score 与 GateStatus
type AIInsight struct {
	ID               string    `json:"id" gorm:"primaryKey;size:64"`
	ProjectID        string    `json:"projectId" gorm:"index;size:64"`
	AnalysisID       string    `json:"analysisId" gorm:"index;size:64"`
	IssueID          string    `json:"issueId" gorm:"index;size:64"`
	Kind             string    `json:"kind" gorm:"index;size:32"`
	ProviderName     string    `json:"providerName" gorm:"size:128"`
	Model            string    `json:"model" gorm:"size:128"`
	ContentMD        string    `json:"contentMd" gorm:"type:text"`
	PromptTokens     int       `json:"promptTokens"`
	CompletionTokens int       `json:"completionTokens"`
	CreatedAt        time.Time `json:"createdAt"`
}
