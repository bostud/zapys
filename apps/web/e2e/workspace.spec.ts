import { expect, type Page, test } from '@playwright/test'
import { baseURL, ensureOrganization, signIn, waitForServiceWorkerControl } from './support'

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

// home-dashboard spec: «Блок підсумку», «Вибір періоду підсумку», «Перехід з підсумку в календар».
test('the home page summary switches to this month and leads to the month calendar', async ({
  page,
}) => {
  await openWorkspace(page, '/service')
  const summary = page.getByRole('region', { name: 'Підсумок' })
  await expect(summary).toBeVisible()
  for (const label of ['Записи', 'Послуги', 'Люди']) {
    await expect(summary.getByText(label, { exact: true })).toBeVisible()
  }
  await expect(summary.getByText(/\d+ \/ \d+/)).toBeVisible()

  const select = summary.getByRole('combobox', { name: 'Період підсумку' })
  await expect(select).toHaveValue('week')
  await select.selectOption({ label: 'Цей місяць' })
  await expect(page).toHaveURL(/\/service\?period=month$/)
  const month = new Intl.DateTimeFormat('uk', { month: 'long', year: 'numeric' })
    .format(new Date())
    .replace(/\s*р\.$/, '')
  await expect(summary.getByText(month, { exact: true })).toBeVisible()

  await summary.getByRole('link').click()
  await expect(page).toHaveURL(/\/service\/calendar\?view=month&date=\d{4}-\d{2}-\d{2}$/)
  await expect(page.getByRole('button', { name: 'Місяць' })).toHaveAttribute('aria-pressed', 'true')
})

// home-dashboard spec: «Записи на сьогодні», «Скасування й відновлення запису з головної»,
// «Перенесення запису з головної». The organization persists between runs, so
// the record gets its own person and is deleted at the end.
test('the home page lists today’s record above the summary; finish, cancel, restore, move to tomorrow', async ({
  page,
}) => {
  await openWorkspace(page, '/service')
  const origin = { Origin: new URL(baseURL).origin }
  const tag = [...(Date.now().toString(36) + Math.random().toString(36).slice(2, 6))]
    .map((c) => 'абвгдежзиклмнопрстуфхцчшщюяєії'[parseInt(c, 36) % 30])
    .join('')
  const person = `Сьогодні ${tag}`
  const service = `Послуга ${tag}`
  const p = await page.request.post('/api/people', {
    headers: origin,
    data: { fullName: person, phone: null, socialLinks: [], referredById: null },
  })
  expect(p.status()).toBe(201)
  const s = await page.request.post('/api/services', {
    headers: origin,
    data: { name: service, price: 60000, durationMinutes: 60 },
  })
  expect(s.status()).toBe(201)
  // Started 10 minutes ago: in progress, and still today unless run just after midnight.
  const startsAt = new Date(Math.floor(Date.now() / 60_000) * 60_000 - 10 * 60_000)
    .toISOString()
    .replace('.000', '')
  const r = await page.request.post('/api/calendar/records', {
    headers: origin,
    data: {
      personId: ((await p.json()) as { id: string }).id,
      serviceId: ((await s.json()) as { id: string }).id,
      startsAt,
    },
  })
  expect(r.status()).toBe(201)
  const recordId = ((await r.json()) as { id: string }).id

  try {
    await page.reload()
    const today = page.getByRole('region', { name: 'Сьогодні' })
    const row = today.getByRole('listitem').filter({ hasText: person })
    await expect(row).toBeVisible()
    await expect(row.getByText(service)).toBeVisible()
    const summary = (await page.getByRole('region', { name: 'Підсумок' }).boundingBox())!
    expect((await today.boundingBox())!.y).toBeLessThan(summary.y)
    await expect(row.getByText('Триває')).toBeVisible()

    await row.getByRole('button', { name: new RegExp(`^Завершити запис .*${person}$`) }).click()
    await expect(row.getByText('Завершено')).toBeVisible()
    await expect(row.getByText('Триває')).toBeHidden()

    await row.getByRole('button', { name: new RegExp(`^Скасувати запис .*${person}$`) }).click()
    await expect(row.getByText('Скасовано')).toBeVisible()
    await row.getByRole('button', { name: new RegExp(`^Відновити запис .*${person}$`) }).click()
    await expect(row.getByText('Скасовано')).toBeHidden()

    await row.getByRole('button', { name: new RegExp(`^Перенести запис .*${person}$`) }).click()
    const form = row.getByRole('form')
    const date = await form.getByLabel('Дата').inputValue()
    const time = await form.getByLabel('Час').inputValue()
    const [y, m, d] = date.split('-').map(Number)
    const tomorrow = new Date(Date.UTC(y!, m! - 1, d! + 1)).toISOString().slice(0, 10)
    await form.getByLabel('Дата').fill(tomorrow)
    await form.getByRole('button', { name: 'Зберегти' }).click()
    await expect(today.getByText(person)).toBeHidden()

    await page.goto(`/service/calendar?view=day&date=${tomorrow}`)
    await expect(page.getByRole('button', { name: `${time} ${person} · ${service}` })).toBeVisible()
  } finally {
    await page.request.delete(`/api/calendar/records/${recordId}`, { headers: origin })
  }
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
