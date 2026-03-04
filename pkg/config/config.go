// Package config 提供基于 Viper 的 YAML 配置加载。
//
// 设计原则:
//   - 泛型 Load 函数，一行代码加载任意服务配置
//   - 支持环境变量覆盖（前缀 KAHO，层级用 _ 分隔）
//   - 公共子配置结构体在此包统一定义，各服务复用
//
// 使用方式:
//
//	cfg, err := config.Load[config.GatewayConfig]("configs/gateway.yaml")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	// cfg.Redis.Addr, cfg.Kafka.Brokers, cfg.Log.Level ...
package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// ============================================================
// 泛型加载函数
// ============================================================

// Load 从指定 YAML 文件加载配置并反序列化到 T。
// 环境变量覆盖规则: 前缀 KAHO，层级以 _ 分隔。
// 例如 KAHO_REDIS_ADDR 会覆盖 yaml 中的 redis.addr 字段。
func Load[T any](path string) (*T, error) {
	v := viper.New()

	v.SetConfigFile(path)

	// 环境变量覆盖: KAHO_REDIS_ADDR → redis.addr
	v.SetEnvPrefix("KAHO")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("config: 读取配置文件 %s 失败: %w", path, err)
	}

	var cfg T
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("config: 反序列化配置失败: %w", err)
	}
	return &cfg, nil
}

// MustLoad 与 Load 相同，但遇到错误时 panic。
// 适用于 main 函数中初始化配置。
func MustLoad[T any](path string) *T {
	cfg, err := Load[T](path)
	if err != nil {
		panic(err)
	}
	return cfg
}

// ============================================================
// 公共子配置结构体
// ============================================================

// RedisConfig Redis 连接配置，对应各服务 YAML 中的 redis 段。
type RedisConfig struct {
	Addr     string `yaml:"addr" mapstructure:"addr"`
	Password string `yaml:"password" mapstructure:"password"`
	DB       int    `yaml:"db" mapstructure:"db"`
	PoolSize int    `yaml:"pool_size" mapstructure:"pool_size"`
}

// KafkaProducerConfig Kafka 生产者配置（Gateway 使用）。
type KafkaProducerConfig struct {
	Brokers         []string `yaml:"brokers" mapstructure:"brokers"`
	Topic           string   `yaml:"topic" mapstructure:"topic"`
	Async           bool     `yaml:"async" mapstructure:"async"`
	BatchSize       int      `yaml:"batch_size" mapstructure:"batch_size"`
	FlushIntervalMs int      `yaml:"flush_interval_ms" mapstructure:"flush_interval_ms"`
}

// KafkaConsumerConfig Kafka 消费者配置（Pusher 使用）。
type KafkaConsumerConfig struct {
	Brokers        []string `yaml:"brokers" mapstructure:"brokers"`
	Topic          string   `yaml:"topic" mapstructure:"topic"`
	GroupID        string   `yaml:"group_id" mapstructure:"group_id"`
	MaxPollRecords int      `yaml:"max_poll_records" mapstructure:"max_poll_records"`
}

// KafkaFilterConfig Kafka 过滤服务配置（Filter 同时消费和生产）。
type KafkaFilterConfig struct {
	Brokers      []string `yaml:"brokers" mapstructure:"brokers"`
	ConsumeTopic string   `yaml:"consume_topic" mapstructure:"consume_topic"`
	ProduceTopic string   `yaml:"produce_topic" mapstructure:"produce_topic"`
	GroupID      string   `yaml:"group_id" mapstructure:"group_id"`
}

// EtcdConfig etcd 连接配置（Filter 使用）。
type EtcdConfig struct {
	Endpoints       []string `yaml:"endpoints" mapstructure:"endpoints"`
	Username        string   `yaml:"username" mapstructure:"username"`
	Password        string   `yaml:"password" mapstructure:"password"`
	DictPrefix      string   `yaml:"dict_prefix" mapstructure:"dict_prefix"`
	BlacklistPrefix string   `yaml:"blacklist_prefix" mapstructure:"blacklist_prefix"`
	WatchTimeout    int      `yaml:"watch_timeout" mapstructure:"watch_timeout"`
}

// MySQLConfig MySQL 连接配置（Gateway 使用）。
type MySQLConfig struct {
	DSN                string `yaml:"dsn" mapstructure:"dsn"`
	MaxOpenConns       int    `yaml:"max_open_conns" mapstructure:"max_open_conns"`
	MaxIdleConns       int    `yaml:"max_idle_conns" mapstructure:"max_idle_conns"`
	ConnMaxLifetimeSec int    `yaml:"conn_max_lifetime_sec" mapstructure:"conn_max_lifetime_sec"`
}

// MongoConfig MongoDB 连接配置（弹幕存储）。
type MongoConfig struct {
	URI      string `yaml:"uri" mapstructure:"uri"`
	Database string `yaml:"database" mapstructure:"database"`
}

// GRPCServerConfig gRPC 服务端配置。
type GRPCServerConfig struct {
	Addr           string `yaml:"addr" mapstructure:"addr"`
	MaxRecvMsgSize int    `yaml:"max_recv_msg_size" mapstructure:"max_recv_msg_size"`
}

// GRPCClientConfig gRPC 客户端配置（Pusher 连接 Gateway 使用）。
type GRPCClientConfig struct {
	DialTimeout   int  `yaml:"dial_timeout" mapstructure:"dial_timeout"`
	LoadBalancing bool `yaml:"load_balancing" mapstructure:"load_balancing"`
}

// LogConfig 日志配置，对应各服务 YAML 中的 log 段。
// 与 pkg/logger.Config 保持字段一致。
type LogConfig struct {
	Level    string `yaml:"level" mapstructure:"level"`
	Format   string `yaml:"format" mapstructure:"format"`
	Output   string `yaml:"output" mapstructure:"output"`
	FilePath string `yaml:"file_path" mapstructure:"file_path"`
}

// OSSConfig 阿里云 OSS 配置。
type OSSConfig struct {
	Endpoint         string   `yaml:"endpoint" mapstructure:"endpoint"`
	Bucket           string   `yaml:"bucket" mapstructure:"bucket"`
	AccessKeyID      string   `yaml:"access_key_id" mapstructure:"access_key_id"`
	AccessKeySecret  string   `yaml:"access_key_secret" mapstructure:"access_key_secret"`
	PresignExpireSec int      `yaml:"presign_expire_sec" mapstructure:"presign_expire_sec"`
	CallbackURL      string   `yaml:"callback_url" mapstructure:"callback_url"`
	MaxFileSize      int64    `yaml:"max_file_size" mapstructure:"max_file_size"`
	AllowedTypes     []string `yaml:"allowed_types" mapstructure:"allowed_types"`
}

// GitHubConfig GitHub 图床配置。
type GitHubConfig struct {
	Owner        string   `yaml:"owner" mapstructure:"owner"`
	Repo         string   `yaml:"repo" mapstructure:"repo"`
	Branch       string   `yaml:"branch" mapstructure:"branch"`
	Token        string   `yaml:"token" mapstructure:"token"`
	CDNBaseURL   string   `yaml:"cdn_base_url" mapstructure:"cdn_base_url"`
	MaxFileSize  int64    `yaml:"max_file_size" mapstructure:"max_file_size"`
	AllowedTypes []string `yaml:"allowed_types" mapstructure:"allowed_types"`
	RepoSizeWarn int64    `yaml:"repo_size_warn" mapstructure:"repo_size_warn"`
}

// StorageConfig 静态资源存储配置（OSS + GitHub 图床）。
type StorageConfig struct {
	OSS    OSSConfig    `yaml:"oss" mapstructure:"oss"`
	GitHub GitHubConfig `yaml:"github" mapstructure:"github"`
}

// ============================================================
// 服务级配置结构体
// ============================================================

// GatewayServerConfig Gateway 服务的 server 段配置。
type GatewayServerConfig struct {
	HTTPAddr          string `yaml:"http_addr" mapstructure:"http_addr"`
	WSPath            string `yaml:"ws_path" mapstructure:"ws_path"`
	MaxConnections    int    `yaml:"max_connections" mapstructure:"max_connections"`
	ReadTimeout       int    `yaml:"read_timeout" mapstructure:"read_timeout"`
	WriteTimeout      int    `yaml:"write_timeout" mapstructure:"write_timeout"`
	HeartbeatInterval int    `yaml:"heartbeat_interval" mapstructure:"heartbeat_interval"`
}

// GatewayConfig Gateway 网关服务的完整配置。
type GatewayConfig struct {
	Server  GatewayServerConfig `yaml:"server" mapstructure:"server"`
	Kafka   KafkaProducerConfig `yaml:"kafka" mapstructure:"kafka"`
	Redis   RedisConfig         `yaml:"redis" mapstructure:"redis"`
	GRPC    GRPCServerConfig    `yaml:"grpc" mapstructure:"grpc"`
	MySQL   MySQLConfig         `yaml:"mysql" mapstructure:"mysql"`
	MongoDB MongoConfig         `yaml:"mongodb" mapstructure:"mongodb"`
	Storage StorageConfig       `yaml:"storage" mapstructure:"storage"`
	Log     LogConfig           `yaml:"log" mapstructure:"log"`
}

// PusherServerConfig Pusher 服务的 server 段配置。
type PusherServerConfig struct {
	GRPCAddr string `yaml:"grpc_addr" mapstructure:"grpc_addr"`
}

// PusherConfig Pusher 推送服务的完整配置。
type PusherConfig struct {
	Server     PusherServerConfig  `yaml:"server" mapstructure:"server"`
	Kafka      KafkaConsumerConfig `yaml:"kafka" mapstructure:"kafka"`
	Redis      RedisConfig         `yaml:"redis" mapstructure:"redis"`
	GRPCClient GRPCClientConfig    `yaml:"grpc_client" mapstructure:"grpc_client"`
	Log        LogConfig           `yaml:"log" mapstructure:"log"`
}

// FilterServerConfig Filter 服务的 server 段配置。
type FilterServerConfig struct {
	GRPCAddr string `yaml:"grpc_addr" mapstructure:"grpc_addr"`
}

// FilterConfig Filter 过滤服务的完整配置。
type FilterConfig struct {
	Server FilterServerConfig `yaml:"server" mapstructure:"server"`
	Kafka  KafkaFilterConfig  `yaml:"kafka" mapstructure:"kafka"`
	Etcd   EtcdConfig         `yaml:"etcd" mapstructure:"etcd"`
	Redis  RedisConfig        `yaml:"redis" mapstructure:"redis"`
	Log    LogConfig          `yaml:"log" mapstructure:"log"`
}
