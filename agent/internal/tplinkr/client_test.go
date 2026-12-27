package tplinkr

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// encodeLoginPassword must reproduce the value the device's own JS produces.
// The expected string was taken off the AC's su.js for the password used in the
// M710Q deployment, so this pins the Go port to the firmware, not to itself.
func TestEncodeLoginPassword(t *testing.T) {
	if got := encodeLoginPassword("DemoPass123"); got != "t7QgqKrv3A0fbwK" {
		t.Fatalf("encodeLoginPassword = %q, want %q", got, "t7QgqKrv3A0fbwK")
	}
}

// clientFixture is a trimmed apmng_client.client_list reply shaped like the one
// a TL-R470GP-AC 4.0 returns: every row is an associated station, the serving AP
// and the SSID are percent-escaped, and the association time is split in two
// escaped columns.
const clientFixture = `{
  "profile": {
    "count": {"apmng_client": 1},
    "apmng_client": [{"cfg5e0b16": {".name": "cfg5e0b16", ".type": "apmng_client",
      "max_wstation": "256", ".anonymous": true, ".index": 48}}]
  },
  "global_config": {"page_size": {".name": "page_size", ".anonymous": false,
    "apmng_client_entry": "50", ".type": "page_info"}},
  "error_code": 0,
  "apmng_client": {
    "client_list": [
      {"client_list_47": {
        "mac": "46-22-C0-A6-AC-35", "ipv6": "fe80%3a%3ade03%3a98ff%3afea7%3a9e2f",
        "ssid": "home", "freq_name": "2.4GHz", "encode": "1", "rssi": "-41",
        "ip": "192.0.2.249", "freq_unit": "1", "entry_id": "47", "vlan_id": "0",
        "connect_date": "2026%2f12%2f27", "connect_time": "06%3a07%3a28",
        "ap_name": "%e6%b5%8b%e8%af%95"
      }},
      {"client_list_8": {
        "mac": "44-23-7C-8F-C2-42", "ipv6": "%3a%3a",
        "ssid": "home%2d5G", "freq_name": "5GHz", "encode": "1", "rssi": "-58",
        "ip": "192.0.2.199", "freq_unit": "2", "entry_id": "8", "vlan_id": "0",
        "connect_date": "2026%2f02%2f09", "connect_time": "06%3a38%3a55",
        "ap_name": "kitchen"
      }}
    ],
    "count": {"client_list": 2}
  }
}`

func TestParseClients(t *testing.T) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(clientFixture), &obj); err != nil {
		t.Fatal(err)
	}
	hosts := parseClients(obj)
	if len(hosts) != 2 {
		t.Fatalf("clients = %d, want 2", len(hosts))
	}
	h := hosts[0]
	if h.MAC != "46:22:C0:A6:AC:35" {
		t.Fatalf("mac = %q", h.MAC)
	}
	if h.IP != "192.0.2.249" {
		t.Fatalf("ip = %q", h.IP)
	}
	if h.SSID != "home" || h.Band() != "2.4g" || h.RSSIDbm != -41 {
		t.Fatalf("row 1 = %+v", h)
	}
	if !h.Wireless || !h.Online {
		t.Fatalf("row 1 flags = %+v", h)
	}
	// The AP name is Chinese percent-escaped on this firmware; it must come back
	// readable so the console can match it against a site node.
	if h.APName != "测试" {
		t.Fatalf("ap_name = %q", h.APName)
	}
	if h.UptimeSec <= 0 {
		t.Fatalf("uptime = %d, want a parsed association age", h.UptimeSec)
	}
	if got := hosts[1].SSID; got != "home-5G" {
		t.Fatalf("percent-escaped ssid = %q", got)
	}
	if got := hosts[1].Band(); got != "5g" {
		t.Fatalf("band = %q", got)
	}
}

// wlanFixture covers the three shapes that matter for band binding: a 2.4-only
// main SSID (127), an all-band guest SSID (771) and a 5-only main SSID (32512).
const wlanFixture = `{
  "apmng_wserv": {
    "wlan_serv": [
      {"wlan_serv_2": {"serv_id": "2", "ssid": "home", "network_type": "1",
        "default_bind_freq": "127", "enable": "on", "encryption": "1"}},
      {"wlan_serv_3": {"serv_id": "3", "ssid": "guest", "network_type": "2",
        "default_bind_freq": "771", "enable": "off", "encryption": "0"}},
      {"wlan_serv_4": {"serv_id": "4", "ssid": "fast", "network_type": "1",
        "default_bind_freq": "32512", "enable": "on", "encryption": "1"}}
    ],
    "count": {"wlan_serv": 3}
  },
  "error_code": 0
}`

func TestParseServicesBindMask(t *testing.T) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(wlanFixture), &obj); err != nil {
		t.Fatal(err)
	}
	services := parseServices(obj)
	if len(services) != 3 {
		t.Fatalf("services = %d, want 3", len(services))
	}
	cases := []struct {
		name   string
		bind24 bool
		bind5  bool
		enable bool
	}{
		{"home", true, false, true},
		{"guest", true, true, false},
		{"fast", false, true, true},
	}
	for i, want := range cases {
		got := services[i]
		if got.SSID != want.name {
			t.Fatalf("service %d ssid = %q, want %q", i, got.SSID, want.name)
		}
		if got.Bind24() != want.bind24 || got.Bind5() != want.bind5 {
			t.Fatalf("service %s bind = (%v,%v), want (%v,%v)",
				want.name, got.Bind24(), got.Bind5(), want.bind24, want.bind5)
		}
		if got.Enable != want.enable {
			t.Fatalf("service %s enable = %v, want %v", want.name, got.Enable, want.enable)
		}
	}
}

func TestRfEntryChannelAndWidth(t *testing.T) {
	auto := RfEntry{RfID: "rf5", Channel: "0", Bandwidth: "80"}
	if ch, isAuto := auto.ChannelNum(); ch != 0 || !isAuto {
		t.Fatalf("auto channel = (%d,%v)", ch, isAuto)
	}
	if auto.Band() != "5g" {
		t.Fatalf("band = %q", auto.Band())
	}
	if got := auto.WidthMHz(); got != 80 {
		t.Fatalf("width = %d", got)
	}
	fixed := RfEntry{RfID: "rf24", Channel: "11", Bandwidth: "40"}
	if ch, isAuto := fixed.ChannelNum(); ch != 11 || isAuto {
		t.Fatalf("fixed channel = (%d,%v)", ch, isAuto)
	}
	if fixed.Band() != "2.4g" {
		t.Fatalf("band = %q", fixed.Band())
	}
	// A radio whose identifier says nothing about its band must stay unlabelled.
	if blank := (RfEntry{RfID: "1", Channel: "6"}); blank.Band() != "" {
		t.Fatalf("unlabelled band = %q", blank.Band())
	}
}

// TestWidthModeCodes pins the AC's bandwidth column, which is a mode code taken
// from its own selector (2=auto, 0=20, 1=40, 3=80, 5=160), not a width in MHz.
func TestWidthModeCodes(t *testing.T) {
	cases := map[string]int{"0": 20, "1": 40, "3": 80, "5": 160, "2": 0, "": 0, "80": 80}
	for raw, want := range cases {
		if got := (RfEntry{Bandwidth: raw}).WidthMHz(); got != want {
			t.Fatalf("bandwidth %q = %d, want %d", raw, got, want)
		}
	}
}

// TestPagedRequestShape pins the request body a paged table read must send. The
// firmware answers -40209 (EINVARG) to the older {"table":["ap_list"]} shape, so
// the module block has to carry table/para/filter and sit beside the page_size
// probe and the profile block.
func TestPagedRequestShape(t *testing.T) {
	body := pagedTable("apmng_set", "ap_list", 100)
	module, ok := body["apmng_set"].(map[string]any)
	if !ok {
		t.Fatalf("module block = %#v", body["apmng_set"])
	}
	if module["table"] != "ap_list" {
		t.Fatalf("table = %#v", module["table"])
	}
	para, ok := module["para"].(map[string]any)
	if !ok || para["start"] != 0 || para["end"] != 100 {
		t.Fatalf("para = %#v", module["para"])
	}
	if filter, ok := module["filter"].([]map[string]any); !ok || len(filter) != 1 || filter[0]["group_id"] != "0" {
		t.Fatalf("filter = %#v", module["filter"])
	}
	if gc, ok := body["global_config"].(map[string]any); !ok || gc["name"] != "page_size" {
		t.Fatalf("global_config = %#v", body["global_config"])
	}
	if prof, ok := body["profile"].(map[string]any); !ok || prof["table"] != "apmng_set" {
		t.Fatalf("profile = %#v", body["profile"])
	}
}

// TestFetchSnapshot drives a full pass against a stand-in console: one login,
// then the table replies. The radio table answers with an error, which must cost
// only that column.
func TestFetchSnapshot(t *testing.T) {
	var logins int
	var sawRadio, sawAP bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			logins++
			_, _ = w.Write([]byte(`{"stok":"abc123","error_code":0}`))
		case r.URL.Path == "/stok=abc123/ds":
			var body map[string]json.RawMessage
			_ = json.NewDecoder(r.Body).Decode(&body)
			if _, ok := body["apmng_rf"]; ok {
				sawRadio = true
				_, _ = w.Write([]byte(`{"error_code":-40101}`))
				return
			}
			if _, ok := body["apmng_set"]; ok {
				sawAP = true
				_, _ = w.Write([]byte(`{"apmng_set":{"ap_list":[{"ap_list_1":{"entry_id":"1","entry_name":"living%2droom","group_id":"0","mac":"46-22-C0-A6-AC-35","software_ver":"1.0.13"}}]},"error_code":0}`))
				return
			}
			if _, ok := body["apmng_wserv"]; ok {
				_, _ = w.Write([]byte(`{"apmng_wserv":` + serviceBlock() + `,"error_code":0}`))
				return
			}
			_, _ = w.Write([]byte(clientFixture))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := New(Options{Host: strings.TrimPrefix(srv.URL, "http://"), Username: "admin", Password: "DemoPass123"})
	snap, err := c.FetchSnapshot(context.Background())
	if err != nil {
		t.Fatalf("FetchSnapshot: %v", err)
	}
	if logins != 1 {
		t.Fatalf("logins = %d, want 1", logins)
	}
	if len(snap.Hosts) != 2 || len(snap.Services) != 3 {
		t.Fatalf("hosts=%d services=%d", len(snap.Hosts), len(snap.Services))
	}
	if !sawRadio || !sawAP {
		t.Fatalf("radio=%v ap=%v", sawRadio, sawAP)
	}
	if len(snap.Radios) != 0 {
		t.Fatalf("refused radio table must not invent rows, got %d", len(snap.Radios))
	}
	if len(snap.APs) != 1 || snap.APs[0].EntryName != "living-room" {
		t.Fatalf("aps = %+v", snap.APs)
	}
}

func serviceBlock() string {
	var obj map[string]json.RawMessage
	_ = json.Unmarshal([]byte(wlanFixture), &obj)
	return string(obj["apmng_wserv"])
}

// TestLockoutStopsAllAttempts is the safety property that matters on a real
// device: one rejected password parks the client, and no later call reaches the
// box again until the window passes.
func TestLockoutStopsAllAttempts(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		_, _ = w.Write([]byte(`{"error_code":-40407,"data":{"code":-40407}}`))
	}))
	defer srv.Close()

	c := New(Options{Host: strings.TrimPrefix(srv.URL, "http://"), Password: "wrong"})
	if _, err := c.FetchSnapshot(context.Background()); err != ErrAuthBackoff {
		t.Fatalf("first call err = %v, want ErrAuthBackoff", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := c.FetchSnapshot(context.Background()); err != ErrAuthBackoff {
			t.Fatalf("repeat %d err = %v, want ErrAuthBackoff", i, err)
		}
	}
	if posts != 1 {
		t.Fatalf("posts = %d, want exactly 1", posts)
	}
}

// TestLockedConsoleAlsoBacksOff covers the -40404 answer a console returns while
// it is still counting down an earlier lockout.
func TestLockedConsoleAlsoBacksOff(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		_, _ = w.Write([]byte(`{"error_code":-40404}`))
	}))
	defer srv.Close()

	c := New(Options{Host: strings.TrimPrefix(srv.URL, "http://"), Password: "DemoPass123"})
	if _, err := c.FetchSnapshot(context.Background()); err != ErrAuthBackoff {
		t.Fatalf("err = %v, want ErrAuthBackoff", err)
	}
	if _, err := c.FetchSnapshot(context.Background()); err != ErrAuthBackoff {
		t.Fatalf("second err = %v, want ErrAuthBackoff", err)
	}
	if posts != 1 {
		t.Fatalf("posts = %d, want exactly 1", posts)
	}
}

// TestSessionExpiryLogsInOnce checks the ordinary refresh path: an expired stok
// is renegotiated exactly once and the read is retried.
func TestSessionExpiryLogsInOnce(t *testing.T) {
	var logins, reads int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			logins++
			_, _ = w.Write([]byte(`{"stok":"tok2","error_code":0}`))
			return
		}
		reads++
		if reads == 1 {
			_, _ = w.Write([]byte(`{"error_code":-40401}`))
			return
		}
		_, _ = w.Write([]byte(clientFixture))
	}))
	defer srv.Close()

	c := New(Options{Host: strings.TrimPrefix(srv.URL, "http://"), Password: "DemoPass123"})
	hosts, err := c.FetchHosts(context.Background())
	if err != nil {
		t.Fatalf("FetchHosts: %v", err)
	}
	if len(hosts) != 2 {
		t.Fatalf("hosts = %d", len(hosts))
	}
	if logins != 2 || reads != 2 {
		t.Fatalf("logins=%d reads=%d, want 2/2", logins, reads)
	}
}
