import type { Plugin } from "vite";

// Serves /assets/* with "max-age=31536000, immutable", so a hash-less file name must
// carry a version query instead of relying on revalidation. This plugin renames every
// emitted chunk/asset to its plain name (index.js, render.js, index.css …) and rewrites
// every reference — static imports, dynamic imports, the preload map and index.html —
// to "<plain name>?v=<build stamp>".
const HASH_SUFFIX = /-[A-Za-z0-9_-]{8}(\.[a-z0-9]+)$/i;

export function fixedAssetNames(): Plugin {
  let stamp = "";
  return {
    name: "homelab:fixed-asset-names",
    enforce: "post",
    apply: "build",
    configResolved() {
      stamp = new Date().toISOString().replace(/[-:T]/g, "").slice(0, 12);
    },
    generateBundle(_options, bundle) {
      const rename = new Map<string, string>();
      const taken = new Map<string, string>();
      const plainOf = (name: string) => name.replace(HASH_SUFFIX, "$1");

      for (const [key, item] of Object.entries(bundle)) {
        if (!item.fileName.startsWith("assets/")) continue;
        const plain = plainOf(item.fileName);
        if (plain === item.fileName) continue;
        const prev = taken.get(plain);
        if (prev) {
          this.warn(`[fixed-name] ${plain} already used by ${prev}; keeping hash on ${item.fileName}`);
          continue;
        }
        taken.set(plain, item.fileName);
        rename.set(item.fileName, plain);
      }

      const swap = (code: string) => {
        let out = code;
        for (const [oldName, plain] of rename) {
          const base = oldName.split("/").pop()!;
          const plainBase = plain.split("/").pop()!;
          out = out
            .split(`"./${base}"`).join(`"./${plainBase}?v=${stamp}"`)
            .split(`"/${oldName}"`).join(`"/${plain}?v=${stamp}"`)
            .split(`"./${base}"`).join(`"./${plainBase}?v=${stamp}"`);
        }
        return out;
      };

      for (const item of Object.values(bundle)) {
        if (item.type === "chunk") {
          item.code = swap(item.code);
          for (const name of rename.keys()) {
            if (item.imports.includes(name)) {
              item.imports[item.imports.indexOf(name)] = rename.get(name)!;
            }
            if (item.dynamicImports.includes(name)) {
              item.dynamicImports[item.dynamicImports.indexOf(name)] = rename.get(name)!;
            }
          }
          const next = rename.get(item.fileName);
          if (next) {
            delete bundle[item.fileName];
            item.fileName = next;
            bundle[next] = item;
          }
        } else if (item.fileName.startsWith("assets/")) {
          const next = rename.get(item.fileName);
          if (next) {
            if (item.fileName.endsWith(".html")) {
              // handled below via source rewrite
            } else {
              delete bundle[item.fileName];
              item.fileName = next;
              bundle[next] = item;
            }
          }
        }
      }

      const html = bundle["index.html"];
      if (html && html.type === "asset" && typeof html.source === "string") {
        let src = String(html.source);
        for (const [oldName, plain] of rename) {
          src = src.split(`/${oldName}"`).join(`/${plain}?v=${stamp}"`);
        }
        // index.html itself keeps its own name; rewrite the entry + css + preload links.
        src = src.replace(/(\/assets\/[A-Za-z0-9_.-]+\.(?:js|css))(?=["'])/g, `$1?v=${stamp}`);
        html.source = src;
      }
      this.info?.(`[fixed-name] ${rename.size} asset(s) renamed, stamp ${stamp}`);
    },
  };
}
