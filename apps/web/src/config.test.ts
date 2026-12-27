import { describe, expect, it } from 'vitest'
import { ConfigError, parseConfig } from './config'

describe('parseConfig', () => {
  it('returns typed config for valid input', () => {
    expect(parseConfig({ environment: 'staging' })).toEqual({
      environment: 'staging',
      gaMeasurementId: null,
    })
  })

  it.each(['development', 'staging', 'production'] as const)('accepts environment %s', (env) => {
    expect(parseConfig({ environment: env }).environment).toBe(env)
  })

  it.each([
    ['missing object', undefined],
    ['not an object', 'production'],
    ['missing environment', {}],
    ['unknown environment', { environment: 'qa' }],
  ])('rejects %s', (_, raw) => {
    expect(() => parseConfig(raw)).toThrow(ConfigError)
  })

  it('names the invalid field in the error', () => {
    expect(() => parseConfig({ environment: 'qa' })).toThrow(/environment/)
  })

  describe('gaMeasurementId (usage-analytics spec)', () => {
    it.each([
      ['absent', {}],
      ['null', { gaMeasurementId: null }],
      ['empty', { gaMeasurementId: '' }],
    ])('is null when %s: analytics is off', (_, extra) => {
      expect(parseConfig({ environment: 'production', ...extra }).gaMeasurementId).toBeNull()
    })

    it('keeps a valid GA4 measurement ID', () => {
      expect(
        parseConfig({ environment: 'production', gaMeasurementId: 'G-ABC123XYZ' }).gaMeasurementId,
      ).toBe('G-ABC123XYZ')
    })

    it.each([['UA-12345-1'], ['g-abc'], ['abc'], ['G-'], [42]])('rejects %s', (id) => {
      expect(() => parseConfig({ environment: 'production', gaMeasurementId: id })).toThrow(
        /gaMeasurementId/,
      )
    })
  })
})
