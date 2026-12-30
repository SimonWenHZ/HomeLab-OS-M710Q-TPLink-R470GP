/**
 * 硬盘活动灯：真机那颗灯由控制器每条命令触发（硬件展宽几十毫秒），
 * 所以这里不按 MB/s 判活跃，而是按 500 ms 窗口内的完成命令数点灯：
 * - 一拍里 ≥ 2 次命令 → 连续活动，交给 CSS 打 60 ms 亮 / 40 ms 灭的爆闪（~10 Hz）
 * - 一拍里正好 1 次 → 只闪一下（60 ms），不复用动画，免得轻载时灯一直抖
 * - 没人订阅时完全停掉，不占 CPU
 */
import { useSyncExternalStore } from "react";
import { fetchDiskPulse, type DiskPulseFrame } from "../engine/api/diskPulseApi";
import { pollVisible } from "../engine/visiblePolling";

export interface DiskPulseSlice {
  /** 连续活动：CSS 无限爆闪。 */
  run: boolean;
  /** 单次脉冲：点着 60 ms 然后熄灭。 */
  on: boolean;
}

const PULSE_ON_MS = 60;
const RUN_HOLD_MS = 900;
const BURST_OPS = 2;
const FRAME_STALE_MS = 2000;
const SWEEP_MS = 30;
const ALL_DEVICES = "__all";

const OFF: DiskPulseSlice = { run: false, on: false };

/** /dev/sda3 → sda、/dev/nvme0n1p1 → nvme0n1，跟后端 /proc/diskstats 的键对齐。 */
export function pulseDeviceKey(device?: string | null): string {
  const base = String(device ?? "").split("/").pop() ?? "";
  const nvme = /^(nvme\d+n\d+)/.exec(base);
  if (nvme) return nvme[1];
  const sd = /^(sd[a-z]+|vd[a-z]+|hd[a-z]+|mmcblk\d+)/.exec(base);
  return sd ? sd[1] : base;
}

function lastOf(ring: number[] | undefined): number {
  if (!ring || ring.length === 0) return 0;
  return ring[ring.length - 1] ?? 0;
}

class DiskPulseStore {
  private slices = new Map<string, DiskPulseSlice>([[ALL_DEVICES, OFF]]);
  private runUntil = new Map<string, number>();
  private onUntil = new Map<string, number>();
  private listeners = new Set<() => void>();
  private stopLoop: (() => void) | null = null;
  private activeAbort: AbortController | null = null;
  private sweepTimer: ReturnType<typeof setInterval> | null = null;
  private lastWindowEnd = 0;

  get(key: string): DiskPulseSlice {
    return this.slices.get(key) ?? OFF;
  }

  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    if (this.listeners.size === 1) this.startLoop();
    return () => {
      this.listeners.delete(listener);
      if (this.listeners.size === 0) this.stopAll();
    };
  };

  private emit() {
    for (const listener of this.listeners) listener();
  }

  private setSlice(key: string, next: DiskPulseSlice) {
    const prev = this.get(key);
    if (prev.run === next.run && prev.on === next.on) return;
    this.slices.set(key, next);
    this.emit();
  }

  private startLoop() {
    if (this.stopLoop) return;
    this.stopLoop = pollVisible(
      async () => {
        this.activeAbort?.abort();
        const controller = new AbortController();
        this.activeAbort = controller;
        try {
          this.handleFrame(await fetchDiskPulse(controller.signal));
        } catch (err) {
          if (!controller.signal.aborted) console.warn("[diskPulse]", err);
        } finally {
          if (this.activeAbort === controller) this.activeAbort = null;
        }
      },
      () => {
        this.activeAbort?.abort();
        this.activeAbort = null;
      },
      500,
      true,
    );
  }

  private stopAll() {
    this.stopLoop?.();
    this.stopLoop = null;
    this.activeAbort?.abort();
    this.activeAbort = null;
    if (this.sweepTimer !== null) {
      clearInterval(this.sweepTimer);
      this.sweepTimer = null;
    }
    this.runUntil.clear();
    this.onUntil.clear();
    this.lastWindowEnd = 0;
    for (const key of [...this.slices.keys()]) this.setSlice(key, OFF);
  }

  private handleFrame(frame: DiskPulseFrame) {
    const index = frame.ends.length - 1;
    if (index < 0) return;
    const end = frame.ends[index];
    if (!end || end <= this.lastWindowEnd) return; // 同一窗口重复到达
    if (Math.abs(frame.now - end) > FRAME_STALE_MS) return; // 断流回来的旧数据不补闪
    this.lastWindowEnd = end;
    const now = Date.now();
    let busiest = 0;
    for (const [dev, rings] of Object.entries(frame.devs)) {
      const reads = lastOf(rings.r);
      const writes = lastOf(rings.w);
      busiest = Math.max(busiest, reads, writes);
      this.apply(`${dev}|r`, reads, now);
      this.apply(`${dev}|w`, writes, now);
    }
    this.apply(ALL_DEVICES, busiest, now);
  }

  private apply(key: string, ops: number, now: number) {
    if (ops >= BURST_OPS) {
      this.runUntil.set(key, now + RUN_HOLD_MS);
      this.setSlice(key, { run: true, on: true });
      this.ensureSweep();
      return;
    }
    if (ops >= 1 && !this.get(key).run) {
      this.onUntil.set(key, now + PULSE_ON_MS);
      this.setSlice(key, { run: false, on: true });
      this.ensureSweep();
    }
  }

  private ensureSweep() {
    if (this.sweepTimer !== null) return;
    this.sweepTimer = setInterval(() => this.sweep(), SWEEP_MS);
  }

  private sweep() {
    const now = Date.now();
    let pending = false;
    for (const key of [...this.slices.keys()]) {
      const slice = this.get(key);
      if (!slice.run && !slice.on) continue;
      const runLeft = this.runUntil.get(key) ?? 0;
      const onLeft = this.onUntil.get(key) ?? 0;
      const run = runLeft > now;
      const on = run || onLeft > now;
      if (!run) this.runUntil.delete(key);
      if (!on) this.onUntil.delete(key);
      this.setSlice(key, { run, on });
      if (run || on) pending = true;
    }
    if (!pending && this.sweepTimer !== null) {
      clearInterval(this.sweepTimer);
      this.sweepTimer = null;
    }
  }
}

const store = new DiskPulseStore();

function subscribe(listener: () => void) {
  return store.subscribe(listener);
}

/** 面板级：整机有没有盘在读写（电源区/机箱外壳用）。 */
export function useDiskPulse(): DiskPulseSlice {
  return useSyncExternalStore(subscribe, () => store.get(ALL_DEVICES), () => OFF);
}

/** 单盘级：read 蓝灯 / write 绿灯各取一路。 */
export function useDiskPulseDevice(device?: string | null): { read: DiskPulseSlice; write: DiskPulseSlice } {
  const key = pulseDeviceKey(device);
  const read = useSyncExternalStore(subscribe, () => store.get(`${key}|r`), () => OFF);
  const write = useSyncExternalStore(subscribe, () => store.get(`${key}|w`), () => OFF);
  return { read, write };
}
