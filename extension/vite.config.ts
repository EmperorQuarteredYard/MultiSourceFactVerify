import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { fileURLToPath } from 'node:url';

// The side panel is packaged into the MV3 extension (ADR-045). Its build must
// avoid eval and inline scripts: chrome refuses them under the default
// extension CSP. Output goes to `extension/dist/`, and `manifest.json` points
// `side_panel.default_path` there, so a build never touches the hand-written
// extension sources.
export default defineConfig({
  root: fileURLToPath(new URL('./sidepanel', import.meta.url)),
  plugins: [react()],
  base: './',
  resolve: {
    extensions: ['.mjs', '.mts', '.ts', '.tsx', '.js', '.jsx', '.json'],
  },
  build: {
    // Relative to `root` (extension/sidepanel). A bare input path makes Vite
    // resolve it from the repo root instead.
    rollupOptions: {
      input: fileURLToPath(new URL('./sidepanel/index.html', import.meta.url)),
    },
    outDir: fileURLToPath(new URL('./dist', import.meta.url)),
    assetsDir: 'assets',
    emptyOutDir: true,
    target: 'es2022',
  },
  server: { port: 5175 },
});
