# Kaho-Stream 开发指南

> 本文档面向开发者，描述项目结构、代码规范、开发流程和最佳实践。

## 1. 项目结构

```
Kaho-Stream/
├── cmd/                          # 各服务入口
│   ├── gateway/                  # 接入层网关
│   ├── pusher/                   # 推送服务
│   └── filter/                   # 过滤服务
│
├── internal/                     # 私有应用代码（不对外暴露）
│   ├── gateway/                  # 网关服务内部逻辑
│   │   ├── handler/              #   HTTP/WebSocket 处理器
│   │   └── middleware/           #   中间件（鉴权、限流等）
│   ├── pusher/                   # 推送服务内部逻辑
│   │   ├── consumer/             #   Kafka 消费者
│   │   └── dispatcher/           #   gRPC 推送调度
│   ├── filter/                   # 过滤服务内部逻辑
│   │   ├── matcher/              #   敏感词匹配引擎
│   │   └── blacklist/            #   黑名单管理
│   └── model/                    # 共享数据模型（GORM, DTO 等）
│
├── pkg/                          # 可复用的公共库
│   ├── kafka/                    #   Kafka 客户端封装
│   ├── redis/                    #   Redis 客户端封装
│   ├── mq/                       #   消息队列抽象接口
│   ├── grpcutil/                 #   gRPC 工具（拦截器、连接池等）
│   ├── logger/                   #   结构化日志
│   └── config/                   #   配置加载（Viper）
│
├── api/                          # API 定义
│   └── proto/                    #   Protobuf 文件
│       └── danmaku.proto         #   弹幕相关消息与服务定义
│
├── configs/                      # 配置文件
│   ├── gateway.yaml
│   ├── pusher.yaml
│   └── filter.yaml
│
├── deployments/                  # 部署相关
│   ├── docker/                   #   Dockerfile
│   ├── docker-compose.yaml       #   本地开发环境编排
│   └── k8s/                      #   Kubernetes manifests
│
├── scripts/                      # 辅助脚本（数据库迁移等）
├── test/                         # 集成测试
│   └── integration/
├── docs/                         # 项目文档
│
├── go.mod
├── Makefile
└── .gitignore
```

### 目录约定

| 目录 | 可见性 | 说明 |
|------|--------|------|
| `cmd/` | - | 每个子目录对应一个可执行文件，仅包含 `main.go` |
| `internal/` | 包级私有 | Go 编译器保证此目录下的代码不被外部模块导入 |
| `pkg/` | 公开 | 可被其他项目复用的通用库 |
| `api/` | 公开 | 接口契约定义（Protobuf、OpenAPI 等） |

## 2. 代码规范

### 2.1 Go 编码风格

- **格式化**: 必须通过 `gofmt` / `goimports` 格式化
- **静态分析**: 通过 `go vet` 和 `golangci-lint` 检查
- **命名规范**:
  - 包名使用小写单词，不用下划线：`grpcutil` 而非 `grpc_util`
  - 接口名使用动词或 `-er` 后缀：`Reader`, `Dispatcher`
  - 导出函数使用 PascalCase，私有函数使用 camelCase
- **错误处理**:
  - 不使用 `panic` 处理业务错误
  - 使用 `fmt.Errorf("xxx: %w", err)` 包装错误，保留错误链
  - 自定义错误类型实现 `error` 接口

### 2.2 注释规范

```go
// Dispatcher 负责将过滤后的弹幕精准推送到目标网关节点。
//
// 它从 Redis 中读取用户路由信息，确定弹幕需要推送到哪些 Gateway Pod，
// 然后通过 gRPC 批量发送。
type Dispatcher struct {
    // ...
}

// PushToGateway 将弹幕推送到指定的网关节点。
// 如果目标节点不可达，会将失败的用户 ID 记录到返回值中。
func (d *Dispatcher) PushToGateway(ctx context.Context, danmaku *pb.Danmaku, userIDs []int64) (failedIDs []int64, err error) {
    // ...
}
```

### 2.3 日志规范

使用结构化日志（推荐 `slog` 或 `zap`），禁止使用 `fmt.Println` 打印日志：

```go
// 正确
logger.Info("弹幕推送完成",
    slog.String("video_id", videoID),
    slog.Int("success_count", successCount),
    slog.Duration("latency", latency),
)

// 错误
fmt.Printf("推送完成: video=%s, count=%d\n", videoID, successCount)
```

### 2.4 配置管理

- 配置文件使用 YAML 格式，放在 `configs/` 目录
- 支持环境变量覆盖（通过 Viper）
- 敏感信息（密码、密钥）禁止写入配置文件，必须通过环境变量或 Secret 注入

## 3. 开发流程

### 3.1 日常开发命令

```bash
# 查看所有可用命令
make help

# 格式化代码
make fmt

# 静态分析
make vet

# 运行 Lint 检查
make lint

# 运行单元测试
make test

# 运行测试并生成覆盖率报告
make test-cover

# 构建所有服务
make build

# 生成 Protobuf 代码
make proto

# 整理依赖
make tidy
```

### 3.2 Git 工作流

采用 Feature Branch 工作流：

```
main (保护分支)
  └── feature/add-hype-point      # 功能分支
  └── fix/websocket-heartbeat     # 修复分支
  └── refactor/kafka-consumer     # 重构分支
```

分支命名规范：
- `feature/*` - 新功能
- `fix/*` - Bug 修复
- `refactor/*` - 代码重构
- `docs/*` - 文档更新
- `test/*` - 测试相关

提交信息规范（Conventional Commits）：
```
feat(gateway): 实现 WebSocket 心跳检测机制
fix(filter): 修复正则匹配导致的 goroutine 泄漏
refactor(pusher): 提取 gRPC 连接池为独立 pkg
docs: 更新部署指南中的 K8s 配置示例
test(gateway): 补充 WebSocket handler 单元测试
```

## 4. 性能调优建议

### 4.1 Gateway 层

- 使用 `sync.Pool` 复用 WebSocket 读写 buffer，降低 GC 压力
- 合理设置 WebSocket 读写 buffer size（默认 4KB，高流量场景建议 8KB）
- 注意处理 WebSocket 的"惊群效应"：大量连接同时断开重连时的资源竞争
- 心跳检测使用 `time.Ticker` + `SetWriteDeadline`，避免 goroutine 泄漏

### 4.2 Kafka 层

- 生产者使用异步模式 + 批量发送，提高吞吐
- 消费者合理设置 `max.poll.records`，避免单次处理时间过长导致 rebalance
- 分区数设置为消费者实例数的整数倍

### 4.3 Redis 层

- Pipeline 批量操作替代逐条查询
- 合理设置连接池大小（建议: 并发数 * 1.5）
- 对热 key（如热门视频的观看者集合）做本地缓存

## 5. 容错设计要点

| 场景 | 策略 |
|------|------|
| Kafka 不可用 | Gateway 降级为同步写入 MongoDB |
| Redis 不可用 | Pusher 降级为广播模式 |
| gRPC 调用超时 | 使用 Circuit Breaker（熔断器）模式 |
| MongoDB 写入失败 | 消息保留在 Kafka，恢复后自动追赶 |
| 单 Pod 过载 | K8s HPA 自动扩容 |

## 6. 测试要求

### 6.1 单元测试

- 覆盖所有 `pkg/` 和 `internal/` 中的公共方法
- 使用 table-driven test 风格
- 外部依赖使用 interface + mock（推荐 `gomock` 或 `testify/mock`）
- 目标覆盖率: > 80%

### 6.2 集成测试

- 放在 `test/integration/` 目录
- 使用 `testcontainers-go` 启动临时 Kafka/Redis/MongoDB 容器
- 通过 build tag `integration` 隔离，避免在 `go test ./...` 时误触发

```bash
# 仅运行集成测试
make test-integration
```
