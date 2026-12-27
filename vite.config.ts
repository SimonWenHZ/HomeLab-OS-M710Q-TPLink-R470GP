import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { fixedAssetNames } from "./scripts/fixed-names-plugin";

export default defineConfig({
  plugins: [react(), tailwindcss(), fixedAssetNames()],
  build: {
    rollupOptions: {
      output: {
        // The entry keeps a stable, human-readable name so the live build is always
        // /assets/index.js; per-chunk hashes stay on the lazy chunks only.
        entryFileNames: "assets/[name]-[hash].js",
        chunkFileNames: "assets/[name]-[hash].js",
        // Cache the stable framework independently from frequent console releases.
        manualChunks(id) {
          if (/\/node_modules\/(react|react-dom|scheduler)\//.test(id)) return "react-runtime";
        },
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
