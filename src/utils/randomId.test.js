import { afterEach, describe, expect, it, vi } from 'vitest'
import { randomId } from './randomId'

const UUID_V4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

describe('randomId', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('uses crypto.randomUUID when available', () => {
    vi.stubGlobal('crypto', { randomUUID: () => 'native-id' })
    expect(randomId()).toBe('native-id')
  })

  it('builds a v4 UUID outside a secure context, where randomUUID is missing', () => {
    vi.stubGlobal('crypto', {
      getRandomValues: (bytes) => bytes.map((_, i) => i * 17),
    })
    expect(randomId()).toMatch(UUID_V4)
  })

  it('still returns a v4 UUID with no crypto at all', () => {
    vi.stubGlobal('crypto', undefined)
    const a = randomId()
    expect(a).toMatch(UUID_V4)
    expect(randomId()).not.toBe(a)
  })
})
