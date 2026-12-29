package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/rolingg/fizzra/backend/internal/config"
	"github.com/rolingg/fizzra/backend/internal/store"
)

const (
	settingKeyToolDirs        = "scan.tool_dirs"
	settingKeyOffline         = "scan.offline"
	settingKeyAnalyzerOptions = "scan.analyzer_options"
	settingKeyConcurrency     = "scan.concurrency"
)

type persistedConcurrency struct {
	Concurrency      int `json:"concurrency"`
	HeavyConcurrency int `json:"heavyConcurrency"`
}

// LoadPersistedSettings 从 SQLite 的 settings 表恢复系统页保存的运行配置
//
// 覆盖内存中的 cfg.Scan 对应字段，使自定义工具目录、离线模式、并发限制与分析器选项跨重启保留
// 仅在数据库里确实存在对应键时才覆盖，尚未保存过时保持 fizzra.yaml 与默认值不变
func LoadPersistedSettings(data store.Data, cfg *config.Config, log *slog.Logger) {
	if data == nil || cfg == nil {
		return
	}
	repo := data.Settings()
	loadPersistedToolDirs(repo, cfg, log)
	loadPersistedOffline(repo, cfg, log)
	loadPersistedAnalyzerOptions(repo, cfg, log)
	loadPersistedConcurrency(repo, cfg, log)
}

func loadSettingJSON[T any](repo store.SettingRepo, key, label string, log *slog.Logger) (T, bool) {
	var zero T
	raw, err := repo.Get(key)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) && log != nil {
			log.Warn("load persisted "+label+" setting failed", "err", err)
		}
		return zero, false
	}
	var val T
	if err := json.Unmarshal([]byte(raw), &val); err != nil {
		if log != nil {
			log.Warn("ignore corrupted persisted "+label+" setting", "err", err)
		}
		return zero, false
	}
	return val, true
}

func loadPersistedToolDirs(repo store.SettingRepo, cfg *config.Config, log *slog.Logger) {
	dirs, ok := loadSettingJSON[[]string](repo, settingKeyToolDirs, "toolDirs", log)
	if !ok {
		return
	}
	if dirs == nil {
		dirs = []string{}
	}
	for _, d := range dirs {
		if info, serr := os.Stat(d); serr != nil || !info.IsDir() {
			if log != nil {
				log.Warn("persisted tool directory no longer exists on disk", "dir", d)
			}
		}
	}
	cfg.SetToolDirs(dirs)
}

func loadPersistedOffline(repo store.SettingRepo, cfg *config.Config, log *slog.Logger) {
	if offline, ok := loadSettingJSON[bool](repo, settingKeyOffline, "offline", log); ok {
		cfg.SetOffline(offline)
	}
}

func loadPersistedAnalyzerOptions(repo store.SettingRepo, cfg *config.Config, log *slog.Logger) {
	if opts, ok := loadSettingJSON[map[string]map[string]string](repo, settingKeyAnalyzerOptions, "analyzerOptions", log); ok {
		cfg.ReplaceAnalyzerOptions(opts)
	}
}

func loadPersistedConcurrency(repo store.SettingRepo, cfg *config.Config, log *slog.Logger) {
	if val, ok := loadSettingJSON[persistedConcurrency](repo, settingKeyConcurrency, "concurrency", log); ok {
		cfg.SetConcurrency(val.Concurrency, val.HeavyConcurrency)
	}
}

func (s *Service) saveSetting(key string, value any) error {
	if s.Data == nil {
		return nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode setting %s: %w", key, err)
	}
	if err := s.Data.Settings().Set(key, string(encoded)); err != nil {
		return fmt.Errorf("persist setting %s: %w", key, err)
	}
	return nil
}
