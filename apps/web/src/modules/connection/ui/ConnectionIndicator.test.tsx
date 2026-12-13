import { act, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { HealthApi } from '../application/ports'
import { ConnectionIndicator } from './ConnectionIndicator'

const api = (...answers: boolean[]): HealthApi => {
  const isAlive = vi.fn<HealthApi['isAlive']>()
  answers.forEach((a) => isAlive.mockResolvedValueOnce(a))
  return { isAlive }
}

describe('ConnectionIndicator', () => {
  it('shows "з\'єднано" when the API is alive', async () => {
    render(<ConnectionIndicator api={api(true)} />)
    expect(await screen.findByRole('status')).toHaveTextContent("з'єднано")
  })

  it('shows "немає з\'єднання" when the API is not reachable', async () => {
    render(<ConnectionIndicator api={api(false)} />)
    expect(await screen.findByText("немає з'єднання")).toBeInTheDocument()
  })

  it('re-checks when the browser comes back online', async () => {
    const health = api(false, true)
    render(<ConnectionIndicator api={health} />)
    await screen.findByText("немає з'єднання")

    await act(async () => {
      window.dispatchEvent(new Event('online'))
    })

    expect(await screen.findByText("з'єднано")).toBeInTheDocument()
    expect(health.isAlive).toHaveBeenCalledTimes(2)
  })

  it('shows offline immediately when the browser goes offline', async () => {
    render(<ConnectionIndicator api={api(true)} />)
    await screen.findByText("з'єднано")

    await act(async () => {
      window.dispatchEvent(new Event('offline'))
    })

    expect(screen.getByText("немає з'єднання")).toBeInTheDocument()
  })
})
