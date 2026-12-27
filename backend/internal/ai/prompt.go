package ai

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rolingg/fizzra/backend/internal/model"
)

// PromptPackInput 构建零 Token 确定性「项目级修复提示词」所需的输入
type PromptPackInput struct {
	Lang          string
	ProjectName   string
	Language      string
	Modules       []model.ProjectModule
	Score         float64
	Grade         string
	GateStatus    string
	GateReason    string
	Violations    []string
	Counts        SeverityCounts
	Issues        []model.Issue
	TotalMatched  int
	ProjectNote   string
	RepoGuideName string
	RepoGuideText string
}

// PromptPackResult 零 Token 生成的项目级修复提示词及统计信息
type PromptPackResult struct {
	PromptMD        string   `json:"promptMd"`
	TotalMatched    int      `json:"totalMatched"`
	IncludedCount   int      `json:"includedCount"`
	FileCount       int      `json:"fileCount"`
	CharCount       int      `json:"charCount"`
	EstimatedTokens int      `json:"estimatedTokens"`
	Analyzers       []string `json:"analyzers"`
}

// BuildDeterministicPromptPack 不调用大模型，直接将确定性扫描结果压缩成高密度、
// 按文件分组且带强制复扫验收步骤的 Markdown 修复提示词
func BuildDeterministicPromptPack(in PromptPackInput) PromptPackResult {
	isZh := strings.HasPrefix(strings.ToLower(in.Lang), "zh")

	groups, fileOrder, analyzerList, issueIDs := groupPromptPackIssues(in.Issues)

	var b strings.Builder
	writePromptPackHeader(&b, in, isZh)
	writePromptPackIssues(&b, groups, fileOrder, in, isZh)
	appendOptionalContext(&b, in.ProjectNote, in.RepoGuideName, in.RepoGuideText)
	writePromptPackFooter(&b, analyzerList, issueIDs, isZh)

	md := strings.TrimSpace(b.String())
	chars := len([]rune(md))
	// 粗略估算 Token（中英混排约 1.8 字符/token），仅用于让用户心里有数
	estTokens := max((chars*10+17)/18, 1)

	return PromptPackResult{
		PromptMD:        md,
		TotalMatched:    in.TotalMatched,
		IncludedCount:   len(in.Issues),
		FileCount:       len(fileOrder),
		CharCount:       chars,
		EstimatedTokens: estTokens,
		Analyzers:       analyzerList,
	}
}

func groupPromptPackIssues(issues []model.Issue) (map[string][]model.Issue, []string, []string, []string) {
	groups := make(map[string][]model.Issue)
	var fileOrder []string
	var analyzers []string
	var issueIDs []string

	for _, iss := range issues {
		fileKey := strings.TrimSpace(iss.File)
		if fileKey == "" {
			fileKey = "(project-wide)"
		}
		if _, exists := groups[fileKey]; !exists {
			fileOrder = append(fileOrder, fileKey)
		}
		groups[fileKey] = append(groups[fileKey], iss)
		if iss.Analyzer != "" && !slices.Contains(analyzers, iss.Analyzer) {
			analyzers = append(analyzers, iss.Analyzer)
		}
		if iss.ID != "" && len(issueIDs) < 12 {
			issueIDs = append(issueIDs, iss.ID)
		}
	}
	slices.Sort(analyzers)
	return groups, fileOrder, analyzers, issueIDs
}

func writePromptPackHeader(b *strings.Builder, in PromptPackInput, isZh bool) {
	if isZh {
		b.WriteString("请基于以下 Fizzra 确定性扫描结果，按优先级排查并修复本项目代码问题（修改前请先核对真实上下文与调用方，保持最小、符合项目规范的改动，勿做无关重构）：\n\n")
		fmt.Fprintf(b, "## 1. 项目基线与门禁缺口\n- **项目**：`%s`（语言：`%s`）\n", in.ProjectName, in.Language)
		fmt.Fprintf(b, "- **当前评分 / 门禁**：`%.1f/100 (%s)` · 门禁 `%s`\n", in.Score, in.Grade, in.GateStatus)
		fmt.Fprintf(b, "- **全部未关闭问题**：共 %d 条（严重 %d · 错误 %d · 警告 %d · 提示 %d）\n",
			in.Counts.Total, in.Counts.Critical, in.Counts.Error, in.Counts.Warning, in.Counts.Info)
		if len(in.Violations) > 0 {
			b.WriteString("- **门禁未通过项（必须优先清零）**：\n")
			for _, v := range in.Violations {
				fmt.Fprintf(b, "  - %s\n", v)
			}
		} else if in.GateReason != "" && in.GateStatus == model.GateFailed {
			fmt.Fprintf(b, "- **门禁原因**：%s\n", in.GateReason)
		}
		return
	}

	b.WriteString("Fix the following deterministic code quality issues reported by Fizzra. Inspect surrounding context and callers before editing, keep changes minimal and idiomatic, and avoid unrelated refactoring:\n\n")
	fmt.Fprintf(b, "## 1. Project Baseline & Gate Gaps\n- **Project**: `%s` (language: `%s`)\n", in.ProjectName, in.Language)
	fmt.Fprintf(b, "- **Score / Gate**: `%.1f/100 (%s)` · gate `%s`\n", in.Score, in.Grade, in.GateStatus)
	fmt.Fprintf(b, "- **Open Issues**: %d total (critical %d · error %d · warning %d · info %d)\n",
		in.Counts.Total, in.Counts.Critical, in.Counts.Error, in.Counts.Warning, in.Counts.Info)
	if len(in.Violations) > 0 {
		b.WriteString("- **Failing Gate Conditions (resolve first)**:\n")
		for _, v := range in.Violations {
			fmt.Fprintf(b, "  - %s\n", v)
		}
	} else if in.GateReason != "" && in.GateStatus == model.GateFailed {
		fmt.Fprintf(b, "- **Gate Reason**: %s\n", in.GateReason)
	}
}

func writePromptPackIssues(b *strings.Builder, groups map[string][]model.Issue, fileOrder []string, in PromptPackInput, isZh bool) {
	included := len(in.Issues)
	totalMatched := in.TotalMatched
	if isZh {
		fmt.Fprintf(b, "\n## 2. 按文件归类的待处理问题（已选 %d / 匹配 %d 条）\n", included, totalMatched)
		if included == 0 {
			b.WriteString("- 当前筛选条件下暂无待处理问题，可勾选更多严重级别或直接执行复扫确认。\n")
			return
		}
	} else {
		fmt.Fprintf(b, "\n## 2. Prioritized Issues Grouped by File (%d included / %d matched)\n", included, totalMatched)
		if included == 0 {
			b.WriteString("- No issues match the selected filters.\n")
			return
		}
	}

	// 同规则的通用修复建议只输出一次，避免 10 条复杂度告警重复刷屏稀释有效信息
	seenAdvice := make(map[string]bool)
	for _, file := range fileOrder {
		fmt.Fprintf(b, "\n### `%s`\n", file)
		for _, iss := range groups[file] {
			loc := ""
			if iss.Line > 0 {
				loc = fmt.Sprintf("L%d", iss.Line)
			}
			var tags []string
			tags = append(tags, string(iss.Severity))
			if iss.IsNew {
				tags = append(tags, "NEW")
			}
			if iss.Origin != "" {
				tags = append(tags, iss.Origin)
			}
			fmt.Fprintf(b, "- [%s] `%s/%s` %s (`%s`): %s\n",
				strings.Join(tags, " · "), iss.Analyzer, iss.Rule, loc, iss.ID, RedactSecrets(iss.Message))
			ruleKey := iss.Analyzer + "/" + iss.Rule
			if adv := strings.TrimSpace(iss.Advice); adv != "" && !seenAdvice[ruleKey] {
				seenAdvice[ruleKey] = true
				if isZh {
					fmt.Fprintf(b, "  - 规则建议：%s\n", RedactSecrets(adv))
				} else {
					fmt.Fprintf(b, "  - Guidance: %s\n", RedactSecrets(adv))
				}
			}
		}
	}
}

func writePromptPackFooter(b *strings.Builder, analyzers, issueIDs []string, isZh bool) {
	analyzerArg := strings.Join(analyzers, ",")
	if analyzerArg == "" {
		analyzerArg = "custom,metrics"
	}
	if isZh {
		b.WriteString("\n## 3. 执行约束与验收闭环\n")
		b.WriteString("1. **修复顺序**：优先清零门禁未通过项，其次按 `critical → error → warning` 逐文件处理。\n")
		b.WriteString("2. **改动红线**：先读目标文件与调用方，保持公共 API 与业务行为不变；严禁通过改阈值、加跳过注释或删测试过关；疑似误报请先说明理由。\n")
		if len(issueIDs) > 0 {
			quoted := make([]string, len(issueIDs))
			for i, id := range issueIDs {
				quoted[i] = fmt.Sprintf("%q", id)
			}
			fmt.Fprintf(b, "3. **MCP 验收**：已接入 Fizzra MCP 时，调用 `fizzra_verify(issueIds: [%s])` 确认目标已消除且零新增，再调用 `fizzra_gate_status` 复核门禁。\n",
				strings.Join(quoted, ", "))
		}
		fmt.Fprintf(b, "4. **本地验收**：运行项目测试并在仓库根目录执行 `fizzra scan . --analyzers %s` 确认门禁通过。\n", analyzerArg)
		return
	}

	b.WriteString("\n## 3. Guardrails & Verification Loop\n")
	b.WriteString("1. **Priority**: resolve failing gate conditions first, then fix `critical → error → warning` grouped by file.\n")
	b.WriteString("2. **Constraints**: read target files and callers before editing; preserve public APIs and behavior; never relax thresholds, suppress rules, or delete tests to pass; explain any suspected false positives.\n")
	if len(issueIDs) > 0 {
		quoted := make([]string, len(issueIDs))
		for i, id := range issueIDs {
			quoted[i] = fmt.Sprintf("%q", id)
		}
		fmt.Fprintf(b, "3. **MCP Verification**: if Fizzra MCP is connected, run `fizzra_verify(issueIds: [%s])` to confirm resolution with zero regressions, then check `fizzra_gate_status`.\n",
			strings.Join(quoted, ", "))
	}
	fmt.Fprintf(b, "4. **Local Verification**: run the project test suite and `fizzra scan . --analyzers %s` from the repository root.\n", analyzerArg)
}

// BuildFixPromptMessages 让 BYOK 大模型把确定性扫描告警二次提炼为可直接交给 Coding Agent 执行的分步修复提示词
func BuildFixPromptMessages(in ScanSummaryInput) []ChatMessage {
	isZh := strings.HasPrefix(strings.ToLower(in.Lang), "zh")

	sys := "You are a senior staff engineer writing a crisp, ready-to-paste execution prompt for an AI coding agent (Claude Code, Codex, Cursor, GoLand AI). " +
		"Using ONLY the deterministic Fizzra findings below, distill noisy raw alerts into a high-signal, step-by-step fix prompt grouped by root cause and file. " +
		"Output pure Markdown in English that the user can copy-paste directly into a coding agent: " +
		"1) Objective & Gate Target, 2) Ordered Fix Steps (grouped by file with exact lines, rules, and concrete safe fix direction), " +
		"3) Guardrails & Items to Double-Check (false positives / transitive deps), 4) Mandatory Verification Commands (fizzra_verify / fizzra scan)."
	if isZh {
		sys = "你是资深架构师，任务是将 Fizzra 的确定性扫描结果二次提炼成一份**可直接复制发给 AI 编程代理（Claude Code / Codex / Cursor / GoLand AI）执行的分步修复提示词**。" +
			"严格基于下方实锤证据，绝不编造文件、行号或问题数量。直接输出精炼的中文 Markdown 指令正文（不要写寒暄废话），包含 4 个部分：" +
			"1）修复目标与门禁达标条件；2）按优先级与文件归组的分步修复清单（写清文件路径、行号、规则与最小改动方向）；" +
			"3）改动约束与需先核实的疑似误报/传递依赖（防止代理误改）；4）修改后必跑的复扫验收步骤（提及 fizzra_verify 或 fizzra scan）。"
	}

	userContent := buildScanEvidenceBlock(in)
	return []ChatMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: userContent},
	}
}

// ScanSummaryInput 汇总构建「扫描诊断总评」所需的确定性证据
type ScanSummaryInput struct {
	Lang          string
	ProjectName   string
	Language      string
	Score         float64
	Grade         string
	GateStatus    string
	GateReason    string
	Counts        SeverityCounts
	TopRules      []RuleCount
	SampleIssues  []model.Issue
	ProjectNote   string
	RepoGuideName string
	RepoGuideText string
}

// SeverityCounts 各严重度问题统计
type SeverityCounts struct {
	Total    int
	Critical int
	Error    int
	Warning  int
	Info     int
}

// RuleCount 高频命中规则摘要
type RuleCount struct {
	Rule     string
	Analyzer string
	Severity string
	Count    int
}

// IssueExplainInput 汇总构建「单问题深度解读」所需的确定性证据
type IssueExplainInput struct {
	Lang           string
	ProjectName    string
	Language       string
	Issue          model.Issue
	SourceSnippet  string
	SameFileIssues []model.Issue
	ProjectNote    string
	RepoGuideName  string
	RepoGuideText  string
}

// BuildScanSummaryMessages 基于确定性扫描结果构造总评与根因聚类提示词
func BuildScanSummaryMessages(in ScanSummaryInput) []ChatMessage {
	isZh := strings.HasPrefix(strings.ToLower(in.Lang), "zh")

	sys := "You are a concise, evidence-driven code quality advisor for Fizzra. " +
		"Rely strictly on the deterministic analyzer findings provided below; never fabricate issue counts or files. " +
		"Write in clear English Markdown with 4 concise sections: " +
		"1) Overall Health Verdict (1-2 sentences), 2) Top Root-Cause Clusters (up to 3), " +
		"3) Recommended Fix Order, 4) Suspected False Positives or Low-Value Noise (advisory only)."
	if isZh {
		sys = "你是 Fizzra 的精炼代码质量诊断顾问。严格基于下方确定性分析器产出的实锤证据进行分析，绝不编造问题数量或文件路径。" +
			"请使用简洁清晰的中文 Markdown，按 4 个小节输出：" +
			"1）健康度一句话总评；2）Top 3 根因聚类（把同一根因的多条告警归并）；" +
			"3）建议修复先后顺序；4）疑似误报或传递依赖提示（仅作建议，强调不自动改变门禁状态）。"
	}

	userContent := buildScanEvidenceBlock(in)
	return []ChatMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: userContent},
	}
}

func buildScanEvidenceBlock(in ScanSummaryInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Project: %s (%s)\n", in.ProjectName, in.Language)
	fmt.Fprintf(&b, "Score: %.1f/100 (%s) | Gate: %s\n", in.Score, in.Grade, in.GateStatus)
	if in.GateReason != "" {
		fmt.Fprintf(&b, "Gate Reason: %s\n", in.GateReason)
	}
	fmt.Fprintf(&b, "Issues: total=%d (critical=%d, error=%d, warning=%d, info=%d)\n",
		in.Counts.Total, in.Counts.Critical, in.Counts.Error, in.Counts.Warning, in.Counts.Info)

	if len(in.TopRules) > 0 {
		b.WriteString("\nTop Rules:\n")
		for _, r := range in.TopRules {
			fmt.Fprintf(&b, "- [%s] %s (%s): %d\n", r.Severity, r.Rule, r.Analyzer, r.Count)
		}
	}

	if len(in.SampleIssues) > 0 {
		b.WriteString("\nPrioritized Sample Issues:\n")
		for _, iss := range in.SampleIssues {
			origin := ""
			if iss.Origin != "" {
				origin = " origin=" + iss.Origin
			}
			newTag := ""
			if iss.IsNew {
				newTag = " NEW"
			}
			fmt.Fprintf(&b, "- [%s%s%s] %s/%s at %s:%d (id=%s) — %s\n",
				iss.Severity, newTag, origin, iss.Analyzer, iss.Rule, iss.File, iss.Line, iss.ID, RedactSecrets(iss.Message))
		}
	}

	appendOptionalContext(&b, in.ProjectNote, in.RepoGuideName, in.RepoGuideText)
	return b.String()
}

// BuildIssueExplainMessages 基于单条确定性问题与安全源码窗口构造精炼、贴合真实代码的解读提示词
func BuildIssueExplainMessages(in IssueExplainInput) []ChatMessage {
	isZh := strings.HasPrefix(strings.ToLower(in.Lang), "zh")

	sys := "You are a concise, code-first reviewer explaining a single deterministic Fizzra finding. " +
		"Be brief (<= 220 words), skip textbook filler, and ground every word in the provided source code. " +
		"If the flagged line from the scan no longer appears in the current disk context, state clearly in 2 lines that the file changed since the scan and recommend re-scanning. " +
		"Otherwise output 2 compact Markdown sections: " +
		"1) Why It Matters Here (2-3 crisp sentences about this exact line), " +
		"2) Concrete Minimal Fix (a short code block showing the exact fix on THIS code — never repeat generic rule examples)."
	if isZh {
		sys = "你是注重源码实证的资深代码审查者，用最精炼的篇幅（250 字以内，不写教科书套话）解读单条 Fizzra 扫描问题。" +
			"若下方提示「扫描时的命中源码已与当前磁盘文件不一致」，直接用 2–3 句话说明文件在扫描后已改动并建议重新扫描，不要硬猜其他行。" +
			"否则严格基于当前真实源码，按 2 个精炼小节输出：" +
			"1）问题成因与真实风险（2–3 句直指这行代码）；" +
			"2）针对当前源码的最小改动（直接给出贴合这段真实代码的精简修复代码，严禁照抄规则通用示例），末尾附一句复扫验证命令。"
	}

	iss := in.Issue
	var b strings.Builder
	fmt.Fprintf(&b, "Project: %s (%s)\n", in.ProjectName, in.Language)
	fmt.Fprintf(&b, "Issue: [%s] %s / %s at %s:%d\n", iss.Severity, iss.Analyzer, iss.Rule, iss.File, iss.Line)
	if iss.Origin != "" {
		fmt.Fprintf(&b, "Dependency Origin: %s\n", iss.Origin)
	}
	if len(iss.DependencyPath) > 0 {
		fmt.Fprintf(&b, "Dependency Chain: %s\n", strings.Join(iss.DependencyPath, " -> "))
	}
	fmt.Fprintf(&b, "Message: %s\n", RedactSecrets(iss.Message))

	flagged := strings.TrimSpace(RedactSecrets(iss.Code))
	if flagged != "" {
		b.WriteString("\nFlagged Line at Scan Time:\n```\n")
		b.WriteString(flagged)
		b.WriteString("\n```\n")
	}

	if in.SourceSnippet != "" {
		b.WriteString("\nCurrent File Context on Disk (around reported line, redacted):\n```\n")
		b.WriteString(in.SourceSnippet)
		b.WriteString("\n```\n")
		if flagged != "" && !strings.Contains(in.SourceSnippet, flagged) {
			b.WriteString("\nNOTE: The flagged line recorded at scan time no longer matches this area on disk; the file has likely been edited since the scan.\n")
		}
	}

	if len(in.SameFileIssues) > 0 {
		b.WriteString("\nOther Open Issues in Same File:\n")
		for _, sib := range in.SameFileIssues {
			fmt.Fprintf(&b, "- [%s] %s/%s line %d: %s\n", sib.Severity, sib.Analyzer, sib.Rule, sib.Line, RedactSecrets(sib.Message))
		}
	}

	appendOptionalContext(&b, in.ProjectNote, in.RepoGuideName, in.RepoGuideText)

	return []ChatMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: b.String()},
	}
}

func appendOptionalContext(b *strings.Builder, projectNote, guideName, guideText string) {
	if note := strings.TrimSpace(projectNote); note != "" {
		fmt.Fprintf(b, "\nProject Context Note:\n%s\n", RedactSecrets(note))
	}
	if guideName != "" && strings.TrimSpace(guideText) != "" {
		fmt.Fprintf(b, "\nRepository Guide (%s, read-only excerpt):\n%s\n", guideName, guideText)
	}
}
