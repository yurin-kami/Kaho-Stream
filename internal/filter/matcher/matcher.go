// Package matcher 提供基于 Aho-Corasick 算法的多模式敏感词匹配。
//
// 设计原则:
//   - 构建一次 AC 自动机，匹配无数次，时间复杂度 O(n + m)（n=文本长度, m=匹配数）
//   - 支持 Replace（替换为 *）和 Contains（是否命中）两种操作
//   - 线程安全: ACMatcher 构建完成后为只读结构，可安全并发使用
//   - 动态更新: 通过 MatcherManager 管理 ACMatcher 的热替换（atomic swap）
//
// 使用方式:
//
//	// 构建匹配器
//	m := matcher.Build([]string{"敏感词1", "敏感词2"})
//	// 检测
//	if m.Contains("这段文本包含敏感词1") { ... }
//	// 替换
//	result := m.Replace("这段文本包含敏感词1", '*')
//	// result == "这段文本包含***"
//
//	// 动态管理
//	mgr := matcher.NewManager()
//	mgr.Update([]string{"新敏感词"})
//	current := mgr.Get()
//	current.Contains("xxx")
package matcher

import (
	"sync/atomic"
	"unicode/utf8"
)

// ============================================================
// ACMatcher — Aho-Corasick 自动机
// ============================================================

// node 是 AC 自动机中的节点。
type node struct {
	children map[rune]*node // 子节点映射
	fail     *node          // 失败指针
	output   []string       // 在此节点结束的所有模式串
	depth    int            // 节点深度（从根到此节点的路径长度，按 rune 计）
}

// newNode 创建一个空节点。
func newNode(depth int) *node {
	return &node{
		children: make(map[rune]*node),
		depth:    depth,
	}
}

// ACMatcher 基于 Aho-Corasick 算法的多模式匹配器。
// 构建完成后为只读结构，可安全并发使用。
type ACMatcher struct {
	root     *node    // 自动机根节点
	patterns []string // 所有模式串（用于调试/序列化）
}

// Build 从敏感词列表构建 AC 自动机。
// 空列表或全空字符串会返回一个不匹配任何内容的空匹配器。
func Build(patterns []string) *ACMatcher {
	m := &ACMatcher{
		root: newNode(0),
	}

	// 阶段 1: 构建 Trie 树
	for _, p := range patterns {
		if p == "" {
			continue
		}
		m.patterns = append(m.patterns, p)
		m.insert(p)
	}

	// 阶段 2: BFS 构建失败指针
	m.buildFail()

	return m
}

// insert 将一个模式串插入 Trie 树。
func (m *ACMatcher) insert(pattern string) {
	cur := m.root
	depth := 0
	for _, r := range pattern {
		depth++
		child, ok := cur.children[r]
		if !ok {
			child = newNode(depth)
			cur.children[r] = child
		}
		cur = child
	}
	cur.output = append(cur.output, pattern)
}

// buildFail 使用 BFS 构建所有节点的失败指针。
func (m *ACMatcher) buildFail() {
	queue := make([]*node, 0)

	// 根节点的所有直接子节点的失败指针指向根
	for _, child := range m.root.children {
		child.fail = m.root
		queue = append(queue, child)
	}

	// BFS 逐层处理
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		for r, child := range cur.children {
			queue = append(queue, child)

			// 沿失败指针链查找
			fail := cur.fail
			for fail != nil {
				if next, ok := fail.children[r]; ok {
					child.fail = next
					break
				}
				fail = fail.fail
			}
			if child.fail == nil {
				child.fail = m.root
			}

			// 合并失败指针节点的 output（后缀链优化）
			if child.fail != m.root && len(child.fail.output) > 0 {
				child.output = append(child.output, child.fail.output...)
			}
		}
	}
}

// Contains 检查文本中是否包含任意敏感词。
// 比 Replace 更高效：命中第一个即返回。
func (m *ACMatcher) Contains(text string) bool {
	if m.root == nil || len(m.patterns) == 0 {
		return false
	}

	cur := m.root
	for _, r := range text {
		for cur != m.root {
			if _, ok := cur.children[r]; ok {
				break
			}
			cur = cur.fail
		}
		if next, ok := cur.children[r]; ok {
			cur = next
		}

		if len(cur.output) > 0 {
			return true
		}
	}
	return false
}

// Match 定位文本中所有敏感词匹配。
// 返回 (起始字节位置, 结束字节位置, 匹配的模式串) 列表。
// 结果按出现顺序排列。
type Match struct {
	Start   int    // 起始字节位置
	End     int    // 结束字节位置（不含）
	Pattern string // 匹配的模式串
}

// FindAll 返回文本中所有敏感词匹配。
func (m *ACMatcher) FindAll(text string) []Match {
	if m.root == nil || len(m.patterns) == 0 {
		return nil
	}

	var results []Match
	cur := m.root
	bytePos := 0

	for _, r := range text {
		runeLen := utf8.RuneLen(r)

		for cur != m.root {
			if _, ok := cur.children[r]; ok {
				break
			}
			cur = cur.fail
		}
		if next, ok := cur.children[r]; ok {
			cur = next
		}

		// 收集当前节点及其失败链上的所有匹配
		if len(cur.output) > 0 {
			endPos := bytePos + runeLen
			for _, pat := range cur.output {
				startPos := endPos - len(pat)
				results = append(results, Match{
					Start:   startPos,
					End:     endPos,
					Pattern: pat,
				})
			}
		}

		bytePos += runeLen
	}

	return results
}

// Replace 将文本中所有敏感词替换为指定字符。
// 每个匹配的 rune 替换为一个 mask 字符。
// 例如 Replace("测试敏感词abc", '*') → "测试***abc"
func (m *ACMatcher) Replace(text string, mask rune) string {
	if m.root == nil || len(m.patterns) == 0 {
		return text
	}

	matches := m.FindAll(text)
	if len(matches) == 0 {
		return text
	}

	// 构建字节级遮罩标记
	textBytes := []byte(text)
	masked := make([]bool, len(textBytes))
	for _, match := range matches {
		for i := match.Start; i < match.End && i < len(textBytes); i++ {
			masked[i] = true
		}
	}

	// 按 rune 遍历，被遮罩的 rune 替换为 mask
	var result []rune
	byteIdx := 0
	for _, r := range text {
		runeLen := utf8.RuneLen(r)
		if masked[byteIdx] {
			result = append(result, mask)
		} else {
			result = append(result, r)
		}
		byteIdx += runeLen
	}

	return string(result)
}

// PatternCount 返回匹配器中的模式串数量。
func (m *ACMatcher) PatternCount() int {
	return len(m.patterns)
}

// Patterns 返回匹配器中所有模式串的副本。
func (m *ACMatcher) Patterns() []string {
	cp := make([]string, len(m.patterns))
	copy(cp, m.patterns)
	return cp
}

// ============================================================
// MatcherManager — 匹配器的线程安全热替换管理
// ============================================================

// Manager 管理 ACMatcher 的生命周期，支持原子热替换。
// 使用 atomic.Pointer 实现无锁读取，更新时构建新 ACMatcher 后原子替换指针。
type Manager struct {
	matcher atomic.Pointer[ACMatcher]
}

// NewManager 创建一个新的匹配器管理器，初始匹配器为空。
func NewManager() *Manager {
	mgr := &Manager{}
	empty := Build(nil)
	mgr.matcher.Store(empty)
	return mgr
}

// Get 获取当前的 ACMatcher（无锁读取）。
func (mgr *Manager) Get() *ACMatcher {
	return mgr.matcher.Load()
}

// Update 使用新的敏感词列表重建 ACMatcher 并原子替换。
// 构建过程不阻塞读取。
func (mgr *Manager) Update(patterns []string) {
	newMatcher := Build(patterns)
	mgr.matcher.Store(newMatcher)
}
