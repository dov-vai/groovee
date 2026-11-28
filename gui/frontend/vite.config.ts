import { defineConfig } from "vite";
import { fileURLToPath } from "node:url";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

const here = (p: string) => fileURLToPath(new URL(p, import.meta.url));

// Wails embeds frontend/dist (see main.go) and serves it at the app root, so the
// default outDir (dist) and base ("/") are exactly what we want.
//
// `vite build --mode mobile` is the phone's build: the same sources, but the
// Wails bindings are swapped for shims that call the Kotlin bridge, and the
// result lands in the Android app's assets.
export default defineConfig(({ mode }) => {
  const mobile = mode === "mobile";
  return {
    plugins: [react(), tailwindcss()],
    // The header icon is the repo-root assets/icon.png, outside this root — only
    // the dev server needs telling; the build doesn't care.
    server: { fs: { allow: ["../.."] } },
    ...(mobile && {
      base: "./",
      resolve: {
        alias: [
          { find: /^.*\/wailsjs\/go\/main\/App$/, replacement: here("./src/mobile/wails/App.ts") },
          { find: /^.*\/wailsjs\/runtime\/runtime$/, replacement: here("./src/mobile/wails/runtime.ts") },
        ],
      },
    }),
    build: {
      // Keep the bundle simple; this is a small config form, not an app.
      chunkSizeWarningLimit: 2000,
      ...(mobile && {
        outDir: "../../mobile/android/app/src/main/assets/web",
        emptyOutDir: true,
        rollupOptions: { input: "mobile.html" },
      }),
    },
  };
});
