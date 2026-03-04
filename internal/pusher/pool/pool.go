// Package pool 提供面向多 Gateway Pod 的 gRPC 连接池管理。
//
// 设计原则:
//   - 按需创建：首次向某 Pod 推送时自动建连
//   - 连接复用：同一 Pod 复用已有连接，避免频繁 Dial
//   - 并发安全：使用 sync.RWMutex 保护连接映射表
//   - 优雅关闭：Close 方法关闭所有连接并清空池
//   - 健康检查：支持移除不健康的连接
//
// 使用方式:
//
//	p := pool.New(&cfg.GRPCClient)
//	defer p.Close()
//
//	client, err := p.GetClient("gateway-pod-1:9080")
//	resp, err := client.PushDanmaku(ctx, req)
package pool

import (
	"fmt"
	"log/slog"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
	"github.com/yurin-kami/Kaho-Stream/pkg/grpcutil"
)

// Pool 管理到多个 Gateway Pod 的 gRPC 连接池。
// 每个 Pod 地址对应一个 *grpc.ClientConn 和 PusherServiceClient。
type Pool struct {
	mu  sync.RWMutex
	cfg *config.GRPCClientConfig
	// conns 存储 Pod 地址 → gRPC 连接
	conns map[string]*grpc.ClientConn
	// clients 存储 Pod 地址 → PusherService 客户端
	clients map[string]pb.PusherServiceClient
}

// New 创建连接池实例。
// cfg 为 gRPC 客户端配置（超时、负载均衡等）。
func New(cfg *config.GRPCClientConfig) *Pool {
	return &Pool{
		cfg:     cfg,
		conns:   make(map[string]*grpc.ClientConn),
		clients: make(map[string]pb.PusherServiceClient),
	}
}

// GetClient 获取指定 Pod 地址的 PusherServiceClient。
// 如果连接尚不存在或已断开，自动创建新连接。
func (p *Pool) GetClient(podAddr string) (pb.PusherServiceClient, error) {
	// 快路径：读锁检查已有连接
	p.mu.RLock()
	if client, ok := p.clients[podAddr]; ok {
		conn := p.conns[podAddr]
		if conn != nil && isConnHealthy(conn) {
			p.mu.RUnlock()
			return client, nil
		}
	}
	p.mu.RUnlock()

	// 慢路径：写锁创建新连接
	p.mu.Lock()
	defer p.mu.Unlock()

	// 双重检查：可能其他 goroutine 已创建
	if client, ok := p.clients[podAddr]; ok {
		conn := p.conns[podAddr]
		if conn != nil && isConnHealthy(conn) {
			return client, nil
		}
		// 连接不健康，关闭旧连接
		if conn != nil {
			_ = conn.Close()
		}
		delete(p.conns, podAddr)
		delete(p.clients, podAddr)
	}

	// 创建新连接
	conn, err := grpcutil.Dial(podAddr, p.cfg)
	if err != nil {
		return nil, fmt.Errorf("pool: 连接 Pod %s 失败: %w", podAddr, err)
	}

	client := pb.NewPusherServiceClient(conn)
	p.conns[podAddr] = conn
	p.clients[podAddr] = client

	slog.Info("pool: 新建 Pod 连接",
		slog.String("pod", podAddr),
		slog.Int("pool_size", len(p.conns)),
	)

	return client, nil
}

// Remove 移除指定 Pod 的连接（连接异常时调用）。
func (p *Pool) Remove(podAddr string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if conn, ok := p.conns[podAddr]; ok {
		_ = conn.Close()
		delete(p.conns, podAddr)
		delete(p.clients, podAddr)

		slog.Info("pool: 移除 Pod 连接",
			slog.String("pod", podAddr),
			slog.Int("pool_size", len(p.conns)),
		)
	}
}

// Size 返回当前连接池中的连接数量。
func (p *Pool) Size() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.conns)
}

// Pods 返回当前连接池中所有 Pod 地址。
func (p *Pool) Pods() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()

	pods := make([]string, 0, len(p.conns))
	for addr := range p.conns {
		pods = append(pods, addr)
	}
	return pods
}

// Close 关闭所有连接并清空连接池。
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for addr, conn := range p.conns {
		if err := conn.Close(); err != nil {
			slog.Warn("pool: 关闭连接失败",
				slog.String("pod", addr),
				slog.String("error", err.Error()),
			)
		}
	}

	// 清空映射
	p.conns = make(map[string]*grpc.ClientConn)
	p.clients = make(map[string]pb.PusherServiceClient)

	slog.Info("pool: 连接池已关闭")
}

// isConnHealthy 检查 gRPC 连接是否健康。
// Ready 和 Idle 状态视为健康，Connecting 也视为可用（正在重连）。
func isConnHealthy(conn *grpc.ClientConn) bool {
	state := conn.GetState()
	return state == connectivity.Ready ||
		state == connectivity.Idle ||
		state == connectivity.Connecting
}
