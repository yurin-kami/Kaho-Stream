// Package oss 提供基于 S3 协议的对象存储客户端。
//
// 功能:
//   - 生成预签名 PUT URL（客户端直传）
//   - 生成预签名 GET URL（临时访问）
//   - 查询对象元信息（HeadObject）
//
// 设计要点:
//   - 使用 AWS SDK v2，兼容中科院 CSTCloud S3、MinIO 等 S3 兼容存储
//   - 上传前校验文件类型和大小
//   - 预签名 URL 有独立过期时间
package oss

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// PresignResult 预签名 URL 结果。
type PresignResult struct {
	UploadURL string // 预签名 PUT URL
	ExpiresAt int64  // 过期时间（Unix 秒）
}

// ============================================================
// Client: S3 兼容 OSS 客户端
// ============================================================

// Client S3 兼容对象存储客户端。
type Client struct {
	s3Client      *s3.Client
	presignClient *s3.PresignClient
	bucket        string
	endpoint      string
	callbackURL   string

	maxFileSize   int64
	presignExpire time.Duration
	allowedTypes  map[string]struct{}
}

// New 创建 S3 兼容 OSS 客户端。
func New(cfg *config.OSSConfig) *Client {
	allowed := make(map[string]struct{}, len(cfg.AllowedTypes))
	for _, t := range cfg.AllowedTypes {
		allowed[t] = struct{}{}
	}

	// 构建 S3 客户端配置
	endpointURL := fmt.Sprintf("https://%s", cfg.Endpoint)
	s3Client := s3.New(s3.Options{
		Region: "auto", // S3 兼容存储通常不需要真实 region
		Credentials: credentials.NewStaticCredentialsProvider(
			cfg.AccessKeyID,
			cfg.AccessKeySecret,
			"", // session token（不需要）
		),
		BaseEndpoint: aws.String(endpointURL),
		UsePathStyle: true, // S3 兼容存储通常需要 path-style
	})

	presignClient := s3.NewPresignClient(s3Client)

	expire := time.Duration(cfg.PresignExpireSec) * time.Second
	if expire == 0 {
		expire = 15 * time.Minute
	}

	slog.Info("OSS 客户端初始化",
		slog.String("endpoint", cfg.Endpoint),
		slog.String("bucket", cfg.Bucket),
		slog.Duration("presign_expire", expire),
	)

	return &Client{
		s3Client:      s3Client,
		presignClient: presignClient,
		bucket:        cfg.Bucket,
		endpoint:      cfg.Endpoint,
		callbackURL:   cfg.CallbackURL,
		maxFileSize:   cfg.MaxFileSize,
		presignExpire: expire,
		allowedTypes:  allowed,
	}
}

// ============================================================
// 公开方法
// ============================================================

// PresignPut 生成预签名 PUT URL，用于客户端直传文件。
//
// 参数:
//   - ctx: 上下文
//   - key: 对象存储路径（如 "video/vid_xxx/my_video.mp4"）
//   - contentType: MIME 类型
//
// 返回预签名结果（包含上传 URL 和过期时间）。
func (c *Client) PresignPut(ctx context.Context, key string, contentType string) (*PresignResult, error) {
	input := &s3.PutObjectInput{
		Bucket:      aws.String(c.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}

	presigned, err := c.presignClient.PresignPutObject(ctx, input, func(opts *s3.PresignOptions) {
		opts.Expires = c.presignExpire
	})
	if err != nil {
		return nil, fmt.Errorf("oss: 生成预签名 PUT URL 失败: %w", err)
	}

	expiresAt := time.Now().Add(c.presignExpire).Unix()

	slog.Debug("OSS 预签名 PUT URL 已生成",
		slog.String("key", key),
		slog.String("content_type", contentType),
		slog.Int64("expires_at", expiresAt),
	)

	return &PresignResult{
		UploadURL: presigned.URL,
		ExpiresAt: expiresAt,
	}, nil
}

// PresignGet 生成预签名 GET URL，用于临时访问私有对象。
//
// 参数:
//   - ctx: 上下文
//   - key: 对象存储路径
//   - expire: 有效期（0 则使用默认过期时间）
func (c *Client) PresignGet(ctx context.Context, key string, expire time.Duration) (string, error) {
	if expire == 0 {
		expire = c.presignExpire
	}

	input := &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}

	presigned, err := c.presignClient.PresignGetObject(ctx, input, func(opts *s3.PresignOptions) {
		opts.Expires = expire
	})
	if err != nil {
		return "", fmt.Errorf("oss: 生成预签名 GET URL 失败: %w", err)
	}

	return presigned.URL, nil
}

// HeadObject 查询对象元信息（是否存在、大小等）。
func (c *Client) HeadObject(ctx context.Context, key string) (int64, error) {
	output, err := c.s3Client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return 0, fmt.Errorf("oss: HeadObject 失败 key=%s: %w", key, err)
	}

	size := int64(0)
	if output.ContentLength != nil {
		size = *output.ContentLength
	}
	return size, nil
}

// ObjectURL 生成对象的直接访问 URL（公读场景）。
// 格式: https://{bucket}.{endpoint}/{key}
func (c *Client) ObjectURL(key string) string {
	return fmt.Sprintf("https://%s.%s/%s", c.bucket, c.endpoint, key)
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

// CallbackURL 返回配置的上传回调地址。
func (c *Client) CallbackURL() string {
	return c.callbackURL
}

// Bucket 返回存储桶名称。
func (c *Client) Bucket() string {
	return c.bucket
}
