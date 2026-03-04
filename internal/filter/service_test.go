package filter

import (
	"testing"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
	"github.com/yurin-kami/Kaho-Stream/internal/filter/blacklist"
	"github.com/yurin-kami/Kaho-Stream/internal/filter/matcher"
)

// ============================================================
// Filter 逻辑测试（不依赖 Kafka/etcd，仅测试 Filter 方法）
// ============================================================

// newTestService 创建用于测试的 Service（不含 Kafka 连接）。
func newTestService(patterns []string, blockedUsers []int64) *Service {
	matcherMgr := matcher.NewManager()
	if len(patterns) > 0 {
		matcherMgr.Update(patterns)
	}

	blacklistMgr := blacklist.NewManager()
	for _, uid := range blockedUsers {
		blacklistMgr.AddUser(uid)
	}

	return &Service{
		matcherMgr:   matcherMgr,
		blacklistMgr: blacklistMgr,
	}
}

func TestFilter_NormalDanmaku(t *testing.T) {
	svc := newTestService([]string{"敏感词"}, nil)

	danmaku := &DanmakuMessage{
		ID:      "d1",
		VideoID: "v1",
		UserID:  100,
		Content: "这是一条正常弹幕",
	}

	result := svc.Filter(danmaku)
	if result.IsBlocked {
		t.Error("正常弹幕不应被拦截")
	}
	if result.Reason != "" {
		t.Errorf("正常弹幕不应有过滤原因，得到 %q", result.Reason)
	}
	if result.Danmaku.Content != "这是一条正常弹幕" {
		t.Errorf("正常弹幕内容不应被修改，得到 %q", result.Danmaku.Content)
	}
}

func TestFilter_SensitiveWord(t *testing.T) {
	svc := newTestService([]string{"敏感词", "违规"}, nil)

	danmaku := &DanmakuMessage{
		ID:      "d2",
		VideoID: "v1",
		UserID:  100,
		Content: "这包含敏感词内容",
	}

	result := svc.Filter(danmaku)
	if result.IsBlocked {
		t.Error("敏感词匹配应替换而非拦截")
	}
	if result.Reason != "敏感词替换" {
		t.Errorf("期望原因 '敏感词替换'，得到 %q", result.Reason)
	}
	if result.Danmaku.Content == "这包含敏感词内容" {
		t.Error("敏感词应被替换")
	}
	// 验证 ID 等其他字段保持不变
	if result.Danmaku.ID != "d2" {
		t.Errorf("弹幕 ID 不应变更，得到 %q", result.Danmaku.ID)
	}
}

func TestFilter_MultipleSensitiveWords(t *testing.T) {
	svc := newTestService([]string{"暴力", "色情"}, nil)

	danmaku := &DanmakuMessage{
		ID:      "d3",
		VideoID: "v1",
		UserID:  100,
		Content: "这是暴力和色情内容",
	}

	result := svc.Filter(danmaku)
	if result.IsBlocked {
		t.Error("不应被拦截")
	}
	// 两个敏感词都应被替换
	if result.Danmaku.Content != "这是**和**内容" {
		t.Errorf("期望 '这是**和**内容'，得到 %q", result.Danmaku.Content)
	}
}

func TestFilter_BlacklistedUser(t *testing.T) {
	svc := newTestService([]string{"敏感词"}, []int64{100})

	danmaku := &DanmakuMessage{
		ID:      "d4",
		VideoID: "v1",
		UserID:  100,
		Content: "正常内容但用户被封禁",
	}

	result := svc.Filter(danmaku)
	if !result.IsBlocked {
		t.Error("黑名单用户应被拦截")
	}
	if result.Reason == "" {
		t.Error("应有拦截原因")
	}
}

func TestFilter_BlacklistTakesPriority(t *testing.T) {
	svc := newTestService([]string{"敏感词"}, []int64{100})

	danmaku := &DanmakuMessage{
		ID:      "d5",
		VideoID: "v1",
		UserID:  100,
		Content: "包含敏感词的弹幕",
	}

	// 黑名单优先于敏感词过滤
	result := svc.Filter(danmaku)
	if !result.IsBlocked {
		t.Error("黑名单应优先于敏感词，直接拦截")
	}
	// 被拦截的弹幕内容不应被修改
	if result.Danmaku.Content != "包含敏感词的弹幕" {
		t.Error("被拦截的弹幕内容不应被替换")
	}
}

func TestFilter_EmptyContent(t *testing.T) {
	svc := newTestService([]string{"敏感词"}, nil)

	danmaku := &DanmakuMessage{
		ID:      "d6",
		VideoID: "v1",
		UserID:  100,
		Content: "",
	}

	result := svc.Filter(danmaku)
	if result.IsBlocked {
		t.Error("空内容不应被拦截")
	}
	if result.Danmaku.Content != "" {
		t.Error("空内容不应被修改")
	}
}

func TestFilter_NoPatterns(t *testing.T) {
	svc := newTestService(nil, nil)

	danmaku := &DanmakuMessage{
		ID:      "d7",
		VideoID: "v1",
		UserID:  100,
		Content: "任何内容都应通过",
	}

	result := svc.Filter(danmaku)
	if result.IsBlocked {
		t.Error("无敏感词时不应拦截")
	}
	if result.Danmaku.Content != "任何内容都应通过" {
		t.Error("内容不应被修改")
	}
}

func TestFilter_PreservesAllFields(t *testing.T) {
	svc := newTestService([]string{"xxx"}, nil)

	danmaku := &DanmakuMessage{
		ID:        "d8",
		VideoID:   "v123",
		UserID:    42,
		Content:   "hello xxx world",
		PlayTime:  12.5,
		Color:     "#FF0000",
		Mode:      1,
		CreatedAt: 1709568000000,
	}

	result := svc.Filter(danmaku)
	d := result.Danmaku

	if d.ID != "d8" {
		t.Errorf("ID 不匹配: %q", d.ID)
	}
	if d.VideoID != "v123" {
		t.Errorf("VideoID 不匹配: %q", d.VideoID)
	}
	if d.UserID != 42 {
		t.Errorf("UserID 不匹配: %d", d.UserID)
	}
	if d.PlayTime != 12.5 {
		t.Errorf("PlayTime 不匹配: %f", d.PlayTime)
	}
	if d.Color != "#FF0000" {
		t.Errorf("Color 不匹配: %q", d.Color)
	}
	if d.Mode != 1 {
		t.Errorf("Mode 不匹配: %d", d.Mode)
	}
	if d.CreatedAt != 1709568000000 {
		t.Errorf("CreatedAt 不匹配: %d", d.CreatedAt)
	}
	// Content 应被替换
	if d.Content != "hello *** world" {
		t.Errorf("Content 期望 'hello *** world'，得到 %q", d.Content)
	}
}

// ============================================================
// GRPCServer 测试
// ============================================================

func TestGRPCServer_NilDanmaku(t *testing.T) {
	svc := newTestService(nil, nil)
	grpcSrv := NewGRPCServer(svc)

	resp, err := grpcSrv.FilterDanmaku(nil, &pb.FilterDanmakuRequest{Danmaku: nil})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.IsBlocked {
		t.Error("空弹幕不应被拦截")
	}
}

func TestGRPCServer_NormalDanmaku(t *testing.T) {
	svc := newTestService([]string{"敏感词"}, nil)
	grpcSrv := NewGRPCServer(svc)

	resp, err := grpcSrv.FilterDanmaku(nil, &pb.FilterDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:       "d1",
			VideoId:  "v1",
			UserId:   100,
			Content:  "正常弹幕内容",
			PlayTime: 10.5,
			Color:    "#FFFFFF",
			Mode:     pb.DanmakuMode_DANMAKU_MODE_SCROLL,
		},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.IsBlocked {
		t.Error("正常弹幕不应被拦截")
	}
	if resp.Danmaku.Content != "正常弹幕内容" {
		t.Errorf("正常弹幕内容不应被修改，得到 %q", resp.Danmaku.Content)
	}
}

func TestGRPCServer_SensitiveContent(t *testing.T) {
	svc := newTestService([]string{"敏感词"}, nil)
	grpcSrv := NewGRPCServer(svc)

	resp, err := grpcSrv.FilterDanmaku(nil, &pb.FilterDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:      "d2",
			VideoId: "v1",
			UserId:  100,
			Content: "包含敏感词的弹幕",
		},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.IsBlocked {
		t.Error("敏感词应替换而非拦截")
	}
	if resp.Danmaku.Content == "包含敏感词的弹幕" {
		t.Error("敏感词应被替换")
	}
}

func TestGRPCServer_BlacklistedUser(t *testing.T) {
	svc := newTestService(nil, []int64{100})
	grpcSrv := NewGRPCServer(svc)

	resp, err := grpcSrv.FilterDanmaku(nil, &pb.FilterDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:      "d3",
			VideoId: "v1",
			UserId:  100,
			Content: "任何内容",
		},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if !resp.IsBlocked {
		t.Error("黑名单用户应被拦截")
	}
}
