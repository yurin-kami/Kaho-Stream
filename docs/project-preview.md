# Kaho-Stream 项目概览

> **Kaho-Stream** -- 高性能实时弹幕流系统

## 项目简介

Kaho-Stream 是一个面向视频平台的实时弹幕推送系统，采用控制面与数据面分离的微服务架构，支持在"名场面"级别的流量冲击下（瞬间 10w+ 弹幕），依然保持低延迟、高可用的弹幕体验。

## 核心特性

- **实时弹幕渲染**: 支持滚动弹幕、顶部/底部固定弹幕、彩色高级弹幕，推送延迟低于 100ms
- **智能屏蔽系统**: 基于 etcd 动态同步的全局违规词拦截 + 用户自定义关键词屏蔽
- **高能时刻**: 视频进度条上的弹幕密度图，引导用户发现名场面（Redis ZSet 按秒计数）
- **弹性扩缩容**: K8s HPA 根据 CPU/连接数自动扩容 Gateway Pod，应对突发流量

## 系统架构

```
客户端 (浏览器 / 移动端 / 桌面端)
       │ HTTPS / WSS
       ▼
┌─────────────────────────────────────┐
│         Nginx 反向代理层             │
│  TLS 终止 · IP 限流 · 负载均衡      │
│                                     │
│  /api/*   → Gateway HTTP            │
│  /ws/*    → Gateway WS (IP Hash)    │
│  /static/* → OSS / GitHub CDN       │
└──────┬────────────────────┬─────────┘
       │                    │
       ▼                    ▼
 Gateway Service     静态资源存储层
  Gin + WebSocket     ├─ GitHub 图床 (jsDelivr CDN)
  鉴权 / 预签名       │   头像 / 封面 / 表情 (≤5MB)
       │              └─ 阿里云 OSS
       │ Kafka             视频 / 附件 (客户端直传)
       ▼
 Filter Service  ── Kafka ──>  Pusher Service
  敏感词过滤 (etcd)              查 Redis 路由表
                                 gRPC 推送至 Gateway
       ┌──────── gRPC ──────────────┘
       ▼
 Gateway Pod → WebSocket 推送弹幕至客户端
```

**存储层**: MySQL (元数据 + 资源索引) · MongoDB (弹幕) · Redis (路由表/热度统计) · OSS (大文件) · GitHub 图床 (小图片)

## 技术栈

| 组件            | 职责                              |
| --------------- | --------------------------------- |
| **Nginx**       | 反向代理 / TLS 终止 / IP 限流    |
| Gin             | HTTP/WebSocket 网关               |
| gRPC            | 内部微服务通信                    |
| Kafka           | 异步消息队列 (削峰填谷)          |
| Redis           | 路由表与实时计数                  |
| MongoDB         | 海量弹幕存储                      |
| MySQL           | 用户/视频/资源元数据              |
| etcd            | 配置中心与选主                    |
| **GitHub 图床** | 小图片存储 (jsDelivr CDN 加速)    |
| **阿里云 OSS**  | 大文件对象存储 (客户端直传)       |
| K8s             | 容器编排与扩缩容                  |

## 文档导航

| 文档 | 说明 |
| ---- | ---- |
| [架构设计](./architecture.md) | 系统架构总览、服务拆分、数据流转、高可用设计 |
| [API 接口规范](./api-spec.md) | HTTP API、WebSocket 协议、gRPC 接口定义 |
| [数据库设计](./database-design.md) | MySQL/MongoDB/Redis 数据模型与索引设计 |
| [部署指南](./deployment-guide.md) | Docker、K8s 部署方案、CI/CD、监控 |
| [开发指南](./development-guide.md) | 项目结构、代码规范、开发流程、测试要求 |

## 快速开始

```bash
# 克隆项目
git clone https://github.com/yurin-kami/Kaho-Stream.git
cd Kaho-Stream

# 启动本地基础设施
make docker-up

# 生成 Protobuf 代码 & 构建
make proto && make build

# 启动服务
./bin/gateway
./bin/filter
./bin/pusher
```

详细说明请参考 [开发指南](./development-guide.md)。
