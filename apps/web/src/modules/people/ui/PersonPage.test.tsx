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
    renderWithRouter(<PeopleSection />, '/service/people/p2')

    const heading = await screen.findByRole('heading', { name: 'Ірина Бойко' })
    expect(heading.closest('.person__head')!.querySelector('.avatar')).toHaveTextContent('ІБ')
    expect(screen.getByRole('link', { name: 'Подзвонити' })).toHaveAttribute(
      'href',
      'tel:+380671234567',
    )
    expect(screen.getByText('+380 67 123 4567')).toBeInTheDocument()
    const insta = screen.getByRole('link', { name: 'Instagram' })
    expect(insta).toHaveAttribute('href', 'https://instagram.com/irina')
    expect(insta).toHaveAttribute('rel', 'noopener noreferrer')
    expect(screen.getByText('Від:').parentElement).toHaveTextContent('Від: Олена Коваль')
    expect(screen.getByRole('link', { name: 'Олена Коваль' })).toHaveAttribute(
      'href',
      '/service/people/p1',
    )

    const referrals = screen.getByRole('list', { name: 'Привела' })
    expect(within(referrals).getByRole('link', { name: /Марта Лис/ })).toHaveTextContent(
      'Марта Лис (архів)',
    )
  })

  it('has no contact buttons for a person without phone and links', async () => {
    fakePeopleApi([{ id: 'p1', fullName: 'Мирослава' }])
    renderWithRouter(<PeopleSection />, '/service/people/p1')
    const heading = await screen.findByRole('heading', { name: 'Мирослава' })
    expect(heading.closest('.person__head')!.querySelector('.avatar')).toHaveTextContent(/^М$/)
    expect(screen.queryByRole('link', { name: 'Подзвонити' })).toBeNull()
    expect(screen.queryByRole('list', { name: 'Зв’язок' })).toBeNull()
  })

  it('shows "—" for activity without data and zero counters', async () => {
    fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
    renderWithRouter(<PeopleSection />, '/service/people/p1')

    const activity = await screen.findByRole('region', { name: 'Зведення активності' })
    const value = (label: string) => within(activity).getByText(label).nextElementSibling
    expect(value('Візити')).toHaveTextContent('0')
    expect(value('Послуги')).toHaveTextContent('0')
    expect(value('Продажі')).toHaveTextContent('0')
    const events = screen.getByRole('region', { name: 'Останні події' })
    const event = (label: string) => within(events).getByText(label).nextElementSibling
    expect(event('Останній візит')).toHaveTextContent('—')
    expect(event('Остання послуга')).toHaveTextContent('—')
    expect(event('Останній продаж')).toHaveTextContent('—')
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
    renderWithRouter(<PeopleSection />, '/service/people/p1')
    const activity = await screen.findByRole('region', { name: 'Зведення активності' })
    const stat = (label: string) => within(activity).getByText(label).nextElementSibling
    expect(stat('Візити')).toHaveTextContent('2')
    expect(stat('Послуги')).toHaveTextContent('3')
    expect(stat('Продажі')).toHaveTextContent('2')
    const events = screen.getByRole('region', { name: 'Останні події' })
    expect(within(events).getByText('Остання послуга').nextElementSibling).toHaveTextContent(
      'Стрижка, 21.03.2026',
    )
    expect(within(events).getByText('Останній візит').nextElementSibling).toHaveTextContent(
      '21.03.2026',
    )
    // The sale is from the sales API: its date and final price.
    expect(
      within(events)
        .getByText('Останній продаж')
        .nextElementSibling!.textContent!.replace(/\u00a0/g, ' '),
    ).toBe('10.05.2026, 495,00 грн')
  })

  it('archives and restores', async () => {
    const api = fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
    renderWithRouter(<PeopleSection />, '/service/people/p1')

    await userEvent.click(await screen.findByRole('button', { name: 'Архівувати' }))
    expect(await screen.findByText('У архіві')).toBeInTheDocument()
    expect(api.people[0]!.archived).toBe(true)

    await userEvent.click(screen.getByRole('button', { name: 'Відновити' }))
    expect(await screen.findByRole('button', { name: 'Архівувати' })).toBeInTheDocument()
    expect(api.people[0]!.archived).toBe(false)
  })

  it('shows "not found" for a missing person', async () => {
    fakePeopleApi([])
    renderWithRouter(<PeopleSection />, '/service/people/nope')
    expect(await screen.findByRole('heading', { name: 'Людину не знайдено' })).toBeInTheDocument()
  })
})

describe('PersonPage: «Записати»', () => {
  it('opens the day view of the calendar with this person', async () => {
    fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль' }])
    renderWithRouter(<PeopleSection />, '/service/people/p1')
    const book = await screen.findByRole('link', { name: 'Записати' })
    const url = new URL(book.getAttribute('href')!, 'http://x')
    expect(url.pathname).toBe('/service/calendar')
    expect(Object.fromEntries(url.searchParams)).toEqual({
      view: 'day',
      person: 'p1',
      personName: 'Олена Коваль',
    })
  })

  it('is not offered for an archived person', async () => {
    fakePeopleApi([{ id: 'p1', fullName: 'Олена Коваль', archived: true }])
    renderWithRouter(<PeopleSection />, '/service/people/p1')
    await screen.findByText('У архіві')
    expect(screen.queryByRole('link', { name: 'Записати' })).toBeNull()
  })
})
