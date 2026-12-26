// A player in an earlier year, for PlayerDetailDialog: the ratings of that month
// (src/api/career_ratings.go) and the stats of its season in place of today's.

import { averageRating, seasonLabel } from './careerHistory.js'
import { sumSeasons } from './careerStats.js'
import { getPlayablePositions } from './comparisonGroups.js'
import {
  ADVANCED_STAT_HEADERS,
  SEASON_STAT_HEADERS,
  seasonStatCells,
} from './fmSave/seasonStats.js'
import { monthText } from './playerFacts.js'

const YEAR = 12
// Seasons start in July, as the first year of a career season counts them.
const SEASON_START = 7

const monthNumber = (month) => {
  const [year, number] = month.split('-').map(Number)
  return year * YEAR + number - 1
}
const monthOf = (number) =>
  `${Math.floor(number / YEAR)}-${String((number % YEAR) + 1).padStart(2, '0')}`
/** The first year of the season that a month (YYYY-MM) is in. */
const seasonOf = (month) => Math.floor((monthNumber(month) - (SEASON_START - 1)) / YEAR)

/**
 * The years that the save has a player's attributes for, newest first. Each stands for the same
 * month as the save's, so that a year apart is a year older. The first may start later than that,
 * and then stands for its first month.
 * @param {{end: string, snapshots: number[][]}|null} progress
 * @returns {{value: string, label: string, month: string}[]} the save's own year has value ''
 */
export function progressYears(progress) {
  if (!progress) return []
  const end = monthNumber(progress.end)
  const first = end - progress.snapshots.length + 1
  const endYear = Math.floor(end / YEAR)
  const years = [{ value: '', label: `${endYear} (now)`, month: progress.end }]
  for (let year = endYear - 1; year >= Math.floor(first / YEAR); year--) {
    const month = monthOf(Math.max(first, end - (endYear - year) * YEAR))
    years.push({ value: String(year), label: String(year), month })
  }
  return years
}

/** The age some months ago. Without a birthday, a part of a year leaves two: "16–17". */
export function ageBefore(age, monthsAgo) {
  const now = Number.parseInt(age, 10)
  if (Number.isNaN(now)) return ''
  const [low, high] = [now - Math.ceil(monthsAgo / YEAR), now - Math.floor(monthsAgo / YEAR)]
  return low === high ? String(low) : `${low}–${high}`
}

/** The ages a player shows in these years (progressYears), for the room that they need. */
export const agesIn = (age, years) =>
  years.map(({ month }) => ageBefore(age, monthNumber(years[0].month) - monthNumber(month)))

// Those that an import names differently from its CSV column (fmHeaderAliases in parsing.go).
const STAT_KEYS = {
  'KP/90': 'K Ps/90',
  'Crs A/90': 'CRS A/90',
  'Goals per 90 minutes': 'Gls/90',
  'Fouls Against': 'FA',
  Minutes: 'Mins',
  Rating: 'Av Rat',
}
const statKey = (header) => STAT_KEYS[header] ?? header

/** The performance stats that seasonStats can give. */
export const SEASON_STAT_KEYS = new Set(SEASON_STAT_HEADERS.map(statKey))

// The stats of a season by the formulas that an import uses for the current one.
function detailedStats(sum, isGoalkeeper) {
  const cellsOver = (minutes) =>
    seasonStatCells({ ...sum, starts: sum.apps, minutes }, isGoalkeeper)
  const cells = cellsOver(sum.minutes)
  // The game leaves these out of some competitions, so they go by the minutes of the others.
  const advancedCells = cellsOver(sum.advancedMinutes)
  const stats = {}
  SEASON_STAT_HEADERS.forEach((header, index) => {
    const isAdvanced = ADVANCED_STAT_HEADERS.has(header)
    const minutes = isAdvanced ? sum.advancedMinutes : sum.minutes
    // Under 90 minutes, the game has 0 for all that is per 90.
    if (minutes < (header.endsWith('/90') ? 90 : 1)) return
    const value = Number.parseFloat((isAdvanced ? advancedCells : cells)[index])
    if (Number.isFinite(value)) stats[statKey(header)] = value
  })
  return stats
}

/** The stats that career history has of the season a month is in, by the keys of performance stats. */
export function seasonStats(seasons, month, end, isGoalkeeper = false) {
  const year = seasonOf(month)
  const known = (seasons ?? []).filter((season) => !season.international)
  let rows = known.filter((season) => season.year === year)
  // The save's own season has no year until it is over, which can be before July.
  if (rows.length === 0 && year === seasonOf(end)) rows = known.filter((season) => !season.year)
  if (rows.length === 0) return {}
  const sum = sumSeasons(rows)
  const { minutes } = sum
  const stats = sum.detailed ? detailedStats(sum, isGoalkeeper) : {}
  stats.Apps = sum.apps + sum.subs
  stats.Mins = minutes
  if (minutes > 0) {
    stats['Gls/90'] = (sum.goals * 90) / minutes
    stats['Asts/90'] = (sum.assists * 90) / minutes
  }
  const rating = averageRating(sum)
  if (rating !== null) stats['Av Rat'] = rating
  return stats
}

// What compares with others as they are now, or is of today's card. Other facts that the save
// only has of today stay, so that the dialog keeps its layout. It fades them.
const LEFT_OUT = [
  'performancePercentiles',
  'attributeMasked',
  'ca',
  'mbr',
  'inf',
  'cardEdition',
  'totsDisplayPosition',
  'Overall',
]
const FEET = ['Left Foot', 'Right Foot']

/**
 * @param {Object} player as they are now
 * @param {{ratings: Object, seasons: object[]|null, end: string}} then what usePlayerYear loads
 */
export function playerInYear(player, { ratings, seasons, end }) {
  const { month, saveCaEstimate, ...rated } = ratings
  const isGoalkeeper = getPlayablePositions(player).includes('GK')
  const performanceStatsNumeric = seasonStats(seasons, month, end, isGoalkeeper)
  const feet = FEET.filter((foot) => player.attributes?.[foot] !== undefined)
  return {
    ...player,
    ...Object.fromEntries(LEFT_OUT.map((key) => [key, undefined])),
    outOfPossessionRoles: undefined,
    ...rated,
    ...(saveCaEstimate && { saveCa: saveCaEstimate, caIsEstimate: true }),
    age: ageBefore(player.age, monthNumber(end) - monthNumber(month)),
    attributes: {
      ...Object.fromEntries(feet.map((foot) => [foot, player.attributes[foot]])),
      ...rated.numericAttributes,
      ...performanceStatsNumeric,
    },
    performanceStatsNumeric,
  }
}

/** "2046/47" for "2047-06". */
export const seasonText = (month) => seasonLabel({ year: seasonOf(month) })

/** "Jun 2047" for "2047-06". */
export const yearMonthText = (month) => monthText(`${month}-01`)
