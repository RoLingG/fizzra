package store

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Options 控制数据库打开行为，让存储层不依赖完整的配置结构
type Options struct {
	DSN   string
	Debug bool
}

// DB 包住 GORM 的句柄，调用方因此依赖我们自己的类型而不是直接依赖 GORM
// 日后更换存储引擎只需改这个包和各个仓储
type DB struct {
	*gorm.DB
	log *slog.Logger
}

// Open 连接配置好的数据库并执行迁移
func Open(opts Options, log *slog.Logger) (*DB, error) {
	dsn := opts.DSN
	if !isURI(dsn) {
		dir := filepath.Dir(dsn)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create database directory %s: %w", dir, err)
		}
	}

	// 调试模式以下把 GORM 自己的日志静音，「record not found」在这里是预期结果
	logLevel := gormlogger.Silent
	if opts.Debug {
		logLevel = gormlogger.Warn
	}

	gdb, err := gorm.Open(sqlite.Open(sqliteDSN(dsn)), &gorm.Config{
		Logger: gormlogger.Default.LogMode(logLevel),
		// 单条语句本身原子，多步写入自己包事务
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if dsn != ":memory:" {
		if err := applySQLitePragmas(gdb); err != nil {
			// 连接池已经建好了，不关就随进程活到最后
			// 调用方拿到错误后不会再用这个 db
			if sqlDB, dbErr := gdb.DB(); dbErr == nil {
				if closeErr := sqlDB.Close(); closeErr != nil && log != nil {
					log.Warn("failed to close database handle after pragma error", "err", closeErr)
				}
			}
			return nil, err
		}
	}

	return &DB{DB: gdb, log: log}, nil
}

// isURI 报告该 DSN 是否由驱动直接解释的完整连接串
//
// 与配置层 config.IsSQLiteURIDSN 保持同口径，存储层不反向引入 config 包
func isURI(dsn string) bool {
	return dsn == ":memory:" || strings.HasPrefix(dsn, "file:")
}

// sqliteDSN 加上我们希望在每条连接上生效的 pragma
func sqliteDSN(dsn string) string {
	if isURI(dsn) {
		return dsn
	}
	// _busy_timeout 避免接口和任务 worker 并发写入时出现 "database is locked"，WAL 通过 PRAGMA 单独设置
	return dsn + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
}

func applySQLitePragmas(db *gorm.DB) error {
	pragmas := []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = NORMAL",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA foreign_keys = ON",
	}
	for _, p := range pragmas {
		if err := db.Exec(p).Error; err != nil {
			return fmt.Errorf("apply %q: %w", p, err)
		}
	}
	return nil
}

// Close 释放底层的连接池
func (d *DB) Close() error {
	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
