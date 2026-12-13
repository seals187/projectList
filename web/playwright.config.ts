// Browser tests (Playwright) against a running app. Run them with
// scripts/test-e2e.sh: it starts a throwaway app container from the :dev
// image and sets E2E_BASE_URL, E2E_EMAIL and E2E_PASSWORD.
import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: 'e2e',
  fullyParallel: true,
  retries: 0,
  reporter: [['list']],
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:8080',
    trace: 'retain-on-failure'
  },
  outputDir: 'e2e/.results',
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }]
});
