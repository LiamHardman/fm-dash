import { describe, expect, it } from 'vitest'
import { ATTRIBUTE_NAMES } from './attributeInfo.js'
import { HISTORY_ATTRIBUTE_KEYS } from './fmSave/attributeHistory.js'
import { scaleAttribute } from './fmSave/layout.js'
import {
  changeOf,
  changeText,
  inPeriod,
  progressPeriods,
  progressSeries,
  shownValue,
} from './playerProgress.js'

describe('playerProgress', () => {
  it('knows every attribute that a save sends', () => {
    const snapshots = [HISTORY_ATTRIBUTE_KEYS.map((_, i) => i + 1)]
    const { values } = progressSeries({
      attributes: HISTORY_ATTRIBUTE_KEYS,
      end: '2048-06',
      snapshots,
    })
    expect(Object.keys(values).sort()).toEqual(Object.keys(ATTRIBUTE_NAMES).sort())
    expect(values.OtB).toEqual([HISTORY_ATTRIBUTE_KEYS.indexOf('off_the_ball') + 1])
  })

  it('dates the snapshots back from the newest', () => {
    const series = progressSeries({
      attributes: ['pace', 'unheard_of'],
      end: '2048-02',
      snapshots: [
        [50, 1],
        [51, 1],
        [52, 1],
      ],
    })
    expect(series).toEqual({
      months: ['Dec 2047', 'Jan 2048', 'Feb 2048'],
      values: { Pac: [50, 51, 52] },
    })
  })

  it('offers the periods shorter than what there is', () => {
    const labels = (count) =>
      progressPeriods(['Feb 2038', ...Array(count - 1).fill('')]).map(({ label }) => label)
    expect(labels(3)).toEqual(['Since Feb 2038'])
    expect(labels(13)).toEqual(['Since Feb 2038'])
    expect(labels(14)).toEqual(['1 year', 'Since Feb 2038'])
    expect(labels(125)).toEqual(['1 year', '3 years', '5 years', 'Since Feb 2038'])
  })

  it('compares with the same month a year before', () => {
    const months = Array.from({ length: 30 }, (_, i) => i)
    expect(inPeriod(months, '12')).toEqual(months.slice(17))
    expect(inPeriod(months, 'all')).toBe(months)
  })

  it('gives the values shown and the exact change', () => {
    expect(changeOf([68, 60, 72])).toEqual({ from: 14, to: 14, change: 0.8 })
    expect([0.8, -0.6, 0].map(changeText)).toEqual(['+0.8', '−0.6', '0'])
    for (let raw = 1; raw <= 100; raw++) expect(shownValue(raw)).toBe(scaleAttribute(raw))
  })
})
