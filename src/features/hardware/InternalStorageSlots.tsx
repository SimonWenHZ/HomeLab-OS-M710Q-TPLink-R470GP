import { tr } from "../../i18n";
import type { StorageDrive } from "../../types/network";
import { fmtGb } from "../../components/v5/UniFiPrimitives";

/** Data drives that are real internal storage, not the overlay root. */
export function dataDrivesOf(drives: StorageDrive[]): StorageDrive[] {
  return drives.filter(
    (d) =>
      !`${d.id} ${d.name} ${d.mountPoint}`.toLowerCase().includes("overlay") &&
      !d.name.includes("系统") &&
      d.mountPoint !== "/",
  );
}

/** Internal SATA/NVMe slot cards, drawn under the port link table. */
export function InternalStorageSlots({ drives }: { drives: StorageDrive[] }) {
  if (drives.length === 0) return null;
  return (
    <div className="flex flex-col gap-2.5">
      <div className="text-[length:var(--u5-fs-sm)] font-medium text-[var(--u5-ink-3)]">{tr("内置数据存储槽位")}</div>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {drives.map((d) => {
          const pct = d.totalGb > 0 ? Math.min(100, (d.usedGb / d.totalGb) * 100) : 0;
          const standby = d.state === "standby";
          return (
            <div
              key={d.id}
              className="flex flex-col gap-1.5 rounded-[var(--u5-r-ctrl)] border border-[var(--u5-hairline)] bg-[var(--u5-subtle)]/55 px-3 py-2.5"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-[length:var(--u5-fs-sm)] font-semibold text-[var(--u5-ink)]">{d.model || d.name}</span>
                <span className={`u5-mono shrink-0 text-[length:var(--u5-fs-xs)] font-medium ${standby ? "text-[var(--u5-ink-3)]" : "text-[var(--u5-ok)]"}`}>
                  {standby ? tr("休眠中") : d.tempC ? `${d.tempC}°C` : tr("活跃")}
                </span>
              </div>
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--u5-border)]/70">
                <div className="h-full rounded-full bg-[var(--u5-blue)]" style={{ width: `${Math.max(2, pct)}%` }} />
              </div>
              <div className="u5-mono flex items-center justify-between text-[length:var(--u5-fs-xs)] text-[var(--u5-ink-3)]">
                <span>{d.interface} / {d.filesystem}</span>
                <span>{fmtGb(d.usedGb)} / {fmtGb(d.totalGb)}</span>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
