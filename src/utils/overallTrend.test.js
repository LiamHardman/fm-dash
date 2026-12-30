import { describe, expect, it } from 'vitest'
import { trendChange, trendSummary } from './overallTrend'

describe('overall trends', () => {
  it('has a change only with more than one month', () => {
    expect(trendChange([70.1, 71.4])).toBe(1.3)
    expect(trendChange([70, 70])).toBe(0)
    expect(trendChange([70])).toBeUndefined()
    expect(trendChange(undefined)).toBeUndefined()
  })

  it('names the months across a new year, and says when a player got worse', () => {
    expect(trendSummary([74.5, 74, 73], '2048-01')).toBe(
      'Overall 74.5 to 73 (−1.5), Nov 2047 to Jan 2048'
    )
  })

  it('tells a rise and fall back from no change', () => {
    expect(trendSummary([70, 71, 70], '2048-06')).toBe('Overall 70 to 70 (0), Apr 2048 to Jun 2048')
  })
})
