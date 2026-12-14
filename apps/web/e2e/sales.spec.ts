import { expect, type Page, test } from '@playwright/test'
import { baseURL, ensureOrganization, signIn } from './support'

// Browser scenario of the sales spec. The test user's organization persists
// between runs, so each run sells to its own person from its own items.

const origin = { Origin: new URL(baseURL).origin }
// The shared organization's currency may differ between runs (EUR, UAH…).
const money = (amount: string) => new RegExp(`^${amount}\\u00a0\\S+$`)

async function seed(page: Page) {
  const run = Date.now().toString(36)
  const tag = [...run].map((c) => 'абвгдежзиклмнопрстуфхцчшщюяєії'[parseInt(c, 36)]).join('')
  const person = `Покупець ${tag}`
  const p = await page.request.post('/api/people', {
    headers: origin,
    data: { fullName: person, phone: null, socialLinks: [], referredById: null },
  })
  expect(p.status()).toBe(201)
  const item = async (name: string, quantity: number, buyPrice: number, sellPrice: number) => {
    const res = await page.request.post('/api/storage/items', {
      headers: origin,
      data: { name: `${name} ${tag}`, quantity, buyPrice, sellPrice },
    })
    expect(res.status()).toBe(201)
    return ((await res.json()) as { id: string }).id
  }
  return {
    person,
    cream: await item('Крем', 16, 12000, 20000),
    oil: await item('Олія', 5, 9000, 15000),
  }
}

test('sell two items with 10 % off, check profit and stock, cancel and get the stock back', async ({
  page,
}) => {
  await signIn(page, '/service/sales')
  await ensureOrganization(page)
  const { person, cream, oil } = await seed(page)
  const stock = async (id: string) => {
    await page.goto(`/service/storage/${id}`)
    return page
      .getByRole('region', { name: 'Значення' })
      .getByText('Залишок', { exact: true })
      .locator('+ dd')
  }
  const figure = (label: string) =>
    page
      .getByRole('region', { name: 'Розрахунок' })
      .getByText(label, { exact: true })
      .locator('+ dd')
  const line = (n: number) => page.getByRole('group', { name: `Рядок ${n}` })

  await page.goto('/service/sales')
  await page.getByRole('link', { name: 'Оформити продаж' }).click()
  await page.getByRole('combobox', { name: 'Покупець' }).fill(person)
  await page.getByRole('option', { name: person }).click()
  await line(1).getByLabel('Товар').selectOption(cream)
  await line(1).getByLabel('Кількість').fill('2')
  await page.getByRole('button', { name: 'Додати товар' }).click()
  await line(2).getByLabel('Товар').selectOption(oil)
  await page.getByRole('radio', { name: 'Відсоток' }).check()
  await page.getByLabel('Відсоток знижки').fill('10')

  // 2 × 200,00 + 150,00 = 550,00; 10 % off: 495,00; cost 330,00.
  await expect(figure('Сума')).toHaveText(money('550,00'))
  await expect(figure('До сплати')).toHaveText(money('495,00'))
  await expect(figure('Прибуток')).toHaveText(money('165,00'))
  await page.getByRole('button', { name: 'Оформити продаж' }).click()

  await expect(page.getByRole('heading', { name: /^Продаж / })).toBeVisible()
  await expect(page.getByRole('link', { name: person })).toBeVisible()
  await expect(figure('Прибуток')).toHaveText(money('165,00'))
  const saleURL = page.url()

  await expect(await stock(cream)).toHaveText('14 шт')
  await expect(await stock(oil)).toHaveText('4 шт')
  await expect(
    page.getByRole('table', { name: 'Історія рухів' }).getByRole('row').nth(1),
  ).toContainText('Продаж')

  await page.goto(saleURL)
  await page.getByRole('button', { name: 'Скасувати продаж' }).click()
  await page.getByRole('button', { name: 'Так, скасувати' }).click()
  await expect(page.getByText(/^Скасовано /)).toBeVisible()

  await expect(await stock(cream)).toHaveText('16 шт')
  await expect(await stock(oil)).toHaveText('5 шт')
})
