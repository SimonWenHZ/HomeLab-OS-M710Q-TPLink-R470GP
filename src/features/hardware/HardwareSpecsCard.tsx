import { tr } from "../../i18n/index.ts";
import type { FanTelemetry, HardwareUSBDevice, NetworkSnapshot, StorageDrive } from "../../types/network";
import { netArrayText } from "../../engine/routerIdentity.ts";
import { fmtUptimeZh } from "../../components/v5/UniFiPrimitives";

export function HardwareSpecsCard({
  snap,
  fan,
  nvmeDrive,
  compact,
}: {
  snap: NetworkSnapshot;
  fan: FanTelemetry | undefined;
  nvmeDrive: StorageDrive | undefined;
  compact: boolean;
}) {
  const cores =
    snap.router.cpuCores && snap.router.cpuCores.length > 0
      ? snap.router.cpuCores
      : typeof snap.router.cpuLoadPct === "number"
        ? [snap.router.cpuLoadPct]
        : [];
  const hasMem =
    typeof snap.router.memUsedGb === "number" &&
    typeof snap.router.memTotalGb === "number" &&
    snap.router.memTotalGb > 0;
  const memPct = hasMem ? Math.min(100, (snap.router.memUsedGb! / snap.router.memTotalGb!) * 100) : 0;
  const io = snap.router.hardwareIo;
  // 这台 M93P 的面和背板贴图是按产品照逐孔描的，端口编号/种类以贴图为准：
  // 前面 USB 1、2，背面印着 3、4、5（没有第 6 个），视频一口 DP 一口 VGA。
  const lenovoBox = /lenovo|m93p/i.test(`${snap.router.chassis?.plate ?? ""} ${snap.router.chassis?.model ?? ""}`);
  const portMacCounts: Record<string, number> = {};
  if (io?.lanPorts) {
    for (const pName of Object.values(io.lanPorts)) {
      const key = pName.toUpperCase();
      portMacCounts[key] = (portMacCounts[key] ?? 0) + 1;
    }
  }
  const sensorRows = [
    {
      label: tr("CPU 封装"),
      value: typeof snap.router.tempC === "number" ? `${snap.router.tempC}°C` : "—",
      tone:
        typeof snap.router.tempC !== "number"
          ? "text-[var(--u5-ink-3)]"
          : snap.router.tempC >= 70
            ? "text-[var(--u5-warn)]"
            : "text-[var(--u5-ok)]",
    },
    {
      label: tr("CPU 温度"),
      value: Number.isFinite(fan?.cpuTempC) ? `${fan!.cpuTempC}°C` : "—",
      tone: "text-[var(--u5-ink)]",
    },
    {
      label: tr("主板温度"),
      value: Number.isFinite(fan?.boardTemp1) ? `${fan!.boardTemp1}°C` : "—",
      tone: "text-[var(--u5-ink)]",
    },
    {
      label: tr("供电温度"),
      value: Number.isFinite(fan?.boardTemp2) ? `${fan!.boardTemp2}°C` : "—",
      tone: (fan?.boardTemp2 ?? 0) >= 65 ? "text-[var(--u5-warn)]" : "text-[var(--u5-ink)]",
    },
    {
      label: tr("固态"),
      value: nvmeDrive?.tempC ? `${nvmeDrive.tempC}°C` : "—",
      tone: "text-[var(--u5-ok)]",
    },
    {
      label: tr("PWM 占空比"),
      value:
        fan?.available && fan.mode === "auto" && fan.rpm === 0 && fan.dutyPct === 0
          ? tr("自动停转")
          : fan?.available && Number.isFinite(fan.dutyPct)
            ? `${fan.dutyPct}%`
            : "—",
      tone: "text-[var(--u5-blue)]",
    },
  ];

  // Every xHCI controller pushes a root hub up the tree, and it shows up as a device on
  // the port it sits on. Nothing is plugged into that socket, so treating the hub as a
  // device painted empty ports as 已接入; the sockets are read from real devices only.
  const isHub = (u: HardwareUSBDevice) =>
    (/^8087$/i.test(u.vendorId) && /^80[0-9a-f]{2}$/i.test(u.productId))
    || /hub/i.test(u.name ?? "")
    || /hub/i.test(String((u as { deviceClass?: string }).deviceClass ?? ""));
  const pluggedUsb = (io?.usbDevices ?? []).filter((u) => !u.onboard && !isHub(u));
  const usbPortItem = (s: { portLabel: string; state: string }) => {
    const dev = pluggedUsb.find((u) => u.portLabel === s.portLabel);
    const active = Boolean(dev);
    return {
      label: s.portLabel,
      active,
      detail: dev?.name || (active ? tr("已接入") : tr("空闲")),
    };
  };
  // 前面板四个 USB 单独占第一行，其余接口与板载设备排在第二行。
  type FrontIoBadge = { label: string; active: boolean; detail: string };
  // 按贴图上的编号给牌：槽位只按序号取遥测，插了设备就把设备名带出来。
  const numberedSlotItem = (label: string, i: number): FrontIoBadge => {
    const slot = (io?.usb3Slots ?? [])[i];
    const dev = slot ? pluggedUsb.find((u) => u.portLabel === slot.portLabel) : undefined;
    const active = Boolean(dev);
    return {
      label,
      active,
      detail: dev?.name || (active ? tr("已接入") : slot ? (slot.state === "unknown" ? "—" : tr("空闲")) : tr("—")),
    };
  };
  const frontIoUsbItems: FrontIoBadge[] = lenovoBox
    ? ["USB1", "USB2", "USB3", "USB4", "USB5"].map(numberedSlotItem)
    : [
        ...(io?.usb3Slots ?? []).map(usbPortItem),
        ...(io?.usb2Slots ?? []).map(usbPortItem),
      ];
  // The card reader and the Bluetooth radio are soldered to the board, but neither
  // is "in use" just because it shows up on the internal bus: the reader is idle
  // without media and the radio is off, so both report their real state.
  const onboardBadge = (u: HardwareUSBDevice): FrontIoBadge => {
    const label = u.label || u.name || tr("板载设备");
    const isTF = /tf|transflash|sd/i.test(label) || u.vendorId?.toLowerCase() === "0bda";
    if (isTF) {
      const card = io?.tfCard;
      return card?.inserted
        ? { label, active: true, detail: tr("已插卡 {0}G", Math.round(card.sizeGb ?? 0)) }
        : { label, active: false, detail: tr("未插卡") };
    }
    if (/蓝牙|bluetooth/i.test(label)) return { label, active: false, detail: tr("未启用") };
    return { label, active: true, detail: tr("板载") };
  };
  // This box shows one DisplayPort and one VGA; the reference box keeps the old pair.
  const videoBadges: FrontIoBadge[] = lenovoBox
    ? [
        {
          label: "DP",
          active: io?.dp === "connected",
          detail: io?.dp === "connected" ? tr("已连接") : tr("未接显示器"),
        },
        // 这一版 agent 没有 VGA 遥测字段，只标板载，不猜连接状态。
        { label: "VGA", active: false, detail: tr("板载接口") },
      ]
    : [
        { label: "HDMI", active: io?.hdmi === "connected", detail: io?.hdmi === "connected" ? tr("已连接") : tr("未接显示器") },
        { label: "DisplayPort", active: io?.dp === "connected", detail: io?.dp === "connected" ? tr("已连接") : tr("未接显示器") },
      ];
  const frontIoOtherItems: FrontIoBadge[] = [
    // Devices soldered to the board share the internal bus but no external connector.
    ...(io?.usbDevices ?? []).filter((u) => u.onboard).map(onboardBadge),
    ...videoBadges,
  ];

  const ioBadge = (item: FrontIoBadge) => (
    <span
      key={item.label}
      title={`${item.label} · ${item.detail}`}
      className={`u5-mono inline-flex min-w-0 items-center gap-1.5 rounded-[var(--u5-r-xs)] border px-1.5 py-1 text-[length:var(--u5-fs-xs)] ${
        item.active
          ? "border-[var(--u5-blue)]/40 bg-[var(--u5-selected)] text-[var(--u5-blue)]"
          : "border-[var(--u5-hairline)] bg-[var(--u5-subtle)]/55 text-[var(--u5-ink-3)]"
      }`}
    >
      <span className={`h-1.5 w-1.5 rounded-full ${item.active ? "bg-[var(--u5-ok)]" : "bg-[var(--u5-border)]"}`} />
      <span className="truncate">{item.label}</span>
      {item.active && <span className="truncate opacity-75">{item.detail}</span>}
    </span>
  );
  // A bridge with a single member port has no "distribution": every client behind the
  // access points is learned on that one port, so label it as the LAN side instead.
  const portMacEntries = Object.entries(portMacCounts).sort(([a], [b]) => a.localeCompare(b));
  const singleLANPort = portMacEntries.length === 1 && /^ETH\d+$/i.test(portMacEntries[0][0]);
  const portMacText = portMacEntries
    .map(([p, cnt]) => tr("{0}: {1} 台", singleLANPort ? tr("LAN 桥") : p, cnt))
    .join(" / ");

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2 lg:gap-8 lg:border-t lg:border-[var(--u5-hairline)] lg:pt-6">
      <section className="u5-m-card flex flex-col gap-4 p-4 lg:gap-5 lg:!rounded-none lg:!border-0 lg:!bg-transparent lg:p-0 lg:!shadow-none">
        <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
          <span className="u5-sec-title">{compact ? tr("算力与传感器") : tr("算力、内存与主板传感器")}</span>
          <span className="u5-mono text-[length:var(--u5-fs-sm)] text-[var(--u5-ink-3)]">
            {typeof snap.router.cpuLoadPct === "number"
              ? compact
                ? `${snap.router.cpuLoadPct.toFixed(1)}%`
                : tr("总负载 {0}%{1}", snap.router.cpuLoadPct.toFixed(1), typeof snap.router.load1 === "number" ? ` / Load ${snap.router.load1.toFixed(2)}` : "")
              : "—"}
          </span>
        </div>

        <div className="grid grid-cols-2 gap-x-5 gap-y-2.5 sm:grid-cols-4">
          {cores.map((pct, idx) => (
            <div key={idx} className="flex flex-col gap-1">
              <div className="u5-mono flex items-center justify-between text-[length:var(--u5-fs-xs)]">
                <span className="text-[var(--u5-ink-3)]">Core {idx}</span>
                <span className="font-semibold text-[var(--u5-ink)]">{pct.toFixed(1)}%</span>
              </div>
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--u5-subtle)]">
                <div
                  className="h-full rounded-full bg-[var(--u5-blue)] transition-[width] duration-300"
                  style={{ width: `${Math.max(2, Math.min(100, pct))}%` }}
                />
              </div>
            </div>
          ))}
        </div>

        <div className="flex flex-col gap-2 border-t border-[var(--u5-hairline)] pt-3.5">
          <div className="flex items-center justify-between text-[length:var(--u5-fs-sm)]">
            <span className="font-medium text-[var(--u5-ink)]">{tr("系统内存")}</span>
            <span className="u5-mono text-[var(--u5-ink-2)]">
              {hasMem
                ? `${snap.router.memUsedGb!.toFixed(1)} / ${snap.router.memTotalGb!.toFixed(1)} GB (${memPct.toFixed(0)}%)`
                : "—"}
            </span>
          </div>
          <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--u5-subtle)]">
            <div
              className="h-full rounded-full bg-[var(--u5-ok)] transition-[width] duration-300"
              style={{ width: `${Math.max(2, memPct)}%` }}
            />
          </div>
          {!compact && (
            <div className="u5-mono flex flex-wrap items-center justify-between gap-2 pt-1 text-[length:var(--u5-fs-sm)] text-[var(--u5-ink-3)]">
              <span>
                {tr("活动连接追踪 (Conntrack):")}{" "}
                <strong className="font-medium text-[var(--u5-ink)]">
                  {typeof snap.router.conntrackCount === "number" ? snap.router.conntrackCount.toLocaleString() : "—"}
                </strong>{" "}{tr("条")}
              </span>
              <span>
                {tr("连续运行:")}{" "}<strong className="font-medium text-[var(--u5-ink)]">{fmtUptimeZh(snap.router.uptimeSec)}</strong>
              </span>
            </div>
          )}
        </div>

        <div className="grid grid-cols-3 gap-x-4 gap-y-3 border-t border-[var(--u5-hairline)] pt-3.5">
          {sensorRows.map((s) => (
            <div key={s.label}>
              <div className="text-[length:var(--u5-fs-xs)] text-[var(--u5-ink-3)]">{s.label}</div>
              <div className={`u5-mono mt-0.5 text-[length:var(--u5-fs-md)] font-semibold ${s.tone}`}>{s.value}</div>
            </div>
          ))}
        </div>
      </section>

      <section className="u5-m-card flex flex-col gap-5 p-4 lg:!rounded-none lg:!border-0 lg:!bg-transparent lg:p-0 lg:!shadow-none">
        <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
          <span className="u5-sec-title">{tr("平台规格与接口状态")}</span>
          <span className="u5-mono text-[length:var(--u5-fs-sm)] text-[var(--u5-ink-3)]">
            {snap.router.kernelVersion
              ? /^linux\b/i.test(snap.router.kernelVersion)
                ? snap.router.kernelVersion
                : `Linux ${snap.router.kernelVersion}`
              : "—"}
          </span>
        </div>

        <dl className="grid grid-cols-1 gap-x-3 gap-y-2 text-[length:var(--u5-fs-sm)] min-[380px]:grid-cols-2 md:gap-x-6">
          {[
            [tr("处理器"), snap.router.cpuModel || "—"],
            [tr("温控芯片"), fan?.chip || "—"],
            [tr("网卡阵列"), netArrayText(snap.router.netControllers)],
            [tr("温控阈值"), fan?.readOnly ? tr("由 BIOS/EC 管理") : fan ? tr("{0}°C 起转 / {1}°C 满速", fan.autoStartC, fan.autoFullC) : "40°C / 75°C"],
          ].map(([label, value]) => (
            <div key={label} className="flex min-w-0 flex-col gap-1 border-b border-[var(--u5-hairline)] py-1.5 md:flex-row md:items-center md:justify-between md:gap-2">
              <dt className="shrink-0 text-[var(--u5-ink-3)]">{label}</dt>
              <dd className="u5-mono font-medium text-[var(--u5-ink)] [overflow-wrap:anywhere] md:truncate">{value}</dd>
            </div>
          ))}
        </dl>

        {/* Sits level with the CPU package row in the left card (measured 54.6px gap at >=1024). */}
        <div className="flex flex-col gap-2 border-t border-[var(--u5-hairline)] pt-3 lg:mt-[54.6px]">
          <div className="flex flex-col gap-1 text-[length:var(--u5-fs-sm)] md:flex-row md:items-center md:justify-between md:gap-0">
            <span className="font-medium text-[var(--u5-ink-3)]">{tr("I/O 与网桥 MAC 分布")}</span>
            {portMacEntries.length > 0 && (
              <span className="u5-mono text-[length:var(--u5-fs-xs)] text-[var(--u5-ink-2)]">
                {portMacText}
              </span>
            )}
          </div>
          <div className="flex flex-col gap-1.5">
            {/* Four connectors per row: the six USB ports fill two rows, video follows. */}
            <div className="grid gap-1.5" style={{ gridTemplateColumns: "repeat(4, minmax(0, 1fr))" }}>
              {[...frontIoUsbItems, ...frontIoOtherItems].map(ioBadge)}
            </div>
          </div>
        </div>
      </section>
    </div>
  );
}
