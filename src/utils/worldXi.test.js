import { describe, expect, it } from 'vitest'
import { formations, getFormationLayout } from './formations'
import { pickWorldXi, ratePerformance, regularsOf } from './worldXi'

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
})

describe('regularsOf', () => {
  const st = { ST: 80 }

  it('keeps those of the leagues who played a quarter of the most minutes', () => {
    const world = [
      player('Regular', st, season(7, 2000)),
      player('Enough', st, season(7, 500)),
      player('Cameo', st, season(9, 499)),
      player('Unrated', st, season(undefined, 2000)),
      player('Elsewhere', st, season(9, 9000, { division: 'Liga I' })),
    ]
    expect(regularsOf(world, [{ name: 'Serie A' }]).map(({ name }) => name)).toEqual([
      'Regular',
      'Enough',
    ])
  })

  it('tells leagues that share a name apart by country', () => {
    const world = [
      player('Italian', st, season(7, 900, { basedIn: 'Italy' })),
      player('Brazilian', st, season(7, 900, { basedIn: 'Brazil' })),
    ]
    const leagues = [{ name: 'Serie A', country: 'Italy' }]
    expect(regularsOf(world, leagues).map(({ name }) => name)).toEqual(['Italian'])
  })

  it('keeps everyone rated when the Dataset has no minutes', () => {
    const world = [player('A', st, season(7, undefined)), player('B', st, season(6.5, undefined))]
    expect(regularsOf(world, [{ name: 'Serie A' }])).toHaveLength(2)
  })
})
