package store

import (
	"time"

	"gorm.io/gorm/clause"

	"github.com/rolingg/fizzra/backend/internal/model"
)

// ---------------------------------------------------------------------------
// 系统设置（键值表）
// ---------------------------------------------------------------------------

type settingRepo struct{ db *DB }

func (r *settingRepo) Get(key string) (string, error) {
	var s model.Setting
	if err := r.db.First(&s, "key = ?", key).Error; err != nil {
		return "", translateError(err)
	}
	return s.Value, nil
}

func (r *settingRepo) Set(key, value string) error {
	entry := &model.Setting{
		Key:       key,
		Value:     value,
		UpdatedAt: time.Now(),
	}
	return translateError(r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(entry).Error)
}

func (r *settingRepo) Delete(key string) error {
	return translateError(r.db.Delete(&model.Setting{}, "key = ?", key).Error)
}
