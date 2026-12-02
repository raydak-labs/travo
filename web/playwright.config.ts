import { defineConfig, devices } from '@playwright/test';

const MAIN_PORT = Number(process.env.E2E_PORT ?? 18181);
const FIRSTRUN_PORT = Number(process.env.E2E_FIRSTRUN_PORT ?? 18182);
const MAIN_URL = `http://127.0.0.1:${MAIN_PORT}`;
const FIRSTRUN_URL = `http://127.0.0.1:${FIRSTRUN_PORT}`;
const AUTH_STATE = 'test-results/auth.json';

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: 0,
  reporter: process.env.CI ? [['github'], ['list']] : 'list',
  use: {
    baseURL: MAIN_URL,
    reducedMotion: 'reduce',
    trace: 'retain-on-failure',
  },
  projects: [
    {
      name: 'setup',
      testMatch: /auth\.setup\.ts/,
      use: { ...devices['Desktop Chrome'] },
    },
    {
      name: 'chromium',
      dependencies: ['setup'],
      testIgnore: [/auth\.setup\.ts/, /auth\.spec\.ts/],
      use: {
        ...devices['Desktop Chrome'],
        storageState: AUTH_STATE,
      },
    },
    {
      name: 'firstrun',
      testMatch: /auth\.spec\.ts/,
      use: {
        ...devices['Desktop Chrome'],
        baseURL: FIRSTRUN_URL,
      },
    },
  ],
  webServer: [
    {
      command: `go run ./cmd/travo --mock --adguard-proxy-listen off --release-source off --listen 127.0.0.1:${MAIN_PORT}`,
      cwd: '..',
      url: `${MAIN_URL}/api/health`,
      reuseExistingServer: false,
      timeout: 60_000,
    },
    {
      command: `go run ./cmd/travo --mock --mock-firstrun --adguard-proxy-listen off --release-source off --listen 127.0.0.1:${FIRSTRUN_PORT}`,
      cwd: '..',
      url: `${FIRSTRUN_URL}/api/health`,
      reuseExistingServer: false,
      timeout: 60_000,
    },
  ],
});
