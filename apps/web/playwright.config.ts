import { defineConfig, devices } from '@playwright/test'
import { baseURL } from './e2e/support'

// Browser-only PWA scenarios (offline shell, API cache bypass, controlled
// update); HTTP checks live in e2e/http (go-api-tester). Runs against the
// compose stack through the edge proxy, i.e. the same
// topology as staging/production. Start it with `make up` (make test-e2e does).
export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL,
    trace: 'retain-on-failure',
    serviceWorkers: 'allow',
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
      testIgnore: /(update|organization)\.spec\.ts/,
    },
    // Deletes the shared test user's organization (onboarding), so it must not
    // overlap specs that expect one.
    {
      name: 'onboarding',
      use: { ...devices['Desktop Chrome'] },
      testMatch: /organization\.spec\.ts/,
      dependencies: ['chromium'],
    },
    // Changes the deployed web container, so it runs alone after everything else.
    {
      name: 'update',
      use: { ...devices['Desktop Chrome'] },
      testMatch: /update\.spec\.ts/,
      dependencies: ['onboarding'],
    },
  ],
})
