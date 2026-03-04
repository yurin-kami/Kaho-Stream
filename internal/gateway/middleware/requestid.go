package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ============================================================
// 上下文 Key
// ============================================================

const (
	// CtxKeyRequestID 请求 ID 在上下文中的 Key。
	CtxKeyRequestID = "request_id"
	// HeaderRequestID 请求 ID 的 HTTP 头名称。
	HeaderRequestID = "X-Request-ID"
)

// ============================================================
// 请求 ID 中间件
// ============================================================

// RequestID 注入请求 ID 中间件。
// 如果客户端通过 X-Request-ID 传入，则直接使用；否则生成 UUID v4。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader(HeaderRequestID)
		if requestID == "" {
			requestID = uuid.New().String()
		}
		c.Set(CtxKeyRequestID, requestID)
		c.Header(HeaderRequestID, requestID)
		c.Next()
	}
}

// ============================================================
// 请求日志中间件
// ============================================================

// AccessLog 请求日志中间件。
// 记录每个请求的方法、路径、状态码、延迟、客户端 IP。
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		raw := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		clientIP := c.ClientIP()

		// 从上下文获取请求 ID
		requestID, _ := c.Get(CtxKeyRequestID)
		rid, _ := requestID.(string)

		attrs := []slog.Attr{
			slog.String("request_id", rid),
			slog.String("method", c.Request.Method),
			slog.String("path", path),
			slog.Int("status", status),
			slog.Duration("latency", latency),
			slog.String("client_ip", clientIP),
			slog.Int("body_size", c.Writer.Size()),
		}
		if raw != "" {
			attrs = append(attrs, slog.String("query", raw))
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, slog.String("errors", c.Errors.String()))
		}

		// 根据状态码选择日志级别
		msg := "HTTP 请求"
		level := slog.LevelInfo
		if status >= 500 {
			level = slog.LevelError
		} else if status >= 400 {
			level = slog.LevelWarn
		}

		// 使用 slog.LogAttrs 进行结构化日志输出
		slogAttrs := make([]any, len(attrs))
		for i, a := range attrs {
			slogAttrs[i] = a
		}
		slog.Log(c.Request.Context(), level, msg, slogAttrs...)
	}
}

// ============================================================
// Recovery 中间件
// ============================================================

// Recovery 返回 panic 恢复中间件。
// 捕获 Handler 中的 panic，记录错误日志并返回 500。
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		requestID, _ := c.Get(CtxKeyRequestID)
		rid, _ := requestID.(string)

		slog.Error("HTTP Handler panic",
			slog.String("request_id", rid),
			slog.Any("error", recovered),
			slog.String("path", c.Request.URL.Path),
			slog.String("method", c.Request.Method),
		)

		c.AbortWithStatusJSON(500, gin.H{
			"code":    5001,
			"message": "内部服务错误",
		})
	})
}
