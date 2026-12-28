import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { apiUrl, server } from '../../../test/msw'
import { renderWithRouter } from '../../services/ui/testKit'
import { ExpensesSection } from './ExpensesSection'
import { fakeExpensesApi } from './testKit'

// 01:30 on the 14th in Kyiv, still the 13th in UTC.
const NOW = new Date('2026-05-13T22:30:00Z')
const open = (path: string) =>
  renderWithRouter(<ExpensesSection tz="Europe/Kyiv" now={NOW} />, path, '/service/expenses/*')
const location = () => screen.getByTestId('location').textContent
const click = (name: string) => userEvent.click(screen.getByRole('button', { name }))

describe('new expense', () => {
  it('starts with today in the organization’s zone and saves', async () => {
    const api = fakeExpensesApi()
    open('/service/expenses/new')
    expect(screen.getByLabelText('Дата')).toHaveValue('2026-05-14')
    await userEvent.type(screen.getByLabelText('Сума'), '1 250,50')
    await userEvent.type(screen.getByLabelText('На що'), 'Оренда кабінету')
    await click('Зберегти')
    await waitFor(() => expect(location()).toBe('/service/expenses'))
    expect(api.requests.find((r) => r.method === 'POST')!.body).toEqual({
      spentOn: '2026-05-14',
      amount: 125050,
      purpose: 'Оренда кабінету',
    })
  })

  it('checks the amount before sending', async () => {
    const api = fakeExpensesApi()
    open('/service/expenses/new')
    await userEvent.type(screen.getByLabelText('Сума'), 'сто')
    await click('Зберегти')
    expect(screen.getByLabelText('Сума')).toHaveAccessibleDescription(
      'Вкажіть суму, наприклад 600 або 600,50',
    )
    expect(api.requests.filter((r) => r.method === 'POST')).toEqual([])
  })

  it('shows the API’s field errors next to the fields', async () => {
    fakeExpensesApi()
    open('/service/expenses/new')
    await userEvent.clear(screen.getByLabelText('Дата'))
    await userEvent.type(screen.getByLabelText('Дата'), '2026-05-15')
    await userEvent.type(screen.getByLabelText('Сума'), '0')
    await userEvent.type(screen.getByLabelText('На що'), '  ')
    await click('Зберегти')
    await waitFor(() =>
      expect(screen.getByLabelText('Дата')).toHaveAccessibleDescription(
        'Дата не може бути в майбутньому',
      ),
    )
    expect(screen.getByLabelText('Сума')).toHaveAccessibleDescription('Сума має бути більшою за 0')
    expect(screen.getByLabelText('На що')).toHaveAccessibleDescription('Вкажіть, на що витрачено')
    expect(screen.getByLabelText('На що')).toBeInvalid()
  })

  it('keeps the form when saving fails', async () => {
    server.use(http.post(apiUrl('/api/expenses'), () => new HttpResponse(null, { status: 500 })))
    open('/service/expenses/new')
    await userEvent.type(screen.getByLabelText('Сума'), '5')
    await userEvent.type(screen.getByLabelText('На що'), 'Кава')
    await click('Зберегти')
    expect(await screen.findByRole('alert')).toHaveTextContent('Не вдалося зберегти')
    expect(screen.getByLabelText('На що')).toHaveValue('Кава')
  })
})

describe('existing expense', () => {
  const seed = [{ id: 'a', spentOn: '2026-05-10', amount: 30000, purpose: 'Фарби' }]

  it('is changed', async () => {
    const api = fakeExpensesApi(seed)
    open('/service/expenses/a')
    const amount = await screen.findByLabelText('Сума')
    expect(amount).toHaveValue('300,00')
    await userEvent.clear(amount)
    await userEvent.type(amount, '350')
    await click('Зберегти')
    await waitFor(() => expect(location()).toBe('/service/expenses'))
    expect(api.expenses[0]!.amount.amount).toBe(35000)
    expect(await screen.findByText(/350,00/, { selector: 'td' })).toBeInTheDocument()
  })

  it('is deleted only after a confirmation', async () => {
    const api = fakeExpensesApi(seed)
    open('/service/expenses/a')
    await screen.findByLabelText('Сума')
    await click('Видалити')
    await click('Ні')
    expect(api.expenses).toHaveLength(1)
    await click('Видалити')
    await click('Так, видалити')
    await waitFor(() => expect(location()).toBe('/service/expenses'))
    expect(api.expenses).toHaveLength(0)
    expect(await screen.findByText('Ще немає жодної витрати.')).toBeInTheDocument()
  })

  it('says when it does not exist', async () => {
    fakeExpensesApi()
    open('/service/expenses/zzz')
    expect(await screen.findByText('Витрату не знайдено.')).toBeInTheDocument()
  })
})
