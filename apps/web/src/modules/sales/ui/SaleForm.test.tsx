import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { fakePeopleApi } from '../../people/ui/testKit'
import { renderWithRouter } from '../../services/ui/testKit'
import { fakeStorageApi } from '../../storage/ui/testKit'
import { SalesSection } from './SalesSection'
import { fakeSalesApi, type StockSeed } from './testKit'

// Wednesday 2026-05-13 12:00 in Kyiv.
const NOW = new Date('2026-05-13T09:00:00Z')
const text = (el: Element) => el.textContent!.replace(/\u00a0/g, ' ')

const creamStock: StockSeed = {
  id: 'i1',
  name: 'Крем для рук',
  quantity: 16,
  sellPrice: 20000,
  buyPrice: 12000,
}
const oilStock: StockSeed = {
  id: 'i2',
  name: 'Олія для кутикули',
  quantity: 5,
  sellPrice: 15000,
  buyPrice: 9000,
}

function setup(stock: StockSeed[] = [creamStock, oilStock]) {
  fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
  fakeStorageApi(stock.map((s) => ({ ...s })))
  const api = fakeSalesApi([], { stock })
  renderWithRouter(
    <SalesSection tz="Europe/Kyiv" now={NOW} />,
    '/service/sales/new',
    '/service/sales/*',
  )
  return api
}

const form = () => screen.getByRole('form', { name: 'Продаж' })
const line = (n: number) => screen.getByRole('group', { name: `Рядок ${n}` })

async function pickBuyer() {
  await userEvent.type(screen.getByRole('combobox', { name: 'Покупець' }), 'Олена')
  await userEvent.click(await screen.findByRole('option', { name: 'Олена Коваль' }))
}

async function pickItem(n: number, name: RegExp) {
  const select = within(line(n)).getByRole('combobox', { name: 'Товар' })
  await userEvent.selectOptions(select, await within(select).findByRole('option', { name }))
}

async function setQuantity(n: number, q: number) {
  const input = within(line(n)).getByRole('spinbutton', { name: 'Кількість' })
  await userEvent.clear(input)
  await userEvent.type(input, String(q))
}

const figure = (label: string) => {
  const summary = screen.getByRole('region', { name: 'Розрахунок' })
  return text(within(summary).getByText(label).nextElementSibling!)
}

async function twoCreamsAndOil() {
  await pickBuyer()
  await pickItem(1, /Крем для рук/)
  await setQuantity(1, 2)
  await userEvent.click(screen.getByRole('button', { name: 'Додати товар' }))
  await pickItem(2, /Олія/)
}

describe('SaleForm', () => {
  it('recalculates as lines change, before sending', async () => {
    setup()
    await screen.findByRole('form', { name: 'Продаж' })
    await pickItem(1, /Крем для рук/)
    expect(within(line(1)).getByRole('textbox', { name: 'Ціна за одиницю' })).toHaveValue('200,00')
    expect(figure('Сума')).toBe('200,00 грн')
    await setQuantity(1, 2)
    expect(figure('Сума')).toBe('400,00 грн')
    await userEvent.click(screen.getByRole('button', { name: 'Додати товар' }))
    await pickItem(2, /Олія/)
    expect(figure('Сума')).toBe('550,00 грн')
    expect(figure('Знижка')).toBe('0,00 грн')
    expect(figure('До сплати')).toBe('550,00 грн')
    expect(figure('Собівартість')).toBe('330,00 грн')
    expect(figure('Прибуток')).toBe('220,00 грн')

    // A changed price counts too.
    const price = within(line(2)).getByRole('textbox', { name: 'Ціна за одиницю' })
    await userEvent.clear(price)
    await userEvent.type(price, '100')
    expect(figure('Сума')).toBe('500,00 грн')

    await userEvent.click(within(line(2)).getByRole('button', { name: 'Прибрати рядок' }))
    expect(figure('Сума')).toBe('400,00 грн')
  })

  it.each([
    ['Відсоток', 'Відсоток знижки', '10', '55,00 грн', '495,00 грн', '165,00 грн'],
    ['Сума', 'Сума знижки', '50', '50,00 грн', '500,00 грн', '170,00 грн'],
    ['Кінцева ціна', 'Кінцева ціна', '500', '50,00 грн', '500,00 грн', '170,00 грн'],
  ])('applies a discount by %s', async (kind, field, value, discount, final, profit) => {
    setup()
    await twoCreamsAndOil()
    await userEvent.click(screen.getByRole('radio', { name: kind }))
    await userEvent.type(screen.getByRole('textbox', { name: field }), value)
    expect(figure('Знижка')).toBe(discount)
    expect(figure('До сплати')).toBe(final)
    expect(figure('Прибуток')).toBe(profit)
  })

  it('flags a discount above the sum and marks a loss', async () => {
    setup()
    await twoCreamsAndOil()
    await userEvent.click(screen.getByRole('radio', { name: 'Сума' }))
    const amount = screen.getByRole('textbox', { name: 'Сума знижки' })
    await userEvent.type(amount, '600')
    expect(amount).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByText('Знижка більша за суму.')).toBeInTheDocument()

    await userEvent.clear(amount)
    await userEvent.type(amount, '300')
    expect(figure('Прибуток')).toBe('−80,00 грн')
    const summary = screen.getByRole('region', { name: 'Розрахунок' })
    expect(within(summary).getByText('Прибуток').nextElementSibling).toHaveClass('is-loss')
  })

  it('flags a quantity above the stock before sending', async () => {
    const api = setup()
    await pickBuyer()
    await pickItem(1, /Олія/)
    await setQuantity(1, 6)
    const qty = within(line(1)).getByRole('spinbutton', { name: 'Кількість' })
    expect(qty).toHaveAttribute('aria-invalid', 'true')
    expect(within(line(1)).getByText('На складі лише 5 шт.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Оформити продаж' }))
    expect(api.requests.filter((r) => r.method === 'POST')).toHaveLength(0)
  })

  it('makes the sale and opens its card', async () => {
    const api = setup()
    await twoCreamsAndOil()
    await userEvent.click(screen.getByRole('radio', { name: 'Відсоток' }))
    await userEvent.type(screen.getByRole('textbox', { name: 'Відсоток знижки' }), '10')
    await userEvent.click(within(form()).getByRole('button', { name: 'Оформити продаж' }))
    await waitFor(() =>
      expect(screen.getByTestId('location')).toHaveTextContent('/service/sales/s1'),
    )
    expect(api.requests.find((r) => r.method === 'POST')!.body).toEqual({
      personId: 'p1',
      lines: [
        { itemId: 'i1', quantity: 2, unitPrice: 20000 },
        { itemId: 'i2', quantity: 1, unitPrice: 15000 },
      ],
      discount: { kind: 'percent', percent: 10 },
    })
  })

  it('sends a changed date and time in the organization zone', async () => {
    const api = setup()
    await pickBuyer()
    await pickItem(1, /Крем/)
    const date = screen.getByLabelText('Дата')
    const time = screen.getByLabelText('Час')
    expect(date).toHaveValue('2026-05-13')
    expect(time).toHaveValue('12:00')
    await userEvent.clear(date)
    await userEvent.type(date, '2026-05-10')
    await userEvent.clear(time)
    await userEvent.type(time, '09:30')
    await userEvent.click(screen.getByRole('button', { name: 'Оформити продаж' }))
    await waitFor(() => expect(api.requests.some((r) => r.method === 'POST')).toBe(true))
    expect(api.requests.find((r) => r.method === 'POST')!.body).toMatchObject({
      soldAt: '2026-05-10T09:30:00+03:00',
    })
  })

  it('requires a buyer and an item', async () => {
    const api = setup()
    await screen.findByRole('form', { name: 'Продаж' })
    await userEvent.click(screen.getByRole('button', { name: 'Оформити продаж' }))
    expect(screen.getByText('Виберіть покупця.')).toBeInTheDocument()
    expect(within(line(1)).getByText('Виберіть товар.')).toBeInTheDocument()
    expect(api.requests.filter((r) => r.method === 'POST')).toHaveLength(0)
  })

  it('marks the lines the stock no longer covers (409)', async () => {
    // The form saw 5 oils; meanwhile only 0 are left.
    const stock = [creamStock, oilStock]
    const api = setup(stock)
    await twoCreamsAndOil()
    stock[1]!.quantity = 0
    await userEvent.click(screen.getByRole('button', { name: 'Оформити продаж' }))
    expect(await within(line(2)).findByText('На складі лише 0 шт.')).toBeInTheDocument()
    expect(within(line(2)).getByRole('spinbutton', { name: 'Кількість' })).toHaveAttribute(
      'aria-invalid',
      'true',
    )
    expect(within(line(1)).queryByText(/На складі лише/)).not.toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent('Недостатньо товару на складі')
    expect(api.sales).toHaveLength(0)
  })
})
