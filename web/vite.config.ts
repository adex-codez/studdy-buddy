import tailwindcss from '@tailwindcss/vite';
import solid from '@solidjs/vite-plugin';
import { fileRoutes } from 'filesystem-routing/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
  resolve: { tsconfigPaths: true },
  plugins: [
    solid({
      start: { nodeServer: true },
      ssr: true,
      diagnostics: true,
      extensions: ['.jsx', '.tsx'],
    }),
    fileRoutes({ types: true }),
    tailwindcss(),
  ],
  server: {
    port: 3000,
    proxy: {
      // Keep auth same-origin so the session cookie stays first-party.
      '/api': 'http://localhost:8080',
    },
  },
  test: {
    globals: false,
    environment: 'jsdom',
    setupFiles: ['./vitest-setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
  },
  build: {
    target: 'esnext',
    assetsInlineLimit: 0,
  },
});
