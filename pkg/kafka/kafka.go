// Package kafka 提供基于 segmentio/kafka-go 的 Kafka 生产者和消费者封装。
//
// 设计原则:
//   - 从 config 包的配置结构体一步初始化
//   - 生产者支持同步/异步批量写入
//   - 消费者使用消费者组模式，支持回调函数处理消息
//   - 提供 Close 方法用于优雅关闭
//
// 使用方式:
//
//	// 生产者（Gateway）
//	cfg, _ := config.Load[config.GatewayConfig]("configs/gateway.yaml")
//	producer, err := kafka.NewProducer(&cfg.Kafka)
//	defer producer.Close()
//	producer.Send(ctx, "key", payload)
//
//	// 消费者（Pusher）
//	cfg, _ := config.Load[config.PusherConfig]("configs/pusher.yaml")
//	consumer, err := kafka.NewConsumer(&cfg.Kafka)
//	defer consumer.Close()
//	consumer.Consume(ctx, handler)
package kafka

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// ============================================================
// Producer — Kafka 生产者
// ============================================================

// Producer 封装 kafka-go Writer，提供消息发送能力。
type Producer struct {
	writer *kafkago.Writer
	topic  string
}

// NewProducer 根据配置创建 Kafka 生产者。
// 使用 kafka-go 的 Writer，内置批量发送和重试机制。
func NewProducer(cfg *config.KafkaProducerConfig) (*Producer, error) {
	if cfg == nil {
		return nil, fmt.Errorf("kafka: 生产者配置不能为 nil")
	}
	if len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("kafka: brokers 不能为空")
	}
	if cfg.Topic == "" {
		return nil, fmt.Errorf("kafka: topic 不能为空")
	}

	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = 100
	}

	flushInterval := time.Duration(cfg.FlushIntervalMs) * time.Millisecond
	if flushInterval <= 0 {
		flushInterval = 50 * time.Millisecond
	}

	w := &kafkago.Writer{
		Addr:         kafkago.TCP(cfg.Brokers...),
		Topic:        cfg.Topic,
		Balancer:     &kafkago.LeastBytes{},
		BatchSize:    batchSize,
		BatchTimeout: flushInterval,
		Async:        cfg.Async,
		// 生产环境合理默认值
		MaxAttempts:  3,
		RequiredAcks: kafkago.RequireOne,
	}

	slog.Info("kafka: 生产者已创建",
		slog.String("topic", cfg.Topic),
		slog.Any("brokers", cfg.Brokers),
		slog.Bool("async", cfg.Async),
		slog.Int("batch_size", batchSize),
	)

	return &Producer{writer: w, topic: cfg.Topic}, nil
}

// Send 发送一条消息到 Kafka。
// key 用于分区路由（同一 video_id 的弹幕进同一分区保序）。
func (p *Producer) Send(ctx context.Context, key []byte, value []byte) error {
	return p.writer.WriteMessages(ctx, kafkago.Message{
		Key:   key,
		Value: value,
	})
}

// SendBatch 批量发送消息到 Kafka。
func (p *Producer) SendBatch(ctx context.Context, msgs []kafkago.Message) error {
	return p.writer.WriteMessages(ctx, msgs...)
}

// Topic 返回生产者写入的目标 topic。
func (p *Producer) Topic() string {
	return p.topic
}

// Close 关闭生产者，刷新缓冲区中的消息。
func (p *Producer) Close() error {
	if p.writer != nil {
		slog.Info("kafka: 关闭生产者", slog.String("topic", p.topic))
		return p.writer.Close()
	}
	return nil
}

// ============================================================
// Consumer — Kafka 消费者（消费者组模式）
// ============================================================

// MessageHandler 消息处理回调函数。
// 返回 error 非 nil 时，消息不会被 commit（由调用方决定重试策略）。
type MessageHandler func(ctx context.Context, msg kafkago.Message) error

// Consumer 封装 kafka-go Reader，提供消费者组消费能力。
type Consumer struct {
	reader *kafkago.Reader
	topic  string
}

// NewConsumer 根据 Pusher 配置创建 Kafka 消费者。
func NewConsumer(cfg *config.KafkaConsumerConfig) (*Consumer, error) {
	if cfg == nil {
		return nil, fmt.Errorf("kafka: 消费者配置不能为 nil")
	}
	if len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("kafka: brokers 不能为空")
	}
	if cfg.Topic == "" {
		return nil, fmt.Errorf("kafka: topic 不能为空")
	}
	if cfg.GroupID == "" {
		return nil, fmt.Errorf("kafka: group_id 不能为空")
	}

	r := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:  cfg.Brokers,
		Topic:    cfg.Topic,
		GroupID:  cfg.GroupID,
		MinBytes: 1,                // 最小拉取 1 字节
		MaxBytes: 10 * 1024 * 1024, // 最大拉取 10MB
	})

	slog.Info("kafka: 消费者已创建",
		slog.String("topic", cfg.Topic),
		slog.String("group_id", cfg.GroupID),
		slog.Any("brokers", cfg.Brokers),
	)

	return &Consumer{reader: r, topic: cfg.Topic}, nil
}

// NewFilterConsumer 根据 Filter 配置创建消费者（消费 consume_topic）。
func NewFilterConsumer(cfg *config.KafkaFilterConfig) (*Consumer, error) {
	if cfg == nil {
		return nil, fmt.Errorf("kafka: 过滤消费者配置不能为 nil")
	}
	if len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("kafka: brokers 不能为空")
	}
	if cfg.ConsumeTopic == "" {
		return nil, fmt.Errorf("kafka: consume_topic 不能为空")
	}
	if cfg.GroupID == "" {
		return nil, fmt.Errorf("kafka: group_id 不能为空")
	}

	r := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:  cfg.Brokers,
		Topic:    cfg.ConsumeTopic,
		GroupID:  cfg.GroupID,
		MinBytes: 1,
		MaxBytes: 10 * 1024 * 1024,
	})

	slog.Info("kafka: 过滤消费者已创建",
		slog.String("topic", cfg.ConsumeTopic),
		slog.String("group_id", cfg.GroupID),
		slog.Any("brokers", cfg.Brokers),
	)

	return &Consumer{reader: r, topic: cfg.ConsumeTopic}, nil
}

// NewFilterProducer 根据 Filter 配置创建生产者（写入 produce_topic）。
func NewFilterProducer(cfg *config.KafkaFilterConfig) (*Producer, error) {
	if cfg == nil {
		return nil, fmt.Errorf("kafka: 过滤生产者配置不能为 nil")
	}
	if len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("kafka: brokers 不能为空")
	}
	if cfg.ProduceTopic == "" {
		return nil, fmt.Errorf("kafka: produce_topic 不能为空")
	}

	// Filter 生产者使用同步模式确保可靠性
	return NewProducer(&config.KafkaProducerConfig{
		Brokers:         cfg.Brokers,
		Topic:           cfg.ProduceTopic,
		Async:           false,
		BatchSize:       100,
		FlushIntervalMs: 50,
	})
}

// Consume 以阻塞方式持续消费消息，每条消息交给 handler 处理。
// 当 ctx 被取消时退出循环。handler 返回 nil 时自动 commit offset。
func (c *Consumer) Consume(ctx context.Context, handler MessageHandler) error {
	slog.Info("kafka: 开始消费", slog.String("topic", c.topic))

	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			// context 取消属于正常退出
			if ctx.Err() != nil {
				slog.Info("kafka: 消费者收到退出信号", slog.String("topic", c.topic))
				return nil
			}
			slog.Error("kafka: 拉取消息失败",
				slog.String("topic", c.topic),
				slog.String("error", err.Error()),
			)
			continue
		}

		if err := handler(ctx, msg); err != nil {
			slog.Error("kafka: 消息处理失败",
				slog.String("topic", msg.Topic),
				slog.Int("partition", msg.Partition),
				slog.Int64("offset", msg.Offset),
				slog.String("error", err.Error()),
			)
			// 处理失败不 commit，下次重新拉取
			continue
		}

		// 处理成功，commit offset
		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			slog.Error("kafka: commit offset 失败",
				slog.String("topic", msg.Topic),
				slog.Int64("offset", msg.Offset),
				slog.String("error", err.Error()),
			)
		}
	}
}

// Topic 返回消费者订阅的 topic。
func (c *Consumer) Topic() string {
	return c.topic
}

// Close 关闭消费者，释放消费者组资源。
func (c *Consumer) Close() error {
	if c.reader != nil {
		slog.Info("kafka: 关闭消费者", slog.String("topic", c.topic))
		return c.reader.Close()
	}
	return nil
}
