import { setupServer } from 'msw/node'

// Network-level API mock shared by all tests; handlers are set per test.
export const server = setupServer()

export const apiUrl = (path: string) => new URL(path, window.location.origin).toString()
