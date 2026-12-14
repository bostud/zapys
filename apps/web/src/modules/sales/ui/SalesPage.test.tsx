import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { fakePeopleApi } from '../../people/ui/testKit'
import { renderWithRouter } from '../../services/ui/testKit'
import { SalesSection } from './SalesSection'
import { fakeSalesApi, type SaleSeed } from './testKit'

// Wednesday 2026-05-13 12:00 in Kyiv.
const NOW = new Date('2026-05-13T09:00:00Z')
const open = (path = '/service/sales') =>
  renderWithRouter(<SalesSection tz="Europe/Kyiv" now={NOW} />, path, '/service/sales/*')
const location = () => screen.getByTestId('location').textContent

const text = (el: Element) => el.textContent!.replace(/\u00a0/g, ' ')
const table = () => screen.findByRole('table', { name: 'Продажі' })
const bodyRows = async () => within((await table()).querySelector('tbody')!).getAllByRole('row')
const cells = (row: HTMLElement) => within(row).getAllByRole('cell').map(text)
const lastListQuery = (api: ReturnType<typeof fakeSalesApi>) =>
  Object.fromEntries(
    api.requests.filter((r) => r.url.pathname === '/api/sales').at(-1)!.url.searchParams,
  )

const cream = {
  itemId: 'i1',
  itemName: 'Крем для рук',
  quantity: 2,
  unitPrice: 20000,
  unitCost: 12000,
}
const oil = {
  itemId: 'i2',
  itemName: 'Олія для кутикули',
  quantity: 1,
  unitPrice: 15000,
  unitCost: 9000,
}

// The spec's May: 495,00 and 300,00, and a cancelled sale.
const may: SaleSeed[] = [
  {
    id: 's1',
    soldAt: '2026-05-10T12:30:00+03:00',
    lines: [cream, oil],
    discount: { kind: 'percent', percent: 10 },
  },
  {
    id: 's2',
    personId: 'p2',
    personName: 'Ірина Бойко',
    soldAt: '2026-05-02T10:00:00+03:00',
    lines: [{ ...oil, quantity: 2 }],
  },
  { id: 's3', soldAt: '2026-05-12T09:00:00+03:00', lines: [cream], status: 'cancelled' },
]

describe('SalesPage', () => {
  it('lists the sales newest first, linked to their cards', async () => {
    fakeSalesApi(may)
    open()
    const rows = await bodyRows()
    expect(rows.map((r) => text(within(r).getByRole('rowheader')))).toEqual([
      '12.05.2026 09:00',
      '10.05.2026 12:30',
      '02.05.2026 10:00',
    ])
    expect(within(rows[1]!).getByRole('link', { name: '10.05.2026 12:30' })).toHaveAttribute(
      'href',
      '/service/sales/s1',
    )
    expect(cells(rows[1]!)).toEqual(['Олена Коваль', '2', '495,00 грн', '165,00 грн', ''])
    expect(cells(rows[2]!)).toEqual(['Ірина Бойко', '1', '300,00 грн', '120,00 грн', ''])
  })

  it('totals the period without cancelled sales', async () => {
    fakeSalesApi(may)
    open()
    const totals = await screen.findByRole('region', { name: 'Підсумки' })
    const value = (label: string) => text(within(totals).getByText(label).nextElementSibling!)
    expect(value('Продажів')).toBe('2')
    expect(value('Виручка')).toBe('795,00 грн')
    expect(value('Знижки')).toBe('55,00 грн')
    expect(value('Собівартість')).toBe('510,00 грн')
    expect(value('Прибуток')).toBe('285,00 грн')
  })

  it('marks a cancelled sale', async () => {
    fakeSalesApi(may)
    open()
    const [cancelled] = await bodyRows()
    expect(cancelled).toHaveClass('is-inactive')
    expect(cells(cancelled!).at(-1)).toBe('скасовано')
  })

  it('marks a loss', async () => {
    fakeSalesApi([{ lines: [{ ...cream, quantity: 1, unitPrice: 10000 }] }])
    open()
    const [row] = await bodyRows()
    const profit = within(row!).getAllByRole('cell')[3]!
    expect(text(profit)).toBe('−20,00 грн')
    expect(profit).toHaveClass('is-loss')
  })

  it('asks for the selected period', async () => {
    const api = fakeSalesApi(may)
    open()
    await table()
    expect(lastListQuery(api)).toMatchObject({ period: 'month', date: '2026-05-01' })
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Період' }), 'Тиждень')
    await waitFor(() =>
      expect(lastListQuery(api)).toMatchObject({ period: 'week', date: '2026-04-27' }),
    )
  })

  it('filters by buyer, kept in the address', async () => {
    fakePeopleApi([
      { id: 'p1', fullName: 'Олена Коваль' },
      { id: 'p2', fullName: 'Ірина Бойко' },
    ])
    const api = fakeSalesApi(may)
    open()
    await table()
    await userEvent.type(screen.getByRole('combobox', { name: 'Покупець' }), 'Ірина')
    await userEvent.click(await screen.findByRole('option', { name: 'Ірина Бойко' }))
    await waitFor(() => expect(lastListQuery(api)).toMatchObject({ personId: 'p2' }))
    await waitFor(async () => expect(await bodyRows()).toHaveLength(1))
    expect(location()).toContain('person=p2')

    await userEvent.click(screen.getByRole('button', { name: 'Очистити: Покупець' }))
    await waitFor(async () => expect(await bodyRows()).toHaveLength(3))
    expect(location()).not.toContain('person=')
  })

  it('keeps the buyer filter of a link', async () => {
    const api = fakeSalesApi(may)
    open('/service/sales?person=p2&personName=%D0%86%D1%80%D0%B8%D0%BD%D0%B0')
    await table()
    expect(lastListQuery(api)).toMatchObject({ personId: 'p2' })
    expect(screen.getByRole('combobox', { name: 'Покупець' })).toHaveValue('Ірина')
  })

  it('says when the period has no sales', async () => {
    fakeSalesApi([])
    open()
    expect(await screen.findByText('У цьому періоді продажів немає.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Оформити продаж' })).toHaveAttribute(
      'href',
      '/service/sales/new',
    )
  })
})
