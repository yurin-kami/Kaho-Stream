package ws

import (
	"encoding/json"
	"testing"
	"time"
)

// ============================================================
// Hub 测试
// ============================================================

func TestNewHub_Defaults(t *testing.T) {
	h := NewHub()
	if h.heartbeatInterval != 30*time.Second {
		t.Errorf("默认心跳间隔: got %v, want %v", h.heartbeatInterval, 30*time.Second)
	}
	if h.maxConnections != 50000 {
		t.Errorf("默认最大连接数: got %d, want 50000", h.maxConnections)
	}
	if h.ConnCount() != 0 {
		t.Errorf("初始连接数: got %d, want 0", h.ConnCount())
	}
}

func TestNewHub_WithOptions(t *testing.T) {
	h := NewHub(
		WithHeartbeatInterval(15*time.Second),
		WithMaxConnections(1000),
	)
	if h.heartbeatInterval != 15*time.Second {
		t.Errorf("心跳间隔: got %v, want %v", h.heartbeatInterval, 15*time.Second)
	}
	if h.maxConnections != 1000 {
		t.Errorf("最大连接数: got %d, want 1000", h.maxConnections)
	}
}

func TestHub_IsFull(t *testing.T) {
	h := NewHub(WithMaxConnections(1))
	if h.IsFull() {
		t.Error("空 Hub 不应该返回 IsFull=true")
	}

	// 模拟增加连接计数
	h.connCount.Store(1)
	if !h.IsFull() {
		t.Error("达到最大连接数后应返回 IsFull=true")
	}
}

func TestHub_RoomSize_Empty(t *testing.T) {
	h := NewHub()
	if h.RoomSize("video_123") != 0 {
		t.Errorf("空房间大小应为 0, got %d", h.RoomSize("video_123"))
	}
}

func TestHub_HeartbeatInterval(t *testing.T) {
	h := NewHub(WithHeartbeatInterval(45 * time.Second))
	if h.HeartbeatInterval() != 45*time.Second {
		t.Errorf("HeartbeatInterval: got %v, want %v", h.HeartbeatInterval(), 45*time.Second)
	}
}

func TestHub_OnDanmaku_Nil(t *testing.T) {
	h := NewHub()
	if h.OnDanmaku() != nil {
		t.Error("未设置回调时应返回 nil")
	}
}

func TestHub_OnDanmaku_Set(t *testing.T) {
	called := false
	handler := func(conn *Conn, msg *DanmakuData) {
		called = true
	}
	h := NewHub(WithDanmakuHandler(handler))
	fn := h.OnDanmaku()
	if fn == nil {
		t.Fatal("设置回调后不应返回 nil")
	}
	fn(nil, nil)
	if !called {
		t.Error("回调应被调用")
	}
}

// ============================================================
// Message 序列化测试
// ============================================================

func TestMessage_MarshalDanmaku(t *testing.T) {
	danmaku := DanmakuData{
		Content:  "前方高能！",
		PlayTime: 45.5,
		Color:    "#FFFFFF",
		Mode:     1,
	}
	danmakuJSON, err := json.Marshal(danmaku)
	if err != nil {
		t.Fatalf("弹幕序列化失败: %v", err)
	}

	msg := Message{
		Type: MsgTypeDanmaku,
		Data: danmakuJSON,
	}
	msgJSON, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("消息序列化失败: %v", err)
	}

	var decoded Message
	if err := json.Unmarshal(msgJSON, &decoded); err != nil {
		t.Fatalf("消息反序列化失败: %v", err)
	}
	if decoded.Type != MsgTypeDanmaku {
		t.Errorf("Type: got %q, want %q", decoded.Type, MsgTypeDanmaku)
	}

	var decodedDanmaku DanmakuData
	if err := json.Unmarshal(decoded.Data, &decodedDanmaku); err != nil {
		t.Fatalf("弹幕反序列化失败: %v", err)
	}
	if decodedDanmaku.Content != "前方高能！" {
		t.Errorf("Content: got %q, want %q", decodedDanmaku.Content, "前方高能！")
	}
	if decodedDanmaku.PlayTime != 45.5 {
		t.Errorf("PlayTime: got %f, want 45.5", decodedDanmaku.PlayTime)
	}
}

func TestMessage_MarshalAck(t *testing.T) {
	ack := AckData{DanmakuID: "dm_123"}
	ackJSON, _ := json.Marshal(ack)
	msg := Message{Type: MsgTypeAck, Data: ackJSON}
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("ACK 序列化失败: %v", err)
	}

	var decoded Message
	json.Unmarshal(data, &decoded)
	if decoded.Type != MsgTypeAck {
		t.Errorf("Type: got %q, want %q", decoded.Type, MsgTypeAck)
	}
}

func TestMessage_MarshalError(t *testing.T) {
	errData := ErrorData{Code: 2001, Message: "频率超限"}
	errJSON, _ := json.Marshal(errData)
	msg := Message{Type: MsgTypeError, Data: errJSON}
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("Error 序列化失败: %v", err)
	}

	var decoded Message
	json.Unmarshal(data, &decoded)
	if decoded.Type != MsgTypeError {
		t.Errorf("Type: got %q, want %q", decoded.Type, MsgTypeError)
	}

	var decodedErr ErrorData
	json.Unmarshal(decoded.Data, &decodedErr)
	if decodedErr.Code != 2001 {
		t.Errorf("Code: got %d, want 2001", decodedErr.Code)
	}
}

func TestMessage_Ping(t *testing.T) {
	msg := Message{Type: MsgTypePing}
	data, _ := json.Marshal(msg)
	var decoded Message
	json.Unmarshal(data, &decoded)
	if decoded.Type != MsgTypePing {
		t.Errorf("Type: got %q, want %q", decoded.Type, MsgTypePing)
	}
	if decoded.Data != nil {
		t.Error("Ping 消息的 Data 应为 nil")
	}
}

// ============================================================
// 消息类型常量测试
// ============================================================

func TestMessageTypeConstants(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"Danmaku", MsgTypeDanmaku, "danmaku"},
		{"Ping", MsgTypePing, "ping"},
		{"Pong", MsgTypePong, "pong"},
		{"Ack", MsgTypeAck, "ack"},
		{"Error", MsgTypeError, "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.value != tt.want {
				t.Errorf("got %q, want %q", tt.value, tt.want)
			}
		})
	}
}
