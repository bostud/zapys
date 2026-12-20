import { expect, type Page, test } from '@playwright/test'
import { ensureOrganization, signIn } from './support'

// Browser scenarios of the theme-preference spec: the device scheme, the
// stored choice across reloads and sessions, and the theme before first paint.

const htmlTheme = (page: Page) => page.locator('html').getAttribute('data-theme')
const themeButton = (page: Page) => page.getByRole('banner').getByRole('button', { name: 'Тема' })

async function choose(page: Page, label: 'Світла' | 'Темна' | 'Як у системі') {
  await themeButton(page).click()
  await page.getByRole('menuitemradio', { name: label }).click()
}

test.describe('a device in the dark scheme', () => {
  test.use({ colorScheme: 'dark' })

  test('follows the device until a choice, and live when it changes', async ({ page }) => {
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    await themeButton(page).click()
    await expect(page.getByRole('menuitemradio', { checked: true })).toHaveText('Як у системі')
    await page.keyboard.press('Escape')

    await page.emulateMedia({ colorScheme: 'light' })
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  })
})

test('a dark choice on a light device is there from the first frame after a reload', async ({
  page,
}) => {
  await page.goto('/')
  expect(await htmlTheme(page)).toBe('light')
  await choose(page, 'Темна')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')

  // Records the theme when <body> is parsed: after the head script, before the app's modules.
  await page.addInitScript(() => {
    new MutationObserver((_, obs) => {
      if (!document.body) return
      ;(window as unknown as { themeAtBody: string | null }).themeAtBody =
        document.documentElement.getAttribute('data-theme')
      obs.disconnect()
    }).observe(document, { childList: true, subtree: true })
  })
  await page.reload()
  expect(
    await page.evaluate(() => (window as unknown as { themeAtBody: string }).themeAtBody),
  ).toBe('dark')
  await expect(page.locator('meta[name="theme-color"]')).toHaveAttribute('content', /^#0b1f1c$/i)
  const background = await page.evaluate(
    () => getComputedStyle(document.documentElement).backgroundImage,
  )
  expect(background).toContain('linear-gradient')
})

test('the choice stays after signing in and out', async ({ page }) => {
  await page.goto('/')
  await choose(page, 'Темна')
  await signIn(page, '/service')
  await ensureOrganization(page)
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.getByRole('button', { name: 'Вийти' }).click()
  await expect(page.getByRole('button', { name: 'Вийти' })).toBeHidden()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})

test.describe('phone, 390 px', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('the dark home page fits the screen and the theme button is large enough', async ({
    page,
  }) => {
    await signIn(page, '/service')
    await ensureOrganization(page)
    await page.reload()
    await choose(page, 'Темна')
    await expect(page.getByRole('heading', { name: 'Головна' })).toBeVisible()
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    )
    expect(overflow).toBeLessThanOrEqual(0)
    const box = (await themeButton(page).boundingBox())!
    expect(box.width).toBeGreaterThanOrEqual(44)
    expect(box.height).toBeGreaterThanOrEqual(44)
  })
})
