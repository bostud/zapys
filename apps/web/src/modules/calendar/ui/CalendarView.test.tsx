import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { fakePeopleApi } from '../../people/ui/testKit'
import { fakeServicesApi, renderWithRouter } from '../../services/ui/testKit'
import { CalendarSection } from './CalendarSection'
import { slotStart } from '../application/time'
import { fakeCalendarApi } from './testKit'

// Wednesday 2026-05-13 12:00 in Kyiv.
const NOW = new Date('2026-05-13T09:00:00Z')
const section = <CalendarSection tz="Europe/Kyiv" now={NOW} />
const open = (path = '/calendar') => renderWithRouter(section, path, '/calendar/*')
const location = () => screen.getByTestId('location').textContent

// FullCalendar positions records from layout, which jsdom does not have, so
// role queries do not see them here; records are found by their label and the
// browser scenarios check them on screen.
const findRecord = (name: RegExp) => screen.findByLabelText(name)
const getRecord = (name: RegExp) => screen.getByLabelText(name)
const queryRecord = (name: RegExp) => screen.queryByLabelText(name)

function fixtures(records: Parameters<typeof fakeCalendarApi>[0] = []) {
  fakePeopleApi([
    { id: 'p1', fullName: 'Олена Коваль' },
    { id: 'p2', fullName: 'Ірина Бойко' },
  ])
  fakeServicesApi([
    { id: 's1', name: 'Манікюр', price: 60000, durationMinutes: 90 },
    { id: 's2', name: 'Педикюр', price: 70000, durationMinutes: 60 },
  ])
  return fakeCalendarApi(records)
}

describe('CalendarView', () => {
  it('opens this week from Monday and keeps view and date in the address', async () => {
    const api = fixtures()
    open()
    const grid = await screen.findByRole('grid')
    const heads = within(grid)
      .getAllByRole('columnheader')
      .map((h) => h.textContent)
      .filter(Boolean)
    expect(heads[0]).toMatch(/^пн/)
    expect(heads).toHaveLength(7)
    await waitFor(() => expect(location()).toBe('/calendar?view=week&date=2026-05-11'))
    expect(screen.getByRole('heading', { name: '11–17 травня 2026' })).toBeInTheDocument()
    await waitFor(() => expect(api.requests.some((r) => r.method === 'GET')).toBe(true))
    const get = api.requests.find((r) => r.method === 'GET')!.url.searchParams
    expect([get.get('from'), get.get('to')]).toEqual([
      '2026-05-11T00:00:00+03:00',
      '2026-05-18T00:00:00+03:00',
    ])
  })

  it('switches day, week and month views and moves between periods', async () => {
    fixtures()
    open('/calendar?view=week&date=2026-05-11')
    await screen.findByRole('grid')

    await userEvent.click(screen.getByRole('button', { name: 'День' }))
    await waitFor(() => expect(location()).toBe('/calendar?view=day&date=2026-05-11'))
    expect(screen.getByRole('button', { name: 'День' })).toHaveAttribute('aria-pressed', 'true')

    await userEvent.click(screen.getByRole('button', { name: 'Наступний' }))
    await waitFor(() => expect(location()).toBe('/calendar?view=day&date=2026-05-12'))

    await userEvent.click(screen.getByRole('button', { name: 'Місяць' }))
    await waitFor(() => expect(location()).toBe('/calendar?view=month&date=2026-05-01'))
    expect(screen.getByRole('heading', { name: 'травень 2026' })).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Попередній' }))
    await waitFor(() => expect(location()).toBe('/calendar?view=month&date=2026-04-01'))

    await userEvent.click(screen.getByRole('button', { name: 'Сьогодні' }))
    await waitFor(() => expect(location()).toBe('/calendar?view=month&date=2026-05-01'))
  })

  it('opens the view and date of a link', async () => {
    fixtures()
    open('/calendar?view=day&date=2026-05-20')
    expect(await screen.findByRole('heading', { name: '20 травня 2026' })).toBeInTheDocument()
  })

  it('shows time, person and service, and marks cancelled records', async () => {
    fixtures([
      { id: 'r1', startsAt: '2026-05-13T10:00:00+03:00', personId: 'p1', serviceId: 's1' },
      { id: 'r2', startsAt: '2026-05-13T10:00:00+03:00', personId: 'p2', serviceId: 's2' },
      {
        id: 'r3',
        startsAt: '2026-05-14T15:00:00+03:00',
        personId: 'p2',
        serviceId: 's1',
        status: 'cancelled',
      },
    ])
    open('/calendar?view=week&date=2026-05-11')

    const first = await findRecord(/10:00 Олена Коваль · Манікюр/)
    // Overlapping records are both shown (side by side, checked in the browser).
    expect(getRecord(/10:00 Ірина Бойко · Педикюр/)).toBeInTheDocument()
    expect(first).not.toHaveClass('is-cancelled')
    const cancelled = getRecord(/15:00 Ірина Бойко · Манікюр.*скасовано/)
    expect(cancelled).toHaveClass('is-cancelled')
  })

  it('shows «+N» for a day with more records than fit a month cell', async () => {
    fixtures([10, 11, 12, 13, 14].map((h) => ({ startsAt: `2026-05-13T${h}:00:00+03:00` })))
    open('/calendar?view=month&date=2026-05-01')
    expect(await screen.findByText('+2')).toBeInTheDocument()
  })

  it('opens a record in place without leaving the page', async () => {
    fixtures([{ id: 'r1', startsAt: '2026-05-13T10:00:00+03:00', personId: 'p1', serviceId: 's1' }])
    open('/calendar?view=week&date=2026-05-11')
    await userEvent.click(await findRecord(/10:00 Олена Коваль/))

    const editor = await screen.findByRole('dialog', { name: 'Запис' })
    expect(within(editor).getByLabelText('Час')).toHaveValue('10:00')
    expect(location()).toBe('/calendar?view=week&date=2026-05-11')
  })

  it('moves a record to another time without a reload', async () => {
    const api = fixtures([
      { id: 'r1', startsAt: '2026-05-13T10:00:00+03:00', personId: 'p1', serviceId: 's1' },
    ])
    open('/calendar?view=week&date=2026-05-11')
    await userEvent.click(await findRecord(/10:00 Олена Коваль/))
    const editor = await screen.findByRole('dialog', { name: 'Запис' })
    const time = within(editor).getByLabelText('Час')
    await userEvent.clear(time)
    await userEvent.type(time, '12:00')
    await userEvent.click(within(editor).getByRole('button', { name: 'Зберегти' }))

    expect(await findRecord(/12:00 Олена Коваль/)).toBeInTheDocument()
    expect(queryRecord(/10:00 Олена Коваль/)).not.toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(api.requests.find((r) => r.method === 'PATCH')?.body).toMatchObject({
      startsAt: '2026-05-13T12:00:00+03:00',
    })
  })

  it('keeps the editor open with errors and the old values on a 422', async () => {
    const api = fixtures([
      { id: 'r1', startsAt: '2026-05-13T10:00:00+03:00', personId: 'p1', serviceId: 's1' },
    ])
    open('/calendar?view=week&date=2026-05-11')
    await userEvent.click(await findRecord(/10:00 Олена Коваль/))
    const editor = await screen.findByRole('dialog', { name: 'Запис' })
    api.failNextUpdate('serviceId', 'not_found')
    const time = within(editor).getByLabelText('Час')
    await userEvent.clear(time)
    await userEvent.type(time, '12:00')
    await userEvent.click(within(editor).getByRole('button', { name: 'Зберегти' }))

    expect(await within(editor).findByText('Послуга неактивна або не існує')).toBeInTheDocument()
    expect(screen.getByRole('dialog', { name: 'Запис' })).toBeInTheDocument()
    expect(await findRecord(/10:00 Олена Коваль/)).toBeInTheDocument()
    expect(queryRecord(/12:00 Олена Коваль/)).not.toBeInTheDocument()
  })
})

describe('slotStart', () => {
  it('takes date and time of a time slot', () => {
    expect(
      slotStart({ dateStr: '2026-05-13T14:30:00+03:00', allDay: false }, 'Europe/Kyiv'),
    ).toEqual({
      date: '2026-05-13',
      time: '14:30',
    })
  })

  it('starts at 09:00 on a month day', () => {
    expect(slotStart({ dateStr: '2026-05-13', allDay: true }, 'Europe/Kyiv')).toEqual({
      date: '2026-05-13',
      time: '09:00',
    })
  })
})
