//go:build integration

// Package integration_test 提供 Kaho-Stream 集成测试。
//
// 运行方式: make test-integration
// 或: go test ./test/integration/... -tags=integration -count=1 -v
//
// 使用 SQLite 内存数据库替代 MySQL，mock HTTP 服务器替代 GitHub API，
// 无需任何外部服务即可运行完整的 Gateway HTTP 流程测试。
package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/middleware"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/ws"
	"github.com/yurin-kami/Kaho-Stream/internal/model"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
	ghclient "github.com/yurin-kami/Kaho-Stream/pkg/storage/github"
	ossclient "github.com/yurin-kami/Kaho-Stream/pkg/storage/oss"
)

// ============================================================
// 常量
// ============================================================

const (
	testJWTSecret = "integration-test-secret-key"
	testUserID    = int64(9527)
	testUsername  = "integration_tester"
)

// ============================================================
// testEnv: 集成测试环境
// ============================================================

// testEnv 封装集成测试所需的全部组件。
type testEnv struct {
	DB           *gorm.DB
	Server       *httptest.Server
	Client       *http.Client
	GitHubMock   *httptest.Server
	GitHubClient *ghclient.Client
	OSSClient    *ossclient.Client
	Hub          *ws.Hub
	Token        string // 预生成的 JWT Token
}

// setupTestEnv 创建完整的集成测试环境。
//
// 包含:
//   - SQLite 内存数据库（已完成 AutoMigrate）
//   - Mock GitHub API 服务器
//   - OSS 客户端（fake endpoint，预签名仅本地计算）
//   - 完整 Gateway 路由栈（含所有中间件）
//   - 预生成的 JWT Token
func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()

	// 1. SQLite 内存数据库
	db := setupSQLiteDB(t)

	// 2. Mock GitHub API 服务器
	ghMock := setupGitHubMockServer()
	ghClient := newTestGitHubClient(ghMock.URL)

	// 3. OSS 客户端（fake endpoint）
	ossClient := newTestOSSClient()

	// 4. WebSocket Hub
	hub := ws.NewHub()
	go hub.Run()

	// 5. 创建完整路由
	router := gateway.NewRouter(&gateway.RouterConfig{
		JWTSecret:      []byte(testJWTSecret),
		JWTExpire:      time.Hour,
		Hub:            hub,
		DanmakuLimiter: middleware.NewRateLimiter(100, 200), // 测试环境放宽限流
		DB:             db,
		GitHubClient:   ghClient,
		OSSClient:      ossClient,
	})

	server := httptest.NewServer(router)

	// 6. 预生成 JWT Token
	token, err := middleware.GenerateToken(testUserID, testUsername, []byte(testJWTSecret), time.Hour)
	if err != nil {
		t.Fatalf("生成测试 Token 失败: %v", err)
	}

	env := &testEnv{
		DB:           db,
		Server:       server,
		Client:       server.Client(),
		GitHubMock:   ghMock,
		GitHubClient: ghClient,
		OSSClient:    ossClient,
		Hub:          hub,
		Token:        token,
	}

	t.Cleanup(func() {
		server.Close()
		ghMock.Close()
	})

	return env
}

// ============================================================
// SQLite 数据库
// ============================================================

// setupSQLiteDB 创建 SQLite 内存数据库并执行 AutoMigrate。
func setupSQLiteDB(t *testing.T) *gorm.DB {
	t.Helper()

	// 使用 :memory: 创建独立内存数据库，每个测试互不干扰。
	// 限制 MaxOpenConns=1 确保所有操作使用同一连接（同一内存 DB）。
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开 SQLite 失败: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("获取 sql.DB 失败: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)

	// 迁移所有模型
	if err := db.AutoMigrate(
		&model.User{},
		&model.Video{},
		&model.Resource{},
		&model.UserBlockWord{},
		&model.Achievement{},
	); err != nil {
		t.Fatalf("AutoMigrate 失败: %v", err)
	}

	return db
}

// ============================================================
// Mock GitHub API 服务器
// ============================================================

// setupGitHubMockServer 创建模拟 GitHub Contents API 的 HTTP 服务器。
//
// 处理:
//   - PUT /repos/{owner}/{repo}/contents/{path} → 201 Created
//   - DELETE /repos/{owner}/{repo}/contents/{path} → 200 OK
func setupGitHubMockServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			// 模拟上传成功
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			resp := map[string]any{
				"content": map[string]any{
					"name":         "test.webp",
					"path":         strings.TrimPrefix(r.URL.Path, "/repos/test-owner/test-repo/contents/"),
					"sha":          "abc123def456",
					"size":         1024,
					"download_url": "https://raw.githubusercontent.com/test/file",
				},
			}
			json.NewEncoder(w).Encode(resp)

		case http.MethodDelete:
			// 模拟删除成功
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
}

// ============================================================
// 客户端工厂
// ============================================================

// newTestGitHubClient 创建指向 mock 服务器的 GitHub 图床客户端。
func newTestGitHubClient(mockURL string) *ghclient.Client {
	client := ghclient.New(&config.GitHubConfig{
		Owner:       "test-owner",
		Repo:        "test-repo",
		Branch:      "main",
		Token:       "test-token",
		CDNBaseURL:  "https://cdn.jsdelivr.net/gh",
		MaxFileSize: 10 * 1024 * 1024, // 10MB
		AllowedTypes: []string{
			"image/jpeg",
			"image/png",
			"image/webp",
			"image/gif",
		},
	})
	client.SetAPIBaseURL(mockURL)
	return client
}

// newTestOSSClient 创建使用 fake endpoint 的 OSS 客户端。
// S3 预签名是本地计算，不需要真实 S3 服务。
func newTestOSSClient() *ossclient.Client {
	return ossclient.New(&config.OSSConfig{
		Endpoint:         "test-oss.example.com",
		Bucket:           "test-bucket",
		AccessKeyID:      "test-key",
		AccessKeySecret:  "test-secret",
		PresignExpireSec: 900,
		CallbackURL:      "https://api.example.com/api/v1/upload/callback",
		MaxFileSize:      2 * 1024 * 1024 * 1024, // 2GB
		AllowedTypes: []string{
			"video/mp4",
			"video/webm",
			"video/x-matroska",
			"application/pdf",
		},
	})
}

// ============================================================
// 请求辅助函数
// ============================================================

// doGet 发送带 JWT 鉴权的 GET 请求。
func (e *testEnv) doGet(t *testing.T, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequest("GET", e.Server.URL+path, nil)
	if err != nil {
		t.Fatalf("创建 GET 请求失败: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+e.Token)
	resp, err := e.Client.Do(req)
	if err != nil {
		t.Fatalf("GET %s 失败: %v", path, err)
	}
	return resp
}

// doPost 发送带 JWT 鉴权的 JSON POST 请求。
func (e *testEnv) doPost(t *testing.T, path string, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest("POST", e.Server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("创建 POST 请求失败: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.Token)
	resp, err := e.Client.Do(req)
	if err != nil {
		t.Fatalf("POST %s 失败: %v", path, err)
	}
	return resp
}

// doPostNoAuth 发送不带 JWT 鉴权的 JSON POST 请求。
func (e *testEnv) doPostNoAuth(t *testing.T, path string, body string) *http.Response {
	t.Helper()
	resp, err := e.Client.Post(
		e.Server.URL+path,
		"application/json",
		strings.NewReader(body),
	)
	if err != nil {
		t.Fatalf("POST(noauth) %s 失败: %v", path, err)
	}
	return resp
}

// decodeJSON 解码 JSON 响应体。
func decodeJSON(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()

	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("解析 JSON 响应失败: %v", err)
	}
	return body
}

// assertStatus 断言 HTTP 状态码。
func assertStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Errorf("HTTP 状态码: got %d, want %d", resp.StatusCode, want)
	}
}

// assertCode 断言业务响应码。
func assertCode(t *testing.T, body map[string]any, want float64) {
	t.Helper()
	code, ok := body["code"].(float64)
	if !ok {
		t.Fatalf("响应体缺少 code 字段或类型错误: %v", body)
	}
	if code != want {
		t.Errorf("业务 code: got %v, want %v, message: %v", code, want, body["message"])
	}
}

// seedResource 向数据库插入一条测试资源记录。
func seedResource(t *testing.T, db *gorm.DB, r *model.Resource) {
	t.Helper()
	if err := db.Create(r).Error; err != nil {
		t.Fatalf("插入测试资源失败: %v", err)
	}
}

// ============================================================
// 数据库断言
// ============================================================

// getResourceFromDB 根据 ID 从数据库查询资源。
func getResourceFromDB(t *testing.T, db *gorm.DB, id string) *model.Resource {
	t.Helper()
	var res model.Resource
	if err := db.Where("id = ?", id).First(&res).Error; err != nil {
		t.Fatalf("查询资源 %s 失败: %v", id, err)
	}
	return &res
}

// countResources 返回资源表中的记录总数。
func countResources(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	db.Model(&model.Resource{}).Count(&count)
	return count
}

// formatJSON 格式化 JSON（用于调试输出）。
func formatJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// expectData 从响应体中提取 data 字段并断言不为 nil。
func expectData(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("响应缺少 data 字段或类型错误: %s", formatJSON(body))
	}
	return data
}

// unused 防止未使用的导入错误。
var _ = fmt.Sprintf
