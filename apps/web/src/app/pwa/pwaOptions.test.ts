import { existsSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { pwaOptions } from '../../../pwa.config'
import { theme } from '../../shared/ui/palette'

type RuntimeCaching = NonNullable<NonNullable<typeof pwaOptions.workbox>['runtimeCaching']>[number]

const publicDir = resolve(__dirname, '../../../public')

function handlerFor(url: string): RuntimeCaching['handler'] | undefined {
  const u = new URL(url)
  const rule = pwaOptions.workbox?.runtimeCaching?.find((r) =>
    typeof r.urlPattern === 'function'
      ? r.urlPattern({ url: u, sameOrigin: true, request: new Request(u), event: {} as never })
      : r.urlPattern instanceof RegExp && r.urlPattern.test(url),
  )
  return rule?.handler
}

describe('PWA build options', () => {
  it('waits for the user before activating a new version', () => {
    expect(pwaOptions.registerType).toBe('prompt')
  })

  it('has an installable manifest', () => {
    const m = pwaOptions.manifest
    if (!m) throw new Error('manifest missing')
    expect(m.name).toBeTruthy()
    expect(m.display).toBe('standalone')
    // The installed app opens the workspace; the service page stays in scope.
    expect(m.start_url).toBe('/service')
    expect(m.scope).toBe('/')
    const sizes = (m.icons ?? []).map((i) => i.sizes)
    expect(sizes).toEqual(expect.arrayContaining(['192x192', '512x512']))
    for (const icon of m.icons ?? []) {
      expect(existsSync(resolve(publicDir, icon.src)), icon.src).toBe(true)
    }
  })

  it('never serves /api/ from cache', () => {
    expect(handlerFor('https://zapys.test/api/healthz')).toBe('NetworkOnly')
    expect(handlerFor('https://zapys.test/api/readyz')).toBe('NetworkOnly')
    const denylist = pwaOptions.workbox?.navigateFallbackDenylist ?? []
    expect(denylist.some((re) => re.test('/api/anything'))).toBe(true)
  })

  it('keeps runtime config fresh but available offline', () => {
    expect(pwaOptions.workbox?.globIgnores).toContain('config.js')
    expect(handlerFor('https://zapys.test/config.js')).toBe('NetworkFirst')
  })

  it('precaches the bundled font so it works offline (design-system spec)', () => {
    expect(pwaOptions.workbox?.globPatterns?.join(' ')).toMatch(/woff2/)
  })

  it('takes the manifest colours from the palette', () => {
    expect(pwaOptions.manifest && pwaOptions.manifest.theme_color).toBe(theme.primary)
    expect(pwaOptions.manifest && pwaOptions.manifest.background_color).toBe(theme.bg)
  })
})
