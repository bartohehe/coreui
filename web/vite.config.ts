import react from '@vitejs/plugin-react';
import type { Plugin } from 'vite';
import { defineConfig } from 'vitest/config';

/**
 * Vite empties dist/ before every build, which would delete dist/.gitkeep.
 * That file keeps the directory in git so that the Go `//go:embed all:dist`
 * directive compiles before the frontend is built.
 */
function keepDistInGit(): Plugin {
  return {
    name: 'keep-dist-in-git',
    apply: 'build',
    generateBundle() {
      this.emitFile({ type: 'asset', fileName: '.gitkeep', source: '' });
    },
  };
}

// During development the browser talks only to Vite, which forwards API
// calls to the Go backend. The ports are not the usual 5173 and 8080, so
// that coreui runs next to other projects.
const backend = 'http://localhost:8090';

export default defineConfig({
  plugins: [react(), keepDistInGit()],
  server: {
    port: 5190,
    strictPort: true,
    proxy: { '/api': backend },
  },
  build: {
    // Never inline files as data: URLs. The Content-Security-Policy allows
    // fonts only from the panel itself.
    assetsInlineLimit: 0,
  },
  test: {
    include: ['src/**/*.test.{ts,tsx}'],
  },
});
