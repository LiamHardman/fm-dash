import { describe, expect, it } from 'vitest'
import { readClubReputations } from './clubStatus.js'

const u32 = (value) => [value & 255, (value >>> 8) & 255, (value >>> 16) & 255, value >>> 24]
// A row: its number, the club's id twice, the kind, 2 bytes, the reputation and filler.
const row = (ordinal, id, reputation, kind = 0x0a) => [
  ...u32(ordinal),
  ...u32(id),
  ...u32(id),
  kind,
  ...[1, 1],
  ...[reputation & 255, reputation >>> 8],
  ...Array(20).fill(1),
]
// The club table has the initial club at 0, and uids that are the id plus one.
const clubs = (...ids) => new Map([[0, 0], ...ids.map((id, index) => [index + 1, id + 1])])
const read = (bytes, index) => Object.fromEntries(readClubReputations(new Uint8Array(bytes), index))

describe('club reputations', () => {
  const lead = Array(50).fill(1)

  it('reads those of the rows, by uid', () => {
    const bytes = [...lead, ...row(1, 700, 9500), ...row(2, 900, 1200), ...row(4, 950, 10000)]
    expect(read(bytes, clubs(700, 900, 950))).toEqual({ 701: 9500, 901: 1200, 951: 10000 })
  })

  it('passes over other places with the id, and clubs without a row or a reputation', () => {
    const elsewhere = [...u32(0), ...u32(700), ...u32(700), 0x0a, ...Array(30).fill(1)]
    const bytes = [
      ...[...lead, ...elsewhere],
      ...row(3, 700, 9500),
      ...row(4, 800, 5000, 0x0b),
      ...row(5, 900, 10001),
      ...row(6, 950, 300),
    ]
    expect(read(bytes, clubs(700, 750, 800, 900, 950))).toEqual({ 701: 9500, 951: 300 })
  })

  it('does not start at a lone place that looks like a row', () => {
    const lone = [...row(1, 700, 2560), ...Array(300 * 1024).fill(1)]
    const bytes = [...lead, ...lone, ...row(5, 700, 9500), ...row(6, 900, 1200)]
    expect(read(bytes, clubs(700, 900))).toEqual({ 701: 9500, 901: 1200 })
  })

  it('finds none without the table', () => {
    expect(
      read(Array(500).fill(1), clubs(...Array.from({ length: 40 }, (_, i) => i + 700)))
    ).toEqual({})
  })
})
