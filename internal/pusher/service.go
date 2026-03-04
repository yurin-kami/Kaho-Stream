// Package pusher 实现弹幕推送服务的核心逻辑。
//
// 工作流程:
//  1. 从 Kafka (danmaku-filtered topic) 消费已过滤的弹幕消息
//  2. 通过 Redis 路由表查找视频的所有在线用户
//  3. 按 Gateway Pod 分组用户
//  4. 通过 gRPC 连接池向各 Gateway Pod 并发推送弹幕
//
// 架构:
//
//	Kafka → Consumer → 路由查询(Redis) → 按 Pod 分组 → gRPC 推送(Gateway)
package pusher

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	kafkago "github.com/segmentio/kafka-go"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
	"github.com/yurin-kami/Kaho-Stream/internal/pusher/pool"
	"github.com/yurin-kami/Kaho-Stream/internal/pusher/routing"
	"github.com/yurin-kami/Kaho-Stream/pkg/kafka"
)

// 默认推送超时时间。
const defaultPushTimeout = 5 * time.Second

// KafkaDanmaku Kafka 消息中弹幕的 JSON 结构。
// 与 Filter 服务写入 danmaku-filtered topic 的格式一致。
type KafkaDanmaku struct {
	ID        string  `json:"id"`
	VideoID   string  `json:"video_id"`
	UserID    int64   `json:"user_id"`
	Content   string  `json:"content"`
	PlayTime  float64 `json:"play_time"`
	Color     string  `json:"color"`
	Mode      int32   `json:"mode"`
	CreatedAt int64   `json:"created_at"`
}

// Service Pusher 推送服务。
type Service struct {
	consumer *kafka.Consumer
	router   *routing.Table
	pool     *pool.Pool
}

// NewService 创建 Pusher 服务实例。
func NewService(consumer *kafka.Consumer, router *routing.Table, pool *pool.Pool) (*Service, error) {
	if consumer == nil {
		return nil, fmt.Errorf("pusher: Kafka 消费者不能为 nil")
	}
	if router == nil {
		return nil, fmt.Errorf("pusher: 路由表不能为 nil")
	}
	if pool == nil {
		return nil, fmt.Errorf("pusher: 连接池不能为 nil")
	}

	return &Service{
		consumer: consumer,
		router:   router,
		pool:     pool,
	}, nil
}

// Run 启动消费循环，阻塞直到 ctx 被取消。
func (s *Service) Run(ctx context.Context) error {
	slog.Info("pusher: 服务启动，开始消费弹幕消息")

	return s.consumer.Consume(ctx, s.handleMessage)
}

// handleMessage 处理单条 Kafka 弹幕消息。
func (s *Service) handleMessage(ctx context.Context, msg kafkago.Message) error {
	// 1. 反序列化弹幕
	var danmaku KafkaDanmaku
	if err := json.Unmarshal(msg.Value, &danmaku); err != nil {
		slog.Error("pusher: 反序列化弹幕失败",
			slog.String("error", err.Error()),
			slog.Int("partition", msg.Partition),
			slog.Int64("offset", msg.Offset),
		)
		// 格式错误的消息无法重试，直接跳过
		return nil
	}

	// 2. 通过路由表查找并按 Pod 分组
	podUsers, err := s.router.GroupByPod(ctx, danmaku.VideoID)
	if err != nil {
		return fmt.Errorf("pusher: 路由查询失败 (video=%s): %w", danmaku.VideoID, err)
	}

	if len(podUsers) == 0 {
		slog.Debug("pusher: 视频无在线用户，跳过推送",
			slog.String("video_id", danmaku.VideoID),
		)
		return nil
	}

	// 3. 构建 proto Danmaku 消息
	pbDanmaku := &pb.Danmaku{
		Id:        danmaku.ID,
		VideoId:   danmaku.VideoID,
		UserId:    danmaku.UserID,
		Content:   danmaku.Content,
		PlayTime:  danmaku.PlayTime,
		Color:     danmaku.Color,
		Mode:      pb.DanmakuMode(danmaku.Mode),
		CreatedAt: danmaku.CreatedAt,
	}

	// 4. 向各 Gateway Pod 并发推送
	s.pushToAllPods(ctx, pbDanmaku, podUsers)

	return nil
}

// pushToAllPods 向所有 Gateway Pod 并发推送弹幕。
// 单个 Pod 推送失败不影响其他 Pod。
func (s *Service) pushToAllPods(ctx context.Context, danmaku *pb.Danmaku, podUsers routing.PodUsers) {
	var wg sync.WaitGroup

	for podAddr, userIDs := range podUsers {
		wg.Add(1)
		go func(addr string, uids []int64) {
			defer wg.Done()
			s.pushToPod(ctx, addr, danmaku, uids)
		}(podAddr, userIDs)
	}

	wg.Wait()
}

// pushToPod 向单个 Gateway Pod 推送弹幕。
func (s *Service) pushToPod(ctx context.Context, podAddr string, danmaku *pb.Danmaku, userIDs []int64) {
	pushCtx, cancel := context.WithTimeout(ctx, defaultPushTimeout)
	defer cancel()

	// 从连接池获取客户端
	client, err := s.pool.GetClient(podAddr)
	if err != nil {
		slog.Error("pusher: 获取 Pod 连接失败",
			slog.String("pod", podAddr),
			slog.String("error", err.Error()),
		)
		return
	}

	// 发起 gRPC 推送调用
	req := &pb.PushDanmakuRequest{
		Danmaku: danmaku,
		UserIds: userIDs,
	}

	resp, err := client.PushDanmaku(pushCtx, req)
	if err != nil {
		slog.Error("pusher: 推送弹幕到 Pod 失败",
			slog.String("pod", podAddr),
			slog.String("video_id", danmaku.VideoId),
			slog.Int("target_users", len(userIDs)),
			slog.String("error", err.Error()),
		)
		// 推送失败可能是连接问题，移除连接让下次重建
		s.pool.Remove(podAddr)
		return
	}

	slog.Debug("pusher: 推送完成",
		slog.String("pod", podAddr),
		slog.String("video_id", danmaku.VideoId),
		slog.Int("success", int(resp.SuccessCount)),
		slog.Int("fail", int(resp.FailCount)),
	)
}

// Close 关闭 Pusher 服务相关资源。
func (s *Service) Close() {
	if s.consumer != nil {
		_ = s.consumer.Close()
	}
	if s.pool != nil {
		s.pool.Close()
	}
	slog.Info("pusher: 服务已关闭")
}
