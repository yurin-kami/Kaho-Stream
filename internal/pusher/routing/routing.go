// Package routing 提供基于 Redis 的用户路由表管理。
//
// 路由表维护两类映射关系:
//   - video:{vid}:users (Redis Set) — 正在观看某视频的在线用户 ID 集合
//   - user:{uid}:pod   (Redis String) — 用户当前连接的 Gateway Pod 地址
//
// Pusher 消费到弹幕后，通过 video_id 查出所有在线用户，
// 再通过 user_id 查出各自连接的 Gateway Pod，最后按 Pod 分组推送。
//
// 路由表的写入端是 Gateway（用户建立/断开 WebSocket 连接时维护），
// 本包仅提供读取和分组查询能力。
package routing

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// 默认查询超时时间。
const defaultQueryTimeout = 3 * time.Second

// Redis Key 前缀常量。
const (
	// VideoUsersKeyPrefix 视频→用户集合的 Key 前缀。
	// 完整 Key 格式: video:{vid}:users
	VideoUsersKeyPrefix = "video:"

	// VideoUsersKeySuffix 视频→用户集合的 Key 后缀。
	VideoUsersKeySuffix = ":users"

	// UserPodKeyPrefix 用户→Gateway Pod 的 Key 前缀。
	// 完整 Key 格式: user:{uid}:pod
	UserPodKeyPrefix = "user:"

	// UserPodKeySuffix 用户→Gateway Pod 的 Key 后缀。
	UserPodKeySuffix = ":pod"
)

// PodUsers 按 Gateway Pod 分组的用户列表。
// Key 是 Pod 地址（如 "gateway-pod-1:9080"），Value 是该 Pod 上的用户 ID 列表。
type PodUsers map[string][]int64

// Table 路由表，封装 Redis 客户端提供路由查询能力。
type Table struct {
	rdb *redis.Client
}

// NewTable 创建路由表实例。
// rdb 必须是已初始化的 Redis 客户端。
func NewTable(rdb *redis.Client) (*Table, error) {
	if rdb == nil {
		return nil, fmt.Errorf("routing: Redis 客户端不能为 nil")
	}
	return &Table{rdb: rdb}, nil
}

// VideoUsersKey 生成视频用户集合的 Redis Key。
func VideoUsersKey(videoID string) string {
	return VideoUsersKeyPrefix + videoID + VideoUsersKeySuffix
}

// UserPodKey 生成用户 Pod 映射的 Redis Key。
func UserPodKey(userID int64) string {
	return UserPodKeyPrefix + strconv.FormatInt(userID, 10) + UserPodKeySuffix
}

// GetVideoUsers 获取正在观看指定视频的所有在线用户 ID。
// 返回用户 ID 切片；如果 Key 不存在，返回空切片。
func (t *Table) GetVideoUsers(ctx context.Context, videoID string) ([]int64, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	key := VideoUsersKey(videoID)
	members, err := t.rdb.SMembers(ctx, key).Result()
	if err != nil {
		return nil, fmt.Errorf("routing: 查询视频用户失败 (key=%s): %w", key, err)
	}

	userIDs := make([]int64, 0, len(members))
	for _, m := range members {
		uid, err := strconv.ParseInt(m, 10, 64)
		if err != nil {
			slog.Warn("routing: 跳过无效用户 ID",
				slog.String("value", m),
				slog.String("key", key),
			)
			continue
		}
		userIDs = append(userIDs, uid)
	}

	return userIDs, nil
}

// GetUserPod 获取指定用户连接的 Gateway Pod 地址。
// 如果用户不在线（Key 不存在），返回空字符串和 nil error。
func (t *Table) GetUserPod(ctx context.Context, userID int64) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	key := UserPodKey(userID)
	pod, err := t.rdb.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("routing: 查询用户 Pod 失败 (key=%s): %w", key, err)
	}

	return pod, nil
}

// GetUserPods 批量获取多个用户连接的 Gateway Pod 地址。
// 使用 Pipeline 减少网络往返。
// 返回 map[userID]podAddr；不在线的用户不包含在结果中。
func (t *Table) GetUserPods(ctx context.Context, userIDs []int64) (map[int64]string, error) {
	if len(userIDs) == 0 {
		return make(map[int64]string), nil
	}

	ctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	// 使用 Pipeline 批量查询
	pipe := t.rdb.Pipeline()
	cmds := make(map[int64]*redis.StringCmd, len(userIDs))

	for _, uid := range userIDs {
		key := UserPodKey(uid)
		cmds[uid] = pipe.Get(ctx, key)
	}

	_, err := pipe.Exec(ctx)
	// Pipeline 中部分 Key 不存在会返回 redis.Nil，
	// 但 Exec 只在网络层面出错时才返回非 nil 且非 redis.Nil 的错误。
	// 需要逐个检查各 cmd 的结果。
	if err != nil && err != redis.Nil {
		return nil, fmt.Errorf("routing: 批量查询用户 Pod 失败: %w", err)
	}

	result := make(map[int64]string, len(userIDs))
	for uid, cmd := range cmds {
		pod, err := cmd.Result()
		if err == redis.Nil {
			// 用户不在线，跳过
			continue
		}
		if err != nil {
			slog.Warn("routing: 查询用户 Pod 失败",
				slog.Int64("user_id", uid),
				slog.String("error", err.Error()),
			)
			continue
		}
		if pod != "" {
			result[uid] = pod
		}
	}

	return result, nil
}

// GroupByPod 根据视频 ID 查找所有在线用户，并按 Gateway Pod 分组。
// 这是 Pusher 核心路由方法：
//  1. 从 Redis Set 获取视频的所有在线用户
//  2. 批量查询每个用户连接的 Gateway Pod
//  3. 按 Pod 地址分组返回
//
// 返回 PodUsers（map[podAddr][]userID）。
func (t *Table) GroupByPod(ctx context.Context, videoID string) (PodUsers, error) {
	// 第一步：获取视频的所有在线用户
	userIDs, err := t.GetVideoUsers(ctx, videoID)
	if err != nil {
		return nil, err
	}

	if len(userIDs) == 0 {
		return make(PodUsers), nil
	}

	slog.Debug("routing: 视频在线用户",
		slog.String("video_id", videoID),
		slog.Int("user_count", len(userIDs)),
	)

	// 第二步：批量查询用户→Pod 映射
	userPods, err := t.GetUserPods(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	// 第三步：按 Pod 分组
	groups := make(PodUsers)
	for uid, pod := range userPods {
		groups[pod] = append(groups[pod], uid)
	}

	slog.Debug("routing: Pod 分组完成",
		slog.String("video_id", videoID),
		slog.Int("pod_count", len(groups)),
		slog.Int("online_users", len(userPods)),
	)

	return groups, nil
}

// ============================================================
// Gateway 端写入方法（供 Gateway 服务调用）
// ============================================================

// RegisterUser 注册用户到视频房间并记录其 Pod 地址。
// 由 Gateway 在用户建立 WebSocket 连接时调用。
// ttl 为 Key 的过期时间（防止连接异常断开后残留）。
func (t *Table) RegisterUser(ctx context.Context, videoID string, userID int64, podAddr string, ttl time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	pipe := t.rdb.Pipeline()

	// 将用户加入视频房间集合
	videoKey := VideoUsersKey(videoID)
	pipe.SAdd(ctx, videoKey, userID)
	if ttl > 0 {
		pipe.Expire(ctx, videoKey, ttl)
	}

	// 记录用户→Pod 映射
	podKey := UserPodKey(userID)
	pipe.Set(ctx, podKey, podAddr, ttl)

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("routing: 注册用户失败 (video=%s, user=%d): %w", videoID, userID, err)
	}

	slog.Debug("routing: 用户注册成功",
		slog.String("video_id", videoID),
		slog.Int64("user_id", userID),
		slog.String("pod", podAddr),
	)

	return nil
}

// UnregisterUser 从视频房间移除用户并清除其 Pod 映射。
// 由 Gateway 在用户断开 WebSocket 连接时调用。
func (t *Table) UnregisterUser(ctx context.Context, videoID string, userID int64) error {
	ctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	pipe := t.rdb.Pipeline()

	// 从视频房间集合移除
	videoKey := VideoUsersKey(videoID)
	pipe.SRem(ctx, videoKey, userID)

	// 删除用户→Pod 映射
	podKey := UserPodKey(userID)
	pipe.Del(ctx, podKey)

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("routing: 注销用户失败 (video=%s, user=%d): %w", videoID, userID, err)
	}

	slog.Debug("routing: 用户注销成功",
		slog.String("video_id", videoID),
		slog.Int64("user_id", userID),
	)

	return nil
}

// RefreshUser 刷新用户的路由表 TTL（心跳续期）。
// 由 Gateway 定期调用，防止路由信息过期。
func (t *Table) RefreshUser(ctx context.Context, videoID string, userID int64, ttl time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	pipe := t.rdb.Pipeline()

	videoKey := VideoUsersKey(videoID)
	pipe.Expire(ctx, videoKey, ttl)

	podKey := UserPodKey(userID)
	pipe.Expire(ctx, podKey, ttl)

	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("routing: 刷新用户 TTL 失败 (video=%s, user=%d): %w", videoID, userID, err)
	}

	return nil
}
