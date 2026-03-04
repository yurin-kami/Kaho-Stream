// Package blacklist 提供用户/IP 黑名单管理。
//
// 设计原则:
//   - 基于 sync.Map 实现高并发读写
//   - 支持按用户 ID 和 IP 地址拦截
//   - 原子热替换: 通过 atomic.Pointer 支持全量更新（etcd Watch 触发）
//   - 增量操作: 通过 sync.Map 支持单条添加/删除
//
// 黑名单 etcd 存储格式:
//
//	/kaho/filter/blacklist/user/{user_id}  → "1"  （值不重要，存在即拦截）
//	/kaho/filter/blacklist/ip/{ip_addr}    → "1"
//
// 使用方式:
//
//	mgr := blacklist.NewManager()
//	mgr.AddUser(12345)
//	mgr.AddIP("192.168.1.100")
//	if mgr.IsBlocked(12345, "10.0.0.1") { ... }
package blacklist

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// ============================================================
// BlacklistSet — 黑名单集合
// ============================================================

// Set 黑名单集合，分别维护用户 ID 和 IP 地址。
type Set struct {
	users sync.Map // map[int64]struct{}
	ips   sync.Map // map[string]struct{}
}

// NewSet 创建空的黑名单集合。
func NewSet() *Set {
	return &Set{}
}

// AddUser 将用户 ID 加入黑名单。
func (s *Set) AddUser(userID int64) {
	s.users.Store(userID, struct{}{})
}

// RemoveUser 将用户 ID 从黑名单移除。
func (s *Set) RemoveUser(userID int64) {
	s.users.Delete(userID)
}

// IsUserBlocked 检查用户 ID 是否在黑名单中。
func (s *Set) IsUserBlocked(userID int64) bool {
	_, ok := s.users.Load(userID)
	return ok
}

// AddIP 将 IP 地址加入黑名单。
func (s *Set) AddIP(ip string) {
	s.ips.Store(ip, struct{}{})
}

// RemoveIP 将 IP 地址从黑名单移除。
func (s *Set) RemoveIP(ip string) {
	s.ips.Delete(ip)
}

// IsIPBlocked 检查 IP 地址是否在黑名单中。
func (s *Set) IsIPBlocked(ip string) bool {
	_, ok := s.ips.Load(ip)
	return ok
}

// IsBlocked 检查用户 ID 或 IP 是否在黑名单中。
// 任一命中即返回 true。
func (s *Set) IsBlocked(userID int64, ip string) bool {
	return s.IsUserBlocked(userID) || s.IsIPBlocked(ip)
}

// BlockReason 返回拦截原因（用于日志和响应）。
// 未被拦截时返回空字符串。
func (s *Set) BlockReason(userID int64, ip string) string {
	if s.IsUserBlocked(userID) {
		return fmt.Sprintf("用户 %d 在黑名单中", userID)
	}
	if s.IsIPBlocked(ip) {
		return fmt.Sprintf("IP %s 在黑名单中", ip)
	}
	return ""
}

// UserCount 返回用户黑名单数量。
func (s *Set) UserCount() int {
	count := 0
	s.users.Range(func(_, _ any) bool {
		count++
		return true
	})
	return count
}

// IPCount 返回 IP 黑名单数量。
func (s *Set) IPCount() int {
	count := 0
	s.ips.Range(func(_, _ any) bool {
		count++
		return true
	})
	return count
}

// ============================================================
// Manager — 黑名单管理器（支持热替换）
// ============================================================

// Manager 管理黑名单集合的生命周期，支持原子热替换和增量操作。
type Manager struct {
	set atomic.Pointer[Set]
}

// NewManager 创建新的黑名单管理器。
func NewManager() *Manager {
	mgr := &Manager{}
	mgr.set.Store(NewSet())
	return mgr
}

// Get 获取当前黑名单集合（无锁读取）。
func (mgr *Manager) Get() *Set {
	return mgr.set.Load()
}

// ReplaceAll 使用 etcd 全量数据替换黑名单。
// keys 格式示例: ["user/12345", "ip/192.168.1.1"]
// prefix 为 etcd 中 blacklist_prefix 的值，用于裁剪 key。
func (mgr *Manager) ReplaceAll(keys []string, prefix string) {
	newSet := NewSet()
	for _, key := range keys {
		// 去除前缀
		trimmed := strings.TrimPrefix(key, prefix)
		mgr.parseAndAdd(newSet, trimmed)
	}
	mgr.set.Store(newSet)
}

// AddByKey 根据 etcd key 增量添加黑名单条目。
// key 格式: "user/{user_id}" 或 "ip/{ip_addr}"（已去除前缀）。
func (mgr *Manager) AddByKey(key string) {
	mgr.parseAndAdd(mgr.Get(), key)
}

// RemoveByKey 根据 etcd key 增量移除黑名单条目。
func (mgr *Manager) RemoveByKey(key string) {
	s := mgr.Get()
	parts := strings.SplitN(key, "/", 2)
	if len(parts) != 2 {
		return
	}

	switch parts[0] {
	case "user":
		if uid, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
			s.RemoveUser(uid)
		}
	case "ip":
		s.RemoveIP(parts[1])
	}
}

// AddUser 直接添加用户到黑名单。
func (mgr *Manager) AddUser(userID int64) {
	mgr.Get().AddUser(userID)
}

// AddIP 直接添加 IP 到黑名单。
func (mgr *Manager) AddIP(ip string) {
	mgr.Get().AddIP(ip)
}

// IsBlocked 检查用户 ID 或 IP 是否在黑名单中。
func (mgr *Manager) IsBlocked(userID int64, ip string) bool {
	return mgr.Get().IsBlocked(userID, ip)
}

// BlockReason 返回拦截原因。
func (mgr *Manager) BlockReason(userID int64, ip string) string {
	return mgr.Get().BlockReason(userID, ip)
}

// parseAndAdd 解析 key 并添加到 Set。
func (mgr *Manager) parseAndAdd(s *Set, key string) {
	parts := strings.SplitN(key, "/", 2)
	if len(parts) != 2 {
		return
	}

	switch parts[0] {
	case "user":
		if uid, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
			s.AddUser(uid)
		}
	case "ip":
		s.AddIP(parts[1])
	}
}
