// A player in an earlier year, for PlayerDetailDialog: the ratings of that month
// (src/api/career_ratings.go) and the stats of its season in place of today's.

import { averageRating, seasonLabel } from './careerHistory.js'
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

/** The stats that career history has of the season a month is in, by the keys of performance stats. */
export function seasonStats(seasons, month, end) {
  const year = seasonOf(month)
  const known = (seasons ?? []).filter((season) => !season.international)
  let rows = known.filter((season) => season.year === year)
  // The save's own season has no year until it is over, which can be before July.
  if (rows.length === 0 && year === seasonOf(end)) rows = known.filter((season) => !season.year)
  if (rows.length === 0) return {}
  const sum = (key) => rows.reduce((total, row) => total + (row[key] ?? 0), 0)
  const minutes = sum('minutes')
  const stats = { Apps: sum('apps') + sum('subs'), Mins: minutes }
  if (minutes > 0) {
    stats['Gls/90'] = (sum('goals') * 90) / minutes
    stats['Asts/90'] = (sum('assists') * 90) / minutes
  }
  const rating = averageRating({ ratingSum: sum('ratingSum'), rated: sum('rated') })
  if (rating !== null) stats['Av Rat'] = rating
  return stats
}

// What the save only has of today. Showing it for another year would be wrong.
const ONLY_NOW = [
  'personality',
  'media_handling',
  'transfer_value',
  'transferValueAmount',
  'wage',
  'wageAmount',
  'contractEnd',
  'contractDays',
  'condition',
  'sharpness',
  'inf',
  'ca',
  'saveCa',
  'pa',
  'mbr',
  'hiddenAttributes',
  'performancePercentiles',
  'attributeMasked',
  'parentClub',
  'parentDivision',
  'loanEnd',
  'division',
  // The card of a team of the season.
  'cardEdition',
  'totsDisplayPosition',
  'Overall',
]

/**
 * @param {Object} player as they are now
 * @param {{ratings: Object, seasons: object[]|null, end: string}} then what usePlayerYear loads
 */
export function playerInYear(player, { ratings, seasons, end }) {
  const { month, ...rated } = ratings
  return {
    ...player,
    ...Object.fromEntries(ONLY_NOW.map((key) => [key, undefined])),
    outOfPossessionRoles: undefined,
    ...rated,
    // The save has these attributes because the player was the club's, on loan or not.
    club: player.parentClub || player.club,
    age: ageBefore(player.age, monthNumber(end) - monthNumber(month)),
    attributes: {},
    performanceStatsNumeric: seasonStats(seasons, month, end),
  }
}

/** "2046/47" for "2047-06". */
export const seasonText = (month) => seasonLabel({ year: seasonOf(month) })

/** "Jun 2047" for "2047-06". */
export const yearMonthText = (month) => monthText(`${month}-01`)
