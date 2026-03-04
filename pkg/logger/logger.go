// Package logger 提供基于 slog 的结构化日志初始化。
//
// 设计原则:
//   - 仅负责初始化和配置，初始化后直接使用 slog 全局函数
//   - 配置项与各服务 YAML 中的 log 段一一对应
//   - 零第三方依赖
//
// 使用方式:
//
//	// 初始化（通常在 main 中调用一次）
//	logger.Init(&logger.Config{
//	    Level:  "info",
//	    Format: "json",
//	    Output: "stdout",
//	})
//	defer logger.Close()
//
//	// 之后全局使用 slog
//	slog.Info("弹幕推送完成",
//	    slog.String("video_id", "vid_12345"),
//	    slog.Int("count", 42),
//	)
//
//	// 带固定字段的子 logger
//	log := slog.With(slog.String("service", "gateway"))
//	log.Info("服务启动", slog.String("addr", ":8080"))
package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// Config 日志配置，对应各服务 YAML 配置文件中的 log 段。
//
//	log:
//	  level: "info"            # debug | info | warn | error
//	  format: "json"           # json | text
//	  output: "stdout"         # stdout | file
//	  file_path: "logs/xxx.log"
type Config struct {
	Level    string `yaml:"level" mapstructure:"level"`
	Format   string `yaml:"format" mapstructure:"format"`
	Output   string `yaml:"output" mapstructure:"output"`
	FilePath string `yaml:"file_path" mapstructure:"file_path"`
}

// closer 持有需要在 Close 时释放的资源（如日志文件）
var closer io.Closer

// Init 根据 Config 初始化全局 slog logger。
// 应在程序启动时调用一次，配合 defer logger.Close() 使用。
func Init(cfg *Config) error {
	if cfg == nil {
		cfg = defaultConfig()
	}

	writer, cl, err := buildWriter(cfg)
	if err != nil {
		return fmt.Errorf("logger: 创建输出目标失败: %w", err)
	}
	closer = cl

	handler := buildHandler(writer, cfg)
	slog.SetDefault(slog.New(handler))
	return nil
}

// Close 刷新并关闭日志文件（如有）。
// 若输出目标为 stdout 则为空操作。
func Close() error {
	if closer != nil {
		return closer.Close()
	}
	return nil
}

// defaultConfig 返回默认配置：info 级别、JSON 格式、输出到 stdout。
func defaultConfig() *Config {
	return &Config{
		Level:  "info",
		Format: "json",
		Output: "stdout",
	}
}

// parseLevel 将配置字符串转换为 slog.Level。
// 无法识别的值默认为 INFO。
func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// buildWriter 根据配置创建日志输出目标。
// 返回 writer、可选的 closer（文件场景）和错误。
func buildWriter(cfg *Config) (io.Writer, io.Closer, error) {
	if strings.ToLower(cfg.Output) != "file" || cfg.FilePath == "" {
		return os.Stdout, nil, nil
	}

	// 确保日志目录存在
	dir := filepath.Dir(cfg.FilePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("创建日志目录 %s 失败: %w", dir, err)
	}

	f, err := os.OpenFile(cfg.FilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("打开日志文件 %s 失败: %w", cfg.FilePath, err)
	}
	return f, f, nil
}

// buildHandler 根据配置创建 slog.Handler。
// format="json" → JSONHandler（生产环境，兼容 ELK/Loki）
// format="text" → TextHandler（本地开发，可读性好）
func buildHandler(w io.Writer, cfg *Config) slog.Handler {
	opts := &slog.HandlerOptions{
		Level:     parseLevel(cfg.Level),
		AddSource: true,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// 缩短 source 路径：只保留最后两级目录 + 文件名
			// 例如 /home/user/project/internal/gateway/handler/ws.go:42
			// → internal/gateway/handler/ws.go:42
			if a.Key == slog.SourceKey {
				if src, ok := a.Value.Any().(*slog.Source); ok {
					src.File = shortenPath(src.File)
				}
			}
			return a
		},
	}

	if strings.ToLower(cfg.Format) == "text" {
		return slog.NewTextHandler(w, opts)
	}
	return slog.NewJSONHandler(w, opts)
}

// shortenPath 将绝对路径缩短为最后 3 个路径段。
// 例如 "/home/user/project/pkg/logger/logger.go" → "pkg/logger/logger.go"
func shortenPath(fullPath string) string {
	const keepSegments = 3
	parts := strings.Split(filepath.ToSlash(fullPath), "/")
	if len(parts) <= keepSegments {
		return fullPath
	}
	return strings.Join(parts[len(parts)-keepSegments:], "/")
}
