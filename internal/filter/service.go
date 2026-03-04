// Package filter 提供弹幕过滤服务的核心业务逻辑。
//
// 设计原则:
//   - 编排 matcher（敏感词过滤）和 blacklist（黑名单拦截）组件
//   - 消费 Kafka danmaku-raw topic，过滤后写入 danmaku-filtered topic
//   - 支持 gRPC 接口供同步调用
//   - 组件化设计: Service 聚合所有子模块，统一生命周期管理
//
// 过滤流程:
//  1. 黑名单检查 → 命中则直接拦截，不写入 filtered topic
//  2. 敏感词过滤 → 匹配敏感词则替换为 *，标记 is_blocked=false 但内容已修改
//  3. 通过过滤 → 原样写入 filtered topic
//
// 使用方式:
//
//	svc, err := filter.NewService(cfg, matcherMgr, blacklistMgr)
//	defer svc.Close()
//	go svc.Run(ctx)  // 启动 Kafka 消费循环
package filter

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	kafkago "github.com/segmentio/kafka-go"

	"github.com/yurin-kami/Kaho-Stream/internal/filter/blacklist"
	"github.com/yurin-kami/Kaho-Stream/internal/filter/matcher"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
	"github.com/yurin-kami/Kaho-Stream/pkg/kafka"
)

// ============================================================
// 弹幕消息格式（Kafka 中的 JSON 序列化格式）
// ============================================================

// DanmakuMessage Kafka 中传输的弹幕消息。
// 与 proto 中的 Danmaku 字段一致，但使用 JSON 序列化。
type DanmakuMessage struct {
	ID        string  `json:"id"`
	VideoID   string  `json:"video_id"`
	UserID    int64   `json:"user_id"`
	Content   string  `json:"content"`
	PlayTime  float64 `json:"play_time"`
	Color     string  `json:"color"`
	Mode      int32   `json:"mode"`
	CreatedAt int64   `json:"created_at"`
}

// FilterResult 过滤结果。
type FilterResult struct {
	IsBlocked bool           `json:"is_blocked"` // 是否被拦截
	Reason    string         `json:"reason"`     // 拦截/过滤原因
	Danmaku   DanmakuMessage `json:"danmaku"`    // 过滤后的弹幕
}

// ============================================================
// Service — 过滤服务
// ============================================================

// Service 弹幕过滤服务，编排 matcher 和 blacklist 组件。
type Service struct {
	consumer     *kafka.Consumer
	producer     *kafka.Producer
	matcherMgr   *matcher.Manager
	blacklistMgr *blacklist.Manager
}

// NewService 创建过滤服务实例。
func NewService(cfg *config.KafkaFilterConfig, matcherMgr *matcher.Manager, blacklistMgr *blacklist.Manager) (*Service, error) {
	consumer, err := kafka.NewFilterConsumer(cfg)
	if err != nil {
		return nil, fmt.Errorf("filter: 创建 Kafka 消费者失败: %w", err)
	}

	producer, err := kafka.NewFilterProducer(cfg)
	if err != nil {
		consumer.Close()
		return nil, fmt.Errorf("filter: 创建 Kafka 生产者失败: %w", err)
	}

	return &Service{
		consumer:     consumer,
		producer:     producer,
		matcherMgr:   matcherMgr,
		blacklistMgr: blacklistMgr,
	}, nil
}

// Run 启动 Kafka 消费循环（阻塞）。
// 当 ctx 被取消时优雅退出。
func (s *Service) Run(ctx context.Context) error {
	slog.Info("filter: 服务开始运行，消费弹幕消息...")
	return s.consumer.Consume(ctx, s.handleMessage)
}

// Close 关闭 Kafka 消费者和生产者。
func (s *Service) Close() error {
	var firstErr error
	if err := s.consumer.Close(); err != nil {
		slog.Error("filter: 关闭消费者失败", slog.String("error", err.Error()))
		firstErr = err
	}
	if err := s.producer.Close(); err != nil {
		slog.Error("filter: 关闭生产者失败", slog.String("error", err.Error()))
		if firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// handleMessage 处理单条 Kafka 消息。
func (s *Service) handleMessage(ctx context.Context, msg kafkago.Message) error {
	// 1. 反序列化弹幕消息
	var danmaku DanmakuMessage
	if err := json.Unmarshal(msg.Value, &danmaku); err != nil {
		slog.Error("filter: 反序列化弹幕失败",
			slog.String("error", err.Error()),
			slog.String("raw", string(msg.Value)),
		)
		// 格式错误的消息直接丢弃（commit 不重试）
		return nil
	}

	// 2. 执行过滤
	result := s.Filter(&danmaku)

	// 3. 根据过滤结果处理
	if result.IsBlocked {
		slog.Info("filter: 弹幕被拦截",
			slog.String("danmaku_id", danmaku.ID),
			slog.Int64("user_id", danmaku.UserID),
			slog.String("reason", result.Reason),
		)
		// 被黑名单拦截的弹幕不写入 filtered topic
		return nil
	}

	// 4. 序列化过滤后的弹幕
	filtered, err := json.Marshal(result.Danmaku)
	if err != nil {
		slog.Error("filter: 序列化过滤结果失败",
			slog.String("danmaku_id", danmaku.ID),
			slog.String("error", err.Error()),
		)
		return nil
	}

	// 5. 写入 filtered topic（key 为 video_id，保证同一视频的弹幕有序）
	if err := s.producer.Send(ctx, []byte(result.Danmaku.VideoID), filtered); err != nil {
		return fmt.Errorf("filter: 写入 filtered topic 失败: %w", err)
	}

	slog.Debug("filter: 弹幕过滤完成",
		slog.String("danmaku_id", danmaku.ID),
		slog.String("video_id", danmaku.VideoID),
		slog.String("reason", result.Reason),
	)

	return nil
}

// Filter 对单条弹幕执行过滤逻辑（同时供 gRPC 和 Kafka 管道调用）。
//
// 过滤顺序:
//  1. 黑名单拦截（用户 ID）
//  2. 敏感词替换
//  3. 通过
func (s *Service) Filter(danmaku *DanmakuMessage) *FilterResult {
	// 1. 黑名单检查（仅按用户 ID，IP 检查在 Gateway 层完成）
	if reason := s.blacklistMgr.BlockReason(danmaku.UserID, ""); reason != "" {
		return &FilterResult{
			IsBlocked: true,
			Reason:    reason,
			Danmaku:   *danmaku,
		}
	}

	// 2. 敏感词过滤
	m := s.matcherMgr.Get()
	if m.Contains(danmaku.Content) {
		original := danmaku.Content
		filtered := m.Replace(danmaku.Content, '*')

		result := *danmaku
		result.Content = filtered

		slog.Info("filter: 敏感词命中",
			slog.String("danmaku_id", danmaku.ID),
			slog.String("original", original),
			slog.String("filtered", filtered),
		)

		return &FilterResult{
			IsBlocked: false,
			Reason:    "敏感词替换",
			Danmaku:   result,
		}
	}

	// 3. 通过过滤
	return &FilterResult{
		IsBlocked: false,
		Reason:    "",
		Danmaku:   *danmaku,
	}
}
