package version

import (
	"regexp"
	"slices"
	"strings"

	"github.com/2comjie/nconf"
	"github.com/2comjie/ntool/logx"
)

var versionPattern = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)*(?:-[0-9]+)?$`)

type Client struct {
	Debug     DebugConfig             `json:"debug"`
	Maintain  MaintainConfig          `json:"maintain"`
	Review    map[string]ReviewConfig `json:"review"`
	Code      map[string]CodeConfig   `json:"code"`
	Resources []ResourceRule          `json:"resources"`
}

type DebugConfig struct {
	UidWhiteList      []uint64 `json:"uid_white_list"`
	DeviceIdWhiteList []string `json:"device_id_white_list"`
}

type MaintainConfig struct {
	Enabled   bool            `json:"enabled"`
	Msg       string          `json:"msg"`
	Platforms map[string]bool `json:"platforms"`
}

type ReviewConfig struct {
	Enabled     bool   `json:"enabled"`
	CodeVersion string `json:"code_version"`
	ApiAddress  string `json:"api_address"`
}

type CodeConfig struct {
	LatestVersion string `json:"latest_version"`
	MinVersion    string `json:"min_version"`
}

type ResourceRule struct {
	MinCodeVersion string            `json:"min_code_version"`
	Version        string            `json:"version"`
	ManifestUrls   map[string]string `json:"manifest_urls"`
}

var clientConf nconf.WatchedValue[Client]

func Init(center nconf.Config) {
	if err := clientConf.Init(center, "version.client"); err != nil {
		logx.Fatalf("初始化 version.client 失败 err %+v", err)
	}
}

func Get() Client {
	return clientConf.Load()
}

func (c Client) InDebugWhiteList(deviceId string, uid uint64) bool {
	if uid != 0 && slices.Contains(c.Debug.UidWhiteList, uid) {
		return true
	}
	return deviceId != "" && slices.Contains(c.Debug.DeviceIdWhiteList, deviceId)
}

func (c Client) IsMaintenanceBlocked(platform, deviceId string, uid uint64) (bool, string) {
	if c.InDebugWhiteList(deviceId, uid) {
		return false, ""
	}
	key := normalizePlatform(platform)
	if enabled, ok := c.Maintain.Platforms[key]; ok {
		if !enabled {
			return false, ""
		}
		return true, c.Maintain.Msg
	}
	if !c.Maintain.Enabled {
		return false, ""
	}
	return true, c.Maintain.Msg
}

func (c Client) ReviewApiAddress(platform, appVersion, deviceId string, uid uint64) string {
	if c.InDebugWhiteList(deviceId, uid) || appVersion == "" {
		return ""
	}
	review, ok := c.Review[normalizePlatform(platform)]
	if !ok || !review.Enabled || review.CodeVersion != appVersion {
		return ""
	}
	return review.ApiAddress
}

func (c Client) CheckCodeVersion(platform, appVersion string) (string, bool) {
	code, ok := c.Code[normalizePlatform(platform)]
	if !ok {
		return "", false
	}
	needForce := code.MinVersion != "" && ValidVersion(appVersion) && CompareVersion(appVersion, code.MinVersion) < 0
	return code.LatestVersion, needForce
}

// SelectResource 选取不超过客户端代码版本的最高兼容资源版本
func (c Client) SelectResource(platform, appVersion string) (string, string) {
	if !ValidVersion(appVersion) {
		return "", ""
	}
	plat := normalizePlatform(platform)

	var (
		selectedCode    string
		selectedVersion string
		selectedAddr    string
	)
	for _, rule := range c.Resources {
		if rule.Version == "" || !ValidVersion(rule.MinCodeVersion) || CompareVersion(rule.MinCodeVersion, appVersion) > 0 {
			continue
		}
		if selectedCode == "" || CompareVersion(rule.MinCodeVersion, selectedCode) > 0 {
			selectedCode = rule.MinCodeVersion
			selectedVersion = rule.Version
			selectedAddr = rule.ManifestUrls[plat]
		}
	}
	return selectedVersion, selectedAddr
}

func ValidVersion(v string) bool {
	return versionPattern.MatchString(v)
}

func CompareVersion(left, right string) int {
	leftParts := strings.Split(canonicalVersion(left), ".")
	rightParts := strings.Split(canonicalVersion(right), ".")
	count := max(len(leftParts), len(rightParts))
	for i := range count {
		lp := "0"
		if i < len(leftParts) {
			lp = leftParts[i]
		}
		rp := "0"
		if i < len(rightParts) {
			rp = rightParts[i]
		}
		if len(lp) != len(rp) {
			if len(lp) < len(rp) {
				return -1
			}
			return 1
		}
		if lp < rp {
			return -1
		}
		if lp > rp {
			return 1
		}
	}
	return 0
}

func canonicalVersion(v string) string {
	parts := strings.Split(v, ".")
	for i, part := range parts {
		part = strings.TrimLeft(part, "0")
		if part == "" {
			part = "0"
		}
		parts[i] = part
	}
	for len(parts) > 1 && parts[len(parts)-1] == "0" {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, ".")
}

func normalizePlatform(platform string) string {
	return strings.ToLower(strings.TrimSpace(platform))
}
