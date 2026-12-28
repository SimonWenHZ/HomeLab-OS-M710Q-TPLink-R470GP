package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"homelab-agent/internal/config"
	"homelab-agent/internal/model"
	"homelab-agent/internal/sysx"
)

// Downstream is measured against public mirror images instead of speedtest.net:
// the mirrors are reached directly on a domestic line, while most speedtest.net
// sponsors throttle a single stream or sit behind a proxy hop.
//
// One TCP stream against a domestic mirror tops out well below a gigabit line,
// so the run pulls several parallel range streams of the same image and counts
// only their combined bytes. That is what a real multi-connection client does,
// and it keeps the figure honest without pretending the mirror is a speedtest
// server. The reported number is still a lower bound of the line.
const (
	wanDownloadWarmup  = 2500 * time.Millisecond
	wanDownloadMeasure = 8 * time.Second
	wanDownloadBudget  = 22 * time.Second
	wanDownloadStall   = 3 * time.Second
	// wanDownloadStreams is the number of parallel TCP connections opened at
	// once. Ten is the count the console asks for on this box; more than that
	// only adds handshakes against mirrors that already cap per-connection rate.
	wanDownloadStreams = 10
	// wanDownloadStartPC reads from this percentage into the image so the run
	// never starts against a cached head or a partially warm CDN edge.
	wanDownloadStartPC = 35
	// wanDownloadChunkMin is the smallest slice worth handing to one stream; a
	// shorter remainder is read by several streams from the same offset instead,
	// because finishing a slice mid-window would pull the total rate down.
	wanDownloadChunkMin = 64 << 20
	wanDownloadUA       = "Mozilla/5.0 (compatible; homelab-os speedtest)"
)

const wanDownloadISO = "/ubuntu-releases/24.04/ubuntu-24.04.5-live-server-amd64.iso"

// defaultWANDownloadSources is used when site.json does not define its own list:
// the fastest mirror measured from a domestic line first, then two independent
// backups that keep working when one operator is having a bad day.
func defaultWANDownloadSources() []config.SpeedTestSource {
	return []config.SpeedTestSource{
		{Name: "Tsinghua TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn" + wanDownloadISO, UserAgent: wanDownloadUA},
		{Name: "Huawei Cloud", URL: "https://mirrors.huaweicloud.com" + wanDownloadISO, UserAgent: wanDownloadUA},
		{Name: "USTC", URL: "https://mirrors.ustc.edu.cn" + wanDownloadISO, UserAgent: wanDownloadUA},
	}
}

// wanDownloadSources resolves the configured list, filling in a default user
// agent because some mirrors reject clients without one.
func wanDownloadSources(site config.SpeedTestConfig) []config.SpeedTestSource {
	out := make([]config.SpeedTestSource, 0, len(site.DownloadSources))
	for _, src := range site.DownloadSources {
		if strings.TrimSpace(src.URL) == "" {
			continue
		}
		if strings.TrimSpace(src.UserAgent) == "" {
			src.UserAgent = wanDownloadUA
		}
		if strings.TrimSpace(src.Name) == "" {
			src.Name = sourceHost(src.URL)
		}
		out = append(out, src)
	}
	if len(out) == 0 {
		return defaultWANDownloadSources()
	}
	return out
}

func sourceHost(raw string) string {
	trimmed := strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	if idx := strings.IndexAny(trimmed, "/?"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	return trimmed
}

// WANDownloadResult carries the measured rate plus the mirror it came from.
type WANDownloadResult struct {
	Mbps   float64
	Source string
}

// Label describes the source for the result card, e.g. "清华 TUNA ISO".
func (r WANDownloadResult) Label() string {
	if r.Source == "" {
		return "ISO"
	}
	return r.Source
}

// MeasureWANDownload walks the mirror list until one produces a stable sample.
func MeasureWANDownload(ctx context.Context, site config.SpeedTestConfig, meter *TrafficMeter, output *json.Encoder) (WANDownloadResult, error) {
	sources := wanDownloadSources(site)
	deadline := time.Now().Add(wanDownloadBudget)
	var lastErr error
	for i, src := range sources {
		if err := ctx.Err(); err != nil {
			return WANDownloadResult{}, err
		}
		if i > 0 && time.Now().After(deadline) {
			break
		}
		res, err := measureWANDownloadSource(ctx, src, meter, output)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if i+1 < len(sources) && time.Now().Before(deadline) {
			if encErr := output.Encode(WANEvent{Phase: "retry", Message: fmt.Sprintf("下载测速源 %s 不可用，切换下一个镜像...", src.Name)}); encErr != nil {
				return WANDownloadResult{}, encErr
			}
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no download source is reachable")
	}
	return WANDownloadResult{}, lastErr
}

func measureWANDownloadSource(ctx context.Context, src config.SpeedTestSource, meter *TrafficMeter, output *json.Encoder) (WANDownloadResult, error) {
	dialer := &net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		DialContext:         meter.wrap(dialer.DialContext),
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 6 * time.Second,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}

	size, err := probeWANDownloadSize(ctx, client, src)
	if err != nil {
		return WANDownloadResult{}, err
	}
	base := int64(0)
	if size > 0 {
		base = size * wanDownloadStartPC / 100
	}

	streamCtx, stopStreams := context.WithCancel(ctx)
	defer stopStreams()

	var read atomic.Int64
	var active atomic.Int32
	var lastMoveNano atomic.Int64
	lastMoveNano.Store(time.Now().UnixNano())

	bodies := make([]io.ReadCloser, 0, wanDownloadStreams)
	var firstErr error
	for i := 0; i < wanDownloadStreams; i++ {
		body, openErr := openWANDownload(streamCtx, client, src, streamOffset(base, size, i))
		if openErr != nil {
			if firstErr == nil {
				firstErr = openErr
			}
			continue
		}
		bodies = append(bodies, body)
	}
	defer func() {
		for _, body := range bodies {
			body.Close()
		}
	}()
	if len(bodies) == 0 {
		if firstErr == nil {
			firstErr = fmt.Errorf("%s: no stream opened", src.Name)
		}
		return WANDownloadResult{}, firstErr
	}
	active.Store(int32(len(bodies)))

	var wg sync.WaitGroup
	for _, body := range bodies {
		wg.Add(1)
		go func(body io.ReadCloser) {
			defer sysx.RecoverTask("wan.download_stream")
			defer wg.Done()
			defer active.Add(-1)
			buf := make([]byte, 128*1024)
			for {
				n, readErr := body.Read(buf)
				if n > 0 {
					read.Add(int64(n))
					lastMoveNano.Store(time.Now().UnixNano())
				}
				if readErr != nil {
					return
				}
			}
		}(body)
	}
	defer func() {
		stopStreams()
		wg.Wait()
	}()

	started := time.Now()
	var warmed bool
	var baselineAt time.Time
	var baselineBytes int64
	var mbps float64
	record := WANSpeedSampler(started, 400*time.Millisecond, wanDownloadWarmup, func(point model.SpeedSample) {
		_ = output.Encode(WANEvent{Phase: "down", SpeedSample: point})
	})
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

measure:
	for {
		select {
		case <-ctx.Done():
			return WANDownloadResult{}, ctx.Err()
		case now := <-ticker.C:
			total := read.Load()
			if !warmed {
				if now.Sub(started) >= wanDownloadWarmup {
					warmed = true
					baselineAt = now
					baselineBytes = total
					continue
				}
				if active.Load() == 0 {
					return WANDownloadResult{}, fmt.Errorf("%s: all %d streams closed before the warmup window", src.Name, len(bodies))
				}
				continue
			}
			elapsed := now.Sub(baselineAt)
			measured := total - baselineBytes
			if elapsed >= wanDownloadMeasure {
				if measured < 1<<20 {
					return WANDownloadResult{}, fmt.Errorf("%s: only %d bytes inside the measurement window", src.Name, measured)
				}
				mbps = sysx.Round1(float64(measured) * 8 / 1e6 / elapsed.Seconds())
				break measure
			}
			record(now, total, false)
			if active.Load() == 0 {
				if measured < 1<<20 {
					return WANDownloadResult{}, fmt.Errorf("%s: all streams closed with %d bytes read", src.Name, measured)
				}
				mbps = sysx.Round1(float64(measured) * 8 / 1e6 / elapsed.Seconds())
				break measure
			}
			if now.UnixNano()-lastMoveNano.Load() > int64(wanDownloadStall) {
				return WANDownloadResult{}, fmt.Errorf("%s: transfer stalled", src.Name)
			}
		}
	}
	stopStreams()
	wg.Wait()

	_ = output.Encode(WANEvent{Phase: "down", SpeedSample: model.SpeedSample{
		Ms:   time.Since(started).Milliseconds(),
		Mbps: mbps,
	}})
	return WANDownloadResult{Mbps: mbps, Source: src.Name}, nil
}

// streamOffset gives stream i its own slice of the image so the connections do
// not fight over the same bytes. Mirrors that ignore Range, or an image too
// small to split, let every stream start from the same offset: the bytes are
// still real traffic and the combined rate is what the line carried.
func streamOffset(base, size int64, index int) int64 {
	if size <= 0 {
		return 0
	}
	remaining := size - base
	if remaining < wanDownloadChunkMin*int64(wanDownloadStreams) {
		return base
	}
	offset := base + int64(index)*(remaining/wanDownloadStreams)
	if offset >= size {
		return base
	}
	return offset
}

// probeWANDownloadSize asks for one byte so the start offset can land in the
// middle of the image. Mirrors that ignore Range report 0 and are read from the
// beginning instead.
func probeWANDownloadSize(ctx context.Context, client *http.Client, src config.SpeedTestSource) (int64, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, src.URL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Range", "bytes=0-0")
	req.Header.Set("User-Agent", src.UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	switch resp.StatusCode {
	case http.StatusPartialContent:
		if idx := strings.LastIndex(resp.Header.Get("Content-Range"), "/"); idx >= 0 {
			if n, err := strconv.ParseInt(strings.TrimSpace(resp.Header.Get("Content-Range")[idx+1:]), 10, 64); err == nil && n > 0 {
				return n, nil
			}
		}
		return 0, nil
	case http.StatusOK:
		if resp.ContentLength > 0 {
			return resp.ContentLength, nil
		}
		return 0, nil
	default:
		return 0, fmt.Errorf("%s: HTTP %d", src.Name, resp.StatusCode)
	}
}

func openWANDownload(ctx context.Context, client *http.Client, src config.SpeedTestSource, start int64) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return nil, err
	}
	if start > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(start, 10)+"-")
	}
	req.Header.Set("User-Agent", src.UserAgent)
	req.Header.Set("Accept", "*/*")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d", src.Name, resp.StatusCode)
	}
	return resp.Body, nil
}
