import { describe, expect, it } from 'vitest'
import { computeSquadComposition } from '../../composables/useBestXI'
import { contractDaysOf, contractText } from '../../utils/playerFacts'
import {
  countPlayers,
  defaultNeed,
  depthNote,
  describeRelaxations,
  feeOf,
  findClubPlayers,
  limitSteps,
  needToQuery,
  queryToNeed,
  signed,
  squadDepth,
  squadStrip,
} from './need'

const player = (name, rating, extra = {}) => ({
  uid: name,
  name,
  club: 'Lazio',
  age: 25,
  Overall: rating,
  shortPositions: ['ST'],
  roleSpecificOveralls: [{ roleName: 'ST - Poacher - Attack', score: rating }],
  transferValueAmount: 1e6,
  transfer_value: '£1M',
  wageAmount: 1000,
  wage: '£1K p/w',
  pac: 70,
  ...extra,
})
const need = (changes) => ({ ...defaultNeed(), position: 'ST', ...changes })

describe('facts', () => {
  it('tells a free agent, a set fee and an unknown fee apart', () => {
    expect(feeOf({ club: '' })).toBe(0)
    expect(feeOf({ club: 'Free Agents FC', transferValueAmount: 5 })).toBe(5)
    expect(feeOf({ club: 'Roma', transferValueAmount: 0, transfer_value: '£0' })).toBe(0)
    expect(feeOf({ club: 'Roma', transferValueAmount: 0, transfer_value: '' })).toBeNull()
    expect(
      feeOf({ club: 'Roma', transferValueAmount: 0, transfer_value: 'Not for Sale' })
    ).toBeNull()
  })

  it('reads a contract that ends today, which the server sends without days', () => {
    expect(contractDaysOf({ contractEnd: '2054-06-30' })).toBe(0)
    expect(contractDaysOf({})).toBeNull()
  })

  it('writes contracts, differences and counts', () => {
    expect([null, 1, 24, 365, 730, 1000].map(contractText)).toEqual([
      '–',
      '1 day',
      '24 days',
      '12 mo',
      '2 yr',
      '2.7 yr',
    ])
    expect([3, 0, -4].map(signed)).toEqual(['+3', '0', '−4'])
    expect(countPlayers(1, 'ST')).toBe('1 striker')
    expect(countPlayers(2, null)).toBe('2 players')
  })
})

it('words the changes that would find someone', () => {
  const found = describeRelaxations([
    { key: 'gain', count: 1 },
    { key: 'fee', count: 3 },
  ])
  expect(found).toEqual([
    { label: 'a smaller improvement', change: { gain: -10 }, count: 1 },
    { label: 'any fee', change: { fee: null }, count: 3 },
  ])
})

describe('the squad', () => {
  const layout = [
    {
      positions: [
        { id: 'S1', role: 'ST (C)' },
        { id: 'S2', role: 'ST (C)' },
      ],
    },
    { positions: [{ id: 'G', role: 'GK' }] },
  ]
  const lineup = (squad) => ({
    squad,
    layout,
    composition: computeSquadComposition(squad, layout).squadComposition,
  })
  const strikers = [90, 88, 70, 65, 60, 55, 50].map((rating) => player(`S${rating}`, rating))
  const summary = (entries) => entries.map(({ player: { name }, rating }) => [name, rating])

  it('lists starters, cover and the rest', () => {
    const depth = squadDepth(lineup(strikers), 'ST')
    expect(summary(depth.starters)).toEqual([
      ['S90', 90],
      ['S88', 88],
    ])
    expect(depth.cover).toHaveLength(4)
    expect(summary(depth.others)).toEqual([['S50', 50]])
    expect(depthNote(depth)).toBe('Cover is 18 worse')
  })

  it('puts the position with the weakest starter first, an empty one before all', () => {
    const strip = squadStrip(lineup(strikers))
    expect(strip.map(({ position, note }) => [position, note])).toEqual([
      ['GK', 'Nobody plays here'],
      ['ST', 'Cover is 18 worse'],
    ])
  })

  it('warns of a contract before anything else', () => {
    const [first, second] = strikers
    const expiring = { ...first, name: 'Leigh Goodwin', age: 31, contractDays: 24 }
    expect(depthNote(squadDepth(lineup([expiring, second]), 'ST'))).toBe(
      'Goodwin, 31, has 24 days left'
    )
    expect(depthNote(squadDepth(lineup([first, second]), 'ST'))).toBe('No cover')
  })

  it('finds a club by division when several share the name', () => {
    const players = [
      player('a', 1, { club: 'Nacional', division: 'Liga' }),
      player('b', 1, { club: 'Nacional', division: '' }),
    ]
    expect(findClubPlayers(players, 'Nacional', 'Liga').map((p) => p.name)).toEqual(['a'])
    expect(findClubPlayers(players, 'Nacional', 'Renamed')).toHaveLength(2)
    expect(findClubPlayers(players, '', '')).toEqual([])
  })
})

describe('limits and links', () => {
  it('makes round steps up to the maximum', () => {
    expect(limitSteps(4e6, 1e6)).toEqual([0, 1e6, 2e6, 3e6])
    expect(limitSteps(0, 1000)).toEqual([0])
  })

  it('survives a round trip through the address', () => {
    const team = { club: 'Roma', division: 'Serie A' }
    const wanted = need({
      role: 'ST - Poacher - Attack',
      fee: 0,
      wage: 5000,
      ageTo: 23,
      gain: -4,
      ratingFrom: 60,
      stats: { pac: 70, phy: 55 },
      interest: 'likely',
    })
    const basePlayer = { uid: 2002 }
    const read = queryToNeed(needToQuery({ view: 'free', need: wanted, team, basePlayer }))
    expect(read).toMatchObject({ view: 'free', team, anyPosition: false, against: '2002' })
    expect({ ...defaultNeed(), ...read.need }).toEqual(wanted)
    expect(queryToNeed({ position: 'any' }).anyPosition).toBe(true)
  })

  it('asks for players who might join, unless told otherwise', () => {
    const link = (changes) => needToQuery({ view: 'upgrades', need: need(changes) }).interest
    expect(defaultNeed().interest).toBe('possible')
    expect(link({})).toBeUndefined()
    expect(link({ interest: null })).toBe('any')
    expect(queryToNeed({ interest: 'any' }).need.interest).toBeNull()
    expect(queryToNeed({ interest: 'likely' }).need.interest).toBe('likely')
    expect(queryToNeed({}).need).not.toHaveProperty('interest')
  })

  it('ignores nonsense in the address', () => {
    const read = queryToNeed({
      view: 'x',
      position: 'XX',
      fee: 'abc',
      age: '40-20',
      role: 'GK - x',
      gain: 'y',
      stats: 'gk-5,pac-x',
    })
    expect(read).toEqual({
      view: 'upgrades',
      need: { fee: null, wage: null, stats: {} },
      anyPosition: false,
      against: null,
      team: null,
    })
  })
})
