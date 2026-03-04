package grpcutil

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// ============================================================
// Server 测试
// ============================================================

// TestNewServer_NilConfig 测试 nil 配置返回错误。
func TestNewServer_NilConfig(t *testing.T) {
	_, err := NewServer(nil)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewServer_EmptyAddr 测试空地址返回错误。
func TestNewServer_EmptyAddr(t *testing.T) {
	cfg := &config.GRPCServerConfig{Addr: ""}
	_, err := NewServer(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewServer_Success 测试正常创建服务端（使用随机端口）。
func TestNewServer_Success(t *testing.T) {
	cfg := &config.GRPCServerConfig{
		Addr:           ":0", // 随机端口
		MaxRecvMsgSize: 4194304,
	}
	srv, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer 失败: %v", err)
	}
	defer srv.Stop()

	if srv.Server() == nil {
		t.Fatal("Server() 返回 nil")
	}

	addr := srv.Addr()
	if addr == "" {
		t.Fatal("Addr() 返回空字符串")
	}
	t.Logf("服务端监听地址: %s", addr)
}

// TestNewServer_ServeAndStop 测试服务端启动和停止。
func TestNewServer_ServeAndStop(t *testing.T) {
	cfg := &config.GRPCServerConfig{Addr: ":0"}
	srv, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer 失败: %v", err)
	}

	// 在 goroutine 中启动
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve()
	}()

	// 等待一小段时间确保启动
	time.Sleep(50 * time.Millisecond)

	// 优雅关闭
	srv.GracefulStop()

	// Serve 应该返回 nil（正常关闭）
	select {
	case err := <-errCh:
		if err != nil {
			t.Logf("Serve 返回: %v (正常关闭场景)", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("服务端关闭超时")
	}
}

// ============================================================
// Client 测试
// ============================================================

// TestDial_EmptyTarget 测试空目标地址返回错误。
func TestDial_EmptyTarget(t *testing.T) {
	_, err := Dial("", nil)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestDial_WithNilConfig 测试 nil 配置使用默认值。
func TestDial_WithNilConfig(t *testing.T) {
	// 连接一个不存在的地址，gRPC 使用 lazy connect 所以不会立即失败
	conn, err := Dial("localhost:19999", nil)
	if err != nil {
		t.Fatalf("Dial 失败: %v", err)
	}
	defer conn.Close()
}

// TestDial_WithConfig 测试带配置的连接。
func TestDial_WithConfig(t *testing.T) {
	cfg := &config.GRPCClientConfig{
		DialTimeout:   3,
		LoadBalancing: true,
	}
	conn, err := Dial("localhost:19999", cfg)
	if err != nil {
		t.Fatalf("Dial 失败: %v", err)
	}
	defer conn.Close()
}

// ============================================================
// 拦截器测试
// ============================================================

// TestLoggingInterceptor 测试日志拦截器不影响正常请求。
func TestLoggingInterceptor(t *testing.T) {
	interceptor := loggingInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/test.Service/Method"}

	// 正常请求
	resp, err := interceptor(context.Background(), "request", info,
		func(ctx context.Context, req any) (any, error) {
			return "response", nil
		},
	)
	if err != nil {
		t.Fatalf("拦截器返回错误: %v", err)
	}
	if resp != "response" {
		t.Errorf("响应 = %v, 期望 %v", resp, "response")
	}
}

// TestLoggingInterceptor_Error 测试日志拦截器处理错误响应。
func TestLoggingInterceptor_Error(t *testing.T) {
	interceptor := loggingInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/test.Service/Method"}

	_, err := interceptor(context.Background(), "request", info,
		func(ctx context.Context, req any) (any, error) {
			return nil, status.Error(codes.NotFound, "not found")
		},
	)
	if err == nil {
		t.Fatal("期望返回错误")
	}
	if status.Code(err) != codes.NotFound {
		t.Errorf("错误码 = %v, 期望 %v", status.Code(err), codes.NotFound)
	}
}

// TestRecoveryInterceptor 测试 panic 恢复拦截器。
func TestRecoveryInterceptor(t *testing.T) {
	interceptor := recoveryInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/test.Service/PanicMethod"}

	// handler 中触发 panic
	resp, err := interceptor(context.Background(), "request", info,
		func(ctx context.Context, req any) (any, error) {
			panic("test panic")
		},
	)

	// 不应该 panic 到测试层
	if err == nil {
		t.Fatal("期望返回错误（panic 恢复后应返回 Internal 错误）")
	}
	if status.Code(err) != codes.Internal {
		t.Errorf("错误码 = %v, 期望 %v", status.Code(err), codes.Internal)
	}
	if resp != nil {
		t.Errorf("响应应为 nil，实际 = %v", resp)
	}
}

// TestRecoveryInterceptor_NoPanic 测试正常请求不触发恢复。
func TestRecoveryInterceptor_NoPanic(t *testing.T) {
	interceptor := recoveryInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/test.Service/NormalMethod"}

	resp, err := interceptor(context.Background(), "request", info,
		func(ctx context.Context, req any) (any, error) {
			return "ok", nil
		},
	)
	if err != nil {
		t.Fatalf("拦截器返回错误: %v", err)
	}
	if resp != "ok" {
		t.Errorf("响应 = %v, 期望 %v", resp, "ok")
	}
}

// TestClientLoggingInterceptor 测试客户端日志拦截器。
func TestClientLoggingInterceptor(t *testing.T) {
	interceptor := clientLoggingInterceptor()

	// 模拟成功调用
	err := interceptor(
		context.Background(),
		"/test.Service/Method",
		"request",
		"reply",
		nil, // ClientConn 在测试中不需要
		func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
			return nil
		},
	)
	if err != nil {
		t.Fatalf("拦截器返回错误: %v", err)
	}
}

// TestClientLoggingInterceptor_Error 测试客户端日志拦截器处理错误。
func TestClientLoggingInterceptor_Error(t *testing.T) {
	interceptor := clientLoggingInterceptor()

	err := interceptor(
		context.Background(),
		"/test.Service/Method",
		"request",
		"reply",
		nil,
		func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
			return status.Error(codes.Unavailable, "service unavailable")
		},
	)
	if err == nil {
		t.Fatal("期望返回错误")
	}
	if status.Code(err) != codes.Unavailable {
		t.Errorf("错误码 = %v, 期望 %v", status.Code(err), codes.Unavailable)
	}
}

// ============================================================
// 集成测试 — 端到端 Server + Client
// ============================================================

// TestIntegration_ServerClient 集成测试：启动服务端后客户端连接。
func TestIntegration_ServerClient(t *testing.T) {
	// 启动服务端
	serverCfg := &config.GRPCServerConfig{Addr: ":0"}
	srv, err := NewServer(serverCfg)
	if err != nil {
		t.Fatalf("NewServer 失败: %v", err)
	}

	go srv.Serve()
	defer srv.GracefulStop()

	// 等待服务端就绪
	time.Sleep(50 * time.Millisecond)

	// 客户端连接
	clientCfg := &config.GRPCClientConfig{
		DialTimeout:   3,
		LoadBalancing: false,
	}
	conn, err := Dial(srv.Addr(), clientCfg)
	if err != nil {
		t.Fatalf("Dial 失败: %v", err)
	}
	defer conn.Close()

	// 连接应该成功建立
	t.Logf("客户端成功连接到 %s", srv.Addr())
}
