package model

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	moptions "go.mongodb.org/mongo-driver/v2/mongo/options"
	"gorm.io/gorm"
)

// AutoMigrateMySQL 使用 GORM AutoMigrate 迁移所有 MySQL 模型。
// 开发阶段使用，生产环境应使用 golang-migrate 等版本化工具。
func AutoMigrateMySQL(db *gorm.DB) error {
	slog.Info("migrate: 开始 MySQL 自动迁移...")

	if err := db.AutoMigrate(
		&User{},
		&Video{},
		&Resource{},
		&UserBlockWord{},
		&Achievement{},
	); err != nil {
		return fmt.Errorf("migrate: MySQL AutoMigrate 失败: %w", err)
	}

	slog.Info("migrate: MySQL 自动迁移完成")
	return nil
}

// EnsureMongoIndexes 确保 MongoDB danmakus 集合的索引存在。
// 使用 CreateMany 的幂等特性，索引已存在时不会报错。
func EnsureMongoIndexes(ctx context.Context, db *mongo.Database) error {
	slog.Info("migrate: 开始创建 MongoDB 索引...")

	coll := db.Collection(DanmakuCollection)

	indexes := []mongo.IndexModel{
		{
			// 主查询索引: 按视频 ID + 播放时间范围查询弹幕
			Keys: bson.D{
				{Key: "v_id", Value: 1},
				{Key: "p_time", Value: 1},
			},
			Options: moptions.Index().SetName("idx_video_playtime"),
		},
		{
			// 用户维度查询: 查看某用户发送的弹幕历史
			Keys: bson.D{
				{Key: "u_id", Value: 1},
				{Key: "created_at", Value: -1},
			},
			Options: moptions.Index().SetName("idx_user_created"),
		},
		{
			// TTL 索引: 90 天后自动清理过期弹幕
			Keys: bson.D{
				{Key: "created_at", Value: 1},
			},
			Options: moptions.Index().
				SetName("idx_ttl_cleanup").
				SetExpireAfterSeconds(7776000), // 90 天
		},
		{
			// 状态过滤: 查询时排除被屏蔽的弹幕
			Keys: bson.D{
				{Key: "v_id", Value: 1},
				{Key: "status", Value: 1},
				{Key: "p_time", Value: 1},
			},
			Options: moptions.Index().SetName("idx_video_status_playtime"),
		},
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	names, err := coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("migrate: MongoDB 创建索引失败: %w", err)
	}

	slog.Info("migrate: MongoDB 索引创建完成",
		slog.Any("indexes", names),
	)

	return nil
}
