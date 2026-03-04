package model

import "time"

// Achievement 用户成就模型，对应 MySQL achievements 表。
type Achievement struct {
	ID         uint64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	UserID     uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index:idx_achievements_user_id" json:"user_id"`
	Type       string    `gorm:"column:type;type:varchar(64);not null;uniqueIndex:uk_user_type;comment:成就类型" json:"type"`
	Name       string    `gorm:"column:name;type:varchar(128);not null;comment:成就名称" json:"name"`
	AchievedAt time.Time `gorm:"column:achieved_at;autoCreateTime" json:"achieved_at"`
}

// TableName 指定表名。
func (Achievement) TableName() string { return "achievements" }
