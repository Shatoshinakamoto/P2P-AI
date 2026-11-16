// vite.config.ts -- builds the webview files into dist/ for Tauri. Dev server on 127.0.0.1 only (never on the LAN).
import { defineConfig } from "vite";

export default defineConfig({
  clearScreen: false,
  server: { host: "127.0.0.1", port: 5173, strictPort: true },
  build: { outDir: "dist", target: "es2022", sourcemap: false },
});
