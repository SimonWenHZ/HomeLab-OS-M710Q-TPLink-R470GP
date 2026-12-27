import { tr } from "../i18n/index.ts";

/**
 * TP-Link indoor AP glyphs — both traced from the vendor product shots of the
 * units actually installed here. The geometry below is the finished, measured
 * artwork (447x447 canvas, straight 1:1 scale from the photos), only re-wrapped
 * as React components and stripped of the white backing plate so the glyph sits
 * on whatever surface the panel uses.
 *
 *  - TpLinkApPanel   — TL-XAP3000GI-PoE square plate AP (8 units: laundry,
 *                      cloakroom, kitchen, guest bath, study, master bath,
 *                      master bedroom, guest bedroom).
 *  - TpLinkApCeiling — TL-XAP3007GC-PoE/DC EasyMesh round ceiling AP (the one
 *                      in the living room).
 */

const productClass = "h-10 w-10 drop-shadow-[0_1px_3px_rgba(15,23,42,0.3)]";

const SCALE_MAP = {
  xs: "scale-[0.60]",
  sm: "scale-[0.76]",
  md: "scale-100",
  lg: "scale-[1.45]",
} as const;

type GlyphSize = "xs" | "sm" | "md" | "lg";

export type ApGlyphKind = "ac-router" | "ap-plate" | "ap-ceiling";

/**
 * 9 units hang off the AC: eight are TL-XAP3000GI-PoE square plate APs, the one
 * in the living room is the TL-XAP3007GC-PoE/DC round ceiling AP. The glyph
 * follows the model, not the backhaul type, so a wired plate AP never turns into
 * a disc and the living-room ceiling AP never turns into a plate.
 */
export function apGlyphKind(ap: {
  isController?: boolean;
  location?: string;
  name?: string;
}): ApGlyphKind {
  if (ap.isController) return "ac-router";
  const tag = `${ap.location ?? ""} ${ap.name ?? ""}`;
  return tag.includes("客厅") ? "ap-ceiling" : "ap-plate";
}

export function TpLinkApPanel({ size }: { size: GlyphSize }) {
  // The artwork is a 447px canvas: at 40px the vendor's 1px hairlines collapse to
  // a tenth of a pixel and the pale plate melts into the card, so edge widths
  // scale up at the small sizes and the silkscreen only renders where it can be
  // read at all.
  const fine = size === "md" || size === "lg";
  const edge = fine ? 5 : 13;
  return (
    <svg
      id="hgApPanel"
      viewBox="0 0 447 447"
      className={`${productClass} ${SCALE_MAP[size]}`}
      aria-label={tr("TP-LINK 面板 AP")}
    >
      <defs>
        <radialGradient id="hgpPanel" cx="50%" cy="50%" r="75%">
          <stop offset="0" stopColor="#E2E2E2" />
          <stop offset="0.75" stopColor="#E7E7E7" />
          <stop offset="1" stopColor="#EDEDED" />
        </radialGradient>
      </defs>
      {/* 面板：x 9–438 / y 8–439（430×432），圆角 9 */}
      <rect
        x="9.5"
        y="8.5"
        width="429"
        height="431"
        rx="9"
        fill="url(#hgpPanel)"
        stroke="#9E9E9E"
        strokeWidth={edge}
      />
      {/* 顶部挂壁槽：外沿 x 178–266，下沿 y 29，开口朝上 */}
      <path
        d="M180 17 V24.5 A4 4 0 0 0 184 28.5 H260 A4 4 0 0 0 264 24.5 V17"
        fill="none"
        stroke="#4A4A4A"
        strokeWidth={fine ? 5.5 : 9}
        strokeLinecap="round"
      />
      {/* 底部灰色条：x 177–267 / y 416–430 */}
      <rect x="177" y="416" width="90" height="14" rx="3.5" fill="#9C9C9C" />
      {/* 丝印字标：x 136–303 / y 208–239（小尺寸只有 1px，隐去） */}
      {fine && <text
        x="219.5"
        y="239"
        textAnchor="middle"
        fontFamily="Arial, Helvetica, sans-serif"
        fontWeight="bold"
        fontSize="43"
        fill="#DCDCDC"
        letterSpacing="0"
      >
        TP-LINK
      </text>}
    </svg>
  );
}

export function TpLinkApCeiling({ size }: { size: GlyphSize }) {
  const fine = size === "md" || size === "lg";
  const edge = fine ? 5 : 13;
  return (
    <svg
      id="hgApCeiling"
      viewBox="0 0 447 447"
      className={`${productClass} ${SCALE_MAP[size]}`}
      aria-label={tr("TP-LINK 吸顶 AP")}
    >
      <defs>
        <radialGradient id="hgpDisc" cx="42%" cy="36%" r="72%">
          <stop offset="0" stopColor="#E8E8E8" />
          <stop offset="0.75" stopColor="#E5E5E5" />
          <stop offset="1" stopColor="#E1E1E1" />
        </radialGradient>
        <linearGradient id="hgpHub" x1="0.15" y1="0" x2="0.6" y2="1">
          <stop offset="0" stopColor="#EDEDED" />
          <stop offset="0.6" stopColor="#E8E8E8" />
          <stop offset="1" stopColor="#E2E2E2" />
        </linearGradient>
        <filter id="hgpDiscShadow" x="-15%" y="-15%" width="130%" height="130%">
          <feDropShadow dx="0" dy="6" stdDeviation="9" floodColor="#000000" floodOpacity="0.16" />
        </filter>
        <filter id="hgpHubShadow" x="-25%" y="-25%" width="150%" height="150%">
          <feDropShadow dx="3" dy="4" stdDeviation="6" floodColor="#000000" floodOpacity="0.12" />
        </filter>
      </defs>
      {/* 外圆盘：原图直径 738px，按 447 画布等比缩为 400 */}
      <circle cx="223.5" cy="223.5" r="200" fill="url(#hgpDisc)" stroke="#9E9E9E" strokeWidth={edge} filter="url(#hgpDiscShadow)" />
      {/* 中心凸台：原图半径 130 vs 圆盘 369（比例 0.352）→ 70.4 */}
      <circle
        cx="223.5"
        cy="223.5"
        r="70.4"
        fill="url(#hgpHub)"
        filter="url(#hgpHubShadow)"
        stroke="#B4B4B4"
        strokeWidth={fine ? 4 : 8}
      />
      {/* 丝印字标：宽约圆盘直径的 0.20，实测最深灰 #A1A1A1 */}
      {fine && <text
        x="223.5"
        y="230"
        textAnchor="middle"
        fontFamily="Arial, Helvetica, sans-serif"
        fontWeight="bold"
        fontSize="22"
        fill="#BBBBBB"
      >
        TP-LINK
      </text>}
    </svg>
  );
}
