// vite.config.ts -- builds the webview files into dist/ for Tauri. Dev server on 127.0.0.1 only (never on the LAN).
// React's JSX is compiled by Vite's own Oxc transform (automatic runtime), so no React plugin is needed; Tailwind CSS 4
// runs as a Vite plugin (@tailwindcss/vite 4.3.4, pinned). No source maps in the build (nothing internal shipped).
import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  clearScreen: false,
  plugins: [tailwindcss()],
  oxc: { jsx: { runtime: "automatic" } },
  server: { host: "127.0.0.1", port: 5173, strictPort: true },
  build: { outDir: "dist", target: "es2022", sourcemap: false },
});
