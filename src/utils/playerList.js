import { rebuildAttributes } from './playerAttributes.js'

function normalizePercentileGroups(performancePercentiles) {
  if (!performancePercentiles || typeof performancePercentiles !== 'object') {
    return {}
  }

  const normalized = {}
  for (const [group, values] of Object.entries(performancePercentiles)) {
    if (values?.percentiles && typeof values.percentiles === 'object') {
      normalized[group] = values.percentiles
    } else if (values && typeof values === 'object') {
      normalized[group] = values
    }
  }
  return normalized
}

/**
 * The players of a server response as the pages use them: numbers as numbers, no missing lists,
 * and `attributes` rebuilt from the list's compact form.
 * @param {Object[]} playersData
 * @param {Object} [attributeFormats] That of the response the players came in
 */
export function playersFromList(playersData, attributeFormats) {
  if (!Array.isArray(playersData)) {
    return []
  }

  return playersData.map((listed) => {
    // rawAttributes only serves the rebuild of `attributes` below.
    const { rawAttributes: _rawAttributes, ...p } = listed
    // Ensure all required fields are present and properly formatted
    return {
      ...p,
      // Ensure age is a number
      age: Number.parseInt(p.age, 10) || 0,

      // Ensure wage amount is a number
      wageAmount:
        typeof p.wageAmount === 'string'
          ? Number.parseInt(p.wageAmount, 10) || 0
          : p.wageAmount || 0,

      // Ensure arrays are properly initialized
      shortPositions: Array.isArray(p.shortPositions) ? p.shortPositions : [],
      parsedPositions: Array.isArray(p.parsedPositions) ? p.parsedPositions : [],
      positionGroups: Array.isArray(p.positionGroups) ? p.positionGroups : [],

      // Ensure role-specific overalls are properly formatted
      roleSpecificOveralls: Array.isArray(p.roleSpecificOveralls) ? p.roleSpecificOveralls : [],

      media_handling: p.media_handling ?? p.mediaHandling ?? '',
      personality: p.personality ?? '',
      // The export's raw strings, rebuilt from the list (src/utils/playerAttributes.js).
      attributes:
        p.attributes && Object.keys(p.attributes).length > 0
          ? p.attributes
          : rebuildAttributes(listed, attributeFormats),

      // Ensure FIFA-style stats are numbers (backend sends lowercase keys since struct tag change)
      pac: Number(p.pac) || Number(p.PAC) || 0,
      sho: Number(p.sho) || Number(p.SHO) || 0,
      pas: Number(p.pas) || Number(p.PAS) || 0,
      dri: Number(p.dri) || Number(p.DRI) || 0,
      def: Number(p.def) || Number(p.DEF) || 0,
      phy: Number(p.phy) || Number(p.PHY) || 0,
      totalStats: Number(p.totalStats) || Number(p.TotalStats) || Number(p.total_stats) || 0,
      mbr: Number(p.mbr) || Number(p.MBR) || 0,

      // Ensure goalkeeper stats are numbers (backend sends lowercase keys since struct tag change)
      gk: Number.parseInt(p.gk, 10) || Number.parseInt(p.GK, 10) || 0,
      div: Number.parseInt(p.div, 10) || Number.parseInt(p.DIV, 10) || 0,
      han: Number.parseInt(p.han, 10) || Number.parseInt(p.HAN, 10) || 0,
      ref: Number.parseInt(p.ref, 10) || Number.parseInt(p.REF, 10) || 0,
      kic: Number.parseInt(p.kic, 10) || Number.parseInt(p.KIC, 10) || 0,
      spd: Number.parseInt(p.spd, 10) || Number.parseInt(p.SPD, 10) || 0,
      pos: Number.parseInt(p.pos, 10) || Number.parseInt(p.POS, 10) || 0,

      // Ensure overall is a number (handle both field names; Overall is canonical — see consumers)
      Overall: Number.parseInt(p.Overall || p.overall, 10) || 0,

      // Ensure numeric attributes are properly formatted
      numericAttributes: p.numericAttributes || {},

      // Ensure performance stats are properly formatted
      performanceStatsNumeric: p.performanceStatsNumeric || {},
      performancePercentiles: normalizePercentileGroups(p.performancePercentiles),
    }
  })
}
