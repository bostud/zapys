import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ConfigError } from '../config'
import { App } from './App'

vi.mock('virtual:pwa-register/react', () => ({
  useRegisterSW: () => ({
    needRefresh: [false, vi.fn()],
    offlineReady: [false, vi.fn()],
    updateServiceWorker: vi.fn(),
  }),
}))

const alive = { isAlive: () => Promise.resolve(true) }

describe('App', () => {
  it('renders the shell with the connection indicator', async () => {
    render(<App config={{ environment: 'production' }} healthApi={alive} />)
    expect(screen.getByRole('heading', { name: 'Zapys' })).toBeInTheDocument()
    expect(await screen.findByText("з'єднано")).toBeInTheDocument()
  })

  it('shows the environment badge outside production', () => {
    render(<App config={{ environment: 'staging' }} healthApi={alive} />)
    expect(screen.getByText('staging')).toBeInTheDocument()
  })

  it('hides the environment badge in production', () => {
    render(<App config={{ environment: 'production' }} healthApi={alive} />)
    expect(screen.queryByText('production')).not.toBeInTheDocument()
  })

  it('shows a configuration error screen for invalid runtime config', () => {
    render(<App config={new ConfigError('environment must be one of …')} healthApi={alive} />)
    expect(screen.getByRole('alert')).toHaveTextContent(/конфігурац/i)
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
  })
})
