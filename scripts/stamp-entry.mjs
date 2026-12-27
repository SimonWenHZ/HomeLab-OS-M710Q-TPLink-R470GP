// Stamps the fixed-name entry with a build version so browsers pick up a new
// index.js immediately, while the file on disk keeps its plain "index.js" name.
import { readFileSync, writeFileSync } from "node:fs";

const file = "dist/index.html";
const stamp = new Date().toISOString().replace(/[-:T]/g, "").slice(0, 12);
const html = readFileSync(file, "utf8");
const out = html.replace(/(\/assets\/index\.js)(?=["'])/g, `$1?v=${stamp}`);
writeFileSync(file, out);
console.log(`[stamp] assets/index.js?v=${stamp}`);
