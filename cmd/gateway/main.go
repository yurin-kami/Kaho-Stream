// Gateway 网关服务入口。
//
// 启动流程:
//  1. 加载 YAML 配置
//  2. 初始化日志
//  3. 连接 Redis（路由表）
//  4. 初始化 WebSocket Hub（注入路由表回调）
//  5. 注册路由，启动 HTTP 服务
//  6. 启动 gRPC 服务（接收 Pusher 推送）
//  7. 监听信号，优雅关闭
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/middleware"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/ws"
	"github.com/yurin-kami/Kaho-Stream/internal/pusher/routing"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
	pkgmysql "github.com/yurin-kami/Kaho-Stream/pkg/db/mysql"
	"github.com/yurin-kami/Kaho-Stream/pkg/grpcutil"
	"github.com/yurin-kami/Kaho-Stream/pkg/logger"
	pkgredis "github.com/yurin-kami/Kaho-Stream/pkg/redis"
	"github.com/yurin-kami/Kaho-Stream/pkg/storage/github"
	"github.com/yurin-kami/Kaho-Stream/pkg/storage/oss"
)

// routingTTL 路由表 Key 的默认过期时间。
// 心跳续期间隔内如果未刷新，路由信息将自动过期。
const routingTTL = 5 * time.Minute

func main() {
	// ---- 命令行参数 ----
	configPath := flag.String("config", "configs/gateway.yaml", "配置文件路径")
	flag.Parse()

	// ---- 加载配置 ----
	cfg := config.MustLoad[config.GatewayConfig](*configPath)
	slog.Info("配置加载成功", slog.String("config", *configPath))

	// ---- 初始化日志 ----
	if err := logger.Init(&logger.Config{
		Level:    cfg.Log.Level,
		Format:   cfg.Log.Format,
		Output:   cfg.Log.Output,
		FilePath: cfg.Log.FilePath,
	}); err != nil {
		slog.Error("日志初始化失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer logger.Close()
	slog.Info("日志初始化完成",
		slog.String("level", cfg.Log.Level),
		slog.String("format", cfg.Log.Format),
	)

	// ---- JWT 配置 ----
	// JWT Secret 应从环境变量加载（KAHO_JWT_SECRET）
	jwtSecret := []byte(os.Getenv("KAHO_JWT_SECRET"))
	if len(jwtSecret) == 0 {
		jwtSecret = []byte("kaho-stream-dev-secret-key-change-in-production")
		slog.Warn("使用默认 JWT Secret，生产环境请设置 KAHO_JWT_SECRET 环境变量")
	}
	jwtExpire := 24 * time.Hour

	// ---- 连接 Redis ----
	rdb, err := pkgredis.New(&cfg.Redis)
	if err != nil {
		slog.Error("Redis 连接失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer rdb.Close()
	slog.Info("Redis 连接成功", slog.String("addr", cfg.Redis.Addr))

	// ---- 连接 MySQL ----
	mysqlClient, err := pkgmysql.New(&cfg.MySQL)
	if err != nil {
		slog.Error("MySQL 连接失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer mysqlClient.Close()
	db := mysqlClient.DB()
	slog.Info("MySQL 连接成功")

	// ---- 初始化存储客户端 ----
	ghClient := github.New(&cfg.Storage.GitHub)
	slog.Info("GitHub 图床客户端初始化完成",
		slog.String("owner", cfg.Storage.GitHub.Owner),
		slog.String("repo", cfg.Storage.GitHub.Repo),
	)

	ossClient := oss.New(&cfg.Storage.OSS)
	slog.Info("OSS 客户端初始化完成",
		slog.String("endpoint", cfg.Storage.OSS.Endpoint),
		slog.String("bucket", cfg.Storage.OSS.Bucket),
	)

	// ---- 创建路由表 ----
	router, err := routing.NewTable(rdb.Client())
	if err != nil {
		slog.Error("路由表创建失败", slog.String("error", err.Error()))
		os.Exit(1)
	}

	// ---- 本机 Pod 地址（gRPC 监听地址，供 Pusher 连接） ----
	podAddr := cfg.GRPC.Addr
	// 如果地址以 ":" 开头（如 ":9080"），尝试获取主机名拼接
	if len(podAddr) > 0 && podAddr[0] == ':' {
		hostname, _ := os.Hostname()
		if hostname != "" {
			podAddr = hostname + podAddr
		}
	}
	slog.Info("本机 Pod 地址", slog.String("pod_addr", podAddr))

	// ---- 初始化 WebSocket Hub ----
	hub := ws.NewHub(
		ws.WithHeartbeatInterval(time.Duration(cfg.Server.HeartbeatInterval)*time.Second),
		ws.WithMaxConnections(cfg.Server.MaxConnections),
		// 注入 Redis 路由注册/注销回调
		ws.WithRouteRegister(
			// onRegister: 用户建立 WebSocket 连接时注册路由
			func(videoID string, userID int64, _ string) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if err := router.RegisterUser(ctx, videoID, userID, podAddr, routingTTL); err != nil {
					slog.Error("路由注册失败",
						slog.String("video_id", videoID),
						slog.Int64("user_id", userID),
						slog.String("error", err.Error()),
					)
				}
			},
			// onUnregister: 用户断开 WebSocket 连接时注销路由
			func(videoID string, userID int64) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if err := router.UnregisterUser(ctx, videoID, userID); err != nil {
					slog.Error("路由注销失败",
						slog.String("video_id", videoID),
						slog.Int64("user_id", userID),
						slog.String("error", err.Error()),
					)
				}
			},
		),
		// TODO: 注入弹幕处理回调（Kafka Producer）
	)
	go hub.Run()
	slog.Info("WebSocket Hub 已启动",
		slog.Int("max_connections", cfg.Server.MaxConnections),
		slog.Int("heartbeat_interval_sec", cfg.Server.HeartbeatInterval),
	)

	// ---- 初始化限流器 ----
	// 弹幕发送: 5条/秒，突发容量 10
	danmakuLimiter := middleware.NewRateLimiter(5, 10)

	// ---- 注册 HTTP 路由 ----
	httpRouter := gateway.NewRouter(&gateway.RouterConfig{
		JWTSecret:      jwtSecret,
		JWTExpire:      jwtExpire,
		Hub:            hub,
		DanmakuLimiter: danmakuLimiter,
		DB:             db,
		GitHubClient:   ghClient,
		OSSClient:      ossClient,
	})

	// ---- 启动 HTTP 服务 ----
	srv := &http.Server{
		Addr:         cfg.Server.HTTPAddr,
		Handler:      httpRouter,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeout) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeout) * time.Second,
	}

	go func() {
		slog.Info("Gateway HTTP 服务启动", slog.String("addr", cfg.Server.HTTPAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP 服务异常退出", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	// ---- 启动 gRPC 服务（接收 Pusher 推送）----
	grpcSrv, err := grpcutil.NewServer(&cfg.GRPC)
	if err != nil {
		slog.Error("gRPC 服务创建失败", slog.String("error", err.Error()))
		os.Exit(1)
	}

	grpcHandler := gateway.NewGRPCServer(hub)
	pb.RegisterPusherServiceServer(grpcSrv.Server(), grpcHandler)

	go func() {
		if err := grpcSrv.Serve(); err != nil {
			slog.Error("gRPC 服务异常退出", slog.String("error", err.Error()))
		}
	}()
	slog.Info("Gateway gRPC 服务已启动", slog.String("addr", cfg.GRPC.Addr))

	// ---- 优雅关闭 ----
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	slog.Info("收到关闭信号，开始优雅关闭...", slog.String("signal", sig.String()))

	// 关闭 HTTP 服务，等待最多 10 秒
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("HTTP 服务关闭失败", slog.String("error", err.Error()))
	}

	// 关闭 gRPC 服务
	grpcSrv.GracefulStop()

	// 关闭 WebSocket Hub
	hub.Stop()
	// 关闭限流器
	danmakuLimiter.Stop()

	// TODO: 关闭 Kafka Producer 等

	slog.Info("Gateway 服务已完全关闭")
}
