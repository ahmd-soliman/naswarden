import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// VITE_DEMO=1 builds the static live demo (npm run build:demo): fake data
// played in the browser instead of /ws, relative URLs so it runs from a
// sub-path (GitHub Pages), written to dist-demo and never to the embedded dist.
const demo = process.env.VITE_DEMO === '1'

// https://vite.dev/config/
export default defineConfig({
  base: demo ? './' : '/',
  plugins: [
    vue(),
    demo && {
      // The manifest's icon and scope URLs are absolute, so installing from a sub-path would break.
      name: 'demo-no-manifest',
      transformIndexHtml: (html: string) => html.replace(/\s*<link rel="manifest"[^>]*>/, ''),
    },
  ],
  build: {
    // Build straight into internal/web/dist so `go:embed` can pick it up
    // with no separate copy step.
    outDir: demo ? 'dist-demo' : '../internal/web/dist',
    emptyOutDir: true,
  },
  server: {
    // Local dev only: Vite serves the UI on its own port, the Go backend
    // (go run ./cmd/naswarden) serves /ws separately -- proxy it through
    // so the frontend can always just connect to its own origin. In
    // production the Go binary serves both from the same port, embedded
    // via go:embed, so this proxy is irrelevant there.
    proxy: {
      '/ws': {
        target: 'ws://localhost:8080',
        ws: true,
      },
    },
  },
})
