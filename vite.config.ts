import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    rollupOptions: {
      output: {
        // Project rule: every emitted file keeps a fixed name — no hash, no date,
        // no suffix. The app ships as exactly assets/index.js + assets/index.css:
        // deploys are a plain directory swap, the cache rule is one line, and
        // dist.old rollback covers 100% of the frontend.
        // Cache busting rides on ?v=<build stamp> (scripts/stamp-entry.mjs), since
        // the server serves /assets/* as max-age=31536000, immutable.
        inlineDynamicImports: true,
        entryFileNames: "assets/[name].js",
        chunkFileNames: "assets/[name].js",
        assetFileNames: "assets/[name][extname]",
      },
    },
  },
  server: {
    host: "0.0.0.0",
    port: 4180,
  },
  preview: {
    host: "0.0.0.0",
    port: 4180,
  },
});
