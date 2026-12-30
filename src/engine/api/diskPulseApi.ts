import { expectObject, httpGet, isRecord } from "../../lib/http.ts";

/** One device's completed read/write command counts for the last few 500 ms windows. */
export interface DiskPulseDev {
  r: number[];
  w: number[];
}

export interface DiskPulseFrame {
  /** Local time of the response, ms. */
  now: number;
  /** Window length, ms. */
  win: number;
  /** Window end timestamps, oldest first; same length as each dev ring. */
  ends: number[];
  devs: Record<string, DiskPulseDev>;
}

function toInts(raw: unknown): number[] {
  if (!Array.isArray(raw)) return [];
  return raw.map((v) => (typeof v === "number" && Number.isFinite(v) ? Math.max(0, Math.trunc(v)) : 0));
}

function parseFrame(raw: unknown): DiskPulseFrame {
  const obj = expectObject<Record<string, unknown>>(raw, "disk pulse");
  const devs: Record<string, DiskPulseDev> = {};
  if (isRecord(obj.devs)) {
    for (const [dev, value] of Object.entries(obj.devs)) {
      if (!isRecord(value)) continue;
      devs[dev] = { r: toInts(value.r), w: toInts(value.w) };
    }
  }
  return {
    now: typeof obj.now === "number" ? obj.now : Date.now(),
    win: typeof obj.win === "number" && obj.win > 0 ? obj.win : 500,
    ends: Array.isArray(obj.ends) ? obj.ends.map((v) => (typeof v === "number" ? v : 0)) : [],
    devs,
  };
}

/** Disks' complete-command pulses, the software stand-in for the physical HDD LED. */
export function fetchDiskPulse(signal?: AbortSignal): Promise<DiskPulseFrame> {
  return httpGet<DiskPulseFrame>("/api/v1/tools/storage/pulse", { signal, parse: parseFrame });
}
