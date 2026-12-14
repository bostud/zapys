import { expect, type Page, test } from '@playwright/test'
import { baseURL, ensureOrganization, signIn } from './support'

// Browser scenarios of the calendar specs. The test user's organization
// persists between runs, so each run books its own person and service on its
// own future day.

const origin = { Origin: new URL(baseURL).origin }

async function seed(page: Page) {
  // Tests run in parallel: the random part keeps names apart within one millisecond.
  const run = Date.now().toString(36) + Math.random().toString(36).slice(2, 6)
  const letters = 'абвгдежзиклмнопрстуфхцчшщюяєії'
  const tag = [...run].map((c) => letters[parseInt(c, 36) % letters.length]).join('')
  const person = `Календар ${tag}`
  const service = `Послуга ${tag}`

  const p = await page.request.post('/api/people', {
    headers: origin,
    data: { fullName: person, phone: null, socialLinks: [], referredById: null },
  })
  expect(p.status()).toBe(201)
  const s = await page.request.post('/api/services', {
    headers: origin,
    data: { name: service, price: 60000, durationMinutes: 90 },
  })
  expect(s.status()).toBe(201)

  // A weekday in 2030–2037, different for each run.
  const day = new Date(Date.UTC(2030, 0, 1) + (Date.now() % 2900) * 86_400_000)
  while (day.getUTCDay() === 0 || day.getUTCDay() === 6) day.setUTCDate(day.getUTCDate() + 1)
  const date = day.toISOString().slice(0, 10)

  return { person, service, serviceId: ((await s.json()) as { id: string }).id, date }
}

// FullCalendar's time grid: the lane of one 15-minute slot.
const slot = (page: Page, time: string) =>
  page.locator(`.fc-timegrid-slot-lane[data-time="${time}:00"]`)

test('create a record on an empty slot, edit it in place, compare weeks, cancel it', async ({
  page,
}) => {
  await signIn(page, '/service/calendar')
  await ensureOrganization(page)
  const { person, service, serviceId, date } = await seed(page)
  const record = (time: string) =>
    page.getByRole('button', { name: `${time} ${person} · ${service}` })

  await page.goto(`/service/calendar?view=day&date=${date}`)
  await slot(page, '10:00').click()

  const editor = page.getByRole('dialog', { name: 'Новий запис' })
  await expect(editor.getByLabel('Дата')).toHaveValue(date)
  await expect(editor.getByLabel('Час')).toHaveValue('10:00')
  await editor.getByRole('combobox', { name: 'Людина' }).fill(person)
  await page.getByRole('option', { name: person }).click()
  await editor.getByRole('combobox', { name: 'Послуга' }).selectOption(serviceId)
  await expect(editor.getByLabel('Тривалість')).toHaveValue('90')
  await editor.getByRole('button', { name: 'Зберегти' }).click()

  await expect(editor).toBeHidden()
  await expect(record('10:00')).toBeVisible()
  expect(page.url()).toContain(`date=${date}`)

  // Edit in place: move it to 12:00 without leaving the page.
  await record('10:00').click()
  const edit = page.getByRole('dialog', { name: 'Запис' })
  await edit.getByLabel('Час').fill('12:00')
  await edit.getByRole('button', { name: 'Зберегти' }).click()
  await expect(edit).toBeHidden()
  await expect(record('12:00')).toBeVisible()
  await expect(record('10:00')).toHaveCount(0)

  // Week to week: the record's week against the one before.
  await page
    .getByRole('navigation', { name: 'Вкладки календаря' })
    .getByRole('link', { name: 'Порівняння' })
    .click()
  await expect(page.getByRole('button', { name: 'Тиждень до тижня' })).toHaveAttribute(
    'aria-pressed',
    'true',
  )
  await page.getByLabel('День у періоді A').fill(date)
  const row = page
    .getByRole('table', { name: 'Послуги' })
    .getByRole('row', { name: new RegExp(service) })
  await expect(row.getByRole('cell').first()).toHaveText('1')

  // Cancel it: it stays in the calendar, marked.
  await page.goto(`/service/calendar?view=day&date=${date}`)
  await record('12:00').click()
  await page
    .getByRole('dialog', { name: 'Запис' })
    .getByRole('button', { name: 'Скасувати запис' })
    .click()
  await expect(
    page.getByRole('button', { name: `12:00 ${person} · ${service} · скасовано` }),
  ).toBeVisible()
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test('the record editor opens as a bottom sheet', async ({ page }) => {
    await signIn(page, '/service/calendar')
    await ensureOrganization(page)
    await page.goto('/service/calendar?view=day&date=2030-01-02')
    await slot(page, '10:00').click()

    const editor = page.getByRole('dialog', { name: 'Новий запис' })
    await expect(editor).toHaveClass(/editor--sheet/)
    const box = (await editor.boundingBox())!
    expect(box.x).toBe(0)
    expect(box.width).toBe(390)
    expect(Math.round(box.y + box.height)).toBe(844)

    await editor.getByRole('button', { name: 'Закрити' }).click()
    await expect(editor).toBeHidden()
  })
})

test('book a person from their card: the calendar opens for them and the record gets the service colour', async ({
  page,
}) => {
  await signIn(page, '/service/calendar')
  await ensureOrganization(page)
  const { person, service, serviceId, date } = await seed(page)

  await page.goto('/service/people')
  await page.getByRole('searchbox', { name: 'Пошук людей' }).fill(person)
  await page.getByRole('link', { name: new RegExp(person) }).click()
  await page.getByRole('link', { name: 'Записати' }).click()

  await expect(page).toHaveURL(/\/service\/calendar\?.*view=day/)
  const hint = page.getByText(`Оберіть час для запису: ${person}`)
  await expect(hint).toBeVisible()
  // Move to this run's own free day; the chosen person stays in the address.
  const there = new URL(page.url())
  there.searchParams.set('date', date)
  await page.goto(there.toString())
  await expect(page.getByRole('heading', { level: 3 })).toContainText(date.slice(0, 4))
  await expect(hint).toBeVisible()
  await slot(page, '15:00').click()

  const editor = page.getByRole('dialog', { name: 'Новий запис' })
  await expect(editor.getByRole('combobox', { name: 'Людина' })).toHaveValue(person)
  await expect(editor.getByLabel('Час')).toHaveValue('15:00')
  await editor.getByRole('combobox', { name: 'Послуга' }).selectOption(serviceId)
  await editor.getByRole('button', { name: 'Зберегти' }).click()

  await expect(editor).toBeHidden()
  await expect(hint).toBeHidden()
  expect(page.url()).not.toContain('person=')
  const record = page.getByRole('button', { name: `15:00 ${person} · ${service}` })
  await expect(record).toBeVisible()
  await expect(page.locator('.fc-event', { has: record })).toHaveClass(/(^|\s)ev-\d(\s|$)/)
})
