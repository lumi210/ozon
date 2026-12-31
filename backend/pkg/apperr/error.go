package apperr

import "fmt"

type Error struct {
	Status  int
	Code    string
	Message string
	Data    any
}

func (e *Error) Error() string { return e.Message }
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}
func Bad(message string) *Error      { return New(400, "INVALID_ARGUMENT", message) }
func Missing() *Error                { return New(404, "NOT_FOUND", "资源不存在") }
func Forbidden() *Error              { return New(403, "FORBIDDEN", "无权访问该资源") }
func Conflict(message string) *Error { return New(409, "STATE_CONFLICT", message) }
func Integration(name string) *Error {
	return New(503, "INTEGRATION_UNAVAILABLE", fmt.Sprintf("%s 服务尚未配置", name))
}
