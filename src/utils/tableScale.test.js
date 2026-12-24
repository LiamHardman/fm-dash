import { describe, expect, it } from 'vitest'
import { clampTableSize, tableScale } from './tableScale'

describe('tableScale', () => {
  it('keeps the normal size up to 1080p', () => {
    expect(tableScale(0, 0)).toBe(1)
    expect(tableScale(1640, 950)).toBe(1)
  })

  it('grows with the resolution', () => {
    expect(tableScale(2280, 1310)).toBe(1.2) // 1440p
    expect(tableScale(2784, 1561)).toBe(1.5) // 4K with 125% display scaling
    expect(tableScale(3550, 1951)).toBe(1.85) // 4K
  })

  it('needs room in both directions', () => {
    expect(tableScale(3160, 1310)).toBe(1.25) // ultrawide
    expect(tableScale(1200, 1951)).toBe(1) // narrow table on a 4K monitor
  })

  it('stops growing at twice the size', () => {
    expect(tableScale(7000, 4000)).toBe(2)
  })
})

describe('clampTableSize', () => {
  it('reads a stored size and keeps it in range', () => {
    expect(clampTableSize('120')).toBe(120)
    expect(clampTableSize(10)).toBe(50)
    expect(clampTableSize(900)).toBe(150)
  })

  it('falls back to the default without a usable size', () => {
    expect(clampTableSize(null)).toBe(100)
    expect(clampTableSize('big')).toBe(100)
  })
})
