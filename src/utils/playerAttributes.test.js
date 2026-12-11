import { describe, expect, it } from 'vitest'
import { rebuildAttributes, renderStat } from './playerAttributes.js'

describe('renderStat', () => {
  it('renders decimals, percent and commas as the export wrote them', () => {
    expect(renderStat(7.1, { decimals: 2 })).toBe('7.10')
    expect(renderStat(0, { decimals: 2 })).toBe('0.00')
    expect(renderStat(56, { decimals: 0, percent: true })).toBe('56%')
    expect(renderStat(1980, { decimals: 0, commas: true })).toBe('1,980')
    expect(renderStat(1234567.5, { decimals: 1, commas: true })).toBe('1,234,567.5')
    expect(renderStat(-12345, { decimals: 0, commas: true })).toBe('-12,345')
    expect(renderStat(999, { decimals: 0, commas: true })).toBe('999')
    expect(renderStat(1980, { decimals: 0 })).toBe('1980')
  })
})

describe('rebuildAttributes', () => {
  const formats = {
    'Av Rat': { decimals: 2 },
    'Pas %': { decimals: 0, percent: true },
    Mins: { decimals: 0, commas: true },
  }

  it('rebuilds stats with their formats and attributes as integers', () => {
    const player = {
      numericAttributes: { Acc: 12, Pas: 15 },
      performanceStatsNumeric: { 'Av Rat': 6.8, 'Pas %': 81, Mins: 2340 },
    }
    expect(rebuildAttributes(player, formats)).toEqual({
      Acc: '12',
      Pas: '15',
      'Av Rat': '6.80',
      'Pas %': '81%',
      Mins: '2,340',
    })
  })

  it('applies rawAttributes: strings replace, null removes, new keys are added', () => {
    const player = {
      numericAttributes: { Acc: 10, Fin: 0, Pace: 14 },
      performanceStatsNumeric: { Apps: 26, 'Av Rat': 7 },
      rawAttributes: { Acc: '8-12', Fin: '-', Apps: '22 (4)', 'Left Foot': 'Strong', Pace: null },
    }
    expect(rebuildAttributes(player, formats)).toEqual({
      Acc: '8-12',
      Fin: '-',
      Apps: '22 (4)',
      'Av Rat': '7.00',
      'Left Foot': 'Strong',
    })
  })

  it('lets a numeric attribute win over a stat of the same key, as the server does', () => {
    const player = { numericAttributes: { X: 3 }, performanceStatsNumeric: { X: 3.5 } }
    expect(rebuildAttributes(player, { X: { decimals: 1 } })).toEqual({ X: '3' })
  })

  it('falls back to String(v) for a stat without a format', () => {
    expect(rebuildAttributes({ performanceStatsNumeric: { Gls: 4 } }, undefined)).toEqual({
      Gls: '4',
    })
  })
})
