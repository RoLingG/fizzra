package engine

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/config"
)

const (
	resourceGroupGoCompile    = "go-compile"
	resourceGroupHeavyRuntime = "heavy-runtime"
	goWarmupTimeout           = 90 * time.Second
)

func resolveHeavyLimit(configured, globalLimit int) int {
	limit := configured
	if limit <= 0 {
		limit = config.DefaultHeavyConcurrency()
	}
	return min(globalLimit, max(limit, 1))
}

// analyzerResourceGroup 返回分析器所属的资源隔离组
// 空字符串表示仅受全局并发上限约束
//
//   - go-compile 对应基于 cmd/go 或 go/packages 的 Go 编译与 SSA 工具，共享 GOCACHE 且各自多核编译
//   - heavy-runtime 对应 JVM、V8 全项目类型图以及 Rust、C++、.NET 整仓编译器，单进程通常占用 500MB 到 1.5GB 内存
//   - 其余轻量或单文件工具不受子组限制，随时填满剩余全局槽位，避免队头阻塞
func analyzerResourceGroup(name string) string {
	switch name {
	case "golangci", "govulncheck", "staticcheck", "deadcode", "gosec", "go-vet":
		return resourceGroupGoCompile
	case "pmd", "spotbugs", "tsc", "knip", "clippy", "clang-tidy", "roslynator":
		return resourceGroupHeavyRuntime
	default:
		return ""
	}
}

func normalizeModKey(modPath string) string {
	if modPath == "" {
		return "."
	}
	return modPath
}

type goWarmupTarget struct {
	modKey string
	dir    string
	runner analyzer.Runner
	log    *slog.Logger
}

// detectGoWarmupTargets 找出本次扫描中挂载了至少两个重型 Go 编译类分析器的 Go 模块
//
// 只跑零个或一个 Go 工具时不需要预热，两个及以上时先由单次 go list -e -export ./... 一次性构建
// 依赖导出缓存，避免多个工具在冷缓存下重复编译同一批传递依赖
func detectGoWarmupTargets(tasks []analyzerTask) []goWarmupTarget {
	counts := make(map[string]int)
	candidates := make(map[string]goWarmupTarget)
	order := make([]string, 0, 2)

	for _, t := range tasks {
		if analyzerResourceGroup(t.analyzer.Name()) != resourceGroupGoCompile {
			continue
		}
		if t.actx == nil || t.actx.Runner == nil || t.actx.Files == nil || !t.actx.Files.Exists("go.mod") {
			continue
		}
		key := normalizeModKey(t.modPath)
		if counts[key] == 0 {
			order = append(order, key)
			candidates[key] = goWarmupTarget{
				modKey: key,
				dir:    t.actx.ProjectPath,
				runner: t.actx.Runner,
				log:    t.actx.Log,
			}
		}
		counts[key]++
	}

	var targets []goWarmupTarget
	for _, key := range order {
		if counts[key] >= 2 {
			targets = append(targets, candidates[key])
		}
	}
	return targets
}

// warmupGoModuleCache 以只读方式预热单个 Go 模块的编译导出缓存，失败不阻断扫描
func warmupGoModuleCache(ctx context.Context, target goWarmupTarget) {
	if _, err := target.runner.LookPath("go"); err != nil {
		return
	}
	warmCtx, cancel := context.WithTimeout(ctx, goWarmupTimeout)
	defer cancel()

	start := time.Now()
	_, err := target.runner.Run(warmCtx, target.dir, "go", "list", "-e", "-export", "./...")
	elapsed := time.Since(start).Round(time.Millisecond)
	if target.log == nil {
		return
	}
	if err != nil {
		target.log.Debug("go build cache warmup skipped", "module", target.modKey, "duration", elapsed, "err", err)
		return
	}
	target.log.Info("go build cache warmed", "module", target.modKey, "duration", elapsed)
}

type taskFinished struct {
	group string
}

// taskScheduler 负责按 LPT 权重、全局并发上限、资源组并发上限及模块预热门控调度分析器任务
type taskScheduler struct {
	ctx           context.Context
	tasks         []analyzerTask
	globalLimit   int
	heavyLimit    int
	pending       []int
	runningGlobal int
	runningGroup  map[string]int
	warming       map[string]bool
	doneCh        chan taskFinished
	warmCh        chan string
	warmSem       chan struct{}
	wg            sync.WaitGroup
	execFn        func(idx int, t analyzerTask)
	cancelFn      func(idx int, t analyzerTask, err error)
}

func newTaskScheduler(
	ctx context.Context,
	tasks []analyzerTask,
	scan config.ScanConfig,
	execFn func(idx int, t analyzerTask),
	cancelFn func(idx int, t analyzerTask, err error),
) *taskScheduler {
	globalLimit := max(scan.Concurrency, 1)
	heavyLimit := resolveHeavyLimit(scan.HeavyConcurrency, globalLimit)
	return &taskScheduler{
		ctx:          ctx,
		tasks:        tasks,
		globalLimit:  globalLimit,
		heavyLimit:   heavyLimit,
		pending:      scheduleOrder(tasks),
		runningGroup: make(map[string]int),
		warming:      make(map[string]bool),
		doneCh:       make(chan taskFinished, len(tasks)),
		warmSem:      make(chan struct{}, heavyLimit),
		execFn:       execFn,
		cancelFn:     cancelFn,
	}
}

func (s *taskScheduler) startWarmups(targets []goWarmupTarget) {
	if len(targets) == 0 {
		return
	}
	s.warmCh = make(chan string, len(targets))
	for _, target := range targets {
		s.warming[target.modKey] = true
		s.wg.Add(1)
		go func(tgt goWarmupTarget) {
			defer s.wg.Done()
			defer func() { s.warmCh <- tgt.modKey }()

			select {
			case s.warmSem <- struct{}{}:
				defer func() { <-s.warmSem }()
			case <-s.ctx.Done():
				return
			}
			warmupGoModuleCache(s.ctx, tgt)
		}(target)
	}
}

func (s *taskScheduler) canDispatch(idx int) bool {
	if s.runningGlobal >= s.globalLimit {
		return false
	}
	t := s.tasks[idx]
	group := analyzerResourceGroup(t.analyzer.Name())
	if group == "" {
		return true
	}
	if s.warming[normalizeModKey(t.modPath)] {
		return false
	}
	return s.runningGroup[group] < s.heavyLimit
}

func (s *taskScheduler) dispatchReady() {
	if s.runningGlobal >= s.globalLimit || len(s.pending) == 0 {
		return
	}
	remaining := s.pending[:0]
	for _, idx := range s.pending {
		if !s.canDispatch(idx) {
			remaining = append(remaining, idx)
			continue
		}
		s.launchTask(idx)
	}
	s.pending = remaining
}

func (s *taskScheduler) launchTask(idx int) {
	t := s.tasks[idx]
	group := analyzerResourceGroup(t.analyzer.Name())
	s.runningGlobal++
	if group != "" {
		s.runningGroup[group]++
	}
	s.wg.Add(1)
	go func(taskIdx int, task analyzerTask, grp string) {
		defer s.wg.Done()
		defer func() { s.doneCh <- taskFinished{group: grp} }()
		s.execFn(taskIdx, task)
	}(idx, t, group)
}

func (s *taskScheduler) cancelPending(err error) {
	for _, idx := range s.pending {
		s.cancelFn(idx, s.tasks[idx], err)
	}
	s.pending = nil
}

func (s *taskScheduler) run(targets []goWarmupTarget) {
	s.startWarmups(targets)
	s.dispatchReady()

	for s.runningGlobal > 0 || len(s.pending) > 0 || len(s.warming) > 0 {
		select {
		case fin := <-s.doneCh:
			s.runningGlobal--
			if fin.group != "" {
				s.runningGroup[fin.group]--
			}
			s.dispatchReady()
		case modKey := <-s.warmCh:
			delete(s.warming, modKey)
			s.dispatchReady()
		case <-s.ctx.Done():
			s.cancelPending(s.ctx.Err())
			s.wg.Wait()
			return
		}
	}
	s.wg.Wait()
}
