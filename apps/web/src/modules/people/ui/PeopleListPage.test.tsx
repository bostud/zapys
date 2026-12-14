import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { PeopleSection } from './PeopleSection'
import { fakePeopleApi, renderWithRouter } from './testKit'

describe('PeopleListPage', () => {
  it('lists people with their phones and links to their cards', async () => {
    fakePeopleApi([
      { id: 'p1', fullName: 'Олена Коваль', phone: '+380671234567' },
      { id: 'p2', fullName: 'Ірина Бойко' },
    ])
    renderWithRouter(<PeopleSection />, '/service/people')

    const list = await screen.findByRole('list', { name: 'Люди' })
    const links = within(list).getAllByRole('link')
    expect(within(links[1]!).getByText('Олена Коваль')).toBeInTheDocument()
    expect(within(links[1]!).getByText('+380 67 123 4567')).toBeInTheDocument()
    expect(links[1]).toHaveAttribute('href', '/service/people/p1')
  })

  it('shows the date of the last visit, or «—» without visits', async () => {
    fakePeopleApi([
      {
        id: 'p1',
        fullName: 'Олена Коваль',
        activity: {
          lastService: { id: 's1', name: 'Манікюр', date: '2026-05-12' },
          lastVisitDate: '2026-05-12',
          lastSale: null,
          totalServices: 3,
          totalSales: 0,
          totalVisits: 2,
        },
      },
      { id: 'p2', fullName: 'Ірина Бойко' },
    ])
    renderWithRouter(<PeopleSection />, '/service/people')

    const list = await screen.findByRole('list', { name: 'Люди' })
    const [irina, olena] = within(list).getAllByRole('listitem')
    expect(olena).toHaveTextContent('Останній візит: 12.05.2026')
    expect(irina).toHaveTextContent('Останній візит: —')
  })

  it('searches with a debounce', async () => {
    const api = fakePeopleApi([{ fullName: 'Олена Коваль' }, { fullName: 'Ірина Бойко' }])
    renderWithRouter(<PeopleSection />, '/service/people')
    await screen.findByText('Ірина Бойко')

    await userEvent.type(screen.getByRole('searchbox', { name: 'Пошук людей' }), 'кова')

    await waitFor(() => expect(screen.queryByText('Ірина Бойко')).not.toBeInTheDocument())
    expect(await screen.findByText('Олена Коваль')).toBeInTheDocument()
    const searches = api.requests.filter((r) => r.url.searchParams.get('q'))
    expect(searches.map((r) => r.url.searchParams.get('q'))).toEqual(['кова'])
  })

  it('loads more people page by page without duplicates', async () => {
    fakePeopleApi(
      Array.from({ length: 120 }, (_, i) => ({ fullName: `Людина ${String(i).padStart(3, '0')}` })),
    )
    renderWithRouter(<PeopleSection />, '/service/people')

    const list = await screen.findByRole('list', { name: 'Люди' })
    expect(within(list).getAllByRole('listitem')).toHaveLength(50)
    await userEvent.click(screen.getByRole('button', { name: 'Завантажити ще' }))
    await waitFor(() => expect(within(list).getAllByRole('listitem')).toHaveLength(100))
    await userEvent.click(screen.getByRole('button', { name: 'Завантажити ще' }))
    await waitFor(() => expect(within(list).getAllByRole('listitem')).toHaveLength(120))
    expect(screen.queryByRole('button', { name: 'Завантажити ще' })).not.toBeInTheDocument()
    const names = within(list)
      .getAllByRole('link')
      .map((l) => l.textContent)
    expect(new Set(names).size).toBe(120)
  })

  it('shows archived people behind the "Архів" filter', async () => {
    fakePeopleApi([{ fullName: 'Олена Коваль' }, { fullName: 'Марта Лис', archived: true }])
    renderWithRouter(<PeopleSection />, '/service/people')
    await screen.findByText('Олена Коваль')
    expect(screen.queryByText('Марта Лис')).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('checkbox', { name: 'Архів' }))
    expect(await screen.findByText('Марта Лис')).toBeInTheDocument()
    expect(screen.queryByText('Олена Коваль')).not.toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent('archived=1')
  })

  it('has empty states', async () => {
    fakePeopleApi([])
    renderWithRouter(<PeopleSection />, '/service/people')
    expect(await screen.findByText('Ще немає жодної людини.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Додати людину' })).toHaveAttribute(
      'href',
      '/service/people/new',
    )

    await userEvent.type(screen.getByRole('searchbox', { name: 'Пошук людей' }), 'Зоя')
    expect(await screen.findByText('Нікого не знайдено.')).toBeInTheDocument()
  })
})
