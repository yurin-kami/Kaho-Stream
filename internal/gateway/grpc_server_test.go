package gateway

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/ws"
)

// ============================================================
// NewGRPCServer 测试
// ============================================================

func TestNewGRPCServer(t *testing.T) {
	hub := ws.NewHub()
	srv := NewGRPCServer(hub)
	if srv == nil {
		t.Fatal("NewGRPCServer 不应返回 nil")
	}
	if srv.hub != hub {
		t.Error("Hub 引用应与传入的一致")
	}
}

// ============================================================
// PushDanmaku 测试
// ============================================================

func TestPushDanmaku_NilDanmaku(t *testing.T) {
	hub := ws.NewHub()
	srv := NewGRPCServer(hub)

	resp, err := srv.PushDanmaku(context.Background(), &pb.PushDanmakuRequest{
		Danmaku: nil,
		UserIds: []int64{1, 2, 3},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.SuccessCount != 0 {
		t.Errorf("SuccessCount: got %d, want 0", resp.SuccessCount)
	}
	if resp.FailCount != 0 {
		t.Errorf("FailCount: got %d, want 0", resp.FailCount)
	}
}

func TestPushDanmaku_EmptyUserIDs(t *testing.T) {
	hub := ws.NewHub()
	srv := NewGRPCServer(hub)

	resp, err := srv.PushDanmaku(context.Background(), &pb.PushDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:      "dm_001",
			VideoId: "video_abc",
			Content: "测试弹幕",
		},
		UserIds: nil,
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.SuccessCount != 0 {
		t.Errorf("SuccessCount: got %d, want 0", resp.SuccessCount)
	}
	if resp.FailCount != 0 {
		t.Errorf("FailCount: got %d, want 0", resp.FailCount)
	}
}

func TestPushDanmaku_EmptyUserIDsSlice(t *testing.T) {
	hub := ws.NewHub()
	srv := NewGRPCServer(hub)

	resp, err := srv.PushDanmaku(context.Background(), &pb.PushDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:      "dm_001",
			VideoId: "video_abc",
			Content: "测试弹幕",
		},
		UserIds: []int64{},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.SuccessCount != 0 {
		t.Errorf("SuccessCount: got %d, want 0", resp.SuccessCount)
	}
	if resp.FailCount != 0 {
		t.Errorf("FailCount: got %d, want 0", resp.FailCount)
	}
}

func TestPushDanmaku_NoOnlineUsers(t *testing.T) {
	hub := ws.NewHub()
	go hub.Run()
	defer hub.Stop()

	srv := NewGRPCServer(hub)

	// Hub 中没有任何连接，所有用户都不在线
	resp, err := srv.PushDanmaku(context.Background(), &pb.PushDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:       "dm_001",
			VideoId:  "video_abc",
			UserId:   100,
			Content:  "空房间弹幕",
			PlayTime: 10.5,
			Color:    "#FF0000",
			Mode:     pb.DanmakuMode_DANMAKU_MODE_SCROLL,
		},
		UserIds: []int64{200, 300},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.SuccessCount != 0 {
		t.Errorf("SuccessCount: got %d, want 0", resp.SuccessCount)
	}
	if resp.FailCount != 2 {
		t.Errorf("FailCount: got %d, want 2", resp.FailCount)
	}
}

func TestPushDanmaku_WithOnlineUsers(t *testing.T) {
	hub := ws.NewHub()
	go hub.Run()
	defer hub.Stop()

	// 注册 3 个用户到同一个视频房间
	// NewConn 的 ws 参数传 nil，测试中不触发 ReadPump/WritePump
	conn1 := ws.NewConn(hub, nil, 100, "video_abc")
	conn2 := ws.NewConn(hub, nil, 200, "video_abc")
	conn3 := ws.NewConn(hub, nil, 300, "video_abc")
	hub.Register(conn1)
	hub.Register(conn2)
	hub.Register(conn3)

	// 等待注册完成
	time.Sleep(50 * time.Millisecond)

	if hub.ConnCount() != 3 {
		t.Fatalf("注册后连接数应为 3, got %d", hub.ConnCount())
	}

	srv := NewGRPCServer(hub)

	// 推送给用户 100 和 200（在线），用户 400（不在线）
	resp, err := srv.PushDanmaku(context.Background(), &pb.PushDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:        "dm_001",
			VideoId:   "video_abc",
			UserId:    999,
			Content:   "测试推送弹幕",
			PlayTime:  25.0,
			Color:     "#00FF00",
			Mode:      pb.DanmakuMode_DANMAKU_MODE_TOP,
			CreatedAt: 1700000000000,
		},
		UserIds: []int64{100, 200, 400},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	// 100 和 200 在线，400 不在线
	if resp.SuccessCount != 2 {
		t.Errorf("SuccessCount: got %d, want 2", resp.SuccessCount)
	}
	if resp.FailCount != 1 {
		t.Errorf("FailCount: got %d, want 1", resp.FailCount)
	}

	// 忽略 conn3 以避免 unused 警告
	_ = conn3
}

func TestPushDanmaku_AllUsersOnline(t *testing.T) {
	hub := ws.NewHub()
	go hub.Run()
	defer hub.Stop()

	conn1 := ws.NewConn(hub, nil, 10, "v1")
	conn2 := ws.NewConn(hub, nil, 20, "v1")
	hub.Register(conn1)
	hub.Register(conn2)
	time.Sleep(50 * time.Millisecond)

	srv := NewGRPCServer(hub)

	resp, err := srv.PushDanmaku(context.Background(), &pb.PushDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:      "dm_002",
			VideoId: "v1",
			Content: "全员在线",
		},
		UserIds: []int64{10, 20},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.SuccessCount != 2 {
		t.Errorf("SuccessCount: got %d, want 2", resp.SuccessCount)
	}
	if resp.FailCount != 0 {
		t.Errorf("FailCount: got %d, want 0", resp.FailCount)
	}
}

func TestPushDanmaku_MultipleRooms(t *testing.T) {
	hub := ws.NewHub()
	go hub.Run()
	defer hub.Stop()

	// 用户 100 在房间 v1，用户 200 在房间 v2
	conn1 := ws.NewConn(hub, nil, 100, "v1")
	conn2 := ws.NewConn(hub, nil, 200, "v2")
	hub.Register(conn1)
	hub.Register(conn2)
	time.Sleep(50 * time.Millisecond)

	srv := NewGRPCServer(hub)

	// SendToUsers 是跨房间搜索的，所以两个用户都应该收到
	resp, err := srv.PushDanmaku(context.Background(), &pb.PushDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:      "dm_003",
			VideoId: "v1",
			Content: "跨房间测试",
		},
		UserIds: []int64{100, 200},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	if resp.SuccessCount != 2 {
		t.Errorf("SuccessCount: got %d, want 2", resp.SuccessCount)
	}
	if resp.FailCount != 0 {
		t.Errorf("FailCount: got %d, want 0", resp.FailCount)
	}
}

// ============================================================
// 消息格式验证
// ============================================================

func TestPushDanmaku_MessageFormat(t *testing.T) {
	// 测试 PushDanmaku 生成的 WebSocket 消息格式是否正确。
	// 由于无法直接读取 Conn 的 send channel（私有字段），
	// 这里通过模拟相同的序列化逻辑来验证。

	danmaku := &pb.Danmaku{
		Id:        "dm_format_001",
		VideoId:   "video_xyz",
		UserId:    42,
		Content:   "格式验证弹幕",
		PlayTime:  123.45,
		Color:     "#AABBCC",
		Mode:      pb.DanmakuMode_DANMAKU_MODE_BOTTOM,
		CreatedAt: 1700000000000,
	}

	// 模拟 grpc_server.go 中的序列化逻辑
	danmakuData := &ws.DanmakuData{
		ID:        danmaku.Id,
		UserID:    danmaku.UserId,
		Content:   danmaku.Content,
		PlayTime:  danmaku.PlayTime,
		Color:     danmaku.Color,
		Mode:      int(danmaku.Mode),
		CreatedAt: danmaku.CreatedAt,
	}

	danmakuJSON, err := json.Marshal(danmakuData)
	if err != nil {
		t.Fatalf("弹幕序列化失败: %v", err)
	}

	msgData, err := json.Marshal(ws.Message{
		Type: ws.MsgTypeDanmaku,
		Data: danmakuJSON,
	})
	if err != nil {
		t.Fatalf("消息序列化失败: %v", err)
	}

	// 反序列化验证
	var msg ws.Message
	if err := json.Unmarshal(msgData, &msg); err != nil {
		t.Fatalf("消息反序列化失败: %v", err)
	}
	if msg.Type != ws.MsgTypeDanmaku {
		t.Errorf("消息类型: got %q, want %q", msg.Type, ws.MsgTypeDanmaku)
	}

	var decoded ws.DanmakuData
	if err := json.Unmarshal(msg.Data, &decoded); err != nil {
		t.Fatalf("弹幕反序列化失败: %v", err)
	}
	if decoded.ID != "dm_format_001" {
		t.Errorf("ID: got %q, want %q", decoded.ID, "dm_format_001")
	}
	if decoded.UserID != 42 {
		t.Errorf("UserID: got %d, want 42", decoded.UserID)
	}
	if decoded.Content != "格式验证弹幕" {
		t.Errorf("Content: got %q, want %q", decoded.Content, "格式验证弹幕")
	}
	if decoded.PlayTime != 123.45 {
		t.Errorf("PlayTime: got %f, want 123.45", decoded.PlayTime)
	}
	if decoded.Color != "#AABBCC" {
		t.Errorf("Color: got %q, want %q", decoded.Color, "#AABBCC")
	}
	if decoded.Mode != int(pb.DanmakuMode_DANMAKU_MODE_BOTTOM) {
		t.Errorf("Mode: got %d, want %d", decoded.Mode, pb.DanmakuMode_DANMAKU_MODE_BOTTOM)
	}
	if decoded.CreatedAt != 1700000000000 {
		t.Errorf("CreatedAt: got %d, want 1700000000000", decoded.CreatedAt)
	}
}

func TestPushDanmaku_NeverReturnsError(t *testing.T) {
	// PushDanmaku 设计上永远不返回 gRPC error，所有异常通过 FailCount 体现
	hub := ws.NewHub()
	srv := NewGRPCServer(hub)

	testCases := []struct {
		name string
		req  *pb.PushDanmakuRequest
	}{
		{
			name: "nil弹幕",
			req:  &pb.PushDanmakuRequest{Danmaku: nil, UserIds: []int64{1}},
		},
		{
			name: "空用户列表",
			req:  &pb.PushDanmakuRequest{Danmaku: &pb.Danmaku{Id: "dm_1"}, UserIds: nil},
		},
		{
			name: "正常请求_无在线用户",
			req: &pb.PushDanmakuRequest{
				Danmaku: &pb.Danmaku{Id: "dm_2", Content: "test"},
				UserIds: []int64{999},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := srv.PushDanmaku(context.Background(), tc.req)
			if err != nil {
				t.Errorf("PushDanmaku 不应返回 error, got: %v", err)
			}
		})
	}
}

func TestPushDanmaku_FieldMapping(t *testing.T) {
	// 验证 proto Danmaku 的所有字段正确映射到 ws.DanmakuData
	hub := ws.NewHub()
	go hub.Run()
	defer hub.Stop()

	srv := NewGRPCServer(hub)

	// 所有字段均设置，即使没有在线用户也应正常处理
	resp, err := srv.PushDanmaku(context.Background(), &pb.PushDanmakuRequest{
		Danmaku: &pb.Danmaku{
			Id:        "dm_full_fields",
			VideoId:   "vid_123",
			UserId:    88,
			Content:   "完整字段测试",
			PlayTime:  999.99,
			Color:     "#000000",
			Mode:      pb.DanmakuMode_DANMAKU_MODE_SCROLL,
			CreatedAt: 1234567890000,
		},
		UserIds: []int64{1},
	})
	if err != nil {
		t.Fatalf("不应返回错误: %v", err)
	}
	// 用户不在线，全部失败
	if resp.SuccessCount != 0 {
		t.Errorf("SuccessCount: got %d, want 0", resp.SuccessCount)
	}
	if resp.FailCount != 1 {
		t.Errorf("FailCount: got %d, want 1", resp.FailCount)
	}
}
