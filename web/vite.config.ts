import { defineConfig } from "vite";
import { resolve } from "node:path";

export default defineConfig(({ command }) => ({
  // A API serve o build em /static/; sem isso, url() do CSS (fontes) aponta para /assets.
  base: command === "build" ? "/static/" : "/",
  build: {
    outDir: "../api/webembed/static",
    emptyOutDir: true,
    manifest: true,
    rollupOptions: {
      input: resolve(import.meta.dirname, "src/main.ts"),
    },
  },
}));
