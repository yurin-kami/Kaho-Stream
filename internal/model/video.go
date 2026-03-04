package model

import "time"

// Video 视频表模型,对应 MySQL videos 表。
// 主键为 VARCHAR(32),不使用自增。
type Video struct {
	ID           string    `gorm:"column:id;type:varchar(32);primaryKey" json:"id"`
	Title        string    `gorm:"column:title;type:varchar(256);not null" json:"title"`
	Description  *string   `gorm:"column:description;type:text" json:"description"`
	Duration     uint      `gorm:"column:duration;type:int unsigned;not null;default:0;comment:时长（秒）" json:"duration"`
	DanmakuCount uint64    `gorm:"column:danmaku_count;type:bigint unsigned;not null;default:0;comment:弹幕总数" json:"danmaku_count"`
	CoverID      *string   `gorm:"column:cover_id;type:varchar(32);comment:封面资源 ID,关联 resources 表" json:"cover_id"`
	VideoID      *string   `gorm:"column:video_id;type:varchar(32);comment:视频文件资源 ID,关联 resources 表" json:"video_id"`
	OwnerID      uint64    `gorm:"column:owner_id;type:bigint unsigned;not null;index:idx_videos_owner_id;comment:上传者用户 ID" json:"owner_id"`
	Status       int8      `gorm:"column:status;type:tinyint;not null;default:1;comment:1:正常, 0:下架" json:"status"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime;index:idx_created_at" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName 指定表名。
func (Video) TableName() string { return "videos" }
