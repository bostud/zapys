import { expect, test } from '@playwright/test'
import { waitForServiceWorkerControl } from './support'

// Browser-only scenarios of the web-pwa-shell spec. Everything observable over
// plain HTTP (health, manifest, icons, config.js, routing) is checked by
// go-api-tester in e2e/http (make test-e2e-http).

test('shell opens offline and shows "немає з\'єднання"', async ({ page, context }) => {
  await page.goto('/')
  await waitForServiceWorkerControl(page)
  await expect(page.getByRole('status')).toHaveAttribute('data-status', 'online')
  await expect(page.getByRole('status')).toBeEmpty()

  await context.setOffline(true)
  await page.reload()

  await expect(page.getByRole('heading', { name: 'Zapys', level: 1 })).toBeVisible()
  await expect(page.getByRole('status')).toHaveText("немає з'єднання")
  await context.setOffline(false)
})

test('service worker never serves /api/ from cache', async ({ page, context }) => {
  await page.goto('/')
  await waitForServiceWorkerControl(page)

  const online = await page.evaluate(async () => (await fetch('/api/healthz')).status)
  expect(online).toBe(200)

  const cachedApiUrls = await page.evaluate(async () => {
    const urls: string[] = []
    for (const name of await caches.keys()) {
      for (const req of await (await caches.open(name)).keys()) urls.push(req.url)
    }
    return urls.filter((u) => new URL(u).pathname.startsWith('/api/'))
  })
  expect(cachedApiUrls).toEqual([])

  // Offline, an API request must fail instead of being answered from cache.
  await context.setOffline(true)
  const offlineResult = await page.evaluate(() =>
    fetch('/api/healthz').then(
      (r) => `answered ${r.status}`,
      () => 'network error',
    ),
  )
  expect(offlineResult).toBe('network error')
  await context.setOffline(false)
})

test('the bundled Inter font works offline and nothing is fetched from other sites', async ({
  page,
  context,
}) => {
  const foreign: string[] = []
  page.on('request', (r) => {
    const host = new URL(r.url()).hostname
    if (!['localhost', '127.0.0.1'].includes(host) && !r.url().startsWith('data:'))
      foreign.push(r.url())
  })
  await page.goto('/')
  await waitForServiceWorkerControl(page)

  await context.setOffline(true)
  await page.reload()
  await expect(page.getByRole('status')).toHaveText("немає з'єднання")
  await page.evaluate(() => document.fonts.ready)
  const inter = await page.evaluate(() => document.fonts.check('16px "Inter Variable"', 'Запис'))
  const loaded = await page.evaluate(() =>
    [...document.fonts].some((f) => f.family.includes('Inter') && f.status === 'loaded'),
  )
  await context.setOffline(false)

  expect(inter).toBe(true)
  expect(loaded).toBe(true)
  expect(foreign).toEqual([])
})
