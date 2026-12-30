package main

import (
	"net/http"
	"sync"
	"time"

	hw "homelab-agent/internal/hardware"
)

// 硬盘灯的真实触发源是"每条到达控制器的命令"（见 SATA 活动灯），不是字节速率。
// 这里把 /proc/diskstats 的完成计数（reads/writes completed）按 500ms 折叠成窗口，
// 由前端照着打 60ms 亮 / 40ms 灭的脉冲，尽量贴近真机那颗灯的反应速度。
const (
	// diskPulseWindow 是折叠窗口长度，也是采样周期。
	diskPulseWindow = 500 * time.Millisecond
	// diskPulseCapacity 保留最近 8 个窗口（4 秒），供前端补齐迟到或跳拍的轮询。
	diskPulseCapacity = 8
	// diskPulseIdleEvery 表示没人看面板时每 4 拍取一次（2 秒）：灯没人看，
	// 但唤醒追踪仍要在后台覆盖，别退回到原来 10 秒一次的 sysfs 轮询。
	diskPulseIdleEvery = 4
	// diskPulseGapMax 超过这个间隔的窗口按"没有数据"记 0，避免把 2 秒的累积
	// 量塞进一个 500ms 窗口里，看上去像满载。
	diskPulseGapMax = 1200 * time.Millisecond
)

// diskPulseDev 是一块盘最近几个窗口的完成读/写命令数，最新的在末尾。
type diskPulseDev struct {
	Read  []int `json:"r"`
	Write []int `json:"w"`
}

// diskPulsePayload 是给前端点灯的一帧：窗口时刻 + 各盘的命令计数。
type diskPulsePayload struct {
	Now  int64                   `json:"now"`
	Win  int                     `json:"win"`
	Ends []int64                 `json:"ends"`
	Devs map[string]diskPulseDev `json:"devs"`
}

type diskPulseRing struct {
	mu     sync.Mutex
	prev   map[string]hw.DiskCounter
	have   map[string]bool
	ends   []int64
	reads  map[string][]int
	writes map[string][]int
	at     time.Time
}

func newDiskPulseRing() *diskPulseRing {
	return &diskPulseRing{
		prev:   map[string]hw.DiskCounter{},
		have:   map[string]bool{},
		reads:  map[string][]int{},
		writes: map[string][]int{},
	}
}

func appendInt(ring []int, v int) []int {
	ring = append(ring, v)
	if len(ring) > diskPulseCapacity {
		ring = ring[len(ring)-diskPulseCapacity:]
	}
	return ring
}

func appendInt64(ring []int64, v int64) []int64 {
	ring = append(ring, v)
	if len(ring) > diskPulseCapacity {
		ring = ring[len(ring)-diskPulseCapacity:]
	}
	return ring
}

// align 把较短的设备序列前补 0，跟 ends 的下标对齐。
func alignRing(ring []int, width int) []int {
	if len(ring) >= width {
		return append([]int(nil), ring[len(ring)-width:]...)
	}
	out := make([]int, width)
	copy(out[width-len(ring):], ring)
	return out
}

// fold 追加一个窗口，返回该窗口各盘的计数；
// 计数器回退（设备重插/复位）或采样断档时该窗口记 0，不制造假活跃。
func (r *diskPulseRing) fold(cur map[string]hw.DiskCounter, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.prev == nil {
		*r = *newDiskPulseRing()
	}
	gap := !r.at.IsZero() && now.Sub(r.at) > diskPulseGapMax
	for dev := range r.have {
		if _, ok := cur[dev]; !ok {
			delete(r.have, dev)
			delete(r.prev, dev)
			delete(r.reads, dev)
			delete(r.writes, dev)
		}
	}
	for dev, c := range cur {
		dr, dw := 0, 0
		if r.have[dev] && !gap {
			if c.ReadIOs >= r.prev[dev].ReadIOs {
				dr = int(c.ReadIOs - r.prev[dev].ReadIOs)
			}
			if c.WriteIOs >= r.prev[dev].WriteIOs {
				dw = int(c.WriteIOs - r.prev[dev].WriteIOs)
			}
		}
		r.prev[dev], r.have[dev] = c, true
		r.reads[dev] = appendInt(r.reads[dev], dr)
		r.writes[dev] = appendInt(r.writes[dev], dw)
	}
	r.ends = appendInt64(r.ends, now.UnixMilli())
	r.at = now
}

func (r *diskPulseRing) snapshot() diskPulsePayload {
	r.mu.Lock()
	defer r.mu.Unlock()
	width := len(r.ends)
	devs := make(map[string]diskPulseDev, len(r.have))
	for dev := range r.have {
		devs[dev] = diskPulseDev{Read: alignRing(r.reads[dev], width), Write: alignRing(r.writes[dev], width)}
	}
	return diskPulsePayload{
		Now:  time.Now().UnixMilli(),
		Win:  int(diskPulseWindow / time.Millisecond),
		Ends: append([]int64(nil), r.ends...),
		Devs: devs,
	}
}

// diskPulseRingOf 返回采样环，首次调用时创建。
func (a *Agent) diskPulseRingOf() *diskPulseRing {
	a.cache.mu.Lock()
	defer a.cache.mu.Unlock()
	if a.cache.diskPulse == nil {
		a.cache.diskPulse = newDiskPulseRing()
	}
	return a.cache.diskPulse
}

// sampleDiskPulse 折叠一个窗口，并把同一份计数快照交给唤醒追踪：
// 原来每 10 秒读一次 /sys/block/<dev>/stat，现在不再重复读。
func (a *Agent) sampleDiskPulse(now time.Time) {
	site := a.siteConfig()
	if site == nil {
		return
	}
	cur := hw.ReadBlockDiskCounters(site)
	if len(cur) == 0 {
		return
	}
	a.diskPulseRingOf().fold(cur, now)
	_, secBase := hw.TrackedBlockDevices(site)
	if secBase == "" {
		return
	}
	c, ok := cur[secBase]
	if !ok {
		return
	}
	a.cache.mu.RLock()
	power := a.cache.sataState
	a.cache.mu.RUnlock()
	hw.AuditWakeEvent(a.toolbox().wake.sampleWith(c.AsBlockStat(), true, now, power), a.recordAudit)
}

// diskPulseSampler 500ms 采样完成计数；没人看面板时降到 2 秒一拍。
func (a *Agent) diskPulseSampler() {
	ticker := time.NewTicker(diskPulseWindow)
	defer ticker.Stop()
	n := 0
	for {
		select {
		case <-a.life.ctx.Done():
			return
		case <-ticker.C:
			n++
			if !a.uiActive() && n%diskPulseIdleEvery != 0 {
				continue
			}
			a.sampleDiskPulse(time.Now())
		}
	}
}

func (a *Agent) handleDiskPulse(w http.ResponseWriter, r *http.Request) {
	handleGET(w, r, func() { writeJSON(w, a.diskPulseRingOf().snapshot()) })
}
