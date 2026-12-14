import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '../../services/ui/testKit'
import { SalesSection } from './SalesSection'
import { fakeSalesApi } from './testKit'

const NOW = new Date('2026-05-13T09:00:00Z')
const open = (path = '/service/sales/s1') =>
  renderWithRouter(<SalesSection tz="Europe/Kyiv" now={NOW} />, path, '/service/sales/*')
const text = (el: Element) => el.textContent!.replace(/\u00a0/g, ' ')

const sale = {
  id: 's1',
  soldAt: '2026-05-10T12:30:00+03:00',
  lines: [
    { itemId: 'i1', itemName: 'Крем для рук', quantity: 2, unitPrice: 20000, unitCost: 12000 },
    { itemId: 'i2', itemName: 'Олія для кутикули', quantity: 1, unitPrice: 15000, unitCost: 9000 },
  ],
  discount: { kind: 'percent' as const, percent: 10 },
}

describe('SalePage', () => {
  it('shows the lines, the discount and the profit', async () => {
    fakeSalesApi([sale])
    open()
    expect(
      await screen.findByRole('heading', { name: 'Продаж 10.05.2026 12:30' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Олена Коваль' })).toHaveAttribute(
      'href',
      '/service/people/p1',
    )

    const lines = screen.getByRole('table', { name: 'Позиції' })
    const rows = within(lines.querySelector('tbody')!).getAllByRole('row')
    expect(text(within(rows[0]!).getByRole('rowheader'))).toBe('Крем для рук')
    expect(within(rows[0]!).getAllByRole('cell').map(text)).toEqual([
      '2',
      '200,00 грн',
      '400,00 грн',
      '360,00 грн',
      '240,00 грн',
      '120,00 грн',
    ])

    const summary = screen.getByRole('region', { name: 'Розрахунок' })
    const value = (label: string) => text(within(summary).getByText(label).nextElementSibling!)
    expect(value('Сума')).toBe('550,00 грн')
    expect(value('Знижка')).toBe('55,00 грн (10 %)')
    expect(value('До сплати')).toBe('495,00 грн')
    expect(value('Собівартість')).toBe('330,00 грн')
    expect(value('Прибуток')).toBe('165,00 грн')
  })

  it('cancels after a confirmation', async () => {
    const api = fakeSalesApi([sale])
    open()
    await userEvent.click(await screen.findByRole('button', { name: 'Скасувати продаж' }))
    const confirm = screen.getByRole('group', { name: 'Підтвердження' })
    expect(confirm).toHaveTextContent('Товари повернуться на склад.')

    await userEvent.click(within(confirm).getByRole('button', { name: 'Ні' }))
    expect(api.requests.filter((r) => r.method === 'POST')).toHaveLength(0)

    await userEvent.click(screen.getByRole('button', { name: 'Скасувати продаж' }))
    await userEvent.click(screen.getByRole('button', { name: 'Так, скасувати' }))
    expect(await screen.findByText('Скасовано 13.05.2026')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Скасувати продаж' })).not.toBeInTheDocument()
    await waitFor(() => expect(api.sales[0]!.status).toBe('cancelled'))
  })

  it('shows a cancelled sale without the action', async () => {
    fakeSalesApi([{ ...sale, status: 'cancelled' }])
    open()
    expect(await screen.findByText('Скасовано 11.05.2026')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Скасувати продаж' })).not.toBeInTheDocument()
  })

  it('marks a loss', async () => {
    fakeSalesApi([{ ...sale, discount: { kind: 'final_price', finalPrice: 30000 } }])
    open()
    const summary = await screen.findByRole('region', { name: 'Розрахунок' })
    const profit = within(summary).getByText('Прибуток').nextElementSibling!
    expect(text(profit)).toBe('−30,00 грн')
    expect(profit).toHaveClass('is-loss')
  })

  it('says when there is no such sale', async () => {
    fakeSalesApi([])
    open('/service/sales/nope')
    expect(await screen.findByText('Продаж не знайдено.')).toBeInTheDocument()
  })
})
