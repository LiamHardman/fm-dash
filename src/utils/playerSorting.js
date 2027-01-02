import { interestRank } from './interest.js'
import { getStat } from './performanceStats.js'

const gkFields = { pac: 'div', sho: 'han', pas: 'kic', dri: 'ref', def: 'spd', phy: 'pos' }
const positions = [
  'GK',
  'DR',
  'DC',
  'DL',
  'WBR',
  'WBL',
  'DM',
  'MC',
  'MR',
  'ML',
  'AMR',
  'AMC',
  'AML',
  'ST',
]

// Hidden-attribute columns use the field 'hidden:<FM name>' (save imports only).
export const HIDDEN_FIELD_PREFIX = 'hidden:'
// Columns of the stats being filtered by: an FM attribute, or a match stat, by its key.
export const ATTRIBUTE_FIELD_PREFIX = 'attribute:'
export const STAT_FIELD_PREFIX = 'stat:'

// Stats that only some players of a save have.
const OPTIONAL_FIELDS = new Set(['pa', 'condition', 'sharpness', 'interest', 'contractEnd'])

/** The value of a field that is looked up by key; undefined for the player's own fields. */
export function keyedFieldReader(field) {
  if (field.startsWith(HIDDEN_FIELD_PREFIX)) {
    const key = field.slice(HIDDEN_FIELD_PREFIX.length)
    return (player) => player.hiddenAttributes?.[key]
  }
  if (field.startsWith(ATTRIBUTE_FIELD_PREFIX)) {
    const key = field.slice(ATTRIBUTE_FIELD_PREFIX.length)
    return (player) => {
      const value = Number.parseInt(player.attributes?.[key] ?? player.numericAttributes?.[key], 10)
      return Number.isNaN(value) ? undefined : value
    }
  }
  if (field.startsWith(STAT_FIELD_PREFIX)) {
    const key = field.slice(STAT_FIELD_PREFIX.length)
    return (player) => getStat(player, key) ?? undefined
  }
  return undefined
}

export function playerSortValue(player, field, goalkeeper = false) {
  const read = keyedFieldReader(field)
  if (read) return read(player)
  const mapped = gkFields[field.toLowerCase()]
  if (mapped && (goalkeeper || String(player.position || '').includes('GK'))) {
    const value = player[mapped] ?? player[mapped.toUpperCase()]
    if (value !== undefined) return value
  }
  return player[field]
}

export function positionRank(value) {
  if (typeof value !== 'string' || !value) return positions.length + 2
  const upper = value.toUpperCase()
  const matches = new Set()
  for (const part of upper.split(',')) {
    const match = part.trim().match(/^([A-Z/\s]+?)(?:\s*\(([RLC]+)\))?$/)
    if (!match) continue
    for (const base of match[1].split('/').map((code) => code.trim())) {
      if (!match[2]) {
        matches.add(base)
        continue
      }
      for (const side of match[2]) {
        matches.add(['GK', 'ST', 'DM'].includes(base) && side === 'C' ? base : base + side)
      }
    }
  }
  const indices = [...matches].map((p) => positions.indexOf(p)).filter((i) => i >= 0)
  return indices.length ? Math.min(...indices) : positions.length + 1
}

// The comparable form of a player's sort value. Building it once per player, rather than inside
// the comparator, is what keeps sorting a whole Dataset within a frame or two.
function playerSortKey(player, spec) {
  const value = spec.read ? spec.read(player) : playerSortValue(player, spec.field, spec.goalkeeper)
  if (value == null) return null
  if (spec.field === 'position') return positionRank(value)
  if (spec.field === 'interest') return interestRank(value)
  return typeof value === 'number' ? value : String(value).toLowerCase()
}

function compareSortKeys(left, right, spec, missingLast) {
  const sign = spec.direction === 'asc' ? 1 : -1
  if (left === null && right === null) return 0
  // Optional stats: players without a value sort last in both directions.
  if (missingLast && (left === null || right === null)) {
    return left === null ? 1 : -1
  }
  if (left === null) return sign
  if (right === null) return -sign
  if (typeof left === 'number' && typeof right === 'number') return sign * (left - right)
  const a = String(left)
  const b = String(right)
  return sign * (a < b ? -1 : a > b ? 1 : 0)
}

/**
 * A new array of the players in sort order; ties keep their original order.
 * `spec.read` gives the value of a column that is not a field of the player.
 */
export function sortPlayers(players, spec) {
  const keys = players.map((player) => playerSortKey(player, spec))
  const missingLast =
    Boolean(spec.read) || OPTIONAL_FIELDS.has(spec.field) || Boolean(keyedFieldReader(spec.field))
  return players
    .map((_, index) => index)
    .sort((a, b) => compareSortKeys(keys[a], keys[b], spec, missingLast) || a - b)
    .map((index) => players[index])
}
