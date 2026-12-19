// scripts/fm-save-export.mjs: the headless save export. Decoding itself is covered by the
// parser's own tests (and realSave.manual.test.js); these pin the script's contract.
// With FM27_SAVE set, the last case runs the whole export on that real save.

import { spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { gunzipSync } from 'node:zlib'
import { afterEach, describe, expect, it } from 'vitest'
import { CSV_HEADERS } from './exportCsv.js'
import { buildSave } from './testing/buildSave.js'

// Vitest runs from the repository root (jsdom's import.meta.url is not a file URL).
const script = resolve('scripts/fm-save-export.mjs')
const run = (...args) => spawnSync(process.execPath, [script, ...args], { encoding: 'utf8' })

const u32 = (value) => {
  const out = new Uint8Array(4)
  new DataView(out.buffer).setUint32(0, value, true)
  return out
}
const lengthPrefixed = (value) => {
  const bytes = new TextEncoder().encode(value)
  return new Uint8Array([...u32(bytes.length), ...bytes])
}

let dir
const tempDir = () => {
  dir = mkdtempSync(join(tmpdir(), 'fm-save-export-'))
  return dir
}
afterEach(() => {
  if (dir) rmSync(dir, { recursive: true, force: true })
  dir = undefined
})

describe('fm-save-export script', () => {
  it('prints usage and exits 2 without a save', () => {
    const result = run()
    expect(result.status).toBe(2)
    expect(result.stderr).toContain('usage:')
  })

  it('exits 3 for a file it cannot open', () => {
    const result = run(join(tempDir(), 'missing.fm'), '--out', dir)
    expect(result.status).toBe(3)
  })

  it('refuses a save from another game version with exit 3', () => {
    const out = tempDir()
    const save = join(out, 'fm26.fm')
    const summary = new Uint8Array([...new Uint8Array(8), ...lengthPrefixed('26.3.0+1234')])
    writeFileSync(save, buildSave([['save_game_summary', summary]]))
    const result = run(save, '--out', out)
    expect(result.status).toBe(3)
    expect(result.stderr).toContain('only Football Manager 27 saves are supported')
    expect(existsSync(join(out, 'players.csv.gz'))).toBe(false)
  })

  it('will not overwrite earlier output without --overwrite', () => {
    const out = tempDir()
    writeFileSync(join(out, 'players.csv.gz'), 'earlier')
    const result = run(join(out, 'any.fm'), '--out', out)
    expect(result.status).toBe(6)
    expect(readFileSync(join(out, 'players.csv.gz'), 'utf8')).toBe('earlier')
  })

  it.skipIf(!process.env.FM27_SAVE)(
    'exports a real save as CSV plus a Save context',
    () => {
      const out = tempDir()
      const result = run(process.env.FM27_SAVE, '--out', out)
      expect(result.status, result.stderr).toBe(0)
      const printed = JSON.parse(result.stdout)
      const csv = gunzipSync(readFileSync(join(out, 'players.csv.gz'))).toString('utf8')
      expect(csv.slice(0, csv.indexOf('\n'))).toBe(CSV_HEADERS.join(';'))
      const context = JSON.parse(readFileSync(join(out, 'save-context.json'), 'utf8'))
      expect(context.gameDate).toMatch(/^\d{4}-\d{2}-\d{2}$/)
      expect(context.players).toBe(printed.summary.players)
    },
    600_000
  )
})
