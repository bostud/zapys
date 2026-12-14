import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fakePeopleApi } from '../../people/ui/testKit'
import { fakeServicesApi, renderWithRouter } from '../../services/ui/testKit'
import type { CalendarRecord } from '../domain/record'
import { RecordEditor } from './RecordEditor'
import { fakeCalendarApi } from './testKit'

const TZ = 'Europe/Kyiv'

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

const record: CalendarRecord = {
  id: 'r1',
  personId: 'p1',
  personName: 'Олена Коваль',
  serviceId: 's1',
  serviceName: 'Манікюр',
  startsAt: '2026-05-13T10:00:00+03:00',
  endsAt: '2026-05-13T11:30:00+03:00',
  durationMinutes: 90,
  price: { amount: 60000, currency: 'UAH' },
  note: '',
  status: 'scheduled',
}

const at = (path = '/service/calendar') => path

async function choosePerson(editor: HTMLElement, name: string) {
  await userEvent.type(within(editor).getByRole('combobox', { name: 'Людина' }), name.slice(0, 4))
  await userEvent.click(await screen.findByRole('option', { name }))
}

afterEach(() => vi.unstubAllGlobals())

describe('RecordEditor: new record', () => {
  it('starts at the clicked slot and creates the record with the service defaults', async () => {
    const api = fixtures()
    const onClose = vi.fn()
    renderWithRouter(
      <RecordEditor tz={TZ} start={{ date: '2026-05-13', time: '14:30' }} onClose={onClose} />,
      at(),
      '/service/calendar',
    )
    const editor = screen.getByRole('dialog', { name: 'Новий запис' })
    expect(within(editor).getByLabelText('Дата')).toHaveValue('2026-05-13')
    expect(within(editor).getByLabelText('Час')).toHaveValue('14:30')

    await choosePerson(editor, 'Олена Коваль')
    const service = within(editor).getByRole('combobox', { name: 'Послуга' })
    await waitFor(() => expect(service).toBeEnabled())
    await userEvent.selectOptions(service, within(service).getByRole('option', { name: /Манікюр/ }))
    expect(within(editor).getByLabelText('Тривалість')).toHaveDisplayValue('1 год 30 хв')
    expect(within(editor).getByLabelText('Ціна')).toHaveValue('600,00')
    await userEvent.click(within(editor).getByRole('button', { name: 'Зберегти' }))

    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(api.requests.find((r) => r.method === 'POST')?.body).toEqual({
      personId: 'p1',
      serviceId: 's1',
      startsAt: '2026-05-13T14:30:00+03:00',
      durationMinutes: 90,
      price: 60000,
      note: '',
    })
  })

  it('starts with the person chosen before (calendar spec «Запис для вибраної людини»)', async () => {
    const api = fixtures()
    const onSaved = vi.fn()
    const onClose = vi.fn()
    renderWithRouter(
      <RecordEditor
        tz={TZ}
        start={{ date: '2026-05-13', time: '14:30' }}
        person={{ id: 'p1', fullName: 'Олена Коваль', archived: false }}
        onSaved={onSaved}
        onClose={onClose}
      />,
      at(),
      '/service/calendar',
    )
    const editor = screen.getByRole('dialog', { name: 'Новий запис' })
    expect(within(editor).getByRole('combobox', { name: 'Людина' })).toHaveValue('Олена Коваль')
    expect(within(editor).getByLabelText('Час')).toHaveValue('14:30')

    const service = within(editor).getByRole('combobox', { name: 'Послуга' })
    await waitFor(() => expect(service).toBeEnabled())
    await userEvent.selectOptions(service, within(service).getByRole('option', { name: /Манікюр/ }))
    await userEvent.click(within(editor).getByRole('button', { name: 'Зберегти' }))

    await waitFor(() => expect(onSaved).toHaveBeenCalled())
    expect(onClose).toHaveBeenCalled()
    expect(api.requests.find((r) => r.method === 'POST')?.body).toMatchObject({ personId: 'p1' })
  })

  it('creates nothing when closed without saving', async () => {
    const api = fixtures()
    const onClose = vi.fn()
    renderWithRouter(
      <RecordEditor tz={TZ} start={{ date: '2026-05-13', time: '09:00' }} onClose={onClose} />,
      at(),
      '/service/calendar',
    )
    await userEvent.click(screen.getByRole('button', { name: 'Закрити' }))
    expect(onClose).toHaveBeenCalled()
    await userEvent.keyboard('{Escape}')
    expect(api.requests.some((r) => r.method === 'POST')).toBe(false)
  })

  it('asks for person and service before saving', async () => {
    const api = fixtures()
    renderWithRouter(
      <RecordEditor tz={TZ} start={{ date: '2026-05-13', time: '09:00' }} onClose={() => {}} />,
      at(),
      '/service/calendar',
    )
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))
    expect(await screen.findByText('Виберіть людину')).toBeInTheDocument()
    expect(screen.getByText('Виберіть послугу', { selector: '.field-error' })).toBeInTheDocument()
    expect(api.requests.some((r) => r.method === 'POST')).toBe(false)
  })
})

describe('RecordEditor: existing record', () => {
  it('fills in the new service price and duration before saving', async () => {
    const api = fixtures([record])
    renderWithRouter(
      <RecordEditor tz={TZ} record={record} onClose={() => {}} />,
      at(),
      '/service/calendar',
    )
    const editor = screen.getByRole('dialog', { name: 'Запис' })
    expect(within(editor).getByRole('combobox', { name: 'Людина' })).toHaveValue('Олена Коваль')
    const service = within(editor).getByRole('combobox', { name: 'Послуга' })
    await waitFor(() =>
      expect(within(service).getByRole('option', { name: /Педикюр/ })).toBeInTheDocument(),
    )
    await userEvent.selectOptions(service, within(service).getByRole('option', { name: /Педикюр/ }))

    expect(within(editor).getByLabelText('Тривалість')).toHaveDisplayValue('1 год')
    expect(within(editor).getByLabelText('Ціна')).toHaveValue('700,00')
    expect(api.requests.some((r) => r.method === 'PATCH')).toBe(false)
  })

  it('cancels and restores the record', async () => {
    const api = fixtures([record])
    const onClose = vi.fn()
    renderWithRouter(
      <RecordEditor tz={TZ} record={record} onClose={onClose} />,
      at(),
      '/service/calendar',
    )
    await userEvent.click(screen.getByRole('button', { name: 'Скасувати запис' }))
    await waitFor(() => expect(api.records[0]!.status).toBe('cancelled'))
    expect(onClose).toHaveBeenCalledTimes(1)

    const cancelled = { ...record, status: 'cancelled' as const }
    renderWithRouter(
      <RecordEditor tz={TZ} record={cancelled} onClose={onClose} />,
      at(),
      '/service/calendar',
    )
    expect(screen.getAllByText('Скасовано').length).toBeGreaterThan(0)
    await userEvent.click(screen.getByRole('button', { name: 'Відновити' }))
    await waitFor(() => expect(api.records[0]!.status).toBe('scheduled'))
  })

  it('deletes only after confirmation', async () => {
    const api = fixtures([record])
    const onClose = vi.fn()
    renderWithRouter(
      <RecordEditor tz={TZ} record={record} onClose={onClose} />,
      at(),
      '/service/calendar',
    )
    await userEvent.click(screen.getByRole('button', { name: 'Видалити' }))
    expect(api.records).toHaveLength(1)
    await userEvent.click(screen.getByRole('button', { name: 'Ні' }))
    expect(api.records).toHaveLength(1)

    await userEvent.click(screen.getByRole('button', { name: 'Видалити' }))
    expect(screen.getByText('Видалити запис назавжди?')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Так, видалити' }))
    await waitFor(() => expect(api.records).toHaveLength(0))
    expect(onClose).toHaveBeenCalled()
  })
})

describe('RecordEditor: placement', () => {
  const media = (narrow: boolean) =>
    vi.stubGlobal('matchMedia', (q: string) => ({
      matches: narrow && q.includes('max-width'),
      media: q,
      addEventListener: () => {},
      removeEventListener: () => {},
    }))

  it('is a bottom sheet on a narrow screen', () => {
    fixtures()
    media(true)
    renderWithRouter(
      <RecordEditor tz={TZ} start={{ date: '2026-05-13', time: '09:00' }} onClose={() => {}} />,
      at(),
      '/service/calendar',
    )
    expect(screen.getByRole('dialog')).toHaveClass('editor--sheet')
  })

  it('is a popover next to the slot on a wide screen', () => {
    fixtures()
    media(false)
    const anchor = {
      top: 100,
      left: 200,
      right: 300,
      bottom: 130,
      width: 100,
      height: 30,
    } as DOMRect
    renderWithRouter(
      <RecordEditor
        tz={TZ}
        start={{ date: '2026-05-13', time: '09:00' }}
        anchor={anchor}
        onClose={() => {}}
      />,
      at(),
      '/service/calendar',
    )
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveClass('editor--popover')
    expect(dialog.style.top).not.toBe('')
  })

  it('keeps the popover inside a short window, scrolling inside', () => {
    fixtures()
    media(false)
    const height = window.innerHeight
    window.innerHeight = 600
    try {
      const anchor = { top: 400, left: 200, right: 300, bottom: 430 } as DOMRect
      renderWithRouter(
        <RecordEditor
          tz={TZ}
          start={{ date: '2026-05-13', time: '09:00' }}
          anchor={anchor}
          onClose={() => {}}
        />,
        at(),
        '/service/calendar',
      )
      const { style } = screen.getByRole('dialog')
      expect(parseFloat(style.top) + parseFloat(style.maxHeight)).toBeLessThanOrEqual(600)
    } finally {
      window.innerHeight = height
    }
  })
})
