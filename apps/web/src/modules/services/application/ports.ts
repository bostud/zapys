import type { Service, ServiceInput, ServiceRow } from '../domain/service'

export type ServicesQuery = {
  /** Include inactive services. */
  all?: boolean
  /** Usage period: kind and any date inside it (YYYY-MM-DD). */
  period?: string
  date?: string
}

export type ServicesPage = {
  items: ServiceRow[]
  period: { period: string; from: string; to: string }
}

export interface ServicesApi {
  list(query: ServicesQuery): Promise<ServicesPage>
  get(id: string): Promise<Service>
  create(input: ServiceInput): Promise<Service>
  update(id: string, input: Partial<ServiceInput>): Promise<Service>
  setActive(id: string, active: boolean): Promise<Service>
}
