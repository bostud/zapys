import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { Money } from '../../../shared/format/money'
import { renderWithRouter } from '../../services/ui/testKit'
import type { Comparison } from '../domain/comparison'
import { CalendarSection } from './CalendarSection'
import { fakeCalendarApi } from './testKit'

// Wednesday 2026-05-13 12:00 in Kyiv.
const NOW = new Date('2026-05-13T09:00:00Z')
const open = (path = '/service/calendar/compare') =>
  renderWithRouter(<CalendarSection tz="Europe/Kyiv" now={NOW} />, path, '/service/calendar/*')
const location = () => screen.getByTestId('location').textContent

const uah = (amount: number): Money => ({ amount, currency: 'UAH' })

// Revenue 12 000,00 → 10 000,00; Педикюр only in B.
const growth: Comparison = {
  period: 'week',
  sameElapsed: true,
  a: {
    from: '2026-05-11T00:00:00+03:00',
    to: '2026-05-13T12:00:00+03:00',
    metrics: {
      records: 6,
      people: 4,
      revenue: uah(1200000),
      averageCheck: uah(200000),
      cancelled: 1,
    },
  },
  b: {
    from: '2026-05-04T00:00:00+03:00',
    to: '2026-05-06T12:00:00+03:00',
    metrics: {
      records: 5,
      people: 5,
      revenue: uah(1000000),
      averageCheck: uah(200000),
      cancelled: 0,
    },
  },
  diff: {
    records: { abs: 1, percent: 20 },
    people: { abs: -1, percent: -20 },
    revenue: { abs: uah(200000), percent: 20 },
    averageCheck: { abs: uah(0), percent: 0 },
    cancelled: { abs: 1, percent: null },
  },
  services: [
    {
      id: 's1',
      name: 'Манікюр',
      a: { records: 6, revenue: uah(1200000) },
      b: { records: 3, revenue: uah(600000) },
      diff: { records: { abs: 3, percent: 100 }, revenue: { abs: uah(600000), percent: 100 } },
    },
    {
      id: 's2',
      name: 'Педикюр',
      a: { records: 0, revenue: uah(0) },
      b: { records: 2, revenue: uah(400000) },
      diff: { records: { abs: -2, percent: -100 }, revenue: { abs: uah(-400000), percent: -100 } },
    },
  ],
}

// Nothing in B: percents are «—», differences equal A.
const emptyBase: Comparison = {
  ...growth,
  b: {
    ...growth.b,
    metrics: { records: 0, people: 0, revenue: uah(0), averageCheck: uah(0), cancelled: 0 },
  },
  diff: {
    records: { abs: 6, percent: null },
    people: { abs: 4, percent: null },
    revenue: { abs: uah(1200000), percent: null },
    averageCheck: { abs: uah(200000), percent: null },
    cancelled: { abs: 1, percent: null },
  },
  services: [
    {
      id: 's1',
      name: 'Манікюр',
      a: { records: 6, revenue: uah(1200000) },
      b: { records: 0, revenue: uah(0) },
      diff: { records: { abs: 6, percent: null }, revenue: { abs: uah(1200000), percent: null } },
    },
  ],
}

const lastQuery = (api: ReturnType<typeof fakeCalendarApi>) => {
  const asked = api.requests.filter((r) => r.url.pathname === '/api/calendar/comparison')
  return Object.fromEntries(asked.at(-1)!.url.searchParams)
}

// Money is formatted with no-break spaces.
const texts = (row: HTMLElement) =>
  within(row)
    .getAllByRole('cell')
    .map((c) => c.textContent!.replace(/\u00a0/g, ' '))

const metricRow = (name: string) =>
  within(screen.getByRole('table', { name: 'Метрики' })).getByRole('row', {
    name: new RegExp(`^${name}`),
  })

describe('ComparisonView', () => {
  it('is reached from the calendar tabs', async () => {
    fakeCalendarApi([], growth)
    open('/service/calendar')
    const tabs = screen.getByRole('navigation', { name: 'Вкладки календаря' })
    await userEvent.click(within(tabs).getByRole('link', { name: 'Порівняння' }))
    expect(await screen.findByRole('table', { name: 'Метрики' })).toBeInTheDocument()
    expect(location()).toMatch(/^\/service\/calendar\/compare/)
  })

  it('compares this week with the previous one by default', async () => {
    const api = fakeCalendarApi([], growth)
    open()
    await screen.findByRole('table', { name: 'Метрики' })
    expect(lastQuery(api)).toEqual({
      period: 'week',
      a: '2026-05-11',
      b: '2026-05-04',
      sameElapsed: 'true',
    })
    expect(screen.getByRole('button', { name: 'Тиждень до тижня' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    expect(screen.getByRole('group', { name: 'Період A' })).toHaveTextContent('11–17 травня 2026')
    expect(screen.getByRole('group', { name: 'Період B' })).toHaveTextContent('4–10 травня 2026')
  })

  it('switches modes to the current and the previous period of that kind', async () => {
    const api = fakeCalendarApi([], growth)
    open()
    await screen.findByRole('table', { name: 'Метрики' })

    await userEvent.click(screen.getByRole('button', { name: 'Місяць до місяця' }))
    await waitFor(() =>
      expect(lastQuery(api)).toMatchObject({ period: 'month', a: '2026-05-01', b: '2026-04-01' }),
    )
    expect(location()).toContain('period=month')

    await userEvent.click(screen.getByRole('button', { name: 'День до дня' }))
    await waitFor(() =>
      expect(lastQuery(api)).toMatchObject({ period: 'day', a: '2026-05-13', b: '2026-05-12' }),
    )
  })

  it('compares any two periods of the same kind, kept in the address', async () => {
    const api = fakeCalendarApi([], growth)
    open('/service/calendar/compare?period=month&a=2026-05-01&b=2025-05-01')
    await screen.findByRole('table', { name: 'Метрики' })
    expect(lastQuery(api)).toMatchObject({ period: 'month', a: '2026-05-01', b: '2025-05-01' })
    expect(screen.getByRole('group', { name: 'Період B' })).toHaveTextContent('травень 2025')

    const b = within(screen.getByRole('group', { name: 'Період B' }))
    fireEvent.change(b.getByLabelText('День у періоді B'), { target: { value: '2025-03-17' } })
    await waitFor(() => expect(lastQuery(api)).toMatchObject({ b: '2025-03-01' }))
    expect(location()).toContain('b=2025-03-01')

    await userEvent.click(b.getByRole('button', { name: 'Попередній період B' }))
    await waitFor(() => expect(lastQuery(api)).toMatchObject({ b: '2025-02-01' }))
  })

  it('turns the same elapsed part off and on', async () => {
    const api = fakeCalendarApi([], growth)
    open()
    const toggle = await screen.findByRole('checkbox', { name: 'Однаковий відрізок' })
    expect(toggle).toBeChecked()
    expect(await screen.findByText(/до 13\.05\.2026 12:00/)).toBeInTheDocument()

    await userEvent.click(toggle)
    await waitFor(() => expect(lastQuery(api)).toMatchObject({ sameElapsed: 'false' }))
    expect(location()).toContain('sameElapsed=false')
  })

  it('shows metrics of both periods with their differences', async () => {
    fakeCalendarApi([], growth)
    open()
    await screen.findByRole('table', { name: 'Метрики' })
    expect(texts(metricRow('Виручка'))).toEqual([
      '12 000,00 грн',
      '10 000,00 грн',
      '+2 000,00 грн',
      '+20 %',
    ])
    expect(texts(metricRow('Люди'))).toEqual(['4', '5', '−1', '−20 %'])
    expect(within(metricRow('Скасовані')).getAllByRole('cell').at(-1)).toHaveTextContent('—')
  })

  it('shows «—» for percents when the base period is empty', async () => {
    fakeCalendarApi([], emptyBase)
    open()
    await screen.findByRole('table', { name: 'Метрики' })
    for (const name of ['Записи', 'Люди', 'Виручка', 'Середній чек', 'Скасовані']) {
      expect(within(metricRow(name)).getAllByRole('cell').at(-1)).toHaveTextContent('—')
    }
    expect(within(metricRow('Записи')).getAllByRole('cell')[2]).toHaveTextContent('+6')
  })

  it('breaks the comparison down by service, with 0 where a service was absent', async () => {
    fakeCalendarApi([], growth)
    open()
    const table = await screen.findByRole('table', { name: 'Послуги' })
    const row = within(table).getByRole('row', { name: /Педикюр/ })
    expect(within(row).getByRole('rowheader')).toHaveTextContent('Педикюр')
    expect(texts(row)).toEqual(['0', '2', '−2', '0,00 грн', '4 000,00 грн', '−4 000,00 грн'])
  })
})
