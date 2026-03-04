package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// ============================================================
// JWT 测试
// ============================================================

func TestGenerateAndParseToken(t *testing.T) {
	secret := []byte("test-secret-key")
	userID := int64(9527)
	username := "kaho"
	expire := time.Hour

	token, err := GenerateToken(userID, username, secret, expire)
	if err != nil {
		t.Fatalf("生成 Token 失败: %v", err)
	}
	if token == "" {
		t.Fatal("Token 为空")
	}

	claims, err := ParseToken(token, secret)
	if err != nil {
		t.Fatalf("解析 Token 失败: %v", err)
	}
	if claims.UserID != userID {
		t.Errorf("UserID: got %d, want %d", claims.UserID, userID)
	}
	if claims.Username != username {
		t.Errorf("Username: got %q, want %q", claims.Username, username)
	}
}

func TestParseToken_WrongSecret(t *testing.T) {
	secret := []byte("correct-secret")
	wrongSecret := []byte("wrong-secret")

	token, _ := GenerateToken(1, "test", secret, time.Hour)
	_, err := ParseToken(token, wrongSecret)
	if err == nil {
		t.Error("期望错误，但得到 nil")
	}
}

func TestParseToken_Expired(t *testing.T) {
	secret := []byte("test-secret")
	// 生成已过期的 Token（-1 秒）
	token, _ := GenerateToken(1, "test", secret, -time.Second)
	_, err := ParseToken(token, secret)
	if err == nil {
		t.Error("期望过期错误，但得到 nil")
	}
}

func TestParseToken_Invalid(t *testing.T) {
	_, err := ParseToken("invalid.token.string", []byte("secret"))
	if err == nil {
		t.Error("期望错误，但得到 nil")
	}
}

func TestJWTAuth_NoHeader(t *testing.T) {
	r := gin.New()
	r.Use(JWTAuth([]byte("secret")))
	r.GET("/test", func(c *gin.Context) {
		c.String(200, "ok")
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("状态码: got %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestJWTAuth_BadFormat(t *testing.T) {
	r := gin.New()
	r.Use(JWTAuth([]byte("secret")))
	r.GET("/test", func(c *gin.Context) {
		c.String(200, "ok")
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "NotBearer token123")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// 格式不是 "Bearer xxx" 也应返回 401
	if w.Code != http.StatusUnauthorized {
		t.Errorf("状态码: got %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestJWTAuth_ValidToken(t *testing.T) {
	secret := []byte("test-secret")
	r := gin.New()
	r.Use(JWTAuth(secret))
	r.GET("/test", func(c *gin.Context) {
		uid, ok := GetUserID(c)
		if !ok {
			t.Error("获取 UserID 失败")
		}
		if uid != 9527 {
			t.Errorf("UserID: got %d, want 9527", uid)
		}
		name, ok := GetUsername(c)
		if !ok {
			t.Error("获取 Username 失败")
		}
		if name != "kaho" {
			t.Errorf("Username: got %q, want %q", name, "kaho")
		}
		c.String(200, "ok")
	})

	token, _ := GenerateToken(9527, "kaho", secret, time.Hour)
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("状态码: got %d, want %d", w.Code, http.StatusOK)
	}
}

func TestJWTAuth_InvalidToken(t *testing.T) {
	r := gin.New()
	r.Use(JWTAuth([]byte("secret")))
	r.GET("/test", func(c *gin.Context) {
		c.String(200, "ok")
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer invalid.token.here")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("状态码: got %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

// ============================================================
// 限流器测试
// ============================================================

func TestRateLimiter_Allow(t *testing.T) {
	rl := NewRateLimiter(5, 5)
	defer rl.Stop()

	userID := int64(1)

	// 前 5 次应该全部允许（突发容量为 5）
	for i := 0; i < 5; i++ {
		if !rl.Allow(userID) {
			t.Errorf("第 %d 次请求应该被允许", i+1)
		}
	}

	// 第 6 次应该被拒绝（令牌已耗尽）
	if rl.Allow(userID) {
		t.Error("超出突发容量后应该被拒绝")
	}
}

func TestRateLimiter_DifferentUsers(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	defer rl.Stop()

	// 不同用户应各自独立限流
	if !rl.Allow(1) {
		t.Error("用户 1 第一次请求应该被允许")
	}
	if !rl.Allow(2) {
		t.Error("用户 2 第一次请求应该被允许")
	}

	// 但各自的第二次应该被拒绝
	if rl.Allow(1) {
		t.Error("用户 1 第二次请求应该被拒绝")
	}
	if rl.Allow(2) {
		t.Error("用户 2 第二次请求应该被拒绝")
	}
}

func TestRateLimiter_Refill(t *testing.T) {
	rl := NewRateLimiter(100, 1)
	defer rl.Stop()

	userID := int64(1)

	// 消耗掉令牌
	rl.Allow(userID)
	if rl.Allow(userID) {
		t.Error("令牌耗尽后应该被拒绝")
	}

	// 等待令牌补充（100/s = 10ms 补充 1 个）
	time.Sleep(20 * time.Millisecond)
	if !rl.Allow(userID) {
		t.Error("令牌补充后应该被允许")
	}
}

// ============================================================
// 请求 ID 中间件测试
// ============================================================

func TestRequestID_Generated(t *testing.T) {
	r := gin.New()
	r.Use(RequestID())
	r.GET("/test", func(c *gin.Context) {
		rid, exists := c.Get(CtxKeyRequestID)
		if !exists {
			t.Error("请求 ID 未注入上下文")
		}
		if rid.(string) == "" {
			t.Error("请求 ID 为空")
		}
		c.String(200, "ok")
	})

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// 响应头应包含 X-Request-ID
	if w.Header().Get(HeaderRequestID) == "" {
		t.Error("响应头缺少 X-Request-ID")
	}
}

func TestRequestID_FromClient(t *testing.T) {
	r := gin.New()
	r.Use(RequestID())
	r.GET("/test", func(c *gin.Context) {
		rid, _ := c.Get(CtxKeyRequestID)
		if rid.(string) != "client-request-id-123" {
			t.Errorf("请求 ID: got %q, want %q", rid, "client-request-id-123")
		}
		c.String(200, "ok")
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set(HeaderRequestID, "client-request-id-123")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Header().Get(HeaderRequestID) != "client-request-id-123" {
		t.Errorf("响应头 X-Request-ID: got %q, want %q",
			w.Header().Get(HeaderRequestID), "client-request-id-123")
	}
}

// ============================================================
// Recovery 中间件测试
// ============================================================

func TestRecovery_PanicRecovered(t *testing.T) {
	r := gin.New()
	r.Use(RequestID(), Recovery())
	r.GET("/panic", func(c *gin.Context) {
		panic("test panic")
	})

	req := httptest.NewRequest("GET", "/panic", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("状态码: got %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

// ============================================================
// GetUserID / GetUsername 未设置时的测试
// ============================================================

func TestGetUserID_NotSet(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	_, ok := GetUserID(c)
	if ok {
		t.Error("未设置时应返回 false")
	}
}

func TestGetUsername_NotSet(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	_, ok := GetUsername(c)
	if ok {
		t.Error("未设置时应返回 false")
	}
}
