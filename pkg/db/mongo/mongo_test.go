package mongo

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

// TestNew_EmptyURI 测试空 URI 返回错误。
func TestNew_EmptyURI(t *testing.T) {
	cfg := &config.MongoConfig{URI: "", Database: "test"}
	_, err := New(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNew_EmptyDatabase 测试空 database 返回错误。
func TestNew_EmptyDatabase(t *testing.T) {
	cfg := &config.MongoConfig{URI: "mongodb://localhost:27017", Database: ""}
	_, err := New(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNew_InvalidURI 测试无法连接的 URI 返回错误。
func TestNew_InvalidURI(t *testing.T) {
	cfg := &config.MongoConfig{
		URI:      "mongodb://localhost:59999/test?serverSelectionTimeoutMS=1000&connectTimeoutMS=1000",
		Database: "test",
	}
	_, err := New(cfg)
	if err == nil {
		t.Fatal("期望连接失败返回错误，实际返回 nil")
	}
}

// TestNew_Integration 集成测试：连接真实 MongoDB。
// 如果 MongoDB 不可用则跳过。
func TestNew_Integration(t *testing.T) {
	cfg := &config.MongoConfig{
		URI:      "mongodb://KAHO:koyanagi@localhost:27017/kaho_stream?authSource=admin&serverSelectionTimeoutMS=3000",
		Database: "kaho_stream",
	}
	mgo, err := New(cfg)
	if err != nil {
		t.Skipf("MongoDB 不可用，跳过集成测试: %v", err)
	}
	defer mgo.Close()

	if mgo.Client() == nil {
		t.Fatal("Client() 返回 nil")
	}
	if mgo.Database() == nil {
		t.Fatal("Database() 返回 nil")
	}
	if mgo.Collection("danmakus") == nil {
		t.Fatal("Collection() 返回 nil")
	}

	// 验证 Ping
	if err := mgo.Ping(t.Context()); err != nil {
		t.Fatalf("Ping 失败: %v", err)
	}
}
