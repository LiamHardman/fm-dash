import { describe, expect, it } from 'vitest'
import { ageBefore, playerInYear, progressYears, seasonStats } from './playerYears'

const progress = (end, count) => ({ end, snapshots: Array.from({ length: count }, () => []) })

describe('progressYears', () => {
  it('has the years since the player joined, in the month of the save', () => {
    // 21 months up to June 2048: since October 2046.
    expect(progressYears(progress('2048-06', 21))).toEqual([
      { value: '', label: '2048 (now)', month: '2048-06' },
      { value: '2047', label: '2047', month: '2047-06' },
      { value: '2046', label: '2046', month: '2046-10' },
    ])
  })

  it('starts at the first month, also at the turn of a year', () => {
    const months = (end, count) => progressYears(progress(end, count)).map(({ month }) => month)
    expect(months('2048-12', 13)).toEqual(['2048-12', '2047-12'])
    expect(months('2048-01', 13)).toEqual(['2048-01', '2047-01'])
    expect(months('2048-06', 6)).toEqual(['2048-06'])
    expect(progressYears(null)).toEqual([])
  })
})

describe('ageBefore', () => {
  it('is exact for whole years only', () => {
    expect(ageBefore('21', 24)).toBe('19')
    expect(ageBefore('21', 20)).toBe('19–20')
    expect(ageBefore('', 12)).toBe('')
  })
})

describe('seasonStats', () => {
  const season = (year, extra) => ({
    year,
    current: year === 0,
    apps: 10,
    subs: 2,
    goals: 3,
    assists: 1,
    minutes: 900,
    ratingSum: 840,
    rated: 12,
    ...extra,
  })

  it('takes the season that the month is in, over all clubs', () => {
    const seasons = [
      season(2045, { goals: 50 }),
      season(2046),
      season(2046, { goals: 1 }),
      season(2046, { international: true, goals: 90 }),
      season(0, { goals: 70 }),
    ]
    const stats = seasonStats(seasons, '2047-06', '2048-06')
    expect(stats).toEqual({
      Apps: 24,
      Mins: 1800,
      'Gls/90': 0.2,
      'Asts/90': 0.1,
      'Av Rat': 7,
    })
  })

  it('knows when that is still the current season', () => {
    const seasons = [season(2046), season(0, { goals: 7 })]
    expect(seasonStats(seasons, '2047-10', '2048-06')['Gls/90']).toBe(0.7)
    expect(seasonStats(seasons, '2047-06', '2048-06')['Gls/90']).toBeCloseTo(0.3)
    // Already over in the save, whose next season has begun.
    const over = [season(2047, { goals: 9 }), season(0, { goals: 0 })]
    expect(seasonStats(over, '2047-10', '2048-06')['Gls/90']).toBe(0.9)
    expect(seasonStats(null, '2047-06', '2048-06')).toEqual({})
  })
})

describe('playerInYear', () => {
  it('keeps nothing that is only known of today', () => {
    const now = {
      name: 'A',
      age: '21',
      club: 'Loan club',
      parentClub: 'Own club',
      wageAmount: 5,
      saveCa: 150,
      overall: 80,
      attributes: { Pas: '15', 'Av Rat': '7.5' },
      hiddenAttributes: { Loyalty: 9 },
    }
    const ratings = { month: '2047-06', overall: 60, numericAttributes: { Pas: 10 } }
    const player = playerInYear(now, { ratings, seasons: null, end: '2048-06' })
    expect(player).toMatchObject({ name: 'A', age: '20', club: 'Own club', overall: 60 })
    expect(player.attributes).toEqual({})
    for (const key of ['wageAmount', 'saveCa', 'hiddenAttributes', 'parentClub'])
      expect(player[key]).toBeUndefined()
  })
})
