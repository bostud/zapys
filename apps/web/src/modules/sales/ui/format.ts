import { formatDate } from '../../../shared/format/date'

/** An RFC 3339 time with the organization's offset → "10.05.2026 12:30" (its wall clock). */
export const formatSoldAt = (at: string) => `${formatDate(at)} ${at.slice(11, 16)}`
