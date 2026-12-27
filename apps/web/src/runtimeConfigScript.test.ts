// The container's runtime config script (docker/40-runtime-config.sh): what it
// writes to /config.js and when it stops the container (usage-analytics spec,
// app-configuration spec «Runtime-конфігурація вебзастосунку»).
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { parseConfig } from './config'

const SCRIPT = resolve(__dirname, '../docker/40-runtime-config.sh')

let dir: string
let out: string

beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), 'runtime-config-'))
  out = join(dir, 'config.js')
})
afterEach(() => rmSync(dir, { recursive: true, force: true }))

function run(env: Record<string, string>) {
  return spawnSync('sh', [SCRIPT], {
    env: { PATH: process.env.PATH ?? '/usr/bin:/bin', WEB_CONFIG_JS: out, ...env },
    encoding: 'utf8',
  })
}

/** Evaluates the written config.js the way the browser does. */
function written(): unknown {
  const window: { __APP_CONFIG__?: unknown } = {}
  new Function('window', readFileSync(out, 'utf8'))(window)
  return window.__APP_CONFIG__
}

describe('40-runtime-config.sh', () => {
  it('writes the environment and no analytics by default', () => {
    const r = run({ WEB_ENVIRONMENT: 'staging' })
    expect(r.status).toBe(0)
    expect(written()).toEqual({ environment: 'staging', gaMeasurementId: null })
    expect(parseConfig(written())).toEqual({ environment: 'staging', gaMeasurementId: null })
  })

  it('defaults the environment to production', () => {
    expect(run({}).status).toBe(0)
    expect(written()).toMatchObject({ environment: 'production' })
  })

  it('treats an empty measurement ID as analytics off', () => {
    expect(run({ WEB_GA_MEASUREMENT_ID: '' }).status).toBe(0)
    expect(written()).toMatchObject({ gaMeasurementId: null })
  })

  it('writes a valid measurement ID', () => {
    const r = run({ WEB_ENVIRONMENT: 'production', WEB_GA_MEASUREMENT_ID: 'G-ABC123XYZ' })
    expect(r.status).toBe(0)
    expect(parseConfig(written()).gaMeasurementId).toBe('G-ABC123XYZ')
  })

  it.each(['UA-12345-1', 'g-abc', 'G-abc', 'G-1"};alert(1);//'])(
    'stops the container on measurement ID %s',
    (id) => {
      const r = run({ WEB_GA_MEASUREMENT_ID: id })
      expect(r.status).not.toBe(0)
      expect(r.stderr).toContain('WEB_GA_MEASUREMENT_ID')
    },
  )

  it('stops the container on an unknown environment', () => {
    const r = run({ WEB_ENVIRONMENT: 'qa' })
    expect(r.status).not.toBe(0)
    expect(r.stderr).toContain('WEB_ENVIRONMENT')
  })
})
