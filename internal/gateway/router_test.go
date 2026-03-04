package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway/middleware"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/ws"
)

// newTestRouter 创建测试用路由。
func newTestRouter() (*http.Client, *httptest.Server) {
	hub := ws.NewHub()
	go hub.Run()

	router := NewRouter(&RouterConfig{
		JWTSecret:      []byte("test-secret"),
		JWTExpire:      time.Hour,
		Hub:            hub,
		DanmakuLimiter: middleware.NewRateLimiter(5, 10),
	})

	server := httptest.NewServer(router)
	return server.Client(), server
}

func TestRouter_Health(t *testing.T) {
	client, server := newTestRouter()
	defer server.Close()

	resp, err := client.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("状态码: got %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	if body["status"] != "ok" {
		t.Errorf("status: got %v, want ok", body["status"])
	}
}

func TestRouter_LoginAndAuthenticatedRequest(t *testing.T) {
	client, server := newTestRouter()
	defer server.Close()

	// 1. 登录获取 Token
	loginBody := `{"username":"testuser","password":"password123"}`
	resp, err := client.Post(server.URL+"/api/v1/auth/login", "application/json", strings.NewReader(loginBody))
	if err != nil {
		t.Fatalf("登录请求失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("登录状态码: got %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var loginResp struct {
		Code int `json:"code"`
		Data struct {
			Token     string `json:"token"`
			ExpiresAt int64  `json:"expires_at"`
		} `json:"data"`
	}
	json.NewDecoder(resp.Body).Decode(&loginResp)
	if loginResp.Code != 0 {
		t.Fatalf("登录 code: got %d, want 0", loginResp.Code)
	}
	if loginResp.Data.Token == "" {
		t.Fatal("登录返回的 Token 为空")
	}

	// 2. 使用 Token 访问需鉴权的接口
	req, _ := http.NewRequest("GET", server.URL+"/api/v1/user/profile", nil)
	req.Header.Set("Authorization", "Bearer "+loginResp.Data.Token)
	resp2, err := client.Do(req)
	if err != nil {
		t.Fatalf("Profile 请求失败: %v", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Errorf("Profile 状态码: got %d, want %d", resp2.StatusCode, http.StatusOK)
	}
}

func TestRouter_UnauthorizedAccess(t *testing.T) {
	client, server := newTestRouter()
	defer server.Close()

	// 无 Token 访问需鉴权接口
	resp, err := client.Get(server.URL + "/api/v1/user/profile")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("状态码: got %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
}

func TestRouter_Register(t *testing.T) {
	client, server := newTestRouter()
	defer server.Close()

	body := `{"username":"newuser","password":"password123","email":"new@example.com"}`
	resp, err := client.Post(server.URL+"/api/v1/auth/register", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("注册请求失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("注册状态码: got %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

func TestRouter_VideoList(t *testing.T) {
	client, server := newTestRouter()
	defer server.Close()

	// 需要先获取 Token
	token := getTestToken(t, client, server)

	req, _ := http.NewRequest("GET", server.URL+"/api/v1/videos?page=1&page_size=10", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("视频列表请求失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("状态码: got %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

func TestRouter_DanmakuHistory(t *testing.T) {
	client, server := newTestRouter()
	defer server.Close()

	token := getTestToken(t, client, server)

	req, _ := http.NewRequest("GET", server.URL+"/api/v1/danmaku/history?video_id=vid_123", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("弹幕历史请求失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("状态码: got %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

func TestRouter_UploadCallback_NoAuth(t *testing.T) {
	client, server := newTestRouter()
	defer server.Close()

	// 验证回调端点不在 JWT 保护组内（不会返回 401）。
	// 注意: 测试路由不注入真实 DB，Callback 内部访问 nil DB 会 panic，
	// 被 Recovery 中间件捕获并返回 500。
	// 核心断言: 状态码 != 401（说明路由确实不需要 JWT）。
	body := `{"resource_id":"res_123","bucket":"test","object":"test/file.mp4","size":1024}`
	resp, err := client.Post(server.URL+"/api/v1/upload/callback", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("回调请求失败: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		t.Errorf("回调接口不应要求 JWT 鉴权, got 401")
	}

	// 预期 500 (nil DB panic recovery)，验证端点确实可达。
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("回调状态码: got %d, want %d (nil DB panic recovery)",
			resp.StatusCode, http.StatusInternalServerError)
	}
}

// getTestToken 登录并获取测试 Token。
func getTestToken(t *testing.T, client *http.Client, server *httptest.Server) string {
	t.Helper()
	body := `{"username":"testuser","password":"password123"}`
	resp, err := client.Post(server.URL+"/api/v1/auth/login", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("获取 Token 失败: %v", err)
	}
	defer resp.Body.Close()

	var loginResp struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	json.NewDecoder(resp.Body).Decode(&loginResp)
	return loginResp.Data.Token
}
