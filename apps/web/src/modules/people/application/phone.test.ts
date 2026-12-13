import { describe, expect, it } from 'vitest'
import { formatPhoneInput, phoneToSend } from './phone'

describe('formatPhoneInput', () => {
  it('formats an international number as it is typed', () => {
    expect(formatPhoneInput('+380671234567')).toBe('+380 67 123 4567')
  })

  it('keeps the default prefix when the typed digits replaced it', () => {
    expect(formatPhoneInput('671234567')).toBe('+380 67 123 4567')
  })

  it('reads a local number with a leading zero as Ukrainian', () => {
    expect(formatPhoneInput('0671234567')).toBe('+380 67 123 4567')
  })

  it('accepts digits that already start with the country code', () => {
    expect(formatPhoneInput('380671234567')).toBe('+380 67 123 4567')
  })

  it('keeps a country code typed digit by digit over the selected prefix', () => {
    const typed = [...'380671234567'].reduce((value, key) => formatPhoneInput(value + key), '')
    expect(typed).toBe('+380 67 123 4567')
  })

  it('leaves other countries alone when typed with a plus', () => {
    expect(formatPhoneInput('+48 123')).toBe('+48 12 3')
  })

  it('is empty when nothing is typed', () => {
    expect(formatPhoneInput('')).toBe('')
  })
})

describe('phoneToSend', () => {
  it('is null for the bare default prefix', () => {
    expect(phoneToSend('+380')).toBeNull()
  })
})
