package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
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
// and any single mirror caps the aggregate on its own. The run therefore opens
// wanDownloadStreams parallel range streams and spreads them over the fastest
// mirrors that answered the probe, counting their combined bytes: what a real
// multi-connection client does, and the only way one server's share limit stops
// hiding the line. The reported number is still a lower bound of the line.
const (
	wanDownloadWarmup  = 2500 * time.Millisecond
	wanDownloadMeasure = 8 * time.Second
	wanDownloadStall   = 3 * time.Second
	// wanDownloadStreams is the number of parallel TCP connections opened at
	// once, shared across the selected mirrors. Ten is the count the console asks
	// for on this box; twelve measured slower on the same line, so more only adds
	// handshakes against mirrors that already cap per-connection rate.
	wanDownloadStreams = 10
	// wanDownloadRankWindow is the single-stream sample each reachable mirror
	// gets before the real run. Which mirror is fastest depends on the ISP the
	// panel sits behind - university mirrors are quick from one carrier and
	// throttled from another - so the list cannot be fixed at build time.
	wanDownloadRankWindow = 1200 * time.Millisecond
	// wanDownloadMaxSources caps how many mirrors the stream budget is spread
	// over: past four there are too few streams per host to fill it.
	wanDownloadMaxSources = 4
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

// defaultWANDownloadSources is the candidate pool used when site.json does not
// define its own: four university mirrors that measured well on a Guangxi
// Telecom line plus three commercial clouds that are quick from other carriers,
// where the campus mirrors are throttled. Nothing here is required to work - the
// probe drops whatever refuses, and the rank sample keeps only the fastest few,
// so the same pool adapts to a China Unicom or China Mobile line instead of
// hardcoding one ISP's answer.
func defaultWANDownloadSources() []config.SpeedTestSource {
	return []config.SpeedTestSource{
		{Name: "XJTU", URL: "https://mirrors.xjtu.edu.cn" + wanDownloadISO, UserAgent: wanDownloadUA},
		{Name: "BFSU", URL: "https://mirrors.bfsu.edu.cn" + wanDownloadISO, UserAgent: wanDownloadUA},
		{Name: "HUST", URL: "https://mirrors.hust.edu.cn" + wanDownloadISO, UserAgent: wanDownloadUA},
		{Name: "Tsinghua TUNA", URL: "https://mirrors.tuna.tsinghua.edu.cn" + wanDownloadISO, UserAgent: wanDownloadUA},
		{Name: "USTC", URL: "https://mirrors.ustc.edu.cn" + wanDownloadISO, UserAgent: wanDownloadUA},
		{Name: "Huawei Cloud", URL: "https://mirrors.huaweicloud.com" + wanDownloadISO, UserAgent: wanDownloadUA},
		{Name: "Aliyun", URL: "https://mirrors.aliyun.com" + wanDownloadISO, UserAgent: wanDownloadUA},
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

// WANDownloadResult carries the measured rate plus the mirrors it came from.
type WANDownloadResult struct {
	Mbps   float64
	Source string
}

// Label describes the source for the result card, e.g. "BFSU + Tsinghua TUNA".
func (r WANDownloadResult) Label() string {
	if r.Source == "" {
		return "ISO"
	}
	return r.Source
}

// wanDownloadTarget is one mirror that answered the probe, with the offset the
// run should start reading from.
type wanDownloadTarget struct {
	src       config.SpeedTestSource
	size      int64
	base      int64
	client    *http.Client
	transport *http.Transport
}

// MeasureWANDownload probes every configured mirror in parallel, samples each
// reachable one, and then pulls from the fastest few at the same time, so a
// per-server cap cannot mask a gigabit line.
func MeasureWANDownload(ctx context.Context, site config.SpeedTestConfig, meter *TrafficMeter, output *json.Encoder) (WANDownloadResult, error) {
	sources := wanDownloadSources(site)
	targets, down, err := probeWANDownloadSources(ctx, sources, meter)
	if err != nil {
		return WANDownloadResult{}, err
	}
	all := targets
	targets = rankWANDownloadSources(ctx, all)
	defer func() {
		for _, t := range all {
			t.transport.CloseIdleConnections()
		}
	}()
	if len(down) > 0 {
		_ = output.Encode(WANEvent{Phase: "retry", Message: fmt.Sprintf("镜像 %s 不可用，本次只从 %d 个源拉取", strings.Join(down, "、"), len(targets))})
	}
	return measureWANDownloadSources(ctx, targets, meter, output)
}

// rankWANDownloadSources samples every reachable mirror with one short stream and
// keeps the fastest wanDownloadMaxSources of them. The point is portability: a
// campus mirror that is quick on one carrier is throttled on another, so the run
// has to decide at runtime instead of trusting the order written in site.json. A
// mirror that yields nothing in the sample window is dropped, which also removes
// whatever the size probe accepted but turned out to be unusable.
func rankWANDownloadSources(ctx context.Context, targets []wanDownloadTarget) []wanDownloadTarget {
	if len(targets) <= 1 {
		return targets
	}
	scores := make([]int64, len(targets))
	var wg sync.WaitGroup
	for i := range targets {
		wg.Add(1)
		go func(i int) {
			defer sysx.RecoverTask("wan.download_rank")
			defer wg.Done()
			t := targets[i]
			sampleCtx, cancel := context.WithTimeout(ctx, wanDownloadRankWindow)
			defer cancel()
			body, err := openWANDownload(sampleCtx, t.client, t.src, t.base)
			if err != nil {
				return
			}
			defer body.Close()
			buf := make([]byte, 128*1024)
			var got int64
			for {
				n, readErr := body.Read(buf)
				if n > 0 {
					got += int64(n)
				}
				if readErr != nil {
					break
				}
			}
			scores[i] = got
		}(i)
	}
	wg.Wait()

	order := make([]int, len(targets))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		return scores[order[a]] > scores[order[b]]
	})

	ranked := make([]wanDownloadTarget, 0, len(targets))
	for _, idx := range order {
		if scores[idx] <= 0 {
			continue
		}
		ranked = append(ranked, targets[idx])
	}
	if len(ranked) == 0 {
		// Every mirror produced bytes during the size probe but none inside the
		// sample window: fall back to the probe order rather than failing.
		return targets
	}
	if len(ranked) > wanDownloadMaxSources {
		ranked = ranked[:wanDownloadMaxSources]
	}
	return ranked
}

// probeWANDownloadSources asks each mirror for its size in parallel. The second
// return value lists the mirrors that refused, for the progress line.
func probeWANDownloadSources(ctx context.Context, sources []config.SpeedTestSource, meter *TrafficMeter) ([]wanDownloadTarget, []string, error) {
	results := make([]wanDownloadTarget, len(sources))
	ok := make([]bool, len(sources))
	var wg sync.WaitGroup
	for i := range sources {
		wg.Add(1)
		go func(i int) {
			defer sysx.RecoverTask("wan.download_probe")
			defer wg.Done()
			dialer := &net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}
			transport := &http.Transport{
				DialContext:         meter.wrap(dialer.DialContext),
				DisableKeepAlives:   true,
				TLSHandshakeTimeout: 6 * time.Second,
			}
			client := &http.Client{Transport: transport}
			size, err := probeWANDownloadSize(ctx, client, sources[i])
			if err != nil {
				transport.CloseIdleConnections()
				return
			}
			base := int64(0)
			if size > 0 {
				base = size * wanDownloadStartPC / 100
			}
			results[i] = wanDownloadTarget{src: sources[i], size: size, base: base, client: client, transport: transport}
			ok[i] = true
		}(i)
	}
	wg.Wait()

	targets := make([]wanDownloadTarget, 0, len(sources))
	down := make([]string, 0, len(sources))
	for i := range results {
		if ok[i] {
			targets = append(targets, results[i])
			continue
		}
		down = append(down, sources[i].Name)
	}
	if len(targets) == 0 {
		if len(down) == 0 {
			down = []string{"全部镜像"}
		}
		return nil, down, fmt.Errorf("no download source is reachable: %s", strings.Join(down, ", "))
	}
	return targets, down, nil
}

// streamShare splits the stream budget over the reachable mirrors, front-loading
// the remainder on the first ones, so ten streams never land on a single host.
func streamShare(total, hosts int) []int {
	if hosts <= 0 {
		return nil
	}
	out := make([]int, hosts)
	for i := 0; i < total; i++ {
		out[i%hosts]++
	}
	return out
}

func measureWANDownloadSources(ctx context.Context, targets []wanDownloadTarget, meter *TrafficMeter, output *json.Encoder) (WANDownloadResult, error) {
	if len(targets) == 0 {
		return WANDownloadResult{}, fmt.Errorf("no download source is reachable")
	}
	names := make([]string, len(targets))
	for i, t := range targets {
		names[i] = t.src.Name
	}
	label := strings.Join(names, " + ")

	share := streamShare(wanDownloadStreams, len(targets))

	streamCtx, stopStreams := context.WithCancel(ctx)
	defer stopStreams()

	var read atomic.Int64
	var active atomic.Int32
	var lastMoveNano atomic.Int64
	lastMoveNano.Store(time.Now().UnixNano())

	bodies := make([]io.ReadCloser, 0, wanDownloadStreams)
	var firstErr error
	opened := 0
	for i, target := range targets {
		for j := 0; j < share[i]; j++ {
			body, openErr := openWANDownload(streamCtx, target.client, target.src, streamOffsetFor(target.base, target.size, j, share[i]))
			if openErr != nil {
				if firstErr == nil {
					firstErr = openErr
				}
				continue
			}
			bodies = append(bodies, body)
			opened++
		}
	}
	defer func() {
		for _, body := range bodies {
			body.Close()
		}
	}()
	if opened == 0 {
		if firstErr == nil {
			firstErr = fmt.Errorf("%s: no stream opened", label)
		}
		return WANDownloadResult{}, firstErr
	}
	active.Store(int32(opened))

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
					return WANDownloadResult{}, fmt.Errorf("%s: all %d streams closed before the warmup window", label, opened)
				}
				continue
			}
			elapsed := now.Sub(baselineAt)
			measured := total - baselineBytes
			if elapsed >= wanDownloadMeasure {
				if measured < 1<<20 {
					return WANDownloadResult{}, fmt.Errorf("%s: only %d bytes inside the measurement window", label, measured)
				}
				mbps = sysx.Round1(float64(measured) * 8 / 1e6 / elapsed.Seconds())
				break measure
			}
			record(now, total, false)
			if active.Load() == 0 {
				if measured < 1<<20 {
					return WANDownloadResult{}, fmt.Errorf("%s: all streams closed with %d bytes read", label, measured)
				}
				mbps = sysx.Round1(float64(measured) * 8 / 1e6 / elapsed.Seconds())
				break measure
			}
			if now.UnixNano()-lastMoveNano.Load() > int64(wanDownloadStall) {
				return WANDownloadResult{}, fmt.Errorf("%s: transfer stalled", label)
			}
		}
	}
	stopStreams()
	wg.Wait()

	_ = output.Encode(WANEvent{Phase: "down", SpeedSample: model.SpeedSample{
		Ms:   time.Since(started).Milliseconds(),
		Mbps: mbps,
	}})
	return WANDownloadResult{Mbps: mbps, Source: label}, nil
}

// streamOffset gives one stream its own slice of the image so the connections do
// not fight over the same bytes. Mirrors that ignore Range, or an image too
// small to split, let every stream start from the same offset: the bytes are
// still real traffic and the combined rate is what the line carried.
func streamOffsetFor(base, size int64, index, total int) int64 {
	if size <= 0 || total <= 0 {
		return 0
	}
	remaining := size - base
	if remaining < wanDownloadChunkMin*int64(total) {
		return base
	}
	offset := base + int64(index)*(remaining/int64(total))
	if offset >= size {
		return base
	}
	return offset
}

// streamOffset is the single-host form used when the whole budget lands on one
// mirror.
func streamOffset(base, size int64, index int) int64 {
	return streamOffsetFor(base, size, index, wanDownloadStreams)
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
