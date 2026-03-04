package redis

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// isRedisAvailable 检查 Redis 是否在指定地址可达。
func isRedisAvailable(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// TestNew_NilConfig 测试 nil 配置应返回错误。
func TestNew_NilConfig(t *testing.T) {
	_, err := New(nil)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNew_InvalidAddr 测试连接不可达地址应返回错误。
func TestNew_InvalidAddr(t *testing.T) {
	cfg := &config.RedisConfig{
		Addr:     "localhost:59999", // 不太可能被占用的端口
		Password: "",
		DB:       0,
		PoolSize: 1,
	}
	_, err := New(cfg)
	if err == nil {
		t.Fatal("期望连接失败返回错误，实际返回 nil")
	}
}

// TestNew_Integration 集成测试：连接真实的本地 Redis。
// 如果 Redis 不可用则跳过。
func TestNew_Integration(t *testing.T) {
	addr := "localhost:6379"
	if !isRedisAvailable(addr) {
		t.Skipf("Redis 在 %s 不可用，跳过集成测试", addr)
	}

	cfg := &config.RedisConfig{
		Addr:     addr,
		Password: "koyanagi",
		DB:       0,
		PoolSize: 5,
	}

	rdb, err := New(cfg)
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}
	defer rdb.Close()

	// 验证 Client() 返回非 nil
	if rdb.Client() == nil {
		t.Fatal("Client() 返回 nil")
	}

	// 验证 Ping 正常
	ctx := context.Background()
	if err := rdb.Ping(ctx); err != nil {
		t.Fatalf("Ping 失败: %v", err)
	}

	// 基本的 Set/Get 操作验证
	key := "kaho_test_pkg_redis"
	val := "hello_kaho"
	if err := rdb.Client().Set(ctx, key, val, 10*time.Second).Err(); err != nil {
		t.Fatalf("Set 失败: %v", err)
	}

	got, err := rdb.Client().Get(ctx, key).Result()
	if err != nil {
		t.Fatalf("Get 失败: %v", err)
	}
	if got != val {
		t.Errorf("Get = %q, 期望 %q", got, val)
	}

	// 清理
	rdb.Client().Del(ctx, key)
}

// TestClose_Nil 测试关闭空客户端不 panic。
func TestClose_Nil(t *testing.T) {
	r := &Redis{client: nil}
	if err := r.Close(); err != nil {
		t.Errorf("Close 返回错误: %v", err)
	}
}
