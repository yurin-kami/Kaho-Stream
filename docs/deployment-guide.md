# Kaho-Stream 部署指南

> 版本: v0.2.0 | 最后更新: 2026-03-04

## 1. 环境要求

### 1.1 开发环境

| 工具               | 最低版本 | 用途              |
| ------------------ | -------- | ----------------- |
| Go                 | 1.25+    | 编译构建          |
| Docker             | 24.0+    | 容器化            |
| Docker Compose     | 2.20+    | 本地编排          |
| protoc             | 3.21+    | Protobuf 编译     |
| protoc-gen-go      | latest   | Go Protobuf 插件  |
| protoc-gen-go-grpc | latest   | Go gRPC 插件      |
| Make               | 4.0+     | 构建管理          |
| Nginx              | 1.25+    | 反向代理（本地可选）|

### 1.2 外部依赖服务

| 服务           | 推荐版本 | 说明                       |
| -------------- | -------- | -------------------------- |
| Nginx          | 1.25+    | 反向代理 / TLS 终止        |
| Kafka          | 3.6+     | 消息队列                   |
| Redis          | 7.0+     | 缓存与路由表               |
| MySQL          | 8.0+     | 元数据存储                 |
| MongoDB        | 7.0+     | 弹幕存储                   |
| etcd           | 3.5+     | 配置中心                   |
| 阿里云 OSS     | -        | 大文件对象存储             |
| GitHub API     | v3       | 图床存储                   |

---

## 2. 本地开发环境

### 2.1 快速启动

```bash
# 1. 克隆项目
git clone https://github.com/yurin-kami/Kaho-Stream.git
cd Kaho-Stream

# 2. 启动基础设施（Nginx, Kafka, Redis, MySQL, MongoDB, etcd）
make docker-up

# 3. 生成 Protobuf 代码
make proto

# 4. 整理依赖
make tidy

# 5. 构建所有服务
make build

# 6. 分别启动各服务（不同终端窗口）
./bin/gateway
./bin/filter
./bin/pusher
```

> 本地开发时 Nginx 由 Docker Compose 统一管理，无需手动安装。

### 2.2 Docker Compose 架构

`deployments/docker-compose.yaml` 包含以下服务:

```
+----------------------------------------------------------+
|                 Docker Compose Network                    |
|                                                          |
|  +----------+                                            |
|  |  Nginx   |  :80 / :443  (对外唯一入口)                |
|  |  proxy   |  → gateway:8080 (HTTP/WS 反向代理)         |
|  +----------+                                            |
|                                                          |
|  +---------+  +-------+  +-------+  +------+  +------+  |
|  |  Kafka  |  | Redis |  | MySQL |  | Mongo|  | etcd |  |
|  |  :9092  |  | :6379 |  | :3306 |  |:27017|  | :2379|  |
|  +---------+  +-------+  +-------+  +------+  +------+  |
+----------------------------------------------------------+
```

### 2.3 环境变量

每个服务支持通过环境变量覆盖配置文件中的参数，格式为 `KAHO_{SERVICE}_{KEY}`:

```bash
# Gateway 示例
export KAHO_GATEWAY_HTTP_ADDR=":8080"
export KAHO_GATEWAY_KAFKA_BROKERS="kafka:9092"
export KAHO_GATEWAY_REDIS_ADDR="redis:6379"

# 存储相关（敏感信息，必须通过环境变量注入）
export KAHO_STORAGE_OSS_ACCESS_KEY_ID="your-access-key"
export KAHO_STORAGE_OSS_ACCESS_KEY_SECRET="your-secret"
export KAHO_STORAGE_GITHUB_TOKEN="ghp_xxxxxxxxxxxx"
```

---

## 3. Nginx 配置

### 3.1 核心配置说明

Nginx 作为系统唯一对外入口，负责 TLS 终止、路由分发和负载均衡。配置文件位于 `configs/nginx.conf`。

**关键路由规则:**

| 路径             | 后端                    | 说明                                 |
| ---------------- | ----------------------- | ------------------------------------ |
| `/api/*`         | Gateway HTTP `:8080`    | REST API（负载均衡）                 |
| `/ws/*`          | Gateway WS `:8080`      | WebSocket 连接（IP Hash 保持会话）   |
| `/static/avatar/*` | jsDelivr CDN         | GitHub 图床 302 重定向               |
| `/static/cover/*`  | jsDelivr CDN         | GitHub 图床 302 重定向               |
| `/static/video/*`  | OSS 域名              | 反向代理至阿里云 OSS                 |
| `/healthz`       | Nginx 自身              | 健康检查                             |

### 3.2 WebSocket 代理要点

```nginx
# WebSocket 连接升级配置
location /ws/ {
    proxy_pass http://gateway_ws;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";

    # 关键: 超时设置为心跳间隔的 2~3 倍
    proxy_read_timeout 90s;
    proxy_send_timeout 90s;

    # 关闭代理缓冲，确保实时推送
    proxy_buffering off;
}
```

### 3.3 静态资源代理

```nginx
# GitHub 图床 → jsDelivr CDN 重定向
location /static/avatar/ {
    rewrite ^/static/avatar/(.*)$ https://cdn.jsdelivr.net/gh/{owner}/{repo}@main/avatar/$1 redirect;
}

# OSS 大文件反向代理
location /static/video/ {
    proxy_pass https://{bucket}.oss-cn-hangzhou.aliyuncs.com/video/;
    proxy_set_header Host {bucket}.oss-cn-hangzhou.aliyuncs.com;
}
```

### 3.4 本地开发 vs 生产环境

| 配置项         | 本地开发                  | 生产环境                           |
| -------------- | ------------------------- | ---------------------------------- |
| TLS            | 不启用（HTTP 明文）       | 启用 (Let's Encrypt / 购买证书)    |
| 证书           | -                         | `/etc/nginx/ssl/`                  |
| upstream 数量  | 1 个 Gateway 实例          | 多个 Pod (由 K8s Service 管理)     |
| 静态资源       | 代理至外部 CDN/OSS         | 同左                               |
| 限流           | 宽松或关闭                | 严格限制 (limit_req/limit_conn)    |

---

## 4. Docker 镜像构建

### 4.1 多阶段构建

每个服务使用多阶段构建以最小化镜像体积:

```dockerfile
# Stage 1: 编译（使用完整 Go 镜像）
FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/service ./cmd/{service}

# Stage 2: 运行（使用最小化基础镜像）
FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
COPY --from=builder /bin/service /usr/local/bin/service
COPY configs/{service}.yaml /etc/kaho/config.yaml
EXPOSE {port}
ENTRYPOINT ["service"]
```

### 4.2 构建命令

```bash
# 构建所有服务镜像
make docker-build

# 构建单个服务
docker build -t kaho-stream-gateway:latest \
  -f deployments/docker/gateway.Dockerfile .
```

---

## 5. Kubernetes 生产部署

### 5.1 部署架构

```
                     Internet
                        |
                  +-----v------+
                  | SLB / CLB  |  云厂商负载均衡 (可选)
                  +-----+------+
                        |
              +---------v----------+
              |   Nginx Ingress    |  K8s Ingress Controller
              |   (TLS 终止)       |  或独立 Nginx Deployment
              +---------+----------+
                        |
        +---------------+---------------+
        |               |               |
   +----v----+    +-----v-----+   +-----v-----+
   | Gateway |    |  Filter   |   |  Pusher   |
   | Deploy  |    |  Deploy   |   |  Deploy   |
   | (HPA)   |    |  (HPA)    |   |  (HPA)    |
   | 3~50    |    |  2~20     |   |  2~20     |
   +---------+    +-----------+   +-----------+
```

### 5.2 HPA 水平自动扩缩容

| 服务    | 扩缩指标                   | 最小副本 | 最大副本 |
| ------- | -------------------------- | -------- | -------- |
| Nginx   | 请求 QPS / CPU             | 2        | 10       |
| Gateway | WebSocket 连接数 / CPU     | 3        | 50       |
| Filter  | Kafka Consumer Lag / CPU   | 2        | 20       |
| Pusher  | Kafka Consumer Lag / CPU   | 2        | 20       |

### 5.3 健康检查

每个服务需实现以下端点:

| 端点       | 用途                    | 检查内容                              |
| ---------- | ----------------------- | ------------------------------------- |
| `/healthz` | 存活探针 (Liveness)     | 进程存活                              |
| `/readyz`  | 就绪探针 (Readiness)    | 依赖服务连通性（Redis, Kafka 等）     |

Nginx 的健康检查:
```nginx
location /healthz {
    access_log off;
    return 200 "ok\n";
}
```

### 5.4 部署命令

```bash
# 创建命名空间
kubectl create namespace kaho-stream

# 创建 ConfigMap（Nginx 配置 + 服务配置）
kubectl create configmap nginx-config \
  --from-file=configs/nginx.conf -n kaho-stream
kubectl create configmap gateway-config \
  --from-file=configs/gateway.yaml -n kaho-stream

# 创建 Secret（敏感信息）
kubectl create secret generic db-credentials \
  --from-literal=mysql-password=xxx \
  --from-literal=redis-password=xxx -n kaho-stream
kubectl create secret generic storage-credentials \
  --from-literal=oss-access-key-id=xxx \
  --from-literal=oss-access-key-secret=xxx \
  --from-literal=github-token=ghp_xxx -n kaho-stream

# 应用所有 K8s 配置
kubectl apply -f deployments/k8s/ -n kaho-stream

# 检查部署状态
kubectl get pods -l app=kaho-stream -n kaho-stream

# 查看 HPA 状态
kubectl get hpa -n kaho-stream
```

---

## 6. OSS 配置

### 6.1 Bucket 配置

| 配置项         | 推荐值                                   |
| -------------- | ---------------------------------------- |
| Bucket 名称    | `kaho-stream`                            |
| 地域           | 与 K8s 集群同地域（如 `oss-cn-hangzhou`）|
| 访问权限       | `private`（通过预签名 URL 或 CDN 访问）  |
| 存储类型       | 标准存储                                 |
| 版本控制       | 关闭（节省成本）                         |

### 6.2 CORS 配置

客户端直传 OSS 需要配置跨域:

| 配置项           | 值                            |
| ---------------- | ----------------------------- |
| 允许来源         | `https://{domain}`            |
| 允许方法         | `PUT, POST, GET, HEAD`        |
| 允许头           | `Content-Type, Authorization` |
| 暴露头           | `ETag, x-oss-request-id`     |
| 缓存时间         | `3600`                        |

### 6.3 生命周期规则

| 规则             | 条件                           | 操作           |
| ---------------- | ------------------------------ | -------------- |
| 临时文件清理     | 前缀 `tmp/`，创建 1 天后      | 自动删除       |
| 低频访问降级     | 前缀 `video/`，90 天未访问    | 转为低频存储   |

### 6.4 回调配置

OSS 上传完成后回调 Gateway:

```json
{
  "callbackUrl": "https://{domain}/api/v1/upload/callback",
  "callbackBody": "{\"resource_id\":${x:resource_id},\"bucket\":${bucket},\"object\":${object},\"size\":${size},\"etag\":${etag}}",
  "callbackBodyType": "application/json"
}
```

---

## 7. GitHub 图床配置

### 7.1 仓库设置

| 配置项         | 推荐值                                |
| -------------- | ------------------------------------- |
| 仓库名称       | `kaho-stream-assets`                  |
| 可见性         | `public`（jsDelivr CDN 仅支持公开仓库）|
| 默认分支       | `main`                                |
| 容量警戒线     | 800MB（接近 1GB 时新建仓库）          |

### 7.2 Personal Access Token

需要的权限范围:
- `repo` (完整仓库访问权限)

> Token 作为 Secret 注入，禁止硬编码在代码或配置文件中。

### 7.3 目录结构约定

```
kaho-stream-assets/
├── avatar/           # 用户头像
│   └── {uid}/
│       └── {timestamp}_{hash}.webp
├── cover/            # 视频封面
│   └── {video_id}/
│       └── {timestamp}_{hash}.webp
└── emoji/            # 表情包
    └── {name}.webp
```

### 7.4 CDN 访问格式

```
https://cdn.jsdelivr.net/gh/{owner}/kaho-stream-assets@main/{path}
```

> jsDelivr 对单文件有 50MB 限制，但图床场景下文件均 ≤ 5MB，无需担心。

---

## 8. CI/CD 流水线

### 8.1 GitHub Actions 工作流

```
push/PR -> Lint -> Test -> Build -> Security Scan -> Docker Build -> Deploy
```

各阶段说明:

1. **Lint**: `golangci-lint run`
2. **Test**: `go test ./... -race -coverprofile=coverage.out`
3. **Build**: 编译所有服务二进制
4. **Security**: 依赖漏洞扫描 (`trivy` / `govulncheck`)
5. **Docker Build**: 多阶段构建镜像（含 Nginx 镜像）
6. **Deploy**: 推送镜像并更新 K8s Deployment

---

## 9. 监控与可观测性

### 9.1 推荐方案

| 维度             | 工具                   | 说明                              |
| ---------------- | ---------------------- | --------------------------------- |
| 指标 (Metrics)   | Prometheus + Grafana   | 服务 QPS、延迟、连接数            |
| 日志 (Logging)   | ELK / Loki             | 结构化日志收集与检索              |
| 链路 (Tracing)   | Jaeger / OpenTelemetry | 弹幕全链路追踪                    |

### 9.2 关键监控指标

- **Nginx**: 请求 QPS、4xx/5xx 错误率、活跃连接数、上游响应时间
- **Gateway**: 活跃 WebSocket 连接数、弹幕接收 QPS、Kafka 写入延迟
- **Filter**: Kafka Consumer Lag、过滤命中率、处理延迟
- **Pusher**: Kafka Consumer Lag、gRPC 推送成功率、推送延迟
- **存储**: OSS 上传成功率、GitHub API 调用次数/剩余配额
- **整体**: 端到端弹幕延迟（从发送到显示）、系统错误率

---

## 10. 容灾与降级

| 故障场景            | 降级策略                                                        |
| ------------------- | --------------------------------------------------------------- |
| Nginx 宕机          | K8s 多副本自动恢复，或前置 SLB 摘除故障节点                    |
| Kafka 不可用        | Gateway 降级为同步写入 MongoDB（牺牲吞吐保证可用性）           |
| Redis 不可用        | Pusher 降级为广播模式（所有节点收到所有弹幕，客户端自行过滤） |
| MongoDB 不可用      | 持久化消费者暂停，消息堆积在 Kafka（默认保留 7 天），恢复后追赶 |
| Gateway Pod 宕机    | K8s 自动拉起新 Pod，Nginx 自动摘除故障上游节点                 |
| OSS 不可用          | 上传功能降级提示，已上传资源通过 CDN 缓存继续可访问            |
| GitHub API 限流/不可用 | 图片上传降级为 OSS 通道，暂存 OSS 后异步迁移至 GitHub 图床  |
