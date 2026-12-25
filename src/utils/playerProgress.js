// A player's attributes each month, as GET /api/career-history/{datasetId}/{uid} returns them
// in `progress` (src/api/career_history.go), for PlayerDetailDialog.

import { ATTRIBUTE_NAMES } from './attributeInfo.js'
import { monthText } from './playerFacts.js'

// The save parser's name of each attribute, such as "off_the_ball".
const parserKey = (name) => name.replace(' (Tendency)', '').toLowerCase().replaceAll(' ', '_')
const CODES = new Map(
  Object.entries(ATTRIBUTE_NAMES).map(([code, name]) => [parserKey(name), code])
)

/** The 1-100 value that the game stores, on the 1-20 scale, with its decimals. */
export const fineValue = (raw) => raw / 5
/** The value that the game shows for it, as in fmSave/layout.js. */
export const shownValue = (raw) => Math.max(1, Math.floor((raw + 2) / 5))

/** ISO dates of `count` months in a row, up to `end` (YYYY-MM). */
function monthsUpTo(end, count) {
  const [year, month] = end.split('-').map(Number)
  return Array.from({ length: count }, (_, i) =>
    new Date(Date.UTC(year, month - count + i, 1)).toISOString().slice(0, 10)
  )
}

/**
 * @param {{attributes: string[], end: string, snapshots: number[][]}} progress
 * @returns {{months: string[], values: Record<string, number[]>}} the months as text, and the
 *   stored values by attribute code ("Pas"), both oldest first
 */
export function progressSeries({ attributes, end, snapshots }) {
  const values = {}
  attributes.forEach((name, i) => {
    const code = CODES.get(name)
    if (code) values[code] = snapshots.map((snapshot) => snapshot[i])
  })
  return { months: monthsUpTo(end, snapshots.length).map(monthText), values }
}

const YEAR = 12
/** The periods to choose from: those shorter than what there is, and all of it. */
export function progressPeriods(months) {
  const shorter = [
    { value: String(YEAR), label: '1 year' },
    { value: String(3 * YEAR), label: '3 years' },
    { value: String(5 * YEAR), label: '5 years' },
  ].filter(({ value }) => Number(value) < months.length - 1)
  return [...shorter, { value: 'all', label: `Since ${months[0]}` }]
}

/** The last months of a series that a period covers, with the month it starts from. */
export const inPeriod = (series, period) =>
  period === 'all' ? series : series.slice(-(Number(period) + 1))

/** How an attribute changed over the values: what the game showed, and the exact change. */
export function changeOf(values) {
  const from = values[0]
  const to = values.at(-1)
  return { from: shownValue(from), to: shownValue(to), change: fineValue(to - from) }
}

/** "+1.4", "−0.6" or "0". */
export function changeText(change) {
  if (change === 0) return '0'
  return `${change > 0 ? '+' : '−'}${Math.abs(change).toFixed(1)}`
}
