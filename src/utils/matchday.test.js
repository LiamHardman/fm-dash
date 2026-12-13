import { describe, expect, it } from 'vitest'
import {
  isFullTeam,
  matchdaySquad,
  rankFormations,
  readiness,
  substitutes,
  unavailableReason,
} from './matchday.js'

let uid = 0
const player = (position, overall, extra = {}) => ({
  uid: ++uid,
  name: `${position} ${uid}`,
  shortPositions: [position],
  Overall: overall,
  roleSpecificOveralls: [{ roleName: `${position} - Generic`, score: overall }],
  condition: 100,
  sharpness: 100,
  ...extra,
})
// Exactly the players a 4-4-2 needs, so nobody else can cover a gap.
const squad442 = () =>
  ['GK', 'DR', 'DL', 'DC', 'DC', 'MR', 'ML', 'MC', 'MC', 'ST', 'ST'].map((p) => player(p, 70))
const names = ({ starters }) => starters.map((starter) => starter.player.name)

describe('matchday', () => {
  it('leaves out injured, suspended and tired players, and says why', () => {
    expect(unavailableReason(player('ST', 70, { inf: 'Inj, Loa' }))).toBe('Injured')
    expect(unavailableReason(player('ST', 70, { inf: 'Sus' }))).toBe('Suspended')
    expect(unavailableReason(player('ST', 70, { condition: 69 }))).toContain('69%')
    expect(unavailableReason(player('ST', 70, { condition: 70, inf: 'Loa' }))).toBeNull()
    expect(unavailableReason(player('ST', 70, { condition: undefined }))).toBeNull()

    const star = player('ST', 95, { inf: 'Inj' })
    const { available, unavailable } = matchdaySquad([...squad442(), star])
    expect(unavailable).toEqual([{ player: star, reason: 'Injured' }])
    expect(names(rankFormations(available)[0])).not.toContain(star.name)
  })

  it('lowers ability for condition and sharpness, and for neither when unknown', () => {
    expect(readiness({ condition: 100, sharpness: 100 })).toBe(1)
    expect(readiness({})).toBe(1)
    expect(readiness({ condition: 80, sharpness: 100 })).toBeCloseTo(0.9)
    expect(readiness({ condition: 100, sharpness: 50 })).toBeCloseTo(0.9)
  })

  it('starts a fresh player over a slightly better tired one', () => {
    const tired = player('GK', 80, { condition: 75, sharpness: 60 })
    const squad = [...squad442(), tired]
    const keeperOf = (players) =>
      rankFormations(players)[0].starters.find(({ role }) => role === 'GK').player
    expect(keeperOf(squad)).not.toBe(tired)
    expect(keeperOf([...squad442(), { ...tired, condition: 100, sharpness: 100 }]).name).toBe(
      tired.name
    )
  })

  it('ranks formations that can field 11 above those that cannot', () => {
    const ranked = rankFormations(squad442())
    expect(isFullTeam(ranked[0])).toBe(true)
    const sizes = ranked.map(({ starters }) => starters.length)
    expect(sizes).toEqual([...sizes].sort((a, b) => b - a))
    for (const formation of ranked) {
      expect(new Set(names(formation)).size).toBe(formation.starters.length)
    }
  })

  it('has nothing to offer without players', () => {
    expect(rankFormations([])).toEqual([])
  })

  it('names a bench from the players left, with one goalkeeper', () => {
    const starting = squad442()
    const extras = [player('MC', 90), player('GK', 40), player('GK', 50), player('ST', 60)]
    const starters = starting.map((p) => ({ player: p }))
    const bench = substitutes([...starting, ...extras], starters)
    expect(bench.map(({ player: p }) => p.Overall)).toEqual([50, 90, 60])
  })
})
