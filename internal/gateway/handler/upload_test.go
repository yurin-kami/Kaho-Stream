package handler

import (
	"strings"
	"testing"
)

func TestGenerateResourceID(t *testing.T) {
	id := generateResourceID()

	// 检查前缀
	if !strings.HasPrefix(id, "res_") {
		t.Errorf("资源 ID 缺少 res_ 前缀: %q", id)
	}

	// 检查长度: "res_" (4) + 24 hex chars = 28
	if len(id) != 28 {
		t.Errorf("资源 ID 长度: got %d, want 28, id=%q", len(id), id)
	}

	// 检查唯一性
	id2 := generateResourceID()
	if id == id2 {
		t.Errorf("两次生成的资源 ID 相同: %q", id)
	}
}

func TestFileExt(t *testing.T) {
	tests := []struct {
		contentType string
		want        string
	}{
		{"image/jpeg", ".jpg"},
		{"image/jpg", ".jpg"},
		{"image/png", ".png"},
		{"image/webp", ".webp"},
		{"image/gif", ".gif"},
		{"video/mp4", ".mp4"},
		{"video/webm", ".webm"},
		{"video/x-matroska", ".mkv"},
		{"text/plain", ""},
		{"application/json", ""},
		{"", ""},
	}

	for _, tt := range tests {
		got := fileExt(tt.contentType)
		if got != tt.want {
			t.Errorf("fileExt(%q): got %q, want %q", tt.contentType, got, tt.want)
		}
	}
}

func TestGithubPath(t *testing.T) {
	content := []byte("hello world")
	path := githubPath("avatar", 9527, content, "image/webp")

	// 验证格式: {type}/{userID}/{timestamp}_{hash}{ext}
	parts := strings.Split(path, "/")
	if len(parts) != 3 {
		t.Fatalf("路径层级数: got %d, want 3, path=%q", len(parts), path)
	}

	if parts[0] != "avatar" {
		t.Errorf("type 部分: got %q, want %q", parts[0], "avatar")
	}
	if parts[1] != "9527" {
		t.Errorf("userID 部分: got %q, want %q", parts[1], "9527")
	}
	if !strings.HasSuffix(parts[2], ".webp") {
		t.Errorf("文件名应以 .webp 结尾: got %q", parts[2])
	}

	// 验证文件名包含下划线分隔的 timestamp 和 hash
	filename := strings.TrimSuffix(parts[2], ".webp")
	fileParts := strings.SplitN(filename, "_", 2)
	if len(fileParts) != 2 {
		t.Errorf("文件名应包含 timestamp_hash 格式: got %q", filename)
	}
	// hash 部分长度为 12 hex chars
	if len(fileParts) == 2 && len(fileParts[1]) != 12 {
		t.Errorf("hash 长度: got %d, want 12", len(fileParts[1]))
	}
}

func TestGithubPath_DifferentContent(t *testing.T) {
	// 不同内容应生成不同 hash
	path1 := githubPath("cover", 1, []byte("content A"), "image/png")
	path2 := githubPath("cover", 1, []byte("content B"), "image/png")

	// 提取 hash 部分（最后一段，去掉时间戳和扩展名）
	name1 := strings.Split(path1, "/")[2]
	name2 := strings.Split(path2, "/")[2]
	hash1 := strings.Split(strings.TrimSuffix(name1, ".png"), "_")[1]
	hash2 := strings.Split(strings.TrimSuffix(name2, ".png"), "_")[1]

	if hash1 == hash2 {
		t.Errorf("不同内容应生成不同 hash: %q vs %q", hash1, hash2)
	}
}

func TestGithubPath_UnknownType(t *testing.T) {
	// 未知 MIME 类型，扩展名为空
	path := githubPath("emoji", 1, []byte("x"), "application/octet-stream")
	parts := strings.Split(path, "/")
	filename := parts[2]

	// fileExt 返回空字符串，filepath.Ext("file") 也是空
	// 所以文件名不会有扩展名
	if strings.Contains(filename, ".") {
		t.Errorf("未知类型不应有扩展名: got %q", filename)
	}
}

func TestOssObjectKey(t *testing.T) {
	tests := []struct {
		resType    string
		resourceID string
		filename   string
		want       string
	}{
		{"video", "res_abc123", "my_video.mp4", "video/res_abc123/my_video.mp4"},
		{"attachment", "res_xyz", "doc.pdf", "attachment/res_xyz/doc.pdf"},
	}

	for _, tt := range tests {
		got := ossObjectKey(tt.resType, tt.resourceID, tt.filename)
		if got != tt.want {
			t.Errorf("ossObjectKey(%q, %q, %q): got %q, want %q",
				tt.resType, tt.resourceID, tt.filename, got, tt.want)
		}
	}
}
