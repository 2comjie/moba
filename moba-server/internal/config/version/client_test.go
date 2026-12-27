package version

import "testing"

func TestVersionSelectionMaintainReviewAndForceUpdate(t *testing.T) {
	conf := Client{
		Debug: DebugConfig{
			UidWhiteList:      []uint64{10000001},
			DeviceIdWhiteList: []string{"white-dev"},
		},
		Maintain: MaintainConfig{
			Enabled:   false,
			Msg:       "维护中",
			Platforms: map[string]bool{"ios": true},
		},
		Review: map[string]ReviewConfig{
			"ios": {Enabled: true, CodeVersion: "1.2.0", ApiAddress: "https://review.moba.example"},
		},
		Code: map[string]CodeConfig{
			"ios":     {LatestVersion: "1.2.0", MinVersion: "1.1.0"},
			"android": {LatestVersion: "1.2.0", MinVersion: "1.1.0"},
		},
		Resources: []ResourceRule{
			{
				MinCodeVersion: "1.0.0",
				Version:        "1.0.5",
				ManifestUrls:   map[string]string{"ios": "https://cdn/1.0/ios"},
			},
			{
				MinCodeVersion: "1.2.0",
				Version:        "1.2.1",
				ManifestUrls:   map[string]string{"ios": "https://cdn/1.2/ios"},
			},
		},
	}

	if blocked, msg := conf.IsMaintenanceBlocked("iOS", "normal-dev", 0); !blocked || msg != "维护中" {
		t.Fatalf("expected ios blocked, got blocked=%v msg=%q", blocked, msg)
	}
	if blocked, _ := conf.IsMaintenanceBlocked("iOS", "white-dev", 0); blocked {
		t.Fatal("expected whitelisted device to bypass maintenance")
	}
	if blocked, _ := conf.IsMaintenanceBlocked("android", "normal-dev", 0); blocked {
		t.Fatal("expected android not blocked")
	}

	if addr := conf.ReviewApiAddress("ios", "1.2.0", "normal-dev", 0); addr != "https://review.moba.example" {
		t.Fatalf("expected review api address, got=%q", addr)
	}
	if addr := conf.ReviewApiAddress("ios", "1.2.0", "white-dev", 0); addr != "" {
		t.Fatalf("expected whitelist not redirected to review, got=%q", addr)
	}

	if CompareVersion("1.2.10", "1.2.2") <= 0 || CompareVersion("1.0.0", "1.0") != 0 {
		t.Fatal("CompareVersion semantic comparison failed")
	}
	if latest, force := conf.CheckCodeVersion("ios", "1.0.9"); latest != "1.2.0" || !force {
		t.Fatalf("expected force update for 1.0.9, got latest=%q force=%v", latest, force)
	}
	if _, force := conf.CheckCodeVersion("ios", "1.1.0"); force {
		t.Fatal("expected no force update for 1.1.0")
	}

	if ver, addr := conf.SelectResource("ios", "1.1.0"); ver != "1.0.5" || addr != "https://cdn/1.0/ios" {
		t.Fatalf("expected 1.0.0 fallback for 1.1.0, got ver=%q addr=%q", ver, addr)
	}
	if ver, addr := conf.SelectResource("ios", "1.2.0"); ver != "1.2.1" || addr != "https://cdn/1.2/ios" {
		t.Fatalf("expected 1.2.0 rule for 1.2.0, got ver=%q addr=%q", ver, addr)
	}
}
