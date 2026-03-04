package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway/middleware"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/response"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/ws"
)

// ============================================================
// 请求/响应 DTO
// ============================================================

// SendDanmakuRequest HTTP 发送弹幕请求体。
type SendDanmakuRequest struct {
	VideoID  string  `json:"video_id" binding:"required"`
	Content  string  `json:"content" binding:"required,max=100"`
	PlayTime float64 `json:"play_time" binding:"gte=0"`
	Color    string  `json:"color" binding:"required"`
	Mode     int     `json:"mode" binding:"min=1,max=3"`
}

// DanmakuHistoryResponse 弹幕历史记录。
type DanmakuHistoryResponse struct {
	ID        string  `json:"id"`
	UserID    int64   `json:"user_id"`
	Content   string  `json:"content"`
	PlayTime  float64 `json:"play_time"`
	Color     string  `json:"color"`
	Mode      int     `json:"mode"`
	CreatedAt int64   `json:"created_at"`
}

// HeatmapPoint 热度图数据点。
type HeatmapPoint struct {
	Time  float64 `json:"time"`
	Count int     `json:"count"`
}

// HeatmapResponse 弹幕热度图响应。
type HeatmapResponse struct {
	VideoID    string         `json:"video_id"`
	Resolution int            `json:"resolution"`
	Points     []HeatmapPoint `json:"points"`
}

// ============================================================
// WebSocket 升级器
// ============================================================

// upgrader WebSocket 升级配置。
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// 允许跨域（生产环境应通过 Nginx 控制）
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// ============================================================
// DanmakuHandler 弹幕 Handler
// ============================================================

// DanmakuHandler 弹幕相关接口。
type DanmakuHandler struct {
	hub *ws.Hub
}

// NewDanmakuHandler 创建弹幕 Handler。
func NewDanmakuHandler(hub *ws.Hub) *DanmakuHandler {
	return &DanmakuHandler{hub: hub}
}

// Send 通过 HTTP 发送弹幕（备用通道）。
// POST /api/v1/danmaku/send
func (h *DanmakuHandler) Send(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未授权")
		return
	}

	var req SendDanmakuRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	slog.Info("HTTP 弹幕发送",
		slog.Int64("user_id", userID),
		slog.String("video_id", req.VideoID),
		slog.String("content", req.Content),
	)

	// TODO: Phase 3+ 写入 Kafka (danmaku-raw topic)
	response.OK(c, gin.H{"danmaku_id": "dm_placeholder"})
}

// History 获取视频历史弹幕。
// GET /api/v1/danmaku/history
func (h *DanmakuHandler) History(c *gin.Context) {
	videoID := c.Query("video_id")
	if videoID == "" {
		response.BadRequest(c, "video_id 不能为空")
		return
	}

	startTime, _ := strconv.ParseFloat(c.DefaultQuery("start_time", "0"), 64)
	endTime, _ := strconv.ParseFloat(c.DefaultQuery("end_time", "0"), 64)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "1000"))

	if limit < 1 || limit > 5000 {
		limit = 1000
	}

	slog.Debug("弹幕历史查询",
		slog.String("video_id", videoID),
		slog.Float64("start_time", startTime),
		slog.Float64("end_time", endTime),
		slog.Int("limit", limit),
	)

	// TODO: Phase 3+ 从 MongoDB 查询弹幕历史
	response.OK(c, []DanmakuHistoryResponse{})
}

// Heatmap 获取视频弹幕热度图。
// GET /api/v1/danmaku/heatmap
func (h *DanmakuHandler) Heatmap(c *gin.Context) {
	videoID := c.Query("video_id")
	if videoID == "" {
		response.BadRequest(c, "video_id 不能为空")
		return
	}

	resolution, _ := strconv.Atoi(c.DefaultQuery("resolution", "10"))
	if resolution < 1 {
		resolution = 10
	}

	slog.Debug("弹幕热度图查询",
		slog.String("video_id", videoID),
		slog.Int("resolution", resolution),
	)

	// TODO: Phase 3+ 从 MongoDB 聚合统计
	response.OK(c, HeatmapResponse{
		VideoID:    videoID,
		Resolution: resolution,
		Points:     []HeatmapPoint{},
	})
}

// ============================================================
// WebSocket 连接升级
// ============================================================

// WebSocket WebSocket 连接升级端点。
// GET /ws/danmaku?token={jwt_token}&video_id={video_id}
func (h *DanmakuHandler) WebSocket(c *gin.Context, jwtSecret []byte) {
	// 从查询参数获取 Token
	tokenStr := c.Query("token")
	if tokenStr == "" {
		response.Unauthorized(c, "缺少 token 参数")
		return
	}

	// 验证 Token
	claims, err := middleware.ParseToken(tokenStr, jwtSecret)
	if err != nil {
		response.Unauthorized(c, "Token 无效或已过期")
		return
	}

	// 获取视频 ID
	videoID := c.Query("video_id")
	if videoID == "" {
		response.BadRequest(c, "缺少 video_id 参数")
		return
	}

	// 检查连接数限制
	if h.hub.IsFull() {
		response.Error(c, response.CodeInternalError, "服务器连接数已满")
		return
	}

	// 升级为 WebSocket
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slog.Error("WebSocket 升级失败",
			slog.String("error", err.Error()),
			slog.String("client_ip", c.ClientIP()),
		)
		return
	}

	// 创建连接并注册到 Hub
	wsConn := ws.NewConn(h.hub, conn, claims.UserID, videoID)
	h.hub.Register(wsConn)

	// 启动读写协程
	go wsConn.WritePump(h.hub.HeartbeatInterval())
	go wsConn.ReadPump(h.hub.HeartbeatInterval(), h.hub.OnDanmaku())
}
