package mysql

import (
	"testing"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// TestNew_NilConfig 测试 nil 配置返回错误。
func TestNew_NilConfig(t *testing.T) {
	_, err := New(nil)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNew_EmptyDSN 测试空 DSN 返回错误。
func TestNew_EmptyDSN(t *testing.T) {
	cfg := &config.MySQLConfig{DSN: ""}
	_, err := New(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNew_InvalidDSN 测试无效 DSN 返回错误。
func TestNew_InvalidDSN(t *testing.T) {
	cfg := &config.MySQLConfig{
		DSN: "invalid:invalid@tcp(localhost:59999)/nonexistent?timeout=1s",
	}
	_, err := New(cfg)
	if err == nil {
		t.Fatal("期望连接失败返回错误，实际返回 nil")
	}
}

// TestNew_Integration 集成测试：连接真实 MySQL。
// 如果 MySQL 不可用则跳过。
func TestNew_Integration(t *testing.T) {
	cfg := &config.MySQLConfig{
		DSN:                "KAHO:koyanagi@tcp(localhost:3306)/kaho_stream?charset=utf8mb4&parseTime=True&loc=Local&timeout=3s",
		MaxOpenConns:       10,
		MaxIdleConns:       5,
		ConnMaxLifetimeSec: 300,
	}
	db, err := New(cfg)
	if err != nil {
		t.Skipf("MySQL 不可用，跳过集成测试: %v", err)
	}
	defer db.Close()

	if db.DB() == nil {
		t.Fatal("DB() 返回 nil")
	}

	// 验证 Ping
	if err := db.Ping(t.Context()); err != nil {
		t.Fatalf("Ping 失败: %v", err)
	}
}
