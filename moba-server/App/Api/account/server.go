package account

import (
	"context"
	"time"

	"github.com/2comjie/moba-server/App/Api/module"
	"github.com/2comjie/moba-server/internal/config/external"
	networkConf "github.com/2comjie/moba-server/internal/config/network"
	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/httpx"
	"github.com/2comjie/moba-server/internal/ratelimit"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
	"github.com/2comjie/ntool/logx/logdef"
)

type Server struct {
	store     *Store
	providers map[int8]loginProvider
	signer    *httpx.TokenSigner
}

func NewServer(args module.CommonArgs, signer *httpx.TokenSigner) *Server {
	if args.Limiter == nil || signer == nil {
		logx.Fatal("nil limiter or signer")
	}

	s := &Server{
		store:  NewStore(external.MysqlUser),
		signer: signer,
	}
	s.initProviders()
	s.initRouter(args)
	s.initCron(args)
	return s
}

func (s *Server) initProviders() {
	conf := networkConf.GetApiConf()
	tokenTtl := conf.LoginTokenTtl.Duration()
	if tokenTtl <= 0 {
		logx.Fatal("login_token_ttl must be positive")
	}
	s.providers = map[int8]loginProvider{
		LoginTypeGuest:     &guestProvider{store: s.store, ttl: tokenTtl},
		LoginTypeHttpToken: &tokenProvider{store: s.store, ttl: tokenTtl},
	}
	if !env.IsOnline() {
		s.providers[LoginTypeDebug] = &debugProvider{store: s.store}
	}
}

func (s *Server) initRouter(args module.CommonArgs) {
	loginCheck := args.Limiter.Compile("/open/account/login",
		ratelimit.Policy{Name: "route", Scope: ratelimit.ScopeLocal, By: ratelimit.ByRoute, Limit: 2000, Window: time.Second},
		ratelimit.Policy{Name: "ip_burst", Scope: ratelimit.ScopeRedis, By: ratelimit.ByIp, Limit: 5, Window: time.Second},
		ratelimit.Policy{Name: "ip_min", Scope: ratelimit.ScopeRedis, By: ratelimit.ByIp, Limit: 30, Window: time.Minute},
	)

	openAccount := args.OpenGroup.Group("/account")
	httpx.Post(openAccount, "/login", s.Login, httpx.RateLimitMiddleware(loginCheck))
}

func (s *Server) initCron(args module.CommonArgs) {
	if _, err := args.Cron.AddFunc("@hourly", s.cleanExpiredCredentials); err != nil {
		logx.Fatalf("register cleanup cron failed err %+v", err)
	}
}

func (s *Server) Login(ctx context.Context, req *LoginReq) (*LoginRsp, errorx.IErr) {
	httpx.WithLogFields(ctx, logdef.Fields{"login_type": req.LoginType})

	provider, ok := s.providers[req.LoginType]
	if !ok {
		return nil, errcode.ErrInvalidParam.WithMsg("不支持的登录方式")
	}
	deviceId := httpx.GetHeader(ctx).DeviceId
	if deviceId == "" || len(deviceId) > 128 {
		return nil, errcode.ErrInvalidParam.WithMsg("缺少或无效的设备编号")
	}
	pubKey, bizErr := httpx.ParsePublicKey(req.SignPublicKey)
	if bizErr != nil {
		return nil, bizErr
	}

	cred, loginToken, isRegister, bizErr := provider.login(ctx, deviceId, req)
	if bizErr != nil {
		return nil, bizErr
	}
	httpx.BindUid(ctx, cred.Uid)

	accessToken, accessExp, bizErr := s.signer.IssueAccess(cred.Uid, deviceId, pubKey)
	if bizErr != nil {
		return nil, bizErr
	}

	httpx.Log(ctx).WithField("is_register", isRegister).Info("account login ok")
	return &LoginRsp{
		Uid:                cred.Uid,
		LoginType:          cred.LoginType,
		OpenId:             cred.OpenId,
		Token:              loginToken,
		ExpiresAtSec:       cred.ExpiresAtUnix,
		AccessToken:        accessToken,
		AccessExpiresAtSec: accessExp,
		ServerTimeSec:      time.Now().Unix(),
		IsRegister:         isRegister,
	}, nil
}

func (s *Server) cleanExpiredCredentials() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	affected, err := s.store.CleanExpiredCredentials(ctx)
	if err != nil {
		logx.Warnf("clean expired credentials failed err %+v", err)
		return
	}
	if affected > 0 {
		logx.Infof("cleaned expired credentials count %d", affected)
	}
}
