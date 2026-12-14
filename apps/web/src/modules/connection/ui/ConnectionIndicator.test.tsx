import { act, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { HealthApi } from '../application/ports'
import { ConnectionIndicator } from './ConnectionIndicator'

const api = (...answers: boolean[]): HealthApi => {
  const isAlive = vi.fn<HealthApi['isAlive']>()
  answers.forEach((a) => isAlive.mockResolvedValueOnce(a))
  return { isAlive }
}

// The live region stays in the page so screen readers announce the change,
// but it is empty (and takes no room) while the connection is fine.
describe('ConnectionIndicator', () => {
  it('shows nothing while checking and when the API is alive', async () => {
    const health = api(true)
    render(<ConnectionIndicator api={health} />)
    expect(screen.getByRole('status')).toBeEmptyDOMElement()

    await act(async () => {})
    expect(health.isAlive).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
    expect(screen.getByRole('status')).toHaveAttribute('data-status', 'online')
  })

  it('shows "немає з\'єднання" when the API is not reachable', async () => {
    render(<ConnectionIndicator api={api(false)} />)
    await screen.findByText("немає з'єднання")
    expect(screen.getByRole('status')).toHaveTextContent("немає з'єднання")
  })

  it('hides again once the browser is back online and the API answers', async () => {
    const health = api(false, true)
    render(<ConnectionIndicator api={health} />)
    await screen.findByText("немає з'єднання")

    await act(async () => {
      window.dispatchEvent(new Event('online'))
    })

    expect(health.isAlive).toHaveBeenCalledTimes(2)
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
  })

  it('shows offline immediately when the browser goes offline', async () => {
    render(<ConnectionIndicator api={api(true)} />)
    await act(async () => {})

    await act(async () => {
      window.dispatchEvent(new Event('offline'))
    })

    expect(screen.getByRole('status')).toHaveTextContent("немає з'єднання")
  })
})
