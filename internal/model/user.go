package model

import "time"

// User 用户表模型,对应 MySQL users 表。
type User struct {
	ID        uint64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Username  string    `gorm:"column:username;type:varchar(64);not null;uniqueIndex:uk_username" json:"username"`
	Email     string    `gorm:"column:email;type:varchar(128);not null;uniqueIndex:uk_email" json:"email"`
	Password  string    `gorm:"column:password;type:varchar(256);not null;comment:加密后的密码" json:"-"`
	AvatarID  *string   `gorm:"column:avatar_id;type:varchar(32);comment:头像资源 ID,关联 resources 表" json:"avatar_id"`
	Level     uint      `gorm:"column:level;type:int unsigned;not null;default:1;comment:用户等级" json:"level"`
	Exp       uint64    `gorm:"column:exp;type:bigint unsigned;not null;default:0;comment:经验值" json:"exp"`
	Status    int8      `gorm:"column:status;type:tinyint;not null;default:1;comment:1:正常, 0:封禁" json:"status"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName 指定表名。
func (User) TableName() string { return "users" }
