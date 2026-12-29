// Package task 提供在后台运行分析的异步任务队列
//
// 目标是有 Asynq 的语义而不依赖 Redis：一个有界的 worker 池，加上
// Enqueue / Running 这组小接口。日后换成 Asynq 只需改这一个文件
package task

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/store"
)

// Runner 执行一次分析，由 service 层满足
type Runner interface {
	RunAnalysis(ctx context.Context, analysisID string) error
}

// task 队列里的一条任务
//
// 带上 ProjectID 是为了在入队时拒绝同一项目的第二个扫描：
// 两次并发扫描会各写一套问题记录，界面只显示其中一次，用户看不到另一份
type task struct {
	AnalysisID string
	ProjectID  string
}

// Queue  API 层使用的队列契约
type Queue interface {
	// Enqueue 把一次分析排入执行队列，同一项目已有任务时返回 ErrProjectBusy
	Enqueue(analysisID, projectID string) error
	// Running 报告有多少任务在等待或执行中
	Running() int
	// Start 开始处理并立即返回
	Start(ctx context.Context)
	// Stop 中止执行中的任务，未完成的分析标成失败
	Stop(ctx context.Context) error
	// Cancel 中止一次正在进行的分析，返回该分析是否在执行中
	Cancel(analysisID string) bool
}

// MemoryQueue 进程内的有界 worker 池
//
// 任务放在带缓冲的 channel 里。缓冲满时 Enqueue 短暂阻塞后返回失败，接口据此回
// 503 把背压传出去，而不是静默丢任务
type MemoryQueue struct {
	cfg      Config
	log      *slog.Logger
	runner   Runner
	data     store.Data
	tasks    chan task
	running  atomic.Int64
	enqueued atomic.Int64
	done     atomic.Int64
	failed   atomic.Int64

	startOnce sync.Once
	stopOnce  sync.Once
	wg        sync.WaitGroup
	stopCh    chan struct{}
	// stopRun 停止时取消 worker 的运行 ctx，正在跑的分析随之退出
	stopRun context.CancelFunc

	// mu 保护 cancels 与 active，用户取消、入队与 worker 完成可能同时发生
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	// active 记录每个项目正在排队或执行的分析，用于拒绝重复扫描
	active map[string]string
}

// TerminalEvent 描述队列绕过正常执行路径直接将分析置为终态时的通知
//
// 由装配层桥接到事件总线，避免 panic 或停机中止后前端界面一直停留在扫描中
type TerminalEvent struct {
	AnalysisID string
	ProjectID  string
	Status     string
}

// Config 用于调整队列
type Config struct {
	// Workers 并发执行的分析数
	Workers int
	// BufferSize 允许排队的待处理分析数
	BufferSize int
	// EnqueueTimeout 限制 Enqueue 等待空位的时长
	EnqueueTimeout time.Duration
	// ClearOrphansOnStart 启动时把上一个进程遗留的 pending/running 标成失败
	ClearOrphansOnStart bool
	// OnTerminal 在队列直接把分析落库为终态后触发，允许为 nil
	OnTerminal func(TerminalEvent)
}

// defaultQueueWorkers 按宿主机核数保守决定后台同时扫描的项目数
// 弱机与双核 CI 串行扫 1 个项目，常规与高核机至多同时扫 2 个项目，避免多项目与重型分析器叠加导致 OOM
func defaultQueueWorkers() int {
	if runtime.NumCPU() <= 4 {
		return 1
	}
	return 2
}

// DefaultConfig 返回适合单台开发机规模的配置
func DefaultConfig() Config {
	return Config{
		Workers:             defaultQueueWorkers(),
		BufferSize:          32,
		EnqueueTimeout:      2 * time.Second,
		ClearOrphansOnStart: true,
	}
}

// NewMemoryQueue 构建队列
func NewMemoryQueue(cfg Config, runner Runner, data store.Data, log *slog.Logger) *MemoryQueue {
	if cfg.Workers < 1 {
		cfg.Workers = 1
	}
	if cfg.BufferSize < 1 {
		cfg.BufferSize = 16
	}
	return &MemoryQueue{
		cfg:     cfg,
		log:     log,
		runner:  runner,
		data:    data,
		tasks:   make(chan task, cfg.BufferSize),
		stopCh:  make(chan struct{}),
		cancels: map[string]context.CancelFunc{},
		active:  map[string]string{},
	}
}

// Start 启动 worker 池，并清理上一个进程遗留的未完成分析
func (q *MemoryQueue) Start(ctx context.Context) {
	q.startOnce.Do(func() {
		if q.cfg.ClearOrphansOnStart {
			q.clearOrphans()
		}

		q.log.Info("task queue started", "workers", q.cfg.Workers, "buffer", q.cfg.BufferSize)

		// worker 跑在派生出来的 ctx 上，Stop 取消它就能中断正在执行的分析。
		// 直接用调用方的 ctx 做不到这一点
		runCtx, cancel := context.WithCancel(ctx)
		q.stopRun = cancel

		for i := 0; i < q.cfg.Workers; i++ {
			q.wg.Add(1)
			go q.worker(runCtx, i)
		}
	})
}

// ErrProjectBusy 同一项目已有扫描在排队或执行
var ErrProjectBusy = errors.New("a scan is already running for this project")

// ErrQueueFull 任务队列缓冲已满且等待超时
var ErrQueueFull = errors.New("task queue is full")

// ErrQueueClosed 任务队列正在关闭，不再接收新任务
var ErrQueueClosed = errors.New("task queue is shutting down")

// Enqueue 提交一个分析
//
// 同一项目只允许一个任务在队列里：两次并发扫描各写一套问题记录，
// 界面只显示其中一次，另一份结果用户看不到也没法取消
func (q *MemoryQueue) Enqueue(analysisID, projectID string) error {
	select {
	case <-q.stopCh:
		return ErrQueueClosed
	default:
	}

	q.mu.Lock()
	if existing, ok := q.active[projectID]; ok {
		q.mu.Unlock()
		return fmt.Errorf("%w (analysis %s)", ErrProjectBusy, existing)
	}
	q.active[projectID] = analysisID
	q.mu.Unlock()

	// 入队失败要撤回占位，否则这个项目再也提交不了任务
	release := func() {
		q.mu.Lock()
		delete(q.active, projectID)
		q.mu.Unlock()
	}

	select {
	case q.tasks <- task{AnalysisID: analysisID, ProjectID: projectID}:
		q.enqueued.Add(1)
		q.log.Debug("task enqueued", "analysis", analysisID, "project", projectID, "depth", len(q.tasks))
		return nil
	case <-time.After(q.cfg.EnqueueTimeout):
		release()
		return fmt.Errorf("%w (%d pending); wait for running analyses to finish", ErrQueueFull, len(q.tasks))
	case <-q.stopCh:
		release()
		return ErrQueueClosed
	}
}

// Running 报告等待中加执行中的任务数
func (q *MemoryQueue) Running() int {
	return len(q.tasks) + int(q.running.Load())
}

// Stats 描述队列活动，供系统接口使用
type Stats struct {
	Pending  int    `json:"pending"`
	Active   int    `json:"active"`
	Enqueued uint64 `json:"enqueued"`
	Done     uint64 `json:"done"`
	Failed   uint64 `json:"failed"`
}

// Stats 返回队列计数器的一份快照
func (q *MemoryQueue) Stats() Stats {
	return Stats{
		Pending:  len(q.tasks),
		Active:   int(q.running.Load()),
		Enqueued: uint64(q.enqueued.Load()),
		Done:     uint64(q.done.Load()),
		Failed:   uint64(q.failed.Load()),
	}
}

// Stop 停止 worker 并清理未完成的分析
//
// ctx 决定等多久，退不出来的分析标成失败而不是留在 pending，后者在界面上
// 等于「扫描中」，详情页会一直轮询
func (q *MemoryQueue) Stop(ctx context.Context) error {
	var err error
	q.stopOnce.Do(func() {
		close(q.stopCh)
		// 先取消运行 ctx，正在跑的分析立刻收到 Done 并退出
		if q.stopRun != nil {
			q.stopRun()
		}
		pending := len(q.tasks)
		q.log.Info("task queue stopping", "pending", pending)

		finished := make(chan struct{})
		go func() {
			q.wg.Wait()
			close(finished)
		}()

		select {
		case <-finished:
			q.log.Info("task queue stopped cleanly")
		case <-ctx.Done():
			err = fmt.Errorf("task queue did not stop within the shutdown timeout")
			q.log.Warn("task queue shutdown timed out; in-flight analyses are abandoned")
		}

		// 队列里的任务不会再跑，标成失败
		q.abandonQueued()

		q.annotateInterrupted()
	})
	return err
}

// abandonQueued 把队列里还没开始的任务标成失败
//
// 不标回 pending，那在界面上等于「扫描中」，详情页会等一个永远不会开始的扫描
func (q *MemoryQueue) abandonQueued() {
	var stranded []task
	for drained := false; !drained; {
		select {
		case t := <-q.tasks:
			stranded = append(stranded, t)
		default:
			drained = true
		}
	}
	if len(stranded) == 0 {
		return
	}

	for _, t := range stranded {
		analysis, err := q.data.Analyses().Get(t.AnalysisID)
		if err != nil {
			q.log.Warn("cannot mark queued analysis as abandoned", "analysis", t.AnalysisID, "err", err)
			continue
		}
		// 排空与写入之间跑完的分析是 success，不能改回失败
		if analysis.Status != model.StatusPending && analysis.Status != model.StatusRunning &&
			analysis.Status != model.StatusCanceling {
			continue
		}
		analysis.Status = model.StatusFailed
		analysis.Error = "analysis was abandoned at shutdown; start a new scan to retry"
		now := time.Now()
		analysis.FinishedAt = &now
		if err := q.data.Analyses().Update(analysis); err != nil {
			q.log.Warn("cannot mark queued analysis as abandoned", "analysis", t.AnalysisID, "err", err)
			continue
		}
		q.notifyTerminal(analysis)
	}
	q.log.Info("abandoned queued analyses at shutdown", "count", len(stranded))
}

// worker 消费分析 ID，直到队列停止
// 停止信号只在两次任务之间生效，持有任务时检查会让那次分析跑到一半被抛弃，
// 留下一行没有标注状态的数据，下次启动也无法把它与崩溃区分开
func (q *MemoryQueue) worker(ctx context.Context, id int) {
	defer q.wg.Done()

	for {
		select {
		case <-q.stopCh:
			return
		case t := <-q.tasks:
			q.runOne(ctx, id, t.AnalysisID)

			// 无论成功、失败还是 panic，都要腾出项目占位，否则这个项目再也提交不了
			q.mu.Lock()
			delete(q.active, t.ProjectID)
			q.mu.Unlock()

			// 刚跑完的这一轮结束后再看一次停止信号，避免关掉之后又取下一个
			select {
			case <-q.stopCh:
				return
			default:
			}
		}
	}
}

// runOne 执行单次分析并做 panic 隔离
// 一个坏掉的分析器不能把 worker（进而整个队列）带下去
func (q *MemoryQueue) runOne(ctx context.Context, workerID int, analysisID string) {
	q.running.Add(1)
	defer q.running.Add(-1)

	log := q.log.With("analysis", analysisID, "worker", workerID)
	start := time.Now()

	defer func() {
		if r := recover(); r != nil {
			q.failed.Add(1)
			log.Error("analysis panicked", "panic", fmt.Sprint(r), "duration", time.Since(start))
			q.markFailed(analysisID, fmt.Sprintf("internal panic: %v", r))
		}
	}()

	log.Info("analysis started")

	// 每次运行一个可单独取消的 ctx，用户取消时只中断这一次，不影响 worker
	runCtx, cancel := context.WithCancel(ctx)
	q.mu.Lock()
	q.cancels[analysisID] = cancel
	q.mu.Unlock()
	defer func() {
		cancel()
		q.mu.Lock()
		delete(q.cancels, analysisID)
		q.mu.Unlock()
	}()

	if err := q.runner.RunAnalysis(runCtx, analysisID); err != nil {
		q.failed.Add(1)
		log.Error("analysis failed", "err", err, "duration", time.Since(start).Round(time.Millisecond))
		return
	}

	q.done.Add(1)
	log.Info("analysis finished", "duration", time.Since(start).Round(time.Millisecond))
}

// Cancel 中止一次正在进行的分析
//
// 只对已开始执行的分析有效；排队中的任务会正常跑完，因为它的 ctx 还没建出来。
// 返回 false 表示该分析不在执行中
func (q *MemoryQueue) Cancel(analysisID string) bool {
	q.mu.Lock()
	cancel, ok := q.cancels[analysisID]
	q.mu.Unlock()
	if !ok {
		return false
	}
	cancel()
	return true
}

// markFailed 记录一次崩溃的分析，免得它永远停在 running
func (q *MemoryQueue) markFailed(analysisID, reason string) {
	analysis, err := q.data.Analyses().Get(analysisID)
	if err != nil {
		q.log.Error("cannot mark analysis failed", "analysis", analysisID, "err", err)
		return
	}
	analysis.Status = model.StatusFailed
	analysis.Error = reason
	now := time.Now()
	analysis.FinishedAt = &now
	if err := q.data.Analyses().Update(analysis); err != nil {
		q.log.Error("cannot persist failed analysis", "analysis", analysisID, "err", err)
		return
	}
	q.notifyTerminal(analysis)
}

// annotateInterrupted 把关闭时还没跑完的分析标成失败
//
// 留在 pending 会显示成「扫描中」，用户分不清是真在跑还是已经停了
func (q *MemoryQueue) annotateInterrupted() {
	recent, err := q.data.Analyses().ListRecent(50)
	if err != nil {
		return
	}
	for i := range recent {
		a := recent[i]
		if a.Status != model.StatusPending && a.Status != model.StatusRunning &&
			a.Status != model.StatusCanceling {
			continue
		}
		a.Status = model.StatusFailed
		a.Error = "analysis was interrupted by shutdown; start a new scan to retry"
		now := time.Now()
		a.FinishedAt = &now
		if err := q.data.Analyses().Update(&a); err != nil {
			q.log.Warn("cannot annotate interrupted analysis", "analysis", a.ID, "err", err)
			continue
		}
		q.notifyTerminal(&a)
	}
}

// clearOrphans 把上一个进程遗留的未完成分析标成失败
func (q *MemoryQueue) clearOrphans() {
	recent, err := q.data.Analyses().ListRecent(100)
	if err != nil {
		q.log.Warn("cannot scan for orphaned analyses", "err", err)
		return
	}

	var cleared int
	for i := range recent {
		a := recent[i]
		if a.Status != model.StatusRunning && a.Status != model.StatusPending &&
			a.Status != model.StatusCanceling {
			continue
		}
		a.Status = model.StatusFailed
		a.Error = "analysis was interrupted by an unclean shutdown; start a new scan to retry"
		now := time.Now()
		a.FinishedAt = &now
		if err := q.data.Analyses().Update(&a); err != nil {
			q.log.Warn("cannot clear orphaned analysis", "analysis", a.ID, "err", err)
			continue
		}
		q.notifyTerminal(&a)
		cleared++
	}
	if cleared > 0 {
		q.log.Info("cleared analyses left over from an unclean shutdown", "count", cleared)
	}
}

// notifyTerminal 把队列直接写库的终态同步给订阅方，避免界面一直停在扫描中
func (q *MemoryQueue) notifyTerminal(a *model.Analysis) {
	if q.cfg.OnTerminal == nil || a == nil {
		return
	}
	q.cfg.OnTerminal(TerminalEvent{
		AnalysisID: a.ID,
		ProjectID:  a.ProjectID,
		Status:     string(a.Status),
	})
}
