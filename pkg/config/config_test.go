package config

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTestYAML 将 YAML 内容写入临时目录并返回文件路径。
func writeTestYAML(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入测试配置文件失败: %v", err)
	}
	return path
}

// TestLoad_GatewayConfig 测试加载 Gateway 配置。
func TestLoad_GatewayConfig(t *testing.T) {
	yaml := `
server:
  http_addr: ":8080"
  ws_path: "/ws/danmaku"
  max_connections: 50000
  read_timeout: 10
  write_timeout: 10
  heartbeat_interval: 30
kafka:
  brokers:
    - "localhost:9092"
  topic: "danmaku-raw"
  async: true
  batch_size: 100
  flush_interval_ms: 50
redis:
  addr: "localhost:6379"
  password: "koyanagi"
  db: 0
  pool_size: 100
grpc:
  addr: ":9080"
  max_recv_msg_size: 4194304
mysql:
  dsn: "KAHO:koyanagi@tcp(localhost:3306)/kaho_stream"
  max_open_conns: 50
  max_idle_conns: 10
  conn_max_lifetime_sec: 3600
storage:
  oss:
    endpoint: "oss-cn-hangzhou.aliyuncs.com"
    bucket: "kaho-stream"
    presign_expire_sec: 900
    max_file_size: 2147483648
    allowed_types:
      - "video/mp4"
  github:
    owner: "yurin-kami"
    repo: "kaho-stream-assets"
    branch: "main"
    cdn_base_url: "https://cdn.jsdelivr.net/gh"
    max_file_size: 5242880
    allowed_types:
      - "image/png"
    repo_size_warn: 838860800
log:
  level: "info"
  format: "json"
  output: "stdout"
  file_path: "logs/gateway.log"
`
	path := writeTestYAML(t, "gateway.yaml", yaml)
	cfg, err := Load[GatewayConfig](path)
	if err != nil {
		t.Fatalf("Load 失败: %v", err)
	}

	// server
	if cfg.Server.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, 期望 %q", cfg.Server.HTTPAddr, ":8080")
	}
	if cfg.Server.MaxConnections != 50000 {
		t.Errorf("MaxConnections = %d, 期望 %d", cfg.Server.MaxConnections, 50000)
	}

	// kafka
	if len(cfg.Kafka.Brokers) != 1 || cfg.Kafka.Brokers[0] != "localhost:9092" {
		t.Errorf("Kafka.Brokers = %v, 期望 [localhost:9092]", cfg.Kafka.Brokers)
	}
	if !cfg.Kafka.Async {
		t.Error("Kafka.Async 应为 true")
	}

	// redis
	if cfg.Redis.Password != "koyanagi" {
		t.Errorf("Redis.Password = %q, 期望 %q", cfg.Redis.Password, "koyanagi")
	}
	if cfg.Redis.PoolSize != 100 {
		t.Errorf("Redis.PoolSize = %d, 期望 %d", cfg.Redis.PoolSize, 100)
	}

	// mysql
	if cfg.MySQL.MaxOpenConns != 50 {
		t.Errorf("MySQL.MaxOpenConns = %d, 期望 %d", cfg.MySQL.MaxOpenConns, 50)
	}

	// storage
	if cfg.Storage.OSS.Bucket != "kaho-stream" {
		t.Errorf("OSS.Bucket = %q, 期望 %q", cfg.Storage.OSS.Bucket, "kaho-stream")
	}
	if cfg.Storage.GitHub.Owner != "yurin-kami" {
		t.Errorf("GitHub.Owner = %q, 期望 %q", cfg.Storage.GitHub.Owner, "yurin-kami")
	}

	// log
	if cfg.Log.Level != "info" {
		t.Errorf("Log.Level = %q, 期望 %q", cfg.Log.Level, "info")
	}
}

// TestLoad_PusherConfig 测试加载 Pusher 配置。
func TestLoad_PusherConfig(t *testing.T) {
	yaml := `
server:
  grpc_addr: ":9090"
kafka:
  brokers:
    - "localhost:9092"
  topic: "danmaku-filtered"
  group_id: "pusher-group"
  max_poll_records: 500
redis:
  addr: "localhost:6379"
  password: "koyanagi"
  db: 0
  pool_size: 50
grpc_client:
  dial_timeout: 5
  load_balancing: true
log:
  level: "info"
  format: "json"
  output: "stdout"
`
	path := writeTestYAML(t, "pusher.yaml", yaml)
	cfg, err := Load[PusherConfig](path)
	if err != nil {
		t.Fatalf("Load 失败: %v", err)
	}

	if cfg.Server.GRPCAddr != ":9090" {
		t.Errorf("Server.GRPCAddr = %q, 期望 %q", cfg.Server.GRPCAddr, ":9090")
	}
	if cfg.Kafka.GroupID != "pusher-group" {
		t.Errorf("Kafka.GroupID = %q, 期望 %q", cfg.Kafka.GroupID, "pusher-group")
	}
	if cfg.GRPCClient.DialTimeout != 5 {
		t.Errorf("GRPCClient.DialTimeout = %d, 期望 %d", cfg.GRPCClient.DialTimeout, 5)
	}
	if !cfg.GRPCClient.LoadBalancing {
		t.Error("GRPCClient.LoadBalancing 应为 true")
	}
}

// TestLoad_FilterConfig 测试加载 Filter 配置。
func TestLoad_FilterConfig(t *testing.T) {
	yaml := `
server:
  grpc_addr: ":9091"
kafka:
  brokers:
    - "localhost:9092"
  consume_topic: "danmaku-raw"
  produce_topic: "danmaku-filtered"
  group_id: "filter-group"
etcd:
  endpoints:
    - "localhost:2379"
  username: "root"
  password: "koyanagi"
  dict_prefix: "/kaho/filter/dict/"
  blacklist_prefix: "/kaho/filter/blacklist/"
  watch_timeout: 0
redis:
  addr: "localhost:6379"
  password: "koyanagi"
  db: 0
  pool_size: 20
log:
  level: "info"
  format: "json"
  output: "stdout"
`
	path := writeTestYAML(t, "filter.yaml", yaml)
	cfg, err := Load[FilterConfig](path)
	if err != nil {
		t.Fatalf("Load 失败: %v", err)
	}

	if cfg.Etcd.Username != "root" {
		t.Errorf("Etcd.Username = %q, 期望 %q", cfg.Etcd.Username, "root")
	}
	if cfg.Etcd.DictPrefix != "/kaho/filter/dict/" {
		t.Errorf("Etcd.DictPrefix = %q, 期望 %q", cfg.Etcd.DictPrefix, "/kaho/filter/dict/")
	}
	if cfg.Kafka.ConsumeTopic != "danmaku-raw" {
		t.Errorf("Kafka.ConsumeTopic = %q, 期望 %q", cfg.Kafka.ConsumeTopic, "danmaku-raw")
	}
	if cfg.Kafka.ProduceTopic != "danmaku-filtered" {
		t.Errorf("Kafka.ProduceTopic = %q, 期望 %q", cfg.Kafka.ProduceTopic, "danmaku-filtered")
	}
}

// TestLoad_EnvOverride 测试环境变量覆盖 YAML 配置。
func TestLoad_EnvOverride(t *testing.T) {
	yaml := `
redis:
  addr: "localhost:6379"
  password: "original"
  db: 0
  pool_size: 10
log:
  level: "info"
  format: "json"
  output: "stdout"
`
	// 定义一个简单的测试结构体
	type SimpleConfig struct {
		Redis RedisConfig `yaml:"redis" mapstructure:"redis"`
		Log   LogConfig   `yaml:"log" mapstructure:"log"`
	}

	path := writeTestYAML(t, "test.yaml", yaml)

	// 设置环境变量覆盖 redis.password
	t.Setenv("KAHO_REDIS_PASSWORD", "overridden")

	cfg, err := Load[SimpleConfig](path)
	if err != nil {
		t.Fatalf("Load 失败: %v", err)
	}

	if cfg.Redis.Password != "overridden" {
		t.Errorf("Redis.Password = %q, 期望环境变量覆盖后为 %q", cfg.Redis.Password, "overridden")
	}
}

// TestLoad_FileNotFound 测试文件不存在时返回错误。
func TestLoad_FileNotFound(t *testing.T) {
	_, err := Load[GatewayConfig]("/nonexistent/path/config.yaml")
	if err == nil {
		t.Fatal("期望返回错误，实际返回 nil")
	}
}

// TestMustLoad_Panic 测试 MustLoad 在错误时 panic。
func TestMustLoad_Panic(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("期望 MustLoad 触发 panic，但没有")
		}
	}()
	MustLoad[GatewayConfig]("/nonexistent/path/config.yaml")
}

// TestLoad_RealGatewayYAML 测试加载真实的 gateway.yaml 配置文件。
func TestLoad_RealGatewayYAML(t *testing.T) {
	// 定位到项目根目录的 configs/gateway.yaml
	path := filepath.Join("..", "..", "configs", "gateway.yaml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("configs/gateway.yaml 不存在，跳过集成测试")
	}

	cfg, err := Load[GatewayConfig](path)
	if err != nil {
		t.Fatalf("加载 gateway.yaml 失败: %v", err)
	}

	// 验证关键字段
	if cfg.Server.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, 期望 %q", cfg.Server.HTTPAddr, ":8080")
	}
	if cfg.Redis.Password != "koyanagi" {
		t.Errorf("Redis.Password = %q, 期望 %q", cfg.Redis.Password, "koyanagi")
	}
	if cfg.Storage.OSS.Endpoint != "s3.cstcloud.cn" {
		t.Errorf("OSS.Endpoint = %q, 期望 %q", cfg.Storage.OSS.Endpoint, "s3.cstcloud.cn")
	}
}

// TestLoad_RealPusherYAML 测试加载真实的 pusher.yaml 配置文件。
func TestLoad_RealPusherYAML(t *testing.T) {
	path := filepath.Join("..", "..", "configs", "pusher.yaml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("configs/pusher.yaml 不存在，跳过集成测试")
	}

	cfg, err := Load[PusherConfig](path)
	if err != nil {
		t.Fatalf("加载 pusher.yaml 失败: %v", err)
	}

	if cfg.Server.GRPCAddr != ":9090" {
		t.Errorf("Server.GRPCAddr = %q, 期望 %q", cfg.Server.GRPCAddr, ":9090")
	}
	if cfg.Redis.Password != "koyanagi" {
		t.Errorf("Redis.Password = %q, 期望 %q", cfg.Redis.Password, "koyanagi")
	}
}

// TestLoad_RealFilterYAML 测试加载真实的 filter.yaml 配置文件。
func TestLoad_RealFilterYAML(t *testing.T) {
	path := filepath.Join("..", "..", "configs", "filter.yaml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("configs/filter.yaml 不存在，跳过集成测试")
	}

	cfg, err := Load[FilterConfig](path)
	if err != nil {
		t.Fatalf("加载 filter.yaml 失败: %v", err)
	}

	if cfg.Etcd.Password != "koyanagi" {
		t.Errorf("Etcd.Password = %q, 期望 %q", cfg.Etcd.Password, "koyanagi")
	}
	if cfg.Kafka.ConsumeTopic != "danmaku-raw" {
		t.Errorf("Kafka.ConsumeTopic = %q, 期望 %q", cfg.Kafka.ConsumeTopic, "danmaku-raw")
	}
}
