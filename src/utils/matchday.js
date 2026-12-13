// Matchday selection for the My Team page: the best formations and XI from the players who can
// play now. Players are picked exactly as Team View picks its best XI (computeSquadComposition),
// but by their rating in the position after allowing for condition and match sharpness.

import { computeSquadComposition, getPlayerOverallForRole } from '../composables/useBestXI.js'
import { formations } from './formations.js'
import { splitInfCodes } from './infFlags.js'

/** Below this condition (%) a player is left out rather than started tired. */
export const MIN_CONDITION = 70
// The share of a player's rating lost at 0% condition and at 0% sharpness. These are our own
// weights, not FM's: 80% condition costs 10% of the rating, 50% sharpness costs 10%.
const CONDITION_WEIGHT = 0.5
const SHARPNESS_WEIGHT = 0.2

const STARTERS = 11

/** Why a player can't be picked, or null when they can. Unknown condition doesn't rule out. */
export function unavailableReason(player) {
  const codes = splitInfCodes(player.inf)
  if (codes.includes('Inj')) return 'Injured'
  if (codes.includes('Sus')) return 'Suspended'
  if (player.condition > 0 && player.condition < MIN_CONDITION) {
    return `Too tired (${player.condition}% condition)`
  }
  return null
}

/** 0-1: how much of their ability a player brings today. Unknown values cost nothing. */
export function readiness(player) {
  const lost = (percent, weight) => (percent > 0 ? weight * (1 - percent / 100) : 0)
  return (
    (1 - lost(player.condition, CONDITION_WEIGHT)) * (1 - lost(player.sharpness, SHARPNESS_WEIGHT))
  )
}

const matchdayRating = (player, role) => getPlayerOverallForRole(player, role) * readiness(player)

/** Players split into those who can be picked and those who can't, the best first. */
export function matchdaySquad(players) {
  const available = []
  const unavailable = []
  for (const player of players) {
    const reason = unavailableReason(player)
    if (reason) unavailable.push({ player, reason })
    else available.push(player)
  }
  unavailable.sort((a, b) => b.player.Overall - a.player.Overall)
  return { available, unavailable }
}

/**
 * Every formation with its best XI, the best first: those that can field 11 come before those
 * that can't, then by the starters' average rating today.
 * @returns {Array<{key: string, name: string, layout: object[], rating: number, starters:
 *   Array<{slotId: string, role: string, player: object, ability: number, rating: number,
 *   exactMatch: boolean}>}>} starters are in layout order, attackers first
 */
export function rankFormations(available) {
  const ranked = []
  for (const [key, { name, layout }] of Object.entries(formations)) {
    const { squadComposition } = computeSquadComposition(available, layout, matchdayRating)
    const starters = []
    for (const { id, role } of layout.flatMap((row) => row.positions)) {
      const pick = squadComposition[id][0]
      if (!pick) continue
      starters.push({
        slotId: id,
        role,
        player: pick.player,
        ability: getPlayerOverallForRole(pick.player, role),
        rating: pick.overallInRole,
        exactMatch: pick.exactMatch,
      })
    }
    if (!starters.length) continue
    const rating = starters.reduce((total, starter) => total + starter.rating, 0) / starters.length
    ranked.push({ key, name, layout, rating, starters })
  }
  return ranked.sort((a, b) => b.starters.length - a.starters.length || b.rating - a.rating)
}

export const isFullTeam = (formation) => formation.starters.length === STARTERS

/** The best available players outside the XI by today's rating, with a goalkeeper first. */
export function substitutes(available, starters, limit = 9) {
  const starting = new Set(starters.map(({ player }) => player))
  const rated = available
    .filter((player) => !starting.has(player))
    .map((player) => ({ player, rating: player.Overall * readiness(player) }))
    .sort((a, b) => b.rating - a.rating)
  const isKeeper = ({ player }) => player.shortPositions?.includes('GK')
  const keeper = rated.find(isKeeper)
  const outfield = rated.filter((entry) => !isKeeper(entry))
  return (keeper ? [keeper, ...outfield] : outfield).slice(0, limit)
}
