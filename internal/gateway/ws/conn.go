// Package ws 提供 WebSocket 连接管理。
//
// 核心组件:
//   - Conn: 单个 WebSocket 连接的封装，处理读写和心跳
//   - Hub:  全局连接管理器，按视频 ID 分组管理连接，支持房间级广播
//
// 设计要点:
//   - 使用 sync.Pool 复用读写缓冲区，降低 GC 压力
//   - 心跳检测保活连接，默认 30s 间隔
//   - 用户上线时注册 Redis 路由，下线时清除
package ws

import (
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// ============================================================
// WebSocket 消息类型
// ============================================================

// MsgType WebSocket 消息类型常量。
const (
	MsgTypeDanmaku = "danmaku" // 弹幕消息
	MsgTypePing    = "ping"    // 客户端心跳
	MsgTypePong    = "pong"    // 服务端心跳响应
	MsgTypeAck     = "ack"     // 发送确认
	MsgTypeError   = "error"   // 错误通知
)

// Message WebSocket 传输的 JSON 消息格式。
type Message struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data,omitempty"`
}

// DanmakuData 弹幕消息的 data 字段。
type DanmakuData struct {
	ID       string  `json:"id,omitempty"`
	UserID   int64   `json:"user_id,omitempty"`
	Content  string  `json:"content"`
	PlayTime float64 `json:"play_time"`
	Color    string  `json:"color"`
	Mode     int     `json:"mode"`
	// 仅推送时携带
	CreatedAt int64 `json:"created_at,omitempty"`
}

// AckData 发送确认的 data 字段。
type AckData struct {
	DanmakuID string `json:"danmaku_id"`
}

// ErrorData 错误通知的 data 字段。
type ErrorData struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ============================================================
// 缓冲池
// ============================================================

// bufPool 复用 JSON 编码缓冲区，降低 GC 压力。
var bufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 0, 1024)
		return &buf
	},
}

// ============================================================
// Conn: 单个 WebSocket 连接
// ============================================================

// Conn 封装单个 WebSocket 连接。
type Conn struct {
	hub     *Hub
	ws      *websocket.Conn
	userID  int64
	videoID string
	send    chan []byte

	// 写锁，gorilla/websocket 不允许并发写
	writeMu sync.Mutex
}

// NewConn 创建 WebSocket 连接实例。
func NewConn(hub *Hub, ws *websocket.Conn, userID int64, videoID string) *Conn {
	return &Conn{
		hub:     hub,
		ws:      ws,
		userID:  userID,
		videoID: videoID,
		send:    make(chan []byte, 256),
	}
}

// UserID 返回连接所属的用户 ID。
func (c *Conn) UserID() int64 { return c.userID }

// VideoID 返回连接关联的视频 ID。
func (c *Conn) VideoID() string { return c.videoID }

// Send 向连接的发送通道写入数据。
func (c *Conn) Send(data []byte) {
	select {
	case c.send <- data:
	default:
		// 发送通道满，说明客户端消费太慢，关闭连接
		slog.Warn("WebSocket 发送通道已满，关闭连接",
			slog.Int64("user_id", c.userID),
			slog.String("video_id", c.videoID),
		)
		c.hub.Unregister(c)
	}
}

// ReadPump 从 WebSocket 读取消息的协程。
// 处理客户端发来的弹幕和心跳消息。
// msgHandler 为弹幕消息处理回调（写入 Kafka 等），由 Hub 注入。
func (c *Conn) ReadPump(heartbeatInterval time.Duration, msgHandler func(conn *Conn, msg *DanmakuData)) {
	defer func() {
		c.hub.Unregister(c)
		c.ws.Close()
	}()

	// 读取超时为心跳间隔的 3 倍
	c.ws.SetReadDeadline(time.Now().Add(heartbeatInterval * 3))
	c.ws.SetPongHandler(func(string) error {
		c.ws.SetReadDeadline(time.Now().Add(heartbeatInterval * 3))
		return nil
	})
	// 限制消息大小 (64KB)
	c.ws.SetReadLimit(65536)

	for {
		_, rawMsg, err := c.ws.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Warn("WebSocket 读取异常",
					slog.Int64("user_id", c.userID),
					slog.String("error", err.Error()),
				)
			}
			return
		}

		var msg Message
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			slog.Debug("WebSocket 消息格式错误",
				slog.Int64("user_id", c.userID),
				slog.String("error", err.Error()),
			)
			continue
		}

		switch msg.Type {
		case MsgTypePing:
			// 回复 pong
			c.sendPong()
			// 刷新读取超时
			c.ws.SetReadDeadline(time.Now().Add(heartbeatInterval * 3))

		case MsgTypeDanmaku:
			if msgHandler == nil {
				continue
			}
			var danmaku DanmakuData
			if err := json.Unmarshal(msg.Data, &danmaku); err != nil {
				slog.Debug("弹幕消息解析失败",
					slog.Int64("user_id", c.userID),
					slog.String("error", err.Error()),
				)
				continue
			}
			msgHandler(c, &danmaku)

		default:
			slog.Debug("未知 WebSocket 消息类型",
				slog.String("type", msg.Type),
				slog.Int64("user_id", c.userID),
			)
		}
	}
}

// WritePump 向 WebSocket 写入消息的协程。
// 从 send 通道读取数据并发送，同时定期发送 Ping 保活。
func (c *Conn) WritePump(heartbeatInterval time.Duration) {
	ticker := time.NewTicker(heartbeatInterval)
	defer func() {
		ticker.Stop()
		c.ws.Close()
	}()

	for {
		select {
		case data, ok := <-c.send:
			if !ok {
				// send 通道被关闭
				c.writeMu.Lock()
				c.ws.WriteMessage(websocket.CloseMessage, []byte{})
				c.writeMu.Unlock()
				return
			}
			c.writeMu.Lock()
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err := c.ws.WriteMessage(websocket.TextMessage, data)
			c.writeMu.Unlock()
			if err != nil {
				slog.Warn("WebSocket 写入失败",
					slog.Int64("user_id", c.userID),
					slog.String("error", err.Error()),
				)
				return
			}

		case <-ticker.C:
			c.writeMu.Lock()
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err := c.ws.WriteMessage(websocket.PingMessage, nil)
			c.writeMu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

// sendPong 发送 pong 响应。
func (c *Conn) sendPong() {
	pong, _ := json.Marshal(Message{Type: MsgTypePong})
	c.Send(pong)
}

// SendAck 发送弹幕确认。
func (c *Conn) SendAck(danmakuID string) {
	ackData, _ := json.Marshal(AckData{DanmakuID: danmakuID})
	msg, _ := json.Marshal(Message{Type: MsgTypeAck, Data: ackData})
	c.Send(msg)
}

// SendError 发送错误通知。
func (c *Conn) SendError(code int, message string) {
	errData, _ := json.Marshal(ErrorData{Code: code, Message: message})
	msg, _ := json.Marshal(Message{Type: MsgTypeError, Data: errData})
	c.Send(msg)
}
