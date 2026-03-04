//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"
)

// ============================================================
// 健康检查
// ============================================================

// TestGateway_Health 测试健康检查端点。
func TestGateway_Health(t *testing.T) {
	env := setupTestEnv(t)

	resp, err := env.Client.Get(env.Server.URL + "/healthz")
	if err != nil {
		t.Fatalf("健康检查请求失败: %v", err)
	}
	assertStatus(t, resp, http.StatusOK)

	body := decodeJSON(t, resp)
	if body["status"] != "ok" {
		t.Errorf("健康检查 status: got %v, want ok", body["status"])
	}
}

// ============================================================
// 认证流程
// ============================================================

// TestGateway_Auth_LoginAndAccess 测试登录获取 Token 后访问受保护端点。
func TestGateway_Auth_LoginAndAccess(t *testing.T) {
	env := setupTestEnv(t)

	// 1. 登录
	loginBody := `{"username":"testuser","password":"password123"}`
	resp := env.doPostNoAuth(t, "/api/v1/auth/login", loginBody)
	assertStatus(t, resp, http.StatusOK)

	body := decodeJSON(t, resp)
	assertCode(t, body, 0)

	data := expectData(t, body)
	token, ok := data["token"].(string)
	if !ok || token == "" {
		t.Fatalf("登录响应缺少 token: %s", formatJSON(data))
	}

	// 2. 使用获取的 Token 访问 profile
	req, _ := http.NewRequest("GET", env.Server.URL+"/api/v1/user/profile", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp2, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("profile 请求失败: %v", err)
	}
	assertStatus(t, resp2, http.StatusOK)

	profileBody := decodeJSON(t, resp2)
	assertCode(t, profileBody, 0)
}

// TestGateway_Auth_Register 测试用户注册端点。
func TestGateway_Auth_Register(t *testing.T) {
	env := setupTestEnv(t)

	body := `{"username":"newuser","password":"password123","email":"new@example.com"}`
	resp := env.doPostNoAuth(t, "/api/v1/auth/register", body)
	assertStatus(t, resp, http.StatusOK)

	respBody := decodeJSON(t, resp)
	assertCode(t, respBody, 0)
}

// TestGateway_Auth_UnauthorizedAccess 测试无 Token 访问受保护端点被拒绝。
func TestGateway_Auth_UnauthorizedAccess(t *testing.T) {
	env := setupTestEnv(t)

	resp, err := env.Client.Get(env.Server.URL + "/api/v1/user/profile")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	assertStatus(t, resp, http.StatusUnauthorized)
	resp.Body.Close()
}

// TestGateway_Auth_InvalidToken 测试无效 Token 被拒绝。
func TestGateway_Auth_InvalidToken(t *testing.T) {
	env := setupTestEnv(t)

	req, _ := http.NewRequest("GET", env.Server.URL+"/api/v1/user/profile", nil)
	req.Header.Set("Authorization", "Bearer invalid.token.here")
	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	assertStatus(t, resp, http.StatusUnauthorized)
	resp.Body.Close()
}

// ============================================================
// 视频 & 弹幕（skeleton handlers）
// ============================================================

// TestGateway_Video_List 测试视频列表端点。
func TestGateway_Video_List(t *testing.T) {
	env := setupTestEnv(t)

	resp := env.doGet(t, "/api/v1/videos?page=1&page_size=10")
	assertStatus(t, resp, http.StatusOK)

	body := decodeJSON(t, resp)
	assertCode(t, body, 0)
}

// TestGateway_Danmaku_History 测试弹幕历史端点。
func TestGateway_Danmaku_History(t *testing.T) {
	env := setupTestEnv(t)

	resp := env.doGet(t, "/api/v1/danmaku/history?video_id=test_vid")
	assertStatus(t, resp, http.StatusOK)

	body := decodeJSON(t, resp)
	assertCode(t, body, 0)
}

// ============================================================
// 路由保护
// ============================================================

// TestGateway_UploadEndpoints_AuthRequired 测试上传相关端点需要 JWT 鉴权。
func TestGateway_UploadEndpoints_AuthRequired(t *testing.T) {
	env := setupTestEnv(t)

	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		{"POST", "/api/v1/upload/image", ""},
		{"POST", "/api/v1/upload/presign", `{"filename":"t.mp4","content_type":"video/mp4","size":1,"type":"video"}`},
		{"GET", "/api/v1/resource/res_123", ""},
	}

	for _, ep := range endpoints {
		var resp *http.Response
		var err error

		if ep.method == "GET" {
			resp, err = env.Client.Get(env.Server.URL + ep.path)
		} else {
			resp, err = env.Client.Post(
				env.Server.URL+ep.path,
				"application/json",
				strings.NewReader(ep.body),
			)
		}
		if err != nil {
			t.Fatalf("%s %s 请求失败: %v", ep.method, ep.path, err)
		}

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s 未鉴权应返回 401, got %d", ep.method, ep.path, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

// TestGateway_Callback_NoAuthRequired 测试回调端点不需要 JWT。
func TestGateway_Callback_NoAuthRequired(t *testing.T) {
	env := setupTestEnv(t)

	// 回调端点虽然不需要 JWT，但会因为资源不存在返回 400
	// 关键断言: 不返回 401
	body := `{"resource_id":"res_test","bucket":"test","object":"test/f.mp4","size":1}`
	resp := env.doPostNoAuth(t, "/api/v1/upload/callback", body)

	if resp.StatusCode == http.StatusUnauthorized {
		t.Error("callback 端点不应需要 JWT 鉴权")
	}
	resp.Body.Close()
}

// TestGateway_NotFound 测试不存在的路由。
func TestGateway_NotFound(t *testing.T) {
	env := setupTestEnv(t)

	resp, err := env.Client.Get(env.Server.URL + "/api/v1/nonexistent")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	assertStatus(t, resp, http.StatusNotFound)
	resp.Body.Close()
}
