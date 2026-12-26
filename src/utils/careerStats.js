// The statistics of past seasons for CareerDetailDialog, from the `stats` totals of each season
// (DETAIL_STATS in fmSave/seasonStats.js). The formulas are those of seasonStatCells there.

import { averageRating } from './careerHistory.js'

const percent = (part, whole) => (whole > 0 ? (part / whole) * 100 : null)
const saves = (t) => t.savesHeld + t.headersWonOrParried + t.savesTipped

// `total` is over the season. `per90` marks what can be given per 90 minutes. `advanced` marks
// what the game leaves out of some competitions' matches; there it has no value, not zero.
// `basic` marks what imports without detailed stats have too.
const APPEARANCES = {
  key: 'appearances',
  name: 'Apps',
  basic: true,
  total: (t) => t.apps + t.subs,
  text: (t) => (t.subs ? `${t.apps} (${t.subs})` : String(t.apps)),
}
const MINUTES = { key: 'minutes', name: 'Minutes', basic: true, total: (t) => t.minutes }
const RATING = {
  key: 'rating',
  name: 'Rating',
  basic: true,
  decimals: 2,
  total: (t) => averageRating(t),
}
const count = (name, field, extra) => ({
  key: field,
  name,
  per90: true,
  total: (t) => t[field],
  ...extra,
})
const advanced = (name, field, extra) => count(name, field, { advanced: true, ...extra })
const hundredths = (name, field, extra) =>
  count(name, field, { decimals: 2, total: (t) => t[field] / 100, ...extra })
const share = (key, name, total, extra) => ({ key, name, total, unit: '%', ...extra })

const GOALS = count('Goals', 'goals', { basic: true })
const ASSISTS = count('Assists', 'assists', { basic: true })
const GENERAL = [
  APPEARANCES,
  MINUTES,
  RATING,
  GOALS,
  ASSISTS,
  advanced('Distance, km', 'distanceTenths', { decimals: 1, total: (t) => t.distanceTenths / 10 }),
  count('Fouls against', 'foulsAgainst'),
]
const PASSING = [
  count('Passes completed', 'passesCompleted'),
  count('Passes attempted', 'passesAttempted'),
  share('passCompletion', 'Pass completion', (t) => percent(t.passesCompleted, t.passesAttempted)),
  advanced('Progressive passes', 'progressivePasses'),
  advanced('Key passes', 'keyPasses'),
  advanced('Possession lost', 'possessionLost'),
]
const OUTFIELD = [
  { value: 'general', label: 'General', stats: GENERAL },
  {
    value: 'attacking',
    label: 'Attacking',
    stats: [
      GOALS,
      hundredths('Expected goals', 'xgHundredths'),
      hundredths('Non-penalty xG', 'npxgHundredths'),
      count('Shots', 'shots'),
      count('Shots on target', 'shotsOnTarget'),
      share('conversion', 'Conversion', (t) => percent(t.goals, t.shots)),
      {
        key: 'minutesPerGoal',
        name: 'Minutes per goal',
        basic: true,
        total: (t) => (t.goals ? t.minutes / t.goals : null),
      },
      advanced('Dribbles', 'dribbles'),
    ],
  },
  {
    value: 'creating',
    label: 'Creating',
    stats: [
      ASSISTS,
      hundredths('Expected assists', 'xaHundredths'),
      advanced('Chances created', 'chancesCreated'),
      advanced('Key passes', 'keyPasses'),
      advanced('Crosses completed', 'crossesCompleted'),
      advanced('Crosses attempted', 'crossesAttempted'),
      share(
        'crossCompletion',
        'Cross completion',
        (t) => percent(t.crossesCompleted, t.crossesAttempted),
        { advanced: true }
      ),
    ],
  },
  {
    value: 'passing',
    label: 'On the ball',
    stats: PASSING.filter(({ key }) => key !== 'keyPasses'),
  },
  {
    value: 'defending',
    label: 'Defending',
    stats: [
      count('Tackles', 'tacklesCompleted'),
      count('Tackles attempted', 'tacklesAttempted'),
      share('tacklesWon', 'Tackles won', (t) => percent(t.tacklesCompleted, t.tacklesAttempted)),
      advanced('Key tackles', 'keyTackles'),
      advanced('Interceptions', 'interceptions'),
      advanced('Clearances', 'clearances'),
      advanced('Blocks', 'blocksOrFaced'),
      advanced('Headers won', 'headersWonOrParried'),
      advanced('Pressures won', 'pressuresCompleted'),
      advanced('Pressures attempted', 'pressuresAttempted'),
      advanced('Possession won', 'possessionWon'),
    ],
  },
]
const GOALKEEPER = [
  { value: 'general', label: 'General', stats: GENERAL },
  {
    value: 'shotStopping',
    label: 'Shot stopping',
    stats: [
      count('Goals conceded', 'conceded'),
      count('Clean sheets', 'cleanSheets'),
      advanced('Saves', 'savesHeld', { total: saves }),
      share('savePercentage', 'Shots saved', (t) => percent(saves(t), t.blocksOrFaced), {
        advanced: true,
      }),
      hundredths('xG prevented', 'xgpHundredths', { advanced: true }),
    ],
  },
  { value: 'passing', label: 'Passing', stats: PASSING },
  {
    value: 'defending',
    label: 'Defending',
    stats: [
      advanced('Clearances', 'clearances'),
      advanced('Interceptions', 'interceptions'),
      advanced('Possession won', 'possessionWon'),
    ],
  },
]

const hasStats = (season) => Boolean(season.stats)
const isPlayed = (season) => season.apps + season.subs > 0

/**
 * The categories of stats that these seasons have.
 * @returns {{ value: string, label: string, stats: object[] }[]}
 */
export function careerCategories(seasons, isGoalkeeper) {
  const categories = isGoalkeeper ? GOALKEEPER : OUTFIELD
  if (seasons.some(hasStats)) return categories
  return [{ ...categories[0], stats: GENERAL.filter(({ basic }) => basic) }]
}

const BASE = ['apps', 'subs', 'goals', 'assists', 'minutes', 'ratingSum', 'rated']

/** The sums that stats are worked out from, of one season or of a whole career. */
export function sumSeasons(seasons) {
  const sum = Object.fromEntries(BASE.map((key) => [key, 0]))
  const played = seasons.filter(isPlayed)
  for (const season of played) {
    for (const key of BASE) sum[key] += season[key] ?? 0
    for (const [key, value] of Object.entries(season.stats ?? {}))
      sum[key] = (sum[key] ?? 0) + value
  }
  sum.detailed = played.length > 0 && played.every(hasStats)
  return sum
}

/** A stat of sumSeasons as text; "–" when the save doesn't have it. */
export function careerStatText(stat, sum, per90 = false) {
  const none = '–'
  if (!stat.basic && !sum.detailed) return none
  if (stat.advanced && !sum.advancedMinutes) return none
  if (stat.text) return stat.text(sum)
  let value = stat.total(sum)
  let decimals = stat.decimals ?? 0
  if (per90 && stat.per90) {
    const minutes = stat.advanced ? sum.advancedMinutes : sum.minutes
    if (minutes < 90) return none
    value = (value * 90) / minutes
    decimals = Math.max(decimals, 2)
  }
  if (value === null || !Number.isFinite(value)) return none
  const text = value.toLocaleString('en-GB', {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  })
  // A little below zero is not -0.00.
  return text.replace(/^-(?=[0.]+$)/, '') + (stat.unit ?? '')
}
