import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '../../services/ui/testKit'
import { StorageSection } from './StorageSection'
import { fakeStorageApi } from './testKit'

// Wednesday 2026-05-13 12:00 in Kyiv.
const NOW = new Date('2026-05-13T09:00:00Z')
const open = (path = '/service/storage') =>
  renderWithRouter(<StorageSection tz="Europe/Kyiv" now={NOW} />, path, '/service/storage/*')
const location = () => screen.getByTestId('location').textContent

const table = () => screen.findByRole('table', { name: 'Склад' })
const text = (el: Element) => el.textContent!.replace(/\u00a0/g, ' ')
const bodyRows = async () => within((await table()).querySelector('tbody')!).getAllByRole('row')
const cells = (row: HTMLElement) => within(row).getAllByRole('cell').map(text)
const names = async () => (await bodyRows()).map((r) => text(within(r).getByRole('rowheader')))
const lastListQuery = (api: ReturnType<typeof fakeStorageApi>) =>
  Object.fromEntries(
    api.requests.filter((r) => r.url.pathname === '/api/storage/items').at(-1)!.url.searchParams,
  )

const cream = { name: 'Крем для рук', quantity: 10, buyPrice: 12000, sellPrice: 20000 }

describe('StoragePage', () => {
  it('shows each item with stock, prices, values and its sales, linked to its card', async () => {
    fakeStorageApi([{ id: 'i1', ...cream }])
    open()
    const [row] = await bodyRows()
    expect(within(row!).getByRole('link', { name: 'Крем для рук' })).toHaveAttribute(
      'href',
      '/service/storage/i1',
    )
    expect(cells(row!)).toEqual([
      '10 шт',
      '120,00 грн',
      '200,00 грн',
      '80,00 грн',
      '1 200,00 грн',
      '2 000,00 грн',
      '800,00 грн',
      '—',
      '0',
      '0,00 грн',
    ])
  })

  it('totals the active items and the sales profit of the period', async () => {
    fakeStorageApi(
      [
        cream,
        { name: 'Пилка', quantity: 4, buyPrice: 5000, sellPrice: 8000 },
        { name: 'Старий лак', quantity: 9, buyPrice: 1000, sellPrice: 2000, archived: true },
      ],
      { salesProfit: 16000 },
    )
    open()
    const foot = (await table()).querySelector('tfoot')!
    const total = within(foot).getByRole('row')
    expect(within(total).getByRole('rowheader')).toHaveTextContent('Разом')
    expect(cells(total).filter(Boolean)).toEqual([
      '1 400,00 грн',
      '2 320,00 грн',
      '920,00 грн',
      '160,00 грн',
    ])
  })

  it('marks a unit profit below zero as a loss', async () => {
    fakeStorageApi([{ name: 'Крем', quantity: 1, buyPrice: 15000, sellPrice: 12000 }])
    open()
    const [row] = await bodyRows()
    const profit = within(row!).getAllByRole('cell')[3]!
    expect(text(profit)).toBe('−30,00 грн')
    expect(profit).toHaveClass('is-loss')
  })

  it('shows the last sale, the sold quantity and the profit of the period', async () => {
    fakeStorageApi([{ ...cream, sales: { lastSoldDate: '2026-05-11', sold: 3, profit: 24000 } }])
    open()
    const [row] = await bodyRows()
    expect(cells(row!).slice(7)).toEqual(['11.05.2026', '3', '240,00 грн'])
  })

  it('searches by name with a debounce, kept in the address', async () => {
    const api = fakeStorageApi([cream, { name: 'Пилка' }])
    open()
    await table()
    await userEvent.type(screen.getByRole('searchbox', { name: 'Пошук товарів' }), 'пил')
    await waitFor(async () => expect(await names()).toEqual(['Пилка']))
    expect(lastListQuery(api)).toMatchObject({ q: 'пил' })
    // The address follows the debounced value in its own update.
    await waitFor(() => expect(location()).toContain('q=%D0%BF%D0%B8%D0%BB'))
  })

  it('filters by stock and shows the archive', async () => {
    const api = fakeStorageApi([
      cream,
      { name: 'Пилка', quantity: 0 },
      { name: 'Старий лак', quantity: 2, archived: true },
    ])
    open()
    expect(await names()).toEqual(['Крем для рук', 'Пилка'])

    const show = screen.getByRole('combobox', { name: 'Показати' })
    await userEvent.selectOptions(show, 'Немає в наявності')
    await waitFor(async () => expect(await names()).toEqual(['Пилка']))
    expect(location()).toContain('filter=out_of_stock')

    await userEvent.selectOptions(show, 'Є в наявності')
    await waitFor(async () => expect(await names()).toEqual(['Крем для рук']))

    await userEvent.selectOptions(show, 'Архів')
    await waitFor(async () => expect(await names()).toEqual(['Старий лак']))
    expect(lastListQuery(api)).toMatchObject({ filter: 'archived' })
  })

  it('asks for sales of the selected period, from week to year', async () => {
    const api = fakeStorageApi([cream])
    open()
    await table()
    expect(lastListQuery(api)).toMatchObject({ period: 'month', date: '2026-05-01' })

    const kind = screen.getByRole('combobox', { name: 'Період' })
    expect([...kind.querySelectorAll('option')].map((o) => o.textContent)).toEqual([
      'Тиждень',
      'Місяць',
      'Квартал',
      'Рік',
    ])
    await userEvent.selectOptions(kind, 'Квартал')
    await waitFor(() =>
      expect(lastListQuery(api)).toMatchObject({ period: 'quarter', date: '2026-04-01' }),
    )
  })

  it('says when there is nothing to show', async () => {
    fakeStorageApi([])
    open()
    expect(await screen.findByText('Товарів ще немає.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Додати товар' })).toHaveAttribute(
      'href',
      '/service/storage/new',
    )
  })
})
