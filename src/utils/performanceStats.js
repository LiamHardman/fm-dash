const STAT_NAMES = {
  'Asts/90': 'Assists per 90',
  'Av Rat': 'Average Rating',
  'Average Rating Club': 'Club Average Rating',
  'Sprints/90': 'Sprints per 90',
  'K Hdrs/90': 'Key Headers per 90',
  'Aer A/90': 'Aerial Attempts per 90',
  'Blk/90': 'Blocks per 90',
  'Ch C/90': 'Chances Created per 90',
  'Clr/90': 'Clearances per 90',
  'Cr C/90': 'Crosses Completed per 90',
  'Drb/90': 'Dribbles per 90',
  'xA/90': 'Expected Assists per 90',
  'xG/90': 'Expected Goals per 90',
  'Gls/90': 'Goals per 90',
  'Hdrs W/90': 'Headers Won per 90',
  'Int/90': 'Interceptions per 90',
  'K Ps/90': 'Key Passes per 90',
  'Ps C/90': 'Passes Completed per 90',
  'Shot/90': 'Shots per 90',
  'Tck/90': 'Tackles per 90',
  'Poss Won/90': 'Possession Won per 90',
  'ShT/90': 'Shots on Target per 90',
  'Pres C/90': 'Pressures Completed per 90',
  'Poss Lost/90': 'Possession Lost per 90',
  'Pr passes/90': 'Progressive Passes per 90',
  'Conv %': 'Conversion %',
  'Tck R': 'Tackle Ratio %',
  'Pas %': 'Pass Completion %',
  'Cr C/A': 'Cross Completion %',
  Fls: 'Fouls',
  Apps: 'Appearances',
  'NP-xG/90': 'Non-Penalty xG per 90',
  'Ps A/90': 'Pass Attempts per 90',
  Mins: 'Minutes Played',
  'Clean Sheets': 'Clean Sheets',
  FA: 'Fouls Against',
  'CRS A/90': 'Crosses Attempted per 90',
  // Goalkeeper-specific stats
  'Con/90': 'Goals Conceded per 90',
  'Cln/90': 'Clean Sheets per 90',
  'xGP/90': 'Expected Goals Prevented per 90',
  'Sv %': 'Save Percentage',
}

const CATEGORY_STATS = {
  General: ['Av Rat', 'Average Rating Club', 'Apps', 'Mins', 'Clean Sheets', 'Sprints/90'],
  Offensive: ['Gls/90', 'xG/90', 'NP-xG/90', 'Shot/90', 'ShT/90', 'Conv %', 'Drb/90'],
  Passing: [
    'Asts/90',
    'xA/90',
    'Ch C/90',
    'K Ps/90',
    'Ps C/90',
    'Ps A/90',
    'Pas %',
    'Pr passes/90',
    'Cr C/90',
    'CRS A/90',
    'Cr C/A',
    'Poss Lost/90',
  ],
  Defensive: [
    'Tck/90',
    'Tck R',
    'Int/90',
    'Clr/90',
    'Blk/90',
    'Hdrs W/90',
    'K Hdrs/90',
    'Aer A/90',
    'Pres C/90',
    'Poss Won/90',
    'Fls',
    'FA',
  ],
  Goalkeeping: ['Con/90', 'Cln/90', 'xGP/90', 'Sv %'],
}

const OUTFIELD_CATEGORIES = ['General', 'Passing', 'Offensive', 'Defensive']
const GOALKEEPER_CATEGORIES = ['General', 'Goalkeeping', 'Passing']

// The average rating comes first, the rest in alphabetical order.
const byName = (a, b) => (b.key === 'Av Rat') - (a.key === 'Av Rat') || a.name.localeCompare(b.name)

/**
 * The performance stats that a player has, by category.
 * @param {Object} attributes The player's attributes, with the stats among them
 * @param {Object} percentiles Percentile per stat; missing or negative when there is none
 * @returns {{ name: string, stats: { key, name, value, percentile }[] }[]}
 */
export function getPerformanceCategories(attributes, percentiles, isGoalkeeper) {
  return (isGoalkeeper ? GOALKEEPER_CATEGORIES : OUTFIELD_CATEGORIES)
    .map((name) => ({
      name,
      stats: CATEGORY_STATS[name]
        .filter((key) => !['', '-', undefined, null].includes(attributes?.[key]))
        .map((key) => ({
          key,
          name: STAT_NAMES[key],
          value: attributes[key],
          percentile: percentiles?.[key] >= 0 ? percentiles[key] : null,
        }))
        .sort(byName),
    }))
    .filter(({ stats }) => stats.length > 0)
}
