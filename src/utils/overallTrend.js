import { yearMonthText } from './playerYears.js'

/** How much an Overall trend (src/api/career_trends.go) rose or fell; undefined without one. */
export const trendChange = (values) =>
  values?.length > 1 ? Number((values.at(-1) - values[0]).toFixed(1)) : undefined

/** The month (YYYY-MM) that is `count` before another. */
function monthsBefore(month, count) {
  const [year, number] = month.split('-').map(Number)
  return new Date(Date.UTC(year, number - 1 - count, 1)).toISOString().slice(0, 7)
}

/**
 * "Overall 71.4 to 74 (+2.6), Jan 2048 to Jun 2048".
 * @param {number[]} values one a month, oldest first
 * @param {string} end the month of the last one, YYYY-MM
 */
export function trendSummary(values, end) {
  const now = values.at(-1)
  const last = yearMonthText(end)
  if (values.length === 1) return `Overall ${now} in ${last}, with no earlier months to compare`
  const months = `${yearMonthText(monthsBefore(end, values.length - 1))} to ${last}`
  if (Math.min(...values) === Math.max(...values)) return `Overall ${now}, no change, ${months}`
  const change = trendChange(values)
  const sign = change > 0 ? '+' : change < 0 ? '\u2212' : ''
  return `Overall ${values[0]} to ${now} (${sign}${Math.abs(change)}), ${months}`
}
