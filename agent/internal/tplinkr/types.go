// Package tplinkr speaks the SLP data-service API of the TP-Link R-series
// all-in-one routers that carry a built-in AC (TL-R470GP-AC and siblings).
//
// It is deliberately separate from internal/tplinkap: that package drives the
// consumer EasyMesh UI (online_host over the TL-XDR page), which answers
// -40401/-40407 on an R-series box. This one authenticates against the
// enterprise firmware and reads the tables an AC actually publishes.
package tplinkr

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// flexValue accepts the scalar shapes the firmware mixes inside one table:
// quoted strings ("-77"), bare numbers (403611) and booleans.
type flexValue string

func (f *flexValue) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = flexValue(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err == nil {
		*f = flexValue(n.String())
		return nil
	}
	var bo bool
	if err := json.Unmarshal(b, &bo); err == nil {
		if bo {
			*f = "1"
		} else {
			*f = "0"
		}
		return nil
	}
	return fmt.Errorf("tplink r: unexpected JSON scalar %s", string(b))
}

func (f flexValue) String() string { return strings.TrimSpace(string(f)) }

func (f flexValue) Int() int {
	v, err := strconv.Atoi(f.String())
	if err != nil {
		return 0
	}
	return v
}

func (f flexValue) Bool() bool {
	switch strings.ToLower(f.String()) {
	case "1", "on", "true", "enable", "enabled":
		return true
	}
	return false
}

// Host is one row of host_management.host_info: a station the AC knows about,
// wired or wireless, attributed to the AP that serves it via APName.
type Host struct {
	MAC       string // normalized identify form, upper-case colon separated
	IP        string
	Hostname  string // URL-decoded, may be empty
	SSID      string // URL-decoded serving SSID, empty for wired rows
	APName    string // URL-decoded name of the serving AP as the AC knows it
	FreqName  string // raw firmware label: "2.4GHz" / "5GHz"
	State     string // online / offline
	Type      string // wireless / wired
	Wireless  bool
	Online    bool
	RSSIDbm   int // negative dBm; 0 on rows that carry no rssi
	UpKbps    int // firmware down/up rate columns, KB/s scale, 0 when absent
	DownKbps  int
	UptimeSec int64 // derived from connect_date + connect_time
}

// Band reduces the firmware's frequency label to the console's short form.
func (h Host) Band() string {
	switch strings.ToLower(h.FreqName) {
	case "2.4ghz", "2.4g", "2g":
		return "2.4g"
	case "5ghz", "5g":
		return "5g"
	}
	return ""
}

// WlanService is one row of apmng_wserv.wlan_serv: an SSID template the AC
// pushes to its managed APs, bound to one or more radios by a bit mask.
type WlanService struct {
	ServID      string
	SSID        string // URL-decoded
	NetworkType int    // 1 = main network, 2 = guest network
	Enable      bool
	Encryption  string // firmware key flag, 0 = open
	Auth        string
	Cipher      string
	bindFreq    int
}

// Bind24 reports whether the template is bound to a 2.4 GHz radio.
func (s WlanService) Bind24() bool { return bind24(s.bindFreq) }

// Bind5 reports whether the template is bound to a 5 GHz radio.
func (s WlanService) Bind5() bool { return bind5(s.bindFreq) }

// bindMaskBits reproduces the firmware's default_bind_freq bit mask. Bit 0 and
// bit 1 are the two 2.4 GHz radios, bits 8 and 9 are the two 5 GHz radios, and
// 771 means "every radio".
func bind24(mask int) bool {
	if mask == 771 {
		return true
	}
	if mask <= 0 {
		return false
	}
	if mask%2 == 1 {
		return true
	}
	return (mask/2)%2 == 1
}

func bind5(mask int) bool {
	if mask == 771 {
		return true
	}
	if mask <= 0 {
		return false
	}
	if (mask/256)%2 == 1 {
		return true
	}
	return (mask/512)%2 == 1
}

// RfEntry is one row of apmng_rf.rf_entry: the radio profile an AP runs, which
// is where the operating channel and width come from.
type RfEntry struct {
	RfName          string // firmware label, the band hint: "2.4G1" / "5G1"
	RfID            string // stable hardware identifier when the firmware sends one
	APName          string // URL-decoded name of the AP this radio runs on
	Mode            string
	Bandwidth       string
	Channel         string // "0" or "auto" when the radio picks its own channel
	Power           string
	Antenna         string
	RfOnline        bool // rf_state
	MaxUsr          int
	RssiRestrictVal int
	RssiKickVal     int
	ChannelAuto     bool
}

// WidthMHz parses the firmware bandwidth column. The column is a mode code,
// not a width: the AC's own AP page builds its selector as 2=auto, 0=20MHz,
// 1=40MHz, 3=80MHz, 5=160MHz (doRelativity() in apmng_set.htm). An auto width
// yields 0 so the console shows no width instead of a fabricated one, and a
// firmware that already sends a plain width (>=20) is passed through.
func (r RfEntry) WidthMHz() int {
	switch strings.TrimSpace(r.Bandwidth) {
	case "0":
		return 20
	case "1":
		return 40
	case "3":
		return 80
	case "5":
		return 160
	}
	v, err := strconv.Atoi(strings.TrimSpace(r.Bandwidth))
	if err != nil || v < 20 {
		return 0
	}
	return v
}

// ChannelNum returns the operating channel, and whether the radio is set to
// pick one automatically. A radio that runs auto carries no channel.
func (r RfEntry) ChannelNum() (int, bool) {
	raw := strings.TrimSpace(r.Channel)
	if raw == "" {
		return 0, false
	}
	if v, err := strconv.Atoi(raw); err == nil {
		if v <= 0 {
			return 0, true
		}
		return v, false
	}
	if strings.EqualFold(raw, "auto") {
		return 0, true
	}
	return 0, false
}

// Band labels the radio from the identifier, the profile name and the mode
// columns. The firmware does not publish a band field on this table, so the
// label stays empty when none of the three carries one: a radio is never
// assigned to a band by guess.
func (r RfEntry) Band() string {
	for _, s := range []string{r.RfName, r.RfID, r.Mode} {
		l := strings.ToLower(s)
		switch {
		case strings.Contains(l, "5g"), strings.Contains(l, "5.8"), strings.Contains(l, "5.2"), strings.Contains(l, "rf5"):
			return "5g"
		case strings.Contains(l, "2.4"), strings.Contains(l, "2g"), strings.Contains(l, "rf24"), strings.Contains(l, "rf2"):
			return "2.4g"
		}
	}
	return ""
}

// APEntry is one row of apmng_set.ap_list: an AP the AC manages. The table
// carries configuration, not liveness, so no online flag is derived from it.
type APEntry struct {
	EntryID   string
	EntryName string // URL-decoded, matches the host_info ap_name values
	GroupID   string
	Username  string
}

// normalizeMAC returns the canonical colon-separated upper-case form, or ""
// when the input is not a MAC address at all.
func normalizeMAC(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.NewReplacer("-", ":", ".", ":", " ", "").Replace(s)
	if mac, err := net.ParseMAC(s); err == nil {
		return strings.ToUpper(mac.String())
	}
	return ""
}

// decodePercent unescapes the %2f / %3a escapes the firmware applies to every
// free-text column. It never turns "+" into a space, because these are plain
// percent escapes rather than form encoding.
func decodePercent(s string) string {
	if !strings.Contains(s, "%") {
		return strings.TrimSpace(s)
	}
	if out, err := url.PathUnescape(s); err == nil {
		return strings.TrimSpace(out)
	}
	return strings.TrimSpace(s)
}

// countValue reads the "count" block the firmware puts beside every table. It
// is advisory only: the row slice is authoritative, because a paged response
// keeps the total while shortening the slice.
func countValue(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var m map[string]flexValue
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0
	}
	for _, v := range m {
		return v.Int()
	}
	return 0
}
