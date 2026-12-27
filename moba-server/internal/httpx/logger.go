package httpx

import (
	"context"
	"crypto/rand"
	"net/http"
	"time"

	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/ntool/logx"
	"github.com/2comjie/ntool/logx/logdef"
	"github.com/labstack/echo/v5"
	"github.com/spf13/cast"
)

const (
	HeaderServerTime = "X-Server-Time"
	HeaderTraceId    = "X-Trace-Id"
)

type loggerCtxKey struct{}

type logHolder struct {
	traceId string
	logger  logdef.ILogger
}

func Log(ctx context.Context) logdef.ILogger {
	if h, ok := ctx.Value(loggerCtxKey{}).(*logHolder); ok && h != nil {
		return h.logger
	}
	return logx.WithFields(nil)
}

func TraceId(ctx context.Context) string {
	if h, ok := ctx.Value(loggerCtxKey{}).(*logHolder); ok && h != nil {
		return h.traceId
	}
	return ""
}

func BindUid(ctx context.Context, uid uint64) {
	if h, ok := ctx.Value(loggerCtxKey{}).(*logHolder); ok && h != nil {
		h.logger = h.logger.WithField("uid", uid)
	}
}

func WithLogFields(ctx context.Context, fields logdef.Fields) {
	if h, ok := ctx.Value(loggerCtxKey{}).(*logHolder); ok && h != nil && len(fields) > 0 {
		h.logger = h.logger.WithFields(fields)
	}
}

func LoggerMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			start := time.Now()
			req := c.Request()
			traceId := req.Header.Get(HeaderTraceId)
			if traceId == "" || len(traceId) > 64 {
				traceId = rand.Text()
			}

			resHeader := c.Response().Header()
			resHeader.Set(HeaderTraceId, traceId)
			resHeader.Set(HeaderServerTime, cast.ToString(start.Unix()))

			holder := &logHolder{
				traceId: traceId,
				logger: logx.WithFields(logdef.Fields{
					"trace_id": traceId,
					"method":   req.Method,
					"path":     req.URL.Path,
					"ip":       c.RealIP(),
				}),
			}
			c.SetRequest(req.WithContext(context.WithValue(req.Context(), loggerCtxKey{}, holder)))

			err := next(c)
			if err != nil {
				// 提前触发全局错误处理提交响应 以便下方准确读取最终状态码与包体大小
				c.Echo().HTTPErrorHandler(c, err)
			}

			resp, status := echo.ResolveResponseStatus(c.Response(), err)
			var respBytes int64
			if resp != nil {
				respBytes = resp.Size
			}

			bizCode := errcode.CodeOk
			var rootCause error
			if err != nil {
				bizErr := errcode.From(err)
				bizCode = bizErr.Code()
				rootCause = bizErr.Unwrap()
			}

			entry := holder.logger.WithFields(logdef.Fields{
				"ua":         req.UserAgent(),
				"route":      c.Path(),
				"status":     status,
				"code":       bizCode,
				"cost_ms":    float64(time.Since(start)) / float64(time.Millisecond),
				"resp_bytes": respBytes,
			})
			switch {
			case status >= http.StatusInternalServerError || rootCause != nil:
				entry.WithError(err).Error("http request failed")
			case err != nil || status >= http.StatusBadRequest:
				entry.WithError(err).Warn("http request rejected")
			default:
				entry.Info("http request ok")
			}
			return nil
		}
	}
}
