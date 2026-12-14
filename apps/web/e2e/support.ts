import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { expect, type Page } from '@playwright/test'

export async function waitForServiceWorkerControl(page: Page) {
  await page.evaluate(() => navigator.serviceWorker.ready)
  if (!(await page.evaluate(() => !!navigator.serviceWorker.controller))) {
    // First visit installs the worker; a reload puts the page under its control
    // and lets the worker cache runtime config (network-first).
    await page.reload()
    await page.waitForFunction(() => !!navigator.serviceWorker.controller)
  }
}

// Tests that change the deployed web container run only against the local
// compose stack (make test-e2e), never against a remote environment.
export const composeDir =
  process.env.E2E_COMPOSE_DIR ?? fileURLToPath(new URL('../../../', import.meta.url))
export const baseURL = process.env.E2E_BASE_URL ?? 'http://localhost:8080'
export const isLocalStack = ['localhost', '127.0.0.1'].includes(new URL(baseURL).hostname)

export function compose(...args: string[]) {
  return execFileSync('docker', ['compose', ...args], { cwd: composeDir, encoding: 'utf8' })
}

export function execInWeb(script: string) {
  return compose('exec', '-T', 'web', 'sh', '-c', script)
}

// Recreates the web container from its image, discarding any test changes.
export function resetWeb() {
  compose('up', '-d', '--force-recreate', '--wait', 'web')
}

// Signs in through the mock provider (always the same test user) and lands on `path`.
export async function signIn(page: Page, path = '/service/calendar') {
  await page.goto(path)
  await page.getByRole('link', { name: 'Увійти через Google' }).click()
  await expect(page.getByRole('button', { name: 'Вийти' })).toBeVisible()
}

// Gives the signed-in test user an organization if they have none yet.
export async function ensureOrganization(page: Page) {
  const res = await page.request.post('/api/organization', {
    headers: { Origin: new URL(baseURL).origin },
    data: { name: 'Студія e2e' },
  })
  expect([201, 409]).toContain(res.status())
}
