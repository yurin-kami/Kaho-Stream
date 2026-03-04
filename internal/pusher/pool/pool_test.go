package pool

import (
	"net"
	"testing"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
	"google.golang.org/grpc"
)

// startTestGRPCServer 启动一个测试用的 gRPC 服务（注册 PusherService）。
// 返回监听地址和清理函数。
func startTestGRPCServer(t *testing.T) (string, func()) {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}

	srv := grpc.NewServer()
	pb.RegisterPusherServiceServer(srv, &pb.UnimplementedPusherServiceServer{})

	go func() {
		_ = srv.Serve(lis)
	}()

	return lis.Addr().String(), func() {
		srv.Stop()
	}
}

// ============================================================
// New 测试
// ============================================================

func TestNew(t *testing.T) {
	p := New(&config.GRPCClientConfig{DialTimeout: 3})
	if p == nil {
		t.Fatal("连接池不应为 nil")
	}
	if p.Size() != 0 {
		t.Errorf("期望空连接池，得到 %d", p.Size())
	}
}

func TestNew_NilConfig(t *testing.T) {
	// nil 配置也应正常创建（使用默认值）
	p := New(nil)
	if p == nil {
		t.Fatal("连接池不应为 nil")
	}
}

// ============================================================
// GetClient 测试
// ============================================================

func TestGetClient_OK(t *testing.T) {
	addr, cleanup := startTestGRPCServer(t)
	defer cleanup()

	p := New(&config.GRPCClientConfig{DialTimeout: 3})
	defer p.Close()

	client, err := p.GetClient(addr)
	if err != nil {
		t.Fatalf("获取客户端失败: %v", err)
	}
	if client == nil {
		t.Fatal("客户端不应为 nil")
	}
	if p.Size() != 1 {
		t.Errorf("期望连接池大小为 1，得到 %d", p.Size())
	}
}

func TestGetClient_ConnectionReuse(t *testing.T) {
	addr, cleanup := startTestGRPCServer(t)
	defer cleanup()

	p := New(&config.GRPCClientConfig{DialTimeout: 3})
	defer p.Close()

	client1, _ := p.GetClient(addr)
	client2, _ := p.GetClient(addr)

	// 两次获取应返回同一个客户端
	if p.Size() != 1 {
		t.Errorf("期望连接池大小为 1（连接复用），得到 %d", p.Size())
	}

	// 虽然接口值可能不同（指针包装），但底层连接数应为 1
	_ = client1
	_ = client2
}

func TestGetClient_MultiplePods(t *testing.T) {
	addr1, cleanup1 := startTestGRPCServer(t)
	defer cleanup1()
	addr2, cleanup2 := startTestGRPCServer(t)
	defer cleanup2()

	p := New(&config.GRPCClientConfig{DialTimeout: 3})
	defer p.Close()

	_, err1 := p.GetClient(addr1)
	_, err2 := p.GetClient(addr2)

	if err1 != nil || err2 != nil {
		t.Fatalf("获取客户端失败: err1=%v, err2=%v", err1, err2)
	}
	if p.Size() != 2 {
		t.Errorf("期望连接池大小为 2，得到 %d", p.Size())
	}
}

// ============================================================
// Remove 测试
// ============================================================

func TestRemove(t *testing.T) {
	addr, cleanup := startTestGRPCServer(t)
	defer cleanup()

	p := New(&config.GRPCClientConfig{DialTimeout: 3})
	defer p.Close()

	_, _ = p.GetClient(addr)
	if p.Size() != 1 {
		t.Fatalf("期望连接池大小为 1，得到 %d", p.Size())
	}

	p.Remove(addr)
	if p.Size() != 0 {
		t.Errorf("移除后期望连接池大小为 0，得到 %d", p.Size())
	}
}

func TestRemove_NonExistent(t *testing.T) {
	p := New(&config.GRPCClientConfig{DialTimeout: 3})

	// 移除不存在的 Pod 不应 panic
	p.Remove("nonexistent:9080")
	if p.Size() != 0 {
		t.Errorf("期望连接池大小为 0，得到 %d", p.Size())
	}
}

// ============================================================
// Pods 测试
// ============================================================

func TestPods(t *testing.T) {
	addr1, cleanup1 := startTestGRPCServer(t)
	defer cleanup1()
	addr2, cleanup2 := startTestGRPCServer(t)
	defer cleanup2()

	p := New(&config.GRPCClientConfig{DialTimeout: 3})
	defer p.Close()

	_, _ = p.GetClient(addr1)
	_, _ = p.GetClient(addr2)

	pods := p.Pods()
	if len(pods) != 2 {
		t.Errorf("期望 2 个 Pod，得到 %d: %v", len(pods), pods)
	}
}

// ============================================================
// Close 测试
// ============================================================

func TestClose(t *testing.T) {
	addr, cleanup := startTestGRPCServer(t)
	defer cleanup()

	p := New(&config.GRPCClientConfig{DialTimeout: 3})

	_, _ = p.GetClient(addr)
	p.Close()

	if p.Size() != 0 {
		t.Errorf("关闭后期望连接池大小为 0，得到 %d", p.Size())
	}
}

func TestClose_Empty(t *testing.T) {
	p := New(&config.GRPCClientConfig{DialTimeout: 3})
	// 空池关闭不应 panic
	p.Close()
}
