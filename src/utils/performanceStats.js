// Performance stats by what they say about a player. Stats per 90 minutes leave that out of
// their name: the page says it once.
const STATS = {
  'Av Rat': 'Average rating',
  Apps: 'Appearances',
  Mins: 'Minutes',
  'Dist/90': 'Distance, km',
  'Sprints/90': 'Sprints',
  Fls: 'Fouls',
  FA: 'Fouls against',
  'Gls/90': 'Goals',
  'xG/90': 'Expected goals',
  'NP-xG/90': 'Non-penalty xG',
  'Shot/90': 'Shots',
  'ShT/90': 'Shots on target',
  'Conv %': 'Conversion',
  'Drb/90': 'Dribbles',
  'Asts/90': 'Assists',
  'xA/90': 'Expected assists',
  'Ch C/90': 'Chances created',
  'K Ps/90': 'Key passes',
  'Cr C/90': 'Crosses completed',
  'CRS A/90': 'Crosses attempted',
  'Cr C/A': 'Cross completion',
  'Ps C/90': 'Passes completed',
  'Ps A/90': 'Passes attempted',
  'Pas %': 'Pass completion',
  'Pr passes/90': 'Progressive passes',
  'Poss Lost/90': 'Possession lost',
  'Poss Won/90': 'Possession won',
  'Tck/90': 'Tackles',
  'Tck R': 'Tackles won',
  'Int/90': 'Interceptions',
  'Clr/90': 'Clearances',
  'Blk/90': 'Blocks',
  'Hdrs W/90': 'Headers won',
  'Aer A/90': 'Headers attempted',
  'K Hdrs/90': 'Key headers',
  'Pres C/90': 'Pressures won',
  'Con/90': 'Goals conceded',
  'Cln/90': 'Clean sheets per 90',
  'Clean Sheets': 'Clean sheets',
  'xGP/90': 'xG prevented',
  'Sv %': 'Saves',
  'Saves/90': 'Saves',
  'Pres A/90': 'Pressures attempted',
  'K Tck/90': 'Key tackles',
  'Mins/Gl': 'Minutes per goal',
  'Average Rating Club': 'Average rating at club',
}

const PASSING = ['Ps C/90', 'Ps A/90', 'Pas %', 'Pr passes/90', 'Poss Lost/90']
const GENERAL = ['Av Rat', 'Apps', 'Mins', 'Dist/90', 'Sprints/90']

// The categories of each column on a wide screen.
const OUTFIELD_COLUMNS = [
  [['Attacking', ['Gls/90', 'xG/90', 'NP-xG/90', 'Shot/90', 'ShT/90', 'Conv %', 'Drb/90']]],
  [['Creating', ['Asts/90', 'xA/90', 'Ch C/90', 'K Ps/90', 'Cr C/90', 'CRS A/90', 'Cr C/A']]],
  [
    ['On the ball', PASSING],
    ['General', [...GENERAL, 'Fls', 'FA']],
  ],
  [
    [
      'Defending',
      [
        'Tck/90',
        'Tck R',
        'Int/90',
        'Clr/90',
        'Blk/90',
        'Hdrs W/90',
        'Aer A/90',
        'K Hdrs/90',
        'Pres C/90',
        'Poss Won/90',
      ],
    ],
  ],
]
const GOALKEEPER_COLUMNS = [
  [['Shot stopping', ['Con/90', 'Cln/90', 'xGP/90', 'Sv %', 'Clean Sheets']]],
  [['Passing', PASSING]],
  [['General', GENERAL]],
]

const PERCENTAGES = new Set(['Conv %', 'Pas %', 'Cr C/A', 'Tck R', 'Sv %'])
const COUNTS = new Set(['Apps', 'Mins', 'Fls', 'FA', 'Clean Sheets'])
// The server turns the percentiles of these round.
const LOWER_IS_BETTER = new Set(['Con/90', 'Poss Lost/90', 'Fls', 'Mins/Gl'])

export const isPercentageStat = (key) => PERCENTAGES.has(key)
export const isCountStat = (key) => COUNTS.has(key)
export const isLowerBetterStat = (key) => LOWER_IS_BETTER.has(key)

/** The name of a stat on its own, away from a page that says "per 90 minutes" once. */
export function performanceStatName(key) {
  const name = STATS[key] || key
  if (!STATS[key]) return name
  if (PERCENTAGES.has(key)) return `${name} %`
  return key.endsWith('/90') && !name.includes('per 90') ? `${name} per 90` : name
}

/** The category a stat is listed under. */
export function performanceStatGroup(key) {
  const categories = [...OUTFIELD_COLUMNS, ...GOALKEEPER_COLUMNS].flat()
  return categories.find(([, keys]) => keys.includes(key))?.[0] || 'Other'
}

/** The value of a stat, or null when the player has none. */
export function getStat(player, key) {
  const value = player?.performanceStatsNumeric?.[key] ?? player?.attributes?.[key]
  const number = typeof value === 'string' ? Number.parseFloat(value.replaceAll(',', '')) : value
  return Number.isFinite(number) ? number : null
}

export function formatStat(key, value) {
  if (value === null) return '–'
  if (COUNTS.has(key)) return Math.round(value).toLocaleString('en-GB')
  if (PERCENTAGES.has(key)) return `${Math.round(value)}%`
  return value.toFixed(key === 'Dist/90' ? 1 : 2)
}

/**
 * The performance stats that a player has, as columns of categories.
 * @param {Object} player
 * @param {boolean} isGoalkeeper
 * @param {(key: string) => boolean} [isShown] which stats to list, also those without a value
 * @returns {{ name: string, stats: { key, name, value, lowerIsBetter }[] }[][]}
 */
export function getPerformanceColumns(
  player,
  isGoalkeeper,
  isShown = (key) => getStat(player, key) !== null
) {
  return (isGoalkeeper ? GOALKEEPER_COLUMNS : OUTFIELD_COLUMNS)
    .map((categories) =>
      categories
        .map(([name, keys]) => ({
          name,
          stats: keys.filter(isShown).map((key) => ({
            key,
            name: STATS[key],
            value: getStat(player, key),
            lowerIsBetter: LOWER_IS_BETTER.has(key),
          })),
        }))
        .filter(({ stats }) => stats.length > 0)
    )
    .filter((categories) => categories.length > 0)
}
