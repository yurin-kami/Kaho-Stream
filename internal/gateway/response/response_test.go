package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// newTestContext 创建测试用的 gin.Context。
func newTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	return c, w
}

func TestOK(t *testing.T) {
	c, w := newTestContext()
	OK(c, gin.H{"key": "value"})

	if w.Code != http.StatusOK {
		t.Errorf("状态码: got %d, want %d", w.Code, http.StatusOK)
	}

	var body Body
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON 解析失败: %v", err)
	}
	if body.Code != CodeSuccess {
		t.Errorf("Code: got %d, want %d", body.Code, CodeSuccess)
	}
	if body.Message != "success" {
		t.Errorf("Message: got %q, want %q", body.Message, "success")
	}
}

func TestOKPage(t *testing.T) {
	c, w := newTestContext()
	OKPage(c, []string{"a", "b"}, 100, 2, 20)

	if w.Code != http.StatusOK {
		t.Errorf("状态码: got %d, want %d", w.Code, http.StatusOK)
	}

	var body struct {
		Code    int      `json:"code"`
		Message string   `json:"message"`
		Data    PageData `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON 解析失败: %v", err)
	}
	if body.Data.Total != 100 {
		t.Errorf("Total: got %d, want 100", body.Data.Total)
	}
	if body.Data.Page != 2 {
		t.Errorf("Page: got %d, want 2", body.Data.Page)
	}
	if body.Data.PageSize != 20 {
		t.Errorf("PageSize: got %d, want 20", body.Data.PageSize)
	}
}

func TestError(t *testing.T) {
	tests := []struct {
		name       string
		code       int
		message    string
		wantStatus int
	}{
		{"BadRequest", CodeBadRequest, "参数错误", http.StatusBadRequest},
		{"Unauthorized", CodeUnauthorized, "未授权", http.StatusUnauthorized},
		{"Forbidden", CodeForbidden, "禁止访问", http.StatusForbidden},
		{"RateLimited", CodeDanmakuRateLimited, "频率超限", http.StatusTooManyRequests},
		{"Blocked", CodeDanmakuBlocked, "内容违规", http.StatusOK},
		{"FileTooLarge", CodeFileTooLarge, "文件太大", http.StatusRequestEntityTooLarge},
		{"InternalError", CodeInternalError, "内部错误", http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, w := newTestContext()
			Error(c, tt.code, tt.message)

			if w.Code != tt.wantStatus {
				t.Errorf("HTTP 状态码: got %d, want %d", w.Code, tt.wantStatus)
			}

			var body Body
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("JSON 解析失败: %v", err)
			}
			if body.Code != tt.code {
				t.Errorf("Code: got %d, want %d", body.Code, tt.code)
			}
			if body.Message != tt.message {
				t.Errorf("Message: got %q, want %q", body.Message, tt.message)
			}
		})
	}
}

func TestShortcuts(t *testing.T) {
	t.Run("BadRequest", func(t *testing.T) {
		c, w := newTestContext()
		BadRequest(c, "test")
		if w.Code != http.StatusBadRequest {
			t.Errorf("got %d, want %d", w.Code, http.StatusBadRequest)
		}
	})

	t.Run("Unauthorized", func(t *testing.T) {
		c, w := newTestContext()
		Unauthorized(c, "test")
		if w.Code != http.StatusUnauthorized {
			t.Errorf("got %d, want %d", w.Code, http.StatusUnauthorized)
		}
	})

	t.Run("Forbidden", func(t *testing.T) {
		c, w := newTestContext()
		Forbidden(c, "test")
		if w.Code != http.StatusForbidden {
			t.Errorf("got %d, want %d", w.Code, http.StatusForbidden)
		}
	})

	t.Run("InternalError", func(t *testing.T) {
		c, w := newTestContext()
		InternalError(c, "test")
		if w.Code != http.StatusInternalServerError {
			t.Errorf("got %d, want %d", w.Code, http.StatusInternalServerError)
		}
	})
}

func TestHTTPStatusUnknownCode(t *testing.T) {
	// 未知错误码应返回 200
	status := httpStatus(9999)
	if status != http.StatusOK {
		t.Errorf("未知错误码状态: got %d, want %d", status, http.StatusOK)
	}
}
