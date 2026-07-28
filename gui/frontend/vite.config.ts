import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Wails embeds frontend/dist (see main.go) and serves it at the app root, so the
// default outDir (dist) and base ("/") are exactly what we want.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  // The app icon lives at the repo root (assets/icon.png) so the Go binaries and
  // this UI share one file. The dev server refuses to serve outside the project
  // root unless told otherwise; the production build doesn't care.
  server: { fs: { allow: ["../.."] } },
  build: {
    // Keep the bundle simple; this is a small config form, not an app.
    chunkSizeWarningLimit: 2000,
  },
});
