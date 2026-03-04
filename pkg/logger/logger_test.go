package logger

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------- Init 基础行为测试 ----------

func TestInit_DefaultConfig(t *testing.T) {
	// nil 配置应使用默认值，不报错
	if err := Init(nil); err != nil {
		t.Fatalf("Init(nil) 返回错误: %v", err)
	}
	defer Close()

	// 默认 logger 应该可用
	slog.Info("默认配置测试")
}

func TestInit_JSONFormat(t *testing.T) {
	if err := Init(&Config{
		Level:  "debug",
		Format: "json",
		Output: "stdout",
	}); err != nil {
		t.Fatalf("Init 返回错误: %v", err)
	}
	defer Close()
}

func TestInit_TextFormat(t *testing.T) {
	if err := Init(&Config{
		Level:  "info",
		Format: "text",
		Output: "stdout",
	}); err != nil {
		t.Fatalf("Init 返回错误: %v", err)
	}
	defer Close()
}

// ---------- 文件输出测试 ----------

func TestInit_FileOutput(t *testing.T) {
	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "test.log")

	if err := Init(&Config{
		Level:    "info",
		Format:   "json",
		Output:   "file",
		FilePath: logFile,
	}); err != nil {
		t.Fatalf("Init 文件输出返回错误: %v", err)
	}

	slog.Info("写入文件测试", slog.String("key", "value"))

	// 必须先 Close 刷新缓冲
	if err := Close(); err != nil {
		t.Fatalf("Close 返回错误: %v", err)
	}

	content, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("读取日志文件失败: %v", err)
	}

	if len(content) == 0 {
		t.Fatal("日志文件为空")
	}

	// 验证是合法 JSON
	var logEntry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(content), &logEntry); err != nil {
		t.Fatalf("日志文件内容非合法 JSON: %v\n内容: %s", err, content)
	}

	// 验证结构化字段存在
	if logEntry["msg"] != "写入文件测试" {
		t.Errorf("msg 字段不匹配, got: %v", logEntry["msg"])
	}
}

func TestInit_FileOutput_NestedDir(t *testing.T) {
	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "a", "b", "c", "deep.log")

	// 应自动创建多级目录
	if err := Init(&Config{
		Level:    "info",
		Format:   "json",
		Output:   "file",
		FilePath: logFile,
	}); err != nil {
		t.Fatalf("Init 嵌套目录返回错误: %v", err)
	}
	defer Close()

	slog.Info("嵌套目录测试")
}

func TestInit_FileOutput_InvalidPath(t *testing.T) {
	// /dev/null/impossible 是一个无法创建的路径
	err := Init(&Config{
		Level:    "info",
		Format:   "json",
		Output:   "file",
		FilePath: "/dev/null/impossible/test.log",
	})
	if err == nil {
		defer Close()
		t.Fatal("期望返回错误，但得到 nil")
	}
}

// ---------- 日志级别测试 ----------

func TestInit_LevelFiltering(t *testing.T) {
	var buf bytes.Buffer

	// 手动构建 handler 写入 buffer，验证级别过滤
	handler := buildHandler(&buf, &Config{
		Level:  "warn",
		Format: "json",
	})
	logger := slog.New(handler)

	// info 级别应被过滤
	logger.Info("这条不应出现")
	if buf.Len() > 0 {
		t.Errorf("warn 级别下 info 日志不应输出, got: %s", buf.String())
	}

	// warn 级别应输出
	logger.Warn("这条应该出现")
	if buf.Len() == 0 {
		t.Error("warn 级别下 warn 日志应该输出")
	}
}

// ---------- parseLevel 测试 ----------

func TestParseLevel(t *testing.T) {
	tests := []struct {
		input string
		want  slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"DEBUG", slog.LevelDebug},
		{"  Debug  ", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"warning", slog.LevelWarn},
		{"error", slog.LevelError},
		{"ERROR", slog.LevelError},
		{"unknown", slog.LevelInfo},
		{"", slog.LevelInfo},
	}

	for _, tt := range tests {
		got := parseLevel(tt.input)
		if got != tt.want {
			t.Errorf("parseLevel(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

// ---------- shortenPath 测试 ----------

func TestShortenPath(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"/home/user/project/pkg/logger/logger.go", "pkg/logger/logger.go"},
		{"/a/b/c/d/e.go", "c/d/e.go"},
		{"short.go", "short.go"},
		{"a/b.go", "a/b.go"},
		{"a/b/c.go", "a/b/c.go"},
	}

	for _, tt := range tests {
		got := shortenPath(tt.input)
		if got != tt.want {
			t.Errorf("shortenPath(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// ---------- JSON 输出格式验证 ----------

func TestJSONOutput_Structure(t *testing.T) {
	var buf bytes.Buffer

	handler := buildHandler(&buf, &Config{
		Level:  "debug",
		Format: "json",
	})
	logger := slog.New(handler)

	logger.Info("测试消息",
		slog.String("video_id", "vid_12345"),
		slog.Int("count", 42),
	)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("JSON 解析失败: %v\n内容: %s", err, buf.String())
	}

	// 验证必要字段存在
	requiredKeys := []string{"time", "level", "msg", "source", "video_id", "count"}
	for _, key := range requiredKeys {
		if _, ok := entry[key]; !ok {
			t.Errorf("JSON 输出缺少字段: %s\n完整输出: %s", key, buf.String())
		}
	}

	if entry["level"] != "INFO" {
		t.Errorf("level 字段不匹配, got: %v", entry["level"])
	}
	if entry["msg"] != "测试消息" {
		t.Errorf("msg 字段不匹配, got: %v", entry["msg"])
	}
	if entry["video_id"] != "vid_12345" {
		t.Errorf("video_id 字段不匹配, got: %v", entry["video_id"])
	}

	// source 应包含缩短后的路径
	if src, ok := entry["source"].(map[string]any); ok {
		file, _ := src["file"].(string)
		if strings.HasPrefix(file, "/") {
			t.Errorf("source.file 应为缩短路径, got: %s", file)
		}
	}
}

// ---------- Close 幂等性测试 ----------

func TestClose_Idempotent(t *testing.T) {
	// 未初始化时 Close 不应 panic
	closer = nil
	if err := Close(); err != nil {
		t.Errorf("未初始化时 Close 返回错误: %v", err)
	}

	// 多次 Close 不应 panic
	if err := Close(); err != nil {
		t.Errorf("重复 Close 返回错误: %v", err)
	}
}
