import { getMainPosition } from './comparisonGroups'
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
  const fm27Name = hasPhaseRoles(player) && FM27_PLAYSTYLES[best?.playstyle]
  return fm27Name ? { ...best, playstyle: fm27Name } : best
}
