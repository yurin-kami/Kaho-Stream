// Package response 提供 Gateway 统一 JSON 响应格式和错误码定义。
//
// 所有 HTTP API 返回值均遵循以下格式:
//
//	{
//	    "code": 0,
//	    "message": "success",
//	    "data": {}
//	}
//
// 错误码按模块划分: 1xxx 通用, 2xxx 弹幕, 3xxx 上传, 5xxx 内部错误。
package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ============================================================
// 错误码常量
// ============================================================

const (
	// CodeSuccess 成功
	CodeSuccess = 0

	// ---- 1xxx: 通用错误 ----

	// CodeBadRequest 参数校验失败
	CodeBadRequest = 1001
	// CodeUnauthorized 未授权（Token 无效或过期）
	CodeUnauthorized = 1002
	// CodeForbidden 权限不足
	CodeForbidden = 1003

	// ---- 2xxx: 弹幕模块 ----

	// CodeDanmakuRateLimited 弹幕发送频率超限
	CodeDanmakuRateLimited = 2001
	// CodeDanmakuBlocked 弹幕内容违规
	CodeDanmakuBlocked = 2002

	// ---- 3xxx: 上传模块 ----

	// CodeFileTypeNotSupported 文件类型不支持
	CodeFileTypeNotSupported = 3001
	// CodeFileTooLarge 文件大小超限
	CodeFileTooLarge = 3002
	// CodeUploadQuotaExceeded 上传配额已满
	CodeUploadQuotaExceeded = 3003
	// CodeStorageUnavailable 存储服务不可用
	CodeStorageUnavailable = 3004

	// ---- 5xxx: 内部错误 ----

	// CodeInternalError 内部服务错误
	CodeInternalError = 5001
)

// codeHTTPStatus 错误码到 HTTP 状态码的映射。
// 未在此表中的错误码默认返回 200。
var codeHTTPStatus = map[int]int{
	CodeSuccess:              http.StatusOK,
	CodeBadRequest:           http.StatusBadRequest,
	CodeUnauthorized:         http.StatusUnauthorized,
	CodeForbidden:            http.StatusForbidden,
	CodeDanmakuRateLimited:   http.StatusTooManyRequests,
	CodeDanmakuBlocked:       http.StatusOK, // 违规弹幕不返回 HTTP 错误码
	CodeFileTypeNotSupported: http.StatusBadRequest,
	CodeFileTooLarge:         http.StatusRequestEntityTooLarge,
	CodeUploadQuotaExceeded:  http.StatusTooManyRequests,
	CodeStorageUnavailable:   http.StatusServiceUnavailable,
	CodeInternalError:        http.StatusInternalServerError,
}

// ============================================================
// 响应结构体
// ============================================================

// Body 统一 JSON 响应体。
type Body struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// PageData 分页数据包装。
type PageData struct {
	Items    any   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// ============================================================
// 响应辅助函数
// ============================================================

// httpStatus 根据错误码查找对应的 HTTP 状态码。
func httpStatus(code int) int {
	if status, ok := codeHTTPStatus[code]; ok {
		return status
	}
	return http.StatusOK
}

// OK 返回成功响应 (code=0)。
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Body{
		Code:    CodeSuccess,
		Message: "success",
		Data:    data,
	})
}

// OKPage 返回分页成功响应。
func OKPage(c *gin.Context, items any, total int64, page, pageSize int) {
	OK(c, PageData{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// Error 返回错误响应，HTTP 状态码根据错误码自动映射。
func Error(c *gin.Context, code int, message string) {
	c.JSON(httpStatus(code), Body{
		Code:    code,
		Message: message,
	})
}

// BadRequest 参数校验失败 (1001)。
func BadRequest(c *gin.Context, message string) {
	Error(c, CodeBadRequest, message)
}

// Unauthorized 未授权 (1002)。
func Unauthorized(c *gin.Context, message string) {
	Error(c, CodeUnauthorized, message)
}

// Forbidden 权限不足 (1003)。
func Forbidden(c *gin.Context, message string) {
	Error(c, CodeForbidden, message)
}

// InternalError 内部服务错误 (5001)。
func InternalError(c *gin.Context, message string) {
	Error(c, CodeInternalError, message)
}
