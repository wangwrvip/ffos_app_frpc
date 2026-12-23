package main

import (
	"errors"
	"fmt"
)

// 应用错误码常量：与 HTTP API 错误信封和前端提示对应。
const (
	CodeInvalidRequest          = "INVALID_REQUEST"
	CodeInstanceIDInvalid       = "INSTANCE_ID_INVALID"
	CodeInstanceNameEmpty       = "INSTANCE_NAME_EMPTY"
	CodeInstanceExists          = "INSTANCE_EXISTS"
	CodeInstanceNotFound        = "INSTANCE_NOT_FOUND"
	CodeDefaultNotDeletable     = "DEFAULT_NOT_DELETABLE"
	CodeInstanceBusy            = "INSTANCE_BUSY"
	CodeConfigInvalid           = "CONFIG_INVALID"
	CodeConfigHasAdvancedFields = "CONFIG_HAS_ADVANCED_FIELDS"
	CodeVerifyFailed            = "VERIFY_FAILED"
	CodeFrpcBinaryMissing       = "FRPC_BINARY_MISSING"
	CodeFrpcStartFailed         = "FRPC_START_FAILED"
	CodeInternalError           = "INTERNAL_ERROR"
)

// AppError 是携带错误码的应用错误；HTTP 层按 Code 映射状态码与 JSON 错误信封。
type AppError struct {
	Code    string // 错误码，取上面的常量之一
	Message string // 面向用户的可读错误信息（中文）
}

// Error 实现 error 接口，返回可读错误信息。
func (e *AppError) Error() string {
	return e.Message
}

// NewAppError 构造带错误码的 AppError，消息支持 fmt.Sprintf 格式化。
func NewAppError(code, format string, args ...any) *AppError {
	return &AppError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// ErrorCode 提取错误的业务错误码；非 AppError 统一归为 INTERNAL_ERROR。
func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	var appErr *AppError
	if errors.As(err, &appErr) && appErr.Code != "" {
		return appErr.Code
	}
	return CodeInternalError
}
