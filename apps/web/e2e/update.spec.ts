import { expect, test } from '@playwright/test'
import { execInWeb, isLocalStack, resetWeb, waitForServiceWorkerControl } from './support'

// web-pwa-shell: controlled update. A real "deployment" is simulated by changing
// sw.js inside the running web container; it runs in its own project after all
// other tests (playwright.config.ts) and recreates the container afterwards.
test.skip(!isLocalStack, 'mutates the web container; local compose stack only')

const SW = '/usr/share/nginx/html/sw.js'

test.beforeAll(resetWeb)
test.afterAll(resetWeb)

test('a new version is offered and activated only after confirmation', async ({ page }) => {
  await page.goto('/')
  await waitForServiceWorkerControl(page)
  await expect(page.getByRole('alert')).toHaveCount(0)

  execInWeb(`echo '// e2e: next release' >> ${SW}`)
  await page.evaluate(async () => {
    await (await navigator.serviceWorker.getRegistration())?.update()
  })

  const banner = page.getByRole('alert')
  await expect(banner).toContainText('Доступна нова версія')

  // Nothing is activated until the user confirms.
  expect(
    await page.evaluate(async () => !!(await navigator.serviceWorker.getRegistration())?.waiting),
  ).toBe(true)

  await Promise.all([
    page.waitForEvent('load'),
    banner.getByRole('button', { name: 'Оновити' }).click(),
  ])

  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(
    await page.evaluate(async () => !!(await navigator.serviceWorker.getRegistration())?.waiting),
  ).toBe(false)
  await expect(page.getByRole('status')).toHaveAttribute('data-status', 'online')
  await expect(page.getByRole('status')).toBeEmpty()
})
