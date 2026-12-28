import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '../../services/ui/testKit'
import { ExpensesSection } from './ExpensesSection'
import { type ExpenseSeed, fakeExpensesApi } from './testKit'

const NOW = new Date('2026-05-14T09:00:00Z')
const open = (path = '/service/expenses') =>
  renderWithRouter(<ExpensesSection tz="Europe/Kyiv" now={NOW} />, path, '/service/expenses/*')
const location = () => decodeURIComponent(screen.getByTestId('location').textContent!)
const text = (el: Element) => el.textContent!.replace(/\u00a0/g, ' ')
const table = () => screen.findByRole('table', { name: 'Витрати' })
const rows = async () =>
  within((await table()).querySelector('tbody')!)
    .getAllByRole('row')
    .map((r) => within(r).getAllByRole('cell').map(text))
const purposes = async () => (await rows()).map((r) => r[0])
const lastQuery = (api: ReturnType<typeof fakeExpensesApi>) =>
  Object.fromEntries(api.requests.filter((r) => r.method === 'GET').at(-1)!.url.searchParams)

const seeds: ExpenseSeed[] = [
  { id: 'a', spentOn: '2026-05-10', amount: 500000, purpose: 'Оренда' },
  { id: 'b', spentOn: '2026-05-12', amount: 30000, purpose: 'Фарби' },
  { id: 'c', spentOn: '2026-05-11', amount: 125050, purpose: 'Реклама' },
]

describe('ExpensesPage', () => {
  it('lists the expenses latest first with links, and totals them', async () => {
    fakeExpensesApi(seeds)
    open()
    expect(await rows()).toEqual([
      ['Фарби', '300,00 грн'],
      ['Реклама', '1 250,50 грн'],
      ['Оренда', '5 000,00 грн'],
    ])
    expect(screen.getByRole('link', { name: '12.05.2026' })).toHaveAttribute(
      'href',
      '/service/expenses/b',
    )
    const totals = screen.getByRole('region', { name: 'Підсумок' })
    expect(text(totals)).toContain('Витрат3')
    expect(text(totals)).toContain('На суму6 550,50 грн')
  })

  it('says when there are no expenses yet', async () => {
    fakeExpensesApi([])
    open()
    expect(await screen.findByText('Ще немає жодної витрати.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Додати витрату' })).toHaveAttribute(
      'href',
      '/service/expenses/new',
    )
  })

  it('filters by dates, amounts and text together, kept in the address', async () => {
    const api = fakeExpensesApi(seeds)
    open('/service/expenses?page=2')
    await table()
    await userEvent.type(screen.getByLabelText('Дата від'), '2026-05-11')
    await userEvent.type(screen.getByLabelText('Дата до'), '2026-05-12')
    await waitFor(async () => expect(await purposes()).toEqual(['Фарби', 'Реклама']))
    await userEvent.type(screen.getByLabelText('Сума від'), '100,50')
    await userEvent.type(screen.getByLabelText('Сума до'), '2000')
    await userEvent.type(screen.getByRole('searchbox', { name: 'На що' }), 'РЕКЛ')
    await waitFor(async () => expect(await purposes()).toEqual(['Реклама']))
    expect(lastQuery(api)).toEqual({
      from: '2026-05-11',
      to: '2026-05-12',
      minAmount: '10050',
      maxAmount: '200000',
      q: 'РЕКЛ',
      page: '1',
    })
    expect(location()).toBe(
      '/service/expenses?from=2026-05-11&to=2026-05-12&min=100,50&max=2000&q=РЕКЛ',
    )
  })

  it('opens a saved link with its filters and page', async () => {
    const api = fakeExpensesApi(
      Array.from({ length: 25 }, () => ({ spentOn: '2026-05-10', amount: 100, purpose: 'Кава' })),
    )
    open('/service/expenses?from=2026-05-01&min=1&q=кава&page=2')
    await table()
    expect(screen.getByLabelText('Дата від')).toHaveValue('2026-05-01')
    expect(screen.getByLabelText('Сума від')).toHaveValue('1')
    expect(screen.getByRole('searchbox', { name: 'На що' })).toHaveValue('кава')
    expect(await screen.findByText('21–25 із 25')).toBeInTheDocument()
    expect(lastQuery(api)).toMatchObject({ page: '2' })
    expect(location()).toContain('page=2')
  })

  it('turns pages without changing the totals, and a filter goes back to the first', async () => {
    fakeExpensesApi(
      Array.from({ length: 57 }, () => ({ spentOn: '2026-05-10', amount: 100, purpose: 'Кава' })),
    )
    open()
    await screen.findByText('1–20 із 57')
    await userEvent.click(screen.getByRole('button', { name: 'Наступна' }))
    await screen.findByText('21–40 із 57')
    await waitFor(() => expect(location()).toContain('page=2'))
    expect(text(screen.getByRole('region', { name: 'Підсумок' }))).toContain('На суму57,00 грн')
    await userEvent.type(screen.getByRole('searchbox', { name: 'На що' }), 'кав')
    await screen.findByText('1–20 із 57')
    await waitFor(() => expect(location()).toBe('/service/expenses?q=кав'))
  })

  it('leads from a page that is gone to the last one', async () => {
    fakeExpensesApi(
      Array.from({ length: 25 }, () => ({ spentOn: '2026-05-10', amount: 100, purpose: 'Кава' })),
    )
    open('/service/expenses?q=кава&page=4')
    expect(await rows()).toHaveLength(5)
    expect(location()).toBe('/service/expenses?q=кава&page=2')
  })

  it('explains bounds given the wrong way round instead of showing a result', async () => {
    fakeExpensesApi(seeds)
    open('/service/expenses?min=500&max=100&from=2026-05-12&to=2026-05-10')
    const min = screen.getByLabelText('Сума від')
    expect(min).toHaveAccessibleDescription('Сума «від» більша за «до»')
    expect(min).toBeInvalid()
    expect(screen.getByLabelText('Дата від')).toHaveAccessibleDescription(
      'Дата «від» пізніша за «до»',
    )
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    await userEvent.clear(min)
    await userEvent.type(min, 'сто')
    expect(min).toHaveAccessibleDescription('Вкажіть суму, наприклад 600 або 600,50')
  })

  it('offers to reset the filters when nothing matches', async () => {
    fakeExpensesApi(seeds)
    open('/service/expenses?q=нема&min=5')
    expect(await screen.findByText('За цими умовами витрат немає.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Скинути фільтри' }))
    await waitFor(async () => expect(await purposes()).toHaveLength(3))
    expect(location()).toBe('/service/expenses')
    expect(screen.getByRole('searchbox', { name: 'На що' })).toHaveValue('')
    expect(screen.getByLabelText('Сума від')).toHaveValue('')
    expect(screen.queryByRole('button', { name: 'Скинути фільтри' })).not.toBeInTheDocument()
  })
})
