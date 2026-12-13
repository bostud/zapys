import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { PeopleSection } from './PeopleSection'
import { fakePeopleApi, renderWithRouter } from './testKit'

describe('PersonPage', () => {
  it('shows contacts, referrer and referrals', async () => {
    fakePeopleApi([
      { id: 'p1', fullName: 'Олена Коваль' },
      {
        id: 'p2',
        fullName: 'Ірина Бойко',
        phone: '+380671234567',
        referredById: 'p1',
        socialLinks: [{ url: 'https://instagram.com/irina', platform: 'instagram' }],
      },
      { id: 'p3', fullName: 'Марта Лис', referredById: 'p2', archived: true },
    ])
    renderWithRouter(<PeopleSection />, '/people/p2')

    expect(await screen.findByRole('heading', { name: 'Ірина Бойко' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '+380 67 123 4567' })).toHaveAttribute(
      'href',
      'tel:+380671234567',
    )
    const insta = screen.getByRole('link', { name: /instagram/i })
    expect(insta).toHaveAttribute('href', 'https://instagram.com/irina')
    expect(insta).toHaveAttribute('rel', 'noopener noreferrer')
    expect(screen.getByText('Від:').parentElement).toHaveTextContent('Від: Олена Коваль')
    expect(screen.getByRole('link', { name: 'Олена Коваль' })).toHaveAttribute('href', '/people/p1')

    const referrals = screen.getByRole('list', { name: 'Привела' })
    expect(within(referrals).getByRole('link', { name: /Марта Лис/ })).toHaveTextContent(
      'Марта Лис (архів)',
    )
  })

  it('shows "—" for activity without data and zero counters', async () => {
    fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
    renderWithRouter(<PeopleSection />, '/people/p1')

    const activity = await screen.findByRole('region', { name: 'Зведення активності' })
    const value = (label: string) => within(activity).getByText(label).nextElementSibling
    expect(value('Остання послуга')).toHaveTextContent('—')
    expect(value('Останній візит')).toHaveTextContent('—')
    expect(value('Останній продаж')).toHaveTextContent('—')
    expect(value('Усього послуг')).toHaveTextContent('0')
    expect(value('Усього візитів')).toHaveTextContent('0')
    expect(value('Усього продажів')).toHaveTextContent('0')
  })

  it('shows activity values', async () => {
    fakePeopleApi([
      {
        id: 'p1',
        fullName: 'Олена Коваль',
        activity: {
          lastService: { id: 'v1', name: 'Стрижка', date: '2026-03-21T10:00:00+02:00' },
          lastVisitDate: '2026-03-21',
          lastSale: {
            id: 's1',
            date: '2026-05-10T12:00:00+03:00',
            amount: { amount: 49500, currency: 'UAH' },
          },
          totalServices: 3,
          totalSales: 2,
          totalVisits: 2,
        },
      },
    ])
    renderWithRouter(<PeopleSection />, '/people/p1')
    const activity = await screen.findByRole('region', { name: 'Зведення активності' })
    expect(within(activity).getByText('Остання послуга').nextElementSibling).toHaveTextContent(
      'Стрижка, 21.03.2026',
    )
    expect(within(activity).getByText('Останній візит').nextElementSibling).toHaveTextContent(
      '21.03.2026',
    )
    // The sale is from the sales API: its date and final price.
    expect(
      within(activity)
        .getByText('Останній продаж')
        .nextElementSibling!.textContent!.replace(/\u00a0/g, ' '),
    ).toBe('10.05.2026, 495,00 грн')
    expect(within(activity).getByText('Усього продажів').nextElementSibling).toHaveTextContent('2')
  })

  it('archives and restores', async () => {
    const api = fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
    renderWithRouter(<PeopleSection />, '/people/p1')

    await userEvent.click(await screen.findByRole('button', { name: 'Архівувати' }))
    expect(await screen.findByText('У архіві')).toBeInTheDocument()
    expect(api.people[0]!.archived).toBe(true)

    await userEvent.click(screen.getByRole('button', { name: 'Відновити' }))
    expect(await screen.findByRole('button', { name: 'Архівувати' })).toBeInTheDocument()
    expect(api.people[0]!.archived).toBe(false)
  })

  it('shows "not found" for a missing person', async () => {
    fakePeopleApi([])
    renderWithRouter(<PeopleSection />, '/people/nope')
    expect(await screen.findByRole('heading', { name: 'Людину не знайдено' })).toBeInTheDocument()
  })
})
