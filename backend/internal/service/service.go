// Package service 承载业务逻辑，项目管理、运行分析、评分和报告
//
// api 包的 handler 只做协议适配并委托到这里，HTTP 层因此可以替换成命令行或 gRPC，
// 逻辑也能脱离服务器单独测试
package service

import (
	"errors"
	"log/slog"
	"strings"
	"sync"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/config"
	"github.com/rolingg/fizzra/backend/internal/engine"
	"github.com/rolingg/fizzra/backend/internal/store"
	"github.com/rolingg/fizzra/backend/internal/task"
)

// Version 在构建时通过 -ldflags 写入
var Version = "dev"

// ErrNotFound 在此转出，handler 因此不必导入 store 包就能把它映射成 404
var ErrNotFound = store.ErrNotFound

// ErrConflict 表示唯一性冲突（项目重名或同项目并发扫描）
var ErrConflict = store.ErrConflict

// ErrInvalid 标记调用方输入有误，映射为 HTTP 400
var ErrInvalid = errors.New("invalid input")

// ErrQueueFull 与 ErrQueueClosed 转出队列的容量与关闭错误，handler 据此映射为 HTTP 503
var (
	ErrQueueFull   = task.ErrQueueFull
	ErrQueueClosed = task.ErrQueueClosed
)

// Service 应用的门面
type Service struct {
	Data     store.Data
	Cfg      *config.Config
	Log      *slog.Logger
	Registry *analyzer.Registry
	Avail    *analyzer.Availability

	// Enqueuer 把分析排入队列异步执行
	Enqueuer Enqueuer
	// Engine 同步运行单次分析（命令行和 worker 使用，HTTP 层只调 Enqueuer）
	Engine *engine.Engine

	// settingsMu 串行化系统页的三个写操作：读旧值、写 SQLite、更新内存
	//
	// 只靠 config 内部的锁不够：并发两次 Set 会各自读到同一份旧值，后写的把先写的
	// 覆盖掉，数据库里也会留下对方刚写的那一版
	settingsMu sync.Mutex

	// aiJobsMu 保护按需初始化的后台只读 AI 任务中心
	aiJobsMu sync.Mutex
	aiJobs   *aiJobHub
}

// Enqueuer 把一次分析提交到任务队列
type Enqueuer interface {
	Enqueue(analysisID, projectID string) error
	// Running 报告有多少任务在执行中，供系统接口使用
	Running() int
	// Cancel 中止一次正在执行的分析
	Cancel(analysisID string) bool
}

// ---------------------------------------------------------------------------
// 通用辅助函数
// ---------------------------------------------------------------------------

func pickAnalyzers(requested, projectDefault, global []string) []string {
	switch {
	case len(requested) > 0:
		return requested
	case len(projectDefault) > 0:
		return projectDefault
	default:
		return global
	}
}

func defaultColor(c string) string {
	if strings.TrimSpace(c) == "" {
		return "#3b82f6"
	}
	return c
}

func defaultPaths(paths []string) []string {
	if len(paths) == 0 {
		return []string{"**/*.go"}
	}
	return paths
}
