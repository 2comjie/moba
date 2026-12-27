package httpx

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
)

const accessTokenRawBytes = 80

func ParsePublicKey(encoded string) (ed25519.PublicKey, errorx.IErr) {
	if len(encoded) != base64.RawURLEncoding.EncodedLen(ed25519.PublicKeySize) {
		return nil, errcode.ErrInvalidParam.WithMsg("签名公钥格式无效")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errcode.ErrInvalidParam.WithMsg("签名公钥格式无效")
	}
	return ed25519.PublicKey(raw), nil
}

func BuildPopPayload(method, escapedPath string, hdr *Header, accessToken string, body []byte) []byte {
	tkSum := sha256.Sum256([]byte(accessToken))
	bodySum := sha256.Sum256(body)
	return fmt.Appendf(
		nil,
		"%s\n%s\n%d\n%s\n%s\n%s\n%s\n%s\n%x\n%x",
		method, escapedPath, hdr.Timestamp,
		hdr.Platform, hdr.DeviceId, hdr.AppVersion, hdr.ResourceVersion, hdr.DeviceOs,
		tkSum, bodySum,
	)
}

type TokenSigner struct {
	key []byte
	ttl time.Duration
}

func NewTokenSigner(signingKey string, ttlSec int64) *TokenSigner {
	if len(signingKey) < 32 || ttlSec <= 0 {
		logx.Fatal("signing_key must be at least 32 bytes and access_token_ttl_sec positive")
	}
	return &TokenSigner{
		key: []byte(signingKey),
		ttl: time.Duration(ttlSec) * time.Second,
	}
}

func (s *TokenSigner) IssueAccess(uid uint64, deviceId string, pubKey ed25519.PublicKey) (string, int64, errorx.IErr) {
	if uid == 0 || deviceId == "" || len(pubKey) != ed25519.PublicKeySize {
		return "", 0, errcode.ErrInvalidParam
	}

	var buf [accessTokenRawBytes]byte
	exp := time.Now().Add(s.ttl).Unix()
	binary.BigEndian.PutUint64(buf[0:8], uid)
	binary.BigEndian.PutUint64(buf[8:16], uint64(exp))
	copy(buf[16:48], pubKey)

	// 将定长 48B 载荷与 deviceId 一并纳入 HMAC 计算 不增加 Token 体积即可强绑定设备标识
	mac := hmac.New(sha256.New, s.key)
	mac.Write(buf[0:48])
	mac.Write([]byte(deviceId))
	mac.Sum(buf[48:48])

	return base64.RawURLEncoding.EncodeToString(buf[:]), exp, nil
}

func (s *TokenSigner) VerifyAccess(encoded, deviceId string, nowUnix int64) (uint64, ed25519.PublicKey, errorx.IErr) {
	if deviceId == "" || len(encoded) != base64.RawURLEncoding.EncodedLen(accessTokenRawBytes) {
		return 0, nil, errcode.ErrUnauthorized
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(raw) != accessTokenRawBytes {
		return 0, nil, errcode.ErrUnauthorized
	}

	mac := hmac.New(sha256.New, s.key)
	mac.Write(raw[0:48])
	mac.Write([]byte(deviceId))
	var expected [32]byte
	mac.Sum(expected[:0])
	if !hmac.Equal(raw[48:80], expected[:]) {
		return 0, nil, errcode.ErrUnauthorized
	}

	uid := binary.BigEndian.Uint64(raw[0:8])
	exp := int64(binary.BigEndian.Uint64(raw[8:16]))
	if uid == 0 || nowUnix >= exp {
		return 0, nil, errcode.ErrUnauthorized
	}
	return uid, ed25519.PublicKey(raw[16:48]), nil
}
