// Raises a player's rating and attributes for a special card edition.

const OUTFIELD_STATS = ['pac', 'dri', 'sho', 'def', 'pas', 'phy']
const GOALKEEPER_STATS = ['div', 'han', 'kic', 'ref', 'spd', 'pos']

// How much each attribute matters in a position: about 1.2 for the most important.
const statRelevanceByPosition = {
  GK: { div: 1.18, han: 1.08, kic: 0.72, ref: 1.2, spd: 0.55, pos: 1.12 },
  LB: { pac: 0.9, dri: 0.65, sho: 0.22, def: 1.2, pas: 0.76, phy: 1.05 },
  RB: { pac: 0.9, dri: 0.65, sho: 0.22, def: 1.2, pas: 0.76, phy: 1.05 },
  CB: { pac: 0.58, dri: 0.28, sho: 0.18, def: 1.24, pas: 0.64, phy: 1.14 },
  CDM: { pac: 0.5, dri: 0.68, sho: 0.36, def: 1.12, pas: 1.1, phy: 0.96 },
  CM: { pac: 0.48, dri: 0.9, sho: 0.58, def: 0.68, pas: 1.18, phy: 0.78 },
  CAM: { pac: 0.72, dri: 1.12, sho: 0.95, def: 0.24, pas: 1.16, phy: 0.52 },
  LW: { pac: 1.12, dri: 1.14, sho: 0.82, def: 0.22, pas: 0.82, phy: 0.52 },
  LM: { pac: 1.02, dri: 1.04, sho: 0.62, def: 0.48, pas: 0.92, phy: 0.62 },
  ST: { pac: 0.84, dri: 0.72, sho: 1.22, def: 0.16, pas: 0.58, phy: 0.92 },
  RW: { pac: 1.12, dri: 1.14, sho: 0.82, def: 0.22, pas: 0.82, phy: 0.52 },
  RM: { pac: 1.02, dri: 1.04, sho: 0.62, def: 0.48, pas: 0.92, phy: 0.62 },
}

const getRelevantStatFloor = (targetOverall, relevance) => {
  if (relevance >= 1.18) return targetOverall - 2
  if (relevance >= 1) return targetOverall - 7
  if (relevance >= 0.82) return targetOverall - 8
  if (relevance >= 0.62) return targetOverall - 10
  return 0
}

export const clampNumber = (value, min, max) => Math.min(max, Math.max(min, value))

export const getOverallValue = (player) => {
  const overall = Number(player?.Overall ?? player?.overall ?? 0)
  return Number.isNaN(overall) ? 0 : overall
}

const getUpgradedStat = (
  statValue,
  baseOverall,
  targetOverall,
  relevance,
  displayPosition,
  positionBonus
) => {
  const numericStat = Number(statValue)
  if (Number.isNaN(numericStat) || numericStat <= 0) return statValue

  const overallBoost = Math.max(0, targetOverall - baseOverall)
  let statBoost = overallBoost * (0.65 + relevance * 0.7) + positionBonus

  if (numericStat >= targetOverall + 2) statBoost *= 0.35
  else if (numericStat >= targetOverall) statBoost *= 0.5

  const floor = getRelevantStatFloor(targetOverall, relevance)
  const isAttacker = ['LW', 'LM', 'ST', 'RW', 'RM'].includes(displayPosition)
  const positionCap = relevance >= 0.62 ? targetOverall + 8 : targetOverall - (isAttacker ? 5 : 8)
  const boosted = Math.max(numericStat + statBoost, floor)

  return Math.round(clampNumber(boosted, numericStat, Math.min(99, positionCap)))
}

/**
 * A copy of the player at a higher overall rating, with attributes to match.
 * @param {Object} player
 * @param {Object} options
 * @param {string} options.displayPosition Position on the card, such as "CB"
 * @param {number} options.targetOverall
 * @param {number} options.positionBonus Added to every attribute
 * @param {number} options.defaultRelevance For attributes that do not matter in the position
 */
export function boostPlayer(
  player,
  { displayPosition, targetOverall, positionBonus, defaultRelevance }
) {
  const relevance = statRelevanceByPosition[displayPosition] || statRelevanceByPosition.CM
  const boosted = { ...player, Overall: targetOverall, overall: targetOverall }
  for (const key of displayPosition === 'GK' ? GOALKEEPER_STATS : OUTFIELD_STATS) {
    if (player[key] === undefined) continue
    boosted[key] = getUpgradedStat(
      player[key],
      getOverallValue(player),
      targetOverall,
      relevance[key] || defaultRelevance,
      displayPosition,
      positionBonus
    )
  }
  return boosted
}
