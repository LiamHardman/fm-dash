import { describe, expect, it } from 'vitest'
import { statLine } from './fmSave/seasonStats'
import {
  ageBefore,
  agesIn,
  playerInYear,
  progressYears,
  SEASON_STAT_KEYS,
  seasonStats,
} from './playerYears'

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

describe('detailed season stats', () => {
  const season = (stats, extra) => ({
    year: 2046,
    apps: 9,
    subs: 1,
    goals: 4,
    assists: 0,
    minutes: 900,
    ratingSum: 700,
    rated: 10,
    stats: { ...statLine({ possessionLost: 50 }), advancedMinutes: 900, ...stats },
    ...extra,
  })
  const statsOf = (rows, isGoalkeeper) => seasonStats(rows, '2047-06', '2049-06', isGoalkeeper)

  it('has those of an import, under the same keys', () => {
    const stats = statsOf([
      season({
        passesAttempted: 400,
        passesCompleted: 300,
        keyPasses: 20,
        shots: 10,
        foulsAgainst: 7,
      }),
    ])
    expect(stats).toMatchObject({
      Apps: 10,
      Mins: 900,
      'Pas %': 75,
      'Ps A/90': 40,
      'K Ps/90': 2,
      'Conv %': 40,
      FA: 7,
    })
    for (const key of Object.keys(stats)) expect(SEASON_STAT_KEYS.has(key)).toBe(true)
  })

  it('goes by the minutes of the matches that have advanced stats', () => {
    const half = season({ interceptions: 10, shots: 20, advancedMinutes: 450 })
    expect(statsOf([half])).toMatchObject({ 'Int/90': 2, 'Shot/90': 2 })
    const none = statsOf([season({ shots: 20, advancedMinutes: 0 })])
    expect(none['Int/90']).toBeUndefined()
    expect(none['Shot/90']).toBe(2)
  })

  it('has the saves of a goalkeeper', () => {
    const rows = [season({ savesHeld: 30, savesTipped: 10, blocksOrFaced: 50, conceded: 10 })]
    expect(statsOf(rows, true)).toMatchObject({ 'Sv %': 80, 'Con/90': 1 })
  })

  it('leaves them out when one of the clubs has none', () => {
    const stats = statsOf([season({ shots: 10 }), season({}, { stats: undefined })])
    expect(stats['Shot/90']).toBeUndefined()
    expect(stats.Mins).toBe(1800)
  })
})

describe('agesIn', () => {
  it('has the age in each year', () => {
    expect(agesIn('21', progressYears(progress('2048-06', 21)))).toEqual(['21', '20', '19–20'])
  })
})

describe('playerInYear', () => {
  it('keeps the facts of today that the save has none of then, but no comparisons', () => {
    const now = {
      name: 'A',
      age: '21',
      club: 'Loan club',
      parentClub: 'Own club',
      wageAmount: 5,
      saveCa: 150,
      overall: 80,
      attributes: { Pas: '15', 'Av Rat': '7.5', 'Left Foot': '12' },
      hiddenAttributes: { Loyalty: 9 },
      performancePercentiles: { Global: {} },
    }
    const ratings = { month: '2047-06', overall: 60, numericAttributes: { Pas: 10 } }
    const player = playerInYear(now, { ratings, seasons: null, end: '2048-06' })
    expect(player).toMatchObject({ name: 'A', age: '20', overall: 60 })
    expect(player.attributes).toEqual({ Pas: 10, 'Left Foot': '12' })
    for (const key of ['club', 'parentClub', 'wageAmount', 'saveCa', 'hiddenAttributes'])
      expect(player[key]).toEqual(now[key])
    expect(player.caIsEstimate).toBeUndefined()
    expect(player.performancePercentiles).toBeUndefined()

    const estimated = { ...ratings, saveCaEstimate: 120 }
    expect(playerInYear(now, { ratings: estimated, seasons: null, end: '2048-06' })).toMatchObject({
      saveCa: 120,
      caIsEstimate: true,
    })
  })
})
