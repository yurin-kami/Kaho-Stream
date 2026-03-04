// Package github 提供基于 GitHub Contents API 的图床客户端。
//
// 功能:
//   - 上传文件至 GitHub 仓库（Base64 编码）
//   - 删除文件（需要 SHA）
//   - 生成 jsDelivr CDN URL
//
// 设计要点:
//   - 使用标准库 net/http，不依赖第三方 GitHub SDK
//   - 所有 API 调用支持 context 超时控制
//   - 上传前校验文件类型和大小
package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// ============================================================
// GitHub Contents API 数据结构
// ============================================================

// contentsRequest GitHub Contents API 创建/更新文件请求体。
type contentsRequest struct {
	Message string `json:"message"`
	Content string `json:"content"`
	Branch  string `json:"branch"`
	SHA     string `json:"sha,omitempty"` // 更新时需要
}

// contentsResponse GitHub Contents API 响应体。
type contentsResponse struct {
	Content struct {
		Name        string `json:"name"`
		Path        string `json:"path"`
		SHA         string `json:"sha"`
		Size        int    `json:"size"`
		DownloadURL string `json:"download_url"`
	} `json:"content"`
}

// deleteRequest GitHub Contents API 删除文件请求体。
type deleteRequest struct {
	Message string `json:"message"`
	SHA     string `json:"sha"`
	Branch  string `json:"branch"`
}

// apiError GitHub API 错误响应。
type apiError struct {
	Message string `json:"message"`
}

// UploadResult 上传结果。
type UploadResult struct {
	Path string // 仓库内文件路径
	SHA  string // 文件 SHA（用于后续删除/更新）
	URL  string // jsDelivr CDN URL
	Size int    // 文件大小（字节）
}

// ============================================================
// Client: GitHub 图床客户端
// ============================================================

// Client GitHub 图床客户端。
type Client struct {
	owner      string
	repo       string
	branch     string
	token      string
	cdnBaseURL string
	apiBaseURL string // GitHub API 基础 URL，默认 https://api.github.com

	maxFileSize  int64
	allowedTypes map[string]struct{}

	httpClient *http.Client
}

// New 创建 GitHub 图床客户端。
func New(cfg *config.GitHubConfig) *Client {
	allowed := make(map[string]struct{}, len(cfg.AllowedTypes))
	for _, t := range cfg.AllowedTypes {
		allowed[t] = struct{}{}
	}

	return &Client{
		owner:        cfg.Owner,
		repo:         cfg.Repo,
		branch:       cfg.Branch,
		token:        cfg.Token,
		cdnBaseURL:   strings.TrimRight(cfg.CDNBaseURL, "/"),
		apiBaseURL:   "https://api.github.com",
		maxFileSize:  cfg.MaxFileSize,
		allowedTypes: allowed,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// SetAPIBaseURL 设置 GitHub API 基础 URL（仅用于测试）。
func (c *Client) SetAPIBaseURL(url string) {
	c.apiBaseURL = strings.TrimRight(url, "/")
}

// ============================================================
// 公开方法
// ============================================================

// Upload 上传文件到 GitHub 仓库。
//
// 参数:
//   - ctx: 上下文（支持超时取消）
//   - path: 仓库内的文件路径（如 "avatar/9527/1709337600_a1b2c3.webp"）
//   - content: 文件原始字节内容
//   - contentType: MIME 类型（如 "image/webp"）
//
// 返回上传结果（包含 CDN URL 和 SHA）。
func (c *Client) Upload(ctx context.Context, path string, content []byte, contentType string) (*UploadResult, error) {
	// 校验文件类型
	if !c.IsAllowedType(contentType) {
		return nil, fmt.Errorf("github: 不支持的文件类型 %q", contentType)
	}

	// 校验文件大小
	if int64(len(content)) > c.maxFileSize {
		return nil, fmt.Errorf("github: 文件大小 %d 超过限制 %d", len(content), c.maxFileSize)
	}

	// Base64 编码文件内容
	encoded := base64.StdEncoding.EncodeToString(content)

	// 构造请求体
	reqBody := contentsRequest{
		Message: fmt.Sprintf("upload: %s", path),
		Content: encoded,
		Branch:  c.branch,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("github: 序列化请求失败: %w", err)
	}

	// 调用 GitHub API
	url := fmt.Sprintf("%s/repos/%s/%s/contents/%s", c.apiBaseURL, c.owner, c.repo, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("github: 创建请求失败: %w", err)
	}

	req.Header.Set("Authorization", "token "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github: 请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("github: 读取响应失败: %w", err)
	}

	// 检查状态码（201 Created = 新建，200 OK = 更新）
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		var apiErr apiError
		json.Unmarshal(respBody, &apiErr)
		return nil, fmt.Errorf("github: API 返回 %d: %s", resp.StatusCode, apiErr.Message)
	}

	var contentsResp contentsResponse
	if err := json.Unmarshal(respBody, &contentsResp); err != nil {
		return nil, fmt.Errorf("github: 解析响应失败: %w", err)
	}

	cdnURL := c.CDNURL(path)

	slog.Info("GitHub 图床上传成功",
		slog.String("path", path),
		slog.String("sha", contentsResp.Content.SHA),
		slog.Int("size", contentsResp.Content.Size),
		slog.String("cdn_url", cdnURL),
	)

	return &UploadResult{
		Path: path,
		SHA:  contentsResp.Content.SHA,
		URL:  cdnURL,
		Size: contentsResp.Content.Size,
	}, nil
}

// Delete 从 GitHub 仓库删除文件。
//
// 参数:
//   - ctx: 上下文
//   - path: 仓库内文件路径
//   - sha: 文件的 SHA 值（从 Upload 返回或数据库中获取）
func (c *Client) Delete(ctx context.Context, path string, sha string) error {
	reqBody := deleteRequest{
		Message: fmt.Sprintf("delete: %s", path),
		SHA:     sha,
		Branch:  c.branch,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("github: 序列化删除请求失败: %w", err)
	}

	url := fmt.Sprintf("%s/repos/%s/%s/contents/%s", c.apiBaseURL, c.owner, c.repo, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("github: 创建删除请求失败: %w", err)
	}

	req.Header.Set("Authorization", "token "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("github: 删除请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		var apiErr apiError
		json.Unmarshal(body, &apiErr)
		return fmt.Errorf("github: 删除失败 %d: %s", resp.StatusCode, apiErr.Message)
	}

	slog.Info("GitHub 图床文件已删除",
		slog.String("path", path),
	)
	return nil
}

// CDNURL 生成 jsDelivr CDN 加速 URL。
// 格式: https://cdn.jsdelivr.net/gh/{owner}/{repo}@{branch}/{path}
func (c *Client) CDNURL(path string) string {
	return fmt.Sprintf("%s/%s/%s@%s/%s", c.cdnBaseURL, c.owner, c.repo, c.branch, path)
}

// ============================================================
// 校验方法
// ============================================================

// IsAllowedType 检查文件类型是否允许上传。
func (c *Client) IsAllowedType(contentType string) bool {
	_, ok := c.allowedTypes[contentType]
	return ok
}

// MaxFileSize 返回允许的最大文件大小。
func (c *Client) MaxFileSize() int64 {
	return c.maxFileSize
}
