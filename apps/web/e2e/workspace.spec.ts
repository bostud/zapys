import { expect, type Page, test } from '@playwright/test'
import { ensureOrganization, signIn, waitForServiceWorkerControl } from './support'

// Browser scenarios of the workspace spec: layout per viewport and the
// offline state of a section.

async function openWorkspace(page: Page, path: string) {
  await signIn(page, path)
  await ensureOrganization(page)
  await page.reload()
  await expect(page.getByRole('navigation', { name: 'Розділи' })).toBeVisible()
}

async function noHorizontalScroll(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)
}

test.describe('phone, 390 px', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('navigation is pinned to the bottom with large tap targets', async ({ page }) => {
    await openWorkspace(page, '/people')
    const nav = page.getByRole('navigation', { name: 'Розділи' })
    const box = (await nav.boundingBox())!
    expect(box.y + box.height).toBeGreaterThanOrEqual(844 - 1)
    expect(box.width).toBeGreaterThanOrEqual(390 - 1)

    for (const link of await nav.getByRole('link').all()) {
      const b = (await link.boundingBox())!
      expect(b.height).toBeGreaterThanOrEqual(44)
      expect(b.width).toBeGreaterThanOrEqual(44)
    }
    await noHorizontalScroll(page)

    await page.getByRole('link', { name: 'Склад' }).click()
    await expect(page).toHaveURL(/\/storage$/)
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Склад' })).toBeVisible()
  })
})

test.describe('desktop, 1280 px', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  test('navigation is at the side', async ({ page }) => {
    await openWorkspace(page, '/calendar')
    const nav = (await page.getByRole('navigation', { name: 'Розділи' }).boundingBox())!
    const heading = (await page.getByRole('heading', { name: 'Календар' }).boundingBox())!
    expect(nav.x + nav.width).toBeLessThanOrEqual(heading.x)
    expect(nav.height).toBeGreaterThan(nav.width)
    await noHorizontalScroll(page)
  })
})

test('a section offline shows "Немає з\'єднання", then loads when back online', async ({
  page,
  context,
}) => {
  await openWorkspace(page, '/people')
  await waitForServiceWorkerControl(page)

  await context.setOffline(true)
  await page.reload()
  await expect(page.getByRole('heading', { name: "Немає з'єднання" })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Повторити' })).toBeVisible()

  // Navigation keeps working.
  await page.getByRole('link', { name: 'Склад' }).click()
  await expect(page).toHaveURL(/\/storage$/)
  await expect(page.getByRole('heading', { name: "Немає з'єднання" })).toBeVisible()

  await context.setOffline(false)
  await expect(page.getByRole('heading', { name: 'Склад' })).toBeVisible()
  await expect(page.getByRole('heading', { name: "Немає з'єднання" })).toHaveCount(0)
})
