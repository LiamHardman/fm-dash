// Every stat a player can be filtered by: the filter key that holds its bound, how to read it
// from a player, and how to name it. Ratings, attributes and hidden attributes are known up
// front; match stats and any further attributes are found in the Dataset itself.

import {
  ATTRIBUTE_NAMES,
  GOALKEEPING_ATTRIBUTES,
  MENTAL_ATTRIBUTES,
  PHYSICAL_ATTRIBUTES,
  TECHNICAL_ATTRIBUTES,
} from './attributeInfo.js'
import { HIDDEN_ATTRIBUTE_GROUPS, hiddenFilterKey, LOWER_IS_BETTER } from './hiddenAttributes.js'
import {
  getStat,
  isCountStat,
  isLowerBetterStat,
  isPercentageStat,
  performanceStatGroup,
  performanceStatName,
} from './performanceStats.js'
import { attributeFilterKey } from './playerFilter.js'
import { ATTRIBUTE_FIELD_PREFIX, HIDDEN_FIELD_PREFIX, STAT_FIELD_PREFIX } from './playerSorting.js'

// [filter key, player field, table column, name, highest value]
const RATINGS = [
  ['minOverall', 'Overall', 'Overall', 'Overall', 99],
  ['minCA', 'ca', 'CA', 'Current ability', 200],
  ['minPA', 'pa', 'PA', 'Potential ability', 200],
  ['minPAC', 'pac', 'PAC', 'Pace rating', 99],
  ['minSHO', 'sho', 'SHO', 'Shooting rating', 99],
  ['minPAS', 'pas', 'PAS', 'Passing rating', 99],
  ['minDRI', 'dri', 'DRI', 'Dribbling rating', 99],
  ['minDEF', 'def', 'DEF', 'Defending rating', 99],
  ['minPHY', 'phy', 'PHY', 'Physical rating', 99],
  ['minTotalStats', 'totalStats', 'TotalStats', 'Total stats', 594],
  ['minMBR', 'mbr', 'MBR', 'Moneyball rating', 99],
]
const GOALKEEPER_RATINGS = [
  ['minGK', 'gk', 'GK', 'Goalkeeper rating', 99],
  ['minDIV', 'div', 'DIV', 'Diving rating', 99],
  ['minHAN', 'han', 'HAN', 'Handling rating', 99],
  ['minREF', 'ref', 'REF', 'Reflexes rating', 99],
  ['minKIC', 'kic', 'KIC', 'Kicking rating', 99],
  ['minSPD', 'spd', 'SPD', 'Speed rating', 99],
  ['minPOS', 'pos', 'POS', 'Positioning rating', 99],
]
const FITNESS = [
  ['minCondition', 'condition', 'condition', 'Condition', 100],
  ['minSharpness', 'sharpness', 'sharpness', 'Match sharpness', 100],
]

const DEFAULTS = { bound: 'min', off: 0, low: 0, step: 1 }

const isAbbreviation = (text) => /^[A-Z]{2,3}$/.test(text)

const rating = ([key, field, column, name, high]) => ({
  ...DEFAULTS,
  key,
  field,
  column,
  name,
  short: isAbbreviation(column) ? column : '',
  label: isAbbreviation(column) ? column : name,
  high,
  // 0 stands for "none" in all of these.
  read: (player) => player[field] || null,
})

const attribute = (key, filterKey = attributeFilterKey(key)) => {
  const field = ATTRIBUTE_FIELD_PREFIX + key
  const name = ATTRIBUTE_NAMES[key] || key
  return {
    ...DEFAULTS,
    key: filterKey,
    field,
    column: field,
    name,
    short: '',
    label: name,
    high: 20,
    read: (player) => {
      const value = Number.parseInt(player.attributes?.[key] ?? player.numericAttributes?.[key], 10)
      return Number.isNaN(value) ? null : value
    },
  }
}

const hidden = (name) => {
  const field = HIDDEN_FIELD_PREFIX + name
  const isMaximum = LOWER_IS_BETTER.has(name)
  return {
    ...DEFAULTS,
    bound: isMaximum ? 'max' : 'min',
    off: isMaximum ? 20 : 0,
    key: hiddenFilterKey(name),
    isHidden: true,
    field,
    column: field,
    name,
    short: '',
    label: name,
    high: 20,
    read: (player) => player.hiddenAttributes?.[name] ?? null,
  }
}

const performance = (key) => {
  const field = STAT_FIELD_PREFIX + key
  const bound = isLowerBetterStat(key) ? 'max' : 'min'
  return {
    ...DEFAULTS,
    bound,
    off: null, // 0 is a meaningful bound, e.g. for xG prevented or goals conceded
    key: `${bound}Stat:${key}`,
    field,
    column: field,
    name: performanceStatName(key),
    short: key,
    label: key,
    performanceKey: key,
    high: 100,
    read: (player) => getStat(player, key),
  }
}

const STATIC_GROUPS = [
  { name: 'Ratings', stats: RATINGS.map(rating) },
  { name: 'Technical', stats: TECHNICAL_ATTRIBUTES.map((key) => attribute(key)) },
  { name: 'Mental', stats: MENTAL_ATTRIBUTES.map((key) => attribute(key)) },
  { name: 'Physical', stats: PHYSICAL_ATTRIBUTES.map((key) => attribute(key)) },
  {
    name: 'Goalkeeping',
    stats: [
      ...GOALKEEPER_RATINGS.map(rating),
      // Passing is listed with the technical attributes.
      ...GOALKEEPING_ATTRIBUTES.filter((key) => !TECHNICAL_ATTRIBUTES.includes(key)).map((key) =>
        attribute(key)
      ),
    ],
  },
  ...HIDDEN_ATTRIBUTE_GROUPS.map(({ name, attributes }) => ({
    name,
    stats: attributes.map(hidden),
  })),
  { name: 'Fitness', stats: FITNESS.map(rating) },
]
const BY_KEY = new Map(STATIC_GROUPS.flatMap(({ stats }) => stats).map((stat) => [stat.key, stat]))
const BY_COLUMN = new Map([...BY_KEY.values()].map((stat) => [stat.column, stat]))
const EXTRA_ATTRIBUTE = 'minAttribute:'

/** The stat whose bound a filter key holds, or undefined for any other filter. */
export function statForKey(key) {
  if (!BY_KEY.has(key)) {
    let stat
    if (key.startsWith(EXTRA_ATTRIBUTE)) stat = attribute(key.slice(EXTRA_ATTRIBUTE.length), key)
    const [, name] = key.match(/^(?:min|max)Stat:(.+)$/) || []
    if (name) stat = performance(name)
    if (stat?.key !== key) return undefined
    BY_KEY.set(key, stat)
  }
  return BY_KEY.get(key)
}

/** The stat a table column shows, if any but a match stat, whose column is its own field. */
export const statForColumn = (name) => BY_COLUMN.get(name)

/** Whether a stat's filter value restricts anything. */
export const isBoundSet = (stat, value) =>
  typeof value === 'number' &&
  Number.isFinite(value) &&
  (stat.off === null || (stat.bound === 'max' ? value < stat.off : value > stat.off))

/** Whether some player has the stat. */
export const isStatIn = (stat, players) => players.some((player) => stat.read(player) !== null)

const round = (value) => Number(value.toFixed(2))

/** The scale of a match stat's slider, from its usual values: outliers would stretch it. */
function scaleOf(key, sample) {
  const sorted = Float64Array.from(sample).sort()
  const at = (share) => sorted[Math.round((sorted.length - 1) * share)]
  let high = at(0.99)
  const lowest = at(0.01)
  const low = lowest < 0 || lowest > high / 2 ? Math.floor(lowest) : 0
  const range = high - low
  let step = range <= 2 ? 0.01 : range <= 10 ? 0.1 : range <= 200 ? 1 : 10
  if (isCountStat(key) || isPercentageStat(key)) step = Math.max(1, step)
  high = round(Math.ceil((high - low) / (step * 10)) * step * 10) + low
  if (isPercentageStat(key)) high = Math.min(100, high)
  return { low, high: high > low ? high : low + step * 10, step }
}

/** The match stats that players have, each with a sample of its values. */
function samplePerformanceStats(players) {
  const samples = new Map()
  const stride = Math.ceil(players.length / 5000)
  players.forEach((player, index) => {
    const stats = player.performanceStatsNumeric
    for (const key in stats) {
      if (!samples.has(key)) samples.set(key, [])
      const sample = samples.get(key)
      if (sample.length < 50 || index % stride === 0) {
        if (Number.isFinite(stats[key])) sample.push(stats[key])
      }
    }
  })
  return samples
}

/**
 * The stats that players of a Dataset have, by group; hidden attributes only with `showHidden`.
 * @returns {{ name: string, stats: object[] }[]}
 */
export function statGroupsOf(players, { caLabel = 'CA', showHidden = false } = {}) {
  const groups = STATIC_GROUPS.map(({ name, stats }) => ({
    name,
    stats: stats
      .filter((stat) => (showHidden || !stat.isHidden) && isStatIn(stat, players))
      .map((stat) => (stat.key === 'minCA' ? { ...stat, short: caLabel, label: caLabel } : stat)),
  }))

  const matchStats = new Map()
  for (const [key, sample] of samplePerformanceStats(players)) {
    if (!sample.length) continue
    const name = `Match stats: ${performanceStatGroup(key)}`
    if (!matchStats.has(name)) matchStats.set(name, [])
    const stat = statForKey(performance(key).key)
    matchStats.get(name).push({ ...stat, ...scaleOf(key, sample) })
  }
  for (const [name, stats] of [...matchStats].sort(([a], [b]) => (a < b ? -1 : 1))) {
    stats.sort((a, b) => a.name.localeCompare(b.name))
    groups.push({ name, stats })
  }

  const extra = new Set()
  for (const player of players) {
    for (const key in player.numericAttributes) if (!(key in ATTRIBUTE_NAMES)) extra.add(key)
  }
  groups.push({
    name: 'Other attributes',
    stats: [...extra].sort().map((key) => statForKey(EXTRA_ATTRIBUTE + key)),
  })
  return groups.filter(({ stats }) => stats.length > 0)
}

/** "Finishing ≥ 15", or "Dirtiness ≤ 8" for a maximum. */
export const describeBound = (stat, value) =>
  `${stat.name} ${stat.bound === 'max' ? '≤' : '≥'} ${value}`

/** The table column that shows a stat being filtered by. */
export function statColumn(stat) {
  return {
    name: stat.column,
    label: stat.label,
    tooltip: stat.label === stat.name ? '' : stat.name,
    field: stat.field,
    sortable: true,
    align: 'center',
    isFifaStat: !stat.performanceKey,
    performanceKey: stat.performanceKey,
    gaugeMax: stat.high === 99 ? 100 : stat.high,
    width: Math.max(60, stat.label.length * 9 + 28),
    style: 'text-align: center; white-space: nowrap;',
  }
}
