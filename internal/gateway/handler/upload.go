package handler

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway/middleware"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/response"
	"github.com/yurin-kami/Kaho-Stream/internal/model"
	"github.com/yurin-kami/Kaho-Stream/pkg/storage/github"
	"github.com/yurin-kami/Kaho-Stream/pkg/storage/oss"
)

// ============================================================
// 请求/响应 DTO
// ============================================================

// PresignRequest OSS 预签名上传请求。
type PresignRequest struct {
	Filename    string `json:"filename" binding:"required"`
	ContentType string `json:"content_type" binding:"required"`
	Size        int64  `json:"size" binding:"required,gt=0"`
	Type        string `json:"type" binding:"required,oneof=video attachment"`
}

// PresignResponse OSS 预签名上传响应。
type PresignResponse struct {
	ResourceID  string `json:"resource_id"`
	UploadURL   string `json:"upload_url"`
	CallbackURL string `json:"callback_url"`
	ExpiresAt   int64  `json:"expires_at"`
}

// CallbackRequest OSS 上传完成回调请求。
type CallbackRequest struct {
	ResourceID string `json:"resource_id" binding:"required"`
	Bucket     string `json:"bucket" binding:"required"`
	Object     string `json:"object" binding:"required"`
	Size       int64  `json:"size" binding:"required"`
	ETag       string `json:"etag"`
}

// ImageUploadResponse 图片上传响应。
type ImageUploadResponse struct {
	ResourceID string `json:"resource_id"`
	URL        string `json:"url"`
	Storage    string `json:"storage"`
}

// ResourceResponse 资源信息响应。
type ResourceResponse struct {
	ResourceID  string `json:"resource_id"`
	URL         string `json:"url"`
	Storage     string `json:"storage"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	CreatedAt   string `json:"created_at"`
}

// ============================================================
// UploadHandler 上传 Handler
// ============================================================

// UploadHandler 文件上传相关接口。
type UploadHandler struct {
	db        *gorm.DB
	ghClient  *github.Client
	ossClient *oss.Client
}

// NewUploadHandler 创建上传 Handler。
func NewUploadHandler(db *gorm.DB, ghClient *github.Client, ossClient *oss.Client) *UploadHandler {
	return &UploadHandler{
		db:        db,
		ghClient:  ghClient,
		ossClient: ossClient,
	}
}

// ============================================================
// 辅助函数
// ============================================================

// generateResourceID 生成资源唯一 ID（res_xxx 格式）。
func generateResourceID() string {
	return "res_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:24]
}

// fileExt 根据 MIME 类型推断文件扩展名。
func fileExt(contentType string) string {
	switch contentType {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/x-matroska":
		return ".mkv"
	default:
		return ""
	}
}

// githubPath 生成 GitHub 仓库内的文件路径。
// 格式: {type}/{userID}/{timestamp}_{hash}{ext}
func githubPath(resType string, userID int64, content []byte, contentType string) string {
	hash := fmt.Sprintf("%x", sha256.Sum256(content))[:12]
	ts := time.Now().Unix()
	ext := fileExt(contentType)
	if ext == "" {
		ext = filepath.Ext("file")
	}
	return fmt.Sprintf("%s/%d/%d_%s%s", resType, userID, ts, hash, ext)
}

// ossObjectKey 生成 OSS 对象存储路径。
// 格式: {type}/{resourceID}/{filename}
func ossObjectKey(resType string, resourceID string, filename string) string {
	return fmt.Sprintf("%s/%s/%s", resType, resourceID, filename)
}

// ============================================================
// Handler 方法
// ============================================================

// Image 上传图片至 GitHub 图床。
// POST /api/v1/upload/image
func (h *UploadHandler) Image(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未授权")
		return
	}

	// 获取上传文件
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "缺少文件: "+err.Error())
		return
	}
	defer file.Close()

	// 获取并校验资源类型
	resType := c.PostForm("type")
	if resType == "" {
		response.BadRequest(c, "缺少 type 参数")
		return
	}
	if resType != model.ResourceTypeAvatar && resType != model.ResourceTypeCover && resType != model.ResourceTypeEmoji {
		response.BadRequest(c, "type 必须为 avatar, cover 或 emoji")
		return
	}

	// 检测 Content-Type
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// 校验文件类型
	if !h.ghClient.IsAllowedType(contentType) {
		response.Error(c, response.CodeFileTypeNotSupported,
			fmt.Sprintf("不支持的文件类型: %s", contentType))
		return
	}

	// 校验文件大小
	if header.Size > h.ghClient.MaxFileSize() {
		response.Error(c, response.CodeFileTooLarge,
			fmt.Sprintf("文件大小 %d 超过限制 %d", header.Size, h.ghClient.MaxFileSize()))
		return
	}

	slog.Info("图片上传请求",
		slog.Int64("user_id", userID),
		slog.String("filename", header.Filename),
		slog.Int64("size", header.Size),
		slog.String("content_type", contentType),
		slog.String("type", resType),
	)

	// 读取文件内容
	content, err := io.ReadAll(file)
	if err != nil {
		slog.Error("读取上传文件失败", slog.String("error", err.Error()))
		response.InternalError(c, "读取文件失败")
		return
	}

	// 生成 GitHub 存储路径
	path := githubPath(resType, userID, content, contentType)

	// 上传至 GitHub
	result, err := h.ghClient.Upload(c.Request.Context(), path, content, contentType)
	if err != nil {
		slog.Error("GitHub 上传失败",
			slog.Int64("user_id", userID),
			slog.String("path", path),
			slog.String("error", err.Error()),
		)
		response.Error(c, response.CodeStorageUnavailable, "图片上传失败，请稍后重试")
		return
	}

	// 写入 MySQL 资源表
	resourceID := generateResourceID()
	sha := result.SHA
	resource := model.Resource{
		ID:          resourceID,
		OwnerID:     uint64(userID),
		Storage:     model.StorageGitHub,
		Type:        resType,
		Filename:    header.Filename,
		ObjectKey:   path,
		URL:         result.URL,
		ContentType: contentType,
		Size:        uint64(len(content)),
		SHA:         &sha,
		Status:      model.ResourceStatusNormal,
	}

	if err := h.db.Create(&resource).Error; err != nil {
		slog.Error("保存资源记录失败",
			slog.String("resource_id", resourceID),
			slog.String("error", err.Error()),
		)
		// 资源已上传到 GitHub，记录保存失败不影响 CDN 访问
		// 但返回错误让客户端知道需要重试
		response.InternalError(c, "保存资源记录失败")
		return
	}

	slog.Info("图片上传完成",
		slog.String("resource_id", resourceID),
		slog.String("cdn_url", result.URL),
	)

	response.OK(c, ImageUploadResponse{
		ResourceID: resourceID,
		URL:        result.URL,
		Storage:    model.StorageGitHub,
	})
}

// Presign 获取 OSS 预签名上传 URL。
// POST /api/v1/upload/presign
func (h *UploadHandler) Presign(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未授权")
		return
	}

	var req PresignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	// 校验文件类型
	if !h.ossClient.IsAllowedType(req.ContentType) {
		response.Error(c, response.CodeFileTypeNotSupported,
			fmt.Sprintf("不支持的文件类型: %s", req.ContentType))
		return
	}

	// 校验文件大小
	if req.Size > h.ossClient.MaxFileSize() {
		response.Error(c, response.CodeFileTooLarge,
			fmt.Sprintf("文件大小 %d 超过限制 %d", req.Size, h.ossClient.MaxFileSize()))
		return
	}

	slog.Info("OSS 预签名请求",
		slog.Int64("user_id", userID),
		slog.String("filename", req.Filename),
		slog.Int64("size", req.Size),
		slog.String("content_type", req.ContentType),
		slog.String("type", req.Type),
	)

	// 生成资源 ID 和 OSS 对象路径
	resourceID := generateResourceID()
	objectKey := ossObjectKey(req.Type, resourceID, req.Filename)

	// 生成预签名 PUT URL
	presignResult, err := h.ossClient.PresignPut(c.Request.Context(), objectKey, req.ContentType)
	if err != nil {
		slog.Error("生成预签名 URL 失败",
			slog.String("resource_id", resourceID),
			slog.String("error", err.Error()),
		)
		response.Error(c, response.CodeStorageUnavailable, "存储服务暂不可用")
		return
	}

	// 写入资源元数据（uploading 状态）
	resource := model.Resource{
		ID:          resourceID,
		OwnerID:     uint64(userID),
		Storage:     model.StorageOSS,
		Type:        req.Type,
		Filename:    req.Filename,
		ObjectKey:   objectKey,
		URL:         "", // 上传完成回调时填写
		ContentType: req.ContentType,
		Size:        uint64(req.Size),
		Status:      model.ResourceStatusUploading,
	}

	if err := h.db.Create(&resource).Error; err != nil {
		slog.Error("保存资源元数据失败",
			slog.String("resource_id", resourceID),
			slog.String("error", err.Error()),
		)
		response.InternalError(c, "保存资源记录失败")
		return
	}

	slog.Info("OSS 预签名 URL 已生成",
		slog.String("resource_id", resourceID),
		slog.String("object_key", objectKey),
		slog.Int64("expires_at", presignResult.ExpiresAt),
	)

	response.OK(c, PresignResponse{
		ResourceID:  resourceID,
		UploadURL:   presignResult.UploadURL,
		CallbackURL: h.ossClient.CallbackURL(),
		ExpiresAt:   presignResult.ExpiresAt,
	})
}

// Callback OSS 上传完成回调。
// POST /api/v1/upload/callback
func (h *UploadHandler) Callback(c *gin.Context) {
	var req CallbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	slog.Info("OSS 上传回调",
		slog.String("resource_id", req.ResourceID),
		slog.String("object", req.Object),
		slog.Int64("size", req.Size),
		slog.String("etag", req.ETag),
	)

	// 查询资源记录
	var resource model.Resource
	if err := h.db.Where("id = ? AND status = ?", req.ResourceID, model.ResourceStatusUploading).
		First(&resource).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.BadRequest(c, "资源不存在或状态异常")
			return
		}
		slog.Error("查询资源记录失败",
			slog.String("resource_id", req.ResourceID),
			slog.String("error", err.Error()),
		)
		response.InternalError(c, "查询资源失败")
		return
	}

	// 校验回调参数
	if req.Bucket != h.ossClient.Bucket() {
		slog.Warn("OSS 回调 bucket 不匹配",
			slog.String("expected", h.ossClient.Bucket()),
			slog.String("actual", req.Bucket),
		)
		response.BadRequest(c, "bucket 不匹配")
		return
	}

	// 生成对象访问 URL
	objectURL := h.ossClient.ObjectURL(req.Object)

	// 更新资源状态为正常
	updates := map[string]any{
		"url":    objectURL,
		"size":   uint64(req.Size),
		"status": model.ResourceStatusNormal,
	}
	if err := h.db.Model(&resource).Updates(updates).Error; err != nil {
		slog.Error("更新资源状态失败",
			slog.String("resource_id", req.ResourceID),
			slog.String("error", err.Error()),
		)
		response.InternalError(c, "更新资源状态失败")
		return
	}

	slog.Info("OSS 上传回调处理完成",
		slog.String("resource_id", req.ResourceID),
		slog.String("url", objectURL),
	)

	response.OK(c, gin.H{"url": objectURL})
}

// Resource 获取资源访问 URL。
// GET /api/v1/resource/:resource_id
func (h *UploadHandler) Resource(c *gin.Context) {
	resourceID := c.Param("resource_id")
	if resourceID == "" {
		response.BadRequest(c, "资源 ID 不能为空")
		return
	}

	slog.Debug("资源查询", slog.String("resource_id", resourceID))

	// 从 MySQL 查询资源信息
	var resource model.Resource
	if err := h.db.Where("id = ? AND status = ?", resourceID, model.ResourceStatusNormal).
		First(&resource).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, response.Body{
				Code:    response.CodeBadRequest,
				Message: "资源不存在",
			})
			return
		}
		slog.Error("查询资源失败",
			slog.String("resource_id", resourceID),
			slog.String("error", err.Error()),
		)
		response.InternalError(c, "查询资源失败")
		return
	}

	response.OK(c, ResourceResponse{
		ResourceID:  resource.ID,
		URL:         resource.URL,
		Storage:     resource.Storage,
		ContentType: resource.ContentType,
		Size:        int64(resource.Size),
		CreatedAt:   resource.CreatedAt.Format(time.RFC3339),
	})
}
