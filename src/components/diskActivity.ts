import type { StorageDrive } from "../types/network";

/**
 * 机箱前面板那颗硬盘指示灯（ThinkCentre 标志上的红点）该不该亮。
 * 遥测里每块盘带 readMBs / writeMBs，合计超过这个死区就算正在读写；
 * 阈值取 0.2 MB/s：低于它的采样噪声不该让灯乱闪。
 */
const THRESHOLD_MBS = 0.2;

export function diskBusy(drives?: StorageDrive[] | null): boolean {
  if (!drives || drives.length === 0) return false;
  let total = 0;
  for (const d of drives) {
    total += Math.max(0, d.readMBs ?? 0) + Math.max(0, d.writeMBs ?? 0);
    if (total > THRESHOLD_MBS) return true;
  }
  return false;
}
