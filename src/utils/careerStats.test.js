import { describe, expect, it } from 'vitest'
import { careerCategories, careerStatText, sumSeasons } from './careerStats.js'

const season = (extra, stats) => ({
  apps: 10,
  subs: 1,
  goals: 0,
  assists: 0,
  minutes: 900,
  ratingSum: 700,
  rated: 10,
  stats: { advancedMinutes: 900, xgpHundredths: 0, savesHeld: 0, ...stats },
  ...extra,
})
const text = (key, seasons, per90, isGoalkeeper = true) => {
  const stats = careerCategories(seasons, isGoalkeeper).flatMap((category) => category.stats)
  return careerStatText(
    stats.find((stat) => stat.key === key),
    sumSeasons(seasons),
    per90
  )
}

describe('career stats', () => {
  it('writes a little below zero as zero', () => {
    expect(text('xgpHundredths', [season({}, { xgpHundredths: -3 })], true)).toBe('0.00')
    expect(text('xgpHundredths', [season({}, { xgpHundredths: -30 })], true)).toBe('-0.03')
  })

  it('counts every kind of save against the shots faced', () => {
    const saves = { savesHeld: 5, headersWonOrParried: 3, savesTipped: 2, blocksOrFaced: 16 }
    expect(text('savesHeld', [season({}, saves)])).toBe('10')
    expect(text('savePercentage', [season({}, saves)])).toBe('63%')
  })

  it('gives nothing per 90 from under 90 minutes', () => {
    expect(text('goals', [season({ minutes: 60, goals: 1 })], true)).toBe('–')
    expect(text('goals', [season({ minutes: 60, goals: 1 })])).toBe('1')
  })

  it('leaves seasons without appearances out of whether there are details', () => {
    const unplayed = season({ apps: 0, subs: 0, minutes: 0, stats: undefined })
    expect(text('conceded', [season({}, { conceded: 7 }), unplayed])).toBe('7')
    expect(text('conceded', [season({}, { conceded: 7 }), season({ stats: undefined })])).toBe('–')
  })
})
