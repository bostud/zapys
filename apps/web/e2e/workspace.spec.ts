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
    await openWorkspace(page, '/service/people')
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
    await expect(page).toHaveURL(/\/service\/storage$/)
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Склад' })).toBeVisible()
  })
})

test.describe('desktop, 1280 px', () => {
  test.use({ viewport: { width: 1280, height: 800 } })

  test('navigation is at the side', async ({ page }) => {
    await openWorkspace(page, '/service/calendar')
    const nav = (await page.getByRole('navigation', { name: 'Розділи' }).boundingBox())!
    const heading = (await page.getByRole('heading', { name: 'Календар' }).boundingBox())!
    expect(nav.x + nav.width).toBeLessThanOrEqual(heading.x)
    expect(nav.height).toBeGreaterThan(nav.width)
    await noHorizontalScroll(page)
  })
})

test('the home page lists every module and the organization name leads back to it', async ({
  page,
}) => {
  await openWorkspace(page, '/service')
  await expect(page).toHaveURL(/\/service$/)
  const modules = page.getByRole('list', { name: 'Модулі' })
  await expect(modules.getByRole('link')).toHaveCount(6)
  await modules.getByRole('link', { name: /Налаштування/ }).click()
  await expect(page.getByRole('heading', { name: 'Налаштування організації' })).toBeVisible()
  await page.getByRole('banner').getByTitle('На головну').click()
  await expect(page).toHaveURL(/\/service$/)
  await expect(page.getByRole('heading', { name: 'Головна' })).toBeVisible()
})

test('a section offline shows "Немає з\'єднання", then loads when back online', async ({
  page,
  context,
}) => {
  await openWorkspace(page, '/service/people')
  await waitForServiceWorkerControl(page)

  await context.setOffline(true)
  await page.reload()
  await expect(page.getByRole('heading', { name: "Немає з'єднання" })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Повторити' })).toBeVisible()

  // Navigation keeps working.
  await page.getByRole('link', { name: 'Склад' }).click()
  await expect(page).toHaveURL(/\/service\/storage$/)
  await expect(page.getByRole('heading', { name: "Немає з'єднання" })).toBeVisible()

  await context.setOffline(false)
  await expect(page.getByRole('heading', { name: 'Склад' })).toBeVisible()
  await expect(page.getByRole('heading', { name: "Немає з'єднання" })).toHaveCount(0)
})

test('a former address opens the same page under /service', async ({ page }) => {
  await openWorkspace(page, '/service')
  await page.goto('/calendar?view=week')
  await expect(page).toHaveURL(/\/service\/calendar\?view=week$/)
  await expect(page.getByRole('button', { name: 'Тиждень' })).toHaveAttribute(
    'aria-pressed',
    'true',
  )
})

test('«Zapys» in the header opens the service page in a new tab', async ({ page, context }) => {
  await openWorkspace(page, '/service/storage')
  const [tab] = await Promise.all([
    context.waitForEvent('page'),
    page.getByRole('banner').getByRole('link', { name: 'Zapys' }).click(),
  ])
  await expect(tab).toHaveURL(/\/$/)
  await expect(tab.getByRole('heading', { name: 'Як почати' })).toBeVisible()
  await expect(tab.getByRole('link', { name: 'Відкрити Zapys' })).toBeVisible()
  // The work stays where it was.
  await expect(page).toHaveURL(/\/service\/storage$/)
  await tab.close()
})

test.describe('«← Головна» on a module page', () => {
  test('is there on a phone and leads to the home page', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await openWorkspace(page, '/service/storage')
    const back = page.getByRole('link', { name: '← Головна' })
    await expect(back).toBeVisible()
    expect((await back.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    await back.click()
    await expect(page).toHaveURL(/\/service$/)
    await expect(page.getByRole('list', { name: 'Модулі' })).toBeVisible()
  })

  test('is hidden on a desktop', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await openWorkspace(page, '/service/storage')
    await expect(page.getByRole('heading', { name: 'Склад' })).toBeVisible()
    await expect(page.getByRole('link', { name: '← Головна' })).toBeHidden()
  })
})
