package middleware

import (
	"errors"

	"github.com/mizuki1412/go-frame/pkg/class/exception"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/router"
	"github.com/spf13/cast"
)

// Recover 错误处理。
// B4: 用 Writer.Written() 判断响应是否已写入，替代 IsAborted()。
// 原逻辑在 IsAborted() 为 true 时直接 return，会吞掉未写入响应的错误：
//   - handler 调用 Abort() 后 panic → 响应未写 → return 后客户端拿到空响应
//
// 改为：只要响应未写入就补写 JsonError，已写入则跳过避免 gin 重复写告警。
// S30: errors.As 兼容 Exception 及其包装链；业务码非零时透传到响应 result，
// 未指定(0)仍按 500 处理，保持历史行为不变。
func Recover() router.Handler {
	return func(ctx *context.Context) {
		defer func() {
			if err := recover(); err != nil {
				var msg string
				var code = exception.CodeNone
				var e exception.Exception
				// panic 日志带上 url/method，与访问日志可按请求关联
				loc := []any{"url", ctx.Request.URL.Path, "method", ctx.Request.Method}
				if errors.As(errToError(err), &e) {
					msg = e.Msg
					code = e.Code
					// 带代码位置信息
					logkit.ErrorException(e, loc...)
				} else {
					// 非业务异常（runtime error/第三方库 panic）：原文只进日志，响应给通用错误，
					// 避免把内部实现细节（SQL 文本、文件路径、类型断言信息）回给客户端。
					// 业务提示一律用 panic(exception.New(...))，不受影响。
					msg = "系统内部错误"
					logkit.ErrorException(exception.New(cast.ToString(err), 3), loc...)
				}
				if !ctx.Proxy.Writer.Written() {
					if code == exception.CodeNone || code == context.ResultErr {
						ctx.JsonError(msg)
					} else {
						ctx.JsonErrorCode(code, msg)
					}
				}
			}
		}()
		ctx.Proxy.Next()
	}
}

// errToError 把 panic value 归一为 error 以便走 errors.As 链路判定。
func errToError(v any) error {
	if e, ok := v.(error); ok {
		return e
	}
	return castError{v}
}

type castError struct{ v any }

func (c castError) Error() string { return cast.ToString(c.v) }
