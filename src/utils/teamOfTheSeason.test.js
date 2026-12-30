import { describe, expect, it } from 'vitest'
import { buildTeamOfTheSeason, createTeamOfTheYear } from './teamOfTheSeason'

const player = (uid, Overall, division, basedIn, rating = 7) => ({
  uid,
  Overall,
  division,
  basedIn,
  sho: Overall,
  shortPositions: ['ST'],
  performanceStatsNumeric: { 'Av Rat': rating, Apps: 20 },
})
const toty = (star, averages = { overall: star.Overall, rating: 7 }) =>
  createTeamOfTheYear([{ player: star, displayPosition: 'ST' }], {
    [`${star.division}|${star.basedIn}`]: averages,
  })[0]

describe('createTeamOfTheYear', () => {
  it('gives the upgrade of a Team of the Season card', () => {
    const players = [player(1, 80, 'Serie A', 'Italy', 7.8), player(2, 66, 'Serie A', 'Italy', 6.6)]
    const { rows } = buildTeamOfTheSeason([{ players }], 'Serie A')
    const tots = rows[0].slots.map((slot) => slot.player).find((found) => found?.uid === 1)
    const card = toty(players[0], { overall: 73, rating: 7.2 })
    expect(card.cardEdition).toBe('toty')
    expect([card.Overall, card.overall, card.sho]).toEqual([tots.Overall, tots.overall, tots.sho])
    expect(card.Overall).toBeGreaterThan(80)
  })

  it('measures players against their own division, in their own country', () => {
    const star = player(1, 70, 'Serie A', 'Italy')
    const alone = toty(star).Overall
    const lineup = [{ player: star, displayPosition: 'ST' }]
    const own = { overall: 70, rating: 7 }
    const averages = { 'Serie A|Italy': own, 'Serie A|Brazil': { overall: 80, rating: 7 } }
    expect(createTeamOfTheYear(lineup, averages)[0].Overall).toBe(alone)
    expect(toty(star, { overall: 80, rating: 7 }).Overall).toBeGreaterThan(alone)
  })

  it('goes up to 99, for goalkeepers too', () => {
    const star = player(1, 90, 'Serie A', 'Italy')
    expect(toty(star).Overall).toBe(98)
    expect(toty(player(1, 95, 'Serie A', 'Italy')).Overall).toBe(99)
    const lineup = [{ player: star, displayPosition: 'GK' }]
    expect(
      createTeamOfTheYear(lineup, {
        'Serie A|Italy': { overall: 90, rating: 7 },
      })[0].Overall
    ).toBe(98)
  })

  it('goes by the rating without reserve matches', () => {
    const star = player(1, 80, 'Serie A', 'Italy', 7.8)
    const reserve = { ...star, attributes: { 'First Team Rating': '6.60' } }
    expect(toty(reserve).Overall).toBe(toty(player(1, 80, 'Serie A', 'Italy', 6.6)).Overall)
    expect(toty(reserve).Overall).toBeLessThan(toty(star).Overall)
  })

  it('works without a rating', () => {
    const star = { ...player(1, 80, 'Serie A', 'Italy'), performanceStatsNumeric: {} }
    expect(toty(star).Overall).toBe(88)
  })
})

describe('buildTeamOfTheSeason', () => {
  const pick = (players, firstTeamStats) => {
    const lineup = buildTeamOfTheSeason([{ players, firstTeamStats }], 'Serie A')
    const picked = lineup.rows.flatMap((row) => row.slots).flatMap((slot) => slot.player ?? [])
    return { ...lineup, uids: picked.map(({ uid }) => uid).sort() }
  }
  const star = (uid, rating, fields) => ({
    ...player(uid, 70, 'Serie A', 'Italy', rating),
    ...fields,
  })
  const split = (Apps, Rating) => ({ 'First Team Apps': Apps, 'First Team Rating': Rating })

  it('leaves out reserve and youth teams', () => {
    const lineup = pick([star(1, 7, { teamSlot: 1 }), star(2, 8.2, { teamSlot: 4 }), star(3, 6.9)])
    expect(lineup.uids).toEqual([1, 3])
    expect(lineup.totalPlayers).toBe(2)
  })

  it('goes by first-team matches where the save tells them apart', () => {
    const lineup = pick([star(1, 8), star(2, 8), star(3, 8)], {
      1: split('4', '8.00'), // too few appearances
      2: split('0', '-'),
      3: split('5', '6.60'),
    })
    expect(lineup.uids).toEqual([3])
    expect(lineup.playersWithRating).toBe(2)
    expect(
      lineup.rows.flatMap((row) => row.slots).find((slot) => slot.player).player.totsRating
    ).toBe(6.6)
    const [picked] = lineup.rows.flatMap((row) => row.slots).flatMap((slot) => slot.player ?? [])
    expect(picked.attributes).toBeUndefined() // the detail dialog still loads the rest
  })
})
