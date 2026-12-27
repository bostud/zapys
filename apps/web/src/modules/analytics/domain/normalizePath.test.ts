import { describe, expect, it } from 'vitest'
import { normalizePath } from './normalizePath'

const UUID = '7f3c2a9e-1b4d-4c8e-9a2f-5d6e7f8a9b0c'

describe('normalizePath (usage-analytics spec «Перегляди сторінок за маршрутами»)', () => {
  it.each([
    ['/'],
    ['/sign-in'],
    ['/service'],
    ['/service/people'],
    ['/service/calendar/compare'],
    ['/service/sales/new'],
  ])('keeps %s as is', (path) => {
    expect(normalizePath(path)).toBe(path)
  })

  it.each([
    [`/service/people/${UUID}`, '/service/people/:id'],
    [`/service/people/${UUID}/edit`, '/service/people/:id/edit'],
    [`/service/storage/${UUID.toUpperCase()}/write-off`, '/service/storage/:id/write-off'],
    ['/service/sales/42', '/service/sales/:id'],
  ])('replaces record IDs in %s', (path, want) => {
    expect(normalizePath(path)).toBe(want)
  })

  it.each([
    ['/service/people?q=Олена', '/service/people'],
    ['/service/sales?from=2026-12-01#top', '/service/sales'],
    [`/service/people/${UUID}#notes`, '/service/people/:id'],
  ])('drops the query and the hash from %s', (path, want) => {
    expect(normalizePath(path)).toBe(want)
  })
})
