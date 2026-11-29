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
)

// LoadPersistedSettings 从 SQLite 的 settings 表恢复用户在系统页保存过的运行配置，
// 覆盖内存中的 cfg.Scan 对应字段，使自定义工具目录、离线模式与分析器选项跨重启保留。
//
// 仅在数据库里确实存在对应键时才覆盖；尚未保存过时保持 fizzra.yaml / 默认值不变。
func LoadPersistedSettings(data store.Data, cfg *config.Config, log *slog.Logger) {
	if data == nil || cfg == nil {
		return
	}
	repo := data.Settings()

	if raw, err := repo.Get(settingKeyToolDirs); err == nil {
		var dirs []string
		if jerr := json.Unmarshal([]byte(raw), &dirs); jerr != nil {
			if log != nil {
				log.Warn("ignore corrupted persisted toolDirs setting", "err", jerr)
			}
		} else {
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
			cfg.Scan.ToolDirs = dirs
		}
	} else if !errors.Is(err, store.ErrNotFound) && log != nil {
		log.Warn("load persisted toolDirs setting failed", "err", err)
	}

	if raw, err := repo.Get(settingKeyOffline); err == nil {
		var offline bool
		if jerr := json.Unmarshal([]byte(raw), &offline); jerr != nil {
			if log != nil {
				log.Warn("ignore corrupted persisted offline setting", "err", jerr)
			}
		} else {
			cfg.Scan.Offline = offline
		}
	} else if !errors.Is(err, store.ErrNotFound) && log != nil {
		log.Warn("load persisted offline setting failed", "err", err)
	}

	if raw, err := repo.Get(settingKeyAnalyzerOptions); err == nil {
		var opts map[string]map[string]string
		if jerr := json.Unmarshal([]byte(raw), &opts); jerr != nil {
			if log != nil {
				log.Warn("ignore corrupted persisted analyzerOptions setting", "err", jerr)
			}
		} else {
			cfg.Scan.AnalyzerOptions = opts
		}
	} else if !errors.Is(err, store.ErrNotFound) && log != nil {
		log.Warn("load persisted analyzerOptions setting failed", "err", err)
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
