import { ApiError, apiFetch } from '../../../shared/api/client'
import type { OrganizationApi } from '../application/ports'
import type { Organization } from '../domain/organization'

const PATH = '/api/organization'

export const fetchOrganizationApi: OrganizationApi = {
  async get() {
    try {
      return await apiFetch<Organization>(PATH)
    } catch (err) {
      if (err instanceof ApiError && err.code === 'organization_not_found') return null
      throw err
    }
  },
  create: (input) => apiFetch<Organization>(PATH, { method: 'POST', json: input }),
  update: (input) => apiFetch<Organization>(PATH, { method: 'PATCH', json: input }),
}
