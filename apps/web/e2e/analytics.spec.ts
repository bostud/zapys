import { expect, type Page, test } from '@playwright/test'
import { ensureOrganization, signIn } from './support'

// Browser scenarios of the usage-analytics spec. The compose stack runs without
// a measurement ID; the scenarios with analytics on serve their own /config.js
// and a stub Google tag, so nothing reaches Google from a test run.

// page.route does not see requests made by a service worker (config.js is
// fetched network-first by it), so these scenarios run without one.
test.use({ serviceWorkers: 'block' })

const GOOGLE = /googletagmanager\.com|google-analytics\.com|analytics\.google\.com/
const banner = (page: Page) => page.getByRole('region', { name: 'Cookies аналітики' })

/** Turns analytics on with a stub tag: hits stay in window.dataLayer. */
async function withAnalytics(page: Page, tag: 'stub' | 'blocked' = 'stub') {
  await page.route('**/config.js', (route) =>
    route.fulfill({
      contentType: 'text/javascript',
      body: `window.__APP_CONFIG__ = { environment: "production", gaMeasurementId: "G-TEST123" }`,
    }),
  )
  await page.route('https://www.googletagmanager.com/**', (route) =>
    tag === 'blocked'
      ? route.abort('blockedbyclient')
      : route.fulfill({ contentType: 'text/javascript', body: '/* stub gtag.js */' }),
  )
  await page.route(/google-analytics\.com|analytics\.google\.com/, (route) => route.abort())
}

/** What the portal handed to the Google tag on the current page. */
function hits(page: Page) {
  return page.evaluate(() =>
    ((window as { dataLayer?: unknown[] }).dataLayer ?? []).map((a) =>
      Array.from(a as ArrayLike<unknown>),
    ),
  )
}

async function gaCookies(page: Page) {
  return (await page.context().cookies()).filter((c) => /^_ga(_|$)/.test(c.name))
}

function uniqueName() {
  const run = Date.now().toString().slice(-7)
  const tag = [...run].map((d) => 'абвгдежзик'[Number(d)]).join('')
  return { name: `Аналітика ${tag}`, phone: `67${run}` }
}

async function addPerson(page: Page, name: string, phone: string) {
  await page.goto('/service/people/new')
  await page.getByLabel("Повне ім'я").fill(name)
  await page.getByLabel('Телефон').pressSequentially(phone)
  await page.getByRole('button', { name: 'Зберегти' }).click()
  await expect(page.getByRole('heading', { name })).toBeVisible()
}

test('without a measurement ID nothing goes to Google and there is no banner', async ({ page }) => {
  const google: string[] = []
  page.on('request', (r) => {
    if (GOOGLE.test(r.url())) google.push(r.url())
  })

  await page.goto('/')
  await expect(page.getByRole('link', { name: 'Увійти через Google' })).toBeVisible()
  await expect(banner(page)).toHaveCount(0)
  await signIn(page, '/service/people')
  await page.getByRole('link', { name: 'Додати людину' }).click()

  await expect(banner(page)).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Cookies' })).toHaveCount(0)
  expect(google).toEqual([])
})

test('asks for consent, keeps a refusal and sets no _ga cookies', async ({ page }) => {
  await withAnalytics(page)
  await page.goto('/')

  await expect(banner(page)).toBeVisible()
  expect(await hits(page)).toContainEqual([
    'consent',
    'default',
    expect.objectContaining({ analytics_storage: 'denied' }),
  ])
  expect(await gaCookies(page)).toEqual([])

  await banner(page).getByRole('button', { name: 'Відхилити' }).click()
  await expect(banner(page)).toHaveCount(0)
  await page.reload()
  await expect(page.getByRole('link', { name: 'Увійти через Google' })).toBeVisible()
  await expect(banner(page)).toHaveCount(0)
  expect(await gaCookies(page)).toEqual([])

  // «Cookies» opens the choice again.
  await page.getByRole('button', { name: 'Cookies' }).click()
  await expect(banner(page)).toContainText('Зараз аналітику відхилено.')
})

test('page views carry :id and no search; events carry no personal data', async ({ page }) => {
  await withAnalytics(page)
  await page.goto('/')
  await banner(page).getByRole('button', { name: 'Прийняти' }).click()
  await signIn(page, '/service/people')
  await ensureOrganization(page)

  const { name, phone } = uniqueName()
  await addPerson(page, name, phone)

  const afterCreate = await hits(page)
  expect(afterCreate.filter((h) => h[0] === 'event' && h[1] === 'person_created')).toEqual([
    ['event', 'person_created'],
  ])
  // The card opened in the app: its address with the person's ID became :id.
  expect(afterCreate).toContainEqual([
    'event',
    'page_view',
    { page_location: expect.stringMatching(/\/service\/people\/:id$/) },
  ])

  // A search changes only the query: no page view, and the text never leaves.
  await page.getByRole('link', { name: 'Люди' }).first().click()
  await page.getByRole('searchbox', { name: 'Пошук людей' }).fill(name)
  await expect(page).toHaveURL(/q=/)

  const sent = JSON.stringify(await hits(page))
  expect(sent).not.toContain(name)
  expect(sent).not.toContain(phone.slice(-7))
  expect(sent).not.toContain('q=')
  expect(sent).not.toMatch(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i)
})

test('a blocked Google tag does not get in the way', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await withAnalytics(page, 'blocked')
  await page.goto('/')
  await banner(page).getByRole('button', { name: 'Відхилити' }).click()
  await signIn(page, '/service/people')
  await ensureOrganization(page)

  const { name, phone } = uniqueName()
  await addPerson(page, name, phone)

  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(errors).toEqual([])
})
