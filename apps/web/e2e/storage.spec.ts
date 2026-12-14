import { expect, test } from '@playwright/test'
import { ensureOrganization, signIn } from './support'

// The shared organization's currency may differ between runs (EUR, UAH…).
const money = (amount: string) => new RegExp(`^${amount}\\u00a0\\S+$`)

// Browser scenario of the storage spec. The test user's organization persists
// between runs, so the item name is unique per run.

test('add an item, receive with a total cost, write off a defect', async ({ page }) => {
  const name = `Крем ${Date.now().toString(36)}`
  const value = (label: string) =>
    page.getByRole('region', { name: 'Значення' }).getByText(label, { exact: true }).locator('+ dd')

  await signIn(page, '/service/storage')
  await ensureOrganization(page)
  await page.goto('/service/storage')

  await page.getByRole('link', { name: 'Додати товар' }).click()
  await page.getByLabel('Назва').fill(name)
  await page.getByLabel('Кількість').fill('10')
  await page.getByLabel('Ціна закупівлі').fill('120')
  await page.getByLabel('Ціна продажу').fill('200')
  await page.getByRole('button', { name: 'Зберегти' }).click()

  await expect(page.getByRole('heading', { name })).toBeVisible()
  await expect(value('Залишок')).toHaveText('10\u00a0шт')
  await expect(value('Прибуток з одиниці')).toHaveText(money('80,00'))

  // A receipt of 3 for 400,00 in total: 133,33 a unit.
  await page.getByRole('link', { name: 'Надходження' }).click()
  await page.getByLabel('Кількість').fill('3')
  await page.getByRole('radio', { name: 'загалом' }).check()
  await page.getByLabel('Вартість').fill('400')
  await expect(page.getByRole('form', { name: 'Надходження' }).getByRole('status')).toHaveText(
    /^За одиницю: 133,33\u00a0\S+$/,
  )
  await page.getByRole('button', { name: 'Оформити' }).click()
  await expect(value('Залишок')).toHaveText('13\u00a0шт')
  await expect(value('Ціна закупівлі')).toHaveText(money('133,33'))

  // Write off 2 as a defect; more than there is is refused.
  await page.getByRole('link', { name: 'Списання' }).click()
  await page.getByLabel('Кількість').fill('20')
  await page.getByRole('button', { name: 'Списати' }).click()
  await expect(page.getByRole('alert')).toHaveText('На складі лише 13\u00a0шт.')
  await page.getByLabel('Кількість').fill('2')
  await page.getByRole('button', { name: 'Списати' }).click()

  await expect(value('Залишок')).toHaveText('11\u00a0шт')
  await expect(value('Усього надійшло')).toHaveText('13\u00a0шт')
  const history = page.getByRole('table', { name: 'Історія рухів' })
  await expect(history.getByRole('row')).toHaveCount(4)
  await expect(history.getByRole('row').nth(1)).toContainText('Списання')
  await expect(history.getByRole('row').nth(1)).toContainText('брак')

  // The list shows the stock and is found by name.
  await page.getByRole('link', { name: '← Склад' }).click()
  await page.getByRole('searchbox', { name: 'Пошук товарів' }).fill(name)
  const row = page.getByRole('row', { name: new RegExp(name) })
  await expect(row).toHaveCount(1)
  await expect(row).toContainText('11\u00a0шт')
})
