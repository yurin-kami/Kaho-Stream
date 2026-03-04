package matcher

import (
	"strings"
	"testing"
)

// ============================================================
// ACMatcher 基础功能测试
// ============================================================

func TestBuild_EmptyPatterns(t *testing.T) {
	m := Build(nil)
	if m.PatternCount() != 0 {
		t.Errorf("空模式列表应返回 0 个模式，实际 %d", m.PatternCount())
	}
	if m.Contains("任意文本") {
		t.Error("空匹配器不应匹配任何内容")
	}
}

func TestBuild_EmptyStringsSkipped(t *testing.T) {
	m := Build([]string{"", "abc", "", "def", ""})
	if m.PatternCount() != 2 {
		t.Errorf("期望 2 个模式，实际 %d", m.PatternCount())
	}
}

func TestContains_SinglePattern(t *testing.T) {
	m := Build([]string{"敏感词"})

	tests := []struct {
		text string
		want bool
	}{
		{"这段文本包含敏感词哦", true},
		{"敏感词", true},
		{"前缀敏感词后缀", true},
		{"没有违规内容", false},
		{"敏感", false},
		{"感词", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := m.Contains(tt.text); got != tt.want {
			t.Errorf("Contains(%q) = %v, 期望 %v", tt.text, got, tt.want)
		}
	}
}

func TestContains_MultiplePatterns(t *testing.T) {
	m := Build([]string{"abc", "bcd", "xyz"})

	tests := []struct {
		text string
		want bool
	}{
		{"hello abc world", true},
		{"abcd", true}, // 同时匹配 abc 和 bcd
		{"xyz!", true},
		{"nothing here", false},
		{"ab cd yz", false},
	}

	for _, tt := range tests {
		if got := m.Contains(tt.text); got != tt.want {
			t.Errorf("Contains(%q) = %v, 期望 %v", tt.text, got, tt.want)
		}
	}
}

func TestContains_ChinesePatterns(t *testing.T) {
	m := Build([]string{"暴力", "色情", "赌博", "毒品"})

	tests := []struct {
		text string
		want bool
	}{
		{"这个视频有暴力内容", true},
		{"色情是违法的", true},
		{"我喜欢看动画片", false},
		{"暴", false},
		{"暴力色情赌博毒品", true},
	}

	for _, tt := range tests {
		if got := m.Contains(tt.text); got != tt.want {
			t.Errorf("Contains(%q) = %v, 期望 %v", tt.text, got, tt.want)
		}
	}
}

func TestContains_OverlappingPatterns(t *testing.T) {
	// 测试重叠模式: "he", "she", "his", "hers"
	m := Build([]string{"he", "she", "his", "hers"})

	tests := []struct {
		text string
		want bool
	}{
		{"she", true}, // 匹配 she 和 he
		{"his", true},
		{"hers", true},  // 匹配 hers, he
		{"hello", true}, // 匹配 he
		{"world", false},
	}

	for _, tt := range tests {
		if got := m.Contains(tt.text); got != tt.want {
			t.Errorf("Contains(%q) = %v, 期望 %v", tt.text, got, tt.want)
		}
	}
}

// ============================================================
// FindAll 测试
// ============================================================

func TestFindAll_Basic(t *testing.T) {
	m := Build([]string{"abc", "xyz"})
	matches := m.FindAll("hello abc world xyz end")

	if len(matches) != 2 {
		t.Fatalf("期望 2 个匹配，实际 %d", len(matches))
	}

	if matches[0].Pattern != "abc" {
		t.Errorf("第 1 个匹配应为 'abc'，实际 %q", matches[0].Pattern)
	}
	if matches[1].Pattern != "xyz" {
		t.Errorf("第 2 个匹配应为 'xyz'，实际 %q", matches[1].Pattern)
	}
}

func TestFindAll_Overlapping(t *testing.T) {
	m := Build([]string{"he", "she"})
	matches := m.FindAll("she")

	// 应该同时匹配 "she" 和 "he"
	if len(matches) < 1 {
		t.Fatal("至少应匹配 1 个模式")
	}

	patterns := make(map[string]bool)
	for _, match := range matches {
		patterns[match.Pattern] = true
	}
	if !patterns["she"] {
		t.Error("应匹配 'she'")
	}
	if !patterns["he"] {
		t.Error("应匹配 'he'")
	}
}

func TestFindAll_NoMatch(t *testing.T) {
	m := Build([]string{"abc"})
	matches := m.FindAll("xyz")
	if len(matches) != 0 {
		t.Errorf("期望 0 个匹配，实际 %d", len(matches))
	}
}

func TestFindAll_EmptyMatcher(t *testing.T) {
	m := Build(nil)
	matches := m.FindAll("any text")
	if matches != nil {
		t.Error("空匹配器的 FindAll 应返回 nil")
	}
}

func TestFindAll_Chinese(t *testing.T) {
	m := Build([]string{"敏感", "违规"})
	matches := m.FindAll("这是敏感内容和违规行为")

	if len(matches) != 2 {
		t.Fatalf("期望 2 个匹配，实际 %d", len(matches))
	}

	// 验证字节位置正确
	text := "这是敏感内容和违规行为"
	for _, match := range matches {
		extracted := text[match.Start:match.End]
		if extracted != match.Pattern {
			t.Errorf("提取文本 %q 与模式 %q 不匹配", extracted, match.Pattern)
		}
	}
}

// ============================================================
// Replace 测试
// ============================================================

func TestReplace_Basic(t *testing.T) {
	m := Build([]string{"敏感词", "违规"})

	tests := []struct {
		text string
		want string
	}{
		{"这是敏感词内容", "这是***内容"},
		{"违规行为", "**行为"},
		{"正常内容", "正常内容"},
		{"", ""},
		{"敏感词和违规", "***和**"},
	}

	for _, tt := range tests {
		if got := m.Replace(tt.text, '*'); got != tt.want {
			t.Errorf("Replace(%q) = %q, 期望 %q", tt.text, got, tt.want)
		}
	}
}

func TestReplace_ASCII(t *testing.T) {
	m := Build([]string{"bad", "evil"})
	got := m.Replace("this is bad and evil stuff", '*')
	want := "this is *** and **** stuff"
	if got != want {
		t.Errorf("Replace = %q, 期望 %q", got, want)
	}
}

func TestReplace_EmptyMatcher(t *testing.T) {
	m := Build(nil)
	text := "不会被修改"
	if got := m.Replace(text, '*'); got != text {
		t.Errorf("空匹配器不应修改文本，得到 %q", got)
	}
}

func TestReplace_CustomMask(t *testing.T) {
	m := Build([]string{"test"})
	got := m.Replace("this is a test", '#')
	want := "this is a ####"
	if got != want {
		t.Errorf("Replace = %q, 期望 %q", got, want)
	}
}

func TestReplace_OverlappingReplacement(t *testing.T) {
	// "abc" 和 "bcd" 在 "abcd" 中重叠
	m := Build([]string{"abc", "bcd"})
	got := m.Replace("abcd", '*')
	// a-b-c 被 "abc" 覆盖，b-c-d 被 "bcd" 覆盖 → 全部替换
	want := "****"
	if got != want {
		t.Errorf("Replace = %q, 期望 %q", got, want)
	}
}

// ============================================================
// PatternCount 和 Patterns 测试
// ============================================================

func TestPatternCount(t *testing.T) {
	m := Build([]string{"a", "b", "c"})
	if m.PatternCount() != 3 {
		t.Errorf("期望 3，实际 %d", m.PatternCount())
	}
}

func TestPatterns_ReturnsCopy(t *testing.T) {
	m := Build([]string{"x", "y"})
	p := m.Patterns()
	p[0] = "modified"
	// 修改副本不应影响原始数据
	if m.Patterns()[0] == "modified" {
		t.Error("Patterns() 应返回副本，不应影响内部数据")
	}
}

// ============================================================
// Manager 测试
// ============================================================

func TestManager_InitialEmpty(t *testing.T) {
	mgr := NewManager()
	m := mgr.Get()
	if m.PatternCount() != 0 {
		t.Errorf("初始匹配器应为空，实际 %d 个模式", m.PatternCount())
	}
	if m.Contains("anything") {
		t.Error("空匹配器不应匹配任何内容")
	}
}

func TestManager_Update(t *testing.T) {
	mgr := NewManager()

	// 第一次更新
	mgr.Update([]string{"hello", "world"})
	m := mgr.Get()
	if m.PatternCount() != 2 {
		t.Errorf("更新后期望 2 个模式，实际 %d", m.PatternCount())
	}
	if !m.Contains("hello world") {
		t.Error("应匹配 'hello world'")
	}

	// 第二次更新（热替换）
	mgr.Update([]string{"new", "patterns"})
	m = mgr.Get()
	if m.PatternCount() != 2 {
		t.Errorf("第二次更新后期望 2 个模式，实际 %d", m.PatternCount())
	}
	if m.Contains("hello") {
		t.Error("旧模式 'hello' 不应再匹配")
	}
	if !m.Contains("new patterns") {
		t.Error("新模式 'new' 应匹配")
	}
}

func TestManager_ConcurrentAccess(t *testing.T) {
	mgr := NewManager()
	mgr.Update([]string{"test"})

	done := make(chan struct{})

	// 并发读取
	for i := 0; i < 100; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			m := mgr.Get()
			_ = m.Contains("test text")
		}()
	}

	// 并发更新
	for i := 0; i < 10; i++ {
		go func(idx int) {
			defer func() { done <- struct{}{} }()
			mgr.Update([]string{"pattern" + strings.Repeat("x", idx)})
		}(i)
	}

	// 等待所有 goroutine 完成
	for i := 0; i < 110; i++ {
		<-done
	}
}

// ============================================================
// 边界场景测试
// ============================================================

func TestContains_SingleChar(t *testing.T) {
	m := Build([]string{"a"})
	if !m.Contains("a") {
		t.Error("单字符模式应匹配")
	}
	if !m.Contains("bab") {
		t.Error("应在字符串中匹配单字符")
	}
	if m.Contains("bbb") {
		t.Error("不应在不含该字符的字符串中匹配")
	}
}

func TestContains_LongPattern(t *testing.T) {
	long := strings.Repeat("abcdef", 100)
	m := Build([]string{long})
	if !m.Contains("prefix" + long + "suffix") {
		t.Error("应匹配长模式")
	}
	if m.Contains(long[:len(long)-1]) {
		t.Error("不应匹配不完整的长模式")
	}
}

func TestReplace_MixedChineseAndASCII(t *testing.T) {
	m := Build([]string{"bad词", "evil字"})
	got := m.Replace("这是bad词和evil字的测试", '*')
	// "bad词" = 4 rune → "****"，"evil字" = 5 rune → "*****"
	want := "这是****和*****的测试"
	if got != want {
		t.Errorf("Replace = %q, 期望 %q", got, want)
	}
}

// ============================================================
// Benchmark
// ============================================================

func BenchmarkContains_SmallDict(b *testing.B) {
	m := Build([]string{"敏感词", "违规内容", "非法", "暴力", "色情"})
	text := "这是一段正常的弹幕内容，没有任何违规的东西在里面"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Contains(text)
	}
}

func BenchmarkContains_LargeDict(b *testing.B) {
	// 模拟 10000 个敏感词
	patterns := make([]string, 10000)
	for i := range patterns {
		patterns[i] = "敏感词" + strings.Repeat("x", i%50)
	}
	m := Build(patterns)
	text := "这是一段正常的弹幕内容，没有任何违规的东西在里面，用于测试大词库性能"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Contains(text)
	}
}

func BenchmarkReplace_WithMatches(b *testing.B) {
	m := Build([]string{"敏感词", "违规", "非法"})
	text := "这段弹幕包含敏感词和违规内容以及非法信息"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Replace(text, '*')
	}
}
