package routing

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// newTestRedis 创建基于 miniredis 的测试 Redis 客户端。
func newTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("启动 miniredis 失败: %v", err)
	}
	t.Cleanup(mr.Close)

	rdb := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})
	t.Cleanup(func() { _ = rdb.Close() })

	return rdb, mr
}

// ============================================================
// NewTable 测试
// ============================================================

func TestNewTable_NilClient(t *testing.T) {
	_, err := NewTable(nil)
	if err == nil {
		t.Fatal("期望错误，但得到 nil")
	}
}

func TestNewTable_OK(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, err := NewTable(rdb)
	if err != nil {
		t.Fatalf("创建路由表失败: %v", err)
	}
	if tbl == nil {
		t.Fatal("路由表不应为 nil")
	}
}

// ============================================================
// Key 生成测试
// ============================================================

func TestVideoUsersKey(t *testing.T) {
	key := VideoUsersKey("abc123")
	expected := "video:abc123:users"
	if key != expected {
		t.Errorf("期望 %q，得到 %q", expected, key)
	}
}

func TestUserPodKey(t *testing.T) {
	key := UserPodKey(42)
	expected := "user:42:pod"
	if key != expected {
		t.Errorf("期望 %q，得到 %q", expected, key)
	}
}

// ============================================================
// RegisterUser / UnregisterUser 测试
// ============================================================

func TestRegisterAndUnregisterUser(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	// 注册用户
	err := tbl.RegisterUser(ctx, "video1", 100, "pod-a:9080", 30*time.Second)
	if err != nil {
		t.Fatalf("注册用户失败: %v", err)
	}

	// 验证视频用户集合
	users, err := tbl.GetVideoUsers(ctx, "video1")
	if err != nil {
		t.Fatalf("查询视频用户失败: %v", err)
	}
	if len(users) != 1 || users[0] != 100 {
		t.Errorf("期望 [100]，得到 %v", users)
	}

	// 验证用户→Pod 映射
	pod, err := tbl.GetUserPod(ctx, 100)
	if err != nil {
		t.Fatalf("查询用户 Pod 失败: %v", err)
	}
	if pod != "pod-a:9080" {
		t.Errorf("期望 pod-a:9080，得到 %q", pod)
	}

	// 注销用户
	err = tbl.UnregisterUser(ctx, "video1", 100)
	if err != nil {
		t.Fatalf("注销用户失败: %v", err)
	}

	// 验证已清除
	users, err = tbl.GetVideoUsers(ctx, "video1")
	if err != nil {
		t.Fatalf("查询视频用户失败: %v", err)
	}
	if len(users) != 0 {
		t.Errorf("期望空列表，得到 %v", users)
	}

	pod, err = tbl.GetUserPod(ctx, 100)
	if err != nil {
		t.Fatalf("查询用户 Pod 失败: %v", err)
	}
	if pod != "" {
		t.Errorf("期望空字符串，得到 %q", pod)
	}
}

// ============================================================
// GetVideoUsers 测试
// ============================================================

func TestGetVideoUsers_Empty(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	users, err := tbl.GetVideoUsers(ctx, "nonexistent")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(users) != 0 {
		t.Errorf("期望空列表，得到 %v", users)
	}
}

func TestGetVideoUsers_MultipleUsers(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	// 注册多个用户到同一视频
	_ = tbl.RegisterUser(ctx, "video1", 100, "pod-a:9080", 0)
	_ = tbl.RegisterUser(ctx, "video1", 200, "pod-b:9080", 0)
	_ = tbl.RegisterUser(ctx, "video1", 300, "pod-a:9080", 0)

	users, err := tbl.GetVideoUsers(ctx, "video1")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(users) != 3 {
		t.Errorf("期望 3 个用户，得到 %d: %v", len(users), users)
	}
}

func TestGetVideoUsers_InvalidMemberSkipped(t *testing.T) {
	rdb, mr := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	// 手动写入包含无效值的 Set
	mr.SAdd("video:v1:users", "100", "invalid", "200")

	users, err := tbl.GetVideoUsers(ctx, "v1")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	// 无效值应被跳过
	if len(users) != 2 {
		t.Errorf("期望 2 个有效用户，得到 %d: %v", len(users), users)
	}
}

// ============================================================
// GetUserPod 测试
// ============================================================

func TestGetUserPod_NotFound(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	pod, err := tbl.GetUserPod(ctx, 999)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if pod != "" {
		t.Errorf("期望空字符串，得到 %q", pod)
	}
}

// ============================================================
// GetUserPods（批量查询）测试
// ============================================================

func TestGetUserPods_Empty(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	result, err := tbl.GetUserPods(ctx, []int64{})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("期望空 map，得到 %v", result)
	}
}

func TestGetUserPods_Partial(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	// 只注册部分用户
	_ = tbl.RegisterUser(ctx, "video1", 100, "pod-a:9080", 0)
	_ = tbl.RegisterUser(ctx, "video1", 200, "pod-b:9080", 0)

	result, err := tbl.GetUserPods(ctx, []int64{100, 200, 300})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(result) != 2 {
		t.Errorf("期望 2 个结果，得到 %d: %v", len(result), result)
	}
	if result[100] != "pod-a:9080" {
		t.Errorf("用户 100 的 Pod 期望 pod-a:9080，得到 %q", result[100])
	}
	if result[200] != "pod-b:9080" {
		t.Errorf("用户 200 的 Pod 期望 pod-b:9080，得到 %q", result[200])
	}
}

// ============================================================
// GroupByPod 测试
// ============================================================

func TestGroupByPod_NoUsers(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	groups, err := tbl.GroupByPod(ctx, "empty_video")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(groups) != 0 {
		t.Errorf("期望空分组，得到 %v", groups)
	}
}

func TestGroupByPod_MultiplePods(t *testing.T) {
	rdb, _ := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	// 注册用户到不同 Pod
	_ = tbl.RegisterUser(ctx, "video1", 100, "pod-a:9080", 0)
	_ = tbl.RegisterUser(ctx, "video1", 200, "pod-b:9080", 0)
	_ = tbl.RegisterUser(ctx, "video1", 300, "pod-a:9080", 0)
	_ = tbl.RegisterUser(ctx, "video1", 400, "pod-b:9080", 0)

	groups, err := tbl.GroupByPod(ctx, "video1")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(groups) != 2 {
		t.Errorf("期望 2 个 Pod 分组，得到 %d: %v", len(groups), groups)
	}
	if len(groups["pod-a:9080"]) != 2 {
		t.Errorf("pod-a 期望 2 个用户，得到 %d", len(groups["pod-a:9080"]))
	}
	if len(groups["pod-b:9080"]) != 2 {
		t.Errorf("pod-b 期望 2 个用户，得到 %d", len(groups["pod-b:9080"]))
	}
}

func TestGroupByPod_OfflineUsersExcluded(t *testing.T) {
	rdb, mr := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	// 注册一个用户
	_ = tbl.RegisterUser(ctx, "video1", 100, "pod-a:9080", 0)
	// 手动将另一个用户 ID 加入视频集合，但不设置 Pod（模拟 Pod 信息过期）
	mr.SAdd("video:video1:users", "200")

	groups, err := tbl.GroupByPod(ctx, "video1")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	// 只有用户 100 有 Pod 信息
	if len(groups) != 1 {
		t.Errorf("期望 1 个 Pod 分组，得到 %d: %v", len(groups), groups)
	}
	if len(groups["pod-a:9080"]) != 1 {
		t.Errorf("pod-a 期望 1 个用户，得到 %d", len(groups["pod-a:9080"]))
	}
}

// ============================================================
// RefreshUser 测试
// ============================================================

func TestRefreshUser(t *testing.T) {
	rdb, mr := newTestRedis(t)
	tbl, _ := NewTable(rdb)
	ctx := context.Background()

	// 注册并设置 TTL
	_ = tbl.RegisterUser(ctx, "video1", 100, "pod-a:9080", 10*time.Second)

	// 刷新 TTL
	err := tbl.RefreshUser(ctx, "video1", 100, 30*time.Second)
	if err != nil {
		t.Fatalf("刷新 TTL 失败: %v", err)
	}

	// 验证 TTL 被更新（miniredis 支持 TTL 检查）
	videoTTL := mr.TTL("video:video1:users")
	podTTL := mr.TTL("user:100:pod")

	if videoTTL < 20*time.Second {
		t.Errorf("视频 Key TTL 期望 > 20s，得到 %v", videoTTL)
	}
	if podTTL < 20*time.Second {
		t.Errorf("Pod Key TTL 期望 > 20s，得到 %v", podTTL)
	}
}
