import { memo, useId, type ReactNode } from "react";
import type { ChassisPort, ChassisSpec, EthernetPort, HardwareIOTelemetry } from "../types/network";
import type { DiskPulseSlice } from "../store/diskPulseStore";
import { BRAND_BADGE, BRAND_I_DOT } from "./brandBadge";
import { HDMI_H, HDMI_PATHS, HDMI_W } from "./hdmiWordmark";
// The signed-off front plate, rasterised from the vector art. The 3D scene gives this face
// about 2.6 px/mm, which turns its 0.29 mm silkscreen into fog; the plate keeps its detail
// when it arrives as pixels instead of hairlines.
// Two densities ship: a 3680 px plate for desktop, and a 1024 px one for phones. A phone
// layers this face at 3x DPR inside a 3D transform, and the full plate alone is ~10 MB of
// decoded texture — enough to get the tab killed while it re-rasterises during a drag.
import frontPlateArt from "../assets/m93p-front-plate.png";
import rearPlateArt from "../assets/m93p-rear-plate.png";
import frontPlateArtSmall from "../assets/m93p-front-plate-sm.png";
import rearPlateArtSmall from "../assets/m93p-rear-plate-sm.png";

// Resolved once: the plate density never needs to follow a resize, and a media query here
// keeps the heavy plate out of the phone bundle's decode path entirely.
const smallScreen = typeof window !== "undefined"
  && typeof window.matchMedia === "function"
  && window.matchMedia("(max-width: 820px)").matches;

// Geometry lives in millimetres of the real case: a panel viewBox is its own width and
// height, the lid is the inset lid area, so every glyph is measured instead of stretched.

const caption = (text: string, y: number, size = 2.2) => (
  <text y={y} fontSize={size} fill="#c9ccd1" letterSpacing="0.28" textAnchor="middle">
    {text}
  </text>
);

// A lid is not a rounded rectangle here: the four vertical edges are cut into eight flat
// facets each, so the plan outline has to be built from those very vertices — four straight
// sides plus four eight-facet corners — or its corners bulge up to 0.9 mm over the flanks.
const planOutline = (w: number, d: number, r: number, facets = 8) => {
  const step = Math.PI / 2 / facets;
  const corners: Array<[number, number, number]> = [
    [w - r, r, -Math.PI / 2],
    [w - r, d - r, 0],
    [r, d - r, Math.PI / 2],
    [r, r, Math.PI],
  ];
  let path = `M${r} 0`;
  for (const [cx, cy, from] of corners) {
    for (let i = 1; i <= facets; i += 1) {
      const a = from + i * step;
      path += `L${(cx + r * Math.cos(a)).toFixed(3)} ${(cy + r * Math.sin(a)).toFixed(3)}`;
    }
  }
  return `${path}Z`;
};

// Silkscreen is printed in panel millimetres, one pass over every opening, so the marks
// sit clear of the shells instead of being squeezed into each port's own 18-unit box.
const silk = "#b6bcc4";

const glyphInk = { fill: "none", stroke: "#b0b6bc", strokeWidth: 0.29, strokeLinecap: "round" as const };

/** Engraved microphone: capsule, cradle arc and foot, printed under the hole. */
function MicGlyph({ y }: { y: number }) {
  return (
    <g transform={`translate(0 ${y})`} {...glyphInk}>
      <rect x={-0.413} y={-0.9} width={0.827} height={1.6} rx={0.413} />
      <path d="M-0.9 -0.1A0.9 0.9 0 0 0 0.9 -0.1" />
      <path d="M0 0.8V1.3M-0.467 1.3H0.467" />
    </g>
  );
}

/** Engraved headphones: headband arc with a cup on each side. */
function HeadphoneGlyph({ y }: { y: number }) {
  return (
    <g transform={`translate(0 ${y})`} {...glyphInk}>
      <path d="M-0.867 0.233V-0.233A0.867 0.867 0 0 1 0.867 -0.233V0.233" />
      <rect x={-1.187} y={-0.033} width={0.52} height={0.867} rx={0.227} />
      <rect x={0.667} y={-0.033} width={0.52} height={0.867} rx={0.227} />
    </g>
  );
}

// DisplayPort's own single-letter art, in the units it was drawn in. The ring prints in silk
// and the P is knocked out of it, so the letter reads as panel colour and its counter as silk;
// the ring's bottom stops at the P's stem, exactly like the print on the machine's back.
const DP_W = 1.43;
const DP_H = 1.7;
const DP_UNIT_W = 1150;
const DP_UNIT_H = 1100;

function DpMark() {
  return (
    <g transform={`scale(${DP_W / DP_UNIT_W} ${DP_H / DP_UNIT_H})`} fill={silk}>
      <path fillRule="evenodd" d="M74.8 74.8H600A475.2 475.2 0 0 1 600 1025.2H74.8ZM224.5 224.5H600A325.5 325.5 0 0 1 600 875.5H349V1025.2H224.5Z" />
      <path d="M349 349H600A201 201 0 0 1 600 751H349Z" />
    </g>
  );
}

/** The official HDMI wordmark, outlined, so the letters are the real shape and not a font guess. */
function HdmiMark() {
  return (
    <g fill={silk}>
      {HDMI_PATHS.map((d, i) => <path key={i} d={d} />)}
    </g>
  );
}

/** One node on top over two nodes below; the bar spans the two lower squares exactly. */
function NetGlyph() {
  const box = { fill: silk };
  return (
    <>
      <rect x={-0.575} y={-3.35} width={1.15} height={1.15} rx={0.1} {...box} />
      <rect x={-0.11} y={-2.25} width={0.22} height={0.45} {...box} />
      <rect x={-1.7} y={-1.85} width={3.4} height={0.22} {...box} />
      <rect x={-1.11} y={-1.68} width={0.22} height={0.5} {...box} />
      <rect x={0.89} y={-1.68} width={0.22} height={0.5} {...box} />
      <rect x={-1.7} y={-1.2} width={1.15} height={1.15} rx={0.1} {...box} />
      <rect x={0.55} y={-1.2} width={1.15} height={1.15} rx={0.1} {...box} />
    </>
  );
}

/** Centre pin is + (solid dot, left), barrel is - (open ring, right). */
function DcMark() {
  return (
    <>
      <circle cx={-1.5} cy={0} r={0.32} fill={silk} />
      <rect x={-1.15} y={-0.11} width={2.1} height={0.22} fill={silk} />
      <circle cx={1.3} cy={0} r={0.45} fill="none" stroke={silk} strokeWidth={0.2} />
    </>
  );
}

/**
 * Prints whatever the opening carries, one hairline grey pass, in panel millimetres.
 * Every mark is centred on one printed line, so the row reads as a single strip of print.
 */
// ---- ThinkCentre front plate --------------------------------------------
// The real front is two materials in one plane: a bead-blasted charcoal shell on
// the left, a hex-staggered perforated vent cover on the right, a red Lenovo strip
// clamped between them and the wordmark printed straight onto the mesh.
const STRIP_X = 100.7;
const STRIP_W = 7.1;
const STRIP_Y = 13.4;
const MESH_R = 1.58;
const MESH_X = 4.2;
const MESH_Y = 3.8;
const BRAND = { x: 135.1, y: 3.9, w: 26.8, h: 9.4 };
// Front HDD lamp: round bore above which the drive cylinder is printed upright.
const HDD_LAMP = { x: 26.45, y: 23.6, r: 0.46 };

const isLenovoFace = (spec: ChassisSpec) =>
  /lenovo/i.test(spec.plate ?? "") || /m93p/i.test(spec.model ?? "");

function LenovoFrontPlate({ spec, hasHdd, online, still }: { spec: ChassisSpec; hasHdd: boolean; online: boolean; still?: boolean }) {
  const uid = useId().replace(/:/g, "");
  const H = spec.heightMm;
  const W = spec.widthMm;
  const holes: ReactNode[] = [];
  const meshL = STRIP_X + 3.6;
  for (let row = 0; 2.7 + row * MESH_Y < H + MESH_R; row += 1) {
    const cy = 2.7 + row * MESH_Y;
    const off = (row % 2) * MESH_X * 0.5;
    for (let col = 0; meshL + col * MESH_X + off < W + MESH_R; col += 1) {
      holes.push(
        <circle key={`${row}-${col}`} cx={meshL + col * MESH_X + off} cy={cy} r={MESH_R}
          fill="#06070a" />,
      );
    }
  }
  return (
    <g>
      <defs>
        <linearGradient id={`${uid}-plate`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#36383b" />
          <stop offset="0.18" stopColor="#343639" />
          <stop offset="0.6" stopColor="#2f3134" />
          <stop offset="1" stopColor="#1d1f21" />
        </linearGradient>
        <linearGradient id={`${uid}-strip`} x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor="#d4271f" />
          <stop offset="0.5" stopColor="#bb1c19" />
          <stop offset="1" stopColor="#a4150f" />
        </linearGradient>
        <linearGradient id={`${uid}-brand`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#f4f7fa" />
          <stop offset="0.5" stopColor="#d6dbe0" />
          <stop offset="1" stopColor="#a2a8af" />
        </linearGradient>
        <linearGradient id={`${uid}-metshade`} x1="0" y1="0" x2="0.25" y2="1">
          <stop offset="0" stopColor="#000" stopOpacity="0.20" />
          <stop offset="0.35" stopColor="#000" stopOpacity="0.02" />
          <stop offset="1" stopColor="#000" stopOpacity="0.16" />
        </linearGradient>
        <clipPath id={`${uid}-meshclip`}>
          <rect x={STRIP_X} y={0} width={W - STRIP_X} height={H} />
        </clipPath>
      </defs>
      <rect x={0} y={0} width={STRIP_X} height={H} fill={`url(#${uid}-plate)`} />
      <rect x={STRIP_X} y={0} width={W - STRIP_X} height={H} fill="#43474c" />
      <g clipPath={`url(#${uid}-meshclip)`}>
        <rect x={STRIP_X} y={0} width={W - STRIP_X} height={H} fill={`url(#${uid}-metshade)`} />
        {holes}
      </g>
      <rect x={STRIP_X} y={STRIP_Y} width={STRIP_W} height={H - STRIP_Y} fill={`url(#${uid}-strip)`} />
      <text transform={`translate(${STRIP_X + STRIP_W / 2} ${(STRIP_Y + H) / 2}) rotate(-90)`}
        textAnchor="middle" dominantBaseline="central" fill="#fff" fillOpacity={0.9}
        fontSize={4.2} fontWeight="700" fontFamily="Arial, Helvetica, sans-serif">
        Lenovo
      </text>
      {/* The badge is a bespoke narrow heavy oblique with a red i-dot; it is carried
          as a bitmap traced from the product photo so the letterforms match exactly. */}
      <image href={BRAND_BADGE} x={BRAND.x} y={BRAND.y} width={BRAND.w} height={BRAND.h}
        preserveAspectRatio="none" />
      {/* The i-dot is a lamp wired to the power lamp: lit while the box is up. */}
      <circle cx={BRAND.x + BRAND_I_DOT.dx} cy={BRAND.y + BRAND_I_DOT.dy} r={BRAND_I_DOT.r}
        fill={online ? "#e2241c" : "#5a1410"} />
      {online && !still && (
        <circle cx={BRAND.x + BRAND_I_DOT.dx} cy={BRAND.y + BRAND_I_DOT.dy} r={BRAND_I_DOT.r * 1.8}
          fill="#e2241c" opacity={0.3} className="bk-pulse" style={{ animationDuration: "2.6s" }} />
      )}
      {hasHdd || (
        <>
          <g {...glyphInk} transform={`translate(${HDD_LAMP.x} ${HDD_LAMP.y - 3.4})`}>
            <ellipse cx={0} cy={-1.25} rx={0.95} ry={0.36} />
            <path d="M-0.95 -1.25V1.25A0.95 0.36 0 0 0 0.95 1.25V-1.25" />
            <path d="M-0.95 -1.25A0.95 0.36 0 0 1 0.95 -1.25" />
          </g>
          <circle cx={HDD_LAMP.x} cy={HDD_LAMP.y} r={HDD_LAMP.r + 0.16} fill="#101113" stroke="#767b81" strokeWidth={0.24} />
          <circle cx={HDD_LAMP.x} cy={HDD_LAMP.y} r={HDD_LAMP.r} fill="#05060a" />
          <circle cx={HDD_LAMP.x} cy={HDD_LAMP.y} r={HDD_LAMP.r - 0.34} fill="#3a1412" />
        </>
      )}
      <rect x={0} y={0} width={W} height={0.5} fill="#a3a7ac" opacity={0.2} />
      <rect x={0} y={H - 0.5} width={W} height={0.5} fill="#000" opacity={0.55} />
    </g>
  );
}

/** SuperSpeed mark printed over a USB 3.0 opening: the SS pair plus the trident. */
function UsbMark({ y, battery }: { y: number; battery?: boolean }) {
  return (
    <g transform={`translate(0 ${y})`} {...glyphInk}>
      <text x={-3.5} y={0.75} fontSize={2.1} fontWeight="700" fill="#a6adb5" stroke="none"
        textAnchor="middle" fontFamily="Arial, Helvetica, sans-serif">
        SS
      </text>
      <g transform="translate(0.35 0)">
        <path d="M-1.55 0H1.18" />
        <path d="M-0.85 0L-0.1 -0.95H0.62" />
        <path d="M-0.35 0L0.4 0.95H1.0" />
        <circle cx={-1.55} cy={0} r={0.26} />
        <rect x={-1.25} y={-0.2} width={0.45} height={0.4} rx={0.08} />
        {/* Each branch ends in a small right-pointing arrowhead, as on the real mark. */}
        <path d="M1.18 -0.26L1.72 0L1.18 0.26Z" fill="#b0b6bc" stroke="none" />
        <path d="M0.62 -1.21L1.16 -0.95L0.62 -0.69Z" fill="#b0b6bc" stroke="none" />
        <path d="M1.0 0.69L1.54 0.95L1.0 1.21Z" fill="#b0b6bc" stroke="none" />
      </g>
      {battery && (
        <g transform="translate(3.3 0)">
          <rect x={-1.05} y={-0.62} width={2.1} height={1.24} rx={0.22} />
          <path d="M1.05 -0.26H1.42V0.26H1.05" />
          {/* The plus sits inside the cell on its positive (right) side. */}
          <path d="M0.58 -0.32V0.32M0.26 0H0.9" />
        </g>
      )}
    </g>
  );
}

function SilkMark({ p }: { p: ChassisPort }) {
  const line = p.y + 9.6;
  switch (p.kind) {
    case "jack":
      return /mic|麦|MIC/.test(p.label ?? "") ? (
        <g transform={`translate(${p.x} ${p.y - 5.6}) scale(1.12)`} {...glyphInk}>
          <rect x={-0.413} y={-0.95} width={0.827} height={1.7} rx={0.413} />
          <path d="M-0.92 -0.05A0.92 0.92 0 0 0 0.92 -0.05" />
          <path d="M0 0.87V1.5" />
        </g>
      ) : (
        <g transform={`translate(${p.x} ${p.y - 5.5}) scale(1.12)`} {...glyphInk}>
          <HeadphoneGlyph y={0} />
        </g>
      );
    case "power":
      return (
        <g transform={`translate(${p.x - 7.9} ${p.y - 5.5}) scale(0.98)`} {...glyphInk}>
          <path d="M0 -1.45V-0.5" />
          <path d="M-0.72 -1.05A1.35 1.35 0 1 0 0.72 -1.05" />
        </g>
      );
    case "dp":
      return <g transform={`translate(${p.x - DP_W / 2} ${line - DP_H / 2})`}><DpMark /></g>;
    case "hdmi":
      return <g transform={`translate(${p.x - HDMI_W / 2} ${line - HDMI_H / 2})`}><HdmiMark /></g>;
    case "rj45":
      return <g transform={`translate(${p.x} ${line + 1.7})`}><NetGlyph /></g>;
    case "dc":
      return <g transform={`translate(${p.x - 4.0} ${line})`}><DcMark /></g>;
    case "reset":
      return <path d={`M${p.x - 0.95} ${line + 0.48}A0.95 0.95 0 0 1 ${p.x + 0.95} ${line + 0.48}`}
        fill="none" stroke={silk} strokeWidth={0.34} />;
    default:
      return null;
  }
}

function UsbShell({ active }: { active?: boolean }) {
  return (
    <>
      <rect x={-7} y={-3.3} width={14} height={6.6} rx={0.7} fill="#090a0c" stroke="#5f6267" strokeWidth={0.35} />
      <rect x={-6.2} y={-2.6} width={12.4} height={5.2} rx={0.35} fill="#101114" />
      <rect x={-5.9} y={-1.5} width={11.8} height={2.8} rx={0.16}
        fill="#0a0b0e" stroke="#22252a" strokeWidth={0.12} />
      {[0, 1, 2, 3].map((i) => (
        <rect key={i} x={-4.7 + i * 2.6} y={-0.6} width={1.0} height={0.7} rx={0.1} fill="#5d4a20" opacity={0.7} />
      ))}
      {active && <rect x={-7} y={-3.3} width={14} height={6.6} rx={0.7} fill="none" stroke="#52e6ff" strokeWidth={0.5} />}
    </>
  );
}

function Rj45({ port, online }: { port?: EthernetPort; online: boolean }) {
  const up = online && !!port && port.status.startsWith("up");
  const fast = (port?.speedMbps ?? 0) >= 2500;
  const fastColor = fast ? "#46e3fc" : "#e8c34a";
  return (
    <>
      <rect x={-8} y={-6.8} width={16} height={13.6} rx={0.5} fill="#c8cbcf" stroke="#6d7075" strokeWidth={0.3} />
      <rect x={-6.6} y={-5.4} width={13.2} height={10.6} rx={0.35} fill="#0b0c0e" />
      {Array.from({ length: 8 }, (_, i) => (
        <rect key={i} x={-5.6 + i * 1.45} y={-2.2} width={0.62} height={4.4} rx={0.12} fill="#8f7634" />
      ))}
      <rect x={-5.9} y={-5.1} width={2.3} height={1.5} rx={0.2} fill={up ? "#35d06a" : "#12331f"} />
      <rect x={3.6} y={-5.1} width={2.3} height={1.5} rx={0.2} fill={up ? fastColor : "#2a2a18"} />
    </>
  );
}

function Port({ p, io, ports, online, still, compact, compactScale }: {
  p: ChassisPort;
  io?: HardwareIOTelemetry;
  ports: EthernetPort[];
  online: boolean;
  still?: boolean;
  compact?: boolean;
  /** 小图上个别端口要单独放大时用（图例里的电源键放大一倍）。 */
  compactScale?: number;
}) {
  const eth = p.kind === "rj45" ? ports.find((x) => x.id.toUpperCase() === p.id.toUpperCase()) : undefined;
  const usbIndex = Number(p.id.match(/(\d+)\s*$/)?.[1] ?? "0") - 1;
  const usbSlot = p.kind === "usb3" ? io?.usb3Slots?.[usbIndex] : p.kind === "usb2" ? io?.usb2Slots?.[usbIndex] : undefined;
  const busy = (io?.diskActiveMBs ?? 0) > 0;
  switch (p.kind) {
    case "usb3":
    case "usb2":
      return (
        <>
          <UsbShell active={usbSlot?.state === "connected"} />
          {compact ? caption("SS", 4.9, 1.7) : <><UsbMark y={-5.9} battery={usbIndex === 1} />{caption(String(usbIndex + 1), 6.8, 2.2)}</>}
        </>
      );
    case "power":
      // Dark key cap seated in a bright metal ring; the only light is the small
      // lamp at the centre, green while the router is up.
      return (
        <g transform={compact ? `scale(${compactScale ?? 0.46})` : undefined}>
          <circle r={6.35} fill="#0a0b0d" stroke="#8d9298" strokeWidth={0.4} />
          <circle r={5.85} fill="url(#spec-key)" />
          <path d="M-2.4 -4.9A5.8 5.8 0 0 0 -4.9 2.2" stroke="#d2d8df" strokeWidth={0.9} fill="none" opacity={0.22} />
          <path d="M-4.4 3.5A5.6 5.6 0 0 0 3.9 3.9" stroke="#b9c0c8" strokeWidth={0.7} fill="none" opacity={0.18} />
          <circle r={0.8} fill={online ? "#4dff86" : "#1b2a20"} />
          {online && !still && (
            <circle r={0.8} fill="#4dff86" opacity={0.45} className="bk-pulse" style={{ animationDuration: "2.6s" }} />
          )}
        </g>
      );
    case "hdd":
      return (
        <>
          <circle r={0.85} fill="#1a0a0a" stroke="#3a1f1f" strokeWidth={0.12} />
          <circle r={0.62} fill={busy ? "#ff3b30" : "#3a1412"} />
          {busy && !still && <circle r={1.5} fill="#ff3b30" opacity={0.35} className="bk-pulse" />}
        </>
      );
    case "mic":
      return (
        <>
          <circle r={0.72} fill="#05060a" stroke="#4a4d52" strokeWidth={0.2} />
          <MicGlyph y={3.1} />
        </>
      );
    case "rj45":
      return (
        <>
          <Rj45 port={eth} online={online} />
        </>
      );
    case "dp":
      return (
        <>
          {/* 17.4 x 6.1 mm off the rear render: 45 degree cut at the bottom left, small radius top
              left, and a square right end with 1 mm corners — not the half-round the DP shell has. */}
          <path d="M-8.0 -3.05H7.8A1.0 1.0 0 0 1 8.8 -2.05V2.05A1.0 1.0 0 0 1 7.8 3.05H-6.1L-8.6 0.55V-2.45A0.6 0.6 0 0 1 -8.0 -3.05Z"
            fill="#08090b" stroke="#a7acb1" strokeWidth={0.32} />
          <rect x={-6.9} y={-1.45} width={11.8} height={2.3} fill="#131417" />
        </>
      );
    case "hdmi":
      return (
        <>
          {/* 14.6 x 5.4 mm: full width across the top, sides run down then chamfer in to 10.2 mm. */}
          <path d="M-6.6 -2.7H6.6A0.7 0.7 0 0 1 7.3 -2.0V0.5L5.1 2.7H-5.1L-7.3 0.5V-2.0A0.7 0.7 0 0 1 -6.6 -2.7Z"
            fill="#08090b" stroke="#a7acb1" strokeWidth={0.32} />
          <rect x={-5.4} y={-1.2} width={10.8} height={2} fill="#131417" />
        </>
      );
    case "dc":
      return (
        <>
          <circle r={2.25} fill="#111214" stroke="#7a7d82" strokeWidth={0.4} />
          <circle r={1.55} fill="#050608" />
          <circle r={0.42} fill="#8f7634" />
        </>
      );
    case "reset":
      return (
        <>
          {/* Pinhole the size of the front-panel mic, with the printed arch beneath it. */}
          <circle r={0.72} fill="#05060a" stroke="#4a4d52" strokeWidth={0.2} />
        </>
      );
    case "jack":
      // Two 3.5 mm sockets on the front: bright seating ring, dark barrel, dark bore.
      return (
        <g transform={compact ? "scale(.72)" : undefined}>
          <circle r={3.05} fill="#101113" stroke="#45484c" strokeWidth={0.32} />
          <circle r={2.74} fill="#0b0c0e" />
          <circle r={2.36} fill="none" stroke="#b9bec4" strokeWidth={0.76} opacity={0.85} />
          <circle r={1.96} fill="#050608" />
          <path d="M-1.7 -1.25A2.15 2.15 0 0 1 0.35 -2.15" stroke="#e2e6ea" strokeWidth={0.26} fill="none" opacity={0.6} />
        </g>
      );
    case "tf":
      return (
        <>
          <rect x={-0.7} y={-5.2} width={1.5} height={10.4} rx={0.25} fill="#05060a" stroke="#4a4d52" strokeWidth={0.2} />
          <rect x={-0.4} y={-4.4} width={0.9} height={8.8} rx={0.15} fill="#1b1c1f" />
        </>
      );
    case "console":
    case "sim":
      return (
        <>
          <rect x={-4.6} y={-2.4} width={9.2} height={4.8} rx={0.4} fill="#08090b" stroke="#4d5055" strokeWidth={0.28} />
          {caption(p.label ?? (p.kind === "sim" ? "SIM" : "CONSOLE"), 5.2, 1.9)}
        </>
      );
    default:
      return null;
  }
}

type PanelProps = {
  spec: ChassisSpec;
  front: boolean;
  ports: EthernetPort[];
  io?: HardwareIOTelemetry;
  online: boolean;
  /** 硬盘灯：run 时连续爆闪（10 Hz），只在轻载单脉冲时点一下。 */
  diskPulse?: DiskPulseSlice;
  still?: boolean;
  artPrefix?: string;
};

// One connector on its own, for the front-panel chips beside the drawing.
export function SpecPortIcon({ p, ports = [], io, online, iconScale }: {
  p: ChassisPort;
  ports?: EthernetPort[];
  io?: HardwareIOTelemetry;
  online: boolean;
  /** 图例小图上的放大倍率，缺省沿用各端口自己的紧凑比例。 */
  iconScale?: number;
}) {
  return (
    <svg className="bk-io" viewBox="-9 -7 18 14" aria-hidden="true" fill="#f4f5f6">
      <Port p={p} io={io} ports={ports} online={online} still compact compactScale={iconScale} />
    </svg>
  );
}


// Rear panel of the M93p, measured off the product photo (1599 x 494 px, 8.665 px/mm
// across, 8.46 px/mm down). Left to right: two rows of vent bars, the yellow Lenovo
// square socket, two DisplayPorts, four USB 3.0 ports printed 6..3 right to left, the pair
// of DB9 serial ports on the upper row, the RJ45 with its two lamps, and the headphone
// jack at the far right.
const REAR_M93P = {
  grille: {
    xs: [11.89, 13.04, 14.2, 15.35, 16.39, 16.85, 17.31, 18.58, 19.73, 20.89, 21.93, 23.08, 23.77, 25.27,
      26.31, 27.47, 28.51, 29.66, 30.35, 31.28, 32.31, 33.47, 34.62, 35.66, 36.81, 37.85, 39.01, 40.05,
      41.2, 42.35, 43.39, 44.09, 45.12, 46.28, 47.32, 48.47, 49.97, 50.66, 51.82, 52.86, 54.01, 55.16,
      56.43, 57.36, 58.4, 59.55, 60.59, 61.74, 62.9, 63.94, 65.09, 66.13, 67.28, 68.44, 69.47, 70.63,
      71.67, 72.82, 73.98] as const,
    bar: 0.7,
    rows: [[4.4, 9.9], [11.1, 16.8]] as const,
  },
  power: { x: 22.75, y: 24.55, w: 11.1, h: 4.9 },
  dp: [42.95, 83.9] as const,
  usb: [65.0, 102.85, 120.1, 137.2] as const,
  usbNo: ["6", "5", "4", "3"] as const,
  serial: [{ x: 113.9, y: 9.9, no: "1", nx: 127.2 }] as const,
  lan: { x: 154.8, y: 26.05, w: 15.8, h: 9.3, label: "WAN" },
  nic: { x: 148.3, y: 9.5, w: 15.8, h: 9.3, nx: 158.2, label: "LAN" },
  lock: { x: 169.3, y: 22.7, r: 3.05 },
  screw: { x: 83.0, y: 14.1, r: 2.9 },
  holes: [
    { x: 7.2, y: 7.9, r: 1.7 },
    { x: 5.4, y: 20.6, r: 1.9 },
    { x: 171.1, y: 8.2, r: 2.0 },
  ] as const,
};

const rearInk = "#c3c9d0";

// The front of this box, as signed off on the product photo: power button, the two USB 3
// ports numbered 1 and 2, and the microphone and headphone sockets between them. The port
// row in site.json still lists a single audio socket parked out on the mesh, which the
// drawing ignores. Coordinates are millimetres off the product photo (5.106 px/mm).
export const M93P_FRONT_PORTS: ChassisPort[] = [
  { id: "Power", kind: "power", x: 12.95, y: 21.0 },
  { id: "USB1", kind: "usb3", x: 42.9, y: 21.35 },
  { id: "MIC", kind: "jack", x: 57.5, y: 22.0, label: "MIC" },
  { id: "JACK", kind: "jack", x: 70.5, y: 22.0 },
  { id: "USB2", kind: "usb3", x: 85.75, y: 21.5 },
];

// What this box really carries on its back, read off the plate artwork traced from the
// product photo (all coordinates in the plate's own 179 x 34.5 mm viewBox): the square
// power jack, one DisplayPort, three USB 3 ports numbered 4, 3 and 5, the VGA socket, and
// the two RJ45s — the added card's port sits up on the upper row and carries LAN, the
// onboard one sits in the bottom row and carries WAN. The bitmap draws all of it, so the
// hit targets come from this list rather than from the stale port row in site.json.
type M93PRearPort = { id: string; x: number; y: number; w: number; h: number; label?: string };

export const M93P_REAR_PORTS: M93PRearPort[] = [
  { id: "DC", x: 22.68, y: 29.04, w: 12.31, h: 6.66, label: "DC" },
  { id: "DP1", x: 42.87, y: 28.55, w: 16.65, h: 6.70, label: "DP" },
  { id: "USB4", x: 64.88, y: 27.53, w: 13.40, h: 5.99, label: "4" },
  { id: "USB3", x: 87.21, y: 27.55, w: 13.33, h: 5.96, label: "3" },
  { id: "LAN", x: 113.18, y: 12.20, w: 14.85, h: 13.20, label: "LAN" },
  { id: "VGA", x: 112.87, y: 27.92, w: 14.84, h: 8.12, label: "VGA" },
  { id: "WAN", x: 140.62, y: 22.95, w: 14.85, h: 13.20, label: "WAN" },
  { id: "USB5", x: 159.47, y: 27.44, w: 13.33, h: 5.96, label: "5" },
];

// The cables this face actually carries, at the real socket centres: the square Lenovo
// power plug seated in its socket, the LAN lead off the upper-row port and the WAN lead
// off the bottom-row one. site.json still lists the reference box's old port row, so the
// 3D shell hangs its cords off these positions instead of off that list.
export const M93P_LEADS: ChassisPort[] = [
  { id: "DC-20V", kind: "dc-square", x: 22.68, y: 29.04, label: "DC" },
  { id: "ETH1", kind: "rj45", x: 113.18, y: 10.60, label: "LAN" },
  { id: "ETH0", kind: "rj45", x: 140.62, y: 20.40, label: "WAN" },
];

export function RearDp({ x, y }: { x: number; y: number }) {
  return (
    <g transform={`translate(${x} ${y}) scale(.95)`}>
      <path d="M-8.0 -3.05H7.8A1.0 1.0 0 0 1 8.8 -2.05V2.05A1.0 1.0 0 0 1 7.8 3.05H-6.1L-8.6 0.55V-2.45A0.6 0.6 0 0 1 -8.0 -3.05Z"
        fill="#232427" stroke="#7d838a" strokeWidth={0.26} />
      <path d="M-6.6 -2.05H7.0A0.6 0.6 0 0 1 7.6 -1.45V1.55A0.6 0.6 0 0 1 7.0 2.15H-6.6L-7.5 0.7V-1.5A0.6 0.6 0 0 1 -6.6 -2.05Z"
        fill="#08090b" />
      {[-5.4, -4.5, -3.6, -2.7, -1.8, -0.9, 0, 0.9, 1.8, 2.7, 3.6, 4.5, 5.4, 6.3].map((dx) => (
        <rect key={dx} x={dx} y={-0.55} width={0.26} height={1.1} fill="#55585d" opacity={0.75} />
      ))}
    </g>
  );
}

export function RearUsb({ x, y, no }: { x: number; y: number; no: string }) {
  return (
    <g transform={`translate(${x} ${y})`}>
      <rect x={-6.6} y={-2.95} width={13.2} height={5.9} rx={0.5}
        fill="#0d0e11" stroke="#c8ced4" strokeWidth={0.55} />
      <rect x={-5.75} y={-2.42} width={11.5} height={4.84} rx={0.25} fill="#050608" />
      <rect x={-5.3} y={-1.95} width={10.6} height={1.15} rx={0.15} fill="#1d2024" />
      <rect x={-5.75} y={1.55} width={11.5} height={0.5} fill="#2b2e33" opacity={0.75} />
      {[-3.9, -2.05, -0.2, 1.65, 3.5].map((dx) => (
        <rect key={dx} x={dx} y={0.3} width={1.25} height={0.68} rx={0.12} fill="#a08a44" />
      ))}
      <text y={4.75} textAnchor="middle" fontSize={1.6} fill={rearInk} fontFamily="Arial, Helvetica, sans-serif">{no}</text>
    </g>
  );
}

export function RearLan({ x, y, w, h, online, still }: { x: number; y: number; w: number; h: number; online: boolean; still?: boolean }) {
  return (
    <g transform={`translate(${x} ${y})`}>
      <rect x={-w / 2} y={-h / 2} width={w} height={h} rx={0.35}
        fill="#0b0c0e" stroke="#c3c9d0" strokeWidth={0.5} />
      <rect x={-w / 2 + 0.9} y={-h / 2 + 1.3} width={w - 1.8} height={h - 1.9} fill="#050608" />
      {/* The photo shows the speed lamp to the left of the link lamp. */}
      <rect x={-w / 2 + 1.3} y={-h / 2 + 0.35} width={2.5} height={0.9} fill={online ? "#ffd24d" : "#3f3a26"} />
      <rect x={w / 2 - 3.8} y={-h / 2 + 0.35} width={2.5} height={0.9} fill={online ? "#4dff86" : "#26402f"} />
      <rect x={-3.1} y={-h / 2 + 2.9} width={6.2} height={1.5} fill="#1e2126" />
      {[-3.6, -2.6, -1.6, -0.6, 0.4, 1.4, 2.4, 3.4].map((dx) => (
        <rect key={dx} x={dx} y={2.35} width={0.5} height={2.1} fill="#6f5f34" opacity={0.85} />
      ))}
      {online && !still && <circle r={1.4} fill="#4dff86" opacity={0.25} className="bk-pulse" style={{ animationDuration: "3.4s" }} />}
    </g>
  );
}

function LenovoRearPlate({ online, still }: { online: boolean; still?: boolean }) {
  const uid = useId().replace(/:/g, "");
  const R = REAR_M93P;
  const bars: ReactNode[] = [];
  for (const [y0, y1] of R.grille.rows) {
    for (const x of R.grille.xs) {
      bars.push(<rect key={`${y0}-${x}`} x={x} y={y0} width={R.grille.bar} height={y1 - y0}
        rx={R.grille.bar / 2} fill="#050607" stroke="#202226" strokeWidth={0.12} />);
    }
  }
  return (
    <g>
      <defs>
        <linearGradient id={`${uid}-flank`} x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor="#0a0b0d" stopOpacity="0.45" />
          <stop offset="1" stopColor="#0a0b0d" stopOpacity="0" />
        </linearGradient>
        <linearGradient id={`${uid}-rear`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#36373a" />
          <stop offset="0.5" stopColor="#2f3033" />
          <stop offset="1" stopColor="#242528" />
        </linearGradient>
      </defs>
      {/* The lid edge sits above the plate, which is a flat inset face with a darker rim. */}
      <rect x={0} y={0} width={179} height={0.95} fill="#0c0d0f" />
      <rect x={0} y={0.95} width={179} height={33.55} fill="#2b2c2f" />
      <rect x={0.55} y={1.5} width={177.9} height={32.5} rx={1.1} fill={`url(#${uid}-rear)`} />
      {/* The shell's left flank reads as a recessed band on the photo, running full height. */}
      <rect x={0.55} y={1.5} width={10.9} height={32.5} rx={1.1} fill="#333438" />
      <rect x={0.55} y={1.5} width={10.9} height={32.5} rx={1.1} fill="#0a0b0d" opacity={0.28} />
      <rect x={10.55} y={1.5} width={1.6} height={32.5} fill={`url(#${uid}-flank)`} />
      {bars}
      <rect x={0.55} y={32.6} width={177.9} height={1.4} fill="#0a0b0d" opacity={0.45} />
      <g>
        <rect x={-5.55} y={-2.45} width={11.1} height={4.9} rx={0.65} fill="#c9a02a" stroke="#e8c84e" strokeWidth={0.25}
          transform={`translate(${R.power.x} ${R.power.y})`} />
        <rect x={-4.2} y={-1.65} width={8.4} height={3.3} rx={0.25} fill="#15150f"
          transform={`translate(${R.power.x} ${R.power.y})`} />
        <rect x={-2.25} y={-1.15} width={4.5} height={2.3} rx={0.15} fill="#d9b53a"
          transform={`translate(${R.power.x} ${R.power.y})`} />
        <rect x={-4.5} y={-1.5} width={2.1} height={3.0} rx={0.15} fill="#0a0a08"
          transform={`translate(${R.power.x} ${R.power.y})`} />
      </g>
      {R.dp.map((x) => <RearDp key={x} x={x} y={24.3} />)}
      {R.usb.map((x, i) => <RearUsb key={x} x={x} y={23.75} no={R.usbNo[i]} />)}
      <RearLan {...R.lan} online={online} still={still} />
      {/* Second LAN comes from the add-in card and takes the socket labelled 2. */}
      <RearLan x={R.nic.x} y={R.nic.y} w={R.nic.w} h={R.nic.h} online={online} still={still} />
      {[-11.6, 11.6].map((dx) => (
        <g key={`bracket${dx}`} transform={`translate(${R.nic.x + dx} ${R.nic.y})`}>
          <circle r={1.75} fill="#4c5057" stroke="#26282c" strokeWidth={0.3} />
          <circle r={1.1} fill="#5b6067" opacity={0.65} />
          <rect x={-0.95} y={-0.18} width={1.9} height={0.36} rx={0.1} fill="#1c1d20" />
          <rect x={-0.18} y={-0.95} width={0.36} height={1.9} rx={0.1} fill="#1c1d20" />
        </g>
      ))}
      <text x={R.nic.nx} y={R.nic.y - 3.4} textAnchor="middle" fontSize={2.0} fill={rearInk} stroke="none"
        fontFamily="Arial, Helvetica, sans-serif">2</text>
      {/* Role marks for this box: the add-in card up top is LAN, the stock port below is WAN. */}
      <g fill={rearInk} stroke="none" fontSize={1.9} textAnchor="middle"
        fontFamily="Arial, Helvetica, sans-serif" letterSpacing={0.18}>
        <text x={R.nic.x} y={R.nic.y + R.nic.h / 2 + 2.3}>{R.nic.label}</text>
        <text x={R.lan.x} y={R.lan.y + R.lan.h / 2 + 2.35}>{R.lan.label}</text>
      </g>
      {/* Headphone jack: a round bore with the contact blade showing inside it. */}
      {/* Kensington lock slot: a round recess with the square keyway inside it. */}
      <g transform={`translate(${R.lock.x} ${R.lock.y})`}>
        <circle r={R.lock.r} fill="#3b3c40" stroke="#1c1d20" strokeWidth={0.28} />
        <circle r={R.lock.r - 0.45} fill="#414247" />
        <rect x={-0.5} y={-1.75} width={1.0} height={3.5} rx={0.12} fill="#08090b" />
        <path d={`M${R.lock.r - 2.0} -1.1A${R.lock.r - 0.5} ${R.lock.r - 0.5} 0 0 1 ${R.lock.r - 2.0} 1.1`}
          fill="none" stroke="#2a2b2e" strokeWidth={0.3} />
      </g>
      {/* Case screw and the three blind bores picked out on the photo. */}
      <g transform={`translate(${R.screw.x} ${R.screw.y})`}>
        <circle r={R.screw.r} fill="#5b5f65" stroke="#26282c" strokeWidth={0.3} />
        <circle r={R.screw.r - 0.7} fill="#6b7077" opacity={0.55} />
        <rect x={-1.4} y={-0.26} width={2.8} height={0.52} rx={0.16} fill="#1c1d20" />
        <rect x={-0.26} y={-1.4} width={0.52} height={2.8} rx={0.16} fill="#1c1d20" />
      </g>
      {R.holes.map((h) => (
        <g key={h.x}>
          <circle cx={h.x} cy={h.y} r={h.r} fill="#0a0b0d" />
          <circle cx={h.x} cy={h.y} r={h.r - 0.5} fill="#1a1b1e" />
        </g>
      ))}
      {/* Silkscreen: socket, DP, SS, network, headset, and the port numbers. */}
      <g fill="none" stroke={rearInk} strokeWidth={0.22} strokeLinecap="round" strokeLinejoin="round">
        <g transform={`translate(${R.power.x - 8.3} ${R.power.y}) scale(.92)`}>
          <rect x={-1.5} y={-1.0} width={2.4} height={2.0} rx={0.3} />
          <path d="M0.9 -0.5H2.2V0.5H0.9" />
          <path d="M-1.5 -0.35H-2.9M-1.5 0.35H-2.9" />
        </g>
        {R.dp.slice(0, 1).map((x) => (
          <g key={`dps${x}`}>
            <text x={x - 11.3} y={23.55} fontSize={2.0} textAnchor="middle" fill={rearInk} stroke="none"
              fontFamily="Arial, Helvetica, sans-serif" fontWeight="700">DP</text>
            <rect x={x - 12.9} y={24.45} width={3.0} height={1.75} rx={0.25} />
            <path d={`M${x - 12.2} 26.2V26.9H${x - 10.7}V26.2`} />
          </g>
        ))}
        <text x={127.2} y={6.3} fontSize={2.0} textAnchor="middle" fill={rearInk} stroke="none"
          fontFamily="Arial, Helvetica, sans-serif">1</text>
        {R.usb.map((x) => (
          <g key={`ss${x}`} transform={`translate(${x - 6.0} ${23.2}) scale(.85)`}>
            <text x={-1.1} y={0.7} fontSize={1.7} textAnchor="middle" fill={rearInk} stroke="none"
              fontFamily="Arial, Helvetica, sans-serif" fontWeight="700">SS</text>
            <path d="M0.3 0.9H1.3M1.3 0.9V-0.6M1.3 0.9V2.0M1.3 -0.6H2.2" />
            <path d="M2.2 -0.6l0.5 0.35 -0.5 0.35Z" fill={rearInk} stroke="none" />
          </g>
        ))}
      </g>
    </g>
  );
}

export function SpecPanel({ spec, front, ports, io, online, diskPulse, still, artPrefix }: PanelProps) {
  // The front of this box carries no audio sockets, so the jack the config lists there is
  // dropped from the drawing and from the hit targets instead of being painted onto the mesh.
  const lenovoFace = isLenovoFace(spec);
  const list = front ? (lenovoFace ? M93P_FRONT_PORTS : spec.front) : spec.rear;
  const uid = useId().replace(/:/g, "");
  // The end plate is the case outline seen head-on: a rectangle whose four corners carry
  // the same small radius as the plan. It is clipped, not inset, so the quarter-cylinder
  // flanks of the shell butt against a rounded corner instead of a square one.
  // The end plate takes a much tighter radius than the plan corners: on the real box the
  // face is only slightly eased (2.3 mm off the product photo), while the shell's four
  // vertical edges carry the larger plan radius the lid is drawn with.
  const END_R = 2.3;
  const r = Math.max(0.6, Math.min(END_R, spec.cornerMm, spec.heightMm / 2 - 0.2));
  return (
    <>
      <defs>
        <clipPath id={`spec-corner-${uid}`}>
          <rect x={0} y={0} width={spec.widthMm} height={spec.heightMm} rx={r} ry={r} />
        </clipPath>
      </defs>
      <g clipPath={`url(#spec-corner-${uid})`}>
      <defs>
        <linearGradient id="spec-face" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#202124" />
          <stop offset="0.12" stopColor="#16171a" />
          <stop offset="1" stopColor="#0c0d0f" />
        </linearGradient>
        <radialGradient id="spec-key" cx="38%" cy="26%" r="80%">
          <stop offset="0" stopColor="#0a0c0e" />
          <stop offset="0.5" stopColor="#101316" />
          <stop offset="1" stopColor="#20242a" />
        </radialGradient>
      </defs>
      {front && isLenovoFace(spec) ? (
        <>
          <image href={smallScreen ? frontPlateArtSmall : frontPlateArt} x={0} y={0} width={spec.widthMm} height={spec.heightMm}
            preserveAspectRatio="none" />
          {/* The plate is the drawing; the paint layer underneath is kept only so the sockets
              stay clickable, and the power lamp is redrawn so it still follows the box. */}
          <g opacity={0}>
            <LenovoFrontPlate spec={spec} hasHdd={spec.front.some((p) => p.kind === "hdd")} online={online} still={still} />
          </g>
          {/* 两颗真灯，位置取产品照实测：电源键中心 (13.17, 21.02) 通电常亮绿，
              ThinkCentre 标志上的红点其实是硬盘指示灯 (170.61, 22.47)，磁盘读写时才点、
              跟着闪。贴图里画的仍是熄灯／静置的样子，这里只叠加"亮"的那一层。 */}
          {online && (
            <circle cx={13.17} cy={21.02} r={0.655} fill="#46f07d" className="bk-power-led" />
          )}
          {online && diskPulse && (diskPulse.run || diskPulse.on) && (
            <circle cx={170.61} cy={22.47} r={0.64} fill="#ff3a2e"
              className={`bk-hdd-glow${!still && diskPulse.run ? " bk-hdd--burst" : ""}`} />
          )}
        </>
      ) : !front && isLenovoFace(spec) ? (
        <>
          <image href={smallScreen ? rearPlateArtSmall : rearPlateArt} x={0} y={0} width={spec.widthMm} height={spec.heightMm}
            preserveAspectRatio="none" />
          <g opacity={0}><LenovoRearPlate online={online} still={still} /></g>
          {/* The two leads that really leave this box: the network run out of the lower LAN
              jack and the mains lead from the square socket. They only need to read as
              plugged, so each one bends away and dies a few millimetres under the bottom edge. */}
          <g fill="none" strokeLinecap="round">
            {online && (
              <>
                <path d="M162.6 35.1C164.2 36.9 164.9 38.4 165.1 40.6" stroke="#2d3238" strokeWidth={5.2} />
                <path d="M161.8 35.3C163.4 37.0 164.1 38.5 164.3 40.4" stroke="#79838d" strokeWidth={1} opacity={0.55} />
              </>
            )}
            {online && (
              <>
                <path d="M28.3 29.2C29.6 31.6 30.6 34.8 30.4 38.2C30.3 39.4 30.2 40.2 30.2 41.2" stroke="#2a2f35" strokeWidth={4.6} />
                <path d="M27.5 29.4C28.8 31.8 29.8 34.9 29.6 38.1C29.5 39.3 29.4 40.1 29.4 40.9" stroke="#78828c" strokeWidth={1} opacity={0.5} />
              </>
            )}
          </g>
        </>
      ) : (
        <>
          <rect x={0} y={0} width={spec.widthMm} height={spec.heightMm} fill="url(#spec-face)" />
          <rect x={0} y={0} width={spec.widthMm} height={0.5} fill="#3a3c40" opacity={0.55} />
          <rect x={0} y={spec.heightMm - 0.45} width={spec.widthMm} height={0.45} fill="#000" opacity={0.5} />
        </>
      )}
      {/* The Lenovo plate already draws every socket it really has, so the generic port
          layer would stack a second, older row on top of it. Keep the hit targets but
          paint nothing there. */}
      {!front && isLenovoFace(spec) ? (
        <g fill="transparent">
          {/* Hit targets track the sockets this box actually carries, at their real size and
              position, instead of a uniform box around the row in site.json. */}
          {M93P_REAR_PORTS.map((p) => (
            <rect key={`hit-${p.id}`} x={p.x - p.w / 2 - 1.2} y={p.y - p.h / 2 - 1.2}
              width={p.w + 2.4} height={p.h + 2.4} rx={0.6}
              className={still ? undefined : "bk-hit"} data-port={still ? undefined : p.id}>
              <title>{p.label ? `${p.label} (${p.id})` : p.id}</title>
            </rect>
          ))}
        </g>
      ) : null}
      {/* On this plate the sockets are already in the bitmap, so their vector paint is
          voltage-0 dark here and only carries the click targets. */}
      <g fill="#f4f5f6" fontFamily="Arial, Helvetica, sans-serif" fontWeight="600"
        style={!isLenovoFace(spec) ? undefined : front ? {opacity: 0} : {display: "none"}}>
        {list.map((p, i) => (
          <g key={p.id + i} transform={`translate(${p.x} ${p.y})`} className={still ? undefined : "bk-hit"}
            data-port={still ? undefined : p.id}>
            {front && artPrefix ? (
              <g id={`${artPrefix}-${i}`}>
                <Port p={p} io={io} ports={ports} online={online} still={still} />
              </g>
            ) : (
              <Port p={p} io={io} ports={ports} online={online} still={still} />
            )}
          </g>
        ))}
      </g>
      <g fill={silk} style={!isLenovoFace(spec) ? undefined : front ? {opacity: 0} : {display: "none"}}>
        {list.map((p, i) => <SilkMark key={`silk-${p.id}-${i}`} p={p} />)}
      </g>
      </g>
    </>
  );
}

// Width of the eased rim on the lid and base edges, in millimetres off the product photos.
const EDGE_ROLL = 2.2;

export function SpecLid({ spec }: { spec: ChassisSpec }) {
  const clip = useId();
  // The lid is the whole plan with square corners: on the real box the easing runs along
  // the four lid edges, not around the vertical ones, so the plan reads as a rectangle.
  const w = Math.max(20, spec.widthMm);
  const d = spec.depthMm;
  const r = 0.8;
  const outline = planOutline(w, d, r);
  // Measured off the official plan view: rows sit 4.27 mm apart, and each row is a milled
  // capsule holding short perforated clusters that alternate half a step row to row.
  const margin = 1.2;
  const top = 3;
  const bottom = d - 3;
  const pitch = 4.27;
  const rows = Math.max(6, Math.round((bottom - top) / pitch));
  const rowGap = (bottom - top) / rows;
  const grooveH = 2.0;
  const dashW = 3.6;
  const dashGap = 1.15;
  const slatPitch = 0.44;
  // Measured off the official plan view: the silkscreen sits on a plain rectangle
  // 44.2 x 34.8 mm on a 136 x 121 mm lid, dead centred, with no frame and no halo —
  // it reads as a flat area because the milled grooves simply stop around it.
  const plateW = w * 0.325;
  const plateD = d * 0.288;
  const plaque = { x0: (w - plateW) / 2, x1: (w + plateW) / 2, y0: (d - plateD) / 2, y1: (d + plateD) / 2 };
  // The wordmark fills 91.8% of that plate: 40.6 mm wide, 4.4 mm cap height.
  const markW = plateW * 0.918;
  const markCap = plateD * 0.126;
  const markFont = markCap / 0.716;
  const markBase = (plaque.y0 + plaque.y1) / 2 + markCap / 2;
  const markX0 = w / 2 - markW / 2;
  // Only the upper left of the F is red: a skewed chip on its stem, not the whole glyph.
  const chipH = markCap * 0.32;
  const chipW = markW * 0.038;
  const chipX = markX0 + markW * 0.451;
  const chipY = markBase - markCap;
  const chip = `M${chipX + chipH * 0.22} ${chipY}H${chipX + chipW + chipH * 0.22}` +
    `L${chipX + chipW} ${chipY + chipH}H${chipX}Z`;
  return (
    <>
      <defs>
        <clipPath id={`bk-lid-${clip}`}>
          <path d={outline} />
        </clipPath>
        {(["t", "b", "l", "r"] as const).map(side => (
          <linearGradient key={side} id={`bk-lid-edge-${clip}-${side}`}
            x1={side === "l" ? "0" : side === "r" ? "1" : "0"}
            y1={side === "t" ? "0" : side === "b" ? "1" : "0"}
            x2={side === "l" ? "1" : side === "r" ? "0" : "0"}
            y2={side === "t" ? "1" : side === "b" ? "0" : "0"}>
            <stop offset="0" stopColor="#a4aab2" stopOpacity="0.42" />
            <stop offset="0.3" stopColor="#5a5f66" stopOpacity="0.34" />
            <stop offset="1" stopColor="#22252a" stopOpacity="0" />
          </linearGradient>
        ))}
      </defs>
      <path d={outline} fill="#15171a" stroke="#2e3136" strokeWidth={0.35} />
      {/* The roll-over where the lid meets the four flanks: on the real box this is a
          narrow eased edge, so it reads as a soft highlight running inside the rim with a
          dark line right on the rim. Both stop inside the plan. */}
      <path d={outline} fill="none" stroke="#0a0b0d" strokeWidth={0.9} opacity={0.65} />
      <g clipPath={`url(#bk-lid-${clip})`} style={isLenovoFace(spec) ? { display: "none" } : undefined}>
        {Array.from({ length: rows }, (_, i) => {
          const y = top + i * rowGap;
          const step = dashW + dashGap;
          const dashes: number[] = [];
          for (let x = margin + 0.6 + (i % 2) * (step / 2); x + dashW <= w - margin - 0.6; x += step) dashes.push(x);
          return (
            <g key={i}>
              <rect x={margin} y={y} width={w - margin * 2} height={grooveH} rx={grooveH / 2}
                fill="none" stroke="#262a2f" strokeWidth={0.18} />
              {dashes.map((x, k) => (
                <g key={k}>
                  <rect x={x} y={y + 0.26} width={dashW} height={grooveH - 0.52} rx={(grooveH - 0.52) / 2}
                    fill="#050607" opacity={0.92} />
                  {Array.from({ length: Math.floor((dashW - 0.42) / slatPitch) }, (_, j) => (
                    <rect key={j} x={x + 0.3 + j * slatPitch} y={y + 0.34} width={0.13} height={grooveH - 0.68}
                      rx={0.06} fill="#2b2f35" opacity={0.85} />
                  ))}
                </g>
              ))}
            </g>
          );
        })}
      </g>
      {isLenovoFace(spec) ? (
        <>
          {/* This lid is a plain black steel sheet: no milled rows, only the soft sheen a
              flat panel picks up across its diagonal. */}
          <linearGradient id={`bk-lid-sheen-${clip}`} x1="0" y1="0" x2="0.85" y2="1">
            <stop offset="0" stopColor="#3b3f45" stopOpacity="0.5" />
            <stop offset="0.45" stopColor="#25272c" stopOpacity="0.22" />
            <stop offset="1" stopColor="#0b0c0e" stopOpacity="0.55" />
          </linearGradient>
          <rect x={0} y={0} width={w} height={d} fill={`url(#bk-lid-sheen-${clip})`} />
        </>
      ) : null}
      <rect x={plaque.x0} y={plaque.y0} width={plaque.x1 - plaque.x0} height={plaque.y1 - plaque.y0}
        fill={isLenovoFace(spec) ? "none" : "#15171a"} />
      {spec.plate && !isLenovoFace(spec) ? (
        <>
          {/* Swinging the case round shows the lid's underside, which mirrors the
              silkscreen. Two copies let CSS keep the plate readable either way. */}
          <g data-plate="up">
            <text x={w / 2} y={markBase} fontSize={markFont} fill="#eef1f4" fontStyle="italic"
              fontWeight="700" textAnchor="middle" textLength={markW} lengthAdjust="spacingAndGlyphs"
              fontFamily="Arial, Helvetica, sans-serif">
              {spec.plate}
            </text>
            <path d={chip} fill="#d0021b" />
          </g>
          <g data-plate="down" transform={`rotate(180 ${w / 2} ${(plaque.y0 + plaque.y1) / 2})`}>
            <text x={w / 2} y={markBase} fontSize={markFont} fill="#eef1f4" fontStyle="italic"
              fontWeight="700" textAnchor="middle" textLength={markW} lengthAdjust="spacingAndGlyphs"
              fontFamily="Arial, Helvetica, sans-serif">
              {spec.plate}
            </text>
            <path d={chip} fill="#d0021b" />
          </g>
        </>
      ) : null}
      <g clipPath={`url(#bk-lid-${clip})`}>
        <rect x={0} y={0} width={w} height={EDGE_ROLL} fill={`url(#bk-lid-edge-${clip}-t)`} />
        <rect x={0} y={d - EDGE_ROLL} width={w} height={EDGE_ROLL} fill={`url(#bk-lid-edge-${clip}-b)`} />
        <rect x={0} y={0} width={EDGE_ROLL} height={d} fill={`url(#bk-lid-edge-${clip}-l)`} />
        <rect x={w - EDGE_ROLL} y={0} width={EDGE_ROLL} height={d} fill={`url(#bk-lid-edge-${clip}-r)`} />
      </g>
    </>
  );
}

/** Side panel with millimetre openings; drawn front to back along its length. */
export function SpecSide({ spec, side, still }: { spec: ChassisSpec; side: "left" | "right"; still?: boolean }) {
  const w = spec.depthMm;
  // The rails run the full body height: the corners curve in plan, not in elevation.
  const h = Math.max(6, spec.heightMm);
  const listed = spec.sides?.find((s) => s.side === side);
  const features = listed?.features?.length
    ? listed.features
    : side === "right"
      ? [{ kind: "tf", at: 0.24 }, { kind: "jack", at: 0.373 }, { kind: "mic", at: 0.474 }, { kind: "louvre", at: 0.674, count: 11 }]
      : [{ kind: "louvre", at: 0.5, count: 26 }];
  // Measured off the official side elevations: rows sit 2.8 mm apart and each slot is
  // 1.7 mm thick, on both flanks; the jack and the mic share one height.
  const pitch = 2.8;
  const slotH = Math.min(1.7, h * 0.09);
  const midY = h * 0.5;
  return (
    <>
      <rect x={0} y={0} width={w} height={h} fill="#0e0f12" />
      <rect x={0} y={0} width={w} height={0.4} fill="#393b3f" opacity={0.5} />
      <rect x={0} y={h - 0.4} width={w} height={0.4} fill="#000" opacity={0.45} />
      {features.map((f, i) => {
        const x = w * f.at;
        if (f.kind === "louvre") {
          // Slots run across the panel height, stacked along its length towards the rear.
          const rows = Math.max(2, f.count ?? 20);
          const span = rows * pitch;
          const left = Math.max(1.5, Math.min(w - span - 1.5, x - span / 2));
          return (
            <g key={i}>
              {Array.from({ length: rows }, (_, r) => (
                <rect key={r} x={left + r * pitch} y={h * 0.3} width={slotH} height={h * 0.4} rx={slotH / 2}
                  fill="#05060a" stroke="#26282c" strokeWidth={0.16} />
              ))}
            </g>
          );
        }
        if (f.kind === "tf") {
          // A card slot is a long slit along the length, not a tall one.
          return (
            <g key={i}>
              <rect x={x - 7.5} y={midY - 1.05} width={15} height={2.1} rx={1.05} fill="#05060a" stroke="#43464b" strokeWidth={0.16} />
              <rect x={x - 6.6} y={midY - 0.45} width={13.2} height={0.9} rx={0.45} fill="#2a2d31" />
            </g>
          );
        }
        if (f.kind === "jack") {
          return (
            <g key={i}>
              <circle cx={x} cy={midY} r={2.1} fill="#0a0b0d" stroke="#c9b400" strokeWidth={0.8} />
              <g transform={`translate(${x} 0)`}><HeadphoneGlyph y={midY + 5.77} /></g>
            </g>
          );
        }
        if (f.kind === "mic") {
          return (
            <g key={i}>
              {/* Same collar as the jack next to it, in alarm red, with the pinhole left in. */}
              <circle cx={x} cy={midY} r={2.1} fill="#0a0b0d" stroke="#ff3b30" strokeWidth={0.8} />
              <circle cx={x} cy={midY} r={0.6} fill="#05060a" />
              <g transform={`translate(${x} 0)`}><MicGlyph y={midY + 5.27} /></g>
            </g>
          );
        }
        return null;
      })}
      {still ? null : <rect x={0} y={0} width={w} height={h} fill="none" />}
    </>
  );
}

export default memo(SpecPanel);
export type { ReactNode };
