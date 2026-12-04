import { defineConfig } from '@playwright/test';

const baseURL = process.env.UNIFIEDOPS_BASE_URL || 'https://127.0.0.1:18444';
const isLoopback = new URL(baseURL).hostname === '127.0.0.1';

export default defineConfig({
  testDir: '.',
  testMatch: '**/*.spec.mjs',
  use: {
    baseURL,
    channel: 'msedge',
    ignoreHTTPSErrors: isLoopback && process.env.UNIFIEDOPS_TEST_LOCAL_CERT === 'true',
  },
});
