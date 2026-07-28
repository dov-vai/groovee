import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Wails embeds frontend/dist (see main.go) and serves it at the app root, so the
// default outDir (dist) and base ("/") are exactly what we want.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  // The header icon is the repo-root assets/icon.png, outside this root — only
  // the dev server needs telling; the build doesn't care.
  server: { fs: { allow: ["../.."] } },
  build: {
    // Keep the bundle simple; this is a small config form, not an app.
    chunkSizeWarningLimit: 2000,
  },
});
