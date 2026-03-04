# Kaho-Stream 开发指南

> 版本: v0.2.0 | 最后更新: 2026-03-04
>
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
│   │   │                         #   含: 弹幕、上传、用户等 handler
│   │   └── middleware/           #   中间件（鉴权、限流、CORS 等）
│   ├── pusher/                   # 推送服务内部逻辑
│   │   ├── consumer/             #   Kafka 消费者
│   │   └── dispatcher/           #   gRPC 推送调度
│   ├── filter/                   # 过滤服务内部逻辑
│   │   ├── matcher/              #   敏感词匹配引擎
│   │   └── blacklist/            #   黑名单管理
│   └── model/                    # 共享数据模型（GORM, DTO 等）
│                                 #   含: user.go, video.go, resource.go
│
├── pkg/                          # 可复用的公共库
│   ├── kafka/                    #   Kafka 客户端封装
│   ├── redis/                    #   Redis 客户端封装
│   ├── mq/                       #   消息队列抽象接口
│   ├── grpcutil/                 #   gRPC 工具（拦截器、连接池等）
│   ├── storage/                  #   静态资源存储抽象层
│   │   ├── github/               #     GitHub 图床实现
│   │   └── oss/                  #     阿里云 OSS 实现
│   ├── logger/                   #   结构化日志
│   └── config/                   #   配置加载（Viper）
│
├── api/                          # API 定义
│   └── proto/                    #   Protobuf 文件
│       └── danmaku.proto         #   弹幕相关消息与服务定义
│
├── configs/                      # 配置文件
│   ├── nginx.conf                # Nginx 反向代理配置
│   ├── gateway.yaml              # 网关服务配置（含 OSS/GitHub 存储配置）
│   ├── pusher.yaml               # 推送服务配置
│   └── filter.yaml               # 过滤服务配置
│
├── deployments/                  # 部署相关
│   ├── docker/                   #   Dockerfile（含 Nginx Dockerfile）
│   ├── docker-compose.yaml       #   本地开发环境编排（含 Nginx 容器）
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
| `pkg/storage/` | 公开 | 存储抽象层，屏蔽 GitHub/OSS 差异，统一上传/删除接口 |
| `api/` | 公开 | 接口契约定义（Protobuf、OpenAPI 等） |
| `configs/` | - | 包含 Nginx 配置和各服务 YAML 配置 |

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

### 2.2 存储层接口规范

`pkg/storage/` 定义统一的存储接口，GitHub 图床和 OSS 各自实现:

```go
// Storage 定义静态资源存储的统一接口。
// 所有存储后端（GitHub 图床、阿里云 OSS）均需实现此接口。
type Storage interface {
    // Upload 上传文件到存储后端，返回访问 URL 和存储元数据。
    Upload(ctx context.Context, req *UploadRequest) (*UploadResult, error)

    // Delete 删除指定的存储对象。
    Delete(ctx context.Context, objectKey string) error

    // PresignPutURL 签发预签名上传 URL（仅 OSS 支持）。
    PresignPutURL(ctx context.Context, req *PresignRequest) (*PresignResult, error)
}
```

调用方（Gateway handler）通过接口编程，不直接依赖具体实现:

```go
// 根据资源类型选择存储后端
func (h *UploadHandler) getStorage(resourceType string) storage.Storage {
    switch resourceType {
    case "avatar", "cover", "emoji":
        return h.githubStorage  // 小图片走 GitHub 图床
    case "video", "attachment":
        return h.ossStorage     // 大文件走 OSS
    default:
        return h.ossStorage     // 兜底走 OSS
    }
}
```

### 2.3 注释规范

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

### 2.4 日志规范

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

### 2.5 配置管理

- 配置文件使用 YAML 格式，放在 `configs/` 目录
- Nginx 配置文件 (`nginx.conf`) 也放在 `configs/` 目录，由 Docker/K8s 挂载
- 支持环境变量覆盖（通过 Viper）
- 敏感信息（OSS AccessKey、GitHub Token、数据库密码）禁止写入配置文件，必须通过环境变量或 K8s Secret 注入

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

# 启动本地基础设施（含 Nginx）
make docker-up

# 停止本地基础设施
make docker-down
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
feat(storage): 实现 GitHub 图床上传接口
feat(gateway): 集成 OSS 预签名上传和回调验证
fix(filter): 修复正则匹配导致的 goroutine 泄漏
fix(nginx): 修复 WebSocket 代理超时断连问题
refactor(pusher): 提取 gRPC 连接池为独立 pkg
docs: 更新部署指南中的 Nginx 和 OSS 配置示例
test(storage): 补充 GitHub/OSS 存储层单元测试
```

## 4. 性能调优建议

### 4.1 Nginx 层

- 开启 `sendfile` 和 `tcp_nopush` 提高静态文件传输效率
- 合理配置 `worker_connections`（建议: 预估最大并发连接数 / worker 进程数）
- WebSocket 场景关闭 `proxy_buffering`，避免消息延迟
- 使用 `keepalive` 指令维持与上游 Gateway 的长连接，减少 TCP 握手开销
- 对 OSS 代理响应设置 `proxy_cache`，缓存热门视频的 GET 请求

### 4.2 Gateway 层

- 使用 `sync.Pool` 复用 WebSocket 读写 buffer，降低 GC 压力
- 合理设置 WebSocket 读写 buffer size（默认 4KB，高流量场景建议 8KB）
- 注意处理 WebSocket 的"惊群效应"：大量连接同时断开重连时的资源竞争
- 心跳检测使用 `time.Ticker` + `SetWriteDeadline`，避免 goroutine 泄漏
- 文件上传使用 OSS 客户端直传模式，Gateway 仅签发预签名 URL，不中转文件流
- 获取客户端真实 IP 时从 `X-Real-IP` / `X-Forwarded-For` 头读取（由 Nginx 注入）

### 4.3 Kafka 层

- 生产者使用异步模式 + 批量发送，提高吞吐
- 消费者合理设置 `max.poll.records`，避免单次处理时间过长导致 rebalance
- 分区数设置为消费者实例数的整数倍

### 4.4 Redis 层

- Pipeline 批量操作替代逐条查询
- 合理设置连接池大小（建议: 并发数 * 1.5）
- 对热 key（如热门视频的观看者集合）做本地缓存

### 4.5 存储层

- GitHub 图床: 注意 API 限流（5000 次/小时），做好限流管控和降级
- OSS: 客户端直传避免 Gateway 带宽瓶颈，签发的预签名 URL 有效期不宜过长（建议 15 分钟）
- 图片建议统一转为 WebP 格式，体积可减少 30%~50%

## 5. 容错设计要点

| 场景 | 策略 |
|------|------|
| Nginx 宕机 | K8s 多副本 + Service，或前置 SLB |
| Kafka 不可用 | Gateway 降级为同步写入 MongoDB |
| Redis 不可用 | Pusher 降级为广播模式 |
| gRPC 调用超时 | 使用 Circuit Breaker（熔断器）模式 |
| MongoDB 写入失败 | 消息保留在 Kafka，恢复后自动追赶 |
| 单 Pod 过载 | K8s HPA 自动扩容 |
| OSS 不可用 | 上传降级提示，已上传资源通过 CDN 缓存继续可访问 |
| GitHub API 限流 | 降级为 OSS 通道，暂存 OSS 后异步迁移 |

## 6. 测试要求

### 6.1 单元测试

- 覆盖所有 `pkg/` 和 `internal/` 中的公共方法
- 使用 table-driven test 风格
- 外部依赖使用 interface + mock（推荐 `gomock` 或 `testify/mock`）
- 存储层测试: `pkg/storage/github/` 和 `pkg/storage/oss/` 使用 mock HTTP server
- 目标覆盖率: > 80%

### 6.2 集成测试

- 放在 `test/integration/` 目录
- 使用 `testcontainers-go` 启动临时 Kafka/Redis/MongoDB 容器
- OSS 集成测试使用阿里云提供的本地模拟器或测试 Bucket
- 通过 build tag `integration` 隔离，避免在 `go test ./...` 时误触发

```bash
# 仅运行集成测试
make test-integration
```
