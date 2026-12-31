import { describe, expect, it } from 'vitest'
import { readLastContractEnd } from './lastContract.js'

const CLOCK = '2027-01-01'
const date = (day, year) => [day & 255, day >> 8, year & 255, year >> 8]

/** A block as FM writes it, whose last contract ended on the given day of a year. */
const block = (day, year, before = date(1, 2027)) => [
  ...before,
  ...date(77, 2024),
  ...[0, 0, 0xff, 0xff, 0xff, 0xff],
  ...[3, 0, 0, 0, 1, 0xff, 0xff],
  ...new Array(51).fill(0),
  ...date(day, year),
]
const read = (...parts) => {
  const bytes = new Uint8Array(parts.flat())
  return readLastContractEnd(bytes, 0, bytes.length, CLOCK)
}

describe('readLastContractEnd', () => {
  it('reads the date, whatever flags are on its day', () => {
    expect(read([9, 9], block(365, 2025), [7])).toBe('2025-12-31')
    expect(read(block(334 | (9 << 9), 2026))).toBe('2026-11-30')
  })

  it('takes the last block with a date of the past', () => {
    expect(read(block(100, 2025), block(187, 2026), block(100, 2029))).toBe('2026-07-06')
  })

  it('finds nothing in other bytes', () => {
    expect(read(block(1, 1900))).toBeUndefined()
    expect(read(block(100, 2025, [0, 0, 0, 0]))).toBeUndefined()
    expect(read(block(100, 2025).slice(0, -1))).toBeUndefined()
    expect(read(new Array(200).fill(0))).toBeUndefined()
  })
})
