package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"homelab-agent/internal/config"
)

func geoServer(t *testing.T, body string) *http.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	// Point the fixed endpoint at the test server for this call only.
	old := homeGeoEndpoint
	homeGeoEndpoint = srv.URL
	t.Cleanup(func() { homeGeoEndpoint = old })
	return srv.Client()
}

func TestFetchEgressGeoAcceptsMainlandEgress(t *testing.T) {
	client := geoServer(t, `{"success":true,"ip":"198.51.100.7","country_code":"CN","region":"Guangdong","city":"Guangzhou","latitude":23.13,"longitude":113.26}`)
	got, err := fetchEgressGeo(context.Background(), client)
	if err != nil {
		t.Fatalf("fetchEgressGeo = %v", err)
	}
	if got.City != "Guangzhou" || got.Lat != 23.13 || got.Lon != 113.26 {
		t.Fatalf("decoded %+v", got)
	}
	if !got.usable() {
		t.Fatal("result should be usable")
	}
}

func TestFetchEgressGeoRejectsProxyExit(t *testing.T) {
	client := geoServer(t, `{"success":true,"ip":"203.0.113.9","country_code":"SG","region":"Singapore","city":"Singapore","latitude":1.29,"longitude":103.85}`)
	if _, err := fetchEgressGeo(context.Background(), client); err == nil {
		t.Fatal("a non-CN exit must be rejected, otherwise the marker jumps abroad")
	}
}

func TestFetchEgressGeoRejectsBadCoordinates(t *testing.T) {
	client := geoServer(t, `{"success":true,"country_code":"CN","region":"X","city":"Y","latitude":0,"longitude":0}`)
	if _, err := fetchEgressGeo(context.Background(), client); err == nil {
		t.Fatal("0,0 is the unset value and must be rejected")
	}
}

func TestFetchEgressGeoSurfacesFailure(t *testing.T) {
	client := geoServer(t, `{"success":false}`)
	if _, err := fetchEgressGeo(context.Background(), client); err == nil {
		t.Fatal("success:false must be an error")
	}
}

func failingProbe(context.Context) (egressGeo, error) { return egressGeo{}, errors.New("offline") }

func TestResolveHomeGeoPrefersLiveLookup(t *testing.T) {
	dir := t.TempDir()
	site := &config.SiteConfig{HomeGeo: &config.GeoPoint{Lat: 30, Lon: 120}}
	probe := func(context.Context) (egressGeo, error) {
		return egressGeo{Country: "CN", Region: "Guangdong", City: "Guangzhou", Lat: 23.13, Lon: 113.26, UpdatedAt: time.Now().Unix()}, nil
	}
	point, source, _ := resolveHomeGeo(context.Background(), dir, site, probe)
	if source != "wan" || point.Lat != 23.13 || point.Lon != 113.26 {
		t.Fatalf("got %+v from %q, want the live lookup to win", point, source)
	}
	if _, err := os.Stat(filepath.Join(dir, homeGeoCacheFile)); err != nil {
		t.Fatalf("cache not written: %v", err)
	}
}

func TestResolveHomeGeoFallsBackToPinnedPoint(t *testing.T) {
	dir := t.TempDir()
	site := &config.SiteConfig{HomeGeo: &config.GeoPoint{Lat: 23.13, Lon: 113.26}}
	point, source, _ := resolveHomeGeo(context.Background(), dir, site, failingProbe)
	if source != "config" || point.Lat != 23.13 {
		t.Fatalf("got %+v from %q, want the pinned point", point, source)
	}
}

func TestResolveHomeGeoUsesFreshCacheBeforeProbing(t *testing.T) {
	dir := t.TempDir()
	entry := egressGeo{Country: "CN", Region: "Guangdong", City: "Guangzhou", Lat: 23.2, Lon: 113.3, UpdatedAt: time.Now().Unix()}
	data, _ := json.Marshal(entry)
	if err := os.WriteFile(filepath.Join(dir, homeGeoCacheFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	probed := false
	probe := func(context.Context) (egressGeo, error) {
		probed = true
		return egressGeo{}, errors.New("should not run")
	}
	point, source, _ := resolveHomeGeo(context.Background(), dir, nil, probe)
	if probed {
		t.Fatal("a fresh cache must not trigger a lookup")
	}
	if source != "wan" || point.Lat != 23.2 {
		t.Fatalf("got %+v from %q", point, source)
	}
}

func TestResolveHomeGeoKeepsStaleCacheWhenProbeFails(t *testing.T) {
	dir := t.TempDir()
	entry := egressGeo{Country: "CN", Region: "Guangdong", City: "Guangzhou", Lat: 23.3, Lon: 113.4, UpdatedAt: time.Now().Add(-48 * time.Hour).Unix()}
	data, _ := json.Marshal(entry)
	if err := os.WriteFile(filepath.Join(dir, homeGeoCacheFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	point, source, _ := resolveHomeGeo(context.Background(), dir, &config.SiteConfig{HomeGeo: &config.GeoPoint{Lat: 30, Lon: 120}}, failingProbe)
	if source != "wan" || point.Lat != 23.3 {
		t.Fatalf("got %+v from %q, want the stale cache", point, source)
	}
}

func TestResolveHomeGeoWithoutAnySource(t *testing.T) {
	point, source, _ := resolveHomeGeo(context.Background(), t.TempDir(), nil, failingProbe)
	if source != "" || point.Lat != 0 || point.Lon != 0 {
		t.Fatalf("got %+v from %q, want an empty answer", point, source)
	}
}

func TestResolveHomeGeoIgnoresInvalidPinnedPoint(t *testing.T) {
	site := &config.SiteConfig{HomeGeo: &config.GeoPoint{Lat: 120, Lon: 240}}
	_, source, _ := resolveHomeGeo(context.Background(), t.TempDir(), site, failingProbe)
	if source != "" {
		t.Fatalf("source = %q, want empty for an out-of-range point", source)
	}
}

func TestHomeGeoPointValidation(t *testing.T) {
	cases := []struct {
		point config.GeoPoint
		want  bool
	}{
		{config.GeoPoint{Lat: 23.13, Lon: 113.26}, true},
		{config.GeoPoint{Lat: -33.9, Lon: 151.2}, true},
		{config.GeoPoint{}, false},
		{config.GeoPoint{Lat: 91, Lon: 0}, false},
		{config.GeoPoint{Lat: 0, Lon: 181}, false},
	}
	for _, c := range cases {
		p := c.point
		if got := p.Valid(); got != c.want {
			t.Errorf("%+v.Valid() = %v, want %v", c.point, got, c.want)
		}
	}
}
