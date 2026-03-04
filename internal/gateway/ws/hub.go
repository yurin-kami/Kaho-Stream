package ws

import (
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================
// Hub: 全局连接管理器
// ============================================================

// Hub 管理所有 WebSocket 连接，按视频 ID 分组。
// 支持房间级广播和精准推送。
type Hub struct {
	// rooms 按视频 ID 分组的连接集合: videoID -> set of *Conn
	rooms map[string]map[*Conn]struct{}
	mu    sync.RWMutex

	// 连接注册/注销通道
	registerCh   chan *Conn
	unregisterCh chan *Conn

	// 当前连接数（原子操作）
	connCount atomic.Int64

	// 配置
	heartbeatInterval time.Duration
	maxConnections    int

	// 弹幕消息处理回调（由外部注入，用于写入 Kafka 等）
	onDanmaku func(conn *Conn, msg *DanmakuData)

	// Redis 路由注册/注销回调（由外部注入）
	onRegister   func(videoID string, userID int64, podAddr string)
	onUnregister func(videoID string, userID int64)

	// 停止信号
	stopCh chan struct{}
}

// HubOption Hub 配置选项。
type HubOption func(*Hub)

// WithHeartbeatInterval 设置心跳间隔。
func WithHeartbeatInterval(d time.Duration) HubOption {
	return func(h *Hub) { h.heartbeatInterval = d }
}

// WithMaxConnections 设置最大连接数。
func WithMaxConnections(n int) HubOption {
	return func(h *Hub) { h.maxConnections = n }
}

// WithDanmakuHandler 设置弹幕消息处理回调。
func WithDanmakuHandler(fn func(conn *Conn, msg *DanmakuData)) HubOption {
	return func(h *Hub) { h.onDanmaku = fn }
}

// WithRouteRegister 设置 Redis 路由注册回调。
func WithRouteRegister(register func(videoID string, userID int64, podAddr string), unregister func(videoID string, userID int64)) HubOption {
	return func(h *Hub) {
		h.onRegister = register
		h.onUnregister = unregister
	}
}

// NewHub 创建连接管理器。
func NewHub(opts ...HubOption) *Hub {
	h := &Hub{
		rooms:             make(map[string]map[*Conn]struct{}),
		registerCh:        make(chan *Conn, 256),
		unregisterCh:      make(chan *Conn, 256),
		heartbeatInterval: 30 * time.Second,
		maxConnections:    50000,
		stopCh:            make(chan struct{}),
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// Run 启动 Hub 主循环，处理连接注册和注销。
// 应在单独的 goroutine 中运行。
func (h *Hub) Run() {
	for {
		select {
		case conn := <-h.registerCh:
			h.addConn(conn)
		case conn := <-h.unregisterCh:
			h.removeConn(conn)
		case <-h.stopCh:
			h.closeAll()
			return
		}
	}
}

// Stop 停止 Hub，关闭所有连接。
func (h *Hub) Stop() {
	close(h.stopCh)
}

// ============================================================
// 连接管理
// ============================================================

// Register 注册新连接。
func (h *Hub) Register(conn *Conn) {
	h.registerCh <- conn
}

// Unregister 注销连接。
func (h *Hub) Unregister(conn *Conn) {
	h.unregisterCh <- conn
}

// ConnCount 返回当前连接数。
func (h *Hub) ConnCount() int64 {
	return h.connCount.Load()
}

// IsFull 检查是否已达到最大连接数。
func (h *Hub) IsFull() bool {
	return h.connCount.Load() >= int64(h.maxConnections)
}

// RoomSize 返回指定视频房间的连接数。
func (h *Hub) RoomSize(videoID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[videoID])
}

// addConn 内部添加连接（在 Hub goroutine 中执行）。
func (h *Hub) addConn(conn *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, ok := h.rooms[conn.videoID]
	if !ok {
		room = make(map[*Conn]struct{})
		h.rooms[conn.videoID] = room
	}
	room[conn] = struct{}{}
	h.connCount.Add(1)

	slog.Info("WebSocket 连接建立",
		slog.Int64("user_id", conn.userID),
		slog.String("video_id", conn.videoID),
		slog.Int64("total_conns", h.connCount.Load()),
	)

	// 触发 Redis 路由注册回调
	if h.onRegister != nil {
		h.onRegister(conn.videoID, conn.userID, "")
	}
}

// removeConn 内部移除连接（在 Hub goroutine 中执行）。
func (h *Hub) removeConn(conn *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, ok := h.rooms[conn.videoID]
	if !ok {
		return
	}
	if _, exists := room[conn]; !exists {
		return
	}

	delete(room, conn)
	close(conn.send)
	h.connCount.Add(-1)

	// 清理空房间
	if len(room) == 0 {
		delete(h.rooms, conn.videoID)
	}

	slog.Info("WebSocket 连接断开",
		slog.Int64("user_id", conn.userID),
		slog.String("video_id", conn.videoID),
		slog.Int64("total_conns", h.connCount.Load()),
	)

	// 触发 Redis 路由注销回调
	if h.onUnregister != nil {
		h.onUnregister(conn.videoID, conn.userID)
	}
}

// closeAll 关闭所有连接。
func (h *Hub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()

	for videoID, room := range h.rooms {
		for conn := range room {
			close(conn.send)
		}
		delete(h.rooms, videoID)
	}
	h.connCount.Store(0)
	slog.Info("Hub 已关闭所有连接")
}

// ============================================================
// 消息广播与推送
// ============================================================

// BroadcastToRoom 向指定视频房间的所有连接广播消息。
func (h *Hub) BroadcastToRoom(videoID string, data []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	room, ok := h.rooms[videoID]
	if !ok {
		return
	}
	for conn := range room {
		conn.Send(data)
	}
}

// BroadcastDanmaku 向指定视频房间广播弹幕消息。
// 这是一个便利方法，自动将 DanmakuData 序列化为 WebSocket Message 格式。
func (h *Hub) BroadcastDanmaku(videoID string, danmaku *DanmakuData) {
	danmakuJSON, err := json.Marshal(danmaku)
	if err != nil {
		slog.Error("弹幕序列化失败", slog.String("error", err.Error()))
		return
	}
	msg, err := json.Marshal(Message{Type: MsgTypeDanmaku, Data: danmakuJSON})
	if err != nil {
		slog.Error("消息序列化失败", slog.String("error", err.Error()))
		return
	}
	h.BroadcastToRoom(videoID, msg)
}

// SendToUsers 向指定用户列表发送消息（精准推送）。
// 遍历所有房间查找目标用户。用于 Pusher gRPC 推送的下行分发。
func (h *Hub) SendToUsers(userIDs []int64, data []byte) int {
	if len(userIDs) == 0 {
		return 0
	}

	// 构建目标用户集合
	target := make(map[int64]struct{}, len(userIDs))
	for _, uid := range userIDs {
		target[uid] = struct{}{}
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	sent := 0
	for _, room := range h.rooms {
		for conn := range room {
			if _, ok := target[conn.userID]; ok {
				conn.Send(data)
				sent++
			}
		}
	}
	return sent
}

// HeartbeatInterval 返回配置的心跳间隔。
func (h *Hub) HeartbeatInterval() time.Duration {
	return h.heartbeatInterval
}

// OnDanmaku 返回弹幕处理回调。
func (h *Hub) OnDanmaku() func(conn *Conn, msg *DanmakuData) {
	return h.onDanmaku
}
