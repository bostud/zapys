import { expect, type Page, test } from '@playwright/test'
import { baseURL, ensureOrganization, signIn } from './support'

// Layout of the redesigned screens (workspace, home-dashboard, people,
// calendar, service-landing specs) on a small phone, a phone and a desktop.
// Screenshots land in test-results/screens/ for a visual review.

const origin = { Origin: new URL(baseURL).origin }
const widths = [
  { name: 'phone-320', width: 320, height: 640 },
  { name: 'phone-390', width: 390, height: 844 },
  { name: 'desktop-1280', width: 1280, height: 800 },
]

async function noHorizontalScroll(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)
}

async function shot(page: Page, name: string) {
  await page.screenshot({ path: `test-results/screens/${name}.png`, fullPage: true })
}

// On phones the bottom navigation must not hide the end of the page.
async function lastElementAboveNav(page: Page) {
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const nav = (await page.getByRole('navigation', { name: 'Розділи' }).boundingBox())!
  const last = (await page.locator('.workspace__content > *').last().boundingBox())!
  expect(last.y + last.height).toBeLessThanOrEqual(nav.y + 1)
}

for (const size of widths) {
  test.describe(size.name, () => {
    test.use({ viewport: { width: size.width, height: size.height } })
    const phone = size.width < 768

    test('guest sees the service page with the sign-in button and how to start', async ({
      page,
    }) => {
      await page.goto('/')
      await expect(page.getByRole('heading', { name: 'Як почати' })).toBeVisible()
      await expect(page.getByRole('link', { name: 'Увійти через Google' })).toBeInViewport()
      await expect(page.locator('.steps__item')).toHaveCount(4)

      const totals = page.getByRole('region', { name: 'Zapys у цифрах' })
      await expect(totals.getByRole('term')).toHaveText(['Користувачів', 'Організацій', 'Записів'])
      await expect(totals.getByRole('definition').first()).toHaveText(/^\d/)
      const signInCard = (await page.locator('.sign-in').boundingBox())!
      const totalsBox = (await totals.boundingBox())!
      const steps = (await page.locator('.landing__start').boundingBox())!
      expect(totalsBox.y).toBeGreaterThanOrEqual(signInCard.y + signInCard.height)
      if (phone) {
        expect(steps.y).toBeGreaterThanOrEqual(totalsBox.y + totalsBox.height)
      } else {
        // Under the sign-in card, beside «Як почати».
        expect(totalsBox.x).toBeCloseTo(signInCard.x, 0)
        expect(steps.x).toBeGreaterThanOrEqual(totalsBox.x + totalsBox.width)
        expect(steps.y).toBeLessThanOrEqual(signInCard.y + 1)
      }
      // No label is cut off or spills out of its card.
      for (const card of await totals.locator('.stat').all())
        expect(await card.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)

      await noHorizontalScroll(page)
      await shot(page, `landing-${size.name}`)
      await page.emulateMedia({ colorScheme: 'dark' })
      await shot(page, `landing-${size.name}-dark`)
    })

    test('totals in the millions stay inside their cards', async ({ page }) => {
      await page.route('**/api/stats', (route) =>
        route.fulfill({ json: { users: 1284067, organizations: 1284067, records: 1284067 } }),
      )
      await page.goto('/')
      const totals = page.getByRole('region', { name: 'Zapys у цифрах' })
      await expect(totals.getByRole('definition')).toHaveText(Array(3).fill(/^1\s284\s067$/))
      // The texts themselves: a card hides what spills only into its padding.
      for (const text of await totals.locator('.stat > *').all())
        expect(await text.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
      await noHorizontalScroll(page)
      await shot(page, `landing-millions-${size.name}`)
    })

    test('home, calendar, person card and the sections fit the screen', async ({ page }) => {
      await signIn(page, '/service')
      await ensureOrganization(page)
      const p = await page.request.post('/api/people', {
        headers: origin,
        data: {
          fullName: 'Олена Макет',
          phone: '+380671234567',
          socialLinks: ['https://instagram.com/olena'],
          referredById: null,
        },
      })
      expect(p.status()).toBe(201)
      const personId = ((await p.json()) as { id: string }).id

      const spentOn = new Date().toISOString().slice(0, 10)
      const e = await page.request.post('/api/expenses', {
        headers: origin,
        data: { spentOn, amount: 125050, purpose: 'Оренда' },
      })
      expect(e.status()).toBe(201)

      const nav = page.getByRole('navigation', { name: 'Розділи' })
      const pages: [string, string, () => Promise<unknown>][] = [
        [
          'home',
          '/service',
          () => expect(page.getByRole('list', { name: 'Модулі' })).toBeVisible(),
        ],
        ['calendar', '/service/calendar', () => expect(page.getByRole('grid')).toBeVisible()],
        [
          'person',
          `/service/people/${personId}`,
          () => expect(page.getByRole('link', { name: 'Записати' })).toBeVisible(),
        ],
        [
          'storage',
          '/service/storage',
          () => expect(page.getByRole('heading', { name: 'Склад' })).toBeVisible(),
        ],
        [
          'sales',
          '/service/sales',
          () => expect(page.getByRole('heading', { name: 'Продажі' })).toBeVisible(),
        ],
        [
          'expenses',
          '/service/expenses',
          () => expect(page.getByRole('cell', { name: 'Оренда' }).first()).toBeVisible(),
        ],
        [
          'finance',
          '/service/finance',
          () => expect(page.getByRole('slider', { name: 'Відрізок гістограми' })).toBeVisible(),
        ],
      ]
      for (const [name, path, ready] of pages) {
        await page.goto(path)
        await ready()
        await noHorizontalScroll(page)
        if (phone) {
          await expect(nav.getByRole('link')).toHaveCount(8)
          for (const link of await nav.getByRole('link').all()) {
            const b = (await link.boundingBox())!
            expect(b.width, name).toBeGreaterThanOrEqual(44)
            expect(b.height, name).toBeGreaterThanOrEqual(44)
          }
          // The current section is in view even when the bar has to scroll (320 px).
          await expect(nav.locator('[aria-current="page"]')).toBeInViewport({ ratio: 0.99 })
          if (size.width >= 390) {
            for (const link of await nav.getByRole('link').all())
              await expect(link).toBeInViewport({ ratio: 0.99 })
          }
          await lastElementAboveNav(page)
        }
        await page.evaluate(() => window.scrollTo(0, 0))
        await shot(page, `${name}-${size.name}`)
      }
    })
  })
}
