import test from "node:test";
import assert from "node:assert/strict";
import { HOME_FALLBACK, projectHome, routeArc } from "../src/lib/homeGeo.ts";

test("a southern-China egress lands on the right part of the bundled map", () => {
  assert.deepEqual(projectHome(23.1291, 113.2644), [388, 169]);
});

test("known country label points stay within three pixels", () => {
  const cases = [
    { name: "Japan", lat: 36, lon: 138, want: [457, 133] },
    { name: "United States", lat: 39, lon: -98, want: [801, 124] },
    { name: "United Kingdom", lat: 54, lon: -2, want: [66, 82] },
    { name: "Singapore", lat: 1.3, lon: 103.8, want: [361, 230] },
  ];
  for (const c of cases) {
    const [x, y] = projectHome(c.lat, c.lon);
    assert.ok(Math.abs(x - c.want[0]) <= 3 && Math.abs(y - c.want[1]) <= 3, `${c.name} placed at ${x},${y}`);
  }
});

test("unset or impossible coordinates fall back instead of guessing", () => {
  assert.deepEqual(projectHome(0, 0), HOME_FALLBACK);
  assert.deepEqual(projectHome(91, 0), HOME_FALLBACK);
  assert.deepEqual(projectHome(0, 181), HOME_FALLBACK);
  assert.deepEqual(projectHome(Number.NaN, 20), HOME_FALLBACK);
});

test("a longitude west of the map seam wraps instead of leaving the canvas", () => {
  const [x] = projectHome(0, -150);
  assert.ok(x >= 0 && x < 1000);
});

test("a domestic route gets an arc shallower than its own span", () => {
  // A domestic destination can sit only a few dozen pixels from the marker.
  const cn = routeArc(31.05);
  assert.ok(cn.lift < 31.05 * 0.56 && cn.lift > 15, `CN lift ${cn.lift}`);
  const hk = routeArc(13.15);
  assert.ok(hk.lift < 13.15 * 0.56, `HK lift ${hk.lift}`);
  assert.ok(hk.lane < hk.lift + 8, "lanes stay inside the arc");
});

test("a distant route keeps the tall arc and full lane spacing", () => {
  const far = routeArc(600);
  assert.equal(far.lift, 175);
  assert.equal(far.lane, 12);
  assert.equal(routeArc(200).lift, 90);
});
