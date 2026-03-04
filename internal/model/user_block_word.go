package model

import "time"

// UserBlockWord 用户自定义屏蔽词模型,对应 MySQL user_block_words 表。
type UserBlockWord struct {
	ID        uint64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	UserID    uint64    `gorm:"column:user_id;type:bigint unsigned;not null;index:idx_ubw_user_id" json:"user_id"`
	Keyword   string    `gorm:"column:keyword;type:varchar(128);not null;comment:屏蔽关键词" json:"keyword"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
}

// TableName 指定表名。
func (UserBlockWord) TableName() string { return "user_block_words" }
