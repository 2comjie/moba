package httpx

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"math"
	"net"
	"net/http"
	"strings"
	"time"

	networkConf "github.com/2comjie/moba-server/internal/config/network"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/ratelimit"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
	"github.com/2comjie/ntool/logx/logdef"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/spf13/cast"
)

const uidContextKey = "uid"

type Header struct {
	Platform        string `header:"X-Platform" json:"platform"`
	DeviceId        string `header:"X-Device-Id" json:"device_id"`
	AppVersion      string `header:"X-App-Version" json:"app_version"`
	ResourceVersion string `header:"X-Res-Version" json:"res_version"`
	DeviceOs        string `header:"X-Device-Os" json:"device_os"`
	Timestamp       int64  `header:"X-Timestamp" json:"ts"`
	Sign            string `header:"X-Sign" json:"-"`
	Authorization   string `header:"Authorization" json:"-"`
	Ip              string `header:"-" json:"ip"`
}

type headerCtxKey struct{}

func GetHeader(ctx context.Context) *Header {
	if h, ok := ctx.Value(headerCtxKey{}).(*Header); ok && h != nil {
		return h
	}
	return &Header{}
}

type Reply struct {
	Code int32  `json:"code"`
	Msg  string `json:"msg,omitempty"`
	Data any    `json:"data,omitempty"`
}

func NewEngine(conf networkConf.Api) *echo.Echo {
	e := echo.New()

	if len(conf.TrustedProxies) > 0 {
		trusts := make([]echo.TrustOption, 0, 3+len(conf.TrustedProxies))
		trusts = append(trusts,
			echo.TrustLoopback(false),
			echo.TrustLinkLocal(false),
			echo.TrustPrivateNet(false),
		)
		for _, cidr := range conf.TrustedProxies {
			_, ipNet, err := net.ParseCIDR(cidr)
			if err != nil {
				logx.Fatalf("invalid trusted_proxies cidr=%s err=%v", cidr, err)
			}
			trusts = append(trusts, echo.TrustIPRange(ipNet))
		}
		e.IPExtractor = echo.ExtractIPFromXFFHeader(trusts...)
	} else {
		e.IPExtractor = echo.ExtractIPDirect()
	}

	e.Use(LoggerMiddleware(), middleware.Recover())
	if conf.MaxBodyBytes > 0 {
		e.Use(middleware.BodyLimit(conf.MaxBodyBytes))
	}
	if len(conf.AllowedOrigins) > 0 {
		e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
			AllowOrigins: conf.AllowedOrigins,
			AllowHeaders: []string{
				echo.HeaderContentType,
				echo.HeaderAuthorization,
				"X-Platform",
				"X-Device-Id",
				"X-App-Version",
				"X-Res-Version",
				"X-Device-Os",
				"X-Timestamp",
				"X-Sign",
			},
			ExposeHeaders: []string{HeaderServerTime, echo.HeaderXRequestID},
		}))
	}

	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
			return
		}
		switch echo.StatusCode(err) {
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			_ = c.JSON(http.StatusNotFound, Reply{Code: errcode.ErrNotFound.Code(), Msg: "接口不存在"})
			return
		case http.StatusRequestEntityTooLarge:
			_ = c.JSON(http.StatusOK, Reply{Code: errcode.ErrInvalidParam.Code(), Msg: "请求体过大"})
			return
		}

		bizErr := errcode.From(err)
		_ = c.JSON(http.StatusOK, Reply{Code: bizErr.Code(), Msg: bizErr.Msg()})
	}
	return e
}

// ClientMiddleware 解析客户端通用请求头并注入 context 支持传入版本强更或设备必填等校验钩子
func ClientMiddleware(checks ...func(*Header) errorx.IErr) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			hdr := &Header{}
			if err := echo.BindHeaders(c, hdr); err != nil {
				return errcode.ErrInvalidParam.WithMsg("客户端请求头格式错误").Wrap(err)
			}
			hdr.Ip = c.RealIP()

			for _, check := range checks {
				if bizErr := check(hdr); bizErr != nil {
					return bizErr
				}
			}

			req := c.Request()
			ctx := context.WithValue(req.Context(), headerCtxKey{}, hdr)
			if h, ok := ctx.Value(loggerCtxKey{}).(*logHolder); ok && h != nil && hdr.DeviceId != "" {
				h.logger = h.logger.WithFields(logdef.Fields{
					"device_id": hdr.DeviceId,
					"platform":  hdr.Platform,
					"app_ver":   hdr.AppVersion,
				})
			}
			c.SetRequest(req.WithContext(ctx))
			return next(c)
		}
	}
}

func PopAuthMiddleware(signer *TokenSigner) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			hdr := GetHeader(req.Context())

			rawToken, ok := strings.CutPrefix(hdr.Authorization, "PoP ")
			if !ok || rawToken == "" {
				return errcode.ErrUnauthorized
			}

			now := time.Now().Unix()
			if hdr.Timestamp < now-60 || hdr.Timestamp > now+60 {
				return errcode.ErrUnauthorized.WithMsg("请求时间已过期")
			}

			if len(hdr.Sign) != base64.RawURLEncoding.EncodedLen(ed25519.SignatureSize) {
				return errcode.ErrUnauthorized.WithMsg("请求签名无效")
			}
			sig, err := base64.RawURLEncoding.Strict().DecodeString(hdr.Sign)
			if err != nil {
				return errcode.ErrUnauthorized.WithMsg("请求签名无效")
			}

			uid, pubKey, bizErr := signer.VerifyAccess(rawToken, hdr.DeviceId, now)
			if bizErr != nil {
				return bizErr
			}

			var rawBody []byte
			if req.Body != nil {
				rawBody, err = io.ReadAll(req.Body)
				if err != nil {
					return err
				}
				// 验签读完 Body 后回填缓冲供下游 c.Bind 反序列化
				req.Body = io.NopCloser(bytes.NewReader(rawBody))
				req.ContentLength = int64(len(rawBody))
			}

			if !ed25519.Verify(pubKey, BuildPopPayload(req.Method, req.URL.EscapedPath(), hdr, rawToken, rawBody), sig) {
				return errcode.ErrUnauthorized.WithMsg("请求签名无效")
			}

			c.Set(uidContextKey, uid)
			bindUidToLogger(req.Context(), uid)
			return next(c)
		}
	}
}

func RateLimitMiddleware(checker *ratelimit.Checker) echo.MiddlewareFunc {
	if checker == nil {
		logx.Fatal("httpx: nil rate limit checker")
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ctx := c.Request().Context()
			uid, _ := echo.ContextGet[uint64](c, uidContextKey)
			hdr := GetHeader(ctx)
			ip := hdr.Ip
			if ip == "" {
				ip = c.RealIP()
			}

			dec := checker.Allow(ctx, ratelimit.Subject{
				Uid:      uid,
				DeviceId: hdr.DeviceId,
				Ip:       ip,
			})
			if dec.Result == ratelimit.ResultDryRunReject || dec.Degraded {
				Log(ctx).WithFields(logdef.Fields{
					"rl_route":  checker.Route(),
					"rl_policy": dec.PolicyName,
					"rl_result": dec.Result.String(),
					"degraded":  dec.Degraded,
				}).Warn("rate limit notice")
			}
			if !dec.Allowed {
				retrySec := max(int(math.Ceil(dec.RetryAfter.Seconds())), 1)
				c.Response().Header().Set(echo.HeaderRetryAfter, cast.ToString(retrySec))
				return errcode.ErrTooManyRequests
			}
			return next(c)
		}
	}
}

func Post[Req any, Rsp any](g *echo.Group, path string, fn func(context.Context, *Req) (*Rsp, errorx.IErr)) {
	g.POST(path, func(c *echo.Context) error {
		req := new(Req)
		if err := c.Bind(req); err != nil {
			return errcode.ErrInvalidParam.Wrap(err)
		}
		rsp, bizErr := fn(c.Request().Context(), req)
		if bizErr != nil {
			return bizErr
		}
		return c.JSON(http.StatusOK, Reply{Code: errcode.CodeOk, Data: rsp})
	})
}

func AuthedPost[Req any, Rsp any](g *echo.Group, path string, fn func(context.Context, uint64, *Req) (*Rsp, errorx.IErr)) {
	g.POST(path, func(c *echo.Context) error {
		uid, err := echo.ContextGet[uint64](c, uidContextKey)
		if err != nil || uid == 0 {
			return errcode.ErrUnauthorized
		}
		req := new(Req)
		if err := c.Bind(req); err != nil {
			return errcode.ErrInvalidParam.Wrap(err)
		}
		rsp, bizErr := fn(c.Request().Context(), uid, req)
		if bizErr != nil {
			return bizErr
		}
		return c.JSON(http.StatusOK, Reply{Code: errcode.CodeOk, Data: rsp})
	})
}
