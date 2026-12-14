import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ServicesSection } from './ServicesSection'
import { fakeServicesApi, renderWithRouter } from './testKit'

// Thursday 2026-05-14 15:00 in Kyiv.
const NOW = new Date('2026-05-14T12:00:00Z')
const section = <ServicesSection tz="Europe/Kyiv" now={NOW} />

const rows = async () => {
  const table = await screen.findByRole('table', { name: 'Послуги' })
  return within(table).getAllByRole('row').slice(1) // without the header row
}
const cells = (row: HTMLElement) =>
  within(row)
    .getAllByRole('cell')
    .map((c) => c.textContent?.replace(/\s/g, ' '))

describe('ServicesPage', () => {
  it('lists active services by name with price, duration and empty usage', async () => {
    fakeServicesApi([
      { name: 'Педикюр', price: 70000, durationMinutes: 60 },
      { name: 'Манікюр', price: 60000, durationMinutes: 90 },
      { name: 'Стара послуга', active: false },
    ])
    renderWithRouter(section, '/service/services')

    const [first, second, ...rest] = await rows()
    expect(rest).toHaveLength(0)
    expect(cells(first!)).toEqual(['Манікюр', '600,00 грн', '1 год 30 хв', 'активна', '0', '—'])
    expect(cells(second!)[0]).toBe('Педикюр')
    expect(within(first!).getByRole('link', { name: 'Манікюр' })).toHaveAttribute(
      'href',
      '/service/services/s2/edit',
    )
    expect(screen.queryByText('найпопулярніша')).not.toBeInTheDocument()
  })

  it('shows inactive services behind the «Усі» filter, kept in the address', async () => {
    fakeServicesApi([{ name: 'Манікюр' }, { name: 'Педикюр', active: false }])
    renderWithRouter(section, '/service/services')
    await screen.findByText('Манікюр')
    expect(screen.queryByText('Педикюр')).not.toBeInTheDocument()

    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Показати' }), 'Усі')

    const pedRow = (await screen.findByText('Педикюр')).closest('tr')!
    expect(within(pedRow).getByText('неактивна')).toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent('/service/services?show=all')
  })

  it('shows usage of the selected period and marks the most popular', async () => {
    fakeServicesApi([
      { name: 'Манікюр', usage: { count: 5, lastUsedDate: '2026-05-12', mostPopular: true } },
      { name: 'Педикюр', usage: { count: 0, lastUsedDate: '2026-04-20', mostPopular: false } },
    ])
    renderWithRouter(section, '/service/services')

    const [man, ped] = await rows()
    expect(cells(man!).slice(4)).toEqual(['5 найпопулярніша', '12.05.2026'])
    expect(cells(ped!).slice(4)).toEqual(['0', '20.04.2026'])
  })

  it('sorts by count, most used first, kept in the address', async () => {
    fakeServicesApi([
      { name: 'Брови', usage: { count: 2, lastUsedDate: '2026-05-10', mostPopular: false } },
      { name: 'Манікюр', usage: { count: 5, lastUsedDate: '2026-05-12', mostPopular: true } },
      { name: 'Педикюр', usage: { count: 0, lastUsedDate: null, mostPopular: false } },
    ])
    renderWithRouter(section, '/service/services')
    expect((await rows()).map((r) => cells(r)[0])).toEqual(['Брови', 'Манікюр', 'Педикюр'])

    await userEvent.selectOptions(
      screen.getByRole('combobox', { name: 'Сортувати' }),
      'За кількістю',
    )

    expect((await rows()).map((r) => cells(r)[0])).toEqual(['Манікюр', 'Брови', 'Педикюр'])
    expect(screen.getByTestId('location')).toHaveTextContent('/service/services?sort=count')
  })

  it('asks the API for the selected period, kept in the address', async () => {
    const api = fakeServicesApi([{ name: 'Манікюр' }])
    renderWithRouter(section, '/service/services')
    await screen.findByText('Манікюр')
    const first = api.requests.at(-1)!.url.searchParams
    expect([first.get('period'), first.get('date')]).toEqual(['month', '2026-05-01'])

    // The week that contains the start of the shown month.
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Період' }), 'Тиждень')

    await waitFor(() => expect(api.requests.at(-1)!.url.searchParams.get('period')).toBe('week'))
    expect(api.requests.at(-1)!.url.searchParams.get('date')).toBe('2026-04-27')
    expect(screen.getByTestId('location')).toHaveTextContent(
      '/service/services?period=week&date=2026-04-27',
    )
  })

  it('offers adding a service', async () => {
    fakeServicesApi([])
    renderWithRouter(section, '/service/services')
    expect(await screen.findByText('Активних послуг немає.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Додати послугу' })).toHaveAttribute(
      'href',
      '/service/services/new',
    )
  })
})
