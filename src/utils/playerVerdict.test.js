import { describe, expect, it } from 'vitest'
import { getVerdict } from './playerVerdict'

const ROLE = 'ST - Poacher - Attack'
const striker = (uid, name, score, extra = {}) => ({
  uid,
  name,
  age: '25',
  roleSpecificOveralls: [{ roleName: ROLE, score }],
  wageAmount: 1000 * uid,
  transferValueAmount: 0,
  ...extra,
})
const goodwin = striker(5, 'Peter Goodwin', 85, {
  age: '31',
  contractEnd: '2054-06-30',
  contractDays: 24,
})
const cuero = striker(3, 'Gustavo Cuero', 83)
const keeper = { uid: 9, name: 'K', roleSpecificOveralls: [], wageAmount: 9000 }
const squad = [cuero, keeper, goodwin]
const verdict = (player, players = squad) => getVerdict(player, ROLE, players, '£')

describe('getVerdict', () => {
  it('places another club’s player in the squad', () => {
    const signing = striker(7, 'New Man', 84, {
      age: '30',
      transferValueAmount: 35_000_000,
      contractEnd: '2055-02-01',
      contractDays: 240,
    })
    expect(verdict(signing)).toEqual({
      headline: 'Would be your 2nd-best Poacher, behind Peter Goodwin (85).',
      detail:
        'Valued at £35M. £7K a week would be your 2nd-highest wage. Contract ends in 7 months. ' +
        "1 year younger than Goodwin. Goodwin's own contract ends within a month.",
    })
  })

  it('tells better, level and only apart, for own players too', () => {
    const headline = (...args) => verdict(...args).headline
    expect(headline(striker(7, 'N', 90))).toBe(
      'Would be your best Poacher, 5 better than Peter Goodwin (85).'
    )
    expect(headline(striker(7, 'N', 85))).toBe(
      'Would be level with Peter Goodwin (85) as your best Poacher.'
    )
    expect(headline(goodwin)).toBe('Your best Poacher, 2 better than Gustavo Cuero (83).')
    expect(headline(cuero)).toBe('Your 2nd-best Poacher, behind Peter Goodwin (85).')
    expect(headline(goodwin, [goodwin, keeper])).toBe('Your only Poacher.')
    expect(headline(cuero, [keeper])).toBe('You have nobody who plays Poacher.')
  })

  it('leaves out what is not known', () => {
    expect(verdict(striker(7, 'N', 80, { wageAmount: 0 })).detail).toBe(
      "6 years younger than Goodwin. Goodwin's own contract ends within a month."
    )
    expect(verdict(cuero).detail).toBe('£3K a week is your 3rd-highest wage.')
  })
})
