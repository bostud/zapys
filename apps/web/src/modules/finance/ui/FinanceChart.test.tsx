import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { FinanceSummary } from '../domain/finance'
import { FinanceChart } from './FinanceChart'

const uah = (amount: number) => ({ amount, currency: 'UAH' })
const day = (d: number, income: number, expense: number) => {
  const date = `2026-05-${String(d).padStart(2, '0')}`
  return { from: date, to: date, income: uah(income), expense: uah(expense) }
}
const summary = (...buckets: FinanceSummary['buckets']): FinanceSummary => ({
  from: buckets[0]!.from,
  to: buckets.at(-1)!.to,
  unit: 'day',
  buckets,
  totals: { income: uah(0), expense: uah(0) },
})
const three = summary(day(10, 100000, 50000), day(11, 0, 0), day(12, 0, 20000))
const text = (el: Element) => el.textContent!.replace(/\u00a0/g, ' ')
const bars = (container: HTMLElement) =>
  [...container.querySelectorAll('.fin-chart__bucket')].map((b) =>
    [...b.querySelectorAll<HTMLElement>('.fin-chart__bar')].map((bar) => [
      bar.className.includes('--income') ? 'income' : 'expense',
      parseFloat(bar.style.height),
    ]),
  )

describe('FinanceChart', () => {
  it('draws income and expense side by side on one scale, and keeps empty days', () => {
    const { container } = render(<FinanceChart summary={three} />)
    expect(bars(container)).toEqual([
      [
        ['income', 100],
        ['expense', 50],
      ],
      [],
      [['expense', 20]],
    ])
  })

  it('has a legend', () => {
    render(<FinanceChart summary={three} />)
    const legend = screen.getByRole('list', { name: 'Позначення' })
    expect(within(legend).getAllByRole('listitem').map(text)).toEqual(['Дохід', 'Витрати'])
  })

  it('gives the same data as a table', () => {
    render(<FinanceChart summary={three} />)
    const rows = within(screen.getByRole('table', { name: 'Дохід і витрати за датами' }))
      .getAllByRole('row')
      .map(text)
    expect(rows).toEqual([
      'ДатаДохідВитрати',
      '10 травня1 000,00 грн500,00 грн',
      '11 травня0,00 грн0,00 грн',
      '12 травня0,00 грн200,00 грн',
    ])
  })

  it('shows a day’s amounts under the pointer and hides them when it leaves', () => {
    const { container } = render(<FinanceChart summary={three} />)
    const plot = screen.getByRole('slider', { name: 'Відрізок гістограми' })
    vi.spyOn(plot, 'getBoundingClientRect').mockReturnValue({ left: 0, width: 300 } as DOMRect)
    const tip = () => container.querySelector('.fin-chart__tip')
    expect(tip()).toBeNull()
    fireEvent.pointerMove(plot, { clientX: 20, pointerType: 'mouse' })
    expect(text(tip()!)).toBe('10 травня1 000,00 грнДохід500,00 грнВитрати')
    fireEvent.pointerMove(plot, { clientX: 299, pointerType: 'mouse' })
    expect(text(tip()!)).toContain('12 травня')
    fireEvent.pointerLeave(plot, { pointerType: 'mouse' })
    expect(tip()).toBeNull()
  })

  it('moves between days with the keyboard, one Tab stop for the chart', async () => {
    const { container } = render(<FinanceChart summary={three} />)
    const plot = screen.getByRole('slider', { name: 'Відрізок гістограми' })
    await userEvent.tab()
    expect(plot).toHaveFocus()
    const value = () => plot.getAttribute('aria-valuetext')!.replace(/\u00a0/g, ' ')
    await userEvent.keyboard('{Home}')
    expect(value()).toBe('10 травня: дохід 1 000,00 грн, витрати 500,00 грн')
    await userEvent.keyboard('{ArrowRight}')
    expect(value()).toBe('11 травня: дохід 0,00 грн, витрати 0,00 грн')
    await userEvent.keyboard('{End}{ArrowRight}')
    expect(value()).toContain('12 травня')
    await userEvent.keyboard('{ArrowLeft}')
    expect(value()).toContain('11 травня')
    await userEvent.keyboard('{Escape}')
    expect(container.querySelector('.fin-chart__tip')).toBeNull()
    await userEvent.tab()
    expect(plot).not.toHaveFocus()
  })
})
