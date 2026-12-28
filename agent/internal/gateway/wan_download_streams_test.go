package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"homelab-agent/internal/config"
)

// A domestic mirror caps one connection, so the run has to open several at
// once. This server answers ranges forever and records how many streams were
// live together; the measured rate must reflect their combined throughput.
func TestMeasureWANDownloadOpensParallelStreams(t *testing.T) {
	const perStreamBytesPerSec = 4 << 20 // 4 MiB/s per connection
	const imageSize = int64(4 << 30)

	var live, peak atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := live.Add(1)
		defer live.Add(-1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		start := int64(0)
		if rng := r.Header.Get("Range"); rng != "" {
			if spec, ok := strings.CutPrefix(rng, "bytes="); ok {
				if head, _, found := strings.Cut(spec, "-"); found {
					start, _ = strconv.ParseInt(head, 10, 64)
				}
			}
		}
		w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(imageSize-1, 10)+"/"+strconv.FormatInt(imageSize, 10))
		w.Header().Set("Content-Length", strconv.FormatInt(imageSize-start, 10))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusPartialContent)
		if r.Method == http.MethodHead || strings.HasPrefix(r.Header.Get("Range"), "bytes=0-0") {
			return
		}
		buf := make([]byte, 64<<10)
		for {
			select {
			case <-r.Context().Done():
				return
			default:
			}
			if _, err := w.Write(buf); err != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			// Throttle to the per-connection rate so five streams must be live
			// at once to reach 20 MiB/s.
			time.Sleep(time.Duration(float64(len(buf)) / float64(perStreamBytesPerSec) * float64(time.Second)))
		}
	}))
	defer server.Close()

	site := config.SpeedTestConfig{DownloadSources: []config.SpeedTestSource{{Name: "local", URL: server.URL + "/ubuntu-releases/24.04/test.iso", UserAgent: "test"}}}
	var sink strings.Builder
	res, err := MeasureWANDownload(context.Background(), site, &TrafficMeter{}, json.NewEncoder(&sink))
	if err != nil {
		t.Fatalf("measure: %v (events: %s)", err, sink.String())
	}
	if got := peak.Load(); got < int32(wanDownloadStreams) {
		t.Fatalf("only %d streams were live together, want at least %d", got, wanDownloadStreams)
	}
	one := perStreamBytesPerSec * 8 / 1e6
	want := one * float64(wanDownloadStreams)
	if res.Mbps < one*2 || res.Mbps > want*1.35 {
		t.Fatalf("measured %.1f Mbps, want it to sum several streams (one stream = %.1f, %d streams = %.1f)", res.Mbps, one, wanDownloadStreams, want)
	}
}

func TestStreamOffsetSplitsTheImage(t *testing.T) {
	size := int64(2 << 30) // 2 GiB
	base := size * wanDownloadStartPC / 100
	seen := map[int64]bool{}
	for i := 0; i < wanDownloadStreams; i++ {
		off := streamOffset(base, size, i)
		if off < base || off >= size {
			t.Fatalf("stream %d offset %d outside [%d,%d)", i, off, base, size)
		}
		if seen[off] {
			t.Fatalf("stream %d reuses offset %d", i, off)
		}
		seen[off] = true
	}
	// A mirror that ignores Range reports no size: every stream starts at zero.
	if off := streamOffset(0, 0, 3); off != 0 {
		t.Fatalf("unknown size offset = %d, want 0", off)
	}
	// A tiny image cannot be split without a stream finishing early.
	if off := streamOffset(0, 8<<20, 2); off != 0 {
		t.Fatalf("small image offset = %d, want 0", off)
	}
}

// One mirror caps its own share, so the run has to spread the stream budget over
// every reachable mirror and count them together. Each stub below serves two
// mirrors at the same throttled per-connection rate; the total must exceed what a
// single mirror could carry on its own.
func TestMeasureWANDownloadSpreadsOverMirrors(t *testing.T) {
	const perStreamBytesPerSec = 4 << 20
	const imageSize = int64(4 << 30)

	newMirror := func(streamp *atomic.Int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			streamp.Add(1)
			defer streamp.Add(-1)
			start := int64(0)
			if spec, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
				if head, _, found := strings.Cut(spec, "-"); found {
					start, _ = strconv.ParseInt(head, 10, 64)
				}
			}
			w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(imageSize-1, 10)+"/"+strconv.FormatInt(imageSize, 10))
			w.Header().Set("Content-Length", strconv.FormatInt(imageSize-start, 10))
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusPartialContent)
			if strings.HasPrefix(r.Header.Get("Range"), "bytes=0-0") {
				return
			}
			buf := make([]byte, 64<<10)
			for {
				select {
				case <-r.Context().Done():
					return
				default:
				}
				if _, err := w.Write(buf); err != nil {
					return
				}
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				time.Sleep(time.Duration(float64(len(buf)) / float64(perStreamBytesPerSec) * float64(time.Second)))
			}
		}))
	}

	var aLive, bLive, aPeak, bPeak atomic.Int32
	serverA := newMirror(&aLive)
	serverB := newMirror(&bLive)
	defer serverA.Close()
	defer serverB.Close()

	site := config.SpeedTestConfig{DownloadSources: []config.SpeedTestSource{
		{Name: "mirror-a", URL: serverA.URL + "/ubuntu-releases/24.04/test.iso", UserAgent: "test"},
		{Name: "mirror-b", URL: serverB.URL + "/ubuntu-releases/24.04/test.iso", UserAgent: "test"},
	}}
	var sink strings.Builder
	res, err := MeasureWANDownload(context.Background(), site, &TrafficMeter{}, json.NewEncoder(&sink))
	if err != nil {
		t.Fatalf("measure: %v (events: %s)", err, sink.String())
	}
	aPeak.Store(aLive.Load())
	bPeak.Store(bLive.Load())
	if got := peakLive(&aLive, &bLive); got < 2 {
		t.Fatalf("mirror-b never carried a stream, spread failed")
	}
	one := perStreamBytesPerSec * 8 / 1e6
	if res.Mbps < one*4 {
		t.Fatalf("measured %.1f Mbps, want several streams summed over both mirrors (one stream = %.1f)", res.Mbps, one)
	}
	if !strings.Contains(res.Source, "mirror-a") || !strings.Contains(res.Source, "mirror-b") {
		t.Fatalf("label %q lost one of the mirrors", res.Source)
	}
}

func peakLive(live ...*atomic.Int32) int32 {
	var max int32
	for _, v := range live {
		if n := v.Load(); n > max {
			max = n
		}
	}
	return max
}

// Mirrors are ranked by a short sample before the run: which one is fastest
// depends on the carrier the panel sits behind, so a mirror that is slow here
// must not keep taking a quarter of the streams.
func TestMeasureWANDownloadKeepsFastestMirrors(t *testing.T) {
	const imageSize = int64(4 << 30)

	newMirror := func(rate int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := int64(0)
			if spec, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
				if head, _, found := strings.Cut(spec, "-"); found {
					start, _ = strconv.ParseInt(head, 10, 64)
				}
			}
			w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(imageSize-1, 10)+"/"+strconv.FormatInt(imageSize, 10))
			w.Header().Set("Content-Length", strconv.FormatInt(imageSize-start, 10))
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusPartialContent)
			if strings.HasPrefix(r.Header.Get("Range"), "bytes=0-0") {
				return
			}
			buf := make([]byte, 64<<10)
			for {
				select {
				case <-r.Context().Done():
					return
				default:
				}
				if _, err := w.Write(buf); err != nil {
					return
				}
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				time.Sleep(time.Duration(float64(len(buf)) / float64(rate<<20) * float64(time.Second)))
			}
		}))
	}

	rates := []int{8, 6, 4, 2, 1}
	names := []string{"fast", "second", "third", "fourth", "slowest"}
	sources := make([]config.SpeedTestSource, 0, len(rates))
	for i, rate := range rates {
		server := newMirror(rate)
		defer server.Close()
		sources = append(sources, config.SpeedTestSource{Name: names[i], URL: server.URL + "/ubuntu-releases/24.04/test.iso", UserAgent: "test"})
	}

	var sink strings.Builder
	res, err := MeasureWANDownload(context.Background(), config.SpeedTestConfig{DownloadSources: sources}, &TrafficMeter{}, json.NewEncoder(&sink))
	if err != nil {
		t.Fatalf("measure: %v (events: %s)", err, sink.String())
	}
	if strings.Contains(res.Source, "slowest") {
		t.Fatalf("label %q kept the slowest mirror past the cap of %d", res.Source, wanDownloadMaxSources)
	}
	for _, want := range []string{"fast", "second", "third", "fourth"} {
		if !strings.Contains(res.Source, want) {
			t.Fatalf("label %q dropped %q", res.Source, want)
		}
	}
}
