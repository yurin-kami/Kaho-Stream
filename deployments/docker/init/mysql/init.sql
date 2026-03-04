-- ============================================================
-- Kaho-Stream MySQL 初始化脚本
-- ============================================================
-- 该脚本在 MySQL 容器首次启动时自动执行
-- 数据库 kaho_stream 已由 MYSQL_DATABASE 环境变量创建
-- ============================================================

USE kaho_stream;

-- ---------- 用户表 ----------
CREATE TABLE IF NOT EXISTS `users` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `username`   VARCHAR(64)     NOT NULL,
    `email`      VARCHAR(128)    NOT NULL,
    `password`   VARCHAR(256)    NOT NULL COMMENT '加密后的密码',
    `avatar_id`  VARCHAR(32)     DEFAULT NULL COMMENT '头像资源 ID，关联 resources 表',
    `level`      INT UNSIGNED    NOT NULL DEFAULT 1 COMMENT '用户等级',
    `exp`        BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '经验值',
    `status`     TINYINT         NOT NULL DEFAULT 1 COMMENT '1:正常, 0:封禁',
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_username` (`username`),
    UNIQUE KEY `uk_email` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户表';

-- ---------- 视频表 ----------
CREATE TABLE IF NOT EXISTS `videos` (
    `id`             VARCHAR(32)     NOT NULL COMMENT '视频唯一 ID',
    `title`          VARCHAR(256)    NOT NULL,
    `description`    TEXT,
    `duration`       INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '时长（秒）',
    `danmaku_count`  BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '弹幕总数',
    `cover_id`       VARCHAR(32)     DEFAULT NULL COMMENT '封面资源 ID，关联 resources 表',
    `video_id`       VARCHAR(32)     DEFAULT NULL COMMENT '视频文件资源 ID，关联 resources 表',
    `owner_id`       BIGINT UNSIGNED NOT NULL COMMENT '上传者用户 ID',
    `status`         TINYINT         NOT NULL DEFAULT 1 COMMENT '1:正常, 0:下架',
    `created_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_videos_owner_id` (`owner_id`),
    KEY `idx_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='视频表';

-- ---------- 资源表 ----------
CREATE TABLE IF NOT EXISTS `resources` (
    `id`            VARCHAR(32)     NOT NULL COMMENT '资源唯一 ID (res_xxx)',
    `owner_id`      BIGINT UNSIGNED NOT NULL COMMENT '上传者用户 ID',
    `storage`       VARCHAR(16)     NOT NULL COMMENT '存储后端: github / oss',
    `type`          VARCHAR(32)     NOT NULL COMMENT '资源类型: avatar / cover / emoji / video / attachment',
    `filename`      VARCHAR(256)    NOT NULL COMMENT '原始文件名',
    `object_key`    VARCHAR(512)    NOT NULL COMMENT '存储路径 (GitHub: repo path, OSS: object key)',
    `url`           VARCHAR(1024)   NOT NULL COMMENT '访问 URL (CDN 地址或 OSS 域名)',
    `content_type`  VARCHAR(64)     NOT NULL COMMENT 'MIME 类型',
    `size`          BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '文件大小（字节）',
    `sha`           VARCHAR(64)     DEFAULT NULL COMMENT 'GitHub 文件 SHA (用于更新/删除)',
    `status`        TINYINT         NOT NULL DEFAULT 1 COMMENT '1:正常, 0:已删除, 2:上传中',
    `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_resources_owner_id` (`owner_id`),
    KEY `idx_storage_type` (`storage`, `type`),
    KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='静态资源元数据表';

-- ---------- 用户屏蔽词表 ----------
CREATE TABLE IF NOT EXISTS `user_block_words` (
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `user_id`    BIGINT UNSIGNED NOT NULL,
    `keyword`    VARCHAR(128)    NOT NULL COMMENT '屏蔽关键词',
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_ubw_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户自定义屏蔽词';

-- ---------- 成就表 ----------
CREATE TABLE IF NOT EXISTS `achievements` (
    `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `user_id`     BIGINT UNSIGNED NOT NULL,
    `type`        VARCHAR(64)     NOT NULL COMMENT '成就类型',
    `name`        VARCHAR(128)    NOT NULL COMMENT '成就名称',
    `achieved_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    KEY `idx_achievements_user_id` (`user_id`),
    UNIQUE KEY `uk_user_type` (`user_id`, `type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户成就系统';

-- ---------- 授权 KAHO 用户对 kaho_stream 库的全部权限 ----------
GRANT ALL PRIVILEGES ON kaho_stream.* TO 'KAHO'@'%';
FLUSH PRIVILEGES;
