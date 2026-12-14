import { describe, expect, it } from 'vitest'
import { SERVICE, servicePath } from './routes'

describe('servicePath', () => {
  it('is the workspace root without an argument', () => {
    expect(SERVICE).toBe('/service')
    expect(servicePath()).toBe('/service')
  })

  it('puts a section path under the workspace', () => {
    expect(servicePath('/calendar?view=day')).toBe('/service/calendar?view=day')
    expect(servicePath('/people/new')).toBe('/service/people/new')
  })
})
