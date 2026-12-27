package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"

	"github.com/2comjie/moba-server/App/Api/account/dao"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/ntool/errorx"
	"github.com/spf13/cast"
)

const loginSecretBytes = 32

type loginProvider interface {
	loginType() int8
	login(ctx context.Context, deviceId string, req *LoginReq) (*dao.AccountCredential, string, bool, errorx.IErr)
}

type guestProvider struct {
	store *Store
	ttl   time.Duration
}

func (p *guestProvider) loginType() int8 { return LoginTypeGuest }

func (p *guestProvider) login(ctx context.Context, deviceId string, req *LoginReq) (*dao.AccountCredential, string, bool, errorx.IErr) {
	if req.GuestLogin == nil || len(req.GuestLogin.GuestId) > 128 {
		return nil, "", false, errcode.ErrInvalidParam.WithMsg("guest_login 参数无效")
	}
	guestId := req.GuestLogin.GuestId
	isRegister := guestId == ""
	if isRegister {
		guestId = "guest_" + rand.Text()
	}

	var secret [loginSecretBytes]byte
	_, _ = rand.Read(secret[:])
	sum := sha256.Sum256(secret[:])
	now := time.Now()
	cred := &dao.AccountCredential{
		Id:            rand.Text(),
		LoginType:     LoginTypeGuest,
		OpenId:        guestId,
		DeviceId:      deviceId,
		TokenHash:     sum[:],
		SignPublicKey: req.SignPublicKey,
		CreatedAtUnix: now.Unix(),
		ExpiresAtUnix: now.Add(p.ttl).Unix(),
	}
	if bizErr := p.store.LoginGuest(ctx, cred, isRegister); bizErr != nil {
		return nil, "", false, bizErr
	}
	loginToken := cred.Id + "." + base64.RawURLEncoding.EncodeToString(secret[:])
	return cred, loginToken, isRegister, nil
}

type tokenProvider struct {
	store *Store
	ttl   time.Duration
}

func (p *tokenProvider) loginType() int8 { return LoginTypeHttpToken }

func (p *tokenProvider) login(ctx context.Context, deviceId string, req *LoginReq) (*dao.AccountCredential, string, bool, errorx.IErr) {
	if req.HttpTokenLogin == nil {
		return nil, "", false, errcode.ErrInvalidParam.WithMsg("缺少 http_token_login 参数")
	}
	loginToken := req.HttpTokenLogin.Token
	credId, encodedSecret, ok := strings.Cut(loginToken, ".")
	if !ok || credId == "" {
		return nil, "", false, errcode.ErrUnauthorized
	}
	secret, err := base64.RawURLEncoding.Strict().DecodeString(encodedSecret)
	if err != nil || len(secret) != loginSecretBytes {
		return nil, "", false, errcode.ErrUnauthorized
	}
	cred, bizErr := p.store.RenewCredential(ctx, credId, deviceId, req.SignPublicKey, sha256.Sum256(secret), p.ttl)
	if bizErr != nil {
		return nil, "", false, bizErr
	}
	return cred, loginToken, false, nil
}

type debugProvider struct {
	store *Store
}

func (p *debugProvider) loginType() int8 { return LoginTypeDebug }

func (p *debugProvider) login(ctx context.Context, deviceId string, req *LoginReq) (*dao.AccountCredential, string, bool, errorx.IErr) {
	if req.DebugLogin == nil {
		return nil, "", false, errcode.ErrInvalidParam.WithMsg("缺少 debug_login 参数")
	}
	uid, err := cast.ToUint64E(req.DebugLogin.Uid)
	if err != nil || uid < MinUid || uid > MaxUid || cast.ToString(uid) != req.DebugLogin.Uid {
		return nil, "", false, errcode.ErrInvalidParam.WithMsg("调试登录 Uid 必须是 8 位数字")
	}
	isRegister, bizErr := p.store.LoginDebug(ctx, uid)
	if bizErr != nil {
		return nil, "", false, bizErr
	}
	return &dao.AccountCredential{
		Uid:           uid,
		LoginType:     LoginTypeDebug,
		DeviceId:      deviceId,
		SignPublicKey: req.SignPublicKey,
	}, "", isRegister, nil
}
