import { getMainPosition, getPlayablePositions } from './comparisonGroups'
import { hasPhaseRoles } from './playerRoles'
import { ATTRIBUTE_NAME_TO_KEY, FM27_PLAYSTYLES, PLAYSTYLE_TAGLINES } from './playstyleTaglines'

// How well a player fits a playstyle: the average of its attributes, on the 1-20 scale.
function getFit(player, attributeNames) {
  const values = attributeNames
    .map((name) => ATTRIBUTE_NAME_TO_KEY[name])
    .map((key) => Number.parseInt((player.numericAttributes || player.attributes)?.[key], 10))
    .filter((value) => !Number.isNaN(value))
  if (values.length === 0) return 0
  return Math.round(values.reduce((a, b) => a + b, 0) / values.length)
}

/** The playstyle that suits a player best in their main position, or null. */
export function getBestPlaystyle(player) {
  let best = null
  let bestFit = -1
  for (const playstyle of PLAYSTYLE_TAGLINES[getMainPosition(player)] || []) {
    const fit = getFit(player, playstyle.fm_attributes)
    if (fit > bestFit) [best, bestFit] = [playstyle, fit]
  }
  return best && { ...best, playstyle: nameFor(player, best) }
}

const nameFor = (player, { playstyle }) =>
  (hasPhaseRoles(player) && FM27_PLAYSTYLES[playstyle]) || playstyle

/** Every playstyle that could suit a player best, whatever their attributes. */
export const getPlaystyleNames = (player) =>
  getPlayablePositions(player)
    .flatMap((position) => PLAYSTYLE_TAGLINES[position] || [])
    .map((playstyle) => nameFor(player, playstyle))
