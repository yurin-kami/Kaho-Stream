package model

import "time"

// Resource 静态资源元数据表模型，对应 MySQL resources 表。
// 统一管理 GitHub 图床和 OSS 上的所有资源。
type Resource struct {
	ID          string    `gorm:"column:id;type:varchar(32);primaryKey;comment:资源唯一 ID (res_xxx)" json:"id"`
	OwnerID     uint64    `gorm:"column:owner_id;type:bigint unsigned;not null;index:idx_resources_owner_id;comment:上传者用户 ID" json:"owner_id"`
	Storage     string    `gorm:"column:storage;type:varchar(16);not null;comment:存储后端: github / oss" json:"storage"`
	Type        string    `gorm:"column:type;type:varchar(32);not null;comment:资源类型: avatar / cover / emoji / video / attachment" json:"type"`
	Filename    string    `gorm:"column:filename;type:varchar(256);not null;comment:原始文件名" json:"filename"`
	ObjectKey   string    `gorm:"column:object_key;type:varchar(512);not null;comment:存储路径" json:"object_key"`
	URL         string    `gorm:"column:url;type:varchar(1024);not null;comment:访问 URL" json:"url"`
	ContentType string    `gorm:"column:content_type;type:varchar(64);not null;comment:MIME 类型" json:"content_type"`
	Size        uint64    `gorm:"column:size;type:bigint unsigned;not null;default:0;comment:文件大小（字节）" json:"size"`
	SHA         *string   `gorm:"column:sha;type:varchar(64);comment:GitHub 文件 SHA" json:"sha"`
	Status      int8      `gorm:"column:status;type:tinyint;not null;default:1;comment:1:正常, 0:已删除, 2:上传中" json:"status"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName 指定表名。
func (Resource) TableName() string { return "resources" }

// 资源存储后端常量。
const (
	StorageGitHub = "github"
	StorageOSS    = "oss"
)

// 资源类型常量。
const (
	ResourceTypeAvatar     = "avatar"
	ResourceTypeCover      = "cover"
	ResourceTypeEmoji      = "emoji"
	ResourceTypeVideo      = "video"
	ResourceTypeAttachment = "attachment"
)

// 资源状态常量。
const (
	ResourceStatusNormal    int8 = 1
	ResourceStatusDeleted   int8 = 0
	ResourceStatusUploading int8 = 2
)
