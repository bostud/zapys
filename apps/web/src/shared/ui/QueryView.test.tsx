import { onlineManager, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it } from 'vitest'
import { apiUrl, server } from '../../test/msw'
import { apiFetch } from '../api/client'
import { createQueryClient } from '../api/queryClient'
import { QueryView } from './QueryView'

function People() {
  const query = useQuery({ queryKey: ['people'], queryFn: () => apiFetch<string[]>('/api/people') })
  return (
    <QueryView query={query}>
      {(names) => (
        <ul>
          {names.map((n) => (
            <li key={n}>{n}</li>
          ))}
        </ul>
      )}
    </QueryView>
  )
}

function renderPeople() {
  const client = createQueryClient({ retry: false })
  render(
    <QueryClientProvider client={client}>
      <People />
    </QueryClientProvider>,
  )
  return client
}

afterEach(() => onlineManager.setOnline(true))

describe('QueryView', () => {
  it('shows the data', async () => {
    server.use(http.get(apiUrl('/api/people'), () => HttpResponse.json(['Олена'])))
    renderPeople()
    expect(await screen.findByText('Олена')).toBeInTheDocument()
  })

  it('shows "Немає з\'єднання" offline and retries on demand', async () => {
    let calls = 0
    server.use(
      http.get(apiUrl('/api/people'), () =>
        ++calls === 1 ? HttpResponse.error() : HttpResponse.json(['Олена']),
      ),
    )
    renderPeople()

    expect(await screen.findByRole('heading', { name: "Немає з'єднання" })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Повторити' }))
    expect(await screen.findByText('Олена')).toBeInTheDocument()
  })

  it('shows an error state for 5xx', async () => {
    let calls = 0
    server.use(
      http.get(apiUrl('/api/people'), () =>
        ++calls === 1
          ? HttpResponse.json({ error: { code: 'internal' } }, { status: 500 })
          : HttpResponse.json(['Олена']),
      ),
    )
    renderPeople()

    expect(
      await screen.findByRole('heading', { name: 'Не вдалося завантажити дані' }),
    ).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Повторити' }))
    expect(await screen.findByText('Олена')).toBeInTheDocument()
  })

  it('does not present cached data as current while offline, reloads when back online', async () => {
    let names = ['Олена']
    server.use(http.get(apiUrl('/api/people'), () => HttpResponse.json(names)))
    const client = renderPeople()
    await screen.findByText('Олена')

    act(() => onlineManager.setOnline(false))
    names = ['Олена', 'Ірина']
    await act(() => client.invalidateQueries())

    expect(await screen.findByRole('heading', { name: "Немає з'єднання" })).toBeInTheDocument()
    expect(screen.queryByText('Олена')).not.toBeInTheDocument()

    act(() => onlineManager.setOnline(true))
    expect(await screen.findByText('Ірина')).toBeInTheDocument()
  })
})
