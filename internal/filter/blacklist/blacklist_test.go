package blacklist

import (
	"sync"
	"testing"
)

// ============================================================
// Set 基础功能测试
// ============================================================

func TestSet_AddAndCheckUser(t *testing.T) {
	s := NewSet()

	s.AddUser(12345)
	if !s.IsUserBlocked(12345) {
		t.Error("用户 12345 应在黑名单中")
	}
	if s.IsUserBlocked(99999) {
		t.Error("用户 99999 不应在黑名单中")
	}
}

func TestSet_AddAndCheckIP(t *testing.T) {
	s := NewSet()

	s.AddIP("192.168.1.100")
	if !s.IsIPBlocked("192.168.1.100") {
		t.Error("IP 192.168.1.100 应在黑名单中")
	}
	if s.IsIPBlocked("10.0.0.1") {
		t.Error("IP 10.0.0.1 不应在黑名单中")
	}
}

func TestSet_RemoveUser(t *testing.T) {
	s := NewSet()

	s.AddUser(100)
	s.RemoveUser(100)
	if s.IsUserBlocked(100) {
		t.Error("移除后用户 100 不应在黑名单中")
	}
}

func TestSet_RemoveIP(t *testing.T) {
	s := NewSet()

	s.AddIP("1.2.3.4")
	s.RemoveIP("1.2.3.4")
	if s.IsIPBlocked("1.2.3.4") {
		t.Error("移除后 IP 不应在黑名单中")
	}
}

func TestSet_IsBlocked_Combined(t *testing.T) {
	s := NewSet()
	s.AddUser(100)
	s.AddIP("10.0.0.1")

	// 用户命中
	if !s.IsBlocked(100, "8.8.8.8") {
		t.Error("用户 100 在黑名单中，应被拦截")
	}
	// IP 命中
	if !s.IsBlocked(999, "10.0.0.1") {
		t.Error("IP 10.0.0.1 在黑名单中，应被拦截")
	}
	// 都不命中
	if s.IsBlocked(999, "8.8.8.8") {
		t.Error("两者都不在黑名单中，不应被拦截")
	}
	// 都命中
	if !s.IsBlocked(100, "10.0.0.1") {
		t.Error("两者都在黑名单中，应被拦截")
	}
}

func TestSet_BlockReason(t *testing.T) {
	s := NewSet()
	s.AddUser(100)
	s.AddIP("10.0.0.1")

	if reason := s.BlockReason(100, "8.8.8.8"); reason == "" {
		t.Error("用户 100 在黑名单中，应有拦截原因")
	}
	if reason := s.BlockReason(999, "10.0.0.1"); reason == "" {
		t.Error("IP 在黑名单中，应有拦截原因")
	}
	if reason := s.BlockReason(999, "8.8.8.8"); reason != "" {
		t.Errorf("不在黑名单中不应有原因，得到 %q", reason)
	}
}

func TestSet_Counts(t *testing.T) {
	s := NewSet()
	s.AddUser(1)
	s.AddUser(2)
	s.AddUser(3)
	s.AddIP("1.1.1.1")
	s.AddIP("2.2.2.2")

	if s.UserCount() != 3 {
		t.Errorf("用户数期望 3，实际 %d", s.UserCount())
	}
	if s.IPCount() != 2 {
		t.Errorf("IP 数期望 2，实际 %d", s.IPCount())
	}
}

func TestSet_DuplicateAdd(t *testing.T) {
	s := NewSet()
	s.AddUser(100)
	s.AddUser(100)
	s.AddUser(100)

	if s.UserCount() != 1 {
		t.Errorf("重复添加后用户数应为 1，实际 %d", s.UserCount())
	}
}

// ============================================================
// Manager 测试
// ============================================================

func TestManager_InitialEmpty(t *testing.T) {
	mgr := NewManager()
	if mgr.IsBlocked(12345, "1.2.3.4") {
		t.Error("初始黑名单应为空")
	}
}

func TestManager_AddAndCheck(t *testing.T) {
	mgr := NewManager()

	mgr.AddUser(100)
	mgr.AddIP("192.168.1.1")

	if !mgr.IsBlocked(100, "") {
		t.Error("用户 100 应在黑名单中")
	}
	if !mgr.IsBlocked(0, "192.168.1.1") {
		t.Error("IP 应在黑名单中")
	}
}

func TestManager_ReplaceAll(t *testing.T) {
	mgr := NewManager()
	mgr.AddUser(999) // 旧数据

	prefix := "/kaho/filter/blacklist/"
	keys := []string{
		prefix + "user/100",
		prefix + "user/200",
		prefix + "ip/10.0.0.1",
	}
	mgr.ReplaceAll(keys, prefix)

	// 旧数据应被清除
	if mgr.IsBlocked(999, "") {
		t.Error("全量替换后旧用户 999 不应在黑名单中")
	}
	// 新数据应存在
	if !mgr.IsBlocked(100, "") {
		t.Error("用户 100 应在黑名单中")
	}
	if !mgr.IsBlocked(200, "") {
		t.Error("用户 200 应在黑名单中")
	}
	if !mgr.IsBlocked(0, "10.0.0.1") {
		t.Error("IP 10.0.0.1 应在黑名单中")
	}
}

func TestManager_AddByKey(t *testing.T) {
	mgr := NewManager()

	mgr.AddByKey("user/42")
	mgr.AddByKey("ip/8.8.8.8")

	if !mgr.IsBlocked(42, "") {
		t.Error("AddByKey 后用户 42 应在黑名单中")
	}
	if !mgr.IsBlocked(0, "8.8.8.8") {
		t.Error("AddByKey 后 IP 应在黑名单中")
	}
}

func TestManager_RemoveByKey(t *testing.T) {
	mgr := NewManager()
	mgr.AddUser(42)
	mgr.AddIP("8.8.8.8")

	mgr.RemoveByKey("user/42")
	mgr.RemoveByKey("ip/8.8.8.8")

	if mgr.IsBlocked(42, "") {
		t.Error("RemoveByKey 后用户 42 不应在黑名单中")
	}
	if mgr.IsBlocked(0, "8.8.8.8") {
		t.Error("RemoveByKey 后 IP 不应在黑名单中")
	}
}

func TestManager_AddByKey_InvalidFormat(t *testing.T) {
	mgr := NewManager()
	// 无效格式不应 panic
	mgr.AddByKey("")
	mgr.AddByKey("noprefix")
	mgr.AddByKey("user/notanumber")
	mgr.RemoveByKey("")
	mgr.RemoveByKey("invalid")
}

func TestManager_BlockReason(t *testing.T) {
	mgr := NewManager()
	mgr.AddUser(100)

	reason := mgr.BlockReason(100, "")
	if reason == "" {
		t.Error("用户 100 在黑名单中应有原因")
	}
	reason = mgr.BlockReason(999, "")
	if reason != "" {
		t.Errorf("用户 999 不在黑名单中不应有原因，得到 %q", reason)
	}
}

func TestManager_ConcurrentAccess(t *testing.T) {
	mgr := NewManager()

	var wg sync.WaitGroup

	// 并发读写
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			mgr.AddUser(int64(idx))
			mgr.AddIP("10.0.0." + string(rune('0'+idx%10)))
			_ = mgr.IsBlocked(int64(idx), "")
		}(i)
	}

	// 并发全量替换
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mgr.ReplaceAll([]string{"user/1", "ip/1.1.1.1"}, "")
		}()
	}

	wg.Wait()
}
