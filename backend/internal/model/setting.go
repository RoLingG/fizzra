package model

import "time"

// Setting 存储持久化在 SQLite 中的服务端系统配置键值（JSON 编码）
//
// 用于保存用户在系统页修改的全局设置（自定义工具目录、离线模式、分析器检查组），
// 使配置在服务重启后仍然保留，同时不改写用户手写的 fizzra.yaml。
type Setting struct {
	Key       string    `json:"key" gorm:"primaryKey;size:128"`
	Value     string    `json:"value" gorm:"type:text"`
	UpdatedAt time.Time `json:"updatedAt"`
}
