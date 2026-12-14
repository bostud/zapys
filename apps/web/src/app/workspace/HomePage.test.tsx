import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { apiUrl, server } from '../../test/msw'
import { fakeCalendarApi } from '../../modules/calendar/ui/testKit'
import { fakeSalesApi } from '../../modules/sales/ui/testKit'
import { fakeServicesApi, renderWithRouter } from '../../modules/services/ui/testKit'
import { fakeStorageApi } from '../../modules/storage/ui/testKit'
import { HomePage } from './HomePage'

// 2026-05-13 22:30 UTC is already Thursday 2026-05-14 01:30 in Kyiv.
const NOW = new Date('2026-05-13T22:30:00Z')
const open = () => renderWithRouter(<HomePage tz="Europe/Kyiv" now={NOW} />, '/', '/')

const tiles = () => within(screen.getByRole('list', { name: 'Модулі' })).getAllByRole('link')
const tile = (name: string) =>
  tiles().find((t) => t.querySelector('.tile__label')?.textContent === name)!
const countOf = (name: string) => tile(name).querySelector('.tile__count')!.textContent

function seedAll() {
  const calendar = fakeCalendarApi([
    { startsAt: '2026-05-13T20:00:00+03:00' }, // yesterday in Kyiv
    { startsAt: '2026-05-14T09:00:00+03:00' },
    { startsAt: '2026-05-14T12:00:00+03:00' },
    { startsAt: '2026-05-14T15:00:00+03:00', status: 'cancelled' },
    { startsAt: '2026-05-15T09:00:00+03:00' }, // tomorrow
  ])
  fakeServicesApi([{ name: 'Манікюр' }, { name: 'Педикюр' }, { name: 'Масаж', active: false }])
  fakeStorageApi([{ name: 'Крем' }, { name: 'Олія' }, { name: 'Старий лак', archived: true }])
  const sales = fakeSalesApi([{}, {}, { status: 'cancelled' }])
  return { calendar, sales }
}

describe('HomePage', () => {
  it('shows a tile for every module in order, each linking to its address', async () => {
    seedAll()
    open()
    expect(await screen.findByRole('heading', { name: 'Головна' })).toBeInTheDocument()
    expect(tiles().map((t) => t.querySelector('.tile__label')?.textContent)).toEqual([
      'Календар',
      'Люди',
      'Послуги',
      'Склад',
      'Продажі',
      'Налаштування',
    ])
    expect(tiles().map((t) => t.getAttribute('href'))).toEqual([
      '/service/calendar',
      '/service/people',
      '/service/services',
      '/service/storage',
      '/service/sales',
      '/service/settings',
    ])
  })

  it('counts today’s records, active services, items in stock and today’s sales', async () => {
    const { calendar, sales } = seedAll()
    open()
    await screen.findByRole('heading', { name: 'Головна' })
    await within(tile('Календар')).findByText('2')
    await within(tile('Послуги')).findByText('2')
    await within(tile('Склад')).findByText('2')
    await within(tile('Продажі')).findByText('2')
    expect(countOf('Люди')).toBe('')
    expect(countOf('Налаштування')).toBe('')

    const range = calendar.requests.at(-1)!.url.searchParams
    expect(new Date(range.get('from')!).toISOString()).toBe('2026-05-13T21:00:00.000Z')
    expect(new Date(range.get('to')!).toISOString()).toBe('2026-05-14T21:00:00.000Z')
    const q = sales.requests.at(-1)!.url.searchParams
    expect(q.get('period')).toBe('day')
    expect(q.get('date')).toBe('2026-05-14')
  })

  it('keeps a tile as a link without a number when its counter fails', async () => {
    seedAll()
    server.use(http.get(apiUrl('/api/sales'), () => new HttpResponse(null, { status: 500 })))
    open()
    await within(tile('Календар')).findByText('2')
    await within(tile('Склад')).findByText('2')
    expect(countOf('Продажі')).toBe('')
    expect(tile('Продажі')).toHaveAttribute('href', '/service/sales')
  })

  it('shows today in the organization’s time zone', async () => {
    seedAll()
    open()
    const chip = await screen.findByText(
      (_, el) => el?.tagName === 'TIME' && el.getAttribute('datetime') === '2026-05-14',
    )
    expect(chip.textContent).toBe('Чт 14')
  })

  it.each([
    ['Новий запис', '/service/calendar?view=day&date=2026-05-14'],
    ['Нова людина', '/service/people/new'],
    ['Новий продаж', '/service/sales/new'],
  ])('«+» → «%s» opens %s', async (action, target) => {
    seedAll()
    open()
    await userEvent.click(await screen.findByRole('button', { name: 'Швидкі дії' }))
    expect(screen.getByRole('link', { name: action })).toHaveAttribute('href', target)
  })
})
