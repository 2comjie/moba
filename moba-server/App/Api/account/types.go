package account

const (
	StatusNormal  int8 = 1
	StatusBanned  int8 = 2
	StatusDeleted int8 = 3

	MinUid uint64 = 10000000
	MaxUid uint64 = 99999999

	LoginTypeGuest     int8 = 1
	LoginTypeHttpToken int8 = 2
	LoginTypeDebug     int8 = 3
)

type LoginReq struct {
	LoginType      int8            `json:"login_type"`
	SignPublicKey  string          `json:"sign_public_key"`
	GuestLogin     *GuestLogin     `json:"guest_login"`
	HttpTokenLogin *HttpTokenLogin `json:"http_token_login"`
	DebugLogin     *DebugLogin     `json:"debug_login"`
}

type GuestLogin struct {
	GuestId string `json:"guest_id"`
}

type HttpTokenLogin struct {
	Token string `json:"token"`
}

type DebugLogin struct {
	Uid string `json:"uid"`
}

type LoginRsp struct {
	Uid                uint64 `json:"uid"`
	LoginType          int8   `json:"login_type"`
	OpenId             string `json:"open_id,omitempty"`
	Token              string `json:"token,omitempty"`
	ExpiresAtSec       int64  `json:"expires_at_sec,omitempty"`
	AccessToken        string `json:"access_token"`
	AccessExpiresAtSec int64  `json:"access_expires_at_sec"`
	ServerTimeSec      int64  `json:"server_time_sec"`
	IsRegister         bool   `json:"is_register"`
}
