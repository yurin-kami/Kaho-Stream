# Kaho-Stream 数据库设计文档

> 版本: v0.1.0 | 最后更新: 2026-03-02

## 1. 存储策略概述

Kaho-Stream 采用 **冷热分离** 的多存储引擎策略:

| 存储引擎  | 定位           | 存储内容                           |
| --------- | -------------- | ---------------------------------- |
| Redis     | 热数据 / 缓存  | 用户路由表、在线状态、弹幕热度统计 |
| MongoDB   | 温数据         | 海量弹幕消息（时序非结构化数据）   |
| MySQL     | 冷数据 / 元数据| 用户、视频、成就系统等强一致性数据 |

---

## 2. MySQL 数据模型 (GORM)

### 2.1 用户表 `users`

```sql
CREATE TABLE `users` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `username`   VARCHAR(64)     NOT NULL,
    `email`      VARCHAR(128)    NOT NULL,
    `password`   VARCHAR(256)    NOT NULL COMMENT '加密后的密码',
    `level`      INT UNSIGNED    NOT NULL DEFAULT 1 COMMENT '用户等级',
    `exp`        BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '经验值',
    `status`     TINYINT         NOT NULL DEFAULT 1 COMMENT '1:正常, 0:封禁',
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_username` (`username`),
    UNIQUE KEY `uk_email` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户表';
```

### 2.2 视频表 `videos`

```sql
CREATE TABLE `videos` (
    `id`             VARCHAR(32)     NOT NULL COMMENT '视频唯一 ID',
    `title`          VARCHAR(256)    NOT NULL,
    `description`    TEXT,
    `duration`       INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '时长（秒）',
    `danmaku_count`  BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '弹幕总数',
    `owner_id`       BIGINT UNSIGNED NOT NULL COMMENT '上传者用户 ID',
    `status`         TINYINT         NOT NULL DEFAULT 1 COMMENT '1:正常, 0:下架',
    `created_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_owner_id` (`owner_id`),
    KEY `idx_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='视频表';
```

### 2.3 用户屏蔽词表 `user_block_words`

```sql
CREATE TABLE `user_block_words` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `user_id`    BIGINT UNSIGNED NOT NULL,
    `keyword`    VARCHAR(128)    NOT NULL COMMENT '屏蔽关键词',
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户自定义屏蔽词';
```

### 2.4 成就表 `achievements`

```sql
CREATE TABLE `achievements` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `user_id`     BIGINT UNSIGNED NOT NULL,
    `type`        VARCHAR(64)     NOT NULL COMMENT '成就类型',
    `name`        VARCHAR(128)    NOT NULL COMMENT '成就名称',
    `achieved_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_user_id` (`user_id`),
    UNIQUE KEY `uk_user_type` (`user_id`, `type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户成就系统';
```

---

## 3. MongoDB 数据模型

### 3.1 弹幕集合 `danmakus`

弹幕是典型的时序非结构化数据，选用 MongoDB 分片集群支持亿级存储与高效范围查询。

**文档结构:**

```json
{
  "_id": ObjectId("..."),
  "v_id": "vid_12345",
  "u_id": 9527,
  "msg": "前方高能！",
  "p_time": 45.5,
  "color": "#FFFFFF",
  "mode": 1,
  "status": 1,
  "created_at": ISODate("2026-03-02T22:00:00Z")
}
```

**字段说明:**

| 字段       | 类型     | 说明                                  |
| ---------- | -------- | ------------------------------------- |
| `v_id`     | string   | 视频 ID                               |
| `u_id`     | int64    | 用户 ID                               |
| `msg`      | string   | 弹幕内容                              |
| `p_time`   | double   | 视频播放时间戳（秒）                  |
| `color`    | string   | 颜色值                                |
| `mode`     | int32    | 显示模式: 0-滚动, 1-顶部, 2-底部      |
| `status`   | int32    | 状态: 1-正常, 0-隐藏(被过滤)           |
| `created_at` | Date   | 创建时间                              |

**索引设计:**

```javascript
// 主查询索引: 按视频 + 播放时间范围查询弹幕
db.danmakus.createIndex({ "v_id": 1, "p_time": 1 })

// 用户维度查询
db.danmakus.createIndex({ "u_id": 1, "created_at": -1 })

// 按时间清理过期数据
db.danmakus.createIndex({ "created_at": 1 }, { expireAfterSeconds: 7776000 }) // 90 天 TTL
```

**分片策略:**
- Shard Key: `{ v_id: "hashed" }`
- 按视频 ID 哈希分片，保证同一视频的弹幕尽量落在同一分片

---

## 4. Redis 数据结构

### 4.1 用户路由表

记录用户当前连接的 Gateway 节点 IP，用于弹幕精准推送。

```
Key:    route:user:{uid}
Value:  {gateway_pod_ip}:{port}
TTL:    300s (通过心跳续期)
```

**示例:**
```
route:user:9527 -> "10.0.1.5:8080"
```

### 4.2 视频在线观众集合

记录当前正在观看某视频的用户集合。

```
Key:    viewer:video:{video_id}
Type:   Set
Members: [uid1, uid2, uid3, ...]
```

**示例:**
```
viewer:video:vid_12345 -> {9527, 1024, 2048}
```

### 4.3 弹幕热度统计 (高能时刻)

使用 Sorted Set 按秒统计弹幕密度，用于生成"高能进度条"。

```
Key:    heatmap:video:{video_id}
Type:   ZSet
Member: {second} (播放秒数)
Score:  弹幕数量
```

**示例:**
```
heatmap:video:vid_12345:
  member=45  score=320   # 第 45 秒有 320 条弹幕
  member=46  score=150   # 第 46 秒有 150 条弹幕
```

### 4.4 用户发送频率限制

使用滑动窗口限流。

```
Key:    ratelimit:danmaku:{uid}
Type:   ZSet
Member: {danmaku_id}
Score:  {timestamp_ms}
TTL:    2s
```

---

## 5. 数据迁移策略

| 阶段         | 工具                  | 说明                            |
| ------------ | --------------------- | ------------------------------- |
| MySQL 迁移   | GORM AutoMigrate      | 开发阶段自动迁移                |
| MySQL 生产   | golang-migrate        | SQL 文件版本化管理              |
| MongoDB 索引 | 初始化脚本            | 服务启动时自动创建索引          |
| Redis        | 无需迁移              | 运行时动态写入                  |
