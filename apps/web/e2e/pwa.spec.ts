import { expect, test } from '@playwright/test'
import { waitForServiceWorkerControl } from './support'

// Browser-only scenarios of the web-pwa-shell spec. Everything observable over
// plain HTTP (health, manifest, icons, config.js, routing) is checked by
// go-api-tester in e2e/http (make test-e2e-http).

test('shell opens offline and shows "немає з\'єднання"', async ({ page, context }) => {
  await page.goto('/')
  await waitForServiceWorkerControl(page)
  await expect(page.getByRole('status')).toHaveText("з'єднано")

  await context.setOffline(true)
  await page.reload()

  await expect(page.getByRole('heading', { name: 'Zapys' })).toBeVisible()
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
