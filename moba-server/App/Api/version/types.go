package version

type GetVersionReq struct {
}

type GetVersionRsp struct {
	ServerTimeSec      int64  `json:"server_time_sec"`
	ServerTimeZone     string `json:"server_time_zone"`
	ServerUtcOffsetMin int32  `json:"server_utc_offset_min"`

	// 非空时客户端切换 API 地址重新拉取
	NewApiAddress string `json:"new_api_address,omitempty"`

	// 停服维护
	Maintain    bool   `json:"maintain"`
	MaintainMsg string `json:"maintain_msg,omitempty"`

	LatestCodeVersion string `json:"latest_code_version,omitempty"`
	CodeForceUpdate   bool   `json:"code_force_update"`

	LatestResVersion string `json:"latest_res_version,omitempty"`
	LatestResAddress string `json:"latest_res_address,omitempty"`

	InDebugWhiteList bool `json:"in_debug_white_list,omitempty"`
}
