import { defineConfig } from "vite";
import wails from "@wailsio/runtime/plugins/vite";

// Wails v3 сам выставляет WAILS_VITE_PORT в dev-режиме.
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [wails("./bindings")],
  build: {
    target: "es2021",
    outDir: "dist",
  },
});
