import { describe, expect, it } from 'vitest'
import {
  contractMonths,
  contractRangeText,
  monthText,
  surnameOf,
  valueText,
  wageText,
} from './playerFacts'

describe('playerFacts', () => {
  it.each([
    [undefined, ''],
    [{ min: 0, max: 0 }, ''],
    [{ min: 0, max: 6 }, 'up to 6 mo'],
    [{ min: 12, max: 24 }, '1 yr–2 yr'],
    [{ min: 48, max: 0 }, 'over 4 yr'],
  ])('describes the contract limits %j', (limits, text) => {
    expect(contractRangeText(limits)).toBe(text)
  })

  it('shows money as the import had it, and nothing for none', () => {
    const value = (transferValueAmount, transfer_value) =>
      valueText({ transferValueAmount, transfer_value }, '£')
    expect(value(35_000_000, '£35M')).toBe('£35M')
    expect(value(2_000_000, '£1.5M - £2.5M')).toBe('£1.5M - £2.5M')
    expect(value(0, 'Not for Sale')).toBe('Not for Sale')
    expect(value(1500, undefined)).toBe('£1.5K')
    for (const none of ['', '-', '£0', undefined]) expect(value(0, none)).toBe('–')
    expect(wageText({ wageAmount: 475_000, wage: '£475K p/w' }, '£')).toBe('£475K')
    expect(wageText({ wageAmount: 0, wage: '£0 p/w' }, '£')).toBe('–')
  })

  it('reads dates and names', () => {
    expect(monthText('2058-06-30')).toBe('Jun 2058')
    expect(monthText('')).toBe('')
    expect(monthText(undefined)).toBe('')
    expect(contractMonths({ contractEnd: '2054-06-30', contractDays: 24 })).toBe(0)
    expect(contractMonths({ contractEnd: '2055-06-30', contractDays: 389 })).toBe(12)
    expect(contractMonths({})).toBeNull()
    expect(surnameOf({ name: 'Ivar Arnljot Einarsen Hansen' })).toBe('Hansen')
    expect(surnameOf({ name: 'Neco' })).toBe('Neco')
  })
})
