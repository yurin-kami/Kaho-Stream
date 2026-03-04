package github

import (
	"testing"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// newTestClient 创建测试用的 GitHub 图床客户端。
func newTestClient() *Client {
	return New(&config.GitHubConfig{
		Owner:       "yurin-kami",
		Repo:        "KamiBlogImages",
		Branch:      "main",
		Token:       "test-token",
		CDNBaseURL:  "https://cdn.jsdelivr.net/gh",
		MaxFileSize: 5 * 1024 * 1024, // 5MB
		AllowedTypes: []string{
			"image/jpeg",
			"image/png",
			"image/webp",
			"image/gif",
		},
	})
}

func TestNew(t *testing.T) {
	c := newTestClient()

	if c.owner != "yurin-kami" {
		t.Errorf("owner: got %q, want %q", c.owner, "yurin-kami")
	}
	if c.repo != "KamiBlogImages" {
		t.Errorf("repo: got %q, want %q", c.repo, "KamiBlogImages")
	}
	if c.branch != "main" {
		t.Errorf("branch: got %q, want %q", c.branch, "main")
	}
	if c.token != "test-token" {
		t.Errorf("token: got %q, want %q", c.token, "test-token")
	}
	if c.maxFileSize != 5*1024*1024 {
		t.Errorf("maxFileSize: got %d, want %d", c.maxFileSize, 5*1024*1024)
	}
	if len(c.allowedTypes) != 4 {
		t.Errorf("allowedTypes length: got %d, want 4", len(c.allowedTypes))
	}
}

func TestNew_CDNBaseURL_TrailingSlash(t *testing.T) {
	// 验证尾部斜杠被去除
	c := New(&config.GitHubConfig{
		CDNBaseURL: "https://cdn.jsdelivr.net/gh/",
	})
	if c.cdnBaseURL != "https://cdn.jsdelivr.net/gh" {
		t.Errorf("cdnBaseURL trailing slash not trimmed: got %q", c.cdnBaseURL)
	}
}

func TestIsAllowedType(t *testing.T) {
	c := newTestClient()

	tests := []struct {
		contentType string
		want        bool
	}{
		{"image/jpeg", true},
		{"image/png", true},
		{"image/webp", true},
		{"image/gif", true},
		{"image/svg+xml", false},
		{"video/mp4", false},
		{"application/pdf", false},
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
	want := int64(5 * 1024 * 1024)
	if got := c.MaxFileSize(); got != want {
		t.Errorf("MaxFileSize: got %d, want %d", got, want)
	}
}

func TestCDNURL(t *testing.T) {
	c := newTestClient()

	tests := []struct {
		path string
		want string
	}{
		{
			"avatar/9527/1709337600_a1b2c3.webp",
			"https://cdn.jsdelivr.net/gh/yurin-kami/KamiBlogImages@main/avatar/9527/1709337600_a1b2c3.webp",
		},
		{
			"cover/123/img.png",
			"https://cdn.jsdelivr.net/gh/yurin-kami/KamiBlogImages@main/cover/123/img.png",
		},
	}

	for _, tt := range tests {
		got := c.CDNURL(tt.path)
		if got != tt.want {
			t.Errorf("CDNURL(%q):\n got  %q\n want %q", tt.path, got, tt.want)
		}
	}
}

func TestCDNURL_DifferentBranch(t *testing.T) {
	c := New(&config.GitHubConfig{
		Owner:      "owner",
		Repo:       "repo",
		Branch:     "dev",
		CDNBaseURL: "https://cdn.jsdelivr.net/gh",
	})

	got := c.CDNURL("test/file.jpg")
	want := "https://cdn.jsdelivr.net/gh/owner/repo@dev/test/file.jpg"
	if got != want {
		t.Errorf("CDNURL with dev branch:\n got  %q\n want %q", got, want)
	}
}

func TestIsAllowedType_EmptyAllowedTypes(t *testing.T) {
	// 没有配置任何允许类型时，所有类型都不允许
	c := New(&config.GitHubConfig{
		AllowedTypes: []string{},
	})
	if c.IsAllowedType("image/png") {
		t.Error("空 AllowedTypes 应拒绝所有文件类型")
	}
}

func TestMaxFileSize_Zero(t *testing.T) {
	c := New(&config.GitHubConfig{
		MaxFileSize: 0,
	})
	if c.MaxFileSize() != 0 {
		t.Errorf("MaxFileSize: got %d, want 0", c.MaxFileSize())
	}
}
