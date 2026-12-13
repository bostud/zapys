import { AsYouType, isValidPhoneNumber, parsePhoneNumberFromString } from 'libphonenumber-js'

export const DEFAULT_PHONE_PREFIX = '+380'

/**
 * Formats a phone number while it is typed: "+380671234567" → "+380 67 123 4567".
 * Digits typed without a plus are read as a Ukrainian number, so typing over the
 * selected default prefix ("67…", "067…") keeps it.
 */
export function formatPhoneInput(raw: string): string {
  const cleaned = raw.replace(/[^\d+]/g, '')
  if (!cleaned) return ''
  return new AsYouType().input(cleaned.startsWith('+') ? cleaned : withDefaultPrefix(cleaned))
}

function withDefaultPrefix(digits: string): string {
  const country = DEFAULT_PHONE_PREFIX.slice(1) // "380"
  if (digits.startsWith(country) || country.startsWith(digits)) return `+${digits}`
  if (digits.startsWith('0')) return `+${country.slice(0, -1)}${digits}` // 0XX… → +380XX…
  return `${DEFAULT_PHONE_PREFIX}${digits}`
}

/** The phone to send: null when nothing beyond the default prefix was typed. */
export function phoneToSend(value: string): string | null {
  const digits = value.replace(/\D/g, '')
  if (!digits || `+${digits}` === DEFAULT_PHONE_PREFIX) return null
  return value.trim()
}

export function isValidPhone(value: string): boolean {
  return isValidPhoneNumber(value)
}

/** E.164 → international format for display. */
export function displayPhone(e164: string): string {
  return parsePhoneNumberFromString(e164)?.formatInternational() ?? e164
}
