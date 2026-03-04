package middleware

import (
	"log/slog"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway/response"
)

// ============================================================
// 令牌桶限流器
// ============================================================

// tokenBucket 简单的令牌桶实现。
type tokenBucket struct {
	tokens     float64   // 当前令牌数
	maxTokens  float64   // 桶容量
	refillRate float64   // 每秒补充令牌数
	lastRefill time.Time // 上次补充时间
}

// allow 尝试消耗一个令牌，返回是否允许。
func (tb *tokenBucket) allow(now time.Time) bool {
	// 补充令牌
	elapsed := now.Sub(tb.lastRefill).Seconds()
	tb.tokens += elapsed * tb.refillRate
	if tb.tokens > tb.maxTokens {
		tb.tokens = tb.maxTokens
	}
	tb.lastRefill = now

	if tb.tokens >= 1 {
		tb.tokens--
		return true
	}
	return false
}

// ============================================================
// 用户级限流器
// ============================================================

// RateLimiter 基于用户 ID 的限流器。
// 每个用户独立维护一个令牌桶。
type RateLimiter struct {
	mu         sync.Mutex
	buckets    map[int64]*tokenBucket
	maxTokens  float64
	refillRate float64
	// 过期清理间隔
	cleanupInterval time.Duration
	stopCh          chan struct{}
}

// NewRateLimiter 创建用户级限流器。
// rate: 每秒允许的请求数，burst: 突发容量。
func NewRateLimiter(rate float64, burst int) *RateLimiter {
	rl := &RateLimiter{
		buckets:         make(map[int64]*tokenBucket),
		maxTokens:       float64(burst),
		refillRate:      rate,
		cleanupInterval: 5 * time.Minute,
		stopCh:          make(chan struct{}),
	}
	go rl.cleanupLoop()
	return rl
}

// Allow 检查指定用户是否被允许。
func (rl *RateLimiter) Allow(userID int64) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	bucket, ok := rl.buckets[userID]
	if !ok {
		bucket = &tokenBucket{
			tokens:     rl.maxTokens,
			maxTokens:  rl.maxTokens,
			refillRate: rl.refillRate,
			lastRefill: now,
		}
		rl.buckets[userID] = bucket
	}
	return bucket.allow(now)
}

// Stop 停止后台清理协程。
func (rl *RateLimiter) Stop() {
	close(rl.stopCh)
}

// cleanupLoop 定期清理长时间不活跃的桶。
func (rl *RateLimiter) cleanupLoop() {
	ticker := time.NewTicker(rl.cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			rl.cleanup()
		case <-rl.stopCh:
			return
		}
	}
}

// cleanup 移除超过 10 分钟未活跃的令牌桶。
func (rl *RateLimiter) cleanup() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	threshold := time.Now().Add(-10 * time.Minute)
	for uid, bucket := range rl.buckets {
		if bucket.lastRefill.Before(threshold) {
			delete(rl.buckets, uid)
		}
	}
	slog.Debug("限流器清理完成", slog.Int("remaining_buckets", len(rl.buckets)))
}

// ============================================================
// Gin 限流中间件
// ============================================================

// RateLimit 返回基于用户 ID 的限流中间件。
// 需要在 JWTAuth 中间件之后使用（依赖上下文中的 user_id）。
func RateLimit(limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := GetUserID(c)
		if !ok {
			// 未登录用户不应该到达此中间件，但以防万一
			response.Unauthorized(c, "未授权")
			c.Abort()
			return
		}

		if !limiter.Allow(userID) {
			slog.Warn("用户请求被限流",
				slog.Int64("user_id", userID),
				slog.String("path", c.Request.URL.Path),
			)
			response.Error(c, response.CodeDanmakuRateLimited, "发送频率超限，请稍后再试")
			c.Abort()
			return
		}
		c.Next()
	}
}
