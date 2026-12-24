import { describe, expect, it } from 'vitest'
import { HIDDEN_ATTRIBUTES } from './hiddenAttributes.js'
import { createPlayerFilter, FM_ATTRIBUTE_KEYS } from './playerFilter.js'
import { sortPlayers } from './playerSorting.js'
import { describeBound, statColumn, statForKey, statGroupsOf } from './statCatalogue.js'

const attributes = Object.fromEntries(FM_ATTRIBUTE_KEYS.map((key) => [key, '12']))
const player = (fields) => ({
  Overall: 70,
  pac: 60,
  ca: 120,
  attributes,
  numericAttributes: {},
  performanceStatsNumeric: {},
  ...fields,
})
const keysOf = (players) => statGroupsOf(players).flatMap(({ stats }) => stats.map((s) => s.key))

describe('statGroupsOf', () => {
  it('lists every stat that a player has, whatever it is called', () => {
    const everything = player({
      pa: 150,
      div: 50,
      condition: 90,
      hiddenAttributes: Object.fromEntries(HIDDEN_ATTRIBUTES.map((name) => [name, 10])),
      numericAttributes: { Fin: 12, 'Brand New': 9 },
      performanceStatsNumeric: { 'xG/90': 0.4, 'Con/90': 1.1, 'Unheard Of': 3 },
    })
    const stats = statGroupsOf([everything], { showHidden: true }).flatMap((group) => group.stats)
    const fields = new Set(stats.map(({ field }) => field))
    const expected = [
      ...['Overall', 'pac', 'ca', 'pa', 'div', 'condition'],
      ...FM_ATTRIBUTE_KEYS.map((key) => `attribute:${key}`),
      'attribute:Brand New',
      ...HIDDEN_ATTRIBUTES.map((name) => `hidden:${name}`),
      ...['stat:xG/90', 'stat:Con/90', 'stat:Unheard Of'],
    ]
    expect(expected.filter((field) => !fields.has(field))).toEqual([])
    // Each is one filter, and each filter finds its stat again, as a saved search does.
    expect(new Set(stats.map(({ key }) => key)).size).toBe(stats.length)
    for (const stat of stats) expect(statForKey(stat.key).field).toBe(stat.field)
  })

  it('leaves out what no player has', () => {
    expect(keysOf([player()])).not.toContain('minPA')
    expect(keysOf([player()])).not.toContain('minHiddenConsistency')
  })

  it('lists hidden attributes only when they are shown', () => {
    const players = [player({ hiddenAttributes: { Consistency: 10 } })]
    expect(keysOf(players)).not.toContain('minHiddenConsistency')
    expect(statGroupsOf(players, { showHidden: true }).map(({ name }) => name)).toContain('Hidden')
  })

  it('scales a match stat to its usual values, not to an outlier', () => {
    const players = Array.from({ length: 1000 }, (_, index) =>
      player({ performanceStatsNumeric: { 'xG/90': index === 0 ? 30 : (index % 60) / 100 } })
    )
    const { stats } = statGroupsOf(players).find(({ name }) => name === 'Match stats: Attacking')
    expect(stats[0]).toMatchObject({ low: 0, high: 0.6, step: 0.01 })
  })
})

describe('every listed stat', () => {
  const better = player({
    ...{ Overall: 80, pac: 80, sho: 80, pas: 80, dri: 80, def: 80, phy: 80, gk: 80, div: 80 },
    ...{ han: 80, ref: 80, kic: 80, spd: 80, pos: 80, totalStats: 480, mbr: 80, ca: 150, pa: 160 },
    ...{ condition: 90, sharpness: 90 },
    hiddenAttributes: Object.fromEntries(HIDDEN_ATTRIBUTES.map((name) => [name, 10])),
    numericAttributes: { 'Brand New': 9 },
    performanceStatsNumeric: { 'xG/90': 0.4, 'Con/90': 1.1, 'xGP/90': -0.2 },
  })
  // As the store lists a player: a missing rating is 0, other stats are absent.
  const ratings = ['Overall', 'pac', 'sho', 'pas', 'dri', 'def', 'phy', 'gk', 'div', 'han', 'ref']
  const without = {
    ...Object.fromEntries(
      [...ratings, 'kic', 'spd', 'pos', 'totalStats', 'mbr', 'ca'].map((field) => [field, 0])
    ),
    numericAttributes: {},
    performanceStatsNumeric: {},
  }
  const options = { hiddenAttributesAvailable: true, paAvailable: true }

  it.each(
    statGroupsOf([better], { showHidden: true }).flatMap(({ stats }) =>
      stats.map((stat) => [stat.key, stat])
    )
  )('filters and sorts by %s', (key, stat) => {
    const value = stat.read(better)
    const beyond = stat.bound === 'max' ? value - 0.1 : value + 0.1
    expect(createPlayerFilter({ [key]: value }, options)(better)).toBe(true)
    expect(createPlayerFilter({ [key]: beyond }, options)(better)).toBe(false)
    expect(createPlayerFilter({ [key]: value }, options)(without)).toBe(false)
    const { field } = statColumn(stat)
    expect(sortPlayers([without, better], { field, direction: 'desc' })[0]).toBe(better)
  })
})

it('describes minimums and maximums', () => {
  expect(describeBound(statForKey('minFin'), 15)).toBe('Finishing ≥ 15')
  expect(describeBound(statForKey('maxHiddenDirtiness'), 8)).toBe('Dirtiness ≤ 8')
  expect(describeBound(statForKey('maxStat:Con/90'), 1)).toBe('Goals conceded per 90 ≤ 1')
  expect(statForKey('minSalary')).toBeUndefined()
})
