// Package redis 提供基于 go-redis/v9 的 Redis 客户端封装。
//
// 设计原则:
//   - 从 config.RedisConfig 一步初始化，零额外配置
//   - 初始化时自动 Ping 验证连通性
//   - 暴露底层 *redis.Client 供业务灵活使用
//   - 提供 Close 方法用于优雅关闭
//
// 使用方式:
//
//	cfg, _ := config.Load[config.GatewayConfig]("configs/gateway.yaml")
//	rdb, err := pkgredis.New(&cfg.Redis)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer rdb.Close()
//
//	// 直接使用 go-redis API
//	rdb.Client().Set(ctx, "key", "value", time.Minute)
package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// defaultPingTimeout Ping 健康检查的默认超时时间。
const defaultPingTimeout = 5 * time.Second

// Redis 封装 go-redis 客户端，提供初始化和生命周期管理。
type Redis struct {
	client *redis.Client
}

// New 根据配置创建 Redis 客户端并执行 Ping 健康检查。
// 如果连接失败或 Ping 超时，返回错误。
func New(cfg *config.RedisConfig) (*Redis, error) {
	if cfg == nil {
		return nil, fmt.Errorf("redis: 配置不能为 nil")
	}

	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
		PoolSize: cfg.PoolSize,
	})

	// Ping 验证连通性
	ctx, cancel := context.WithTimeout(context.Background(), defaultPingTimeout)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		// 关闭已创建的连接避免泄漏
		_ = client.Close()
		return nil, fmt.Errorf("redis: Ping 失败 (addr=%s): %w", cfg.Addr, err)
	}

	return &Redis{client: client}, nil
}

// Client 返回底层的 *redis.Client，供业务代码直接使用 go-redis API。
func (r *Redis) Client() *redis.Client {
	return r.client
}

// Close 关闭 Redis 连接池。
func (r *Redis) Close() error {
	if r.client != nil {
		return r.client.Close()
	}
	return nil
}

// Ping 执行一次健康检查。
func (r *Redis) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}
