package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"homelab-agent/internal/config"
	"homelab-agent/internal/tplinkr"
)

// tplinkrProvider selects the R-series all-in-one AC: the enterprise firmware
// that publishes host_management / apmng_wserv / apmng_rf over its data service,
// rather than the consumer EasyMesh page internal/tplinkap drives.
const tplinkrProvider = "tplinkr"

// tplinkrFetchBudget bounds one AC pass. The box is a router first, so a slow
// reply is abandoned instead of piling polls on top of it.
const tplinkrFetchBudget = 12 * time.Second

// webUIProvider resolves which web UI a site's wireless data comes from. An
// empty result means the OpenWrt SSH/iwinfo path.
func webUIProvider(site *config.SiteConfig) string {
	if site == nil {
		return ""
	}
	ap, ok := site.PrimaryAP()
	if !ok {
		return ""
	}
	provider := site.APProvider(ap)
	switch provider {
	case tplinkProvider, tplinkrProvider:
		if ap.IP == "" && ap.SSHHost == "" {
			return ""
		}
		if site.APHTTPPassword(ap) == "" {
			return ""
		}
		return provider
	}
	return ""
}

// tplinkrClient returns the long-lived session for one AC. The session is cached
// so the AC sees one login instead of one per poll: logins are what its
// lockout counter counts.
func tplinkrClient(a *Agent, site *config.SiteConfig, ap config.APNode) *tplinkr.Client {
	host := ap.IP
	if host == "" {
		host = ap.SSHHost
	}
	password := site.APHTTPPassword(ap)
	username := site.APHTTPUsername(ap)
	key := "r|" + strings.ToLower(ap.ID) + "|" + host + "|" + username + "|" + password
	a.wireless.tplinkMu.Lock()
	defer a.wireless.tplinkMu.Unlock()
	if c, ok := a.wireless.tplinkRClients[key]; ok {
		return c
	}
	c := tplinkr.New(tplinkr.Options{Host: host, Username: username, Password: password})
	if a.wireless.tplinkRClients == nil {
		a.wireless.tplinkRClients = make(map[string]*tplinkr.Client, 1)
	}
	a.wireless.tplinkRClients[key] = c
	return c
}

// fetchTPLinkRSnapshot reads one AC pass, reusing a short-lived snapshot so the
// station poll and the radio poll do not each open their own request.
func tplinkrSnapshot(a *Agent, ctx context.Context, site *config.SiteConfig, ap config.APNode) (*tplinkr.Snapshot, bool) {
	if site.APHTTPPassword(ap) == "" || (ap.IP == "" && ap.SSHHost == "") {
		return nil, false
	}
	client := tplinkrClient(a, site, ap)
	if client == nil {
		return nil, false
	}
	callCtx, cancel := context.WithTimeout(ctx, tplinkrFetchBudget)
	defer cancel()
	snap, err := client.FetchSnapshot(callCtx)
	if err != nil || snap == nil {
		return nil, false
	}
	return snap, true
}

// fetchTPLinkRHosts maps the AC's station table onto the console's client
// enrichment struct. Only wireless rows are carried over: the AC also lists
// every wired host on the LAN, and those already come from the gateway's own
// tables, where they are not forced into a wireless band.
func tplinkrHostsFor(a *Agent, ctx context.Context, ap config.APNode) (map[string]apClientInfo, bool) {
	res := make(map[string]apClientInfo)
	site := a.siteConfig()
	snap, ok := tplinkrSnapshot(a, ctx, site, ap)
	if !ok {
		return res, false
	}
	for _, h := range snap.Hosts {
		if !h.Wireless || h.MAC == "" {
			continue
		}
		res[h.MAC] = tplinkrHostToClient(site, ap, h)
	}
	return res, len(res) > 0
}

// tplinkrHostToClient converts one AC station row. Rates and link speed stay at
// zero: the firmware's up_speed/down_speed columns are a coarse KB/s figure with
// no documented sample window, and the console must not present them as a
// measured link rate.
func tplinkrHostToClient(site *config.SiteConfig, primary config.APNode, h tplinkr.Host) apClientInfo {
	info := apClientInfo{
		Hostname:   h.Hostname,
		Online:     h.Online,
		UptimeSec:  h.UptimeSec,
		Band:       h.Band(),
		SSID:       h.SSID,
		SignalDbm:  h.RSSIDbm,
		UplinkNode: tplinkrUplinkID(site, primary, h.APName),
	}
	return info
}

// tplinkrUplinkID maps the AC's AP name onto a console AP node id. An AP the
// site config does not name is kept as the AC spelled it, so the row still says
// where the station is, instead of being filed under the wrong node.
func tplinkrUplinkID(site *config.SiteConfig, primary config.APNode, apName string) string {
	name := strings.TrimSpace(apName)
	if name != "" && site != nil {
		for _, ap := range site.APNodes {
			if strings.EqualFold(strings.TrimSpace(ap.Name), name) && ap.ID != "" {
				return ap.ID
			}
		}
		return name
	}
	if primary.ID != "" {
		return primary.ID
	}
	return "ac"
}

// fetchTPLinkRRadios builds the radio panel from the AC's radio profiles. One
// row per profile, labelled with the AC's own band reading; a profile whose
// band cannot be read from the firmware columns is skipped rather than filed
// under a guess.
func tplinkrRadiosFor(a *Agent, ctx context.Context, site *config.SiteConfig) ([]RadioTelemetry, bool) {
	ap, ok := site.PrimaryAP()
	if !ok {
		return nil, false
	}
	snap, ok := tplinkrSnapshot(a, ctx, site, ap)
	if !ok || len(snap.Radios) == 0 {
		return nil, false
	}
	acLabel := tplinkrNodeLabel(ap)
	counts := tplinkrBandClients(snap.Hosts)

	var out []RadioTelemetry
	for _, rf := range snap.Radios {
		band := rf.Band()
		if band == "" {
			continue
		}
		// The AC lists one radio per AP, each row naming the AP it runs on, so
		// the interface column carries the AP name rather than repeating the
		// controller's for every row.
		label := acLabel
		radioClients := counts[band]
		if name := strings.TrimSpace(rf.APName); name != "" {
			label = tplinkrUplinkID(site, ap, name)
			radioClients = tplinkrBandRadioClients(snap.Hosts, name, band)
		}
		channel, auto := rf.ChannelNum()
		radio := RadioTelemetry{
			Iface:        label,
			SSID:         tplinkrRadioSSID(snap, band),
			Band:         tplinkrBandLabel(band),
			Channel:      channel,
			WidthMHz:     rf.WidthMHz(),
			ChannelAuto:  auto,
			ClientsCount: radioClients,
			// No sweep runs on this box: the AC is a controller, not a
			// scanner. NeighborsScanned stays false so the panel reports the
			// air as unmeasured rather than clean.
		}
		if channel > 0 {
			if mhz := tplinkrChannelToFreqMHz(channel); mhz > 0 {
				radio.FreqGHz = fmt.Sprintf("%.3f", float64(mhz)/1000)
			}
		}
		out = append(out, radio)
	}
	if len(out) == 0 {
		return nil, false
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Band < out[j].Band })
	return out, true
}

// tplinkrBandRadioClients counts the online stations one AP serves on one band.
// The AC names the serving AP on every station row, so a radio row can report
// its own load instead of the whole site's.
func tplinkrBandRadioClients(hosts []tplinkr.Host, apName, band string) int {
	want := strings.TrimSpace(apName)
	n := 0
	for _, h := range hosts {
		if !h.Wireless || !h.Online || h.Band() != band {
			continue
		}
		if want != "" && !strings.EqualFold(strings.TrimSpace(h.APName), want) {
			continue
		}
		n++
	}
	return n
}

// tplinkrBandClients counts online wireless stations per band, which is what
// the radio rows report as ClientsCount.
func tplinkrBandClients(hosts []tplinkr.Host) map[string]int {
	counts := make(map[string]int, 2)
	for _, h := range hosts {
		if !h.Wireless || !h.Online {
			continue
		}
		if band := h.Band(); band != "" {
			counts[band]++
		}
	}
	return counts
}

// tplinkrRadioSSID names the SSID a band is serving. The preferred source is the
// AC's SSID template table; when that table is not readable on this firmware the
// name is taken from the station table instead, where every associated client
// reports the SSID it joined, and the most frequent one on the band is used. An
// empty result means no client on that band reported a name, and the column
// stays empty rather than borrowing the other band's.
func tplinkrRadioSSID(snap *tplinkr.Snapshot, band string) string {
	if snap == nil {
		return ""
	}
	if ssid := tplinkrServiceSSID(snap.Services, band); ssid != "" {
		return ssid
	}
	counts := make(map[string]int, 4)
	for _, h := range snap.Hosts {
		if !h.Wireless || !h.Online || h.Band() != band || h.SSID == "" {
			continue
		}
		counts[h.SSID]++
	}
	best, bestN := "", 0
	for ssid, n := range counts {
		if n > bestN || (n == bestN && ssid < best) {
			best, bestN = ssid, n
		}
	}
	return best
}

// tplinkrServiceSSID picks the enabled main-network SSID bound to a band. A
// band whose templates are all guest or all disabled has no main SSID, and the
// column stays empty instead of borrowing another band's name.
func tplinkrServiceSSID(services []tplinkr.WlanService, band string) string {
	for _, s := range services {
		if s.NetworkType != 1 || !s.Enable || s.SSID == "" {
			continue
		}
		switch band {
		case "2.4g":
			if s.Bind24() {
				return s.SSID
			}
		case "5g":
			if s.Bind5() {
				return s.SSID
			}
		}
	}
	return ""
}

// tplinkrBandLabel is the human label the radio table prints.
func tplinkrBandLabel(band string) string {
	switch band {
	case "2.4g":
		return "2.4 GHz"
	case "5g":
		return "5 GHz"
	}
	return band
}

// tplinkrChannelToFreqMHz is the local copy of the channel-to-frequency table,
// kept in this package so the bridge does not depend on the SSH collector.
func tplinkrChannelToFreqMHz(ch int) int {
	switch {
	case ch >= 1 && ch <= 13:
		return 2407 + ch*5
	case ch == 14:
		return 2484
	case ch >= 36 && ch <= 177:
		return 5000 + ch*5
	}
	return 0
}

// tplinkrNodeLabel names the AC in the radio table.
func tplinkrNodeLabel(node config.APNode) string {
	if name := strings.TrimSpace(node.Name); name != "" {
		return name
	}
	if id := strings.TrimSpace(node.ID); id != "" {
		return id
	}
	return node.IP
}
