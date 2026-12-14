import { expect, test } from '@playwright/test'
import { ensureOrganization, signIn } from './support'

// Browser scenario of the service-catalog spec. The test user's organization
// persists between runs, so the service name is unique per run.

test('add a service, change its price, deactivate it, find it under «Усі»', async ({ page }) => {
  const name = `Манікюр ${Date.now().toString(36)}`
  const row = () => page.getByRole('row', { name: new RegExp(name) })

  await signIn(page, '/service/services')
  await ensureOrganization(page)
  await page.goto('/service/services')

  await page.getByRole('link', { name: 'Додати послугу' }).click()
  await page.getByLabel('Назва').fill(name)
  await page.getByLabel('Вартість').fill('600')
  await page.getByLabel('Тривалість').selectOption({ label: '1 год 30 хв' })
  await page.getByRole('button', { name: 'Зберегти' }).click()

  await expect(row()).toContainText('600,00')
  await expect(row()).toContainText('1 год 30 хв')
  await expect(row()).toContainText('—')

  // Change the price.
  await row().getByRole('link', { name }).click()
  await page.getByLabel('Вартість').fill('650,50')
  await page.getByRole('button', { name: 'Зберегти' }).click()
  await expect(row()).toContainText('650,50')

  // Deactivate: gone from the default list, marked under «Усі».
  await row().getByRole('link', { name }).click()
  await page.getByRole('button', { name: 'Деактивувати' }).click()
  await expect(page.getByRole('button', { name: 'Активувати' })).toBeVisible()
  await page.getByRole('link', { name: '← Послуги' }).click()
  await expect(
    page.getByRole('table', { name: 'Послуги' }).or(page.getByText('Активних послуг немає.')),
  ).toBeVisible()
  await expect(row()).toHaveCount(0)
  await page.getByLabel('Показати').selectOption({ label: 'Усі' })
  await expect(row()).toContainText('неактивна')
})
