import { describe, expect, it } from 'vitest'
import { computeSquadComposition } from '../../composables/useBestXI'
import {
  contractDaysOf,
  contractText,
  countPlayers,
  createNeedFilter,
  createValueScorer,
  defaultNeed,
  depthNote,
  feeOf,
  findClubPlayers,
  findMarket,
  findRelaxations,
  limitSteps,
  needToQuery,
  pickView,
  queryToNeed,
  rateCandidates,
  signed,
  sortCandidates,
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
const rate = (players, wanted = need()) => rateCandidates(players, wanted, () => 50)
const names = (candidates) => candidates.map((c) => c.player.name)
const fitting = (players, changes, skip) =>
  names(rate(players).filter(createNeedFilter(need(changes), skip)))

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

describe('value score', () => {
  const market = [player('dear', 60, { transferValueAmount: 9e7 }), player('cheap', 80)]

  it('runs from 0 to 100 over the market, and is unknown without a fee', () => {
    const scoreValue = createValueScorer(market)
    expect(market.map(scoreValue)).toEqual([0, 100])
    expect(scoreValue(player('x', 80, { transferValueAmount: 0, transfer_value: '' }))).toBeNull()
    expect(scoreValue(player('free', 80, { club: '' }))).toBeNull()
  })

  it('does not let very weak players stretch the scale', () => {
    const weak = player('weak', 20)
    const scoreValue = createValueScorer([...market, weak])
    expect([...market, weak].map(scoreValue)).toEqual([0, 100, 0])
  })
})

describe('the need', () => {
  it('rates by the role, or else the best role in the position', () => {
    const keeper = player('gk', 90, { shortPositions: ['GK'] })
    const striker = player('st', 60, {
      Overall: 75,
      roleSpecificOveralls: [
        { roleName: 'AMC - Trequartista - Attack', score: 80 },
        { roleName: 'ST - Poacher - Attack', score: 66 },
        { roleName: 'ST - False Nine - Support', score: 70 },
      ],
    })
    const rating = (changes) => rate([keeper, striker], need(changes)).map((c) => c.rating)
    expect(rating({})).toEqual([70])
    expect(rating({ role: 'ST - Poacher - Attack' })).toEqual([66])
    expect(rating({ position: null })).toEqual([90, 75])
  })

  it('takes a limit of zero as zero, not as any', () => {
    const players = [player('paid', 70), player('free', 70, { club: '' })]
    expect(fitting(players, { fee: 0 })).toEqual(['free'])
    expect(fitting(players, { fee: null })).toEqual(['paid', 'free'])
    expect(fitting(players, { wage: 0 })).toEqual([])
  })

  it('leaves out players of unknown fee only while there is a fee limit', () => {
    const players = [player('unknown', 70, { transferValueAmount: 0, transfer_value: '' })]
    expect(fitting(players, { fee: 1e9 })).toEqual([])
    expect(fitting(players, { fee: 1e9 }, 'fee')).toEqual(['unknown'])
    expect(fitting(players, {})).toEqual(['unknown'])
  })

  it('filters by age, rating and stats', () => {
    const players = [
      player('a', 70, { age: 18, pac: 50 }),
      player('b', 80, { age: 30, pac: 90 }),
      player('no stats', 75, { age: 30, pac: 0 }),
    ]
    expect(fitting(players, { ageTo: 18 })).toEqual(['a'])
    expect(fitting(players, { ratingFrom: 75, ratingTo: 79 })).toEqual(['no stats'])
    expect(fitting(players, { stats: { pac: 60 } })).toEqual(['b'])
  })
})

describe('views', () => {
  const view = (name, players, changes, base = null) =>
    names(pickView(name, rate(players), need(changes), base))

  it('Upgrades improve on the player by at least the gain', () => {
    const players = [player('same', 80), player('better', 81), player('worse', 75)]
    expect(view('upgrades', players, {}, 80)).toEqual(['better'])
    expect(view('upgrades', players, { gain: -5 }, 80)).toEqual(['same', 'better', 'worse'])
    expect(view('upgrades', players, {})).toHaveLength(3)
    expect(view('upgrades', players, { position: null }, 80)).toEqual([])
  })

  it('Bargains keep the chosen tiers and need a value score', () => {
    const candidates = [95, 79, 41, 12, null].map((value) => ({ player: {}, rating: 1, value }))
    const values = (tiers) =>
      pickView('bargains', candidates, need({ tiers }), null).map((c) => c.value)
    expect(values([0, 4])).toEqual([95, 12])
    expect(values([1, 2])).toEqual([79, 41])
  })

  it('Wonderkids are the ten best of each age, against the others of that age', () => {
    const kids = Array.from({ length: 12 }, (_, i) => player(`k${i}`, 60 + i, { age: 17 }))
    const picked = pickView(
      'wonderkids',
      rate([...kids, player('alone', 50, { age: 21 }), player('old', 99, { age: 22 })]),
      need(),
      null
    )
    expect(picked).toHaveLength(11)
    expect(names(picked)).not.toContain('k1')
    expect(names(picked)).not.toContain('old')
    expect(picked.find((c) => c.player.name === 'k11').peer).toBe(5)
    expect(picked.find((c) => c.player.name === 'alone').peer).toBe(0)
  })

  it('Wonderkids are ranked by the rating their PA should take them to', () => {
    const kids = Array.from({ length: 10 }, (_, i) =>
      player(`k${i}`, 70 + i, { age: 17, ca: 120, pa: 120 })
    )
    const raw = player('raw', 60, { age: 17, ca: 90, pa: 180 }) // 60 + 90 × 0.8 / 3 = 84
    const picked = pickView('wonderkids', rate([...kids, raw]), need(), null)
    expect(names(picked)[0]).toBe('raw')
    expect(names(picked)).not.toContain('k0')
    expect(picked[0]).toMatchObject({ rating: 60, projected: 84, peer: 8 })
  })

  it.each([
    [18, 84],
    [20, 81],
    [21, 77], // 60 + 16.5, rounded as the server does
  ])('a wonderkid of %i still realises part of their room to grow', (age, projected) => {
    const [kid] = pickView('wonderkids', rate([player('a', 60, { age, ca: 90, pa: 180 })]), need())
    expect(kid.projected).toBe(projected)
  })

  it('Free agents have no club; contracts that end soon can be added', () => {
    const players = [
      player('none', 70, { club: '' }),
      player('unattached', 70, { club: 'Unattached' }),
      player('club called free', 70, { club: 'Free Agents FC', contractDays: 900 }),
      player('soon', 70, { contractDays: 100 }),
      player('unknown', 70),
    ]
    expect(view('free', players, {})).toEqual(['none', 'unattached'])
    expect(view('free', players, { soon: true })).toEqual(['none', 'unattached', 'soon'])
  })

  it('offers the single changes that would find someone', () => {
    const players = [
      player('dear', 85, { transferValueAmount: 5e7 }),
      player('cheap', 79, { transferValueAmount: 1e5 }),
    ]
    const found = findRelaxations('upgrades', rate(players), need({ fee: 1e6 }), 80)
    expect(found.map(({ label, count }) => [label, count])).toEqual([
      ['a smaller improvement', 1],
      ['any fee', 1],
    ])
  })
})

describe('sorting', () => {
  const candidates = rate([
    player('b', 70, { transferValueAmount: 5e6 }),
    player('unknown', 70, { transferValueAmount: 0, transfer_value: '' }),
    player('a', 70),
    player('best', 90, { transferValueAmount: 9e6 }),
  ])
  const sorted = (key, descending) => names(sortCandidates(candidates, { key, descending }))

  it('puts the cheaper of two equal players first', () => {
    expect(sorted('rating', true)).toEqual(['best', 'a', 'b', 'unknown'])
  })

  it('keeps unknown values last in both directions', () => {
    expect(sorted('fee', false).at(-1)).toBe('unknown')
    expect(sorted('fee', true)).toEqual(['best', 'b', 'a', 'unknown'])
  })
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

  it('leaves the squad out of the market, but not their namesakes', () => {
    const own = player('Vinicius', 80, { club: 'Roma', position: 'ST' })
    const namesake = player('Vinicius', 70, { club: 'Lazio', position: 'ST' })
    expect(findMarket([own, namesake], [own])).toEqual([namesake])
    expect(findMarket([own, namesake], [{ ...own, uid: 'other file' }])).toEqual([namesake])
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
    })
    const basePlayer = { uid: 2002 }
    const read = queryToNeed(needToQuery({ view: 'free', need: wanted, team, basePlayer }))
    expect(read).toMatchObject({ view: 'free', team, anyPosition: false, against: '2002' })
    expect({ ...defaultNeed(), ...read.need }).toEqual(wanted)
    expect(queryToNeed({ position: 'any' }).anyPosition).toBe(true)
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
