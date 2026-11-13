import { defineConfig } from 'vitest/config';
import { fileURLToPath } from 'node:url';

export default defineConfig({
  resolve: {
    // .ts before .js: the migrated shared layer lives beside the legacy JS files
    // until the pages are all on React, and the import must land on the former.
    extensions: ['.mjs', '.mts', '.ts', '.tsx', '.js', '.jsx', '.json'],
    alias: {
      '@shared': fileURLToPath(new URL('./web/shared', import.meta.url)),
    },
  },
  test: {
    globalSetup: [],
    environment: 'node',
    include: ['web/test/**/*.test.{ts,tsx}'],
  },
});
