import { describe, expect, it } from 'vitest'
import { ContractDecoder, selectInEffect } from './contracts.js'

const record = (fields) => ({ hasTerms: true, wage: 1000, ...fields })

describe('selectInEffect', () => {
  const clock = '2036-07-01'

  it("prefers the running contract at the player's own club", () => {
    const own = record({ clubUid: 1, start: '2034-07-01', end: '2038-06-30', wage: 50 })
    const parent = record({ clubUid: 2, start: '2035-07-01', end: '2039-06-30', wage: 90 })
    expect(selectInEffect([parent, own], 1, clock)).toBe(own)
  })

  it('falls back to the latest started contract', () => {
    const old = record({ clubUid: 3, start: '2030-07-01', end: '2033-06-30' })
    const recent = record({ clubUid: 4, start: '2035-01-01', end: '2037-06-30' })
    expect(selectInEffect([old, recent], undefined, clock)).toBe(recent)
  })

  it('ignores contracts that start after the clock or have no terms', () => {
    const future = record({ clubUid: 1, start: '2037-01-01', end: '2040-06-30' })
    const noTerms = record({ clubUid: 1, start: '2035-01-01', hasTerms: false })
    expect(selectInEffect([future, noTerms], 1, clock)).toBeUndefined()
  })
})

describe('currentLoan', () => {
  const clock = '2036-07-01'
  const TAG_AT = 100
  // A loan block ending on day `day` (1-based) of `year`, before a record at TAG_AT.
  function loanBlock(day, year, marker = 0xffffffff) {
    const bytes = new Uint8Array(200)
    const view = new DataView(bytes.buffer)
    const block = TAG_AT - 66
    view.setUint32(block + 24, marker, true)
    view.setUint16(block + 28, day, true)
    view.setUint16(block + 30, year, true)
    return bytes
  }
  const loanRecord = record({
    clubUid: 1,
    start: '2036-01-10',
    hasTerms: false,
    tagOffset: TAG_AT,
  })
  const decoder = new ContractDecoder(undefined, clock)

  it('gives the parent club and the end of a running loan', () => {
    const loan = decoder.currentLoan(loanBlock(150, 2037), [loanRecord], 2, 1)
    expect(loan).toEqual({ parentClubUid: 2, end: expect.stringMatching(/^2037-05-/) })
  })

  it('is undefined without a running loan', () => {
    const bytes = loanBlock(150, 2037)
    // Contracted to the club they play for.
    expect(decoder.currentLoan(bytes, [loanRecord], 1, 1)).toBeUndefined()
    // The loan is over, or the block isn't a loan's.
    expect(decoder.currentLoan(loanBlock(150, 2036), [loanRecord], 2, 1)).toBeUndefined()
    expect(decoder.currentLoan(loanBlock(150, 2037, 7), [loanRecord], 2, 1)).toBeUndefined()
    // The latest record at the club has terms: a move, not a loan.
    const signed = record({ clubUid: 1, start: '2036-06-01', tagOffset: TAG_AT })
    expect(decoder.currentLoan(bytes, [loanRecord, signed], 2, 1)).toBeUndefined()
  })
})
