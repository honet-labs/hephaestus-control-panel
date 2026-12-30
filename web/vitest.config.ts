import { defineConfig } from 'vitest/config';
import { fileURLToPath, URL } from 'node:url';

// Only the src/ specs run here; tests/*.test.mjs stay on `node --test`.
export default defineConfig({
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  test: {
    include: ['src/**/*.spec.ts'],
    environment: 'node',
  },
});
