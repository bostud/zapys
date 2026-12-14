import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '../../services/ui/testKit'
import { StorageSection } from './StorageSection'
import { fakeStorageApi } from './testKit'

const NOW = new Date('2026-05-13T09:00:00Z')
const open = (path: string) =>
  renderWithRouter(<StorageSection tz="Europe/Kyiv" now={NOW} />, path, '/service/storage/*')
const location = () => screen.getByTestId('location').textContent
const plain = (el: Element | null) => (el?.textContent ?? '').replace(/\u00a0/g, ' ')

const summary = () => within(screen.getByRole('form', { name: 'Надходження' })).getByRole('status')

const posted = (api: ReturnType<typeof fakeStorageApi>, path: string) =>
  api.requests
    .filter((r) => r.method === 'POST' && r.url.pathname.endsWith(path))
    .map((r) => r.body)

describe('ReceiptForm', () => {
  it('takes a total cost and shows the unit cost as it is typed', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем для рук', quantity: 10, buyPrice: 12000 }])
    open('/service/storage/i1/receipt')
    expect(
      await screen.findByRole('heading', { name: 'Надходження: Крем для рук' }),
    ).toBeInTheDocument()

    await userEvent.type(screen.getByLabelText('Кількість'), '3')
    await userEvent.click(screen.getByRole('radio', { name: 'загалом' }))
    await userEvent.type(screen.getByLabelText('Вартість'), '400')
    expect(plain(summary())).toBe('За одиницю: 133,33 грн')

    await userEvent.click(screen.getByRole('button', { name: 'Оформити' }))
    expect(await screen.findByRole('heading', { name: 'Крем для рук' })).toBeInTheDocument()
    expect(location()).toBe('/service/storage/i1')
    expect(posted(api, '/receipts')).toEqual([{ quantity: 3, totalCost: 40000 }])
    expect(api.items[0]).toMatchObject({ quantity: 13, buyPrice: 13333 })
  })

  it('takes a cost per unit and shows the total', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем', quantity: 0 }])
    open('/service/storage/i1/receipt')
    await userEvent.type(await screen.findByLabelText('Кількість'), '4')
    expect(screen.getByRole('radio', { name: 'за одиницю' })).toBeChecked()
    await userEvent.type(screen.getByLabelText('Вартість'), '125')
    expect(plain(summary())).toBe('Загалом: 500,00 грн')
    await userEvent.click(screen.getByRole('button', { name: 'Оформити' }))
    await screen.findByRole('heading', { name: 'Крем' })
    expect(posted(api, '/receipts')).toEqual([{ quantity: 4, unitCost: 12500 }])
  })

  it('keeps the buy price without a cost', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем', quantity: 1, buyPrice: 12000 }])
    open('/service/storage/i1/receipt')
    await userEvent.type(await screen.findByLabelText('Кількість'), '5')
    expect(plain(summary())).toBe('Ціна закупівлі не зміниться')
    await userEvent.click(screen.getByRole('button', { name: 'Оформити' }))
    await screen.findByRole('heading', { name: 'Крем' })
    expect(posted(api, '/receipts')).toEqual([{ quantity: 5 }])
    expect(api.items[0]).toMatchObject({ quantity: 6, buyPrice: 12000 })
  })

  it('needs a whole quantity above zero', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем' }])
    open('/service/storage/i1/receipt')
    await userEvent.type(await screen.findByLabelText('Кількість'), '0')
    await userEvent.click(screen.getByRole('button', { name: 'Оформити' }))
    expect(screen.getByLabelText('Кількість')).toHaveAttribute('aria-invalid', 'true')
    expect(posted(api, '/receipts')).toHaveLength(0)
  })
})

describe('WriteOffForm', () => {
  it('writes off with a reason', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем', quantity: 13 }])
    open('/service/storage/i1/write-off')
    expect(await screen.findByRole('heading', { name: 'Списання: Крем' })).toBeInTheDocument()
    const reason = screen.getByRole('combobox', { name: 'Причина' })
    expect([...reason.querySelectorAll('option')].map((o) => o.textContent)).toEqual([
      'брак',
      'інвентаризація',
      'власне використання',
      'інше',
    ])
    await userEvent.type(screen.getByLabelText('Кількість'), '2')
    await userEvent.click(screen.getByRole('button', { name: 'Списати' }))
    await screen.findByRole('heading', { name: 'Крем' })
    expect(posted(api, '/write-offs')).toEqual([{ quantity: 2, reason: 'defect' }])
    expect(api.items[0]!.quantity).toBe(11)
  })

  it('asks for a comment with «інше»', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем', quantity: 3 }])
    open('/service/storage/i1/write-off')
    await userEvent.type(await screen.findByLabelText('Кількість'), '1')
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Причина' }), 'інше')
    await userEvent.click(screen.getByRole('button', { name: 'Списати' }))
    expect(await screen.findByText('Опишіть причину')).toBeInTheDocument()

    await userEvent.type(screen.getByLabelText('Коментар'), 'подарунок клієнтці')
    await userEvent.click(screen.getByRole('button', { name: 'Списати' }))
    await screen.findByRole('heading', { name: 'Крем' })
    expect(posted(api, '/write-offs').at(-1)).toEqual({
      quantity: 1,
      reason: 'other',
      comment: 'подарунок клієнтці',
    })
  })

  it('explains when there is not enough in stock', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем', quantity: 1 }])
    open('/service/storage/i1/write-off')
    await userEvent.type(await screen.findByLabelText('Кількість'), '2')
    await userEvent.click(screen.getByRole('button', { name: 'Списати' }))
    expect(plain(await screen.findByRole('alert'))).toBe('На складі лише 1 шт.')
    expect(api.items[0]!.quantity).toBe(1)
    expect(location()).toBe('/service/storage/i1/write-off')
  })
})
