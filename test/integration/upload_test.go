//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"testing"

	"github.com/yurin-kami/Kaho-Stream/internal/model"
)

// ============================================================
// OSS 上传流程: Presign → Callback → Resource
// ============================================================

// TestUpload_Presign_Callback_Resource 测试完整的 OSS 上传流程。
// 1. Presign: 获取预签名 URL，数据库写入 uploading 状态记录
// 2. Callback: 模拟 OSS 回调，更新状态为 normal
// 3. Resource: 查询已上传资源，验证 URL 和状态
func TestUpload_Presign_Callback_Resource(t *testing.T) {
	env := setupTestEnv(t)

	// ---- 步骤 1: 获取预签名 URL ----
	presignBody := `{
		"filename": "test_video.mp4",
		"content_type": "video/mp4",
		"size": 104857600,
		"type": "video"
	}`
	resp := env.doPost(t, "/api/v1/upload/presign", presignBody)
	assertStatus(t, resp, http.StatusOK)

	body := decodeJSON(t, resp)
	assertCode(t, body, 0)

	data := expectData(t, body)

	resourceID, ok := data["resource_id"].(string)
	if !ok || resourceID == "" {
		t.Fatalf("presign 响应缺少 resource_id: %s", formatJSON(data))
	}
	uploadURL, ok := data["upload_url"].(string)
	if !ok || uploadURL == "" {
		t.Fatalf("presign 响应缺少 upload_url: %s", formatJSON(data))
	}
	callbackURL, ok := data["callback_url"].(string)
	if !ok || callbackURL == "" {
		t.Fatalf("presign 响应缺少 callback_url: %s", formatJSON(data))
	}
	expiresAt, ok := data["expires_at"].(float64)
	if !ok || expiresAt == 0 {
		t.Fatalf("presign 响应缺少 expires_at: %s", formatJSON(data))
	}

	t.Logf("Presign 成功: resource_id=%s, upload_url=%s...", resourceID, uploadURL[:50])

	// 验证数据库记录
	res := getResourceFromDB(t, env.DB, resourceID)
	if res.Status != model.ResourceStatusUploading {
		t.Errorf("预签名后资源状态应为 uploading(2), got %d", res.Status)
	}
	if res.Storage != model.StorageOSS {
		t.Errorf("存储后端应为 oss, got %s", res.Storage)
	}
	if res.OwnerID != uint64(testUserID) {
		t.Errorf("owner_id: got %d, want %d", res.OwnerID, testUserID)
	}
	if res.URL != "" {
		t.Errorf("上传中的资源不应有 URL, got %s", res.URL)
	}

	// ---- 步骤 2: 模拟 OSS 回调 ----
	callbackBody := fmt.Sprintf(`{
		"resource_id": "%s",
		"bucket": "test-bucket",
		"object": "video/%s/test_video.mp4",
		"size": 104857600,
		"etag": "\"abc123def456\""
	}`, resourceID, resourceID)

	resp = env.doPostNoAuth(t, "/api/v1/upload/callback", callbackBody)
	assertStatus(t, resp, http.StatusOK)

	body = decodeJSON(t, resp)
	assertCode(t, body, 0)

	// 验证回调返回了 URL
	callbackData := expectData(t, body)
	url, ok := callbackData["url"].(string)
	if !ok || url == "" {
		t.Fatalf("callback 响应缺少 url: %s", formatJSON(callbackData))
	}

	t.Logf("Callback 成功: url=%s", url)

	// 验证数据库记录已更新
	res = getResourceFromDB(t, env.DB, resourceID)
	if res.Status != model.ResourceStatusNormal {
		t.Errorf("回调后资源状态应为 normal(1), got %d", res.Status)
	}
	if res.URL == "" {
		t.Error("回调后资源 URL 不应为空")
	}

	// ---- 步骤 3: 查询资源信息 ----
	resp = env.doGet(t, "/api/v1/resource/"+resourceID)
	assertStatus(t, resp, http.StatusOK)

	body = decodeJSON(t, resp)
	assertCode(t, body, 0)

	resData := expectData(t, body)
	if resData["resource_id"] != resourceID {
		t.Errorf("resource_id: got %v, want %s", resData["resource_id"], resourceID)
	}
	if resData["storage"] != model.StorageOSS {
		t.Errorf("storage: got %v, want %s", resData["storage"], model.StorageOSS)
	}
	if resData["content_type"] != "video/mp4" {
		t.Errorf("content_type: got %v, want video/mp4", resData["content_type"])
	}

	t.Logf("Resource 查询成功: %s", formatJSON(resData))
}

// ============================================================
// Presign 错误用例
// ============================================================

// TestUpload_Presign_UnsupportedType 测试不支持的文件类型被拒绝。
func TestUpload_Presign_UnsupportedType(t *testing.T) {
	env := setupTestEnv(t)

	body := `{
		"filename": "test.txt",
		"content_type": "text/plain",
		"size": 1024,
		"type": "attachment"
	}`
	resp := env.doPost(t, "/api/v1/upload/presign", body)
	assertStatus(t, resp, http.StatusBadRequest)

	respBody := decodeJSON(t, resp)
	assertCode(t, respBody, 3001) // CodeFileTypeNotSupported
}

// TestUpload_Presign_FileTooLarge 测试超过大小限制的文件被拒绝。
func TestUpload_Presign_FileTooLarge(t *testing.T) {
	env := setupTestEnv(t)

	body := `{
		"filename": "huge.mp4",
		"content_type": "video/mp4",
		"size": 99999999999,
		"type": "video"
	}`
	resp := env.doPost(t, "/api/v1/upload/presign", body)
	assertStatus(t, resp, http.StatusRequestEntityTooLarge)

	respBody := decodeJSON(t, resp)
	assertCode(t, respBody, 3002) // CodeFileTooLarge
}

// TestUpload_Presign_InvalidParams 测试参数校验失败。
func TestUpload_Presign_InvalidParams(t *testing.T) {
	env := setupTestEnv(t)

	// 缺少 required 字段
	body := `{"filename": "test.mp4"}`
	resp := env.doPost(t, "/api/v1/upload/presign", body)
	assertStatus(t, resp, http.StatusBadRequest)
}

// TestUpload_Presign_NoAuth 测试未鉴权访问被拒绝。
func TestUpload_Presign_NoAuth(t *testing.T) {
	env := setupTestEnv(t)

	body := `{
		"filename": "test.mp4",
		"content_type": "video/mp4",
		"size": 1024,
		"type": "video"
	}`
	resp := env.doPostNoAuth(t, "/api/v1/upload/presign", body)
	assertStatus(t, resp, http.StatusUnauthorized)
}

// ============================================================
// Callback 错误用例
// ============================================================

// TestUpload_Callback_ResourceNotFound 测试资源不存在时的回调。
func TestUpload_Callback_ResourceNotFound(t *testing.T) {
	env := setupTestEnv(t)

	body := `{
		"resource_id": "res_nonexistent_id_12345678",
		"bucket": "test-bucket",
		"object": "test/file.mp4",
		"size": 1024
	}`
	resp := env.doPostNoAuth(t, "/api/v1/upload/callback", body)
	assertStatus(t, resp, http.StatusBadRequest)
}

// TestUpload_Callback_WrongBucket 测试 bucket 不匹配时的回调。
func TestUpload_Callback_WrongBucket(t *testing.T) {
	env := setupTestEnv(t)

	// 先 presign 创建一条 uploading 记录
	presignBody := `{
		"filename": "test.mp4",
		"content_type": "video/mp4",
		"size": 1024,
		"type": "video"
	}`
	resp := env.doPost(t, "/api/v1/upload/presign", presignBody)
	body := decodeJSON(t, resp)
	resourceID := expectData(t, body)["resource_id"].(string)

	// 使用错误的 bucket 回调
	callbackBody := fmt.Sprintf(`{
		"resource_id": "%s",
		"bucket": "wrong-bucket",
		"object": "test/file.mp4",
		"size": 1024
	}`, resourceID)

	resp = env.doPostNoAuth(t, "/api/v1/upload/callback", callbackBody)
	assertStatus(t, resp, http.StatusBadRequest)
}

// TestUpload_Callback_DuplicateCallback 测试重复回调（已变为 normal 状态后再次回调）。
func TestUpload_Callback_DuplicateCallback(t *testing.T) {
	env := setupTestEnv(t)

	// Presign
	presignBody := `{
		"filename": "test.mp4",
		"content_type": "video/mp4",
		"size": 1024,
		"type": "video"
	}`
	resp := env.doPost(t, "/api/v1/upload/presign", presignBody)
	body := decodeJSON(t, resp)
	resourceID := expectData(t, body)["resource_id"].(string)

	// 第一次 Callback（成功）
	callbackBody := fmt.Sprintf(`{
		"resource_id": "%s",
		"bucket": "test-bucket",
		"object": "video/%s/test.mp4",
		"size": 1024
	}`, resourceID, resourceID)

	resp = env.doPostNoAuth(t, "/api/v1/upload/callback", callbackBody)
	assertStatus(t, resp, http.StatusOK)

	// 第二次 Callback（应失败：资源已不在 uploading 状态）
	resp = env.doPostNoAuth(t, "/api/v1/upload/callback", callbackBody)
	assertStatus(t, resp, http.StatusBadRequest)
}

// ============================================================
// Resource 查询
// ============================================================

// TestUpload_Resource_NotFound 测试查询不存在的资源。
func TestUpload_Resource_NotFound(t *testing.T) {
	env := setupTestEnv(t)

	resp := env.doGet(t, "/api/v1/resource/res_does_not_exist_12345")
	assertStatus(t, resp, http.StatusNotFound)
}

// TestUpload_Resource_UploadingNotVisible 测试上传中的资源不可查询。
func TestUpload_Resource_UploadingNotVisible(t *testing.T) {
	env := setupTestEnv(t)

	// Presign 创建 uploading 记录
	presignBody := `{
		"filename": "test.mp4",
		"content_type": "video/mp4",
		"size": 1024,
		"type": "video"
	}`
	resp := env.doPost(t, "/api/v1/upload/presign", presignBody)
	body := decodeJSON(t, resp)
	resourceID := expectData(t, body)["resource_id"].(string)

	// 直接查询（状态仍为 uploading，不应返回）
	resp = env.doGet(t, "/api/v1/resource/"+resourceID)
	assertStatus(t, resp, http.StatusNotFound)
}

// ============================================================
// Image 上传（GitHub 图床）
// ============================================================

// TestUpload_Image_GitHub 测试通过 GitHub 图床上传图片。
func TestUpload_Image_GitHub(t *testing.T) {
	env := setupTestEnv(t)

	// 构造 multipart form
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	// 添加 type 字段
	writer.WriteField("type", "avatar")

	// 添加文件
	part, err := writer.CreateFormFile("file", "avatar.webp")
	if err != nil {
		t.Fatalf("创建 form file 失败: %v", err)
	}
	// 模拟一个 webp 文件内容
	fileContent := []byte("fake-webp-image-content-for-testing")
	part.Write(fileContent)
	writer.Close()

	// 发送请求
	req, err := http.NewRequest("POST", env.Server.URL+"/api/v1/upload/image", &buf)
	if err != nil {
		t.Fatalf("创建请求失败: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+env.Token)

	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("图片上传请求失败: %v", err)
	}

	// multipart 中文件的 Content-Type 由浏览器/客户端设定
	// 在这个测试中，CreateFormFile 默认设置为 application/octet-stream
	// 而 GitHub client 的 allowedTypes 不包含 application/octet-stream
	// 所以预期返回 3001 (不支持的类型)
	assertStatus(t, resp, http.StatusBadRequest)
	body := decodeJSON(t, resp)
	assertCode(t, body, 3001)
}

// TestUpload_Image_GitHub_WithContentType 测试带正确 Content-Type 的图片上传。
func TestUpload_Image_GitHub_WithContentType(t *testing.T) {
	env := setupTestEnv(t)

	// 构造 multipart form，手动设置文件 Content-Type
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	writer.WriteField("type", "avatar")

	// 创建带 Content-Type header 的 part
	h := make(map[string][]string)
	h["Content-Disposition"] = []string{`form-data; name="file"; filename="avatar.webp"`}
	h["Content-Type"] = []string{"image/webp"}
	part, err := writer.CreatePart(h)
	if err != nil {
		t.Fatalf("创建 form part 失败: %v", err)
	}
	fileContent := []byte("fake-webp-image-content-for-testing")
	part.Write(fileContent)
	writer.Close()

	req, err := http.NewRequest("POST", env.Server.URL+"/api/v1/upload/image", &buf)
	if err != nil {
		t.Fatalf("创建请求失败: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+env.Token)

	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	assertStatus(t, resp, http.StatusOK)

	body := decodeJSON(t, resp)
	assertCode(t, body, 0)

	data := expectData(t, body)
	resourceID, ok := data["resource_id"].(string)
	if !ok || resourceID == "" {
		t.Fatalf("响应缺少 resource_id: %s", formatJSON(data))
	}
	url, ok := data["url"].(string)
	if !ok || url == "" {
		t.Fatalf("响应缺少 url: %s", formatJSON(data))
	}
	if data["storage"] != model.StorageGitHub {
		t.Errorf("storage: got %v, want %s", data["storage"], model.StorageGitHub)
	}

	t.Logf("图片上传成功: resource_id=%s, url=%s", resourceID, url)

	// 验证数据库记录
	res := getResourceFromDB(t, env.DB, resourceID)
	if res.Status != model.ResourceStatusNormal {
		t.Errorf("图片上传后状态应为 normal(1), got %d", res.Status)
	}
	if res.Storage != model.StorageGitHub {
		t.Errorf("storage: got %s, want github", res.Storage)
	}
	if res.SHA == nil || *res.SHA == "" {
		t.Error("GitHub 上传应记录 SHA")
	}

	// 验证资源数量
	if count := countResources(t, env.DB); count != 1 {
		t.Errorf("资源总数: got %d, want 1", count)
	}
}

// TestUpload_Image_NoFile 测试缺少文件的图片上传。
func TestUpload_Image_NoFile(t *testing.T) {
	env := setupTestEnv(t)

	// 不包含 file 字段的 multipart form
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	writer.WriteField("type", "avatar")
	writer.Close()

	req, _ := http.NewRequest("POST", env.Server.URL+"/api/v1/upload/image", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+env.Token)

	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	assertStatus(t, resp, http.StatusBadRequest)
	resp.Body.Close()
}

// TestUpload_Image_InvalidType 测试无效的资源类型。
func TestUpload_Image_InvalidType(t *testing.T) {
	env := setupTestEnv(t)

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	writer.WriteField("type", "invalid_type")

	h := make(map[string][]string)
	h["Content-Disposition"] = []string{`form-data; name="file"; filename="test.webp"`}
	h["Content-Type"] = []string{"image/webp"}
	part, _ := writer.CreatePart(h)
	part.Write([]byte("content"))
	writer.Close()

	req, _ := http.NewRequest("POST", env.Server.URL+"/api/v1/upload/image", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+env.Token)

	resp, err := env.Client.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	assertStatus(t, resp, http.StatusBadRequest)
	resp.Body.Close()
}

// ============================================================
// 数据库一致性
// ============================================================

// TestUpload_DBConsistency_MultipleResources 测试多次上传后数据库记录一致。
func TestUpload_DBConsistency_MultipleResources(t *testing.T) {
	env := setupTestEnv(t)

	// 创建 3 个预签名记录
	resourceIDs := make([]string, 3)
	for i := 0; i < 3; i++ {
		presignBody := fmt.Sprintf(`{
			"filename": "video_%d.mp4",
			"content_type": "video/mp4",
			"size": %d,
			"type": "video"
		}`, i, (i+1)*1024*1024)

		resp := env.doPost(t, "/api/v1/upload/presign", presignBody)
		assertStatus(t, resp, http.StatusOK)
		body := decodeJSON(t, resp)
		resourceIDs[i] = expectData(t, body)["resource_id"].(string)
	}

	// 验证 3 条记录都存在且 ID 唯一
	if count := countResources(t, env.DB); count != 3 {
		t.Errorf("资源总数: got %d, want 3", count)
	}

	// 只对第 1 和第 3 个执行回调
	for _, idx := range []int{0, 2} {
		callbackBody := fmt.Sprintf(`{
			"resource_id": "%s",
			"bucket": "test-bucket",
			"object": "video/%s/video.mp4",
			"size": %d
		}`, resourceIDs[idx], resourceIDs[idx], (idx+1)*1024*1024)

		resp := env.doPostNoAuth(t, "/api/v1/upload/callback", callbackBody)
		assertStatus(t, resp, http.StatusOK)
	}

	// 验证状态: 第 0、2 个 normal，第 1 个 uploading
	for i, id := range resourceIDs {
		res := getResourceFromDB(t, env.DB, id)
		if i == 1 {
			if res.Status != model.ResourceStatusUploading {
				t.Errorf("资源 %d 应为 uploading(2), got %d", i, res.Status)
			}
		} else {
			if res.Status != model.ResourceStatusNormal {
				t.Errorf("资源 %d 应为 normal(1), got %d", i, res.Status)
			}
		}
	}

	// 验证: Resource 查询只能看到 normal 状态的资源
	for i, id := range resourceIDs {
		resp := env.doGet(t, "/api/v1/resource/"+id)
		if i == 1 {
			assertStatus(t, resp, http.StatusNotFound)
		} else {
			assertStatus(t, resp, http.StatusOK)
		}
		resp.Body.Close()
	}
}

// unused import suppressor
var _ = json.Marshal
