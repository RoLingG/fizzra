package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/quality"
	"github.com/rolingg/fizzra/backend/internal/report"
	"github.com/rolingg/fizzra/backend/internal/service"
	"github.com/rolingg/fizzra/backend/internal/store"
	"gopkg.in/yaml.v3"
)

// cliOptions 持有 scan / ci / report 共用的参数
type cliOptions struct {
	Target      string
	Project     string
	Format      string
	Output      string
	Analyzers   []string
	MinScore    float64
	hasMinScore bool
	FailOn      []string
	Quiet       bool
	Timeout     time.Duration
	// Lang 是报告框架文案的语言，取值 en / zh，空表示用默认的 en
	Lang string
	// Offline 阻止分析器访问网络
	// 在没有外网出口的机器上设置，两个漏洞扫描器会克隆通告库，
	// 而在被阻断的网络上这个克隆不会快速失败，会一直卡到 socket 超时
	Offline bool
	// ChangedOnly 开启可选 Git 变更增量扫描（默认 false，全量扫描始终是默认口径）
	ChangedOnly bool
	// BaseRef 增量扫描对比的 Git 基线引用（设置后自动启用 ChangedOnly）
	BaseRef string
}

// parseCommonFlags 解析 scan 系列共用的参数
// 手写而不是用 flag 包，因为这些命令接受一个与参数混在一起的位置目标（路径或项目名），
// 这是 flag.Parse 表达不了的
func parseCommonFlags(args []string) (cliOptions, error) {
	opts := cliOptions{Format: "text", Timeout: 15 * time.Minute}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		next := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag %s requires a value", arg)
			}
			i++
			return args[i], nil
		}
		if handled, err := parseCommonBoolOrValueFlag(&opts, arg, next); err != nil {
			return opts, err
		} else if handled {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			if _, ok := lookupFlagSpec(arg); ok {
				return opts, fmt.Errorf("%s is a global flag and must come before the subcommand, e.g. fizzra %s", arg, arg)
			}
			return opts, fmt.Errorf("unknown flag %s", arg)
		}
		if opts.Target != "" {
			return opts, fmt.Errorf("unexpected extra argument %q", arg)
		}
		opts.Target = arg
	}
	return opts, nil
}

func parseCommonBoolOrValueFlag(opts *cliOptions, arg string, next func() (string, error)) (bool, error) {
	switch arg {
	case "--quiet", "-q":
		opts.Quiet = true
		return true, nil
	case "--offline":
		opts.Offline = true
		return true, nil
	case "--changed":
		opts.ChangedOnly = true
		return true, nil
	case "--help", "-h":
		return true, errHelp
	}
	return parseCommonValueFlag(opts, arg, next)
}

func parseCommonValueFlag(opts *cliOptions, arg string, next func() (string, error)) (bool, error) {
	switch arg {
	case "--project", "-p", "--format", "-f", "--output", "-o", "--lang",
		"--analyzers", "--min-score", "--fail-on", "--timeout", "--base":
	default:
		return false, nil
	}
	v, err := next()
	if err != nil {
		return true, err
	}
	return true, applyCommonFlagValue(opts, arg, v)
}

func applyCommonFlagValue(opts *cliOptions, arg, v string) error {
	switch arg {
	case "--project", "-p":
		opts.Project = v
	case "--format", "-f":
		opts.Format = strings.ToLower(v)
	case "--output", "-o":
		opts.Output = v
	case "--lang":
		opts.Lang = strings.ToLower(v)
	case "--analyzers":
		opts.Analyzers = splitCSV(v)
	case "--min-score":
		if _, err := fmt.Sscanf(v, "%f", &opts.MinScore); err != nil {
			return fmt.Errorf("invalid --min-score %q", v)
		}
		opts.hasMinScore = true
	case "--fail-on":
		opts.FailOn = splitCSV(v)
	case "--timeout":
		d, err := time.ParseDuration(v)
		if err != nil {
			return fmt.Errorf("invalid --timeout %q: use forms like 5m or 90s", v)
		}
		opts.Timeout = d
	case "--base":
		opts.BaseRef = strings.TrimSpace(v)
		opts.ChangedOnly = true
	}
	return nil
}

var errHelp = errors.New("help requested")

// resolveTarget 把命令行目标转成一条项目记录
// 接受三种形式，已有的项目（按 ID 或名字）、本地目录，或什么都不给（表示当前目录）
// 本地目录会即时注册，命令行因此不需要事先准备，CI 场景下每次运行的检出路径都会变
func resolveTarget(ctx context.Context, app *App, opts cliOptions) (*model.Project, error) {
	if opts.Project != "" {
		return app.Svc.ResolveProject(ctx, opts.Project)
	}

	target := opts.Target
	if target == "" {
		target = "."
	}

	// 与已注册项目同名的目标优先，但前提是它同时不是一个目录，否则
	// `fizzra scan ./src` 就有歧义
	if _, err := os.Stat(target); err != nil {
		if project, err := app.Svc.ResolveProject(ctx, target); err == nil {
			return project, nil
		}
		return nil, fmt.Errorf("no such project or directory: %s", target)
	}

	abs, err := filepath.Abs(target)
	if err != nil {
		return nil, fmt.Errorf("resolve path %s: %w", target, err)
	}

	// 复用已指向该目录的项目，反复的 CI 运行因此不会往数据库里塞一堆重复项
	//
	// 语言和模块布局是重新检测的而不是直接信旧的：覆盖早年硬编码 "go" 的历史记录，
	// 也覆盖仓库后来新增前端或子服务模块的情况；若用户已显式配置 Modules 则尊重手工配置
	language, kind, detectedModules := analyzer.DetectProjectModules(abs)
	autoModules := persistableModules(detectedModules)

	projects, err := app.Svc.ListProjects(ctx)
	if err != nil {
		// 读不到已有项目时不能往下走
		return nil, fmt.Errorf("list projects: %w", err)
	}
	for _, p := range projects {
		if p.LocalPath == "" || !samePath(p.LocalPath, abs) {
			continue
		}
		// 用户手工配置过模块列表时不再自动覆盖，保持 CLI 与 UI 设置一致
		if len(p.Modules) > 0 {
			return &p.Project, nil
		}
		// Kind 也要比对：项目加了 wails.json 之后 language 仍是 go，
		// 但 kind 从空变成 wails，只比语言会漏掉这次升级
		if p.Language != language || p.Kind != kind || len(autoModules) > 0 {
			in := service.UpdateProjectInput{
				Language: &language,
				Kind:     &kind,
			}
			if len(autoModules) > 0 {
				mods := autoModules
				in.Modules = &mods
			}
			updated, err := app.Svc.UpdateProject(ctx, p.ID, in)
			if err != nil {
				// 不致命：扫描仍可用已存的值继续，但要说明，而不是静默扫错语言
				return nil, fmt.Errorf("update language for %s: %w", p.Name, err)
			}
			return updated, nil
		}
		return &p.Project, nil
	}

	name := filepath.Base(abs)
	project, err := app.Svc.CreateProject(ctx, service.CreateProjectInput{
		Name:        name,
		Description: "Registered automatically by the CLI",
		LocalPath:   abs,
		Language:    language,
		Kind:        kind,
		Modules:     autoModules,
	})
	if err != nil {
		// 重名不致命：回退到由路径派生的名字，不同检出的反复扫描因此仍可区分
		project, err = app.Svc.CreateProject(ctx, service.CreateProjectInput{
			Name:      name + "-" + shortHash(abs),
			LocalPath: abs,
			Language:  language,
			Kind:      kind,
			Modules:   autoModules,
		})
		if err != nil {
			return nil, err
		}
	}
	return project, nil
}

// persistableModules 决定自动识别出的模块是否需要写入 Project.Modules
// 单个根目录模块用 Language/Kind 即可表达，留空可保持单语言项目与旧数据结构一致
func persistableModules(detected []model.ProjectModule) []model.ProjectModule {
	if len(detected) > 1 || (len(detected) == 1 && detected[0].Path != ".") {
		return detected
	}
	return nil
}

func samePath(a, b string) bool {
	ca, errA := filepath.Abs(a)
	cb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return strings.EqualFold(filepath.Clean(ca), filepath.Clean(cb))
}

// runScan 注册项目、创建一次分析并就地执行
//
// 命令行有意绕过队列，CI 任务要的是确定、同步的行为和有意义的退出码，不是发完就不管
func runScan(ctx context.Context, app *App, opts cliOptions) (*model.Project, *model.Analysis, error) {
	project, err := resolveTarget(ctx, app, opts)
	if err != nil {
		return nil, nil, err
	}

	// 这个参数只覆盖本次运行的配置。之所以改共享配置，是因为引擎从那里读离线行为，
	// 而为了传达同一件事再把一个参数穿过每一层，是比改那个唯一归属地更差的接缝
	if opts.Offline {
		app.Cfg.SetOffline(true)
	}

	scope := model.ScopeFull
	if opts.ChangedOnly || opts.BaseRef != "" {
		scope = model.ScopeChanged
	}

	analysis := &model.Analysis{
		ID:        model.NewID("ana"),
		ProjectID: project.ID,
		Status:    model.StatusPending,
		Trigger:   triggerFor(),
		Branch:    project.Branch,
		Scope:     scope,
		BaseRef:   opts.BaseRef,
		Path:      project.LocalPath,
		Analyzers: opts.Analyzers,
		StartedAt: time.Now(),
		CreatedAt: time.Now(),
	}
	if err := app.Data.Analyses().Create(analysis); err != nil {
		return nil, nil, err
	}

	runCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	if err := app.Engine.Run(runCtx, analysis.ID); err != nil {
		return project, analysis, err
	}

	// 重新加载，让调用方看到已持久化的状态、评分和计数
	updated, err := app.Data.Analyses().Get(analysis.ID)
	if err != nil {
		return project, analysis, err
	}
	return project, updated, nil
}

// triggerFor 按运行环境判定这次扫描是 CI 触发还是手动执行
func triggerFor() string {
	if os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != "" || os.Getenv("GITLAB_CI") != "" {
		return model.TriggerCI
	}
	return model.TriggerCLI
}

// ---------------------------------------------------------------------------
// fizzra scan
// ---------------------------------------------------------------------------

// validateScanFormat 在开跑之前拦下非法组合
//
// 放在扫描之前而不是 switch 的 default 里：一次扫描可能要跑十几分钟，让用户
// 等完才发现 --format 拼错了没有意义
func validateScanFormat(format, output string) error {
	switch format {
	case "", "text":
		// text 只有终端摘要，没有文件可写。静默忽略 --output 会让用户以为报告
		// 生成了，所以这里直接拒绝
		if output != "" {
			return fmt.Errorf("--output has no effect with --format text; use json, html or sarif to write a file")
		}
		return nil
	case "json", "html", "sarif":
		return nil
	default:
		return fmt.Errorf("unknown format %q (use text, json, html or sarif)", format)
	}
}

// scanSession 保存 scan 与 ci 共用的准备阶段结果，涵盖参数解析、格式校验、执行扫描与读回问题
//
// 两个子命令的差别只在参数解析后追加的门禁判定与报告输出方式，
// 前半段完全一致，抽出来免得改一处忘另一处
type scanSession struct {
	opts     cliOptions
	project  *model.Project
	analysis *model.Analysis
	issues   []model.Issue
	cancel   context.CancelFunc
}

// prepareScan 返回一个已跑完、问题已读回的过程，调用方负责 defer 它的 cancel
//
// 出错时直接返回退出码，调用方拿到后应立即 return
func prepareScan(app *App, args []string, usage string) (*scanSession, int, bool) {
	opts, err := parseCommonFlags(args)
	if err != nil {
		if errors.Is(err, errHelp) {
			fmt.Println(usage)
			return nil, 0, true
		}
		fmt.Fprintf(os.Stderr, "error: %v\n\n%s\n", err, usage)
		return nil, 2, true
	}
	if err := validateScanFormat(opts.Format, opts.Output); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return nil, 2, true
	}

	// 调用方在出错分支也必须调 cancel，否则信号监听会一直挂到进程结束
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	project, analysis, runErr := runScan(ctx, app, opts)
	if runErr != nil {
		cancel()
		fmt.Fprintf(os.Stderr, "scan failed: %v\n", runErr)
		return nil, 1, true
	}

	issues, err := loadIssues(app, analysis.ID)
	if err != nil {
		cancel()
		fmt.Fprintf(os.Stderr, "load issues: %v\n", err)
		return nil, 1, true
	}

	return &scanSession{opts: opts, project: project, analysis: analysis, issues: issues, cancel: cancel}, 0, false
}

func cmdScan(app *App, args []string) int {
	sess, code, failed := prepareScan(app, args, scanUsage)
	if failed {
		return code
	}
	defer sess.cancel()

	opts := sess.opts
	target := reportTarget{
		App:      app,
		Project:  sess.project,
		Analysis: sess.analysis,
		Issues:   sess.issues,
		Options:  opts,
	}

	switch opts.Format {
	case "json":
		return target.json()
	case "html":
		return target.html()
	case "sarif":
		return target.sarif()
	case "text", "":
		if err := printScanSummary(sess.project, sess.analysis, sess.issues, opts.Quiet); err != nil {
			fmt.Fprintf(os.Stderr, "write summary: %v\n", err)
			return 1
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown format %q (use text, json, html or sarif)\n", opts.Format)
		return 2
	}
	return 0
}

const scanUsage = `Usage: fizzra scan [path|project] [flags]

Scans a project and prints a summary. Exits 0 regardless of findings; use
"fizzra ci" for a gate-enforcing exit code.

Flags:
  --project <name|id>   Target a registered project
  --analyzers <list>    Comma separated analyzer names
  --changed             Optional: scan only Git changed/untracked files
  --base <ref>          Optional: scan files changed since Git ref (e.g. origin/main)
  --format <fmt>        text (default), json, html, sarif
  --output <file>       Write to a file instead of stdout
  --timeout <dur>       Overall budget, e.g. 10m (default 15m)
  --offline             Do not let analyzers reach the network
  --quiet               Only print the summary line

Examples:
  fizzra scan
  fizzra scan ./my-app --analyzers custom,metrics,wails
  fizzra scan ./my-app --offline
  fizzra scan --project my-app --format json --output scan.json`

type errWriter struct {
	w   io.Writer
	err error
}

func (ew *errWriter) printf(format string, args ...any) {
	if ew.err != nil {
		return
	}
	_, ew.err = fmt.Fprintf(ew.w, format, args...)
}

func (ew *errWriter) println(args ...any) {
	if ew.err != nil {
		return
	}
	_, ew.err = fmt.Fprintln(ew.w, args...)
}

// printScanSummary 渲染人类可读的命令行输出
func printScanSummary(project *model.Project, analysis *model.Analysis, issues []model.Issue, quiet bool) error {
	return printScanSummaryTo(os.Stdout, project, analysis, issues, quiet)
}

// printScanSummaryTo 让调用方指定目的地
//
// ci 在机读报告写往 stdout 时必须把摘要改投 stderr，否则 jq / SARIF 解析器
// 看到的是被人类文案掺过的文档
func printScanSummaryTo(w io.Writer, project *model.Project, analysis *model.Analysis, issues []model.Issue, quiet bool) error {
	ew := &errWriter{w: w}
	if !quiet {
		ew.printf("\n  %s\n", project.Name)
		ew.printf("  %s\n\n", strings.Repeat("─", utf8.RuneCountInString(project.Name)+2))
	}

	if analysis.Incomplete {
		printIncompleteBanner(ew, analysis)
	}
	printScanStats(ew, project, analysis)

	if quiet || len(issues) == 0 {
		if len(issues) == 0 {
			ew.printf("\n  No issues found.\n\n")
		} else {
			ew.println()
		}
		return ew.err
	}
	printGroupedIssues(ew, issues)
	ew.println()
	return ew.err
}

func printIncompleteBanner(ew *errWriter, analysis *model.Analysis) {
	if len(analysis.FailedAnalyzers) > 0 {
		ew.printf("  !! INCOMPLETE — %d analyzer(s) failed: %s\n",
			len(analysis.FailedAnalyzers), strings.Join(analysis.FailedAnalyzers, ", "))
		printReasons(ew, analysis.FailedAnalyzers, analysis.FailureReasons)
	}
	if len(analysis.SkippedAnalyzers) > 0 {
		ew.printf("  !! INCOMPLETE — %d analyzer(s) skipped: %s\n",
			len(analysis.SkippedAnalyzers), strings.Join(analysis.SkippedAnalyzers, ", "))
		printReasons(ew, analysis.SkippedAnalyzers, analysis.SkipReasons)
	}
	ew.printf("     The score below is computed from partial results and understates\n")
	ew.printf("     the real issue count. Fix the failure and re-run before trusting it.\n\n")
}

func printScanStats(ew *errWriter, project *model.Project, analysis *model.Analysis) {
	if modSummary := formatProjectModules(project.Modules); modSummary != "" {
		ew.printf("  Modules        %s\n", modSummary)
	}
	if analysis.Scope == model.ScopeChanged {
		refSuffix := ""
		if analysis.BaseRef != "" {
			refSuffix = " vs " + analysis.BaseRef
		}
		ew.printf("  Scope          changed (%d file(s)%s — optional; run full scan before merge)\n",
			len(analysis.ChangedFiles), refSuffix)
	}

	score := analysis.Score
	ew.printf("  Score          %.1f/100  (%s)\n", score, quality.Grade(score))
	ew.printf("  Gate           %s\n", analysis.GateStatus)
	if analysis.GateReason != "" && analysis.GateStatus == model.GateFailed {
		ew.printf("                 %s\n", analysis.GateReason)
	}
	ew.printf("  Issues         %d total\n", analysis.TotalIssues)
	ew.printf("                 %d critical · %d error · %d warning · %d info\n",
		analysis.CriticalIssues, analysis.ErrorIssues, analysis.WarningIssues, analysis.InfoIssues)

	m := analysis.Metrics
	if m.Files > 0 {
		ew.printf("  Code           %d files · %d lines (%d code)\n", m.Files, m.Lines, m.CodeLines)
		if m.Functions > 0 {
			ew.printf("  Complexity     avg %.1f · worst %d\n", m.AvgComplexity, m.MaxComplexity)
		} else {
			ew.printf("  Complexity     not measured (no AST walker for this language)\n")
		}
		ew.printf("  Duplication    %.1f%%\n", m.Duplication)
		if m.Coverage > 0 {
			ew.printf("  Coverage       %.1f%%\n", m.Coverage)
		}
	}
	ew.printf("  Duration       %s\n", time.Duration(analysis.DurationMS)*time.Millisecond)
	if analysis.Error != "" {
		ew.printf("  Note           %s\n", analysis.Error)
	}
}

func printGroupedIssues(ew *errWriter, issues []model.Issue) {
	byFile := map[string][]model.Issue{}
	for _, issue := range issues {
		key := issue.File
		if key == "" {
			key = "(project-wide)"
		}
		byFile[key] = append(byFile[key], issue)
	}

	files := make([]string, 0, len(byFile))
	for f := range byFile {
		files = append(files, f)
	}
	slices.Sort(files)

	const maxFiles = 15
	shown := 0
	for _, file := range files {
		if shown >= maxFiles {
			ew.printf("\n  … and %d more file(s). Use --format json for the full list.\n\n", len(files)-shown)
			break
		}
		shown++
		printFileIssueGroup(ew, file, byFile[file])
	}
}

func printFileIssueGroup(ew *errWriter, file string, fileIssues []model.Issue) {
	ew.printf("\n  %s\n", file)
	const maxPerFile = 8
	for i, issue := range fileIssues {
		if i >= maxPerFile {
			ew.printf("      … %d more in this file\n", len(fileIssues)-maxPerFile)
			break
		}
		loc := ""
		if issue.Line > 0 {
			loc = fmt.Sprintf(":%d", issue.Line)
		}
		ew.printf("      %-8s %s%s  %s\n", severityTag(issue.Severity), file, loc, truncate(issue.Message, 78))
		ew.printf("               %s · %s\n", issue.Analyzer, issue.Rule)
	}
}

// formatProjectModules 格式化多模块或非根目录子模块摘要，单根目录项目返回空字符串保持原输出简洁
func formatProjectModules(modules []model.ProjectModule) string {
	if len(modules) == 0 || (len(modules) == 1 && (modules[0].Path == "" || modules[0].Path == ".")) {
		return ""
	}
	parts := make([]string, 0, len(modules))
	for _, m := range modules {
		p := m.Path
		if p == "" {
			p = "."
		}
		if m.Kind != "" {
			parts = append(parts, fmt.Sprintf("%s (%s/%s)", p, m.Language, m.Kind))
		} else {
			parts = append(parts, fmt.Sprintf("%s (%s)", p, m.Language))
		}
	}
	return strings.Join(parts, ", ")
}

// printReasons 打印与 names 对齐的原因，最多两条
//
// 两个切片理论上同长，但这是个只读展示函数，让一次长度错位把整段摘要打成 panic
// 不值得，所以两边都做越界保护
func printReasons(ew *errWriter, names, reasons []string) {
	for i, reason := range reasons {
		if i >= 2 {
			ew.printf("     … and %d more\n", len(reasons)-2)
			break
		}
		if i >= len(names) {
			ew.printf("     %s\n", reason)
			continue
		}
		// 跳过的原因在引擎里已经带了「名字: 」前缀，避免重复
		if strings.HasPrefix(reason, names[i]+":") {
			ew.printf("     %s\n", reason)
			continue
		}
		ew.printf("     %s: %s\n", names[i], reason)
	}
}

func severityTag(s model.Severity) string {
	switch s {
	case model.SeverityCritical:
		return "CRITICAL"
	case model.SeverityError:
		return "ERROR"
	case model.SeverityWarning:
		return "WARNING"
	default:
		return "INFO"
	}
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	// 按 rune 而不是字节切：中文报错信息在 UTF-8 字符中间断开就是乱码，
	// 而 n<=0 时直接切片还会 panic
	runes := []rune(s)
	if n <= 0 {
		return ""
	}
	if len(runes) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	return string(runes[:n-1]) + "…"
}

func loadIssues(app *App, analysisID string) ([]model.Issue, error) {
	return app.Data.Issues().ListByAnalysis(analysisID, store.IssueFilter{})
}

// ---------------------------------------------------------------------------
// fizzra ci
// ---------------------------------------------------------------------------

func cmdCI(app *App, args []string) int {
	ci, ciArgs := extractCIFlags(args)
	sess, code, failed := prepareScan(app, ciArgs, ciUsage)
	if failed {
		return code
	}
	defer sess.cancel()

	opts := sess.opts
	project, analysis, issues := sess.project, sess.analysis, sess.issues
	if ci.PrintProject {
		fmt.Fprintf(os.Stderr, "project: %s\n", project.Name)
	}

	summaryW := ciSummaryWriter(opts)
	if code := emitCIReport(reportTarget{App: app, Project: project, Analysis: analysis, Issues: issues, Options: opts}); code != 0 {
		return code
	}

	if err := printScanSummaryTo(summaryW, project, analysis, issues, opts.Quiet); err != nil {
		fmt.Fprintf(os.Stderr, "write summary: %v\n", err)
		return 1
	}
	ew := &errWriter{w: summaryW}
	if ci.SkipGate {
		ew.println("  Gate disabled (--no-gate); exiting 0.")
		if ew.err != nil {
			fmt.Fprintf(os.Stderr, "write summary: %v\n", ew.err)
			return 1
		}
		return 0
	}

	gateResult := app.evaluateCIGate(ciGateInput{Project: project, Analysis: analysis, Issues: issues, Options: opts})
	if analysis.Incomplete && gateResult.Passed {
		applyCIIncompletePolicy(ew, analysis, ci, &gateResult)
	}

	ew.printf("  Result         %s\n", strings.ToUpper(gateResult.Status))
	ew.printf("                 %s\n\n", gateResult.Reason)
	ew.printf("fizzra-summary: project=%s score=%.1f gate=%s reason=%s\n",
		project.Name, analysis.Score, gateResult.Status, summaryReasonKind(analysis, gateResult))
	if ew.err != nil {
		fmt.Fprintf(os.Stderr, "write summary: %v\n", ew.err)
		return 1
	}

	if gateResult.Passed {
		return 0
	}
	return 1
}

func extractCIFlags(args []string) (ciConfig, []string) {
	var ciArgs []string
	ci := ciConfig{}
	for _, a := range args {
		switch a {
		case "--no-gate":
			ci.SkipGate = true
		case "--allow-skipped":
			ci.AllowSkipped = true
		case "--print-project":
			ci.PrintProject = true
		default:
			ciArgs = append(ciArgs, a)
		}
	}
	return ci, ciArgs
}

func ciSummaryWriter(opts cliOptions) io.Writer {
	if opts.Output == "" && opts.Format != "" && opts.Format != "text" {
		return os.Stderr
	}
	return os.Stdout
}

func emitCIReport(target reportTarget) int {
	switch target.Options.Format {
	case "json":
		return target.json()
	case "html":
		return target.html()
	case "sarif":
		return target.sarif()
	default:
		return 0
	}
}

func applyCIIncompletePolicy(ew *errWriter, analysis *model.Analysis, ci ciConfig, gateResult *quality.GateResult) {
	switch {
	case len(analysis.FailedAnalyzers) > 0:
		gateResult.Passed = false
		gateResult.Status = model.GateFailed
		gateResult.Reason = incompleteReason(analysis)
	case ci.AllowSkipped && len(analysis.SkippedAnalyzers) > 0 && analysis.AnalyzersCompleted > 0:
		ew.printf("  Skipped        %d analyzer(s) had no tool installed and were not run: %s\n",
			len(analysis.SkippedAnalyzers), strings.Join(analysis.SkippedAnalyzers, ", "))
		if len(analysis.SkippedTools) > 0 {
			ew.printf("                 Missing tools: %s\n", strings.Join(analysis.SkippedTools, ", "))
		}
		ew.printf("                 Allowed by --allow-skipped; the score covers only the analyzers that ran.\n")
		gateResult.Reason = fmt.Sprintf(
			"gate passed with %d analyzer(s) skipped for missing tools", len(analysis.SkippedAnalyzers))
	default:
		gateResult.Passed = false
		gateResult.Status = model.GateFailed
		if ci.AllowSkipped && analysis.AnalyzersCompleted == 0 {
			gateResult.Reason = "no analyzer completed, so nothing was checked and --allow-skipped cannot pass this run"
		} else {
			gateResult.Reason = incompleteReason(analysis)
		}
	}
}

// summaryReasonKind 把失败原因归成一个稳定的短标记，供脚本判断该提示什么
//
// 三类要分开：代码没过门禁是作者该改代码，分析器缺失是环境没配好，扫描本身
// 崩溃则是工具或项目坏了。把它们混成一个「失败」会让 CI 日志误导人
func summaryReasonKind(analysis *model.Analysis, gate quality.GateResult) string {
	switch {
	case len(analysis.FailedAnalyzers) > 0:
		return "analyzer-failed"
	case analysis.NoAnalyzerRan:
		return "nothing-checked"
	case gate.Passed:
		return "none"
	case analysis.Incomplete:
		return "incomplete"
	default:
		return "gate"
	}
}

// incompleteReason 说明一次不完整的扫描为什么不通过
//
// 引擎侧的原因已经区分了「分析器失败」和「分析器跳过」，但命令行在这里用的是
// 重新求值的门禁，看不到引擎写的那段文字，只能自己拼。失败和跳过要分开说：
// 前者是项目或工具坏了，后者是这台机器上没装对应的检查工具，读者要做的准备不同
func incompleteReason(analysis *model.Analysis) string {
	failed := analysis.FailedAnalyzers
	skipped := analysis.SkippedAnalyzers

	switch {
	case len(failed) > 0:
		return fmt.Sprintf(
			"%d analyzer(s) failed (%s), so the scan is incomplete and cannot be trusted to pass",
			len(failed), strings.Join(failed, ", "))
	case len(skipped) > 0:
		return fmt.Sprintf(
			"no analyzer inspected the code (%d skipped: %s), so the scan is incomplete and cannot be trusted to pass",
			len(skipped), strings.Join(skipped, ", "))
	default:
		return "the scan is incomplete and cannot be trusted to pass"
	}
}

type ciConfig struct {
	SkipGate bool
	// AllowSkipped 只把「工具未安装」这一种不完整降级为通过
	//
	// 分析器崩溃或超时仍然失败：那是这台机器或这个项目坏了，重跑或修好后
	// 结论会变；而缺工具是环境准备问题，CI 模板里常常是用户漏了一步 setup。
	// 这个区分让前者的信号不被后者淹没
	AllowSkipped bool
	// PrintProject 把本次扫描注册的项目名输出到 stderr
	//
	// 项目名不一定等于目录名，重名时会被追加哈希。调用方想对同一次扫描再取报告，
	// 只能靠这个名字，猜目录名会在目录同名时取到另一个项目
	PrintProject bool
}

// ciGateInput 一次门禁重算要用的数据
type ciGateInput struct {
	Project  *model.Project
	Analysis *model.Analysis
	Issues   []model.Issue
	Options  cliOptions
}

// evaluateCIGate 把存储的门禁与命令行覆盖合到一起
func (a *App) evaluateCIGate(in ciGateInput) quality.GateResult {
	gate, err := a.Svc.GetGate(context.Background(), in.Project.ID)
	if err != nil {
		def := quality.DefaultGate()
		gate = &model.QualityGate{
			MinScore:      def.MinScore,
			MaxCritical:   def.MaxCritical,
			MaxHigh:       def.MaxHigh,
			MaxComplexity: def.MaxComplexity,
			Enabled:       true,
		}
	}

	qGate := service.GateFromModel(gate)

	// 命令行覆盖优先于存储的配置
	// CI 常常想要比交互式默认更严格的规则，又不想去改共享设置
	if in.Options.hasMinScore {
		qGate.MinScore = in.Options.MinScore
	}
	if len(in.Options.FailOn) > 0 {
		applied, err := applyFailOn(qGate, in.Options.FailOn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return quality.GateResult{
				Passed: false,
				Status: model.GateFailed,
				Reason: err.Error(),
			}
		}
		qGate = applied
	}

	// 与引擎同一个过滤函数：传递依赖的漏洞默认不计分，否则同一个仓库
	// 在命令行与面板上会得到两个不同的分数
	scored := quality.ScoredIssues(in.Issues, func(name string) bool {
		flag, err := a.Cfg.AnalyzerFlag(name, "scoredTransitive", false)
		return err == nil && flag
	})

	input := quality.Input{
		Issues:  scored,
		Metrics: in.Analysis.Metrics,
		Loc:     in.Analysis.Metrics.CodeLines,
	}
	score := quality.Score(input, quality.DefaultWeights(), quality.DefaultThresholds())
	return quality.Evaluate(qGate, score, input)
}

// applyFailOn 把 "critical,error" 变成显式的门禁阈值
//
// 未知级别会报错而不是强行归成 warning。把 `--fail-on errors`（复数，或任何拼写
// 错误）静默理解成「按警告失败」，会让一个本意放宽门禁的笔误变成最严格的设置，与用户
// 的本意相反，而且没有任何迹象表明这发生了
func applyFailOn(g quality.Gate, levels []string) (quality.Gate, error) {
	for _, level := range levels {
		sev, err := model.ParseSeverityStrict(level)
		if err != nil {
			return g, err
		}
		switch sev {
		case model.SeverityCritical:
			g.MaxCritical = 0
		case model.SeverityError:
			g.MaxHigh = 0
		case model.SeverityWarning:
			g.FailOnWarning = true
		case model.SeverityInfo:
			// info 类发现按定义就是提示性的，不存在让它失败还有意义的阈值。拒绝
			// 而不是忽略，用户因此能知道他的参数没有作用
			return g, fmt.Errorf("--fail-on info is not supported: info findings are advisory and cannot fail a gate")
		}
	}
	return g, nil
}

const ciUsage = `Usage: fizzra ci [path|project] [flags]

Scans a project and exits non-zero when the quality gate fails. Intended for
CI pipelines.

Exit codes:
  0  gate passed
  1  gate failed, or the scan could not complete
  2  invalid usage

Flags:
  --project <name|id>    Target a registered project
  --format <fmt>         text (default), json, html, sarif
  --output <file>        Write the report to a file (for CI artefacts)
  --lang <code>          Language for the HTML report chrome (en, zh)
  --fail-on <levels>     Comma separated levels that fail the build
                         (critical, error, warning)
  --min-score <n>        Override the minimum score
  --no-gate              Always exit 0; useful for a first, informational run
  --allow-skipped        Exit 0 when the only gap is analyzers skipped for a
                         missing tool. Crashes and timeouts still fail, and a
                         scan where nothing ran never passes
  --print-project        Print the registered project name to stderr, for
                         callers that need to address the same scan again
  --timeout <dur>        Overall budget (default 15m)

Examples:
  fizzra ci
  fizzra ci --format sarif --output fizzra.sarif
  fizzra ci --project my-app --fail-on critical,error --min-score 80`

// ---------------------------------------------------------------------------
// fizzra report
// ---------------------------------------------------------------------------

func cmdReport(app *App, args []string) int {
	opts, err := parseCommonFlags(args)
	if err != nil {
		if errors.Is(err, errHelp) {
			fmt.Println(reportUsage)
			return 0
		}
		fmt.Fprintf(os.Stderr, "error: %v\n\n%s\n", err, reportUsage)
		return 2
	}

	if opts.Format == "text" {
		opts.Format = "html"
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	project, analysis, issues, err := resolveReportTarget(ctx, app, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	target := reportTarget{
		App:      app,
		Project:  project,
		Analysis: analysis,
		Issues:   issues,
		Options:  opts,
	}
	switch opts.Format {
	case "json":
		return target.json()
	case "html":
		return target.html()
	case "sarif":
		return target.sarif()
	default:
		fmt.Fprintf(os.Stderr, "unknown format %q (use html, json or sarif)\n", opts.Format)
		return 2
	}
}

const reportUsage = `Usage: fizzra report [path|project] [flags]

Renders a report for an existing project, or scans one first when given a path.

Flags:
  --project <name|id>   Target a registered project
  --format <fmt>        html (default), json, sarif
  --output <file>       Write to a file instead of stdout
  --analyzers <list>    Analyzer names (only when scanning a new path)
  --lang <code>         Language for the HTML report chrome (en, zh)

Examples:
  fizzra report --project my-app --format html --output report.html
  fizzra report --project my-app --lang zh --output 报告.html
  fizzra report ./my-app --format json`

// resolveReportTarget 找到最近一次分析，需要时跑一次
func resolveReportTarget(ctx context.Context, app *App, opts cliOptions) (*model.Project, *model.Analysis, []model.Issue, error) {
	// 显式给出路径一律表示「去扫它」
	if opts.Project == "" && opts.Target != "" {
		if _, err := os.Stat(opts.Target); err == nil {
			project, analysis, err := runScan(ctx, app, opts)
			if err != nil {
				return nil, nil, nil, err
			}
			issues, err := loadIssues(app, analysis.ID)
			return project, analysis, issues, err
		}
	}

	project, err := resolveTarget(ctx, app, opts)
	if err != nil {
		return nil, nil, nil, err
	}

	analysis, err := app.Data.Analyses().LatestForProject(project.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, nil, fmt.Errorf("project %q has no completed analysis yet; run `fizzra scan` first", project.Name)
		}
		return nil, nil, nil, err
	}

	issues, err := loadIssues(app, analysis.ID)
	return project, analysis, issues, err
}

// ---------------------------------------------------------------------------
// 输出器
// ---------------------------------------------------------------------------

// reportTarget 一次报告导出要用的数据
type reportTarget struct {
	App      *App
	Project  *model.Project
	Analysis *model.Analysis
	Issues   []model.Issue
	Options  cliOptions
}

// build 组装报告的载荷
func (t reportTarget) build() (report.Report, error) {
	rep, err := t.App.Svc.BuildReport(context.Background(), t.Project.ID, t.Analysis.ID)
	if err != nil {
		return report.Report{}, err
	}
	rep.Issues = t.Issues
	rep.Stats = report.BuildStats(t.Issues)
	return *rep, nil
}

// outputWriter 返回报告的目标位置，会遵循 --output
func (t reportTarget) outputWriter() (io.Writer, func() error, error) {
	if t.Options.Output == "" {
		return os.Stdout, func() error { return nil }, nil
	}
	if dir := filepath.Dir(t.Options.Output); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, nil, fmt.Errorf("create output directory: %w", err)
		}
	}
	f, err := os.Create(t.Options.Output)
	if err != nil {
		return nil, nil, fmt.Errorf("create %s: %w", t.Options.Output, err)
	}
	return f, f.Close, nil
}

// emit 将报告输出到 --output 或 stdout
func (t reportTarget) emit(label string, write func(w io.Writer, rep report.Report) error) int {
	w, closeFn, err := t.outputWriter()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	defer func() {
		if err := closeFn(); err != nil {
			fmt.Fprintf(os.Stderr, "close output: %v\n", err)
		}
	}()

	rep, err := t.build()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if err := write(w, rep); err != nil {
		fmt.Fprintf(os.Stderr, "write %s report: %v\n", strings.ToLower(label), err)
		return 1
	}
	if t.Options.Output != "" && !t.Options.Quiet {
		fmt.Fprintf(os.Stderr, "%s report written to %s\n", label, t.Options.Output)
	}
	return 0
}

func (t reportTarget) json() int {
	return t.emit("JSON", func(w io.Writer, rep report.Report) error {
		return report.WriteJSON(w, rep)
	})
}

func (t reportTarget) html() int {
	return t.emit("HTML", func(w io.Writer, rep report.Report) error {
		return report.WriteHTML(w, rep, t.Options.Lang)
	})
}

func (t reportTarget) sarif() int {
	return t.emit("SARIF", func(w io.Writer, rep report.Report) error {
		return report.WriteSARIF(w, rep)
	})
}

// ---------------------------------------------------------------------------
// fizzra projects / analyzers / rules
// ---------------------------------------------------------------------------

func cmdProjects(app *App, args []string) int {
	if hasHelp(args) {
		fmt.Println(`Usage: fizzra projects

Lists every registered project with its latest score.`)
		return 0
	}

	ctx := context.Background()
	summaries, err := app.Svc.ListProjects(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if len(summaries) == 0 {
		fmt.Println("No projects registered. Run `fizzra scan <path>` to add one.")
		return 0
	}

	fmt.Printf("\n  %-24s %-8s %-10s %-8s %s\n", "NAME", "SCORE", "GATE", "ISSUES", "LAST SCAN")
	fmt.Printf("  %s\n", strings.Repeat("─", 76))
	for _, s := range summaries {
		score, gate, count, last := "—", "—", "—", "never"
		if s.Latest != nil {
			score = fmt.Sprintf("%.1f", s.Latest.Score)
			gate = s.Latest.GateStatus
			count = fmt.Sprint(s.Latest.TotalIssues)
			last = s.Latest.CreatedAt.Format("2006-01-02 15:04")
		}
		fmt.Printf("  %-24s %-8s %-10s %-8s %s\n",
			truncate(s.Name, 24), score, gate, count, last)
	}
	fmt.Printf("\n  %d project(s)\n\n", len(summaries))
	return 0
}

func cmdAnalyzers(app *App, args []string) int {
	if hasHelp(args) {
		fmt.Println(`Usage: fizzra analyzers

Shows every registered analyzer and whether its external tools are installed.`)
		return 0
	}

	ctx := context.Background()
	info := app.Svc.Info(ctx)

	type analyzerRow struct {
		name     string
		category string
		status   string
		requires string
	}

	nameW := len("ANALYZER")
	catW := len("CATEGORY")
	statusW := len("STATUS")
	reqW := len("REQUIRES")
	rows := make([]analyzerRow, 0, len(info.Analyzers))
	for _, a := range info.Analyzers {
		status := "ready"
		requires := "—"
		if !a.Ready {
			status = "missing"
			requires = strings.Join(a.MissingTools, ", ")
		} else if a.ProjectLocal {
			status = "project"
			if len(a.Requires) == 0 || (len(a.Requires) == 1 && a.Requires[0] == "npx") {
				requires = "npx (project)"
			} else {
				requires = strings.Join(a.Requires, ", ") + " (via npx)"
			}
		} else if len(a.Requires) > 0 {
			requires = strings.Join(a.Requires, ", ")
		}
		rows = append(rows, analyzerRow{
			name:     a.Name,
			category: a.Category,
			status:   status,
			requires: requires,
		})
		nameW = max(nameW, utf8.RuneCountInString(a.Name))
		catW = max(catW, utf8.RuneCountInString(a.Category))
		statusW = max(statusW, utf8.RuneCountInString(status))
		reqW = max(reqW, utf8.RuneCountInString(requires))
	}

	const colGap = 4
	dividerW := min(max(nameW+catW+statusW+reqW+colGap*3, 56), 100)
	fmt.Printf("\n  %-*s%-*s%-*s%s\n", nameW+colGap, "ANALYZER", catW+colGap, "CATEGORY", statusW+colGap, "STATUS", "REQUIRES")
	fmt.Printf("  %s\n", strings.Repeat("─", dividerW))
	for _, r := range rows {
		fmt.Printf("  %-*s%-*s%-*s%s\n", nameW+colGap, r.name, catW+colGap, r.category, statusW+colGap, r.status, r.requires)
	}

	fmt.Println()
	for _, a := range info.Analyzers {
		fmt.Printf("  %s\n      %s\n", a.Name, wrapText(a.Description, 74, "      "))
	}

	hasMissing := false
	for _, a := range info.Analyzers {
		if !a.Ready && len(a.MissingTools) > 0 {
			hasMissing = true
			break
		}
	}
	if hasMissing {
		fmt.Printf("\n  Install the missing tools to enable everything:\n")
		// 按分析器遍历而不是按工具名：clippy 和 rustfmt 共用 cargo，按工具名去重
		// 只会留下其中一条安装命令，另一个分析器就永远装不上。
		// 只合并文字完全相同的提示，go 和 gofmt 属于这种情况
		printed := map[string]bool{}
		for _, a := range info.Analyzers {
			if a.Ready || len(a.MissingTools) == 0 {
				continue
			}
			// 优先用分析器声明的提示
			//
			// 光有名字不足以拼出命令，它对工具属于哪个生态只字未提，所以这个循环
			// 过去会打印 `go install oxlint@latest`，一个立刻失败的畸形模块路径。
			// 知道自己的工具怎么安装的分析器现在会说明，下面的回退只针对 Go 工具，
			// 那是从名字推导命令唯一正确的情况
			hint := a.InstallHint
			if hint == "" {
				hint = "go install " + installPath(toolName(a.MissingTools[0])) + "@latest"
			}
			if printed[hint] {
				continue
			}
			printed[hint] = true
			fmt.Printf("      %s\n", hint)
		}
	}
	fmt.Println()
	return 0
}

// toolName 去掉 Registry.Readiness 给缺失工具附加的标注
func toolName(missing string) string {
	if i := strings.Index(missing, " ("); i > 0 {
		return missing[:i]
	}
	return missing
}

func installPath(tool string) string {
	switch tool {
	case "golangci-lint":
		return "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
	case "staticcheck":
		return "honnef.co/go/tools/cmd/staticcheck"
	case "gosec":
		return "github.com/securego/gosec/v2/cmd/gosec"
	case "govulncheck":
		return "golang.org/x/vuln/cmd/govulncheck"
	default:
		return tool
	}
}

func cmdRules(app *App, args []string) int {
	if hasHelp(args) {
		fmt.Println(rulesUsage)
		return 0
	}

	sub := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
	}

	ctx := context.Background()
	switch sub {
	case "list":
		return cmdRulesList(ctx, app)
	case "export":
		return cmdRulesExport(ctx, app)
	case "check":
		return cmdRulesCheck(ctx, app)
	case "help", "--help", "-h":
		fmt.Println(rulesUsage)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown rules subcommand %q\n\n%s\n", sub, rulesUsage)
		return 2
	}
}

func cmdRulesList(ctx context.Context, app *App) int {
	rules, err := app.Svc.ListRules(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if len(rules) == 0 {
		fmt.Println("No rules defined.")
		return 0
	}
	fmt.Printf("\n  %-32s %-10s %-8s %s\n", "RULE", "SEVERITY", "ENABLED", "SOURCE")
	fmt.Printf("  %s\n", strings.Repeat("─", 72))
	for _, r := range rules {
		source := "custom"
		if r.Builtin {
			source = "built-in"
		}
		enabled := "yes"
		if !r.Enabled {
			enabled = "no"
		}
		fmt.Printf("  %-32s %-10s %-8s %s\n", truncate(r.Name, 32), r.Severity, enabled, source)
	}
	fmt.Printf("\n  %d rule(s)\n\n", len(rules))
	return 0
}

func cmdRulesExport(ctx context.Context, app *App) int {
	rules, err := app.Svc.ListRules(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	out := rulesFile{Rules: make([]ruleYAML, 0, len(rules))}
	for _, r := range rules {
		out.Rules = append(out.Rules, ruleYAML{
			Name: r.Name, Analyzer: r.Analyzer, Severity: string(r.Severity),
			Message: r.Message, Advice: r.Advice, Patterns: r.Patterns,
			Paths: r.Paths, Exclude: r.Exclude, Enabled: &r.Enabled, Builtin: r.Builtin,
			RequireLoop: r.RequireLoop, ForbidInLoop: r.ForbidInLoop,
		})
	}
	enc := yaml.NewEncoder(os.Stdout)
	enc.SetIndent(2)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintf(os.Stderr, "encode rules: %v\n", err)
		return 1
	}
	if err := enc.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "close encoder: %v\n", err)
		return 1
	}
	return 0
}

func cmdRulesCheck(ctx context.Context, app *App) int {
	rules, err := app.Svc.ListRules(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	bad := 0
	for _, r := range rules {
		if _, err := app.Svc.ValidateRule(r); err != nil {
			fmt.Printf("  INVALID  %s: %v\n", r.Name, err)
			bad++
		}
	}
	if bad == 0 {
		fmt.Printf("  All %d rule(s) compile cleanly.\n", len(rules))
		return 0
	}
	fmt.Printf("\n  %d invalid rule(s)\n", bad)
	return 1
}

const rulesUsage = `Usage: fizzra rules <subcommand>

Subcommands:
  list      List every rule with severity and state (default)
  export    Print the rule set as YAML for fizzra.yaml
  check     Validate that every rule pattern compiles

Examples:
  fizzra rules list
  fizzra rules export > fizzra-rules.yaml
  fizzra rules check`

// ruleYAML 是导出的形状，与 config.RuleConfig 一致
type ruleYAML struct {
	Name     string   `yaml:"name"`
	Analyzer string   `yaml:"analyzer,omitempty"`
	Severity string   `yaml:"severity"`
	Message  string   `yaml:"message,omitempty"`
	Advice   string   `yaml:"advice,omitempty"`
	Patterns []string `yaml:"patterns"`
	Paths    []string `yaml:"paths,omitempty"`
	Exclude  []string `yaml:"exclude,omitempty"`
	Enabled  *bool    `yaml:"enabled,omitempty"`
	Builtin  bool     `yaml:"builtin,omitempty"`
	// 漏导出这两个会让 export → import 的往返丢掉循环作用域限定，规则从此在
	// 循环内外都触发
	RequireLoop  bool `yaml:"requireLoop,omitempty"`
	ForbidInLoop bool `yaml:"forbidInLoop,omitempty"`
}

type rulesFile struct {
	Rules []ruleYAML `yaml:"rules"`
}

// ---------------------------------------------------------------------------
// 辅助函数
// ---------------------------------------------------------------------------

func hasHelp(args []string) bool {
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "help" {
			return true
		}
	}
	return false
}

// shortHash 从路径推导出一个短的稳定后缀，用于区分自动注册的项目
func shortHash(s string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.ToSlash(s))))
	return hex.EncodeToString(sum[:])[:6]
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// wrapText 按宽度折行，续行带缩进
func wrapText(s string, width int, indent string) string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	var b strings.Builder
	lineLen := 0
	for i, w := range words {
		if i > 0 {
			if lineLen+1+len(w) > width {
				b.WriteString("\n")
				b.WriteString(indent)
				lineLen = 0
			} else {
				b.WriteString(" ")
				lineLen++
			}
		}
		b.WriteString(w)
		lineLen += len(w)
	}
	return b.String()
}
