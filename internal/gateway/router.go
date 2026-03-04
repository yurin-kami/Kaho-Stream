package gateway

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/yurin-kami/Kaho-Stream/internal/gateway/handler"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/middleware"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/ws"
	"github.com/yurin-kami/Kaho-Stream/pkg/storage/github"
	"github.com/yurin-kami/Kaho-Stream/pkg/storage/oss"
)

// RouterConfig 路由配置。
type RouterConfig struct {
	// JWT 签名密钥
	JWTSecret []byte
	// JWT 有效期
	JWTExpire time.Duration
	// WebSocket Hub
	Hub *ws.Hub
	// 弹幕发送限流器（5条/秒）
	DanmakuLimiter *middleware.RateLimiter
	// 数据库连接
	DB *gorm.DB
	// GitHub 图床客户端
	GitHubClient *github.Client
	// OSS 客户端
	OSSClient *oss.Client
}

// NewRouter 创建并注册所有路由。
// 返回配置好的 gin.Engine 实例。
func NewRouter(cfg *RouterConfig) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()

	// ---- 全局中间件 ----
	r.Use(
		middleware.Recovery(),
		middleware.RequestID(),
		middleware.AccessLog(),
	)

	// ---- 健康检查（无鉴权）----
	r.GET("/healthz", handler.Health)

	// ---- 初始化 Handler ----
	authHandler := handler.NewAuthHandler(cfg.JWTSecret, cfg.JWTExpire)
	userHandler := handler.NewUserHandler()
	videoHandler := handler.NewVideoHandler()
	danmakuHandler := handler.NewDanmakuHandler(cfg.Hub)
	uploadHandler := handler.NewUploadHandler(cfg.DB, cfg.GitHubClient, cfg.OSSClient)

	// ---- API v1 路由组 ----
	v1 := r.Group("/api/v1")
	{
		// 认证接口（无需 Token）
		auth := v1.Group("/auth")
		{
			auth.POST("/login", authHandler.Login)
			auth.POST("/register", authHandler.Register)
		}

		// 以下接口需要 JWT 鉴权
		authed := v1.Group("")
		authed.Use(middleware.JWTAuth(cfg.JWTSecret))
		{
			// 用户
			authed.GET("/user/profile", userHandler.Profile)

			// 视频
			authed.GET("/videos", videoHandler.List)
			authed.GET("/videos/:video_id", videoHandler.Detail)

			// 弹幕（HTTP 通道）
			danmaku := authed.Group("/danmaku")
			{
				danmaku.POST("/send",
					middleware.RateLimit(cfg.DanmakuLimiter),
					danmakuHandler.Send,
				)
				danmaku.GET("/history", danmakuHandler.History)
				danmaku.GET("/heatmap", danmakuHandler.Heatmap)
			}

			// 文件上传
			upload := authed.Group("/upload")
			{
				upload.POST("/image", uploadHandler.Image)
				upload.POST("/presign", uploadHandler.Presign)
			}

			// OSS 回调（不需要 JWT 鉴权，但需要回调签名验证）
			// 单独注册在 v1 下，不在 authed 组内
			// 资源查询
			authed.GET("/resource/:resource_id", uploadHandler.Resource)
		}

		// OSS 回调端点（由 OSS 服务端调用，无 JWT）
		v1.POST("/upload/callback", uploadHandler.Callback)
	}

	// ---- WebSocket 端点 ----
	r.GET("/ws/danmaku", func(c *gin.Context) {
		danmakuHandler.WebSocket(c, cfg.JWTSecret)
	})

	return r
}
