import type { Money } from '../../../shared/format/money'

export type Platform = 'instagram' | 'facebook' | 'telegram' | 'tiktok' | 'viber' | 'other'

export type SocialLink = { url: string; platform: Platform }

/** A person as the list shows them. */
export type PersonListItem = {
  id: string
  fullName: string
  phone: string | null
  archived: boolean
}

/** A row of the people list: the person and the date of their last visit. */
export type PersonRow = PersonListItem & {
  /** YYYY-MM-DD in the organization's time zone; null without visits. */
  lastVisitDate: string | null
}

export type Person = PersonListItem & {
  socialLinks: SocialLink[]
  referredById: string | null
  createdAt: string
}

export type PersonRef = { id: string; fullName: string; archived: boolean }

/** A latest event: a service (with its name) or a sale (with its final price). */
export type ActivityEvent = { id: string; name?: string; date: string; amount?: Money }

export type Activity = {
  lastService: ActivityEvent | null
  /** YYYY-MM-DD in the organization's time zone. */
  lastVisitDate: string | null
  lastSale: ActivityEvent | null
  totalServices: number
  totalSales: number
  totalVisits: number
}

export type PersonCard = Person & {
  referredBy: PersonRef | null
  referrals: PersonRef[]
  activity: Activity
}

export type PersonInput = {
  fullName: string
  phone: string | null
  socialLinks: string[]
  referredById: string | null
}

export const MAX_SOCIAL_LINKS = 10
export const FULL_NAME_MAX_LENGTH = 200
