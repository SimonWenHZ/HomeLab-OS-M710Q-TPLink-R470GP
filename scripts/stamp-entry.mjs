// Post-build step for the fixed-name bundle set.
//
// 1. Stamp every /assets/*.js|css reference in dist/index.html with ?v=<build stamp>.
//    Filenames stay fixed (no hash, no date — project rule); the version travels in
//    the query so the server can keep serving /assets/* as immutable.
// 2. Verify no emitted filename carries a hash or a date. A build that would ship
//    one fails loudly instead of quietly caching a stale bundle forever.
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const stamp = new Date().toISOString().replace(/[-:T]/g, "").slice(0, 12);

// --- 1. stamp references ---
const htmlPath = "dist/index.html";
const html = readFileSync(htmlPath, "utf8");
const stamped = html.replace(/(\/assets\/[A-Za-z0-9_.-]+\.(?:js|css))(?=["'])/g, `$1?v=${stamp}`);
writeFileSync(htmlPath, stamped);
const stampedCount = (stamped.match(/\?v=/g) || []).length;
console.log(`[stamp] ${stampedCount} asset reference(s) -> ?v=${stamp}`);

// --- 2. filename guard ---
const HASH_LIKE = /-[0-9a-f]{6,}\.|[.-][0-9a-f]{8}\.[a-z0-9]+$/i;
const DATE_LIKE = /(20\d{6})|(20\d{2}[-_.]?\d{2}[-_.]?\d{2})/;
const offenders = [];
for (const dir of ["dist/assets", "dist"]) {
  let names = [];
  try {
    names = readdirSync(dir, { withFileTypes: true })
      .filter((e) => e.isFile())
      .map((e) => e.name);
  } catch {
    continue;
  }
  for (const name of names) {
    if (HASH_LIKE.test(name) || DATE_LIKE.test(name)) offenders.push(join(dir, name));
  }
}
if (offenders.length) {
  console.error("[check] 文件名含 hash 或日期，违反固定命名规则：");
  for (const f of offenders) console.error(`  - ${f}`);
  process.exit(1);
}
console.log("[check] 文件名全部固定（无 hash / 无日期）");
