package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/rolingg/fizzra/backend/internal/model"
)

// AIActiveJob 描述某个正在后台运行中的只读 AI 生成任务快照，供前端切换模式或刷新页面后无缝续传
type AIActiveJob struct {
	Running   bool      `json:"running"`
	Buffer    string    `json:"buffer"`
	StartedAt time.Time `json:"startedAt"`
}

type aiJobSubscriber struct {
	ch chan string
}

type aiJob struct {
	key       string
	startedAt time.Time
	cancel    context.CancelFunc

	mu     sync.Mutex
	buf    strings.Builder
	subs   map[*aiJobSubscriber]struct{}
	done   chan struct{}
	result *model.AIInsight
	err    error
}

// aiJobHub 管理后台异步只读 AI 生成任务，确保浏览器切模式、切标签或断连不会中止已发起的生成并自动落盘
type aiJobHub struct {
	mu   sync.Mutex
	jobs map[string]*aiJob
}

func newAIJobHub() *aiJobHub {
	return &aiJobHub{jobs: make(map[string]*aiJob)}
}

func (s *Service) aiJobHub() *aiJobHub {
	s.aiJobsMu.Lock()
	defer s.aiJobsMu.Unlock()
	if s.aiJobs == nil {
		s.aiJobs = newAIJobHub()
	}
	return s.aiJobs
}

func analysisAIJobKey(analysisID, kind string) string {
	return "analysis:" + analysisID + ":" + kind
}

func issueAIJobKey(issueID string) string {
	return "issue:" + issueID
}

// Snapshot 返回指定键当前仍在后台执行的任务快照，空闲时返回 nil
func (h *aiJobHub) Snapshot(key string) *AIActiveJob {
	h.mu.Lock()
	job := h.jobs[key]
	h.mu.Unlock()
	if job == nil {
		return nil
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	select {
	case <-job.done:
		return nil
	default:
	}
	return &AIActiveJob{
		Running:   true,
		Buffer:    job.buf.String(),
		StartedAt: job.startedAt,
	}
}

// Cancel 显式中止指定键的后台 AI 生成任务（仅由用户点击「停止」按钮触发）
func (h *aiJobHub) Cancel(key string) bool {
	h.mu.Lock()
	job := h.jobs[key]
	h.mu.Unlock()
	if job == nil {
		return false
	}
	job.cancel()
	return true
}

// StartOrAttach 启动后台 AI 任务（若同键任务已在运行则直接附着续传），断连仅解绑当前订阅者而不中止后台任务
func (h *aiJobHub) StartOrAttach(
	ctx context.Context,
	key string,
	attachOnly bool,
	run func(jobCtx context.Context, emit func(string)) (*model.AIInsight, error),
	onDelta func(string) error,
) (*model.AIInsight, error) {
	job, sub, initial := h.acquireJob(ctx, key, attachOnly, run)
	if job == nil {
		return nil, nil
	}
	defer job.unsubscribe(sub)

	if initial != "" && onDelta != nil {
		if err := onDelta(initial); err != nil {
			return nil, err
		}
	}
	return job.follow(ctx, sub, onDelta)
}

func (h *aiJobHub) acquireJob(
	ctx context.Context,
	key string,
	attachOnly bool,
	run func(jobCtx context.Context, emit func(string)) (*model.AIInsight, error),
) (*aiJob, *aiJobSubscriber, string) {
	h.mu.Lock()
	if existing, ok := h.jobs[key]; ok {
		sub, initial := existing.subscribe()
		h.mu.Unlock()
		return existing, sub, initial
	}
	if attachOnly {
		h.mu.Unlock()
		return nil, nil, ""
	}

	// 从请求上下文剥离断连取消信号，让模型调用与结果落盘独立在后台完成
	jobCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	job := &aiJob{
		key:       key,
		startedAt: time.Now(),
		cancel:    cancel,
		subs:      make(map[*aiJobSubscriber]struct{}),
		done:      make(chan struct{}),
	}
	sub, _ := job.subscribe()
	h.jobs[key] = job
	h.mu.Unlock()

	go h.runJob(jobCtx, job, run)
	return job, sub, ""
}

func (h *aiJobHub) runJob(
	jobCtx context.Context,
	job *aiJob,
	run func(jobCtx context.Context, emit func(string)) (*model.AIInsight, error),
) {
	defer job.cancel()
	res, err := run(jobCtx, job.broadcast)

	job.mu.Lock()
	job.result = res
	job.err = err
	close(job.done)
	job.mu.Unlock()

	h.mu.Lock()
	if h.jobs[job.key] == job {
		delete(h.jobs, job.key)
	}
	h.mu.Unlock()
}

func (j *aiJob) subscribe() (*aiJobSubscriber, string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	sub := &aiJobSubscriber{ch: make(chan string, 128)}
	j.subs[sub] = struct{}{}
	return sub, j.buf.String()
}

func (j *aiJob) unsubscribe(sub *aiJobSubscriber) {
	j.mu.Lock()
	delete(j.subs, sub)
	j.mu.Unlock()
}

func (j *aiJob) broadcast(delta string) {
	if delta == "" {
		return
	}
	j.mu.Lock()
	j.buf.WriteString(delta)
	for sub := range j.subs {
		select {
		case sub.ch <- delta:
		default:
			// 慢客户端丢弃单帧而不阻塞后台生成与落盘
		}
	}
	j.mu.Unlock()
}

func (j *aiJob) follow(ctx context.Context, sub *aiJobSubscriber, onDelta func(string) error) (*model.AIInsight, error) {
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case delta := <-sub.ch:
			if onDelta != nil {
				if err := onDelta(delta); err != nil {
					return nil, err
				}
			}
		case <-j.done:
			// 排空已缓冲在通道中的尾部增量后再返回最终落盘记录
			for {
				select {
				case delta := <-sub.ch:
					if onDelta != nil {
						if err := onDelta(delta); err != nil {
							return nil, err
						}
					}
				default:
					return j.result, j.err
				}
			}
		}
	}
}
