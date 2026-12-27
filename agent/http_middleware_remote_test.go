package main

import (
	"testing"

	"homelab-agent/internal/config"
)

// TestIsPrivateClientIPForSiteRemoteAccess pins the source-IP gate: a WAN
// port-forward keeps the real client address, so the console stays LAN-only
// unless the site explicitly opts into AllowRemoteAccess.
func TestIsPrivateClientIPForSiteRemoteAccess(t *testing.T) {
	site := &config.SiteConfig{LANSubnet: "192.0.2.0/24"}
	site.Normalize()

	cases := []struct {
		name string
		ip   string
		want bool
	}{
		{"loopback", "127.0.0.1", true},
		{"lan member", "192.0.2.5", true},
		{"tailscale cgnat", "100.64.1.2", true},
		{"public blocked", "198.51.100.7", false},
		{"garbage", "not-an-ip", false},
	}
	for _, c := range cases {
		if got := isPrivateClientIPForSite(c.ip, site); got != c.want {
			t.Fatalf("%s: isPrivateClientIPForSite(%q) = %v, want %v", c.name, c.ip, got, c.want)
		}
	}

	site.AllowRemoteAccess = true
	if !isPrivateClientIPForSite("198.51.100.7", site) {
		t.Fatal("AllowRemoteAccess should admit a public source")
	}
	if !isPrivateClientIPForSite("192.0.2.5", site) {
		t.Fatal("AllowRemoteAccess must not break LAN sources")
	}
}
