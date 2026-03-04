# Kaho-Stream API 接口规范

> 版本: v0.2.0 | 最后更新: 2026-03-04

## 1. 概述

Kaho-Stream 对外提供 HTTP RESTful API 和 WebSocket 实时通道，内部服务间通过 gRPC 通信。所有外部请求均经过 Nginx 反向代理，由 Nginx 完成 TLS 终止后转发至 Gateway 服务。

**基础信息:**
- Base URL: `https://{domain}/api/v1`（Nginx 反向代理至 Gateway `:8080`）
- WebSocket: `wss://{domain}/ws/danmaku`（Nginx 代理 WebSocket 升级）
- 静态资源: `https://{domain}/static/*`（Nginx 直接路由至 OSS / GitHub 图床）
- 数据格式: JSON (外部)、Protobuf (内部 gRPC)
- 鉴权方式: Bearer Token (JWT)

**请求链路:**
```
客户端 --(HTTPS/WSS)--> Nginx :443 --(HTTP/WS)--> Gateway :8080
```

## 2. 通用约定

### 2.1 请求头

| Header          | 必须 | 说明                        |
| --------------- | ---- | --------------------------- |
| `Authorization` | 是   | `Bearer <jwt_token>`        |
| `Content-Type`  | 是   | `application/json`          |
| `X-Request-ID`  | 否   | 请求追踪 ID，便于链路追踪   |

> Nginx 会自动注入 `X-Real-IP` 和 `X-Forwarded-For` 头，Gateway 应从这些头中获取客户端真实 IP。

### 2.2 统一响应格式

```json
{
  "code": 0,
  "message": "success",
  "data": {}
}
```

**错误码定义:**

| 错误码 | 含义               | HTTP Status |
| ------ | ------------------ | ----------- |
| 0      | 成功               | 200         |
| 1001   | 参数校验失败       | 400         |
| 1002   | 未授权             | 401         |
| 1003   | 权限不足           | 403         |
| 2001   | 弹幕发送频率超限   | 429         |
| 2002   | 弹幕内容违规       | 200         |
| 3001   | 文件类型不支持     | 400         |
| 3002   | 文件大小超限       | 413         |
| 3003   | 上传配额已满       | 429         |
| 3004   | 存储服务不可用     | 503         |
| 5001   | 内部服务错误       | 500         |

### 2.3 分页约定

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "items": [],
    "total": 100,
    "page": 1,
    "page_size": 20
  }
}
```

---

## 3. HTTP API

### 3.1 用户模块

#### POST /api/v1/auth/login

用户登录，获取 JWT Token。

**请求体:**
```json
{
  "username": "string",
  "password": "string"
}
```

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIs...",
    "expires_at": 1709424000
  }
}
```

#### POST /api/v1/auth/register

用户注册。

**请求体:**
```json
{
  "username": "string",
  "password": "string",
  "email": "string"
}
```

#### GET /api/v1/user/profile

获取当前用户信息。

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "user_id": 9527,
    "username": "kaho_user",
    "email": "user@example.com",
    "level": 5,
    "avatar_url": "https://cdn.jsdelivr.net/gh/owner/repo@main/avatar/9527/xxxx.webp",
    "created_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3.2 视频模块

#### GET /api/v1/videos

获取视频列表（分页）。

**查询参数:**

| 参数      | 类型   | 必须 | 说明               |
| --------- | ------ | ---- | ------------------ |
| page      | int    | 否   | 页码，默认 1       |
| page_size | int    | 否   | 每页数量，默认 20  |
| keyword   | string | 否   | 搜索关键词         |

#### GET /api/v1/videos/{video_id}

获取视频详情。

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "video_id": "vid_12345",
    "title": "视频标题",
    "duration": 1200,
    "danmaku_count": 58432,
    "cover_url": "https://cdn.jsdelivr.net/gh/owner/repo@main/cover/vid_12345.webp",
    "video_url": "https://oss.example.com/video/vid_12345.mp4",
    "created_at": "2026-02-15T10:00:00Z"
  }
}
```

### 3.3 弹幕模块

#### POST /api/v1/danmaku/send

通过 HTTP 发送弹幕（备用通道，主要通过 WebSocket 发送）。

**请求体:**
```json
{
  "video_id": "vid_12345",
  "content": "前方高能！",
  "play_time": 45.5,
  "color": "#FFFFFF",
  "mode": 1
}
```

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "danmaku_id": "dm_abc123"
  }
}
```

#### GET /api/v1/danmaku/history

获取视频的历史弹幕（按时间段查询）。

**查询参数:**

| 参数       | 类型   | 必须 | 说明                       |
| ---------- | ------ | ---- | -------------------------- |
| video_id   | string | 是   | 视频 ID                    |
| start_time | float  | 否   | 起始播放时间（秒），默认 0 |
| end_time   | float  | 否   | 结束播放时间（秒）         |
| limit      | int    | 否   | 最大返回条数，默认 1000    |

#### GET /api/v1/danmaku/heatmap

获取视频弹幕热度图数据（高能时刻）。

**查询参数:**

| 参数       | 类型   | 必须 | 说明                        |
| ---------- | ------ | ---- | --------------------------- |
| video_id   | string | 是   | 视频 ID                     |
| resolution | int    | 否   | 统计粒度（秒），默认 10     |

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "video_id": "vid_12345",
    "resolution": 10,
    "points": [
      { "time": 0, "count": 12 },
      { "time": 10, "count": 45 },
      { "time": 20, "count": 320 }
    ]
  }
}
```

### 3.4 静态资源模块

#### POST /api/v1/upload/image

上传图片至 GitHub 图床（用户头像、视频封面等小图片）。

> 此接口由 Gateway 代理上传至 GitHub，适用于 ≤ 5MB 的图片文件。

**请求:** `Content-Type: multipart/form-data`

| 参数   | 类型   | 必须 | 说明                                     |
| ------ | ------ | ---- | ---------------------------------------- |
| file   | file   | 是   | 图片文件 (jpg/png/webp/gif, ≤ 5MB)       |
| type   | string | 是   | 资源类型: `avatar`, `cover`, `emoji`      |

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "resource_id": "res_abc123",
    "url": "https://cdn.jsdelivr.net/gh/owner/repo@main/avatar/9527/1709337600_a1b2c3.webp",
    "storage": "github"
  }
}
```

#### POST /api/v1/upload/presign

获取 OSS 预签名上传 URL（视频等大文件客户端直传）。

> 此接口仅签发预签名 URL，客户端需自行使用该 URL 上传文件至 OSS。

**请求体:**
```json
{
  "filename": "my_video.mp4",
  "content_type": "video/mp4",
  "size": 104857600,
  "type": "video"
}
```

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "resource_id": "res_def456",
    "upload_url": "https://bucket.oss-cn-hangzhou.aliyuncs.com/video/vid_xxx/my_video.mp4?OSSAccessKeyId=xxx&Expires=xxx&Signature=xxx",
    "callback_url": "https://domain.com/api/v1/upload/callback",
    "expires_at": 1709338500
  }
}
```

#### POST /api/v1/upload/callback

OSS 上传完成回调（由 OSS 服务端调用，非客户端直接调用）。

> Nginx 配置中需允许阿里云 OSS 回调 IP 段访问此端点。

**请求体 (OSS 回调):**
```json
{
  "resource_id": "res_def456",
  "bucket": "kaho-stream",
  "object": "video/vid_xxx/my_video.mp4",
  "size": 104857600,
  "etag": "\"D41D8CD98F00B204E9800998ECF8427E\""
}
```

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "url": "https://oss.example.com/video/vid_xxx/my_video.mp4"
  }
}
```

#### GET /api/v1/resource/{resource_id}

获取资源访问 URL（统一资源定位）。

**响应:**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "resource_id": "res_abc123",
    "url": "https://cdn.jsdelivr.net/gh/owner/repo@main/avatar/9527/xxxx.webp",
    "storage": "github",
    "content_type": "image/webp",
    "size": 51200,
    "created_at": "2026-03-02T22:00:00Z"
  }
}
```

---

## 4. WebSocket 协议

### 4.1 连接建立

```
wss://{domain}/ws/danmaku?token={jwt_token}&video_id={video_id}
```

请求链路: 客户端 → Nginx (TLS 终止 + WebSocket 升级) → Gateway Pod

连接成功后，Gateway 在 Redis 注册用户路由。Nginx 使用 IP Hash 保证同一客户端始终连接至同一 Gateway Pod。

### 4.2 消息格式

所有 WebSocket 消息均采用 JSON 格式，通过 `type` 字段区分消息类型。

#### 客户端 -> 服务端

**发送弹幕:**
```json
{
  "type": "danmaku",
  "data": {
    "content": "前方高能！",
    "play_time": 45.5,
    "color": "#FFFFFF",
    "mode": 1
  }
}
```

**心跳:**
```json
{
  "type": "ping"
}
```

#### 服务端 -> 客户端

**弹幕推送:**
```json
{
  "type": "danmaku",
  "data": {
    "id": "dm_abc123",
    "user_id": 9527,
    "content": "前方高能！",
    "play_time": 45.5,
    "color": "#FFFFFF",
    "mode": 1,
    "created_at": 1709337600000
  }
}
```

**发送确认 (ACK):**
```json
{
  "type": "ack",
  "data": {
    "danmaku_id": "dm_abc123"
  }
}
```

**心跳响应:**
```json
{
  "type": "pong"
}
```

**错误通知:**
```json
{
  "type": "error",
  "data": {
    "code": 2001,
    "message": "发送频率超限，请稍后再试"
  }
}
```

---

## 5. gRPC 内部接口

详见 `api/proto/danmaku.proto`，主要包括:

### 5.1 PusherService

```protobuf
service PusherService {
  rpc PushDanmaku(PushDanmakuRequest) returns (PushDanmakuResponse);
}
```

用于 Pusher Service 向 Gateway Pod 推送弹幕。

### 5.2 FilterService

```protobuf
service FilterService {
  rpc FilterDanmaku(FilterDanmakuRequest) returns (FilterDanmakuResponse);
}
```

用于对弹幕进行实时敏感词过滤（可选的同步过滤路径）。

---

## 6. 限流策略

限流分为两层: Nginx 层（粗粒度）和 Gateway 层（细粒度）。

### 6.1 Nginx 层限流（IP 级别）

| 维度            | 限制              | 说明                               |
| --------------- | ----------------- | ---------------------------------- |
| 单 IP 请求频率  | 100 次/秒         | `limit_req_zone`，防止 CC 攻击     |
| 单 IP 并发连接  | 50 个              | `limit_conn_zone`，防止连接耗尽    |
| 请求体大小      | 10MB               | `client_max_body_size`             |

### 6.2 Gateway 层限流（用户级别）

| 维度       | 限制                           | 说明                           |
| ---------- | ------------------------------ | ------------------------------ |
| 单用户发送 | 5 条/秒                        | 防止刷屏                       |
| 单视频总量 | 1000 条/秒                     | 防止单视频消息风暴             |
| WebSocket  | 单用户最多 3 个连接             | 防止连接滥用                   |
| 弹幕长度   | 最大 100 个字符                | 避免超长弹幕影响渲染           |
| 图片上传   | 单用户 20 次/小时              | 防止滥用 GitHub 图床 API 配额  |
| 视频上传   | 单用户 5 次/天                 | 控制 OSS 存储成本              |
