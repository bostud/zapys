import { describe, expect, it } from 'vitest'
import { ConfigError, parseConfig } from './config'

describe('parseConfig', () => {
  it('returns typed config for valid input', () => {
    expect(parseConfig({ environment: 'staging' })).toEqual({ environment: 'staging' })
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
})
