import { describe, expect, it } from 'vitest'
import { formations, getFormationLayout } from './formations'
import { averageRatingOf, pickWorldXi, ratePerformance } from './worldXi'

let uid = 0
/** A player with an overall per position: player('Name', { ST: 90, AML: 88 }). */
const player = (name, positions, fields = {}) => ({
  uid: ++uid,
  name,
  Overall: Math.max(...Object.values(positions)),
  shortPositions: Object.keys(positions),
  roleSpecificOveralls: Object.entries(positions).map(([position, score]) => ({
    roleName: `${position} - Role`,
    score,
  })),
  ...fields,
})
const season = (rating, minutes, fields = {}) => ({
  division: 'Serie A',
  performanceStatsNumeric: { 'Av Rat': rating, Mins: minutes },
  ...fields,
})

const slotsOf = (key) => getFormationLayout(key).flatMap((row) => row.positions)
const names = (xi) => Object.values(xi).map(({ name }) => name)

describe('pickWorldXi', () => {
  it('fills every formation with eleven different players in natural positions', () => {
    const positions = [...'GK DR DL DC WBR WBL DM MR ML MC AMR AML AMC ST'.split(' ')]
    const world = positions.flatMap((position) =>
      [90, 85, 80].map((rating) => player(`${position} ${rating}`, { [position]: rating }))
    )
    for (const key of Object.keys(formations)) {
      const xi = pickWorldXi(world, getFormationLayout(key))
      expect(Object.keys(xi).sort(), key).toEqual(
        slotsOf(key)
          .map(({ id }) => id)
          .sort()
      )
      expect(new Set(Object.values(xi)).size, key).toBe(11)
    }
  })

  it('places players with several positions where the whole team is best', () => {
    const world = [
      player('Both', { ST: 95, AML: 94 }),
      player('Striker', { ST: 93 }),
      player('Winger', { AML: 80 }),
    ]
    const xi = pickWorldXi(world, getFormationLayout('433_wide'))
    expect(xi.AML_433W.name).toBe('Both')
    expect(xi.STC_433W.name).toBe('Striker')
  })

  it('takes two players who share a name', () => {
    const world = [player('Vitinha', { MC: 90 }), player('Vitinha', { ST: 88 })]
    expect(names(pickWorldXi(world, getFormationLayout('433_wide')))).toEqual([
      'Vitinha',
      'Vitinha',
    ])
  })

  it('leaves out slots that nobody can play', () => {
    expect(pickWorldXi([], getFormationLayout('433_wide'))).toEqual({})
    const xi = pickWorldXi([player('Keeper', { GK: 70 })], getFormationLayout('433_wide'))
    expect(Object.keys(xi)).toEqual(['GK_433W'])
  })

  it('goes by average rating for performers, and by overall when level', () => {
    const world = [
      player('Famous', { ST: 95 }, season(6.9, 2000)),
      player('In form', { ST: 75 }, season(7.8, 2000)),
      player('In form too', { ST: 80 }, season(7.8, 2000)),
    ]
    const xi = pickWorldXi(world, getFormationLayout('433_wide'), ratePerformance)
    expect(names(xi)).toEqual(['In form too'])
  })

  it('goes by first-team matches where the save tells them apart', () => {
    const reserve = { attributes: { 'First Team Rating': '6.60' } }
    const world = [
      player('Reserve star', { ST: 60 }, season(7.7, 2000, reserve)),
      player('First team', { ST: 75 }, season(7.1, 2000)),
    ]
    const xi = pickWorldXi(world, getFormationLayout('433_wide'), ratePerformance)
    expect(names(xi)).toEqual(['First team'])
    expect(averageRatingOf(world[0])).toBe(6.6)
    expect(averageRatingOf({ ...world[0], attributes: { 'First Team Rating': '-' } })).toBeNull()
  })
})
