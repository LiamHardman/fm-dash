import { activeHiddenFilters, passesHiddenFilters } from './hiddenAttributes.js'
import { passesInfFilters } from './infFlags.js'
import { ATTRIBUTE_FIELD_PREFIX, keyedFieldReader, STAT_FIELD_PREFIX } from './playerSorting.js'
import {
  deriveShortPositionsFromPositionString,
  getFifaWeightedOverallByPosition,
} from './playerUtils.js'

// The ends of the age filter stand for "any age".
export const MIN_AGE = 15
export const MAX_AGE = 50

export const FM_ATTRIBUTE_KEYS = [
  // Technical
  ...['Cor', 'Cro', 'Dri', 'Fin', 'Fir', 'Fre', 'Hea', 'Lon', 'L Th', 'Mar', 'Pas', 'Pen'],
  ...['Tck', 'Tec'],
  // Mental
  ...['Agg', 'Ant', 'Bra', 'Cmp', 'Cnt', 'Dec', 'Det', 'Fla', 'Ldr', 'OtB', 'Pos', 'Tea'],
  ...['Vis', 'Wor'],
  // Physical
  ...['Acc', 'Agi', 'Bal', 'Jum', 'Nat', 'Pac', 'Sta', 'Str'],
  // Goalkeeping
  ...['Aer', 'Cmd', 'Com', 'Ecc', 'Han', 'Kic', '1v1', 'Pun', 'Ref', 'TRO', 'Thr'],
]

/** The filter key holding an FM attribute's minimum, e.g. 'L Th' -> 'minLTh'. */
export const attributeFilterKey = (attribute) => `min${attribute.replace(/[\s()]+/g, '')}`

// Filter key -> the player's value for it.
const STAT_MINIMUMS = {
  minOverall: (player) => player.Overall,
  minCA: (player) => player.CA || player.ca,
  minPAC: (player) => player.pac,
  minSHO: (player) => player.sho,
  minPAS: (player) => player.pas,
  minDRI: (player) => player.dri,
  minDEF: (player) => player.def,
  minPHY: (player) => player.phy,
  minGK: (player) => player.gk,
  minDIV: (player) => player.div,
  minHAN: (player) => player.han,
  minREF: (player) => player.ref,
  minKIC: (player) => player.kic,
  minSPD: (player) => player.spd,
  minPOS: (player) => player.pos,
  minMBR: (player) => player.mbr,
  minTotalStats: (player) => player.totalStats,
  minCondition: (player) => player.condition,
  minSharpness: (player) => player.sharpness,
}

const NO_CLUB = new Set(['-', 'Free Agent', 'Unattached'])

/** Whether a player is a free agent. Whole names only: some clubs are called "Free Agents FC". */
export const hasNoClub = ({ club }) => !club || NO_CLUB.has(club)

/** Remembers results per distinct argument; many players share the same position or value text. */
function memoizeByText(fn) {
  const results = new Map()
  return (text) => {
    let result = results.get(text)
    if (result === undefined) {
      result = fn(text)
      results.set(text, result)
    }
    return result
  }
}

function roleScore(player, role) {
  const overalls = player.roleSpecificOveralls
  if (!overalls) return undefined
  if (Array.isArray(overalls)) return overalls.find((entry) => entry.roleName === role)?.score
  return Object.hasOwn(overalls, role) ? overalls[role] : undefined
}

function hasRole(player, role) {
  const overalls = player.roleSpecificOveralls
  if (!overalls) return false
  return Array.isArray(overalls)
    ? overalls.some((entry) => entry.roleName === role)
    : Object.hasOwn(overalls, role)
}

/**
 * Compiles the filters into one predicate that runs only the checks the user has switched on.
 * Every filter is read here, once, so `filters` may be a reactive object without each player
 * paying for proxied reads.
 * @returns {(player: object) => boolean}
 */
export function createPlayerFilter(
  filters,
  { infAvailable = false, hiddenAttributesAvailable = false, paAvailable = false } = {}
) {
  const checks = []

  const hidden = hiddenAttributesAvailable ? activeHiddenFilters(filters) : []
  if (hidden.length) checks.push((player) => passesHiddenFilters(player, hidden))

  const inf = { hideInjured: filters.hideInjured, loanListedOnly: filters.loanListedOnly }
  if (infAvailable && (inf.hideInjured || inf.loanListedOnly)) {
    checks.push((player) => passesInfFilters(player, inf))
  }

  if (filters.name) {
    const needle = filters.name.toLowerCase()
    checks.push((player) => player.name.toLowerCase().includes(needle))
  }

  if (filters.freeAgentsOnly) {
    checks.push(hasNoClub)
  }

  if (filters.club?.length) {
    const clubs = new Set([filters.club].flat())
    checks.push((player) => clubs.has(player.club))
  }

  if (filters.position?.length) {
    const selected = [...filters.position]
    const textMatches = memoizeByText((text) => {
      const derived = deriveShortPositionsFromPositionString(text)
      return selected.some((position) => derived.includes(position) || text.includes(position))
    })
    checks.push((player) => {
      const short = player.short_positions || player.shortPositions || []
      const parsed = player.parsedPositions || []
      return (
        selected.some((position) => short.includes(position) || parsed.includes(position)) ||
        textMatches(player.position || '')
      )
    })
  }

  if (filters.role) {
    const { role } = filters
    checks.push((player) => hasRole(player, role))
  }

  if (filters.nationality?.length) {
    const nationalities = new Set(filters.nationality)
    checks.push((player) => nationalities.has(player.nationality))
  }

  // The countries of a region preset, e.g. "EU Players"; applies on top of `nationality`.
  if (filters.continentNationalities?.length) {
    const region = new Set(filters.continentNationalities)
    checks.push((player) => region.has(player.nationality))
  }

  if (filters.division?.length) {
    const divisions = new Set(filters.division)
    checks.push((player) => divisions.has(player.division))
  }

  if (filters.mediaHandling?.length) {
    const styles = new Set(filters.mediaHandling)
    const textMatches = memoizeByText((text) =>
      text.split(',').some((style) => styles.has(style.trim()))
    )
    checks.push((player) => !player.media_handling || textMatches(player.media_handling))
  }

  if (filters.personality?.length) {
    const personalities = new Set(filters.personality)
    checks.push((player) => !player.personality || personalities.has(player.personality))
  }

  // A maximum age of 0 means no age filter.
  const { min: youngest = 0, max: oldest = 0 } = filters.ageRange || {}
  const minAge = youngest > MIN_AGE ? youngest : 0
  const maxAge = oldest >= MAX_AGE ? Number.POSITIVE_INFINITY : oldest
  if (maxAge > 0) {
    checks.push(({ age }) => age == null || !(age < minAge || age > maxAge))
  }

  // The transfer range applies only once the user has set it, not while it mirrors the Dataset.
  const { min = 0, max = 0, userSet = false } = filters.transferValueRangeLocal || {}
  if (userSet && (min > 0 || max > 0)) {
    const isForSale = memoizeByText(
      (text) => text !== '-' && !text.toLowerCase().includes('not for sale')
    )
    checks.push((player) => {
      if (!player.transfer_value || !isForSale(player.transfer_value)) return false
      // The importer's number, whatever the currency; for a range, its upper bound.
      const value = player.transferValueAmount || 0
      return !(min > 0 && value < min) && !(max > 0 && value > max)
    })
  }

  // Players without a known wage are never excluded by the wage range.
  const minSalary = filters.minSalary || 0
  const maxSalary = filters.maxSalary || 0
  if (minSalary > 0 || maxSalary > 0) {
    checks.push(({ wageAmount }) => {
      const wage =
        typeof wageAmount === 'string' ? Number.parseInt(wageAmount, 10) || 0 : wageAmount || 0
      if (wage <= 0) return true
      return !(minSalary > 0 && wage < minSalary) && !(maxSalary > 0 && wage > maxSalary)
    })
  }

  // A shared or saved search may ask for PA in a Dataset without it, where nobody would match.
  if (paAvailable && filters.minPA > 0) {
    const { minPA } = filters
    checks.push((player) => (player.pa || 0) >= minPA)
  }

  for (const [key, statOf] of Object.entries(STAT_MINIMUMS)) {
    const minimum = filters[key]
    if (minimum > 0) checks.push((player) => !((statOf(player) || 0) < minimum))
  }

  for (const attribute of FM_ATTRIBUTE_KEYS) {
    const minimum = filters[attributeFilterKey(attribute)]
    if (minimum > 0) {
      // Raw attributes are the export's text.
      checks.push((player) => (Number.parseInt(player.attributes?.[attribute], 10) || 0) >= minimum)
    }
  }

  // Match stats and attributes outside FM's own list, e.g. 'minStat:xG/90'. A player without
  // the stat fails.
  for (const key of Object.keys(filters)) {
    const [, bound, kind, name] = key.match(/^(min|max)(Stat|Attribute):(.+)$/) || []
    const limit = filters[key]
    if (!bound || !Number.isFinite(limit)) continue
    const read = keyedFieldReader(
      (kind === 'Stat' ? STAT_FIELD_PREFIX : ATTRIBUTE_FIELD_PREFIX) + name
    )
    checks.push((player) => {
      const value = read(player)
      return value !== undefined && (bound === 'min' ? value >= limit : value <= limit)
    })
  }

  return (player) => {
    for (const check of checks) {
      if (!check(player)) return false
    }
    return true
  }
}

/**
 * Replaces players' Overall with their score in the selected role, or with the stat summary.
 * The replacement objects are cached per player, so a player that stays in the results keeps its
 * identity (and its rendered table row) from one filter change to the next.
 */
export function createOverallView() {
  let cache = new WeakMap()
  let cachedFor = ''

  const overallOf = (player, role, useStatSummary) => {
    const score = role ? roleScore(player, role) : undefined
    if (score !== null && score !== undefined) return score
    if (!useStatSummary) return undefined
    try {
      return getFifaWeightedOverallByPosition(player)
    } catch (_e) {
      return undefined
    }
  }

  return (players, { role = null, useStatSummary = false } = {}) => {
    if (!role && !useStatSummary) return players
    const key = JSON.stringify([role, useStatSummary])
    if (key !== cachedFor) {
      cache = new WeakMap()
      cachedFor = key
    }
    return players.map((player) => {
      let view = cache.get(player)
      if (!view) {
        const overall = overallOf(player, role, useStatSummary)
        view = overall === undefined ? player : { ...player, Overall: overall, overall }
        cache.set(player, view)
      }
      return view
    })
  }
}
