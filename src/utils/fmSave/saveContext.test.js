import { describe, expect, it } from 'vitest'
import { saveContextFromSummary, squadSaveContext } from './saveContext.js'

describe('saveContextFromSummary', () => {
  it('keeps the identity, coverage and warnings of an export summary', () => {
    const context = saveContextFromSummary({
      saveName: 'Career',
      build: '27.0.0+2493426',
      gameDate: '2036-07-01',
      players: 120_000,
      skipped: 4,
      keptGender: 0,
      excludedByGender: 9000,
      withClub: 110_000,
      withDivision: 90_000,
      withWage: 100_000,
      withValue: 101_000,
      withStats: 40_000,
      elapsedMs: 52_000,
      warnings: ['season stats unavailable: x'],
      managedClub: { club: 'Arsenal', division: 'Premier League' },
    })
    expect(context).toEqual({
      saveName: 'Career',
      build: '27.0.0+2493426',
      gameDate: '2036-07-01',
      players: 120_000,
      withClub: 110_000,
      withDivision: 90_000,
      withWage: 100_000,
      withValue: 101_000,
      withStats: 40_000,
      warnings: ['season stats unavailable: x'],
    })
  })

  it('carries the 20 leagues of highest reputation', () => {
    const leagues = Array.from({ length: 30 }, (_, i) => ({ name: `L${i}`, reputation: 190 - i }))
    expect(saveContextFromSummary({ leagues }).leagues).toEqual(leagues.slice(0, 20))
  })

  it('says when only the best players were imported', () => {
    expect(saveContextFromSummary({ players: 12, topPercent: 10, playersInSave: 100 })).toEqual({
      players: 12,
      topPercent: 10,
      playersInSave: 100,
    })
  })

  it('leaves out what the summary lacks', () => {
    expect(saveContextFromSummary({ players: 3, withClub: -1, warnings: [] })).toEqual({
      players: 3,
    })
    expect(saveContextFromSummary(undefined)).toEqual({})
  })
})

describe('squadSaveContext', () => {
  it('carries only the name, build and date, never squad-sized coverage counts', () => {
    const squad = { saveName: 'Career', build: '27.2.0+2531741', gameDate: '2036-07-01', rows: 31 }
    expect(squadSaveContext(squad)).toEqual({
      saveName: 'Career',
      build: '27.2.0+2531741',
      gameDate: '2036-07-01',
    })
  })
})
