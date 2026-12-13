import { apiFetch, UnauthenticatedError } from '../../../shared/api/client'
import type { AuthApi } from '../application/ports'
import type { User } from '../domain/user'

export const fetchAuthApi: AuthApi = {
  async me() {
    try {
      return await apiFetch<User>('/api/me')
    } catch (err) {
      if (err instanceof UnauthenticatedError) return null
      throw err
    }
  },
  async logout() {
    await apiFetch('/api/auth/logout', { method: 'POST' })
  },
}
