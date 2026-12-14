import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, useLocation } from 'react-router'
import { describe, expect, it } from 'vitest'
import { periodLabel } from './period'
import { PeriodSwitcher } from './PeriodSwitcher'
import { usePeriod } from './usePeriod'

const NOW = new Date('2026-03-26T10:00:00+02:00') // Thursday, week 23–29 March

function Page() {
  const state = usePeriod({ tz: 'Europe/Kyiv', defaultKind: 'week', now: NOW })
  const location = useLocation()
  return (
    <>
      <PeriodSwitcher state={state} />
      <output data-testid="shown">{periodLabel(state.period)}</output>
      <output data-testid="search">{location.search}</output>
    </>
  )
}

function renderAt(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/service/services${search}`]}>
      <Page />
    </MemoryRouter>,
  )
}

describe('PeriodSwitcher', () => {
  it('starts at the current period', () => {
    renderAt()
    expect(screen.getByTestId('shown')).toHaveTextContent('23–29 березня 2026')
    expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('23–29 березня 2026')
  })

  it('goes to the previous and next period and keeps it in the address', async () => {
    renderAt()
    await userEvent.click(screen.getByRole('button', { name: 'Попередній' }))
    expect(screen.getByTestId('shown')).toHaveTextContent('16–22 березня 2026')
    expect(screen.getByTestId('search')).toHaveTextContent('?period=week&date=2026-03-16')

    await userEvent.click(screen.getByRole('button', { name: 'Наступний' }))
    await userEvent.click(screen.getByRole('button', { name: 'Наступний' }))
    expect(screen.getByTestId('shown')).toHaveTextContent('30 березня – 5 квітня 2026')

    await userEvent.click(screen.getByRole('button', { name: 'Поточний' }))
    expect(screen.getByTestId('shown')).toHaveTextContent('23–29 березня 2026')
  })

  it('changes the kind around the shown period', async () => {
    renderAt('?period=week&date=2026-03-30')
    await userEvent.selectOptions(screen.getByLabelText('Період'), 'quarter')
    expect(screen.getByTestId('shown')).toHaveTextContent('I квартал 2026')
    expect(screen.getByTestId('search')).toHaveTextContent('?period=quarter&date=2026-01-01')
  })

  it('opens a saved link', () => {
    renderAt('?period=quarter&date=2026-05-14')
    expect(screen.getByTestId('shown')).toHaveTextContent('II квартал 2026')
    expect(screen.getByLabelText('Період')).toHaveValue('quarter')
  })

  it('falls back to the current period for a broken link', () => {
    renderAt('?period=decade&date=nope')
    expect(screen.getByTestId('shown')).toHaveTextContent('23–29 березня 2026')
  })

  it('keeps other query parameters', async () => {
    renderAt('?q=Олена')
    await userEvent.click(screen.getByRole('button', { name: 'Попередній' }))
    expect(screen.getByTestId('search').textContent).toContain('q=')
  })

  it('offers only the kinds a page allows, and ignores others in the address', () => {
    function Limited() {
      const state = usePeriod({
        tz: 'Europe/Kyiv',
        defaultKind: 'month',
        kinds: ['week', 'month', 'quarter', 'year'],
        now: NOW,
      })
      return <PeriodSwitcher state={state} kinds={['week', 'month', 'quarter', 'year']} />
    }
    render(
      <MemoryRouter initialEntries={['/service/storage?period=day&date=2026-03-20']}>
        <Limited />
      </MemoryRouter>,
    )
    const kind = screen.getByRole('combobox', { name: 'Період' })
    expect([...kind.querySelectorAll('option')].map((o) => o.textContent)).toEqual([
      'Тиждень',
      'Місяць',
      'Квартал',
      'Рік',
    ])
    expect(kind).toHaveValue('month')
    expect(screen.getByRole('heading', { level: 3 })).toHaveTextContent('березень 2026')
  })
})
