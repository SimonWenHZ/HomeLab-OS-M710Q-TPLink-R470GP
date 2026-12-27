package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"homelab-agent/internal/config"
	"homelab-agent/internal/sysx"
)

// The map marker for this installation sits where the line actually leaves the
// carrier, not where the WAN interface' address says. Chinese consumer lines
// hand the router a 100.64/10 CGNAT address, so the only usable coordinate
// comes from asking a public service what address it sees.
const (
	homeGeoCacheFile = "home-geo.json"
	homeGeoTTL       = 6 * time.Hour
)

// homeGeoEndpoint is a var so tests can point it at a local server.
var homeGeoEndpoint = "https://ipwho.is/"

// egressGeo is the cached answer for the current egress address.
type egressGeo struct {
	IP        string  `json:"ip"`
	Country   string  `json:"country"`
	Region    string  `json:"region"`
	City      string  `json:"city"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	UpdatedAt int64   `json:"updatedAt"`
}

func (g egressGeo) usable() bool {
	return g.Country == "CN" && g.Region != "" && config.GeoPoint{Lat: g.Lat, Lon: g.Lon}.Valid()
}

// fetchEgressGeo asks a public service for the address this host leaves from
// and its coordinates. Anything outside mainland China is rejected: that is the
// signature of the request being tunnelled through a proxy exit.
func fetchEgressGeo(ctx context.Context, client *http.Client) (egressGeo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, homeGeoEndpoint, nil)
	if err != nil {
		return egressGeo{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return egressGeo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return egressGeo{}, fmt.Errorf("geo lookup http %d", resp.StatusCode)
	}
	var raw struct {
		Success     bool    `json:"success"`
		IP          string  `json:"ip"`
		CountryCode string  `json:"country_code"`
		Region      string  `json:"region"`
		City        string  `json:"city"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&raw); err != nil {
		return egressGeo{}, err
	}
	if !raw.Success {
		return egressGeo{}, fmt.Errorf("geo lookup reported failure")
	}
	got := egressGeo{
		IP:      raw.IP,
		Country: raw.CountryCode,
		Region:  raw.Region,
		City:    raw.City,
		Lat:     raw.Latitude,
		Lon:     raw.Longitude,
	}
	if !got.usable() {
		return egressGeo{}, fmt.Errorf("egress geo rejected: country=%q region=%q lat=%.4f lon=%.4f", got.Country, got.Region, got.Lat, got.Lon)
	}
	got.UpdatedAt = time.Now().Unix()
	return got, nil
}

func readHomeGeoCache(path string) (egressGeo, bool) {
	if path == "" {
		return egressGeo{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return egressGeo{}, false
	}
	var got egressGeo
	if json.Unmarshal(data, &got) != nil || !got.usable() {
		return egressGeo{}, false
	}
	return got, true
}

// resolveHomeGeo returns the map marker and where it came from. The live egress
// lookup wins; site.json only steps in when no usable answer exists, so a
// pinned point never shadows a working lookup (the order the operator asked
// for).
func resolveHomeGeo(ctx context.Context, dir string, site *config.SiteConfig, probe func(context.Context) (egressGeo, error)) (config.GeoPoint, string, egressGeo) {
	cachePath := ""
	if dir != "" {
		cachePath = filepath.Join(dir, homeGeoCacheFile)
	}
	cached, haveCache := readHomeGeoCache(cachePath)
	if haveCache && time.Since(time.Unix(cached.UpdatedAt, 0)) < homeGeoTTL {
		return config.GeoPoint{Lat: cached.Lat, Lon: cached.Lon}, "wan", cached
	}
	if probe != nil {
		if got, err := probe(ctx); err == nil && got.usable() {
			if cachePath != "" {
				if data, err := json.Marshal(got); err == nil {
					_ = sysx.Replace(cachePath, data, 0o600, false)
				}
			}
			return config.GeoPoint{Lat: got.Lat, Lon: got.Lon}, "wan", got
		}
	}
	if haveCache {
		return config.GeoPoint{Lat: cached.Lat, Lon: cached.Lon}, "wan", cached
	}
	if site != nil && site.HomeGeo != nil && site.HomeGeo.Valid() {
		return config.GeoPoint{Lat: site.HomeGeo.Lat, Lon: site.HomeGeo.Lon}, "config", egressGeo{}
	}
	return config.GeoPoint{}, "", egressGeo{}
}

// homeGeo answers for the panel: a coordinate plus its provenance, so the
// marker can be placed and explained.
func (a *Agent) homeGeo(ctx context.Context) (config.GeoPoint, string, egressGeo) {
	return resolveHomeGeo(ctx, activeDataDir(), a.siteConfig(), func(ctx context.Context) (egressGeo, error) {
		return fetchEgressGeo(ctx, nil)
	})
}
