/**
 * Placement of the installation marker on the bundled world map.
 *
 * The backend answers `/api/v1/home-geo` with the coordinates of the address
 * this line actually leaves from; this module turns that into map pixels.
 */

/** Last resort before the backend answers, or when it has no usable position. */
export const HOME_FALLBACK: [number, number] = [406, 150];

export type HomeGeoPayload = {
  lat?: number;
  lon?: number;
  source?: string;
  city?: string;
  region?: string;
};

/**
 * Equirectangular placement fitted against the bundled 1000x402 world map by
 * back-substituting country label points (residual <= 3 px).
 */
export function projectHome(lat: number, lon: number): [number, number] {
  if (!Number.isFinite(lat) || !Number.isFinite(lon)) return HOME_FALLBACK;
  if (lat < -90 || lat > 90 || lon < -180 || lon > 180) return HOME_FALLBACK;
  // 0,0 is the unset value of the coordinate type, not a place in the Gulf of Guinea.
  if (lat === 0 && lon === 0) return HOME_FALLBACK;
  const x = (((2.793 * lon + 71.6) % 1000) + 1000) % 1000;
  const y = 233.6 - 2.808 * lat;
  if (y < 6 || y > 396) return HOME_FALLBACK;
  return [Math.round(x), Math.round(y)];
}

/**
 * Control-point lift and lane spacing for a route of the given pixel span.
 *
 * The lift is capped by the span itself, so a destination sitting next to the
 * house gets a shallow arc instead of one that overshoots the target and swings
 * back. Far-away destinations keep the original tall arc.
 */
export function routeArc(dist: number): { lift: number; lane: number } {
  const span = Number.isFinite(dist) && dist > 0 ? dist : 1;
  return {
    lift: Math.min(175, 36 + span * 0.27, span * 0.55),
    lane: Math.min(12, span * 0.3),
  };
}
