// Pusher 推送服务入口。
//
// 启动流程:
//  1. 加载 YAML 配置
//  2. 初始化日志
//  3. 连接 Redis（路由表）
//  4. 创建 Kafka 消费者（danmaku-filtered topic）
//  5. 创建 gRPC 连接池（管理到各 Gateway Pod 的连接）
//  6. 启动 Pusher 服务消费循环
//  7. 监听信号，优雅关闭
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/yurin-kami/Kaho-Stream/internal/pusher"
	"github.com/yurin-kami/Kaho-Stream/internal/pusher/pool"
	"github.com/yurin-kami/Kaho-Stream/internal/pusher/routing"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
	"github.com/yurin-kami/Kaho-Stream/pkg/kafka"
	"github.com/yurin-kami/Kaho-Stream/pkg/logger"
	pkgredis "github.com/yurin-kami/Kaho-Stream/pkg/redis"
)

func main() {
	// ---- 命令行参数 ----
	configPath := flag.String("config", "configs/pusher.yaml", "配置文件路径")
	flag.Parse()

	// ---- 加载配置 ----
	cfg := config.MustLoad[config.PusherConfig](*configPath)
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

	// ---- 连接 Redis ----
	rdb, err := pkgredis.New(&cfg.Redis)
	if err != nil {
		slog.Error("Redis 连接失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer rdb.Close()
	slog.Info("Redis 连接成功", slog.String("addr", cfg.Redis.Addr))

	// ---- 创建路由表 ----
	router, err := routing.NewTable(rdb.Client())
	if err != nil {
		slog.Error("路由表创建失败", slog.String("error", err.Error()))
		os.Exit(1)
	}

	// ---- 创建 Kafka 消费者 ----
	consumer, err := kafka.NewConsumer(&cfg.Kafka)
	if err != nil {
		slog.Error("Kafka 消费者创建失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	slog.Info("Kafka 消费者已创建",
		slog.String("topic", cfg.Kafka.Topic),
		slog.String("group_id", cfg.Kafka.GroupID),
	)

	// ---- 创建 gRPC 连接池 ----
	connPool := pool.New(&cfg.GRPCClient)

	// ---- 创建并启动 Pusher 服务 ----
	svc, err := pusher.NewService(consumer, router, connPool)
	if err != nil {
		slog.Error("Pusher 服务创建失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer svc.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 启动消费循环（后台）
	go func() {
		if err := svc.Run(ctx); err != nil {
			slog.Error("Pusher 消费循环异常退出", slog.String("error", err.Error()))
		}
	}()
	slog.Info("Pusher 服务已启动",
		slog.String("topic", cfg.Kafka.Topic),
		slog.String("redis", cfg.Redis.Addr),
	)

	// ---- 优雅关闭 ----
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	slog.Info("收到关闭信号，开始优雅关闭...", slog.String("signal", sig.String()))

	// 取消 context，停止 Kafka 消费
	cancel()

	slog.Info("Pusher 服务已完全关闭")
}
