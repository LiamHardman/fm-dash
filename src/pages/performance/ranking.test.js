import { describe, expect, it } from 'vitest'
import { CATEGORIES } from './config/categories'
import { createPlayerMatcher } from './positions'
import {
  averagePercentile,
  axisTicks,
  formatStat,
  percentilesByPlayer,
  rankPlayers,
} from './ranking'

const goals = { key: 'Gls/90', unit: '/90' }
const conceded = { key: 'Con/90', unit: '/90', lowerIsBetter: true }
const player = (name, stats) => ({ name, performanceStatsNumeric: { Mins: 900, ...stats } })
const names = (ranked) => ranked.map((entry) => entry.player.name)

describe('performance rankings', () => {
  it('ranks the highest first, or the lowest when lower is better', () => {
    const players = [
      player('a', { 'Gls/90': 0.2, 'Con/90': 2 }),
      player('b', { 'Gls/90': 0.9, 'Con/90': 0 }),
      player('c', { 'Gls/90': 0, 'Con/90': 1 }),
    ]
    expect(names(rankPlayers(players, goals))).toEqual(['b', 'a', 'c'])
    expect(names(rankPlayers(players, conceded))).toEqual(['b', 'c', 'a'])
  })

  it('leaves out players without the stat or without minutes', () => {
    const players = [
      player('no stat', {}),
      player('unused', { Mins: 0, 'Con/90': 0 }),
      player('played', { 'Con/90': 1.5 }),
    ]
    expect(names(rankPlayers(players, conceded))).toEqual(['played'])
  })

  it('gives tied players the same percentile', () => {
    const [low, tiedA, tiedB, high] = [0.1, 0.5, 0.5, 0.9].map((value, i) =>
      player(String(i), { 'Gls/90': value })
    )
    const percentiles = percentilesByPlayer([low, tiedA, tiedB, high], [goals, conceded])
    expect([low, tiedA, tiedB, high].map((p) => percentiles.get(p)['Gls/90'])).toEqual([
      13, 50, 50, 88,
    ])
    expect(percentiles.get(high)).not.toHaveProperty('Con/90')
  })

  it('averages only players who have every stat', () => {
    expect(averagePercentile({ 'Gls/90': 80, 'Con/90': 60 }, [goals, conceded])).toBe(70)
    expect(averagePercentile({ 'Gls/90': 99 }, [goals, conceded])).toBeNull()
  })

  it('formats rates, percentages, counts and gaps', () => {
    expect(formatStat(goals, 0.5)).toBe('0.50')
    expect(formatStat({ unit: '%' }, 37.4)).toBe('37%')
    expect(formatStat({ unit: '' }, 23)).toBe('23')
    expect(formatStat(goals, null)).toBe('–')
  })

  it('picks round axis values inside the bounds', () => {
    expect(axisTicks(0, 1.7)).toEqual([0, 0.5, 1, 1.5])
    expect(axisTicks(3, 3)).toEqual([3])
  })
})

describe('performance categories', () => {
  it('reads crosses attempted under the key the API sends', () => {
    const keys = CATEGORIES.flatMap(({ charts }) => charts.flatMap(({ x, y }) => [x.key, y.key]))
    expect(keys).toContain('CRS A/90')
    expect(keys).not.toContain('Crs A/90')
  })

  it('has a name for every stat', () => {
    for (const { stats, leaders, charts } of CATEGORIES) {
      for (const stat of [...stats, ...leaders, ...charts.flatMap(({ x, y }) => [x, y])]) {
        expect(stat.name, stat.key).toBeTruthy()
      }
    }
  })
})

describe('createPlayerMatcher', () => {
  const winger = { division: 'Serie A', shortPositions: ['MR', 'AMR'] }
  const divisionOf = (p) => p.division

  it('matches position groups and single positions', () => {
    const matches = (positions) => createPlayerMatcher([], positions, divisionOf)(winger)
    expect(matches([])).toBe(true)
    expect(matches(['Attacker'])).toBe(true)
    expect(matches(['Midfielder'])).toBe(true)
    expect(matches(['AMR'])).toBe(true)
    expect(matches(['Defender', 'ST'])).toBe(false)
  })

  it('matches the selected divisions', () => {
    expect(createPlayerMatcher(['Serie A'], [], divisionOf)(winger)).toBe(true)
    expect(createPlayerMatcher(['LaLiga'], [], divisionOf)(winger)).toBe(false)
  })
})
