import { expect, test } from '@playwright/test'

// Browser scenarios of the user-auth spec, against the compose stack with the
// mock OIDC provider (deploy/local/oidc.json signs in "Локальний розробник"
// without a login form). HTTP-only auth checks live in e2e/http.

const signInLink = 'Увійти через Google'

test('deep link survives sign-in, sign-out returns to the sign-in page', async ({ page }) => {
  await page.goto('/calendar?view=week')
  await page.getByRole('link', { name: signInLink }).click()

  // API → mock provider → callback → back to the deep link.
  await expect(page).toHaveURL(/\/calendar\?view=week$/)
  await expect(page.getByText('Локальний розробник', { exact: true })).toBeVisible()

  await page.getByRole('button', { name: 'Вийти' }).click()
  await expect(page.getByRole('link', { name: signInLink })).toBeVisible()

  // The session is gone server-side too.
  expect((await page.request.get('/api/me')).status()).toBe(401)
  await page.reload()
  await expect(page.getByRole('link', { name: signInLink })).toBeVisible()
})

test('sign-in start redirects to the provider with PKCE', async ({ request }) => {
  const res = await request.get('/api/auth/google/start?returnTo=%2Fpeople', { maxRedirects: 0 })
  expect(res.status()).toBe(302)
  const location = new URL(res.headers()['location'] ?? '')
  expect(location.pathname).toMatch(/\/authorize$/)
  expect(location.searchParams.get('code_challenge_method')).toBe('S256')
  expect(location.searchParams.get('state')).toBeTruthy()
  expect(location.searchParams.get('nonce')).toBeTruthy()
})

test('logout from a foreign origin is refused', async ({ request }) => {
  const res = await request.post('/api/auth/logout', {
    headers: { Origin: 'https://evil.example' },
  })
  expect(res.status()).toBe(403)
  expect((await res.json()).error.code).toBe('forbidden_origin')
})
