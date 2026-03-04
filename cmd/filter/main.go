// Filter 过滤服务入口。
//
// 启动流程:
//  1. 加载 YAML 配置
//  2. 初始化日志
//  3. 初始化 matcher.Manager 和 blacklist.Manager
//  4. 连接 etcd，全量加载敏感词和黑名单，启动 Watch
//  5. 启动 Kafka 消费循环（danmaku-raw → 过滤 → danmaku-filtered）
//  6. 启动 gRPC 服务（供同步过滤调用）
//  7. 监听信号，优雅关闭
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
	"github.com/yurin-kami/Kaho-Stream/internal/filter"
	"github.com/yurin-kami/Kaho-Stream/internal/filter/blacklist"
	"github.com/yurin-kami/Kaho-Stream/internal/filter/dictloader"
	"github.com/yurin-kami/Kaho-Stream/internal/filter/matcher"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
	"github.com/yurin-kami/Kaho-Stream/pkg/grpcutil"
	"github.com/yurin-kami/Kaho-Stream/pkg/logger"
)

func main() {
	// ---- 命令行参数 ----
	configPath := flag.String("config", "configs/filter.yaml", "配置文件路径")
	flag.Parse()

	// ---- 加载配置 ----
	cfg := config.MustLoad[config.FilterConfig](*configPath)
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

	// ---- 初始化核心组件 ----
	matcherMgr := matcher.NewManager()
	blacklistMgr := blacklist.NewManager()

	// ---- 连接 etcd，加载敏感词和黑名单 ----
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	loader, err := dictloader.New(&cfg.Etcd, matcherMgr, blacklistMgr)
	if err != nil {
		slog.Error("etcd 连接失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer loader.Close()

	if err := loader.LoadAndWatch(ctx); err != nil {
		slog.Error("敏感词/黑名单加载失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	slog.Info("etcd 敏感词/黑名单加载完成，Watch 已启动")

	// ---- 创建过滤服务 ----
	svc, err := filter.NewService(&cfg.Kafka, matcherMgr, blacklistMgr)
	if err != nil {
		slog.Error("过滤服务创建失败", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer svc.Close()

	// ---- 启动 Kafka 消费循环 ----
	go func() {
		if err := svc.Run(ctx); err != nil {
			slog.Error("Kafka 消费循环异常退出", slog.String("error", err.Error()))
		}
	}()
	slog.Info("Kafka 消费循环已启动",
		slog.String("consume_topic", cfg.Kafka.ConsumeTopic),
		slog.String("produce_topic", cfg.Kafka.ProduceTopic),
	)

	// ---- 启动 gRPC 服务 ----
	grpcSrv, err := grpcutil.NewServer(&config.GRPCServerConfig{
		Addr: cfg.Server.GRPCAddr,
	})
	if err != nil {
		slog.Error("gRPC 服务创建失败", slog.String("error", err.Error()))
		os.Exit(1)
	}

	grpcHandler := filter.NewGRPCServer(svc)
	pb.RegisterFilterServiceServer(grpcSrv.Server(), grpcHandler)

	go func() {
		if err := grpcSrv.Serve(); err != nil {
			slog.Error("gRPC 服务异常退出", slog.String("error", err.Error()))
		}
	}()
	slog.Info("gRPC 服务已启动", slog.String("addr", cfg.Server.GRPCAddr))

	// ---- 优雅关闭 ----
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	slog.Info("收到关闭信号，开始优雅关闭...", slog.String("signal", sig.String()))

	// 取消 context，停止 Kafka 消费和 etcd Watch
	cancel()

	// 停止 gRPC 服务
	grpcSrv.GracefulStop()

	slog.Info("Filter 服务已完全关闭")
}
