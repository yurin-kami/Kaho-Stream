package handler

import (
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway/response"
)

// ============================================================
// 请求/响应 DTO
// ============================================================

// VideoListResponse 视频列表项。
type VideoListResponse struct {
	VideoID      string `json:"video_id"`
	Title        string `json:"title"`
	Duration     int    `json:"duration"`
	DanmakuCount int64  `json:"danmaku_count"`
	CoverURL     string `json:"cover_url"`
	CreatedAt    string `json:"created_at"`
}

// VideoDetailResponse 视频详情。
type VideoDetailResponse struct {
	VideoID      string `json:"video_id"`
	Title        string `json:"title"`
	Duration     int    `json:"duration"`
	DanmakuCount int64  `json:"danmaku_count"`
	CoverURL     string `json:"cover_url"`
	VideoURL     string `json:"video_url"`
	CreatedAt    string `json:"created_at"`
}

// ============================================================
// VideoHandler 视频 Handler
// ============================================================

// VideoHandler 视频相关接口。
type VideoHandler struct{}

// NewVideoHandler 创建视频 Handler。
func NewVideoHandler() *VideoHandler {
	return &VideoHandler{}
}

// List 获取视频列表（分页）。
// GET /api/v1/videos
func (h *VideoHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	keyword := c.Query("keyword")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	slog.Debug("视频列表查询",
		slog.Int("page", page),
		slog.Int("page_size", pageSize),
		slog.String("keyword", keyword),
	)

	// TODO: Phase 3+ 从 MySQL 查询视频列表
	response.OKPage(c, []VideoListResponse{}, 0, page, pageSize)
}

// Detail 获取视频详情。
// GET /api/v1/videos/:video_id
func (h *VideoHandler) Detail(c *gin.Context) {
	videoID := c.Param("video_id")
	if videoID == "" {
		response.BadRequest(c, "视频 ID 不能为空")
		return
	}

	slog.Debug("视频详情查询", slog.String("video_id", videoID))

	// TODO: Phase 3+ 从 MySQL 查询视频详情
	response.OK(c, VideoDetailResponse{
		VideoID: videoID,
	})
}
