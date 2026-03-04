package oss

import (
	"testing"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// newTestClient 创建测试用 OSS 客户端。
// 注意: S3 客户端本身不会在 New() 阶段建立网络连接，
// 因此即使 endpoint 不存在也可以测试纯本地逻辑。
func newTestClient() *Client {
	return New(&config.OSSConfig{
		Endpoint:         "s3.cstcloud.cn",
		Bucket:           "kaho-stream",
		AccessKeyID:      "test-key-id",
		AccessKeySecret:  "test-key-secret",
		PresignExpireSec: 900,
		CallbackURL:      "https://api.example.com/api/v1/upload/callback",
		MaxFileSize:      500 * 1024 * 1024, // 500MB
		AllowedTypes: []string{
			"video/mp4",
			"video/webm",
			"video/x-matroska",
			"application/pdf",
		},
	})
}

func TestNew(t *testing.T) {
	c := newTestClient()

	if c.bucket != "kaho-stream" {
		t.Errorf("bucket: got %q, want %q", c.bucket, "kaho-stream")
	}
	if c.endpoint != "s3.cstcloud.cn" {
		t.Errorf("endpoint: got %q, want %q", c.endpoint, "s3.cstcloud.cn")
	}
	if c.callbackURL != "https://api.example.com/api/v1/upload/callback" {
		t.Errorf("callbackURL: got %q", c.callbackURL)
	}
	if c.maxFileSize != 500*1024*1024 {
		t.Errorf("maxFileSize: got %d, want %d", c.maxFileSize, 500*1024*1024)
	}
	if len(c.allowedTypes) != 4 {
		t.Errorf("allowedTypes length: got %d, want 4", len(c.allowedTypes))
	}
	if c.presignExpire.Seconds() != 900 {
		t.Errorf("presignExpire: got %v, want 900s", c.presignExpire)
	}
}

func TestNew_DefaultPresignExpire(t *testing.T) {
	// PresignExpireSec 为 0 时使用默认 15 分钟
	c := New(&config.OSSConfig{
		Endpoint:         "s3.cstcloud.cn",
		Bucket:           "test",
		PresignExpireSec: 0,
	})
	want := 15 * 60 // 15 分钟，秒
	if int(c.presignExpire.Seconds()) != want {
		t.Errorf("默认 presignExpire: got %v, want %ds", c.presignExpire, want)
	}
}

func TestIsAllowedType(t *testing.T) {
	c := newTestClient()

	tests := []struct {
		contentType string
		want        bool
	}{
		{"video/mp4", true},
		{"video/webm", true},
		{"video/x-matroska", true},
		{"application/pdf", true},
		{"image/jpeg", false},
		{"image/png", false},
		{"text/plain", false},
		{"", false},
	}

	for _, tt := range tests {
		got := c.IsAllowedType(tt.contentType)
		if got != tt.want {
			t.Errorf("IsAllowedType(%q): got %v, want %v", tt.contentType, got, tt.want)
		}
	}
}

func TestMaxFileSize(t *testing.T) {
	c := newTestClient()
	want := int64(500 * 1024 * 1024)
	if got := c.MaxFileSize(); got != want {
		t.Errorf("MaxFileSize: got %d, want %d", got, want)
	}
}

func TestCallbackURL(t *testing.T) {
	c := newTestClient()
	want := "https://api.example.com/api/v1/upload/callback"
	if got := c.CallbackURL(); got != want {
		t.Errorf("CallbackURL: got %q, want %q", got, want)
	}
}

func TestBucket(t *testing.T) {
	c := newTestClient()
	if got := c.Bucket(); got != "kaho-stream" {
		t.Errorf("Bucket: got %q, want %q", got, "kaho-stream")
	}
}

func TestObjectURL(t *testing.T) {
	c := newTestClient()

	tests := []struct {
		key  string
		want string
	}{
		{
			"video/res_abc123/my_video.mp4",
			"https://kaho-stream.s3.cstcloud.cn/video/res_abc123/my_video.mp4",
		},
		{
			"attachment/res_xyz/doc.pdf",
			"https://kaho-stream.s3.cstcloud.cn/attachment/res_xyz/doc.pdf",
		},
	}

	for _, tt := range tests {
		got := c.ObjectURL(tt.key)
		if got != tt.want {
			t.Errorf("ObjectURL(%q):\n got  %q\n want %q", tt.key, got, tt.want)
		}
	}
}

func TestIsAllowedType_EmptyAllowedTypes(t *testing.T) {
	c := New(&config.OSSConfig{
		Endpoint:     "s3.cstcloud.cn",
		Bucket:       "test",
		AllowedTypes: []string{},
	})
	if c.IsAllowedType("video/mp4") {
		t.Error("空 AllowedTypes 应拒绝所有文件类型")
	}
}
