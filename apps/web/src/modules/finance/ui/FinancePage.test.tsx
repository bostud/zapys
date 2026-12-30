import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { Link, Route, Routes } from 'react-router'
import { describe, expect, it } from 'vitest'
import { apiUrl, server } from '../../../test/msw'
import { ExpensesSection } from '../../expenses/ui/ExpensesSection'
import { fakeExpensesApi } from '../../expenses/ui/testKit'
import { renderWithRouter } from '../../services/ui/testKit'
import type { IncomeOperation } from '../domain/finance'
import { FinancePage } from './FinancePage'
import { fakeFinanceApi } from './testKit'

// Thursday 2026-05-14 12:00 in Kyiv.
const NOW = new Date('2026-05-14T09:00:00Z')
const TZ = 'Europe/Kyiv'
const open = (search = '') =>
  renderWithRouter(
    <FinancePage tz={TZ} now={NOW} />,
    `/service/finance${search}`,
    '/service/finance',
  )
const location = () => screen.getByTestId('location').textContent
const text = (el: Element) => el.textContent!.replace(/\u00a0/g, ' ')
const region = (name: string) => screen.findByRole('region', { name })
const rows = async (name: string) =>
  within((await screen.findByRole('table', { name })).querySelector('tbody')!)
    .getAllByRole('row')
    .map((r) => [...r.children].map(text))

const uah = (amount: number) => ({ amount, currency: 'UAH' })
const sale: IncomeOperation = {
  kind: 'sale',
  id: 's1',
  at: '2026-05-14T12:00:00+03:00',
  amount: uah(49500),
  personName: 'Олена',
  serviceName: null,
}
const visit: IncomeOperation = {
  kind: 'visit',
  id: 'v1',
  at: '2026-05-14T10:00:00+03:00',
  amount: uah(50000),
  personName: 'Ірина',
  serviceName: 'Манікюр',
}
const rent = { id: 'x1', spentOn: '2026-05-10', amount: 125050, purpose: 'Оренда' }

function setup({ income = [sale, visit], expenses = [rent] } = {}) {
  const spent = fakeExpensesApi(expenses)
  const finance = fakeFinanceApi(income, spent.expenses)
  const asked = (path: string) =>
    [...finance.requests, ...spent.requests.map((r) => r.url)]
      .filter((u) => u.pathname === path)
      .map((u) => `${u.searchParams.get('from')} ${u.searchParams.get('to')}`)
  return { spent, finance, asked }
}

describe('FinancePage', () => {
  it('shows the current month: chart, totals, income, expenses, in this order', async () => {
    const { asked } = setup()
    open()
    expect(await rows('Дохідні операції')).toEqual([
      ['14.05.2026 12:00', 'Продаж', 'Олена', '', '495,00 грн'],
      ['14.05.2026 10:00', 'Візит', 'Ірина', 'Манікюр', '500,00 грн'],
    ])
    expect(await rows('Витратні операції')).toEqual([['10.05.2026', 'Оренда', '1 250,50 грн']])
    const totals = await region('Підсумок')
    expect(text(totals)).toBe('Загальний дохід995,00 грнЗагальні витрати1 250,50 грн')
    for (const path of ['/api/finance/summary', '/api/finance/income', '/api/expenses'])
      expect(asked(path)).toEqual(['2026-05-01 2026-05-31'])

    const order = [
      screen.getByRole('group', { name: 'Період' }),
      screen.getByRole('slider', { name: 'Відрізок гістограми' }),
      totals,
      await region('Дохідні операції'),
      await region('Витратні операції'),
    ]
    for (let i = 1; i < order.length; i++)
      expect(
        order[i - 1]!.compareDocumentPosition(order[i]!) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy()
  })

  it('links the operations to where they come from', async () => {
    setup()
    open()
    await rows('Дохідні операції')
    await rows('Витратні операції')
    const href = (name: string) => screen.getByRole('link', { name }).getAttribute('href')
    expect(href('14.05.2026 12:00')).toBe('/service/sales/s1')
    expect(href('14.05.2026 10:00')).toBe('/service/calendar?view=day&date=2026-05-14')
    expect(href('10.05.2026')).toBe('/service/expenses/x1')
  })

  it('switches between day, week and month, and steps through them', async () => {
    const { asked } = setup()
    open()
    const kind = (name: string) => screen.getByRole('button', { name })
    expect(kind('Місяць')).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByText('травень 2026')).toBeInTheDocument()

    await userEvent.click(kind('Тиждень'))
    await waitFor(() => expect(kind('Тиждень')).toHaveAttribute('aria-pressed', 'true'))
    expect(screen.getByLabelText('Від')).toHaveValue('2026-05-11')
    expect(screen.getByLabelText('До')).toHaveValue('2026-05-17')
    expect(location()).toBe('/service/finance?from=2026-05-11&to=2026-05-17')
    await waitFor(() => expect(asked('/api/expenses').at(-1)).toBe('2026-05-11 2026-05-17'))

    await userEvent.click(kind('Попередній'))
    await waitFor(() => expect(screen.getByLabelText('Від')).toHaveValue('2026-05-04'))
    // Today is outside the shown week: the day is the week's first.
    await userEvent.click(kind('День'))
    await waitFor(() => expect(screen.getByLabelText('До')).toHaveValue('2026-05-04'))
    await userEvent.click(kind('Поточний'))
    await waitFor(() => expect(screen.getByLabelText('Від')).toHaveValue('2026-05-14'))
    expect(kind('Поточний')).toBeDisabled()
    await userEvent.click(kind('Наступний'))
    await waitFor(() => expect(screen.getByLabelText('Від')).toHaveValue('2026-05-15'))
  })

  it('takes any dates; then no period is selected', async () => {
    const { asked } = setup()
    open('?from=2026-05-01&to=2026-05-31&incomePage=3')
    fireEvent.change(screen.getByLabelText('До'), { target: { value: '2026-05-20' } })
    await waitFor(() => expect(location()).toBe('/service/finance?from=2026-05-01&to=2026-05-20'))
    for (const name of ['День', 'Тиждень', 'Місяць'])
      expect(screen.getByRole('button', { name })).toHaveAttribute('aria-pressed', 'false')
    for (const name of ['Попередній', 'Наступний'])
      expect(screen.getByRole('button', { name })).toBeDisabled()
    await waitFor(() => expect(asked('/api/finance/summary').at(-1)).toBe('2026-05-01 2026-05-20'))
  })

  it('opens a saved link; an unreadable date falls back to the current month', async () => {
    const { asked } = setup()
    open('?from=2026-04-01&to=2026-04-30')
    await region('Підсумок')
    expect(asked('/api/finance/summary')).toEqual(['2026-04-01 2026-04-30'])
    expect(screen.getByText('квітень 2026')).toBeInTheDocument()
  })

  it('ignores an unreadable date in the address', async () => {
    const { asked } = setup()
    open('?from=2026-13-01&to=x')
    await region('Підсумок')
    expect(asked('/api/finance/summary')).toEqual(['2026-05-01 2026-05-31'])
  })

  it('explains reversed dates and asks for nothing', async () => {
    const { asked } = setup()
    open('?from=2026-05-20&to=2026-05-01')
    expect(screen.getByLabelText('Від')).toHaveAccessibleDescription('Дата «від» пізніша за «до»')
    expect(asked('/api/finance/summary')).toEqual([])
    expect(screen.queryByRole('region', { name: 'Підсумок' })).not.toBeInTheDocument()
  })

  it('says when there are no operations, with zero totals', async () => {
    setup({ income: [], expenses: [] })
    open()
    expect(await screen.findByText('За цей проміжок операцій немає.')).toBeInTheDocument()
    expect(screen.queryByRole('slider')).not.toBeInTheDocument()
    expect(text(await region('Підсумок'))).toBe('Загальний дохід0,00 грнЗагальні витрати0,00 грн')
    expect(await screen.findByText('Дохідних операцій немає.')).toBeInTheDocument()
    expect(await screen.findByText('Витратних операцій немає.')).toBeInTheDocument()
  })

  it('pages the two lists independently', async () => {
    const many = Array.from({ length: 45 }, (_, i) => ({ ...sale, id: `s${i}` }))
    const spent = Array.from({ length: 30 }, (_, i) => ({ ...rent, id: `x${i}` }))
    const { asked } = setup({ income: many, expenses: spent })
    open()
    const income = within(await region('Дохідні операції'))
    const expenses = within(await region('Витратні операції'))
    await income.findByText('1–20 із 45')
    await expenses.findByText('1–20 із 30')
    await userEvent.click(income.getByRole('button', { name: 'Наступна' }))
    await income.findByText('21–40 із 45')
    expect(expenses.getByText('1–20 із 30')).toBeInTheDocument()
    expect(location()).toBe('/service/finance?incomePage=2')
    await userEvent.click(expenses.getByRole('button', { name: 'Наступна' }))
    await expenses.findByText('21–30 із 30')
    expect(income.getByText('21–40 із 45')).toBeInTheDocument()
    expect(asked('/api/finance/summary')).toHaveLength(1)
  })

  it('shows the last page when the linked one is gone', async () => {
    setup({ expenses: Array.from({ length: 15 }, (_, i) => ({ ...rent, id: `x${i}` })) })
    open('?expensePage=3')
    expect(await rows('Витратні операції')).toHaveLength(15)
    expect(location()).toBe('/service/finance')
  })

  it('keeps the rest working when one list fails', async () => {
    setup()
    server.use(
      http.get(apiUrl('/api/finance/income'), () => new HttpResponse(null, { status: 500 })),
    )
    open()
    const income = within(await region('Дохідні операції'))
    expect(await income.findByRole('button', { name: 'Повторити' })).toBeInTheDocument()
    expect(await rows('Витратні операції')).toHaveLength(1)
    expect(await region('Підсумок')).toBeInTheDocument()
  })

  it('is up to date after an expense was added', async () => {
    const { spent } = setup()
    renderWithRouter(
      <>
        <Link to="/service/finance">Фінанси</Link>
        <Link to="/service/expenses/new">Нова</Link>
        <Routes>
          <Route path="finance" element={<FinancePage tz={TZ} now={NOW} />} />
          <Route path="expenses/*" element={<ExpensesSection tz={TZ} now={NOW} />} />
        </Routes>
      </>,
      '/service/finance',
      '/service/*',
    )
    expect(text(await region('Підсумок'))).toContain('Загальні витрати1 250,50 грн')
    await userEvent.click(screen.getByRole('link', { name: 'Нова' }))
    await userEvent.type(screen.getByLabelText('Сума'), '200')
    await userEvent.type(screen.getByLabelText('На що'), 'Кава')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))
    await waitFor(() => expect(spent.expenses).toHaveLength(2))
    await userEvent.click(screen.getByRole('link', { name: 'Фінанси' }))
    await waitFor(async () =>
      expect(text(await region('Підсумок'))).toContain('Загальні витрати1 450,50 грн'),
    )
    await waitFor(async () => expect(await rows('Витратні операції')).toHaveLength(2))
  })
})
