import { describe, expect, it } from 'vitest'
import { ClubIndex } from './clubs.js'

const zeros = (count) => new Array(count).fill(0)
const le32 = (v) => [v & 0xff, (v >>> 8) & 0xff, (v >>> 16) & 0xff, v >>> 24]
const str = (text) => [...le32(text.length), ...new TextEncoder().encode(text)]

// The full finance block of a 27.0 build without any counted rows.
function fullFinance(transfer, wagesPaid, wageBudget) {
  const lengths = [66, 235, 1, 1, 235, 1, 1, 235, 1, 1, 235, 1, 1, 67, 1, 4, 71, 1, 67]
  const block = zeros(lengths.reduce((sum, length) => sum + length))
  block.splice(0, 8, ...le32(900_000), ...le32(transfer))
  block.splice(21, 4, ...le32(wagesPaid))
  block.splice(62, 4, ...le32(wageBudget))
  return [1, ...block]
}
const baseFinance = [0, ...zeros(45)]

const row = (ordinal, name, finance) => [
  0,
  ...le32(7), // nation
  ...[0xff, 0xff, 0xff, 0xff],
  ...le32(7),
  ...le32(7),
  ...zeros(10),
  ...str(name),
  ...str(name),
  ...zeros(9),
  ...finance,
  ...zeros(1 + 1 + 9 + 1 + 1 + 2 + 2 + 2 + 1 + 2),
  ...le32(ordinal),
  ...le32(500 + ordinal * 10), // unique id and its copy
  ...le32(500 + ordinal * 10),
]
const table = (...finances) =>
  new Uint8Array([
    ...new Array(16).fill(1), // zeros would read as a club's ids
    ...le32(finances.length),
    0,
    ...finances.flatMap((finance, i) => row(i, `Club ${i}`, finance)),
    ...zeros(64),
  ])

describe('ClubIndex budgets', () => {
  it('reads what is left of the transfer budget and of the weekly wage budget', () => {
    const { clubs } = ClubIndex.read(
      table(fullFinance(750_000, 30_000, 40_000), fullFinance(-20_000, 9_500, 9_000), baseFinance)
    )
    expect(clubs.map(({ name, budgets }) => [name, budgets])).toEqual([
      ['Club 0', { transfer: 750_000, wage: 10_000 }],
      ['Club 1', { transfer: -20_000, wage: -500 }],
      ['Club 2', undefined],
    ])
  })
})
