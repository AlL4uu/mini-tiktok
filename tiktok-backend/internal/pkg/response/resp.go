package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	CodeSuccess      = 0
	CodeInvalidParam = 40001 // 参数校验失败（含文件超限/格式不对）
	CodeUnauthorized = 40101 // 未登录或 Token 过期
	CodeUserExists   = 40002 // 用户名已存在
	CodeAuthFailed   = 40003 // 用户名或密码错误
	CodeNotFound     = 40401 // 资源不存在
	CodeServerError  = 50000 // 系统内部错误
)

// Response 统一 HTTP JSON 响应外壳。
type Response struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

// OK 返回业务成功响应（HTTP 200，code=0）。
func OK(ctx *gin.Context, data any) {
	if data == nil {
		data = gin.H{} // 契约要求 data 始终为对象
	}

	ctx.JSON(http.StatusOK, Response{
		Code: CodeSuccess,
		Msg:  "ok",
		Data: data,
	})
}

// Fail 返回业务失败响应（HTTP 仍为 200，靠 code 区分）。
func Fail(ctx *gin.Context, code int, msg string) {
	ctx.JSON(http.StatusOK, Response{
		Code: code,
		Msg:  msg,
		Data: gin.H{},
	})
}
