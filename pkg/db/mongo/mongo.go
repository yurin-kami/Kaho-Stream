// Package mongo 提供基于 mongo-driver/v2 的 MongoDB 客户端封装。
//
// 设计原则:
//   - 从 config.MongoConfig 一步初始化
//   - 初始化时自动 Ping 验证连通性
//   - 暴露 Database 和 Collection 方法供业务使用
//   - 提供 Close 方法用于优雅关闭
//
// 使用方式:
//
//	cfg, _ := config.Load[config.GatewayConfig]("configs/gateway.yaml")
//	mgo, err := mongo.New(&cfg.MongoDB)
//	defer mgo.Close()
//	coll := mgo.Collection("danmakus")
package mongo

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// defaultPingTimeout Ping 健康检查的默认超时时间。
const defaultPingTimeout = 10 * time.Second

// Mongo 封装 mongo-driver 客户端，提供初始化和生命周期管理。
type Mongo struct {
	client   *mongo.Client
	database *mongo.Database
	dbName   string
}

// New 根据配置创建 MongoDB 客户端并执行 Ping 健康检查。
func New(cfg *config.MongoConfig) (*Mongo, error) {
	if cfg == nil {
		return nil, fmt.Errorf("mongo: 配置不能为 nil")
	}
	if cfg.URI == "" {
		return nil, fmt.Errorf("mongo: URI 不能为空")
	}
	if cfg.Database == "" {
		return nil, fmt.Errorf("mongo: database 不能为空")
	}

	client, err := mongo.Connect(options.Client().ApplyURI(cfg.URI))
	if err != nil {
		return nil, fmt.Errorf("mongo: 连接失败: %w", err)
	}

	// Ping 验证连通性
	ctx, cancel := context.WithTimeout(context.Background(), defaultPingTimeout)
	defer cancel()

	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("mongo: Ping 失败 (uri=%s): %w", cfg.URI, err)
	}

	slog.Info("mongo: 连接已建立",
		slog.String("database", cfg.Database),
	)

	return &Mongo{
		client:   client,
		database: client.Database(cfg.Database),
		dbName:   cfg.Database,
	}, nil
}

// Client 返回底层 *mongo.Client。
func (m *Mongo) Client() *mongo.Client {
	return m.client
}

// Database 返回业务数据库实例。
func (m *Mongo) Database() *mongo.Database {
	return m.database
}

// Collection 返回指定集合。
func (m *Mongo) Collection(name string) *mongo.Collection {
	return m.database.Collection(name)
}

// Close 断开 MongoDB 连接。
func (m *Mongo) Close() error {
	if m.client != nil {
		slog.Info("mongo: 断开连接", slog.String("database", m.dbName))
		return m.client.Disconnect(context.Background())
	}
	return nil
}

// Ping 执行一次健康检查。
func (m *Mongo) Ping(ctx context.Context) error {
	return m.client.Ping(ctx, nil)
}
