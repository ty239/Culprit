import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// `npm run build` writes the app where the Go server embeds it
// (internal/ui/dist/app), so `go build` ships it inside culprit-ui.
// `npm run dev` serves it with hot reload and sends /api to a running
// culprit-ui on port 8080.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: "../internal/ui/dist/app",
    emptyOutDir: true,
  },
  server: {
    proxy: { "/api": "http://127.0.0.1:8080" },
  },
});
