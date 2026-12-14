import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '../../services/ui/testKit'
import { StorageSection } from './StorageSection'
import { fakeStorageApi } from './testKit'

const NOW = new Date('2026-05-13T09:00:00Z')
const open = (path: string) =>
  renderWithRouter(<StorageSection tz="Europe/Kyiv" now={NOW} />, path, '/service/storage/*')
const location = () => screen.getByTestId('location').textContent
const plain = (s: string | null | undefined) => (s ?? '').replace(/\u00a0/g, ' ')

const value = (label: string) => {
  const region = screen.getByRole('region', { name: 'Значення' })
  return plain(within(region).getByText(label).nextElementSibling?.textContent)
}

describe('ItemForm', () => {
  it('adds an item with its initial stock and opens its card', async () => {
    const api = fakeStorageApi()
    open('/service/storage/new')
    await userEvent.type(screen.getByLabelText('Назва'), 'Крем для рук')
    expect(screen.getByLabelText('Одиниця')).toHaveValue('шт')
    await userEvent.type(screen.getByLabelText('Кількість'), '10')
    await userEvent.type(screen.getByLabelText('Ціна закупівлі'), '120')
    await userEvent.type(screen.getByLabelText('Ціна продажу'), '200,50')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    expect(await screen.findByRole('heading', { name: 'Крем для рук' })).toBeInTheDocument()
    expect(location()).toBe('/service/storage/i1')
    expect(api.requests.find((r) => r.method === 'POST')!.body).toEqual({
      name: 'Крем для рук',
      unit: 'шт',
      quantity: 10,
      buyPrice: 12000,
      sellPrice: 20050,
    })
  })

  it('offers a receipt for the existing item when the name is taken', async () => {
    fakeStorageApi([{ id: 'i7', name: 'Крем для рук', quantity: 2 }])
    open('/service/storage/new')
    await userEvent.type(screen.getByLabelText('Назва'), 'крем для рук')
    await userEvent.type(screen.getByLabelText('Ціна закупівлі'), '120')
    await userEvent.type(screen.getByLabelText('Ціна продажу'), '200')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Такий товар уже є.')
    expect(within(alert).getByRole('link', { name: 'Оформити надходження' })).toHaveAttribute(
      'href',
      '/service/storage/i7/receipt',
    )
  })

  it('checks amounts before sending', async () => {
    const api = fakeStorageApi()
    open('/service/storage/new')
    await userEvent.type(screen.getByLabelText('Назва'), 'Крем')
    await userEvent.type(screen.getByLabelText('Ціна закупівлі'), 'abc')
    await userEvent.type(screen.getByLabelText('Кількість'), '-1')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))
    expect(screen.getByLabelText('Ціна закупівлі')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('Кількість')).toHaveAttribute('aria-invalid', 'true')
    expect(api.requests.filter((r) => r.method === 'POST')).toHaveLength(0)
  })

  it('edits name, unit and prices but not the quantity', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем', quantity: 4, buyPrice: 12000 }])
    open('/service/storage/i1/edit')
    const name = await screen.findByLabelText('Назва')
    expect(screen.queryByLabelText('Кількість')).not.toBeInTheDocument()
    await userEvent.clear(name)
    await userEvent.type(name, 'Крем для рук')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))
    expect(await screen.findByRole('heading', { name: 'Крем для рук' })).toBeInTheDocument()
    const patch = api.requests.find((r) => r.method === 'PATCH')!.body as Record<string, unknown>
    expect(patch).not.toHaveProperty('quantity')
    expect(patch).toMatchObject({ name: 'Крем для рук', buyPrice: 12000 })
  })
})

describe('ItemPage', () => {
  it('shows the values and «усього надійшло»', async () => {
    fakeStorageApi([
      {
        id: 'i1',
        name: 'Крем для рук',
        quantity: 16,
        receivedTotal: 18,
        buyPrice: 12000,
        sellPrice: 20000,
      },
    ])
    open('/service/storage/i1')
    await screen.findByRole('heading', { name: 'Крем для рук' })
    expect(value('Залишок')).toBe('16 шт')
    expect(value('Усього надійшло')).toBe('18 шт')
    expect(value('Прибуток з одиниці')).toBe('80,00 грн')
    expect(value('Залишок за закупівлею')).toBe('1 920,00 грн')
    expect(value('Залишок за продажем')).toBe('3 200,00 грн')
    expect(value('Закладений прибуток')).toBe('1 280,00 грн')
  })

  it('lists the movements, newest first, with their cost and reason', async () => {
    fakeStorageApi()
    open('/service/storage/new')
    await userEvent.type(screen.getByLabelText('Назва'), 'Крем')
    await userEvent.type(screen.getByLabelText('Кількість'), '10')
    await userEvent.type(screen.getByLabelText('Ціна закупівлі'), '120')
    await userEvent.type(screen.getByLabelText('Ціна продажу'), '200')
    await userEvent.click(screen.getByRole('button', { name: 'Зберегти' }))

    const history = await screen.findByRole('table', { name: 'Історія рухів' })
    await waitFor(() => expect(within(history).getAllByRole('row')).toHaveLength(2))
    const [, first] = within(history).getAllByRole('row')
    expect(
      within(first!)
        .getAllByRole('cell')
        .map((c) => plain(c.textContent)),
    ).toEqual(['13.05.2026 11:00', 'Надходження', '+10 шт', '1 200,00 грн (120,00 грн за шт)', ''])
  })

  it('links to receipt, write-off and edit, and archives the item', async () => {
    const api = fakeStorageApi([{ id: 'i1', name: 'Крем', quantity: 1 }])
    open('/service/storage/i1')
    await screen.findByRole('heading', { name: 'Крем' })
    expect(screen.getByRole('link', { name: 'Надходження' })).toHaveAttribute(
      'href',
      '/service/storage/i1/receipt',
    )
    expect(screen.getByRole('link', { name: 'Списання' })).toHaveAttribute(
      'href',
      '/service/storage/i1/write-off',
    )
    expect(screen.getByRole('link', { name: 'Редагувати' })).toHaveAttribute(
      'href',
      '/service/storage/i1/edit',
    )

    await userEvent.click(screen.getByRole('button', { name: 'Архівувати' }))
    expect(await screen.findByRole('button', { name: 'Відновити' })).toBeInTheDocument()
    expect(screen.getByText('В архіві')).toBeInTheDocument()
    expect(api.items[0]!.archived).toBe(true)
  })

  it('says when the item does not exist', async () => {
    fakeStorageApi()
    open('/service/storage/nope')
    expect(await screen.findByRole('heading', { name: 'Товар не знайдено' })).toBeInTheDocument()
  })
})
