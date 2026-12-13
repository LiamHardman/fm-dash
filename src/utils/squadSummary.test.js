import { describe, expect, it } from 'vitest'
import {
  expiringContracts,
  hasContractDates,
  seasonLeaders,
  squadAvailability,
  squadByTeam,
  squadTotals,
  topProspects,
} from './squadSummary.js'
import { getStarRating } from './starRating.js'

const player = (name, fields = {}, stats = {}) => ({
  name,
  performanceStatsNumeric: stats,
  ...fields,
})

describe('getStarRating', () => {
  it('rates in halves and gives no stars to an unrated team', () => {
    expect([0, undefined, 49, 50, 69, 70, 84, 85].map(getStarRating)).toEqual([
      0, 0, 0, 0.5, 2.5, 3, 4.5, 5,
    ])
  })
})

describe('squadTotals', () => {
  it('sums value and wages and averages only known ages', () => {
    const squad = [
      player('A', { age: 20, transferValueAmount: 1_000_000, wageAmount: 500 }),
      player('B', { age: 30, transferValueAmount: 250_000 }),
      player('C', { age: 0 }),
    ]
    expect(squadTotals(squad)).toEqual({
      size: 3,
      averageAge: 25,
      totalValue: 1_250_000,
      wageBill: 500,
    })
    expect(squadTotals([]).averageAge).toBeUndefined()
  })
})

describe('seasonLeaders', () => {
  it('recovers goal and assist counts from the per-90 figures', () => {
    const squad = [
      // 23 goals in 3000 minutes = 0.69 per 90; 7 assists = 0.21
      player('Striker', {}, { Mins: 3000, 'Gls/90': 0.69, 'Asts/90': 0.21, 'Av Rat': 7.1 }),
      player('Winger', {}, { Mins: 2000, 'Gls/90': 0.9, 'Asts/90': 0.5, 'Av Rat': 7.4 }),
    ]
    expect(seasonLeaders(squad).map(({ key, player: p, value }) => [key, p.name, value])).toEqual([
      ['goals', 'Striker', '23'],
      ['assists', 'Winger', '11'],
      ['rating', 'Winger', '7.40'],
      ['minutes', 'Striker', (3000).toLocaleString()],
    ])
  })

  it('does not let a brief appearance top the average rating', () => {
    const squad = [
      player('Regular', {}, { Mins: 1000, 'Av Rat': 7 }),
      player('Cameo', {}, { Mins: 90, 'Av Rat': 9 }),
    ]
    expect(seasonLeaders(squad).find((l) => l.key === 'rating').player.name).toBe('Regular')
  })

  it('is empty before anyone has played', () => {
    expect(seasonLeaders([player('A', {}, { Mins: 0, 'Gls/90': 0 }), player('B')])).toEqual([])
  })
})

describe('squadAvailability', () => {
  it('groups by flag, best player first, and leaves out empty groups', () => {
    const squad = [
      player('A', { inf: 'Inj, Loa', Overall: 60 }),
      player('B', { inf: 'Inj', Overall: 70 }),
      player('C', { inf: 'Wnt', Overall: 80 }),
    ]
    expect(squadAvailability(squad).map((g) => [g.code, g.players.map((p) => p.name)])).toEqual([
      ['Inj', ['B', 'A']],
      ['Loa', ['A']],
    ])
  })
})

describe('topProspects', () => {
  it('keeps young save players with room to grow, highest PA first', () => {
    const squad = [
      player('Old', { age: 22, saveCa: 100, pa: 200 }),
      player('Good', { age: 19, saveCa: 100, pa: 150 }),
      player('Best', { age: 21, saveCa: 120, pa: 180 }),
      player('Finished', { age: 20, saveCa: 190, pa: 190 }),
      player('Not from a save', { age: 18, pa: 190 }),
    ]
    expect(topProspects(squad).map((p) => p.name)).toEqual(['Best', 'Good'])
    expect(topProspects(squad, 1)).toHaveLength(1)
  })
})

describe('expiringContracts', () => {
  it('lists contracts with a year or less left, soonest first, and skips unknown ones', () => {
    const squad = [
      player('Year', { contractEnd: '2049-06-17', contractDays: 365 }),
      player('Later', { contractEnd: '2049-06-18', contractDays: 366 }),
      player('Unknown'),
      player('Today', { contractEnd: '2048-06-17' }), // the API leaves out 0 days
      player('Soon', { contractEnd: '2048-06-30', contractDays: 13 }),
    ]
    expect(expiringContracts(squad).map((p) => p.name)).toEqual(['Today', 'Soon', 'Year'])
    expect(hasContractDates(squad)).toBe(true)
    expect(hasContractDates([player('Unknown')])).toBe(false)
  })
})

describe('squadByTeam', () => {
  it('splits the first team from the other teams, when the import says', () => {
    const [a, b, c] = [1, 3, 2].map((teamSlot) => player(`Team ${teamSlot}`, { teamSlot }))
    expect(squadByTeam([a, b, c])).toEqual({ firstTeam: [a], others: [b, c] })
    expect(squadByTeam([a])).toBeNull()
    expect(squadByTeam([player('No team')])).toBeNull()
  })
})
