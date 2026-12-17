import { describe, expect, it } from 'vitest'
import { detectOs } from './platform'

describe('detectOs', () => {
  it.each([
    [{ userAgentData: { platform: 'Windows' } }, 'windows'],
    [{ userAgentData: { platform: 'macOS' } }, 'mac'],
    [{ platform: 'Win32' }, 'windows'],
    [{ platform: 'MacIntel' }, 'mac'],
    [{ platform: 'Linux x86_64' }, null],
    [{ platform: 'iPhone' }, null],
    [{ userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)' }, 'windows'],
    [undefined, null],
  ])('%j -> %s', (nav, os) => {
    expect(detectOs(nav ?? {})).toBe(os)
  })
})
