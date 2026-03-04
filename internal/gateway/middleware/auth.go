// Package middleware 提供 Gateway 的 Gin 中间件。
//
// 包含: JWT 鉴权、用户级限流、请求 ID 注入与请求日志等。
package middleware

import (
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway/response"
)

// ============================================================
// 上下文 Key 常量
// ============================================================

const (
	// CtxKeyUserID 存储在 gin.Context 中的用户 ID Key。
	CtxKeyUserID = "user_id"
	// CtxKeyUsername 存储在 gin.Context 中的用户名 Key。
	CtxKeyUsername = "username"
)

// ============================================================
// JWT Claims
// ============================================================

// Claims 自定义 JWT Claims。
type Claims struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// ============================================================
// JWT 工具函数
// ============================================================

// GenerateToken 生成 JWT Token。
// secret 为签名密钥，expire 为有效期。
func GenerateToken(userID int64, username string, secret []byte, expire time.Duration) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID:   userID,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(expire)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "kaho-stream",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// ParseToken 解析并验证 JWT Token，返回 Claims。
func ParseToken(tokenStr string, secret []byte) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (any, error) {
		return secret, nil
	})
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}
	return nil, jwt.ErrTokenInvalidClaims
}

// ============================================================
// JWT 鉴权中间件
// ============================================================

// JWTAuth 返回 JWT 鉴权中间件。
// 从 Authorization 头提取 Bearer Token，验证后将 user_id 和 username 注入上下文。
func JWTAuth(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			response.Unauthorized(c, "缺少 Authorization 头")
			c.Abort()
			return
		}

		// 提取 Bearer Token
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			response.Unauthorized(c, "Authorization 格式错误，应为 Bearer <token>")
			c.Abort()
			return
		}
		tokenStr := parts[1]

		// 解析验证 Token
		claims, err := ParseToken(tokenStr, secret)
		if err != nil {
			slog.Warn("JWT 验证失败",
				slog.String("error", err.Error()),
				slog.String("remote_addr", c.ClientIP()),
			)
			response.Unauthorized(c, "Token 无效或已过期")
			c.Abort()
			return
		}

		// 注入用户信息到上下文
		c.Set(CtxKeyUserID, claims.UserID)
		c.Set(CtxKeyUsername, claims.Username)
		c.Next()
	}
}

// GetUserID 从 gin.Context 中获取当前用户 ID。
// 必须在 JWTAuth 中间件之后使用。
func GetUserID(c *gin.Context) (int64, bool) {
	val, exists := c.Get(CtxKeyUserID)
	if !exists {
		return 0, false
	}
	uid, ok := val.(int64)
	return uid, ok
}

// GetUsername 从 gin.Context 中获取当前用户名。
// 必须在 JWTAuth 中间件之后使用。
func GetUsername(c *gin.Context) (string, bool) {
	val, exists := c.Get(CtxKeyUsername)
	if !exists {
		return "", false
	}
	name, ok := val.(string)
	return name, ok
}
