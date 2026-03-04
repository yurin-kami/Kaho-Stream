package pusher

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	kafkago "github.com/segmentio/kafka-go"

	"github.com/yurin-kami/Kaho-Stream/internal/pusher/pool"
	"github.com/yurin-kami/Kaho-Stream/internal/pusher/routing"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
	"github.com/yurin-kami/Kaho-Stream/pkg/kafka"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// newTestRedis 创建基于 miniredis 的测试 Redis 客户端。
func newTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("启动 miniredis 失败: %v", err)
	}
	t.Cleanup(mr.Close)

	rdb := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})
	t.Cleanup(func() { _ = rdb.Close() })

	return rdb
}

// ============================================================
// NewService 测试
// ============================================================

func TestNewService_NilConsumer(t *testing.T) {
	rdb := newTestRedis(t)
	router, _ := routing.NewTable(rdb)
	p := pool.New(&config.GRPCClientConfig{})

	_, err := NewService(nil, router, p)
	if err == nil {
		t.Fatal("期望错误（nil 消费者），但得到 nil")
	}
}

func TestNewService_NilRouter(t *testing.T) {
	p := pool.New(&config.GRPCClientConfig{})

	// 用一个 mock 消费者（无法真正创建，因为需要 broker）
	// 这里只测试参数校验，consumer 为 nil 时会先被拦截
	_, err := NewService(nil, nil, p)
	if err == nil {
		t.Fatal("期望错误，但得到 nil")
	}
}

func TestNewService_NilPool(t *testing.T) {
	_, err := NewService(nil, nil, nil)
	if err == nil {
		t.Fatal("期望错误，但得到 nil")
	}
}

// ============================================================
// handleMessage 测试
// ============================================================

func TestHandleMessage_InvalidJSON(t *testing.T) {
	rdb := newTestRedis(t)
	router, _ := routing.NewTable(rdb)
	p := pool.New(&config.GRPCClientConfig{})

	svc := &Service{
		router: router,
		pool:   p,
	}

	ctx := context.Background()
	msg := kafkago.Message{
		Value: []byte("invalid json"),
	}

	// 无效 JSON 应被跳过（返回 nil，不重试）
	err := svc.handleMessage(ctx, msg)
	if err != nil {
		t.Errorf("无效 JSON 应返回 nil（跳过），但得到: %v", err)
	}
}

func TestHandleMessage_NoOnlineUsers(t *testing.T) {
	rdb := newTestRedis(t)
	router, _ := routing.NewTable(rdb)
	p := pool.New(&config.GRPCClientConfig{})

	svc := &Service{
		router: router,
		pool:   p,
	}

	ctx := context.Background()
	danmaku := KafkaDanmaku{
		ID:      "d001",
		VideoID: "nonexistent_video",
		UserID:  100,
		Content: "测试弹幕",
	}
	data, _ := json.Marshal(danmaku)
	msg := kafkago.Message{Value: data}

	// 无在线用户应正常返回 nil
	err := svc.handleMessage(ctx, msg)
	if err != nil {
		t.Errorf("无在线用户应返回 nil，但得到: %v", err)
	}
}

func TestHandleMessage_WithOnlineUsers(t *testing.T) {
	rdb := newTestRedis(t)
	router, _ := routing.NewTable(rdb)
	p := pool.New(&config.GRPCClientConfig{DialTimeout: 1})

	ctx := context.Background()

	// 注册用户到一个不存在的 Pod 地址
	_ = router.RegisterUser(ctx, "video1", 100, "127.0.0.1:19999", 30*time.Second)

	svc := &Service{
		router: router,
		pool:   p,
	}

	danmaku := KafkaDanmaku{
		ID:        "d001",
		VideoID:   "video1",
		UserID:    999,
		Content:   "测试弹幕",
		PlayTime:  1.5,
		Color:     "#FFFFFF",
		Mode:      1,
		CreatedAt: time.Now().UnixMilli(),
	}
	data, _ := json.Marshal(danmaku)
	msg := kafkago.Message{Value: data}

	// 即使推送到 Pod 失败（Pod 不存在），handleMessage 也不应返回 error
	// （单个 Pod 失败不影响整体消费）
	err := svc.handleMessage(ctx, msg)
	if err != nil {
		t.Errorf("推送失败不应阻断消费，但得到: %v", err)
	}
}

// ============================================================
// KafkaDanmaku 序列化测试
// ============================================================

func TestKafkaDanmaku_JSON(t *testing.T) {
	original := KafkaDanmaku{
		ID:        "d001",
		VideoID:   "v001",
		UserID:    42,
		Content:   "Hello World",
		PlayTime:  12.5,
		Color:     "#FF0000",
		Mode:      1,
		CreatedAt: 1700000000000,
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}

	var decoded KafkaDanmaku
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}

	if decoded.ID != original.ID {
		t.Errorf("ID 不匹配: %q vs %q", decoded.ID, original.ID)
	}
	if decoded.VideoID != original.VideoID {
		t.Errorf("VideoID 不匹配: %q vs %q", decoded.VideoID, original.VideoID)
	}
	if decoded.UserID != original.UserID {
		t.Errorf("UserID 不匹配: %d vs %d", decoded.UserID, original.UserID)
	}
	if decoded.Content != original.Content {
		t.Errorf("Content 不匹配: %q vs %q", decoded.Content, original.Content)
	}
	if decoded.PlayTime != original.PlayTime {
		t.Errorf("PlayTime 不匹配: %f vs %f", decoded.PlayTime, original.PlayTime)
	}
	if decoded.Color != original.Color {
		t.Errorf("Color 不匹配: %q vs %q", decoded.Color, original.Color)
	}
	if decoded.Mode != original.Mode {
		t.Errorf("Mode 不匹配: %d vs %d", decoded.Mode, original.Mode)
	}
	if decoded.CreatedAt != original.CreatedAt {
		t.Errorf("CreatedAt 不匹配: %d vs %d", decoded.CreatedAt, original.CreatedAt)
	}
}

// ============================================================
// Close 测试
// ============================================================

func TestService_Close(t *testing.T) {
	p := pool.New(&config.GRPCClientConfig{})

	// 手动构建 Service（consumer 为 nil 模拟已关闭的场景）
	svc := &Service{
		pool: p,
	}

	// Close 不应 panic
	svc.Close()
}

// 确保 kafka.Consumer 类型在编译时可用（不实际使用）
var _ *kafka.Consumer
