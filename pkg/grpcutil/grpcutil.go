// Package grpcutil 提供 gRPC 服务端和客户端的通用工具封装。
//
// 设计原则:
//   - 从 config 包的配置结构体一步初始化
//   - 内置日志拦截器（slog）和 panic 恢复拦截器
//   - 服务端提供优雅关闭支持
//   - 客户端支持连接超时和负载均衡
//
// 使用方式:
//
//	// 服务端（Gateway 接收 Pusher 推送）
//	cfg, _ := config.Load[config.GatewayConfig]("configs/gateway.yaml")
//	srv, err := grpcutil.NewServer(&cfg.GRPC)
//	gen.RegisterPusherServiceServer(srv.Server(), &myHandler{})
//	go srv.Serve()
//	defer srv.GracefulStop()
//
//	// 客户端（Pusher 连接 Gateway）
//	conn, err := grpcutil.Dial("gateway-pod-1:9080", &cfg.GRPCClient)
//	defer conn.Close()
//	client := gen.NewPusherServiceClient(conn)
package grpcutil

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// ============================================================
// Server — gRPC 服务端
// ============================================================

// Server 封装 gRPC 服务端，提供监听、拦截器和优雅关闭。
type Server struct {
	server   *grpc.Server
	listener net.Listener
	addr     string
}

// NewServer 根据配置创建 gRPC 服务端。
// 自动注入日志拦截器和 panic 恢复拦截器。
func NewServer(cfg *config.GRPCServerConfig) (*Server, error) {
	if cfg == nil {
		return nil, fmt.Errorf("grpcutil: 服务端配置不能为 nil")
	}
	if cfg.Addr == "" {
		return nil, fmt.Errorf("grpcutil: 监听地址不能为空")
	}

	opts := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(
			recoveryInterceptor(),
			loggingInterceptor(),
		),
	}

	if cfg.MaxRecvMsgSize > 0 {
		opts = append(opts, grpc.MaxRecvMsgSize(cfg.MaxRecvMsgSize))
	}

	lis, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("grpcutil: 监听 %s 失败: %w", cfg.Addr, err)
	}

	srv := grpc.NewServer(opts...)

	slog.Info("grpcutil: 服务端已创建",
		slog.String("addr", cfg.Addr),
	)

	return &Server{
		server:   srv,
		listener: lis,
		addr:     cfg.Addr,
	}, nil
}

// Server 返回底层 *grpc.Server，用于注册服务。
func (s *Server) Server() *grpc.Server {
	return s.server
}

// Addr 返回实际监听地址（端口为 0 时有用）。
func (s *Server) Addr() string {
	return s.listener.Addr().String()
}

// Serve 开始接受 gRPC 请求（阻塞）。
// 通常在 goroutine 中调用。
func (s *Server) Serve() error {
	slog.Info("grpcutil: 服务端开始监听", slog.String("addr", s.Addr()))
	return s.server.Serve(s.listener)
}

// GracefulStop 优雅关闭服务端，等待所有活跃 RPC 完成。
func (s *Server) GracefulStop() {
	slog.Info("grpcutil: 服务端优雅关闭中...", slog.String("addr", s.addr))
	s.server.GracefulStop()
}

// Stop 立即停止服务端。
func (s *Server) Stop() {
	s.server.Stop()
}

// ============================================================
// Client — gRPC 客户端连接
// ============================================================

// Dial 连接到指定 gRPC 服务端地址。
// cfg 可以为 nil，此时使用默认超时。
func Dial(target string, cfg *config.GRPCClientConfig) (*grpc.ClientConn, error) {
	if target == "" {
		return nil, fmt.Errorf("grpcutil: 目标地址不能为空")
	}

	dialTimeout := 5 * time.Second
	if cfg != nil && cfg.DialTimeout > 0 {
		dialTimeout = time.Duration(cfg.DialTimeout) * time.Second
	}

	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(clientLoggingInterceptor()),
	}

	// 负载均衡策略
	if cfg != nil && cfg.LoadBalancing {
		opts = append(opts, grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`))
	}

	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()

	conn, err := grpc.DialContext(ctx, target, opts...)
	if err != nil {
		return nil, fmt.Errorf("grpcutil: 连接 %s 失败: %w", target, err)
	}

	slog.Info("grpcutil: 客户端连接已建立",
		slog.String("target", target),
	)

	return conn, nil
}

// ============================================================
// 拦截器 — Interceptors
// ============================================================

// loggingInterceptor 服务端日志拦截器，记录每个 RPC 调用的方法、耗时和状态。
func loggingInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		duration := time.Since(start)

		code := codes.OK
		if err != nil {
			code = status.Code(err)
		}

		// 根据状态码选择日志级别
		logFn := slog.Info
		if code != codes.OK {
			logFn = slog.Error
		}

		logFn("grpc: 请求处理完成",
			slog.String("method", info.FullMethod),
			slog.String("code", code.String()),
			slog.Duration("duration", duration),
		)

		return resp, err
	}
}

// recoveryInterceptor panic 恢复拦截器，防止单个 RPC panic 导致整个服务崩溃。
func recoveryInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (resp any, err error) {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("grpc: panic 已恢复",
					slog.String("method", info.FullMethod),
					slog.Any("panic", r),
					slog.String("stack", string(debug.Stack())),
				)
				err = status.Errorf(codes.Internal, "内部错误")
			}
		}()
		return handler(ctx, req)
	}
}

// clientLoggingInterceptor 客户端日志拦截器，记录 RPC 调用耗时。
func clientLoggingInterceptor() grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		req, reply any,
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		start := time.Now()
		err := invoker(ctx, method, req, reply, cc, opts...)
		duration := time.Since(start)

		code := codes.OK
		if err != nil {
			code = status.Code(err)
		}

		logFn := slog.Info
		if code != codes.OK {
			logFn = slog.Error
		}

		logFn("grpc: 客户端调用完成",
			slog.String("method", method),
			slog.String("code", code.String()),
			slog.Duration("duration", duration),
		)

		return err
	}
}
