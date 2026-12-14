import { expect, test } from '@playwright/test'
import { ensureOrganization, signIn } from './support'

// Browser scenario of the people spec. The test user's organization persists
// between runs, so names and phone digits are unique per run.

test('add people with a referral, find by phone digits, archive', async ({ page }) => {
  const run = Date.now().toString().slice(-7)
  // Names carry the run id in letters, so a digit search hits only the phone.
  const tag = [...run].map((d) => 'абвгдежзик'[Number(d)]).join('')
  const olena = `Олена ${tag}`
  const irina = `Ірина ${tag}`

  await signIn(page, '/service/people')
  await ensureOrganization(page)
  await page.goto('/service/people')

  // First person: name and phone.
  await page.getByRole('link', { name: 'Додати людину' }).click()
  await page.getByLabel("Повне ім'я").fill(olena)
  await page.getByLabel('Телефон').pressSequentially(`67${run}`)
  await page.getByRole('button', { name: 'Зберегти' }).click()
  await expect(page.getByRole('heading', { name: olena })).toBeVisible()

  // Second person, referred by the first.
  await page.goto('/service/people/new')
  await page.getByLabel("Повне ім'я").fill(irina)
  await page.getByRole('combobox', { name: 'Від кого' }).fill(olena)
  await page.getByRole('option', { name: olena }).click()
  await page.getByRole('button', { name: 'Зберегти' }).click()
  await expect(page.getByRole('heading', { name: irina })).toBeVisible()
  await expect(page.getByRole('link', { name: olena })).toBeVisible()

  // Find the first one by phone digits.
  await page.goto('/service/people')
  await page.getByRole('searchbox', { name: 'Пошук людей' }).fill(run.slice(-5))
  const list = page.getByRole('list', { name: 'Люди' })
  await expect(list.getByRole('link')).toHaveCount(1)
  await list.getByRole('link', { name: new RegExp(olena) }).click()
  await expect(page.getByRole('list', { name: 'Привела' })).toContainText(irina)

  // Archive: gone from the default list, present in «Архів».
  await page.getByRole('button', { name: 'Архівувати' }).click()
  await expect(page.getByText('У архіві')).toBeVisible()
  await page.goto(`/service/people?q=${encodeURIComponent(olena)}`)
  await expect(page.getByText('Нікого не знайдено.')).toBeVisible()
  const archive = page.getByRole('checkbox', { name: 'Архів' })
  await archive.click()
  await expect(archive).toBeChecked()
  await expect(
    page.getByRole('list', { name: 'Люди' }).getByRole('link', { name: new RegExp(olena) }),
  ).toBeVisible()
})
