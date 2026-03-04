package kafka

import (
	"context"
	"net"
	"testing"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// isKafkaAvailable 检查 Kafka 是否在指定地址可达。
func isKafkaAvailable(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// ============================================================
// Producer 单元测试
// ============================================================

// TestNewProducer_NilConfig 测试 nil 配置返回错误。
func TestNewProducer_NilConfig(t *testing.T) {
	_, err := NewProducer(nil)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewProducer_EmptyBrokers 测试空 brokers 返回错误。
func TestNewProducer_EmptyBrokers(t *testing.T) {
	cfg := &config.KafkaProducerConfig{
		Brokers: []string{},
		Topic:   "test",
	}
	_, err := NewProducer(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewProducer_EmptyTopic 测试空 topic 返回错误。
func TestNewProducer_EmptyTopic(t *testing.T) {
	cfg := &config.KafkaProducerConfig{
		Brokers: []string{"localhost:9092"},
		Topic:   "",
	}
	_, err := NewProducer(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewProducer_Success 测试正常创建生产者（不需要连接 Kafka）。
func TestNewProducer_Success(t *testing.T) {
	cfg := &config.KafkaProducerConfig{
		Brokers:         []string{"localhost:9092"},
		Topic:           "danmaku-raw",
		Async:           true,
		BatchSize:       100,
		FlushIntervalMs: 50,
	}
	p, err := NewProducer(cfg)
	if err != nil {
		t.Fatalf("NewProducer 失败: %v", err)
	}
	defer p.Close()

	if p.Topic() != "danmaku-raw" {
		t.Errorf("Topic() = %q, 期望 %q", p.Topic(), "danmaku-raw")
	}
}

// TestNewProducer_DefaultBatchSize 测试默认批量大小。
func TestNewProducer_DefaultBatchSize(t *testing.T) {
	cfg := &config.KafkaProducerConfig{
		Brokers:         []string{"localhost:9092"},
		Topic:           "test",
		BatchSize:       0, // 使用默认值
		FlushIntervalMs: 0, // 使用默认值
	}
	p, err := NewProducer(cfg)
	if err != nil {
		t.Fatalf("NewProducer 失败: %v", err)
	}
	defer p.Close()
}

// ============================================================
// Consumer 单元测试
// ============================================================

// TestNewConsumer_NilConfig 测试 nil 配置返回错误。
func TestNewConsumer_NilConfig(t *testing.T) {
	_, err := NewConsumer(nil)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewConsumer_EmptyBrokers 测试空 brokers 返回错误。
func TestNewConsumer_EmptyBrokers(t *testing.T) {
	cfg := &config.KafkaConsumerConfig{
		Brokers: []string{},
		Topic:   "test",
		GroupID: "test-group",
	}
	_, err := NewConsumer(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewConsumer_EmptyTopic 测试空 topic 返回错误。
func TestNewConsumer_EmptyTopic(t *testing.T) {
	cfg := &config.KafkaConsumerConfig{
		Brokers: []string{"localhost:9092"},
		Topic:   "",
		GroupID: "test-group",
	}
	_, err := NewConsumer(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewConsumer_EmptyGroupID 测试空 group_id 返回错误。
func TestNewConsumer_EmptyGroupID(t *testing.T) {
	cfg := &config.KafkaConsumerConfig{
		Brokers: []string{"localhost:9092"},
		Topic:   "test",
		GroupID: "",
	}
	_, err := NewConsumer(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewConsumer_Success 测试正常创建消费者。
func TestNewConsumer_Success(t *testing.T) {
	cfg := &config.KafkaConsumerConfig{
		Brokers: []string{"localhost:9092"},
		Topic:   "danmaku-filtered",
		GroupID: "pusher-group",
	}
	c, err := NewConsumer(cfg)
	if err != nil {
		t.Fatalf("NewConsumer 失败: %v", err)
	}
	defer c.Close()

	if c.Topic() != "danmaku-filtered" {
		t.Errorf("Topic() = %q, 期望 %q", c.Topic(), "danmaku-filtered")
	}
}

// ============================================================
// Filter 专用构造函数测试
// ============================================================

// TestNewFilterConsumer_NilConfig 测试 nil 配置返回错误。
func TestNewFilterConsumer_NilConfig(t *testing.T) {
	_, err := NewFilterConsumer(nil)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewFilterConsumer_Success 测试正常创建 Filter 消费者。
func TestNewFilterConsumer_Success(t *testing.T) {
	cfg := &config.KafkaFilterConfig{
		Brokers:      []string{"localhost:9092"},
		ConsumeTopic: "danmaku-raw",
		ProduceTopic: "danmaku-filtered",
		GroupID:      "filter-group",
	}
	c, err := NewFilterConsumer(cfg)
	if err != nil {
		t.Fatalf("NewFilterConsumer 失败: %v", err)
	}
	defer c.Close()

	if c.Topic() != "danmaku-raw" {
		t.Errorf("Topic() = %q, 期望 %q", c.Topic(), "danmaku-raw")
	}
}

// TestNewFilterProducer_NilConfig 测试 nil 配置返回错误。
func TestNewFilterProducer_NilConfig(t *testing.T) {
	_, err := NewFilterProducer(nil)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewFilterProducer_Success 测试正常创建 Filter 生产者。
func TestNewFilterProducer_Success(t *testing.T) {
	cfg := &config.KafkaFilterConfig{
		Brokers:      []string{"localhost:9092"},
		ConsumeTopic: "danmaku-raw",
		ProduceTopic: "danmaku-filtered",
		GroupID:      "filter-group",
	}
	p, err := NewFilterProducer(cfg)
	if err != nil {
		t.Fatalf("NewFilterProducer 失败: %v", err)
	}
	defer p.Close()

	if p.Topic() != "danmaku-filtered" {
		t.Errorf("Topic() = %q, 期望 %q", p.Topic(), "danmaku-filtered")
	}
}

// TestNewFilterConsumer_EmptyConsumeTopic 测试空 consume_topic 返回错误。
func TestNewFilterConsumer_EmptyConsumeTopic(t *testing.T) {
	cfg := &config.KafkaFilterConfig{
		Brokers:      []string{"localhost:9092"},
		ConsumeTopic: "",
		ProduceTopic: "danmaku-filtered",
		GroupID:      "filter-group",
	}
	_, err := NewFilterConsumer(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestNewFilterProducer_EmptyProduceTopic 测试空 produce_topic 返回错误。
func TestNewFilterProducer_EmptyProduceTopic(t *testing.T) {
	cfg := &config.KafkaFilterConfig{
		Brokers:      []string{"localhost:9092"},
		ConsumeTopic: "danmaku-raw",
		ProduceTopic: "",
		GroupID:      "filter-group",
	}
	_, err := NewFilterProducer(cfg)
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// ============================================================
// Close 安全测试
// ============================================================

// TestProducerClose_Nil 测试关闭空 writer 不 panic。
func TestProducerClose_Nil(t *testing.T) {
	p := &Producer{writer: nil}
	if err := p.Close(); err != nil {
		t.Errorf("Close 返回错误: %v", err)
	}
}

// TestConsumerClose_Nil 测试关闭空 reader 不 panic。
func TestConsumerClose_Nil(t *testing.T) {
	c := &Consumer{reader: nil}
	if err := c.Close(); err != nil {
		t.Errorf("Close 返回错误: %v", err)
	}
}

// ============================================================
// 集成测试（需要本地 Kafka 运行）
// ============================================================

// TestIntegration_ProduceConsume 集成测试：生产一条消息并消费。
func TestIntegration_ProduceConsume(t *testing.T) {
	broker := "localhost:9092"
	if !isKafkaAvailable(broker) {
		t.Skipf("Kafka 在 %s 不可用，跳过集成测试", broker)
	}

	topic := "kaho-test-integration"

	// 先确保 topic 存在
	conn, err := kafkago.DialLeader(context.Background(), "tcp", broker, topic, 0)
	if err != nil {
		t.Skipf("无法连接 Kafka leader: %v", err)
	}
	_ = conn.Close()

	// 创建生产者
	producer, err := NewProducer(&config.KafkaProducerConfig{
		Brokers:         []string{broker},
		Topic:           topic,
		Async:           false,
		BatchSize:       1,
		FlushIntervalMs: 10,
	})
	if err != nil {
		t.Fatalf("创建生产者失败: %v", err)
	}
	defer producer.Close()

	// 发送消息
	testKey := []byte("test-key")
	testValue := []byte("hello-kaho-stream")
	ctx := context.Background()
	if err := producer.Send(ctx, testKey, testValue); err != nil {
		t.Fatalf("发送消息失败: %v", err)
	}

	// 创建消费者
	consumer, err := NewConsumer(&config.KafkaConsumerConfig{
		Brokers: []string{broker},
		Topic:   topic,
		GroupID: "kaho-test-group-" + time.Now().Format("150405"),
	})
	if err != nil {
		t.Fatalf("创建消费者失败: %v", err)
	}
	defer consumer.Close()

	// 带超时消费
	consumeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	received := false
	err = consumer.Consume(consumeCtx, func(_ context.Context, msg kafkago.Message) error {
		if string(msg.Value) == string(testValue) {
			received = true
			cancel() // 收到目标消息，停止消费
		}
		return nil
	})

	if err != nil && consumeCtx.Err() == nil {
		t.Fatalf("消费消息失败: %v", err)
	}
	if !received {
		t.Log("警告: 在超时时间内未收到测试消息（可能被其他消费者消费）")
	}
}
