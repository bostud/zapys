export type Organization = {
  id: string
  name: string
  /** ISO 4217, fixed at creation. */
  currency: string
  /** IANA time zone. */
  timezone: string
  createdAt: string
}

export const CURRENCIES = ['UAH', 'USD', 'EUR', 'PLN'] as const
export const DEFAULT_CURRENCY = 'UAH'
export const NAME_MAX_LENGTH = 100

export type CreateOrganizationInput = { name: string; currency: string; timezone: string }
export type UpdateOrganizationInput = { name?: string; timezone?: string }
