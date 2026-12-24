import { describe, expect, it } from 'vitest'
import { formatStat, getPerformanceColumns, getStat } from './performanceStats'

describe('performanceStats', () => {
  it('reads numbers, or the text of an export', () => {
    expect(
      getStat({ performanceStatsNumeric: { Mins: 900 }, attributes: { Mins: '1' } }, 'Mins')
    ).toBe(900)
    expect(getStat({ attributes: { Mins: '2,340' } }, 'Mins')).toBe(2340)
    expect(getStat({ attributes: { 'Pas %': '81%' } }, 'Pas %')).toBe(81)
    expect(getStat({ attributes: { 'Gls/90': '-' } }, 'Gls/90')).toBeNull()
    expect(getStat({}, 'Gls/90')).toBeNull()
  })

  it('formats each kind of stat', () => {
    expect(formatStat('Mins', 4680)).toBe('4,680')
    expect(formatStat('Sv %', 82.6)).toBe('83%')
    expect(formatStat('xG/90', 0.4)).toBe('0.40')
    expect(formatStat('Dist/90', 11.24)).toBe('11.2')
    expect(formatStat('xG/90', null)).toBe('–')
  })

  it('shows only the stats a player has, by position', () => {
    const player = {
      performanceStatsNumeric: { 'Gls/90': 0.4, 'Con/90': 1, 'Clean Sheets': 3, Mins: 90 },
    }
    const shown = (isGoalkeeper) =>
      getPerformanceColumns(player, isGoalkeeper)
        .flat()
        .map(({ name, stats }) => [name, ...stats.map(({ key }) => key)])
    expect(shown(false)).toEqual([
      ['Attacking', 'Gls/90'],
      ['General', 'Mins'],
    ])
    expect(shown(true)).toEqual([
      ['Shot stopping', 'Con/90', 'Clean Sheets'],
      ['General', 'Mins'],
    ])
    const [[{ stats }]] = getPerformanceColumns(player, true)
    expect(stats.map(({ lowerIsBetter }) => lowerIsBetter)).toEqual([true, false])
  })
})
