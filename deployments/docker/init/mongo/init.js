// ============================================================
// Kaho-Stream MongoDB 初始化脚本
// ============================================================
// 该脚本在 MongoDB 容器首次启动时自动执行
// 以 KAHO (root) 用户身份运行，操作 kaho_stream 数据库
// ============================================================

// 切换到业务数据库
db = db.getSiblingDB('kaho_stream');

// ---------- 创建弹幕集合 ----------
db.createCollection('danmakus');

// ---------- 创建索引 ----------

// 主查询索引: 按视频 ID + 播放时间范围查询弹幕
db.danmakus.createIndex(
    { "v_id": 1, "p_time": 1 },
    { name: "idx_video_playtime" }
);

// 用户维度查询: 查看某用户发送的弹幕历史
db.danmakus.createIndex(
    { "u_id": 1, "created_at": -1 },
    { name: "idx_user_created" }
);

// TTL 索引: 90 天后自动清理过期弹幕
db.danmakus.createIndex(
    { "created_at": 1 },
    { name: "idx_ttl_cleanup", expireAfterSeconds: 7776000 }
);

// 状态过滤: 查询时排除被屏蔽的弹幕
db.danmakus.createIndex(
    { "v_id": 1, "status": 1, "p_time": 1 },
    { name: "idx_video_status_playtime" }
);

print("========== MongoDB 初始化完成 ==========");
print("数据库: kaho_stream");
print("集合: danmakus");
print("索引: idx_video_playtime, idx_user_created, idx_ttl_cleanup, idx_video_status_playtime");
