import { describe, expect, it } from 'vitest'
import { formatMoney, formatMoneyInput, parseMoneyInput } from './money'

const plain = (s: string) => s.replace(/\s/g, ' ')

describe('formatMoney', () => {
  it('shows hryvnias as «грн» with kopiyky and grouped thousands', () => {
    expect(plain(formatMoney({ amount: 60000, currency: 'UAH' }))).toBe('600,00 грн')
    expect(plain(formatMoney({ amount: 1200000, currency: 'UAH' }))).toBe('12 000,00 грн')
  })

  it('uses the currency code for other currencies', () => {
    expect(plain(formatMoney({ amount: 1999, currency: 'EUR' }))).toBe('19,99 EUR')
  })

  it('can show the sign of a difference', () => {
    expect(plain(formatMoney({ amount: 200000, currency: 'UAH' }, { sign: true }))).toBe(
      '+2 000,00 грн',
    )
    expect(plain(formatMoney({ amount: -5, currency: 'UAH' }, { sign: true }))).toBe('−0,05 грн')
  })

  it('keeps amount and currency on one line', () => {
    expect(formatMoney({ amount: 1200000, currency: 'UAH' })).not.toMatch(/ /)
  })
})

describe('parseMoneyInput', () => {
  it.each([
    ['600', 60000],
    ['600,5', 60050],
    ['600.50', 60050],
    [' 1 200,00 ', 120000],
    ['0', 0],
    ['0,01', 1],
  ])('%s → %i minor units', (text, minor) => {
    expect(parseMoneyInput(text)).toBe(minor)
  })

  it.each(['', 'abc', '1,234', '-5', '1,2,3'])('rejects %j', (text) => {
    expect(parseMoneyInput(text)).toBeNull()
  })
})

describe('formatMoneyInput', () => {
  it('is the editable text of an amount', () => {
    expect(formatMoneyInput(60050)).toBe('600,50')
    expect(formatMoneyInput(0)).toBe('0,00')
  })
})
