import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiUrl, server } from '../../test/msw'
import { fakeCalendarApi, summaryOf, type Summaries } from '../../modules/calendar/ui/testKit'
import { fakeSalesApi } from '../../modules/sales/ui/testKit'
import { fakeServicesApi, renderWithRouter } from '../../modules/services/ui/testKit'
import { fakeStorageApi } from '../../modules/storage/ui/testKit'
import { HomePage } from './HomePage'

// 2026-05-13 22:30 UTC is already Thursday 2026-05-14 01:30 in Kyiv.
const NOW = new Date('2026-05-13T22:30:00Z')
const open = (path = '/', now = NOW) =>
  renderWithRouter(<HomePage tz="Europe/Kyiv" now={now} />, path, '/')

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
      'Витрати',
      'Фінанси',
      'Налаштування',
    ])
    expect(tiles().map((t) => t.getAttribute('href'))).toEqual([
      '/service/calendar',
      '/service/people',
      '/service/services',
      '/service/storage',
      '/service/sales',
      '/service/expenses',
      '/service/finance',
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
    expect(countOf('Витрати')).toBe('')
    expect(countOf('Фінанси')).toBe('')
    expect(countOf('Налаштування')).toBe('')

    const range = calendar.requests.find((r) => r.url.pathname === '/api/calendar/records')!.url
      .searchParams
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

// home-dashboard spec: «Блок підсумку» and the requirements around it.
const uah = (amount: number) => ({ amount, currency: 'UAH' })
const summaries: Summaries = {
  day: summaryOf(
    { period: 'day', from: '2026-05-14T00:00:00+03:00', to: '2026-05-15T00:00:00+03:00' },
    { records: { finished: 0, upcoming: 1 }, people: { finished: 0, planned: 1 } },
  ),
  week: summaryOf(
    { period: 'week', from: '2026-05-11T00:00:00+03:00', to: '2026-05-18T00:00:00+03:00' },
    {
      records: { finished: 2, upcoming: 2 },
      revenue: { finished: uah(100000), upcoming: uah(110000) },
      people: { finished: 2, planned: 3 },
    },
  ),
  month: summaryOf(
    { period: 'month', from: '2026-05-01T00:00:00+03:00', to: '2026-06-01T00:00:00+03:00' },
    {
      records: { finished: 9, upcoming: 6 },
      revenue: { finished: uah(540000), upcoming: uah(360000) },
      people: { finished: 7, planned: 11 },
    },
  ),
}

function seedSummary(s: Summaries = summaries) {
  const calendar = fakeCalendarApi([], undefined, s)
  fakeServicesApi([{ name: 'Манікюр' }])
  fakeStorageApi([{ name: 'Крем' }])
  fakeSalesApi([{}])
  return calendar
}

const block = () => screen.getByRole('region', { name: 'Підсумок' })
const periodSelect = () => within(block()).getByRole('combobox', { name: 'Період підсумку' })
const statsLink = () => within(block()).getByRole('link')
const location = () => screen.getByTestId('location').textContent
const summaryAsked = (api: ReturnType<typeof fakeCalendarApi>) =>
  api.requests
    .filter((r) => r.url.pathname === '/api/calendar/summary')
    .map((r) => r.url.searchParams.get('period'))

describe('HomePage summary block', () => {
  it('sits above the module tiles and shows this week’s numbers by default', async () => {
    seedSummary()
    open()
    const region = await screen.findByRole('region', { name: 'Підсумок' })
    expect(
      region.compareDocumentPosition(screen.getByRole('list', { name: 'Модулі' })) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(within(region).getByText('11–17 травня 2026')).toBeInTheDocument()
    await within(region).findByText('2 завершено')
    expect(within(region).getByText('2 попереду')).toBeInTheDocument()
    expect(within(region).getByText('1 000,00 грн завершено')).toBeInTheDocument()
    expect(within(region).getByText('1 100,00 грн попереду')).toBeInTheDocument()
    expect(within(region).getByText('2 / 3')).toBeInTheDocument()
    for (const label of ['Записи', 'Послуги', 'Люди']) {
      expect(within(region).getByText(label)).toBeInTheDocument()
    }
  })

  it('shows the week across a month boundary', async () => {
    seedSummary({
      week: summaryOf({
        period: 'week',
        from: '2026-06-29T00:00:00+03:00',
        to: '2026-07-06T00:00:00+03:00',
      }),
    })
    open('/', new Date('2026-07-01T09:00:00Z'))
    expect(await screen.findByText('29 червня – 5 липня 2026')).toBeInTheDocument()
  })

  it('offers Сьогодні, Цей тиждень and Цей місяць with the week chosen', async () => {
    seedSummary()
    open()
    await screen.findByRole('region', { name: 'Підсумок' })
    const select = periodSelect()
    expect(
      within(select)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Сьогодні', 'Цей тиждень', 'Цей місяць'])
    expect(select).toHaveValue('week')
  })

  it('switches to the month and keeps the choice in the address', async () => {
    const api = seedSummary()
    open()
    await screen.findByText('2 / 3')
    await userEvent.selectOptions(periodSelect(), 'Цей місяць')
    expect(await within(block()).findByText('травень 2026')).toBeInTheDocument()
    await within(block()).findByText('7 / 11')
    expect(within(block()).getByText('5 400,00 грн завершено')).toBeInTheDocument()
    expect(location()).toBe('/?period=month')
    expect(summaryAsked(api)).toEqual(['week', 'month'])

    await userEvent.selectOptions(periodSelect(), 'Цей тиждень')
    await within(block()).findByText('2 / 3')
    expect(location()).toBe('/')
  })

  it('opens a saved link with the day chosen', async () => {
    seedSummary()
    open('/?period=day')
    await screen.findByRole('region', { name: 'Підсумок' })
    expect(periodSelect()).toHaveValue('day')
    expect(within(block()).getByText('14 травня 2026')).toBeInTheDocument()
    await within(block()).findByText('0 / 1')
  })

  it.each(['decade', 'year'])('treats period=%s in the address as this week', async (bad) => {
    const api = seedSummary()
    open(`/?period=${bad}`)
    await screen.findByText('2 / 3')
    expect(periodSelect()).toHaveValue('week')
    expect(summaryAsked(api)).toEqual(['week'])
  })

  it.each([
    ['Сьогодні', '/service/calendar?view=day&date=2026-05-14'],
    ['Цей тиждень', '/service/calendar?view=week&date=2026-05-14'],
    ['Цей місяць', '/service/calendar?view=month&date=2026-05-14'],
  ])('«%s» links the numbers to the matching calendar view', async (option, href) => {
    seedSummary()
    open()
    await screen.findByText('2 / 3')
    await userEvent.selectOptions(periodSelect(), option)
    expect(statsLink()).toHaveAttribute('href', href)
  })

  it('keeps the period list outside the link, so choosing does not leave the page', async () => {
    seedSummary()
    open()
    await screen.findByText('2 / 3')
    expect(statsLink().contains(periodSelect())).toBe(false)
    await userEvent.selectOptions(periodSelect(), 'Сьогодні')
    expect(screen.getByRole('heading', { name: 'Головна' })).toBeInTheDocument()
    expect(location()).toBe('/?period=day')
  })

  it('shows «—» when the summary fails; the list, the link and the tiles still work', async () => {
    seedSummary()
    server.use(
      http.get(apiUrl('/api/calendar/summary'), () => new HttpResponse(null, { status: 500 })),
    )
    open()
    await within(tile('Послуги')).findByText('1')
    await waitFor(() => expect(within(statsLink()).getAllByText('—')).toHaveLength(3))
    expect(statsLink().textContent).not.toMatch(/\d/)
    expect(statsLink()).toHaveAttribute('href', '/service/calendar?view=week&date=2026-05-14')
    await userEvent.selectOptions(periodSelect(), 'Цей місяць')
    expect(within(block()).getByText('травень 2026')).toBeInTheDocument()
    expect(location()).toBe('/?period=month')
  })

  it('shows «—» while the summary is loading', async () => {
    seedSummary()
    server.use(http.get(apiUrl('/api/calendar/summary'), () => new Promise<never>(() => {})))
    open()
    await screen.findByRole('region', { name: 'Підсумок' })
    expect(within(statsLink()).getAllByText('—')).toHaveLength(3)
    expect(statsLink()).toHaveAttribute('href', '/service/calendar?view=week&date=2026-05-14')
  })
})

// home-dashboard spec: «Записи на сьогодні» and the requirements around it.
const kyiv = (hhmm: string, date = '2026-05-14') => `${date}T${hhmm}:00+03:00`
// 12:30 in Kyiv on Thursday 2026-05-14.
const NOON = new Date(kyiv('12:30'))

function seedDay(extra: Parameters<typeof fakeCalendarApi>[0] = []) {
  const calendar = fakeCalendarApi(
    [
      { id: 'i16', startsAt: kyiv('16:00'), personName: 'Ірина', serviceName: 'Манікюр' },
      { id: 'a09', startsAt: kyiv('09:00'), personName: 'Анна', serviceName: 'Манікюр' },
      { id: 'o12', startsAt: kyiv('12:00'), personName: 'Олена', serviceName: 'Педикюр' },
      { startsAt: kyiv('10:00', '2026-05-15'), personName: 'Завтра' },
      ...extra,
    ],
    undefined,
    summaries,
  )
  fakeServicesApi([{ name: 'Манікюр' }])
  fakeStorageApi([{ name: 'Крем' }])
  fakeSalesApi([{}])
  return calendar
}

const agenda = () => screen.getByRole('region', { name: 'Сьогодні' })
const agendaList = () => within(agenda()).getByRole('list', { name: 'Записи на сьогодні' })
/** Each line of the list, cut to its leading time or «Зараз». */
const lines = () =>
  within(agendaList())
    .getAllByRole('listitem')
    .map((li) => li.textContent!.slice(0, 5))
const row = (time: string) =>
  within(agendaList())
    .getAllByRole('listitem')
    .find((li) => li.querySelector('time')?.textContent?.startsWith(time))!
const recordsAsked = (api: ReturnType<typeof fakeCalendarApi>) =>
  api.requests.filter((r) => r.method === 'GET' && r.url.pathname === '/api/calendar/records')
const patches = (api: ReturnType<typeof fakeCalendarApi>) =>
  api.requests.filter((r) => r.method === 'PATCH')

describe('HomePage today block', () => {
  it('sits between the header and the summary and lists today’s records by time', async () => {
    seedDay()
    open('/', NOON)
    const region = await screen.findByRole('region', { name: 'Сьогодні' })
    expect(
      screen.getByRole('heading', { name: 'Головна' }).compareDocumentPosition(region) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(
      region.compareDocumentPosition(screen.getByRole('region', { name: 'Підсумок' })) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    await within(region).findByText('Анна')
    expect(lines().filter((l) => l !== 'Зараз')).toEqual(['09:00', '12:00', '16:00'])
    expect(row('09:00')).toHaveTextContent('09:00–10:00')
    expect(row('12:00')).toHaveTextContent(/Олена.*Педикюр/)
    expect(within(region).queryByText('Завтра')).not.toBeInTheDocument()
  })

  it('mutes past records, marks the one in progress and strikes out the cancelled', async () => {
    seedDay([{ startsAt: kyiv('11:00'), personName: 'Марта', status: 'cancelled' }])
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    expect(row('09:00')).toHaveClass('agenda__row--past')
    expect(within(row('09:00')).getByText('Завершено')).toBeInTheDocument()
    expect(within(row('12:00')).getByText('Триває')).toBeInTheDocument()
    expect(within(row('12:00')).queryByText('Завершено')).not.toBeInTheDocument()
    expect(row('12:00')).not.toHaveClass('agenda__row--past')
    expect(row('16:00')).not.toHaveClass('agenda__row--past')
    expect(row('11:00')).toHaveClass('agenda__row--cancelled')
    expect(within(row('11:00')).getByText('Скасовано')).toBeInTheDocument()
  })

  it('says so when there are no records today', async () => {
    seedSummary()
    open('/', NOON)
    expect(
      await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText(
        'На сьогодні записів немає',
      ),
    ).toBeInTheDocument()
    expect(within(agenda()).queryByText(/Зараз/)).not.toBeInTheDocument()
  })

  it('links its title to the day calendar', async () => {
    seedDay()
    open('/', NOON)
    const region = await screen.findByRole('region', { name: 'Сьогодні' })
    expect(within(region).getByRole('link', { name: 'Сьогодні' })).toHaveAttribute(
      'href',
      '/service/calendar?view=day&date=2026-05-14',
    )
  })

  it('shares one request of today’s records with the calendar tile', async () => {
    const api = seedDay()
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    await within(tile('Календар')).findByText('3')
    expect(recordsAsked(api)).toHaveLength(1)
  })
})

describe('HomePage today block: the now marker', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('stands before the first record that has not started', async () => {
    seedDay()
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    expect(lines()).toEqual(['09:00', '12:00', 'Зараз', '16:00'])
    expect(within(agendaList()).getByText('Зараз 12:30')).toBeInTheDocument()
  })

  it('stands at the end when every record has started', async () => {
    seedDay()
    open('/', new Date(kyiv('20:00')))
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    expect(lines()).toEqual(['09:00', '12:00', '16:00', 'Зараз'])
    expect(within(agendaList()).getByText('Зараз 20:00')).toBeInTheDocument()
  })

  it('moves with the clock without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] })
    vi.setSystemTime(new Date(kyiv('15:59')))
    seedDay()
    open('/', new Date(kyiv('15:59')))
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    expect(lines()).toEqual(['09:00', '12:00', 'Зараз', '16:00'])
    act(() => {
      vi.advanceTimersByTime(2 * 60_000)
    })
    expect(lines()).toEqual(['09:00', '12:00', '16:00', 'Зараз'])
    expect(within(agendaList()).getByText('Зараз 16:01')).toBeInTheDocument()
  })
})

describe('HomePage today block: cancel and restore', () => {
  it('offers «Скасувати» on past and future records', async () => {
    seedDay()
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    for (const name of [
      'Скасувати запис 09:00, Анна',
      'Скасувати запис 12:00, Олена',
      'Скасувати запис 16:00, Ірина',
    ]) {
      expect(within(agenda()).getByRole('button', { name })).toHaveTextContent('Скасувати')
    }
  })

  it('cancels a record that did not happen and refreshes the tile and the summary', async () => {
    const api = seedDay()
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    await within(tile('Календар')).findByText('3')
    await screen.findByText('2 / 3')
    const asked = summaryAsked(api).length

    await userEvent.click(screen.getByRole('button', { name: 'Скасувати запис 09:00, Анна' }))
    expect(await within(row('09:00')).findByText('Скасовано')).toBeInTheDocument()
    expect(row('09:00')).toHaveClass('agenda__row--cancelled')
    expect(
      within(row('09:00')).getByRole('button', { name: 'Відновити запис 09:00, Анна' }),
    ).toBeInTheDocument()
    expect(api.requests.some((r) => r.url.pathname === '/api/calendar/records/a09/cancel')).toBe(
      true,
    )
    await within(tile('Календар')).findByText('2')
    await waitFor(() => expect(summaryAsked(api).length).toBeGreaterThan(asked))
  })

  it('restores a cancelled record', async () => {
    const api = seedDay([
      { id: 'm11', startsAt: kyiv('11:00'), personName: 'Марта', status: 'cancelled' },
    ])
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Марта')
    expect(
      within(row('11:00')).queryByRole('button', { name: /Скасувати/ }),
    ).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Відновити запис 11:00, Марта' }))
    expect(
      await within(agenda()).findByRole('button', { name: 'Скасувати запис 11:00, Марта' }),
    ).toBeInTheDocument()
    expect(within(row('11:00')).queryByText('Скасовано')).not.toBeInTheDocument()
    expect(api.requests.some((r) => r.url.pathname === '/api/calendar/records/m11/restore')).toBe(
      true,
    )
  })

  it('keeps the record scheduled and says so when the change fails', async () => {
    seedDay()
    server.use(
      http.post(
        apiUrl('/api/calendar/records/:id/cancel'),
        () => new HttpResponse(null, { status: 500 }),
      ),
    )
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    await userEvent.click(screen.getByRole('button', { name: 'Скасувати запис 09:00, Анна' }))
    expect(await within(row('09:00')).findByText('Не вдалося змінити запис')).toBeInTheDocument()
    expect(within(row('09:00')).queryByText('Скасовано')).not.toBeInTheDocument()
    expect(
      within(row('09:00')).getByRole('button', { name: 'Скасувати запис 09:00, Анна' }),
    ).toBeInTheDocument()
  })
})

describe('HomePage today block: finish', () => {
  it('offers «Завершити» only on the record in progress', async () => {
    seedDay([{ startsAt: kyiv('11:00'), personName: 'Марта', status: 'cancelled' }])
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    expect(
      within(row('12:00')).getByRole('button', { name: 'Завершити запис 12:00, Олена' }),
    ).toHaveTextContent('Завершити')
    for (const time of ['09:00', '11:00', '16:00']) {
      expect(within(row(time)).queryByRole('button', { name: /Завершити/ })).not.toBeInTheDocument()
    }
  })

  it('ends the record now: only the duration changes and the summary refreshes', async () => {
    const api = seedDay()
    open('/', new Date(kyiv('12:42')))
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Олена')
    await screen.findByText('2 / 3')
    const asked = summaryAsked(api).length

    await userEvent.click(screen.getByRole('button', { name: 'Завершити запис 12:00, Олена' }))
    await waitFor(() => expect(row('12:00')).toHaveTextContent('12:00–12:40'))
    expect(within(row('12:00')).getByText('Завершено')).toBeInTheDocument()
    expect(within(row('12:00')).queryByText('Триває')).not.toBeInTheDocument()
    expect(
      within(row('12:00')).queryByRole('button', { name: /Завершити/ }),
    ).not.toBeInTheDocument()
    expect(patches(api).map((r) => [r.url.pathname, r.body])).toEqual([
      ['/api/calendar/records/o12', { durationMinutes: 40 }],
    ])
    await waitFor(() => expect(summaryAsked(api).length).toBeGreaterThan(asked))
  })

  it('a record that has just started lasts 5 minutes and is still in progress', async () => {
    const api = seedDay()
    open('/', new Date(kyiv('12:02')))
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Олена')
    await userEvent.click(screen.getByRole('button', { name: 'Завершити запис 12:00, Олена' }))
    await waitFor(() => expect(row('12:00')).toHaveTextContent('12:00–12:05'))
    expect(within(row('12:00')).getByText('Триває')).toBeInTheDocument()
    expect(patches(api).at(-1)!.body).toEqual({ durationMinutes: 5 })
  })

  it('keeps the record as it was and says so when the change fails', async () => {
    seedDay()
    server.use(
      http.patch(
        apiUrl('/api/calendar/records/:id'),
        () => new HttpResponse(null, { status: 500 }),
      ),
    )
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Олена')
    await userEvent.click(screen.getByRole('button', { name: 'Завершити запис 12:00, Олена' }))
    expect(await within(row('12:00')).findByText('Не вдалося змінити запис')).toBeInTheDocument()
    expect(row('12:00')).toHaveTextContent('12:00–13:00')
    expect(within(row('12:00')).getByText('Триває')).toBeInTheDocument()
  })
})

describe('HomePage today block: reschedule', () => {
  const openForm = async (name: string) => {
    await userEvent.click(within(agenda()).getByRole('button', { name }))
    return within(agenda()).getByRole('form', { name: /Перенести запис/ })
  }

  it('opens a form with the record’s date and time, one at a time', async () => {
    seedDay([{ startsAt: kyiv('11:00'), personName: 'Марта', status: 'cancelled' }])
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    expect(
      within(agenda()).queryByRole('button', { name: 'Перенести запис 11:00, Марта' }),
    ).not.toBeInTheDocument()

    let form = await openForm('Перенести запис 16:00, Ірина')
    expect(within(form).getByLabelText('Дата')).toHaveValue('2026-05-14')
    expect(within(form).getByLabelText('Час')).toHaveValue('16:00')
    expect(row('16:00').contains(form)).toBe(true)

    form = await openForm('Перенести запис 09:00, Анна')
    expect(within(form).getByLabelText('Час')).toHaveValue('09:00')
    expect(within(agenda()).getAllByRole('form')).toHaveLength(1)
  })

  it('moves a record to tomorrow: only the start changes and it leaves the list', async () => {
    const api = seedDay()
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Ірина')
    const form = await openForm('Перенести запис 16:00, Ірина')
    const date = within(form).getByLabelText('Дата')
    await userEvent.clear(date)
    await userEvent.type(date, '2026-05-15')
    const time = within(form).getByLabelText('Час')
    await userEvent.clear(time)
    await userEvent.type(time, '10:00')
    await userEvent.click(within(form).getByRole('button', { name: 'Зберегти' }))

    await waitFor(() => expect(within(agenda()).queryByText('Ірина')).not.toBeInTheDocument())
    expect(patches(api).map((r) => [r.url.pathname, r.body])).toEqual([
      ['/api/calendar/records/i16', { startsAt: '2026-05-15T10:00:00+03:00' }],
    ])
    const moved = api.records.find((r) => r.id === 'i16')!
    expect(moved.durationMinutes).toBe(60)
    expect(moved.price).toEqual({ amount: 60000, currency: 'UAH' })
  })

  it('moves a record within the day to its new place', async () => {
    seedDay()
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    const form = await openForm('Перенести запис 09:00, Анна')
    const time = within(form).getByLabelText('Час')
    await userEvent.clear(time)
    await userEvent.type(time, '18:00')
    await userEvent.click(within(form).getByRole('button', { name: 'Зберегти' }))

    await waitFor(() => expect(lines()).toEqual(['12:00', 'Зараз', '16:00', '18:00']))
    expect(row('18:00')).toHaveTextContent('18:00–19:00')
    expect(row('18:00')).toHaveTextContent('Анна')
    expect(within(agenda()).queryByRole('form')).not.toBeInTheDocument()
  })

  it('«Закрити» leaves the record where it was', async () => {
    const api = seedDay()
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    const form = await openForm('Перенести запис 16:00, Ірина')
    const time = within(form).getByLabelText('Час')
    await userEvent.clear(time)
    await userEvent.type(time, '18:00')
    await userEvent.click(within(form).getByRole('button', { name: 'Закрити' }))

    expect(within(agenda()).queryByRole('form')).not.toBeInTheDocument()
    expect(row('16:00')).toHaveTextContent('16:00–17:00')
    expect(patches(api)).toHaveLength(0)
  })

  it('asks for a date and time without sending an empty one', async () => {
    const api = seedDay()
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    const form = await openForm('Перенести запис 16:00, Ірина')
    await userEvent.clear(within(form).getByLabelText('Час'))
    await userEvent.click(within(form).getByRole('button', { name: 'Зберегти' }))

    expect(within(form).getByText('Вкажіть дату й час')).toBeInTheDocument()
    expect(patches(api)).toHaveLength(0)
  })

  it('keeps the form open and the old time when the server refuses', async () => {
    const api = seedDay()
    api.failNextUpdate('startsAt', 'invalid')
    open('/', NOON)
    await within(await screen.findByRole('region', { name: 'Сьогодні' })).findByText('Анна')
    const form = await openForm('Перенести запис 16:00, Ірина')
    const time = within(form).getByLabelText('Час')
    await userEvent.clear(time)
    await userEvent.type(time, '18:00')
    await userEvent.click(within(form).getByRole('button', { name: 'Зберегти' }))

    expect(await within(agenda()).findByText('Вкажіть дату й час')).toBeInTheDocument()
    expect(within(agenda()).getByRole('form')).toBeInTheDocument()
    await waitFor(() => expect(row('16:00')).toHaveTextContent('16:00–17:00'))
    expect(lines()).not.toContain('18:00')
  })
})

describe('HomePage today block without data', () => {
  it('shows loading while today’s records load', async () => {
    seedDay()
    server.use(http.get(apiUrl('/api/calendar/records'), () => new Promise<never>(() => {})))
    open('/', NOON)
    const region = await screen.findByRole('region', { name: 'Сьогодні' })
    expect(within(region).getByText('Завантаження…')).toBeInTheDocument()
  })

  it('says the records failed while the summary still shows its numbers', async () => {
    seedDay()
    server.use(
      http.get(apiUrl('/api/calendar/records'), () => new HttpResponse(null, { status: 500 })),
    )
    open('/', NOON)
    const region = await screen.findByRole('region', { name: 'Сьогодні' })
    expect(await within(region).findByText('Не вдалося завантажити записи')).toBeInTheDocument()
    expect(await within(block()).findByText('2 / 3')).toBeInTheDocument()
  })
})
