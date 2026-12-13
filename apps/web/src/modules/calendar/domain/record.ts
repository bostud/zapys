import type { Money } from '../../../shared/format/money'

export type RecordStatus = 'scheduled' | 'cancelled'

export type CalendarRecord = {
  id: string
  personId: string
  personName: string
  serviceId: string
  serviceName: string
  /** RFC 3339 with the organization's offset. */
  startsAt: string
  endsAt: string
  durationMinutes: number
  price: Money
  note: string
  status: RecordStatus
}

/** A new record; price and duration default to the service's. */
export type RecordInput = {
  personId: string
  serviceId: string
  startsAt: string
  durationMinutes?: number
  /** Minor units. */
  price?: number
  note?: string
}

export const NOTE_MAX_LENGTH = 500

export const CALENDAR_VIEWS = ['day', 'week', 'month'] as const
export type CalendarViewKind = (typeof CALENDAR_VIEWS)[number]

export function parseView(s: string | null): CalendarViewKind | null {
  return (CALENDAR_VIEWS as readonly string[]).includes(s ?? '') ? (s as CalendarViewKind) : null
}
