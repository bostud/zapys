import { expect, test } from '@playwright/test'
import { compose, isLocalStack } from './support'

// Browser scenario of the organization spec. The mock provider always signs in
// the same test user, so the test makes them "new" by deleting their
// organization in the local stack's database first.
test.skip(!isLocalStack, 'resets data in the local compose stack')

// A zone other than the image's default proves the API container has tzdata.
test.use({ timezoneId: 'Europe/Warsaw' })

function forgetTestUsersOrganization() {
  compose(
    'exec',
    '-T',
    'postgres',
    'sh',
    '-c',
    `psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "DELETE FROM organization.organizations WHERE owner_user_id IN (SELECT id FROM identity.users WHERE google_sub = 'local-developer')"`,
  )
}

test('a new user creates their organization once', async ({ page }) => {
  forgetTestUsersOrganization()

  await page.goto('/service/settings')
  await page.getByRole('link', { name: 'Увійти через Google' }).click()

  await expect(page.getByRole('heading', { name: 'Створіть організацію' })).toBeVisible()
  await expect(page.getByLabel('Часовий пояс')).toHaveValue('Europe/Warsaw')
  await expect(page.getByLabel('Валюта')).toHaveValue('UAH')

  await page.getByLabel('Назва').fill('Студія e2e')
  await page.getByLabel('Валюта').selectOption('EUR')
  await page.getByRole('button', { name: 'Створити' }).click()

  // Lands on the route it asked for.
  await expect(page.getByRole('heading', { name: 'Налаштування організації' })).toBeVisible()
  await expect(page).toHaveURL(/\/service\/settings$/)
  await expect(page.getByRole('banner')).toContainText('Студія e2e')
  await expect(page.getByLabel('Валюта')).toHaveValue('EUR')
  await expect(page.getByLabel('Часовий пояс')).toHaveValue('Europe/Warsaw')

  await page.reload()
  await expect(page.getByRole('heading', { name: 'Налаштування організації' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Створіть організацію' })).toHaveCount(0)
})
