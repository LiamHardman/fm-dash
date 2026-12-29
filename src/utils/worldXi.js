// The World XI: the best eleven of a whole Dataset in a formation.

import {
  getPlayerOverallForRole,
  getPlayerShortPositions,
  getSlotExactPositions,
} from '../composables/useBestXI'
import { getNumericValue } from './playerUtils'

const readStat = (player, key) =>
  getNumericValue(player.performanceStatsNumeric?.[key] ?? player.attributes?.[key])

/** The player's average match rating, or null without one. */
export const averageRatingOf = (player) => readStat(player, 'Av Rat') || null

/**
 * The players of the given leagues who have an average rating and played regularly: at least a
 * quarter of the minutes of whoever played most. Without minutes in the Dataset, all with a rating.
 * @param {Array} players
 * @param {{name: string, country?: string}[]} leagues `country` tells leagues that share a name apart
 */
export function regularsOf(players, leagues) {
  const inLeagues = players.filter((player) =>
    leagues.some(
      ({ name, country }) => player.division === name && (!country || player.basedIn === country)
    )
  )
  let mostMinutes = 0
  for (const player of inLeagues) mostMinutes = Math.max(mostMinutes, readStat(player, 'Mins') || 0)
  return inLeagues.filter(
    (player) =>
      averageRatingOf(player) !== null && (readStat(player, 'Mins') || 0) >= mostMinutes / 4
  )
}

/** Rates by average match rating; the higher overall wins a tie. */
export const ratePerformance = (player, slotRole) =>
  averageRatingOf(player) + getPlayerOverallForRole(player, slotRole) / 100000

// Worth more than any rating, so that filling a slot always beats leaving it empty.
const FILLED = 1000

/**
 * The eleven with the highest total rating, everyone in a natural position. computeSquadComposition
 * fills the slots of a squad one by one and tells players apart by name. In a whole Dataset names
 * repeat, and the best players often have several positions, so here every way to place them counts.
 * @param {Array} players
 * @param {Array} formationLayout
 * @param {(player: Object, slotRole: string) => number} [rate]
 * @returns {Object} Player per slot id; a slot that nobody can play is left out
 */
export function pickWorldXi(players, formationLayout, rate = getPlayerOverallForRole) {
  const slots = formationLayout.flatMap((row) => row.positions)

  // The others take at most slots.length - 1 of a role's best, so nobody further down is needed.
  const ratings = new Map() // player -> { role: rating }
  for (const role of new Set(slots.map((slot) => slot.role))) {
    const positions = getSlotExactPositions(role)
    players
      .filter((player) => getPlayerShortPositions(player).some((pos) => positions.includes(pos)))
      .map((player) => ({ player, rating: rate(player, role) }))
      .sort((a, b) => b.rating - a.rating)
      .slice(0, slots.length)
      .forEach(({ player, rating }) => {
        ratings.set(player, { ...ratings.get(player), [role]: rating })
      })
  }

  // best[filled] is the highest total for a set of filled slots, a bit each, among the candidates
  // so far; placed[i][filled] is the slot candidate i takes in it, or -1.
  const candidates = [...ratings.keys()]
  const best = new Float64Array(1 << slots.length).fill(-1)
  best[0] = 0
  const placed = candidates.map((player) => {
    const taken = new Int8Array(best.length).fill(-1)
    const roles = ratings.get(player)
    // Downwards, so that best[without] does not have this player yet.
    for (let filled = best.length - 1; filled > 0; filled--) {
      for (let s = 0; s < slots.length; s++) {
        const without = filled ^ (1 << s)
        const rating = roles[slots[s].role]
        if (without > filled || rating === undefined || best[without] < 0) continue
        const total = best[without] + rating + FILLED
        if (total > best[filled]) {
          best[filled] = total
          taken[filled] = s
        }
      }
    }
    return taken
  })

  const xi = {}
  let filled = best.indexOf(Math.max(...best))
  for (let i = candidates.length - 1; i >= 0; i--) {
    const s = placed[i][filled]
    if (s === -1) continue
    xi[slots[s].id] = candidates[i]
    filled ^= 1 << s
  }
  return xi
}
