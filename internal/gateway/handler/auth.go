package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway/middleware"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/response"
)

// ============================================================
// 请求/响应 DTO
// ============================================================

// LoginRequest 登录请求体。
type LoginRequest struct {
	Username string `json:"username" binding:"required,min=2,max=32"`
	Password string `json:"password" binding:"required,min=6,max=64"`
}

// LoginResponse 登录响应。
type LoginResponse struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

// RegisterRequest 注册请求体。
type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=2,max=32"`
	Password string `json:"password" binding:"required,min=6,max=64"`
	Email    string `json:"email" binding:"required,email"`
}

// ProfileResponse 用户信息响应。
type ProfileResponse struct {
	UserID    int64  `json:"user_id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Level     int    `json:"level"`
	AvatarURL string `json:"avatar_url"`
	CreatedAt string `json:"created_at"`
}

// ============================================================
// AuthHandler 用户认证 Handler
// ============================================================

// AuthHandler 用户认证相关接口。
type AuthHandler struct {
	jwtSecret []byte
	jwtExpire time.Duration
}

// NewAuthHandler 创建认证 Handler。
func NewAuthHandler(jwtSecret []byte, jwtExpire time.Duration) *AuthHandler {
	return &AuthHandler{
		jwtSecret: jwtSecret,
		jwtExpire: jwtExpire,
	}
}

// Login 用户登录。
// POST /api/v1/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	// TODO: Phase 3+ 实现数据库查询和密码校验
	// 目前返回骨架响应
	slog.Info("用户登录请求",
		slog.String("username", req.Username),
		slog.String("client_ip", c.ClientIP()),
	)

	// 生成 Token（骨架阶段使用占位 user_id=1）
	token, err := middleware.GenerateToken(1, req.Username, h.jwtSecret, h.jwtExpire)
	if err != nil {
		response.InternalError(c, "Token 生成失败")
		return
	}

	response.OK(c, LoginResponse{
		Token:     token,
		ExpiresAt: time.Now().Add(h.jwtExpire).Unix(),
	})
}

// Register 用户注册。
// POST /api/v1/auth/register
func (h *AuthHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}

	// TODO: Phase 3+ 实现用户注册逻辑（密码哈希、写入 MySQL 等）
	slog.Info("用户注册请求",
		slog.String("username", req.Username),
		slog.String("email", req.Email),
	)

	response.OK(c, gin.H{"message": "注册成功"})
}

// ============================================================
// UserHandler 用户信息 Handler
// ============================================================

// UserHandler 用户信息相关接口。
type UserHandler struct{}

// NewUserHandler 创建用户信息 Handler。
func NewUserHandler() *UserHandler {
	return &UserHandler{}
}

// Profile 获取当前用户信息。
// GET /api/v1/user/profile
func (h *UserHandler) Profile(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "无法获取用户信息")
		return
	}
	username, _ := middleware.GetUsername(c)

	// TODO: Phase 3+ 从 MySQL 查询完整用户信息
	response.OK(c, ProfileResponse{
		UserID:    userID,
		Username:  username,
		Email:     "",
		Level:     1,
		AvatarURL: "",
		CreatedAt: time.Now().Format(time.RFC3339),
	})
}

// ============================================================
// HealthHandler 健康检查
// ============================================================

// Health 健康检查端点。
// GET /healthz
func Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"time":   time.Now().Unix(),
	})
}
