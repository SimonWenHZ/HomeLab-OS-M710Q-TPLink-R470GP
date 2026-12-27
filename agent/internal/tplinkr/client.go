package tplinkr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Data-service error codes the AC answers with. The outer error_code reports
// the envelope (-40401 EUNAUTH means "this request carried no usable session"),
// while a rejected password shows up as -40407 and a locked console as -40404.
const (
	codeOK             = 0
	codeUnauth         = -40401 // no valid session, log in again
	codeSessionTimeout = -40403 // session expired, log in again
	codeSysLocked      = -40404 // console locked out after repeated failures
	codeClientFull     = -40406 // too many admin sessions
	codeAuthFailed     = -40407 // wrong password
)

// authBackoff is how long a rejected or locked login stops every further
// attempt. The firmware counts failed logins and answers a lockout with its own
// countdown; waiting longer than the penalty costs one poll cycle, while
// retrying early deepens the lock. Thirty minutes is the conservative floor
// used here — this client never trades a lockout for promptness.
const authBackoff = 30 * time.Minute

var (
	// ErrAuthBackoff reports that the AC rejected the credentials and the client
	// is intentionally idle until the lockout window passes.
	ErrAuthBackoff = errors.New("tplink r: credentials rejected, waiting out the console lockout")
	// ErrNotConfigured reports a missing AC address, username or password.
	ErrNotConfigured = errors.New("tplink r: address, username or password not configured")
)

// Options configures one AC data-service session.
type Options struct {
	Host     string        // AC address on the LAN (no scheme, no path)
	Username string        // web UI account, "admin" on a factory box
	Password string        // web UI password, clear text
	Timeout  time.Duration // per request, default 8s
}

// Client keeps one long-lived login session per AC. The session is reused for
// every table read and only renegotiated when the firmware says it expired;
// logging in is the one operation the box counts against a lockout.
type Client struct {
	host     string
	username string
	password string
	http     *http.Client

	mu           sync.Mutex // serializes session state and every request
	stok         string
	backoffUntil time.Time
	lastErr      error
}

// New builds a client. No network access happens until a Fetch call.
func New(opts Options) *Client {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		jar = nil
	}
	user := strings.TrimSpace(opts.Username)
	if user == "" {
		user = "admin"
	}
	return &Client{
		host:     strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(opts.Host, "http://"), "https://")),
		username: user,
		password: opts.Password,
		http: &http.Client{
			Timeout: timeout,
			Jar:     jar,
			Transport: &http.Transport{
				MaxIdleConnsPerHost: 2,
				IdleConnTimeout:     90 * time.Second,
				DisableCompression:  true,
			},
		},
	}
}

func (c *Client) url(path string) string {
	return "http://" + strings.TrimRight(c.host, "/") + path
}

// LastError reports the most recent failure so the console can say why a
// wireless panel is empty instead of silently showing nothing.
func (c *Client) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

// post sends one JSON body and returns the decoded top-level object.
func (c *Client) post(ctx context.Context, path string, payload any) (map[string]json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url(path), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tplink r: %s returned HTTP %d", path, resp.StatusCode)
	}
	out := make(map[string]json.RawMessage)
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("tplink r: %s returned non-JSON body: %w", path, err)
	}
	return out, nil
}

// errorCodeOf reads the envelope code, falling back to the code the firmware
// nests under "data" for login failures.
func errorCodeOf(obj map[string]json.RawMessage) int {
	if raw, ok := obj["error_code"]; ok {
		var v flexValue
		if err := json.Unmarshal(raw, &v); err == nil {
			return v.Int()
		}
	}
	if raw, ok := obj["data"]; ok {
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(raw, &inner); err == nil {
			if code, ok := inner["code"]; ok {
				var v flexValue
				if err := json.Unmarshal(code, &v); err == nil {
					return v.Int()
				}
			}
		}
	}
	return 0
}

// loginLocked negotiates a session and stores the stok token. Caller holds mu.
//
// A rejected password or a locked console is terminal for this process: the
// client backs off instead of trying again, because each failed attempt is what
// the lockout counts.
func (c *Client) loginLocked(ctx context.Context) error {
	obj, err := c.post(ctx, "/", map[string]any{
		"method": "do",
		"login": map[string]any{
			"username": c.username,
			"password": encodeLoginPassword(c.password),
		},
	})
	if err != nil {
		return err
	}
	switch code := errorCodeOf(obj); code {
	case codeOK:
	case codeAuthFailed:
		c.backoffAfterAuthFailure(ErrAuthBackoff)
		return ErrAuthBackoff
	case codeSysLocked:
		c.backoffAfterAuthFailure(ErrAuthBackoff)
		return ErrAuthBackoff
	case codeClientFull:
		return errors.New("tplink r: admin session limit reached, another console is logged in")
	default:
		return fmt.Errorf("tplink r: login rejected with error_code %d", code)
	}
	var stok string
	if raw, ok := obj["stok"]; ok {
		if err := json.Unmarshal(raw, &stok); err != nil {
			return fmt.Errorf("tplink r: login stok is not a string: %w", err)
		}
	}
	if stok == "" {
		return errors.New("tplink r: login succeeded without a stok token")
	}
	c.stok = stok
	return nil
}

func (c *Client) backoffAfterAuthFailure(cause error) {
	c.stok = ""
	c.backoffUntil = time.Now().Add(authBackoff)
	c.lastErr = cause
}

// request performs one data-service read, logging in when there is no session
// and once more if the firmware reports the session as gone. Caller holds mu.
func (c *Client) request(ctx context.Context, payload map[string]any) (map[string]json.RawMessage, error) {
	if c.stok == "" {
		if err := c.loginLocked(ctx); err != nil {
			return nil, err
		}
	}
	obj, err := c.post(ctx, "/stok="+c.stok+"/ds", payload)
	if err != nil {
		c.stok = ""
		return nil, err
	}
	switch code := errorCodeOf(obj); code {
	case codeOK:
		return obj, nil
	case codeUnauth, codeSessionTimeout:
		c.stok = ""
		if err := c.loginLocked(ctx); err != nil {
			return nil, err
		}
		obj, err = c.post(ctx, "/stok="+c.stok+"/ds", payload)
		if err != nil {
			c.stok = ""
			return nil, err
		}
		if code2 := errorCodeOf(obj); code2 != codeOK {
			return nil, fmt.Errorf("tplink r: request rejected with error_code %d after re-login", code2)
		}
		return obj, nil
	case codeSysLocked, codeAuthFailed:
		c.backoffAfterAuthFailure(ErrAuthBackoff)
		return nil, ErrAuthBackoff
	default:
		return nil, fmt.Errorf("tplink r: request rejected with error_code %d", code)
	}
}

// Snapshot is one collected pass over the tables the console needs.
type Snapshot struct {
	Hosts    []Host
	Services []WlanService
	Radios   []RfEntry
	APs      []APEntry
}

// FetchSnapshot reads the station table, the SSID templates and — best effort —
// the radio profiles and AP list.
//
// The station and service tables are requested together because that pair is
// the combination the firmware is known to answer in one call. The radio table
// and the AP list are separate requests: if either table name is refused on a
// given firmware build the station list still arrives, and the console shows an
// empty radio panel instead of losing the whole page.
func (c *Client) FetchSnapshot(ctx context.Context) (*Snapshot, error) {
	if c.host == "" || c.password == "" {
		return nil, ErrNotConfigured
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.backoffUntil) {
		return nil, ErrAuthBackoff
	}

	snap := &Snapshot{}
	hosts, err := c.readClientsLocked(ctx)
	if err != nil {
		c.lastErr = err
		return nil, err
	}
	snap.Hosts = hosts

	if services, err := c.readServicesLocked(ctx); err == nil {
		snap.Services = services
	}
	if radios, err := c.readRadiosLocked(ctx); err == nil {
		snap.Radios = radios
	}
	if aps, err := c.readAPsLocked(ctx); err == nil {
		snap.APs = aps
	}
	c.lastErr = nil
	return snap, nil
}

// pageFilter is the group filter every paged table read carries. The firmware
// answers -40209 (EINVARG) when a paged table is asked for without it.
func pageFilter() []map[string]any {
	return []map[string]any{{"group_id": "0"}}
}

// pagedTable builds the request body the web UI itself sends for a paged table:
// a page_size probe, the module block naming the table, its para window and the
// group filter, plus the profile block that reports row counts.
func pagedTable(module, table string, end int) map[string]any {
	return map[string]any{
		"method":        "get",
		"global_config": map[string]any{"name": "page_size"},
		module: map[string]any{
			"table":  table,
			"para":   map[string]any{"start": 0, "end": end},
			"filter": pageFilter(),
		},
		"profile": map[string]any{"table": module},
	}
}

// readClientsLocked reads the station table. This is the AC's authoritative
// wireless client list: every row names the serving AP, the band, the RSSI and
// the association time. Caller holds mu.
func (c *Client) readClientsLocked(ctx context.Context) ([]Host, error) {
	obj, err := c.request(ctx, pagedTable("apmng_client", "client_list", 200))
	if err != nil {
		return nil, err
	}
	return parseClients(obj), nil
}

// readServicesLocked reads the SSID templates. Best effort: without it the
// radio panel loses the SSID column but keeps channel and client counts.
func (c *Client) readServicesLocked(ctx context.Context) ([]WlanService, error) {
	obj, err := c.request(ctx, map[string]any{
		"method":      "get",
		"apmng_wserv": map[string]any{"name": "wlan_serv"},
	})
	if err != nil {
		return nil, err
	}
	return parseServices(obj), nil
}

// readRadiosLocked is best effort: a firmware that refuses apmng_rf costs the
// channel column, nothing else. Caller holds mu.
func (c *Client) readRadiosLocked(ctx context.Context) ([]RfEntry, error) {
	obj, err := c.request(ctx, map[string]any{
		"method":   "get",
		"apmng_rf": map[string]any{"name": "rf_entry"},
	})
	if err != nil {
		return nil, err
	}
	return parseRadios(obj), nil
}

// readAPsLocked is best effort, on the same terms as readRadiosLocked.
func (c *Client) readAPsLocked(ctx context.Context) ([]APEntry, error) {
	obj, err := c.request(ctx, pagedTable("apmng_set", "ap_list", 100))
	if err != nil {
		return nil, err
	}
	return parseAPs(obj), nil
}

// FetchHosts reads only the station table.
func (c *Client) FetchHosts(ctx context.Context) ([]Host, error) {
	if c.host == "" || c.password == "" {
		return nil, ErrNotConfigured
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.backoffUntil) {
		return nil, ErrAuthBackoff
	}
	hosts, err := c.readClientsLocked(ctx)
	if err != nil {
		c.lastErr = err
		return nil, err
	}
	c.lastErr = nil
	return hosts, nil
}

// parseClients maps apmng_client.client_list. Every row is an associated
// wireless station: the table does not carry wired hosts, so each row is marked
// wireless and online rather than inferred from a state column it does not have.
func parseClients(obj map[string]json.RawMessage) []Host {
	raw, ok := obj["apmng_client"]
	if !ok {
		return nil
	}
	var table struct {
		ClientList json.RawMessage `json:"client_list"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		return nil
	}
	rows := tableRows(table.ClientList)
	out := make([]Host, 0, len(rows))
	for _, row := range rows {
		h := Host{
			MAC:       normalizeMAC(field(row, "mac").String()),
			IP:        field(row, "ip").String(),
			SSID:      decodePercent(field(row, "ssid").String()),
			APName:    decodePercent(field(row, "ap_name").String()),
			FreqName:  field(row, "freq_name").String(),
			State:     "online",
			Type:      "wireless",
			Wireless:  true,
			Online:    true,
			RSSIDbm:   field(row, "rssi").Int(),
			UptimeSec: uptimeFrom(field(row, "connect_date").String(), field(row, "connect_time").String()),
		}
		if h.MAC == "" {
			continue
		}
		out = append(out, h)
	}
	return out
}

// parseServices maps the SSID templates.
func parseServices(obj map[string]json.RawMessage) []WlanService {
	raw, ok := obj["apmng_wserv"]
	if !ok {
		return nil
	}
	var table struct {
		WlanServ json.RawMessage `json:"wlan_serv"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		return nil
	}
	rows := tableRows(table.WlanServ)
	out := make([]WlanService, 0, len(rows))
	for _, row := range rows {
		s := WlanService{
			ServID:      field(row, "serv_id").String(),
			SSID:        decodePercent(field(row, "ssid").String()),
			NetworkType: field(row, "network_type").Int(),
			Enable:      field(row, "enable").Bool(),
			Encryption:  field(row, "encryption").String(),
			Auth:        field(row, "auth").String(),
			Cipher:      field(row, "cipher").String(),
			bindFreq:    field(row, "default_bind_freq").Int(),
		}
		out = append(out, s)
	}
	return out
}

// parseRadios maps the radio profiles.
func parseRadios(obj map[string]json.RawMessage) []RfEntry {
	raw, ok := obj["apmng_rf"]
	if !ok {
		return nil
	}
	var table struct {
		RfEntry json.RawMessage `json:"rf_entry"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		return nil
	}
	rows := tableRows(table.RfEntry)
	out := make([]RfEntry, 0, len(rows))
	for _, row := range rows {
		r := RfEntry{
			RfName:          field(row, "rf_name").String(),
			RfID:            field(row, "rf_id").String(),
			APName:          decodePercent(field(row, "ap_name").String()),
			Mode:            field(row, "mode").String(),
			Bandwidth:       field(row, "bandwidth").String(),
			Channel:         field(row, "channel").String(),
			Power:           field(row, "power").String(),
			Antenna:         field(row, "antenna").String(),
			RfOnline:        field(row, "rf_state").Bool(),
			MaxUsr:          field(row, "max_usr").Int(),
			RssiRestrictVal: field(row, "rssi_restrict_val").Int(),
			RssiKickVal:     field(row, "rssi_kick_val").Int(),
		}
		_, r.ChannelAuto = r.ChannelNum()
		out = append(out, r)
	}
	return out
}

// parseAPs maps the managed-AP list.
func parseAPs(obj map[string]json.RawMessage) []APEntry {
	raw, ok := obj["apmng_set"]
	if !ok {
		return nil
	}
	var table struct {
		APList json.RawMessage `json:"ap_list"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		return nil
	}
	rows := tableRows(table.APList)
	out := make([]APEntry, 0, len(rows))
	for _, row := range rows {
		a := APEntry{
			EntryID:   field(row, "entry_id").String(),
			EntryName: decodePercent(field(row, "entry_name").String()),
			GroupID:   field(row, "group_id").String(),
			Username:  field(row, "username").String(),
		}
		out = append(out, a)
	}
	return out
}

// uptimeFrom turns the firmware's split connect date/time columns into seconds.
// The AC reports them percent-escaped ("2026%2f01%2f13", "15%3a57%3a41") and in
// local time. An unparsable or future stamp yields 0 rather than a guess.
func uptimeFrom(date, clock string) int64 {
	d := decodePercent(date)
	t := decodePercent(clock)
	if d == "" || t == "" {
		return 0
	}
	stamp, err := time.ParseInLocation("2006/01/02 15:04:05", d+" "+t, cstZone)
	if err != nil {
		return 0
	}
	delta := time.Since(stamp)
	if delta <= 0 {
		return 0
	}
	return int64(delta.Seconds())
}

// cstZone is the wall clock the firmware stamps its tables with.
var cstZone = time.FixedZone("CST", 8*3600)

// channelToFreqMHz maps a channel number to its centre frequency in MHz, which
// is what the radio panel prints beside the channel. Unknown channels yield 0.
func channelToFreqMHz(ch int) int {
	switch {
	case ch >= 1 && ch <= 13:
		return 2407 + ch*5
	case ch == 14:
		return 2484
	case ch == 32:
		return 4960
	case ch >= 36 && ch <= 64:
		return 5000 + ch*5
	case ch >= 100 && ch <= 144:
		return 5000 + ch*5
	case ch >= 149 && ch <= 177:
		return 5000 + ch*5
	default:
		return 0
	}
}

// atoiOr keeps callers free of strconv noise when a column is optional.
func atoiOr(s string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return v
	}
	return fallback
}
